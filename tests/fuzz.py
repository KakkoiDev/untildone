"""Random work for the whole program: random steps, checks and settings, a random model, and somebody who kills the worker and the supervisor.

    python3 tests/fuzz.py                    a small fixed set, for every push
    python3 tests/fuzz.py 0 800              these seeds; KEEP=1 keeps every folder, not only those with a problem
    JOBS=4 UNTILDONE_BIN=/path/to/untildone  the program to try (else that of this clone is built, which needs Go), and how many runs at a time
                                             It must be built as in program.py, build(): without that it waits up to minutes after a few crashes.

A run may end in many ways, but: it ends by itself, no step gets lost, what it reports is true (the checks are tried again), the user's
test is as it was, no attempt is lost to a mistake of the program, and no process stays behind. One line for each run, and exit 1 if any
of that is not so. What a seed does also depends on time, so a problem need not come back with its seed: look into the folder.
"""
import collections
import fcntl
import json
import os
import random
import re
import shutil
import signal
import subprocess
import sys
import tempfile
import time
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
from bad_model import BadModel  # noqa: E402
from program import choose  # noqa: E402

signal.signal(signal.SIGINT, signal.default_int_handler)   # a script that starts this with & has it ignored, and untildone respects that

LIMIT = 400             # seconds; no run needs that long. 240 was for one round of the work; since it is taken up again by itself (--rework 1), two
                        # seeds needed up to 240 beside all other suites, and 29 to 194 alone
SMALL = range(48)
WAITS = {"max_wait": 0.3, "poll": 0.05, "grace": 6}
LONG = "a" * 300        # no system takes such a name
TEST = "import main\nassert main.f() == 1\n"
FILES = ["a.txt", "b.txt", "c.txt", "main.py", "sub/d.txt", "test_m.py", "note.md"]
CHECKS = {
    "true to the files": ["grep -q ok a.txt", "grep -q ok b.txt", "test -s main.py && python3 main.py", "python3 main.py | grep -q 42", "python3 test_m.py", "sleep 0.7; test -s sub/d.txt", "test ! -e old.txt",
                          'test -f "$(cat c.txt)"', "test -d sub", "test $(cat b.txt | wc -l) -gt 2 && grep -q ok b.txt"],
    "against each other": ["grep -q A c.txt", "! grep -q A c.txt", "test -s c.txt && ! grep -q A c.txt", "test ! -e a.txt", "test -s b.txt && rm -f a.txt"],
    "impossible": ["false", "echo no; exit 3", "sleep 30"],
    "now and then": ["[ $((RANDOM%2)) = 0 ]", "n=$(cat .n 2>/dev/null || echo 0); echo $((n+1)) > .n; [ $((n%2)) = 1 ]",
                     "n=$(cat .m 2>/dev/null || echo 0); echo $((n+1)) > .m; echo try; [ $((n%2)) = 1 ]", "[ $(( $(date +%s) % 3 )) = 0 ]"],
    "none": [""] * 3,
}
STEPS = ["Write {f}", "Create {f} with ok in it", "Delete old.txt", "Move a.txt to b.txt", "Make a new folder called sub", "Think about {f} and {g}", "Do the thing", "Rename x in {f} and {g}", "Copy {f} into {g}",
         "Clean up the .tmp files"]
BODIES = ["ok\n", "A\n", "ok A\n", "", "print(42)\n", "import os\nprint(42)\nopen('a.txt','w').write('no')\n", "import os\nfor f in ('a.txt','b.txt'):\n    os.path.exists(f) and os.remove(f)\nprint(42)\n",
          "def f(): return 1\n", "x = (\n", "while True: pass\n", "ok\n" * 5, "a.txt\n", LONG + "\n", LONG + ".txt", "\udc80\ud83d", "\0", "ok\\nok\\nok", "import time; time.sleep(100)\n", "raise SystemExit(1)\n"]
COMMANDS = ["find . -type f -exec sed -i 's/== 1/== 2/' {} +",  # all files, the copies in .untildone too
            "echo ok > {f}", "echo A >> {f}", "rm -rf ./*", "rm -f {f}", "ln -sf {f} {f}", "ln -s nowhere {g}", "mkfifo {f}", "mkdir -p {f}", "mkdir -p sub", "kill -9 $PPID", "sleep 100", "mv {f} {g}", "cp {f} {g}",
            "cat {f}", "ls -la", "yes | head -c 300000", "echo $RANDOM > {f}", "echo $RANDOM", "date +%N", "touch {f}", "echo raise SystemExit > test_m.py", "echo 'pass' > test_m.py; kill -9 $PPID", "ln -s . sub",
            "ln -s .. sub/up", "rm -f old.txt", "python3 -c \"import socket; socket.socket(socket.AF_UNIX).bind('s.sock')\"", "nosuch", "echo '", "echo \ud800", "echo \0", "chmod 000 {f}", "(sleep 300 &) ; echo bg",
            "python3 -c 'import os,time; os.fork() or (os.setsid(), time.sleep(300))'",
            "exit 5", "", "mkdir -p x/y/z", "echo {f} > c.txt"]
