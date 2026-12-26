import argparse
import collections
import json
import os
import shlex
import time
from pathlib import Path

from . import __version__
from . import draft as tasks
from .llm import Client
from .supervisor import Heart, Supervisor, stay_awake
from .task import Store, parse_markdown
from .tasklist import Queue
from .worker import Worker
from .workspace import Workspace

HELP = """Keep a small local model working on a task until executable checks pass.

  untildone draft "make x"                      the model writes TASK.md: steps, each with a check; you edit it
  untildone check                               try the checks of TASK.md before you start
  untildone run TASK.md                         a file with a goal and steps, each with `check: command`
  untildone run "make x" --check "test -s x"    one goal, one check
  untildone run "make x"                        the model plans the steps and proposes the checks (weaker)
  untildone run                                 continue what this folder was doing
  untildone queue add TASK.md --dir project     put a task in line; as many as you like, also while it runs
  untildone queue run                           work through them one by one, on one model
  untildone queue                               the line
  untildone queue stop                          stop working; `queue run` goes on later
  untildone log                                 what happened, turn by turn; --full adds every word of the model
  untildone status                              where it is

Exit codes: 0 every check passed; 2 out of time, not finished; 3 the harness could not run;
4 finished, but some step had no check, so only the model says so; 5 finished, but some check does not pass; 130 interrupted (run again to continue)."""


def parser():
    top = argparse.ArgumentParser(prog="untildone", description=HELP, formatter_class=argparse.RawDescriptionHelpFormatter)
    top.add_argument("--version", action="version", version=f"untildone {__version__}")
    sub = top.add_subparsers(dest="cmd", required=True)
    run = sub.add_parser("run", help="start or continue")
    run.add_argument("task", nargs="?", help="a markdown file, or the goal itself")
    run.add_argument("--check", default="", help="command that exits 0 when the goal is reached")
    run.add_argument("--dir", default=".", help="the workspace (default: here)")
    run.add_argument("--url", default=os.environ.get("UNTILDONE_URL", "http://127.0.0.1:11434/v1"), help="OpenAI-compatible endpoint")
    run.add_argument("--model", default=os.environ.get("UNTILDONE_MODEL", ""), help="default: the server's first model")
    run.add_argument("--server-cmd", default="", help="start this model server, and restart it when it dies or gets sick")
    run.add_argument("--hours", type=float, default=0, help="time limit (default: none, it works until it is done)")
    run.add_argument("--attempts", type=int, default=0, help="stop after this many attempts per open step (default: no limit)")
    run.add_argument("--effort", type=int, default=30, help="tries for one step (turns, and other versions of a file); then its best version is kept, reported as not passing, and the work moves on (default 30)")
    run.add_argument("--strict", action="store_true", help="never move on: work on a step until its check passes")
    run.add_argument("--protect", action="append", default=[], help="file pattern the model may not change (repeatable)")
    run.add_argument("--ctx", type=int, default=0, help="context window to use (default: the server's, at most 16384)")
    run.add_argument("--shell-prefix", default="", help="run the model's commands through this, e.g. a sandbox")
    run.add_argument("--turns", type=int, default=8, help="turns before a fresh conversation (default 8)")
    run.add_argument("--stall-turns", type=int, default=4, help="turns without any new result before a fresh conversation (default 4)")
    run.add_argument("--command-seconds", type=float, default=120, help="limit for one command")
    run.add_argument("--check-seconds", type=float, default=300, help="limit for one check")
    run.add_argument("--first-token-seconds", type=float, default=180, help="doubles each time it is hit")
    run.add_argument("--idle-seconds", type=float, default=45, help="longest silence inside a reply")
    run.add_argument("--turn-seconds", type=float, default=300, help="longest reply")
    run.add_argument("--think", type=int, default=0, help="let the model think up to this many characters per turn (default: off)")
    run.add_argument("--no-constrain", action="store_true", help="do not send the action schema (servers without support)")
    run.add_argument("--quiet", action="store_true")
    draft = sub.add_parser("draft", help="write a TASK.md from a goal, to edit before the run")
    draft.add_argument("goal", nargs="?", default="", help="what you want; without it you get a template to fill in")
    draft.add_argument("--out", default="TASK.md")
    draft.add_argument("--force", action="store_true", help="replace the file if it exists")
    for name, default, text in (("--dir", ".", "the project folder"), ("--url", os.environ.get("UNTILDONE_URL", "http://127.0.0.1:11434/v1"), "OpenAI-compatible endpoint"),
                                ("--model", os.environ.get("UNTILDONE_MODEL", ""), "default: the server's first model")):
        draft.add_argument(name, default=default, help=text)
    check = sub.add_parser("check", help="try the checks of a TASK.md without doing the work")
    check.add_argument("task", nargs="?", default="TASK.md")
    check.add_argument("--dir", default=".", help="the project folder")
    line = sub.add_parser("queue", help="many tasks, one after the other")
    todo = line.add_subparsers(dest="action")
    add = todo.add_parser("add", help="put a task at the end of the line")
    add.add_argument("task", help="a markdown file, or the goal itself")
    add.add_argument("--dir", default="", help="its project folder (default: the folder of the file, else here)")
    add.add_argument("--check", default="")
    add.add_argument("--first", action="store_true", help="before the other waiting tasks")
    go = todo.add_parser("run", help="work through the line; options it does not know go to every `untildone run`")
    go.add_argument("--slice", type=float, default=1, help="hours before a task without an answer lets the others go first (default 1)")
    go.add_argument("--watch", action="store_true", help="when the line is empty, wait for new tasks")
    todo.add_parser("stop", help="stop the runner; its task goes back in line and continues later")
    remove = todo.add_parser("remove")
    remove.add_argument("id", type=int)
    log = sub.add_parser("log", help="what happened, turn by turn")
    log.add_argument("--dir", default=".", help="the project folder")
    log.add_argument("--full", action="store_true", help="every prompt and reply instead of one line per event")
    log.add_argument("--last", type=int, default=0, help="only the last N")
    status = sub.add_parser("status", help="show progress")
    status.add_argument("dir", nargs="?", default=".")
    work = sub.add_parser("_work")
    work.add_argument("dir")
    return top


