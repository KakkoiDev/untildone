"""Same model, same tasks, three ways to run them. Every result is graded by running the task's checks at the end.

  pi         stock pi, one run: it ends when the model stops calling tools
  pi-loop    stock pi, started again with the failing checks until they pass or the time is up (a plain retry loop)
  untildone  this harness

python3 experiments/compare.py --url http://127.0.0.1:8101/v1 --out runs/x --arms pi,pi-loop,untildone --reps 2
"""
import argparse
import json
import os
import re
import shlex
import shutil
import subprocess
import sys
import time
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.path[:0] = [str(HERE.parent), str(HERE)]
from tasks import TASKS  # noqa: E402
from untildone.llm import Client  # noqa: E402
from untildone.task import parse_markdown  # noqa: E402


def grade(folder, steps):
    results = []
    for step in steps:
        try:
            results.append(subprocess.run(["bash", "-c", step["check"]], cwd=folder, capture_output=True, timeout=30, stdin=subprocess.DEVNULL).returncode == 0)
        except subprocess.TimeoutExpired:
            results.append(False)
    return results


def answered(folder, steps, passed, before):
    """Which steps have an answer at all, right or wrong: the check passes, or every file the step names exists and one is new or changed."""
    out = []
    for step, ok in zip(steps, passed):
        names = [n for n in re.findall(r"[\w-]+(?:[./][\w-]+)*\.[A-Za-z]\w{0,7}\b", step["text"])]
        there = [folder / n for n in names]
        new = [n for n in names if (folder / n).is_file() and (folder / n).read_text("utf-8", "replace") != before.get(n)]
        if not names:                                    # "Move the .jpg files": then any change in the folder counts
            now = {str(p.relative_to(folder)) for p in folder.rglob("*") if p.is_file() and not {".untildone", "__pycache__"} & set(p.parts)}
            new = re.search(r"new folder ([\w-]+)", step["text"])          # then something must be in it
            changed = any(n not in now or (folder / n).read_text("utf-8", "replace") != t for n, t in before.items() if n != "TASK.md")
            out.append(ok or (any(n.startswith(new.group(1) + "/") for n in now) if new else changed))
            continue
        away = re.search(r"\b(mov|renam|delet|remov)", step["text"], re.I)            # then a file that was there may be gone
        out.append(ok or all(p.is_file() or away and n in before for n, p in zip(names, there)) and bool(new or away and not all(p.is_file() for p in there)))
    return out


def boxed(command, folder, needs, hide):
    """The command in a mount namespace of its own: the job is /bench/job, and nothing of other runs can be seen or left behind.

    Without this a model that strays from its folder finds the files of an earlier run; pi's did so in 4 of 100. Linux, root.
    """
    if not hide:
        return command, folder
    mounts = {"job": folder, **needs}
    for name in mounts:
        Path("/bench", name).mkdir(parents=True, exist_ok=True)
    script = "set -e\n" + "".join(f"mount --bind {shlex.quote(str(src))} /bench/{name}\n" for name, src in mounts.items())
    script += "".join(f"mount -t tmpfs none {shlex.quote(path)}\n" for path in hide.split(",")) + 'cd /bench/job\nexec "$@"\n'
    inside = [next((f"/bench/{name}" + part[len(str(src)):] for name, src in mounts.items() if part == str(src) or part.startswith(str(src) + "/")), part) for part in map(str, command)]
    return ["unshare", "-m", "bash", "-c", script, "box", *inside], "/"


def run_pi(folder, text, args, home, left, session):
    home.mkdir(parents=True, exist_ok=True)
    (home / "models.json").write_text(json.dumps({"providers": {"local": {"api": "openai-completions", "apiKey": "x", "baseUrl": args.url,
        "models": [{"id": "m", "reasoning": False, "contextWindow": args.ctx, "maxTokens": 2048}]}}}))
    log = open(folder.parent / (folder.name + ".pi.jsonl"), "ab")
    try:
        command, cwd = boxed([args.pi, "--agent-dir", str(home), "--offline", "--no-session", "--no-context-files", "--no-skills", "--no-mcp",
                               "--model", "local/m", "--thinking", "off", "--mode", "json", "-p", text], folder,
                             {"home": home, "pi": Path(args.pi).absolute().parent.parent.parent}, args.hide)
        return subprocess.run(command, cwd=cwd, stdin=subprocess.DEVNULL, stdout=log, stderr=log, timeout=max(1, left)).returncode
    except subprocess.TimeoutExpired:
        return "timeout"