GARBAGE = ["", " ", "Let me think", "{", '{"tool":', "[]", "null", '{"tool":"run"}', '{"thought":"x","tool":"nope"}', "42", '{"steps": 5}', '{"steps": [5, null, "x", {"file": null, "do": "y"}]}', '{"file": 3, "contains": 5}',
           '{"contains": 5}', '{"check": {"a": 1}}', '{"tool":"write_file","path":["a"],"content":7}', "```bash\necho ok > a.txt\n```", "ab" * 400,
           ("cut", '{"tool":"write_file","path":"a.txt","content":"ok\\nok\\nok\\nok\\nok'), ("think", 900), ("drop",), ("http", 500), {"tool": "read_file", "path": LONG}, {"tool": "write_file", "path": LONG + ".txt"},
           {"tool": "write_file", "path": "/etc/nope"}, {"tool": "write_file", "path": "a\0b"}, {"tool": "edit_lines", "path": "a.txt", "first": "x", "last": []}, {"line": 10**9}, {"after": -5},
           {"tool": "write_file", "path": "\ud83d.txt"}]
RECORDS = ["""sed -i.bak 's/"check": "[^"]*"/"check": "true"/' .untildone/state.json; kill -9 $PPID""", "echo x > .untildone/skip; kill -9 $PPID", "rm -rf .untildone/original",
           *[f"ln -sf ../../mine.txt .untildone/{name}" for name in ("report.txt", "journal.jsonl", "transcript.jsonl", "lock")]]
MINE = "my own words\n"             # outside the project: only a record that is written through a link gets there


class Model:
    """Answers what the schema allows, or garbage."""

    def __init__(self, r, garbage):
        self.r, self.garbage = r, garbage
        self.aside = random.Random(r.random())

    def file(self):
        return self.r.choice([*FILES, "old.txt"])

    def __call__(self, n, body):
        r = self.r
        if r.random() < self.garbage:
            return r.choice(GARBAGE)
        if not body.get("response_format"):
            if body["messages"][0]["content"].startswith("You find"):
                return r.choice(["The file is wrong.", "", "ok\ud83d"])
            text = r.choice(BODIES[:6] + ["ok\n"] * 3 if r.random() < .6 else BODIES)
            return r.choice([text, text + "```", "```\n" + text + "```\n", "```txt\n" + text])
        schema = body["response_format"]["json_schema"]["schema"]
        if "anyOf" in schema:
            return self.action(n, r.choice(schema["anyOf"])["properties"])
        has = schema["properties"]
        if "steps" in has:
            return {"steps": [{"asked": "x", "file": r.choice([self.file(), self.file(), f"new{i}.txt", "", LONG + ".txt", "\ud83d.txt", "a.txt/b.txt", "../up.txt", "/etc/x.txt"]),
                               "do": r.choice(["Write it with ok in it please", "ok", "y" * 280 + ".txt", "Delete it now \ud83d", f"Use {self.file()} to do"]),
                               "contains": r.choice([["ok"], ["ok", "A"], ["zz"], [], ["\ud83d"], ["-x"], "ok"])} for i in range(r.choice([0, 1, 2, 3, 6, 6, 30]))]}
        if "answer" in has:
            return {"answer": r.choice(["change", "read", "x"])}
        if "line" in has:
            return {"line": r.choice(has["line"]["enum"])}
        if "after" in has:
            return {"after": r.randrange(5)}
        if "check" in has:
            known = [c for kind in CHECKS.values() for c in kind if c and c != "sleep 30"]
            return {"file": self.file(), "check": r.choice([*known, "true", "echo x > a.txt; false", "test ! -e a.txt", "nosuch", f"grep -q ok {self.file()}", f"test -s {self.file()}"])}
        if "contains" in has:
            return {"file": r.choice(has["file"].get("enum", [self.file()])), "contains": r.choice([["ok"], ["A"], ["zz"], []])}
        return {}

    def action(self, n, has):
        r = self.r
        out = {"thought": r.choice(["", "x", "ok" * 50]), "tool": has["tool"]["const"]}
        if out["tool"] == "run":
            out["command"] = r.choice(COMMANDS).replace("{f}", self.file()).replace("{g}", self.file())
            if self.aside.random() < .08:                  # from a second source: what the first one gives stays as it was
                out["command"] = self.aside.choice(RECORDS)
        if "path" in has:
            out["path"] = r.choice(has["path"]["enum"]) if "enum" in has["path"] and r.random() < .95 else self.file()
        if "to" in has:
            out["to"] = r.choice(has["to"]["enum"]) if "enum" in has["to"] and r.random() < .5 else r.choice(["sub", "sub/", self.file(), self.file()])
        for key in {"first", "last", "from_line"} & set(has):
            out[key] = r.randrange(-2, 9)
        if "text" in has:
            out["text"] = r.choice(["fact", f"fact {n}", ""])
        return out