def report(store):
    state, rows = store.state, store.journal()
    count = collections.Counter(r["event"] for r in rows)
    cuts = collections.Counter(r["cut"] for r in rows if r.get("cut"))
    out = [f"{state['status']}: {sum(s['status'] == 'done' for s in state['steps'])}/{len(state['steps'])} steps, {state['turns']} turns" + (f", model {state['model']}" if state.get("model") else "")]
    for s in state["steps"]:
        trust = {"user": "", "model": " (the model wrote this check)", "file": " (checked only that the file or folder is there, or gone)", "none": " (no check: only the model's word)", "": ""}[s["check_from"]]
        mark = "x" if s["status"] == "done" else " " if s["status"] != "settled" else "!" if s.get("empty") else "~"
        out.append(f"  [{mark}] {s['id']}. {s['text'].splitlines()[0][:90]}  "
                   f"attempts {s['attempts']}, turns {s['turns']}{trust}")
        if s["status"] != "done" and s["last_check"]:
            out.append("        last check: " + " ".join(s["last_check"].split())[:160])
    settled = sum(s["status"] == "settled" and not s.get("empty") for s in state["steps"])
    if any(s["status"] == "settled" and s.get("empty") for s in state["steps"]):
        out.append("  [!] = given up: the model produced nothing for it")
    if settled:
        out.append(f"  [~] = worked on and finished, but the check does not pass ({settled}): the model's best version was kept")
    saves = [f"{n} {name}" for name, n in (
        ("fresh conversations", count["attempt_over"]), ("repeats refused", count["repeat_refused"]), ("replies that were no action", count["no_action"]),
        ("replies cut (" + ", ".join(sorted(cuts)) + ")", sum(cuts.values())), ("compactions", count["compact"]),
        ("server errors waited out", count["server_error"] + count["no_first_token"]), ("worker restarts", count["worker_restart"]),
        ("server restarts", sum(r["event"] == "server_start" and r.get("again", False) for r in rows)),
        ("check files restored", count["protected_restored"]), ("finished steps reopened", count["regressed"]), ("finished work restored", count["finished_work_restored"]),
        ("other versions of a file tried", count["version"])) if n]
    if state.get("why") and state["status"] != "done":
        out.append("  WARNING, needs a look: " + state["why"])
    changed = Workspace(store.dir.parent).changed_since(store.dir / "original")
    if changed:
        out.append(f"  existing files changed: {', '.join(changed[:12])}{' ...' if len(changed) > 12 else ''} (as they were: .untildone/original/files)")
    if saves:
        out.append("  the harness stepped in: " + "; ".join(saves))
    return "\n".join(out)


