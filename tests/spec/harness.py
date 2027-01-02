"""What the tests of the contract share. Nothing here imports untildone: only the command, a fake model server and files."""
import json
import os
import re
import shutil
import shlex
import signal
import subprocess
import sys
import tempfile
import time
import unittest
from pathlib import Path

HERE = Path(__file__).resolve().parent
CLONE = HERE.parent.parent
sys.path.insert(0, str(HERE))
from fake_model import FakeModel  # noqa: E402

BIN = os.environ.get("UNTILDONE_BIN") or sys.exit("Run the tests with python3 tests/spec/run.py, which builds the program, or set UNTILDONE_BIN.")
SLOW = bool(os.environ.get("UNTILDONE_SPEC_SLOW"))
TEST_BIN = shlex.split(os.environ.get("UNTILDONE_TEST_BIN", ""))        # built for tests: it takes UNTILDONE_TEST_SETTINGS; run.py finds out

WRITE = {"thought": "", "tool": "write_file", "path": "out.txt", "content": "ok\n"}
LOOK = {"thought": "", "tool": "read_file", "path": "a.txt"}


def shell(command):
    return {"thought": "", "tool": "run", "command": command}


def alive(pid):
    """A dead process that nobody has collected yet (Z) does not count."""
    shown = subprocess.run(["ps", "-o", "stat=", "-p", str(pid)], capture_output=True, text=True).stdout.strip()
    return bool(shown) and not shown.startswith("Z")


def proves(*promises):
    """The numbers of the promises in SPEC.md that this test proves."""
    def mark(test):
        test.proves = promises
        return test
    return mark


def aside_from(*rules):
    """The test is about something else than these rules, which would change how its runs end. `to-the-end`: the model server of the tests has
    a window of 8192, too small to try the rules of a task, so a right program ends as UNPROVEN and not as SUCCESS. `beside-lists`: the test counts
    the rules of its task, or the questions about them, as they were before the sentences beside a list were rules too (P726); its task has such a
    sentence. Marked on 2027-01-03 and not rewritten: whether these numbers are changed is for the owner to say."""
    def mark(test):
        test.not_about = rules
        return test
    return mark


SHOWN = [m["content"] for m in json.loads((CLONE / "internal/worker/shown.json").read_text("utf-8"))]


def work(body):
    """The messages of the work itself: after the system message, and after the turns of other work that a model that thinks is shown before
    its own (P1152). Those have a task, a step and results of their own, which are not the ones of the test."""
    rest = body["messages"][1:]
    return rest[len(SHOWN):] if [m["content"] for m in rest[:len(SHOWN)]] == SHOWN else rest


def head(body):
    """The message that says what to do."""
    return work(body)[0]["content"]


def kind(body):
    """What a request asks for, told by its schema: action, plan, words, command, answer, line, after; or text (a file, a line, a sentence)."""
    schema = body.get("response_format", {}).get("json_schema", {}).get("schema")
    if not schema:
        return "text"
    if "anyOf" in schema:
        return "action"
    return {"steps": "plan", "contains": "words", "check": "command"}.get(schema["required"][-1], schema["required"][-1])


def wants_file(body, name=""):
    """Is this the request for the content of a file (of this one), in a conversation of its own (8.4)?"""
    return body["messages"][0]["content"].startswith("You write one file") and (not name or any(f"content of {name}." in m["content"] for m in body["messages"]))


def step_of(body):
    found = re.search(r"YOUR STEP NOW \((\d+)\)", head(body))
    return int(found.group(1)) if found else 0


def offered(body):
    """{tool: its properties} of a request."""
    return {o["properties"]["tool"]["const"]: o["properties"] for o in body["response_format"]["json_schema"]["schema"]["anyOf"]}