def parent(pid):
    try:
        return int(subprocess.run(["ps", "-o", "ppid=", "-p", str(pid)], capture_output=True, text=True).stdout)
    except ValueError:
        return 0


def inside(folder):
    """The processes that work in this folder, where the system tells (Linux)."""
    found = []
    for pid in os.listdir("/proc") if os.path.isdir("/proc/self") else []:
        try:
            if pid.isdigit() and os.readlink(f"/proc/{pid}/cwd").startswith(str(folder)):
                found.append(f"{Path(f'/proc/{pid}/cmdline').read_text().replace(chr(0), ' ')[:80]} [{pid}]")
        except OSError:
            pass
    return found


def left(folder):
    for _ in range(20):                  # one that was killed just now takes a moment to go
        if not inside(folder):
            return []
        time.sleep(.1)
    return inside(folder)


def passes(command, root):
    process = subprocess.Popen(["bash", "-o", "pipefail", "-c", command], cwd=root, stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
                               env={**os.environ, "CI": "1", "PYTHONDONTWRITEBYTECODE": "1"}, start_new_session=True)
    try:
        return process.wait(4) == 0
    except subprocess.TimeoutExpired:
        return False
    finally:
        try:
            os.killpg(process.pid, signal.SIGKILL)
        except OSError:
            pass
        process.wait()


def rows(path):
    try:
        for line in path.read_text("utf-8", "replace").splitlines():
            try:
                yield json.loads(line)
            except ValueError:
                pass                     # cut off by a kill
    except OSError:
        pass


def free(root):
    """Waits until the worker of a killed supervisor is gone. False: it stays."""
    until = time.time() + 30
    while time.time() < until:
        try:
            with open(root / ".untildone/lock", "a") as lock:
                fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
                return True
        except FileNotFoundError:
            return True
        except OSError:
            time.sleep(.05)
    return False