def work(folder):
    store = Store(folder)
    cfg, heart = store.state["config"], Heart(store.dir / "heartbeat.json")
    client = Client(cfg["url"], cfg["model"], cfg["api_key"], cfg["first_token_s"], cfg["idle_s"], cfg["turn_s"], cfg["think"], heart.beat)
    heart.beat(cfg["first_token_s"] + 60, "start")
    while not client.healthy():
        heart.beat(30, "wait")
        time.sleep(1)
        if time.time() > cfg["deadline"]:
            return 2
    client.model = client.model or client.first_model() or ""
    if not cfg["ctx"]:
        heart.beat(cfg["first_token_s"] + 60, "start")
        cfg["ctx"] = min(client.context_size() or 8192, 16384)
    cfg["reply_tokens"] = min(2048, cfg["ctx"] // 4)
    store.state["model"] = client.model
    store.log("worker_start", model=client.model, url=cfg["url"], ctx=cfg["ctx"], think=cfg["think"], version=__version__)
    store.save()
    space = Workspace(folder, shlex.split(cfg["shell_prefix"]), cfg["command_s"], heart.beat, heart.on_child)
    return {"done": 0, "finished": 5}.get(Worker(store, space, client, cfg).run(), 2)


def story(root, full, last):
    path = root / ".untildone" / ("transcript.jsonl" if full else "journal.jsonl")
    if not path.exists():
        print("nothing has run here")
        return 1
    rows = []
    for line in path.read_text("utf-8", "replace").splitlines():
        try:
            rows.append(json.loads(line))
        except ValueError:                         # the last line, cut off by a crash
            continue
    for r in rows[-last:]:
        when = time.strftime("%m-%d %H:%M:%S", time.localtime(r.pop("t", 0)))
        if full:
            print(f"===== {when}  ({r['kept']} earlier messages unchanged)")
            for m in r["new"]:
                print(f"--- {m['role']}\n{m['content']}")
            if r.get("thinking"):
                print(f"--- THINKING\n{r['thinking']}")
            print(f"--- REPLY{' (cut: ' + r['cut'] + ')' if r['cut'] else ''}\n{r['reply']}\n")
        else:
            print(when, r.pop("event"), " ".join(f"{k}={' '.join(str(v).split())[:160]}" for k, v in r.items() if v not in ("", None, [])))
    return 0


def line_up(args, options):
    line = Queue()
    if args.action == "add":
        source = Path(args.task)
        is_file = len(args.task) < 250 and "\n" not in args.task and source.is_file()
        if not is_file and args.task.endswith(".md") and " " not in args.task.strip():
            print(f"{args.task} does not exist")
            return 3
        folder = Path(args.dir or (source.resolve().parent if is_file else ".")).resolve()
        if folder in (Path.home().resolve(), Path("/")):
            print("refusing to work in your home folder or /: use --dir with a project folder")
            return 3
        number = line.add(str(source.resolve()) if is_file else args.task, str(folder), args.check, args.first)
        print(f"task {number} is in line, in {folder}")
        return 0
    if args.action == "remove":
        return 0 if line.remove(args.id) else 1
    if args.action == "stop":
        stopped = line.stop()
        print("the queue is not running" if stopped else "the runner does not stop")
        return 0 if stopped else 1
    if args.action == "run":
        stay_awake()
        return line.run(options, args.slice, args.watch, lambda text: print(text, flush=True))
    print(line.show())
    return 0


def unusable(url, model, key=""):
    """What a first run stumbles over: no server, or a model it does not have. '' = fine."""
    client = Client(url, model, key)
    if not client.healthy():
        return f"No model server answers at {url}. Waiting for it; start it, or stop with Ctrl-C and give another --url."
    names = client.models()
    if model and names and model not in names and model + ":latest" not in names and client.refuses(model):
        return f"model {model!r} is not on this server. It has: {', '.join(names[:12])}"
    return ""


def prepare(args, root):
    path = Path(args.out if args.cmd == "draft" else args.task)
    path = path if path.is_absolute() or path.exists() else root / path
    if args.cmd == "check":
        if not path.is_file():
            print(f"{path} does not exist; make one with: untildone draft \"what you want\"")
            return 3
        return 1 if tasks.check(root, path.read_text(), print) else 0
    if path.exists() and not args.force:
        print(f"{path} exists; use --force to replace it, or --out for another name")
        return 3
    if args.goal:
        client = Client(args.url, args.model, os.environ.get("UNTILDONE_API_KEY", ""))
        if not client.healthy():
            print(f"no model server at {args.url}")
            return 3
        client.model = client.model or client.first_model() or ""
        ctx = min(client.context_size() or 8192, 16384)
        text = tasks.draft(root, args.goal, client, {"ctx": ctx, "reply_tokens": min(2048, ctx // 4), "constrain": True, "deadline": 1e12}, print)
    else:
        text = tasks.BLANK
    path.write_text(text)
    print(f"\nwrote {path}. Read it, change what is wrong, then:\n  untildone check {path}\n  untildone run {path}")
    return 0


def main(argv=None):
    args, options = parser().parse_known_args(argv)
    queued = args.cmd == "queue" and args.action == "run"
    if queued:
        parser().parse_args(["run", *options])             # a typing mistake shows now, not in the night
    elif options:
        parser().error("unknown: " + " ".join(options))
    if args.cmd == "queue":
        return line_up(args, options)
    if args.cmd == "_work":
        return work(args.dir)
    root = Path(args.dir).resolve()
    if args.cmd == "status":
        if not (root / ".untildone/state.json").exists():
            print("nothing has run here")
            return 1
        print(report(Store(root)))
        return 0
    if args.cmd == "log":
        return story(root, args.full, args.last)
    if args.cmd in ("draft", "check"):
        return prepare(args, root)
    if root == Path.home().resolve() or root == Path("/"):
        print("refusing to work in your home folder or /: the model runs commands there. Use a project folder.")
        return 3
    root.mkdir(parents=True, exist_ok=True)
    store = Store(root)
    config = {"url": args.url, "model": args.model, "api_key": os.environ.get("UNTILDONE_API_KEY", ""), "server_cmd": args.server_cmd,
              "deadline": time.time() + args.hours * 3600 if args.hours else 1e12, "max_attempts": args.attempts, "effort": 0 if args.strict else args.effort, "ctx": args.ctx, "shell_prefix": args.shell_prefix,
              "attempt_turns": args.turns, "stall_turns": args.stall_turns, "command_s": args.command_seconds, "check_timeout": args.check_seconds,
              "first_token_s": args.first_token_seconds, "idle_s": args.idle_seconds, "turn_s": args.turn_seconds, "think": args.think,
              "constrain": not args.no_constrain, "temperature": 0.2, "round_turns": 30, "versions": 3, "clean_turns": 16, "poll": 1.0, "grace": 20, "max_crashes": 8, "max_wait": 300, "server_wait": 300}
    if args.task:
        source = Path(args.task)
        is_file = source.is_file() if len(args.task) < 250 and "\n" not in args.task else False
        if not is_file and args.task.endswith(".md") and " " not in args.task.strip():
            print(f"{args.task} does not exist")          # else the name itself would become the goal
            return 3
        goal, steps = parse_markdown(source.read_text()) if is_file else (args.task, [])
        if args.check:
            steps = steps or [{"text": goal, "check": ""}]
            steps[-1]["check"] = steps[-1]["check"] or args.check
        elif is_file and not steps and not goal:
            print(f"{source} is empty")
            return 3
        protect = args.protect + ([str(source.resolve().relative_to(root))] if is_file and source.resolve().is_relative_to(root) else [])
        old = store.state
        same = old and old["goal"] == goal and (not steps or [(s["text"], s["check"]) for s in steps] ==
                                                [(s["text"], s["check"] if s["check_from"] == "user" else "") for s in old["steps"]])
        if not same:
            if old:                                # a different assignment: keep the old record aside
                aside = store.dir / f"previous-{int(time.time())}"
                aside.mkdir()
                for name in ("state.json", "journal.jsonl", "original"):
                    if (store.dir / name).exists():
                        (store.dir / name).rename(aside / name)
            store.create(goal, steps, protect, config)
    elif not store.state:
        print("nothing to continue here; give a task")
        return 3
    if store.state["config"].get("api_key"):
        os.chmod(store.path, 0o600)
    store.state["config"], store.state["status"] = config, "running"
    store.save()
    def say(text):
        try:
            args.quiet or print(text, flush=True)
        except OSError:                            # the terminal was closed; the work goes on, and what is still to be printed goes nowhere
            os.dup2(os.open(os.devnull, os.O_WRONLY), 1)
    problem = "" if args.server_cmd else unusable(args.url, args.model, config["api_key"])
    if problem and problem.startswith("model"):
        store.state["status"] = "not started"
        store.save()
        print(problem)
        return 3
    if problem:
        say(problem)
    code = Supervisor(store, config, say).run()
    store = Store(root)
    if code == 0 and any(s["check_from"] in ("none", "file") for s in store.state["steps"]):
        code = 4
    (store.dir / "report.txt").write_text(report(store) + "\n")
    say(report(store))
    return code