class Case(unittest.TestCase):
    """A project folder `ws` with one file a.txt, a home of its own, and the command."""
    not_about = ()    # rules that no test of the class is about, see aside_from

    def setUp(self):
        signal.signal(signal.SIGINT, signal.default_int_handler)             # tests that run in the background or with nohup ignore them, and
        signal.signal(signal.SIGHUP, signal.SIG_DFL)                         # what they start would inherit that
        self.temp = tempfile.TemporaryDirectory(ignore_cleanup_errors=True) if sys.version_info >= (3, 10) else tempfile.TemporaryDirectory()
        self.base = Path(self.temp.name).resolve()
        self.root, self.home = self.base / "ws", self.base / "home"
        self.root.mkdir()
        self.home.mkdir()
        self.put("a.txt", "a\n")
        self.env = {k: v for k, v in os.environ.items() if not k.startswith(("UNTILDONE_", "XDG_"))}     # GitHub sets XDG_CONFIG_HOME: the settings of a test would be looked for there
        self.env["PATH"] = os.pathsep.join(d for d in self.env.get("PATH", "").split(os.pathsep) if not (d and os.path.exists(os.path.join(d, "blood"))))
        # Where Blood is installed only Blood may be written (P141). The tests of that bring a stand-in; all others are the same on every machine.
        self.env.update(HOME=str(self.home), UNTILDONE_QUEUE=str(self.base / "line/queue.json"))
        self.models, self.started, self.out, self.bin = [], [], "", [BIN]

    def tearDown(self):
        for proc in self.started:
            if proc.poll() is None:
                proc.send_signal(signal.SIGINT)                              # one SIGTERM is not enough while a command runs
                try:
                    proc.wait(15)
                except subprocess.TimeoutExpired:
                    proc.kill()
                    proc.wait()
            if proc.stdout:
                proc.stdout.close()
        for model in self.models:
            model.close()
        self.temp.cleanup()

    # ---- files ---------------------------------------------------------------------------------------------------
    def put(self, name, text):
        (self.root / name).parent.mkdir(parents=True, exist_ok=True)
        (self.root / name).write_text(text, "utf-8")

    def text(self, name):
        return (self.root / name).read_text("utf-8")

    def there(self, *names):
        return [(self.root / name).exists() for name in names]

    def steps(self, text, goal="A goal"):
        """TASK.md from `text`, one line per step: `what | check`."""
        rows = [line.partition(" | ") for line in text.strip().splitlines()]
        self.put("TASK.md", f"# {goal}\n\n## Steps\n" + "".join(f"- [ ] {what.strip()}\n" + (f"  check: `{check.strip()}`\n" if check else "") for what, _, check in rows))

    def journal(self, event=None, folder=None):
        path = (folder or self.root) / ".untildone/journal.jsonl"
        rows = []
        for line in path.read_text("utf-8").splitlines() if path.exists() else []:
            try:
                rows.append(json.loads(line))
            except ValueError:
                pass
        return [r for r in rows if event in (None, r["event"])]

    def state(self, folder=None):
        return json.loads(((folder or self.root) / ".untildone/state.json").read_text("utf-8"))

    def worker_pid(self):
        try:
            return json.loads((self.root / ".untildone/heartbeat.json").read_text()).get("pid")
        except (OSError, ValueError):
            return None

    # ---- running -------------------------------------------------------------------------------------------------
    def settings(self, **settings):
        """Takes the program that was built for tests, and gives it settings that have no option: the times and limits of the configuration
        (internal/task/state.go), `memory`: bytes in this machine, `clock`: a file with the seconds by which the clock is wrong, `second`: how long
        a second of waiting for the server is."""
        if not TEST_BIN:
            self.skipTest("needs a program built for tests: UNTILDONE_TEST_BIN, see run.py")
        self.bin = TEST_BIN
        self.env["UNTILDONE_TEST_SETTINGS"] = json.dumps(settings)

    def in_minutes_or_with(self, **settings):
        """With UNTILDONE_SPEC_SLOW=1 the test waits as long as the promise says, which takes minutes. Else with these settings."""
        if not SLOW:
            self.settings(**settings)

    def asks_first(self):
        """The model is asked for an action in every turn, also in the first one of a step that makes one file (the rule straight-to-file, 8.3): for a
        test whose script says what the model does first."""
        self.env["UNTILDONE_WITHOUT"] = "straight-to-file"

    def model(self, script, **options):
        """A script that answers WRITE need not care whether it is asked for the action or, at once, for the file: then it gives the content."""
        def said(n, body):
            what = script(n, body)
            if isinstance(what, dict) and "content" in what and what.get("tool") == "write_file" and wants_file(body, what["path"]):
                return f"```\n{what['content']}```"
            return what
        self.models.append(FakeModel(said, **options))
        return self.models[-1]

    def safe(self, args, env):
        """A command that needs a model and is told no server asks a port where nothing listens. Without this a test once used the real Ollama of
        the person, and the second big model that it loaded broke a measurement."""
        words = [str(a) for a in args]
        told = "UNTILDONE_URL" in env or any(w.split("=")[0] in ("--url", "-n", "--dry-run", "-h", "--help") for w in words)
        asks = words[:1] in (["run"], ["rework"], ["plan"], ["draft"], ["bench"]) or words[:2] == ["queue", "run"]
        files = [self.home / ".config/untildone/config", *self.base.rglob("untildone.conf"), *self.base.rglob(".untildone/state.json")]
        if told or not asks or any(f.is_file() and re.search(r"url\W+http", f.read_text(errors="replace")) for f in files):
            return env
        return {**env, "UNTILDONE_URL": "http://127.0.0.1:9/v1"}

    def start(self, *args, cwd=None, **options):
        options = {"stdout": subprocess.PIPE, "stderr": subprocess.STDOUT, "stdin": subprocess.DEVNULL, "env": self.env, **options}
        if aside := getattr(getattr(self, self._testMethodName), "not_about", self.not_about):
            env = options["env"]
            options["env"] = {**env, "UNTILDONE_WITHOUT": ",".join(filter(None, [env.get("UNTILDONE_WITHOUT", ""), *aside]))}
        options["env"] = self.safe(args, options["env"])
        self.started.append(subprocess.Popen([*self.bin, *map(str, args)], cwd=cwd or self.root, **options))
        return self.started[-1]

    def ended(self, proc, seconds):
        """Its exit code; when it does not end, the failure says what it was doing."""
        try:
            return proc.wait(seconds)
        except subprocess.TimeoutExpired:
            beat = self.root / ".untildone/heartbeat.json"
            self.fail(f"still there after {seconds} s; heartbeat {beat.read_text() if beat.exists() else 'none'}; journal {self.journal()[-5:]}")

    def cli(self, *args, limit=90, typed=None, **options):
        """(exit code, everything it printed). Runs in the project folder. `typed`: what comes through stdin."""
        proc = self.start(*args, **({} if typed is None else {"stdin": subprocess.PIPE}), **options)
        out = proc.communicate(None if typed is None else typed.encode(), timeout=limit)[0]
        self.out = (out or b"").decode("utf-8", "replace")
        return proc.returncode, self.out

    def options(self, *extra):
        """Short waiting times, and an end if something goes wrong. Later options win."""
        return ["--url", self.models[-1].url, "--hours", "0.03", "--first-token-seconds", "3", "--idle-seconds", "3", "--turn-seconds", "8", *extra]

    def run_task(self, script, *extra, task="make out.txt say ok", check="grep -q ok out.txt", limit=150, server=None):
        """`untildone run` to its end. task=None continues; task="TASK.md" uses the file that `steps` wrote. Returns the exit code."""
        self.model(script, **(server or {}))
        what = ([task] if task else []) + (["--check", check] if check and task and task != "TASK.md" else [])
        code, _ = self.cli("run", *what, *self.options(*extra), limit=limit)
        return code

    @property
    def requests(self):
        return self.models[-1].requests

    def wait_for(self, what, seconds=20, why="it did not happen"):
        until = time.monotonic() + seconds
        while time.monotonic() < until:
            if what():
                return
            time.sleep(0.05)
        self.fail(f"{why} within {seconds} s")

    def again(self):
        """The folder as it was at the start."""
        shutil.rmtree(self.root / ".untildone", ignore_errors=True)
        (self.root / "out.txt").unlink(missing_ok=True)