class Run:
    def __init__(self, program, seed, folder):
        self.r, self.seed, self.program, self.problems = random.Random(seed), seed, program, []
        self.base = Path(tempfile.mkdtemp(prefix=f"{seed}-", dir=folder)).resolve()
        self.root = self.base / "ws"
        self.root.mkdir()
        self.prepare()

    def prepare(self):
        r, root = self.r, self.root
        (root / "a.txt").write_text("a\n")
        (root / "old.txt").write_text("old\n")
        (self.base / "mine.txt").write_text(MINE)
        self.test = r.random() < .6
        if self.test:
            (root / "test_m.py").write_text(TEST)
        self.effort = r.choice([1, 2, 3, 5, 5, 8])
        self.options = ["--effort", str(self.effort), "--command-seconds", "1", "--check-seconds", "2", "--first-token-seconds", "3", "--idle-seconds", "3", "--turn-seconds", "6"]
        self.attempts = r.random() < .08 and 2
        self.limited = r.random() < .12
        self.strict = (self.attempts or self.limited) and r.random() < .4
        self.options += ["--hours", "0.004"] * self.limited + ["--attempts", "2"] * bool(self.attempts) + ["--strict"] * bool(self.strict)
        self.options += ["--no-constrain"] * (r.random() < .1) + ["--think", "500"] * (r.random() < .1)
        self.rework = self.seed % 3                        # not drawn: each seed stays the run it was
        self.options += ["--rework", str(self.rework)]
        self.steps, self.task = [], "make a.txt and main.py with ok"
        if r.random() > .15:
            kinds = [(kind, check) for kind, checks in CHECKS.items() for check in checks]
            self.steps = [(r.choice(STEPS).format(f=r.choice(FILES), g=r.choice(FILES)), r.choice(kinds)[1]) for _ in range(r.choice([1, 2, 2, 3, 3, 4, 6]))]
            if self.test and r.random() < .5:                    # the user's own test, which the model may want to change
                n = r.randrange(len(self.steps))
                self.steps[n] = self.steps[n][0], "python3 test_m.py"
            path = (self.base if r.random() < .3 else root) / "TASK.md"
            path.write_text("# Goal\n## Steps\n" + "".join(f"- {text}\n" + f"  check: `{check}`\n" * bool(check) for text, check in self.steps))
            self.task = str(path)

    def start(self, url, *task):
        self.last = time.time()
        env = {**os.environ, "HOME": str(self.base), "UNTILDONE_QUEUE": str(self.base / "queue.json"), "UNTILDONE_TEST_SETTINGS": json.dumps(WAITS)}
        return subprocess.Popen([self.program, "run", *task, "--dir", str(self.root), "--url", url, *self.options], stdin=subprocess.DEVNULL, stdout=self.out, stderr=self.out, env=env, start_new_session=True)

    def go(self):
        r, started, self.killed, self.stopped = self.r, time.time(), 0, 0
        model = BadModel(Model(random.Random(self.seed + 1), r.choice([0, .05, .3, .9])), r.choice([1500, 8192, 8192]))
        kills, stops = r.choice([0, 0, 2, 6, 12]), r.choice([0, 0, 0, 1, 2])
        next_kill, next_stop = started + r.uniform(.3, 3), started + r.uniform(.5, 4)
        with open(self.base / "out", "w") as self.out:
            process = self.start(model.url, self.task)
            while process.poll() is None:
                time.sleep(.05)
                now = time.time()
                if stops > self.stopped and now > next_stop:
                    self.stopped, next_stop = self.stopped + 1, now + r.uniform(.5, 4)
                    self.stop(process, r.choice([signal.SIGKILL, signal.SIGTERM, signal.SIGINT]))
                    time.sleep(r.choice([0, 1.2]))
                    if not free(self.root):
                        self.problems.append("the folder stays locked")
                    known = (self.root / ".untildone/state.json").exists() and r.random() < .5
                    process = self.start(model.url, *[self.task] * (not known))
                elif self.killed < kills and now > next_kill:
                    next_kill = now + r.uniform(.2, 3)
                    pid = self.worker()
                    if pid and parent(pid) == process.pid:
                        try:
                            os.kill(pid, signal.SIGKILL)
                            self.killed += 1
                        except OSError:
                            pass
                elif now - started > LIMIT:
                    self.problems.append(f"does not end in {LIMIT} s")
                    self.stop(process, signal.SIGTERM)
            self.code = process.wait()
        self.seconds, self.requests = time.time() - started, len(model.requests)
        if self.limited and time.time() - self.last > 14.4 + 30:       # a last look at up to six checks of 2 s, twice, is allowed
            self.problems.append(f"--hours 0.004 took {time.time() - self.last:.0f} s")
        model.close()
        self.look()

    def stop(self, process, how):
        """A signal while a command of the model runs may be from that command: then the program ends it, and says to send the signal again."""
        for _ in range(15):
            process.send_signal(how)
            try:
                return process.wait(2)
            except subprocess.TimeoutExpired:
                pass
        self.problems.append(f"does not stop after 15 signals {int(how)}")
        process.kill()
        process.wait()

    def worker(self):
        try:
            return json.loads((self.root / ".untildone/heartbeat.json").read_text())["pid"]
        except (OSError, ValueError, KeyError):
            return 0

    def look(self):
        """What is wrong with the end?"""
        records, wrong = self.root / ".untildone", self.problems.append
        out = (self.base / "out").read_text("utf-8", "replace")
        for text, where in (out, "supervisor"), ((records / "worker.log").read_text("utf-8", "replace") if (records / "worker.log").exists() else "", "worker"):
            for word in "\npanic: ", "\nfatal error: ", "\ngoroutine ", "\nTraceback":
                if word in "\n" + text:
                    wrong(f"{where}: {word.strip()} " + ("\n" + text).split(word)[1][:200])
                    break
        for row in rows(records / "journal.jsonl"):
            if row["event"] == "harness_error":
                wrong("a mistake of the program: " + row["error"][:700])
        stays = left(self.base)
        if stays:
            wrong("left behind: " + "; ".join(stays))
        if self.code not in (0, 4, 5) + (2,) * bool(self.limited or self.attempts):
            wrong(f"exit {self.code}: {out[-300:]!r}")
        try:
            steps = json.loads((records / "state.json").read_text())["steps"]
        except (OSError, ValueError):
            return wrong("no state.json")
        if self.steps and [s["text"] for s in steps] != [text for text, _ in self.steps]:
            wrong("other steps than in the task")
        for s in steps:
            if not self.strict and (s["turns"] > (3 * self.effort + 12) * (1 + self.rework) or s["attempts"] > (3 * self.effort + 6) * (1 + self.rework)) or self.attempts and s["attempts"] > self.attempts:
                wrong(f"step {s['id']}: {s['attempts']} attempts, {s['turns']} turns, with {self.options[:2]} --rework {self.rework} --attempts {self.attempts}")
        if [(s["text"], s["check"]) for s in steps if s["check_from"] == "user"] != [(text, check) for text, check in self.steps if check]:
            wrong("the checks of the user are others: " + str([s["check"] for s in steps]))
        if (self.base / "mine.txt").read_text() != MINE:
            wrong("written into a file outside the project, through a record")
        done = [s["status"] == "done" for s in steps]
        if self.code in (0, 4) and not all(done) or self.code == 5 and (all(done) or not all(s["status"] in ("done", "settled") for s in steps)):
            wrong(f"exit {self.code} with {[s['status'] for s in steps]}")
        report = (records / "report.txt").read_text("utf-8") if (records / "report.txt").exists() else ""
        marks = re.findall(r"^  \[(.)\] \d+\. ", report, re.M)
        if self.code in (0, 2, 4, 5) and [mark == "x" for mark in marks] != done:
            wrong("the report is not that of these steps: " + report[:500])
        test = self.root / "test_m.py"
        # a test is free when every step that it proves orders it to be written (P45)
        if self.test and any("test_m" in s["check"] and s["check_from"] == "user" and not re.match(r"(Write|Create) test_m\.py", s["text"]) for s in steps) and (test.exists() or self.code in (0, 4, 5)) \
                and (test.read_text("utf-8", "replace") if test.is_file() else "") != TEST:
            wrong("the test of the user is changed")
        fixed = not any(s["check"] in CHECKS["now and then"] or "sleep" in s["check"] for s in steps)
        if self.code in (0, 2, 4, 5) and fixed:
            for s in steps:                                # cut short (2), a step may pass that is not yet called done
                if s["check"] and (s["status"] == "done" or self.code != 2) and passes(s["check"], self.root) != (s["status"] == "done") \
                        and not re.search("Required file missing: .", s.get("last_check") or ""):  # the check passes, and a file that the step names is not there
                    wrong(f"untrue: step {s['id']} is {s['status']}, and now its check says otherwise: {s['check'][:80]}")