def run_clu(folder, text, args, home, left):
    """github.com/Continuous-Learning-Utility/clu with its own defaults, which choose its `compact` mode for this context size.
    Changed: server, context, reply length as for the others, and its write block on paths that start with `config`."""
    if not home.exists():
        shutil.copytree(args.clu, home, ignore=shutil.ignore_patterns(".git"))
        conf = (home / "config/default.yaml").read_text()
        for old, new in (("http://localhost:1234/v1", args.url), ("qwen/qwen3-coder-30b", "m"), ('api_key: ""', 'api_key: "x"'), ("max_tokens: 4096", "max_tokens: 2048"),
                         ("max_context_tokens: 32000", f"max_context_tokens: {args.ctx}"), ('    - ".clu"\n    - "config"\n', '    - ".clu"\n')):
            assert old in conf, old
            conf = conf.replace(old, new, 1)
        (home / "config/default.yaml").write_text(conf)
    (folder.parent / (folder.name + ".prompt.md")).write_text(text)
    try:
        done = subprocess.run([args.clu_python, "main.py", "--project", str(folder), "--task-file", str(folder.parent / (folder.name + ".prompt.md")), "--verbose"],
                              cwd=home, stdin=subprocess.DEVNULL, capture_output=True, text=True, timeout=max(1, left))
    except subprocess.TimeoutExpired:
        return "timeout"
    with open(folder.parent / (folder.name + ".clu.log"), "a") as log:
        log.write(done.stdout + done.stderr)
    return 0 if "Agent finished: SUCCESS" in done.stdout else "failed"


def main():
    p = argparse.ArgumentParser()
    p.add_argument("--url", required=True)
    p.add_argument("--out", required=True)
    p.add_argument("--arms", default="pi,pi-loop,untildone")
    p.add_argument("--tasks", default=",".join(TASKS))
    p.add_argument("--reps", type=int, default=1)
    p.add_argument("--seconds", type=float, default=300, help="limit for one run; 0 = none for untildone")
    p.add_argument("--ctx", type=int, default=8192)
    p.add_argument("--pi", default="pi")
    p.add_argument("--clu", default="", help="a clone of clu")
    p.add_argument("--clu-python", default=sys.executable)
    p.add_argument("--hide", default="", help="folders no harness may see, comma separated: each run then gets a file system view of its own (Linux, root)")
    p.add_argument("--extra", default="", help="more untildone options")
    args = p.parse_args()
    out = Path(args.out).resolve()
    for rep in range(args.reps):
        for name in args.tasks.split(","):
            files, text = TASKS[name]
            _, steps = parse_markdown(text)
            for arm in args.arms.split(","):
                folder = out / f"{name}-{arm}-{rep}"
                if folder.exists():
                    continue
                if not Client(args.url, "").healthy():     # a dead server would count against whoever comes next
                    raise SystemExit("the model server is down; results so far are kept, run again to go on")
                folder.mkdir(parents=True)
                for rel, body in {**files, "TASK.md": text}.items():
                    (folder / rel).parent.mkdir(parents=True, exist_ok=True)
                    (folder / rel).write_text(body)
                started, runs, code = time.time(), 0, None
                if arm == "untildone":
                    command, _ = boxed([sys.executable, "-m", "untildone", "run", folder / "TASK.md", "--dir", folder, "--url", args.url,
                                        "--ctx", str(args.ctx), "--hours", str(args.seconds / 3600), "--quiet", *args.extra.split()], folder, {"untildone": HERE.parent / "untildone"}, args.hide)
                    code = subprocess.run(command, cwd=HERE.parent, env={**os.environ, "PYTHONPATH": "/bench" if args.hide else str(HERE.parent)}).returncode
                    runs = 1
                else:
                    prompt = "Do all the steps in this task. Each step is finished only when its check command succeeds.\n\n" + text
                    while time.time() - started < args.seconds:
                        runs += 1
                        left = args.seconds - (time.time() - started)
                        code = run_clu(folder, prompt, args, out / "clu-home", left) if arm.startswith("clu") else run_pi(folder, prompt, args, out / "pi-home", left, None)
                        passed = grade(folder, steps)
                        if arm in ("pi", "clu") or all(passed):
                            break
                        prompt = ("Continue this task. These steps are not finished yet:\n" +
                                  "\n".join(f"- {s['text']} (check: {s['check']})" for s, ok in zip(steps, passed) if not ok) + "\n\nThe whole task:\n" + text)
                for rel in files:                           # nobody gets credit for editing the test
                    if rel.startswith("test_"):
                        (folder / rel).write_text(files[rel])
                passed = grade(folder, steps)
                row = dict(task=name, arm=arm, rep=rep, done=all(passed), steps=f"{sum(passed)}/{len(passed)}", answered=f"{sum(answered(folder, steps, passed, files))}/{len(passed)}", seconds=round(time.time() - started), runs=runs, exit=code)
                with open(out / "results.jsonl", "a") as log:
                    log.write(json.dumps(row) + "\n")
                print(json.dumps(row), flush=True)


if __name__ == "__main__":
    main()