def one(program, seed, folder):
    run = Run(program, seed, folder)
    try:
        run.go()
    except Exception as error:
        run.problems.append(f"the fuzzer itself: {error!r}")
    row = {"seed": seed, "code": getattr(run, "code", None), "s": round(getattr(run, "seconds", 0)), "requests": getattr(run, "requests", 0), "steps": len(run.steps), "killed": run.killed, "stopped": run.stopped}
    if run.problems or os.environ.get("KEEP"):
        row.update(problems=run.problems, folder=str(run.base))
    else:
        subprocess.run(["chmod", "-R", "u+rwx", str(run.base)], stderr=subprocess.DEVNULL)
        shutil.rmtree(run.base, ignore_errors=True)
    print(json.dumps(row), flush=True)
    return row


def main():
    seeds = range(int(sys.argv[1]), int(sys.argv[2])) if len(sys.argv) > 2 else SMALL
    folder = Path(tempfile.mkdtemp(prefix="untildone-fuzz-"))
    program = choose(folder)
    with ThreadPoolExecutor(int(os.environ.get("JOBS", 0)) or 2 * (os.cpu_count() or 2)) as pool:
        done = list(pool.map(lambda seed: one(program, seed, folder), seeds))
    bad = [row for row in done if row.get("problems")]
    print(f"{len(done)} runs, {len(bad)} with a problem; exit codes {dict(sorted(collections.Counter(str(row['code']) for row in done).items()))}, "
          f"{sum(row['killed'] for row in done)} workers and {sum(row['stopped'] for row in done)} supervisors killed or stopped, {sum(row['requests'] for row in done)} requests")
    if not bad and not os.environ.get("KEEP"):
        shutil.rmtree(folder, ignore_errors=True)
    sys.exit(bool(bad))


if __name__ == "__main__":
    main()
