"""Each test is one way an unattended agent fails, against a fake model that fails that way every time.

Run: python3 -m unittest discover -s tests   (standard library only, about 30 s)
"""
import errno
import hashlib
import json
import shutil
import os
import signal
import subprocess
import sys
import tempfile
import threading
import time
import unittest
from pathlib import Path
from unittest import mock

HERE = Path(__file__).resolve().parent
sys.path[:0] = [str(HERE.parent), str(HERE)]
from bad_model import BadModel  # noqa: E402
import untildone.cli as cli
import untildone.supervisor as sup
from untildone import actions  # noqa: E402
from untildone.kept import Kept  # noqa: E402
from untildone.llm import Reply, repetition  # noqa: E402
from untildone.supervisor import stay_awake  # noqa: E402
from untildone.task import Store, parse_markdown  # noqa: E402
from untildone.tasklist import Queue  # noqa: E402
from untildone.worker import Conversation  # noqa: E402
from untildone.workspace import Workspace  # noqa: E402

WRITE = {"thought": "", "tool": "write_file", "path": "out.txt", "content": "ok\n"}
LOOK = {"thought": "", "tool": "read_file", "path": "a.txt"}


class Case(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.root = Path(self.temp.name) / "ws"
        self.root.mkdir()
        (self.root / "a.txt").write_text("a\n")

    def tearDown(self):
        self.temp.cleanup()

    def command(self, model, *extra, task="make out.txt say ok", check="grep -q ok out.txt"):
        return [sys.executable, "-m", "untildone", "run", *([task] if task else []), *(["--check", check] if check else []), "--dir",
                str(self.root), "--url", model.url, "--hours", "0.02", "--first-token-seconds", "2", "--idle-seconds", "2",
                "--turn-seconds", "6", *extra]

    def go(self, script, *extra, n_ctx=8192, limit=60, **kw):
        model = BadModel(script, n_ctx)
        try:
            done = subprocess.run(self.command(model, *extra, **kw), cwd=HERE.parent, capture_output=True, text=True, timeout=limit)
        finally:
            model.close()
        self.out, self.model, self.store = done.stdout + done.stderr, model, Store(self.root)
        return done.returncode

    def events(self, name):
        return [r for r in self.store.journal() if r["event"] == name]


class Prepare(Case):
    """draft and check: the way to a TASK.md that the harness can use."""

    def cli(self, *args):
        done = subprocess.run([sys.executable, "-m", "untildone", *args, "--dir", str(self.root)], cwd=HERE.parent, capture_output=True, text=True, timeout=60)
        return done.returncode, done.stdout + done.stderr

    def test_a_draft_has_steps_and_only_usable_checks(self):
        def script(n, body):
            if "Which files must" in body["messages"][1]["content"] or "Go through the task" in body["messages"][1]["content"]:
                return {"steps": [{"file": "out.txt", "do": "Write out.txt with ok"}, {"file": "b.sh", "do": "Write b.sh"},
                                  {"file": "it.py", "do": "Say it's fine", "contains": ["it's", "def f',"]}]}
            if "STEP\nWrite b.sh" in body["messages"][1]["content"]:
                return {"file": "b.sh", "check": "bash b.sh | grep -q 3"}
            return {"file": "a.txt", "check": ["test -s a.txt", "echo x > a.txt; false", "nosuchcommand out.txt", "grep -q ok out.txt"][min(n - 1, 3)]}
        model = BadModel(script)
        try:
            code, out = self.cli("draft", "Make two files", "--url", model.url)
        finally:
            model.close()
        self.assertEqual(code, 0, out)
        goal, steps = parse_markdown((self.root / "TASK.md").read_text())
        self.assertEqual(goal, "Make two files")
        self.assertEqual(steps, [{"text": "Write out.txt with ok", "check": "grep -q ok out.txt"}, {"text": "Write b.sh", "check": "bash b.sh | grep -q 3"},
                                 {"text": "Write it.py: Say it's fine", "check": """grep -qiF -- 'it'"'"'s' it.py && grep -qiF -- 'def f' it.py && python3 -m py_compile it.py"""}])
        self.assertFalse((self.root / ".untildone").exists())
        self.assertEqual(self.cli("check")[0], 0)
        self.assertEqual(self.cli("draft", "again")[0], 3)            # never over an existing file

    def test_the_template_is_ready_to_run(self):
        self.assertEqual(self.cli("draft")[0], 0)
        code, out = self.cli("check")
        self.assertEqual((code, "2 steps, ready to run" in out), (0, True), out)

    def test_a_missing_server_or_model_is_said_at_once(self):
        code, out = self.cli("run", "x", "--url", "http://127.0.0.1:9/v1", "--hours", "0.0005")
        self.assertEqual(code, 2)
        self.assertIn("No model server answers", out)
        model = BadModel(lambda n, body: ("http", 404))
        try:
            code, out = self.cli("run", "x", "--url", model.url, "--model", "nope")
        finally:
            model.close()
        self.assertEqual(code, 3)
        self.assertIn("model 'nope' is not on this server", out)

    def test_a_task_file_that_is_not_there_is_said_at_once(self):
        code, out = self.cli("run", "NIGHT.md", "--url", "http://127.0.0.1:9/v1")
        self.assertEqual((code, "NIGHT.md does not exist" in out), (3, True), out)

    def test_check_finds_what_would_go_wrong_at_night(self):
        (self.root / "TASK.md").write_text("Goal\n## Steps\n- a\n  check: `test -s a.txt`\n- b\n  check: `grep -q 'x out.txt`\n- c\n  check: `grepp x`\n- d\n- e\n  check: `test -f e.txt`\n")
        code, out = self.cli("check")
        self.assertEqual(code, 1)
        for words in ("already passes", "unexpected EOF", "command not found", "the model will propose one", "ok, but weak", "5 steps, 3 with a problem"):
            self.assertIn(words, out)


class Line(Case):
    """The queue: one task must never keep the others waiting for ever, and a stop must never lose anything."""

    def queue(self, *args, wait=True):
        env = {**os.environ, "UNTILDONE_QUEUE": str(self.root / "line/queue.json")}
        proc = subprocess.Popen([sys.executable, "-m", "untildone", "queue", *args], cwd=HERE.parent, env=env, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True)
        if not wait:
            return proc
        out = proc.communicate(timeout=100)[0]
        return proc.returncode, out

    def tasks(self, *names):
        for name in names:
            (self.root / name).mkdir()
            (self.root / name / "TASK.md").write_text(f"{name}\n## Steps\n- write out.txt for {name}\n  check: `grep -q ok out.txt`\n")
            self.assertEqual(self.queue("add", str(self.root / name / "TASK.md"))[0], 0)

    def test_a_task_without_an_answer_lets_the_others_go_first(self):
        self.tasks("stuck", "easy")
        seen = []

        def script(n, body):
            easy = "for easy" in body["messages"][1]["content"]
            seen.append("easy" if easy else "stuck")
            time.sleep(0.05)
            return WRITE if easy or "easy" in seen else {"thought": "", "tool": "run", "command": f"echo {n}"}
        model = BadModel(script)
        try:
            code, out = self.queue("run", "--slice", "0.002", "--url", model.url, "--quiet", "--strict")
        finally:
            model.close()
        self.assertEqual(code, 0, out)
        self.assertEqual([k for k, _ in __import__("itertools").groupby(seen)], ["stuck", "easy", "stuck"])
        self.assertIn("2/2 tasks finished", out)

    def test_adding_while_it_runs_and_continuing_after_a_stop(self):
        self.tasks("one")

        def script(n, body):
            time.sleep(1.5)
            return WRITE
        model = BadModel(script)
        try:
            proc = self.queue("run", "--url", model.url, "--quiet", wait=False)
            time.sleep(1.2)
            self.tasks("two")
            proc.send_signal(signal.SIGINT)
            self.assertEqual(proc.wait(30), 130)
            code, out = self.queue("run", "--url", model.url, "--quiet")
        finally:
            model.close()
            proc.stdout.close()
        self.assertEqual(code, 0, out)
        self.assertIn("2/2 tasks finished", out)

    def test_the_queue_can_be_stopped_from_elsewhere(self):
        self.assertEqual(self.queue("stop")[0], 0)            # nothing runs
        self.tasks("one")

        def script(n, body):
            time.sleep(1.5)
            return WRITE
        model = BadModel(script)
        try:
            proc = self.queue("run", "--url", model.url, "--quiet", wait=False)
            time.sleep(1.5)
            self.assertEqual(self.queue("stop")[0], 0)
            self.assertEqual(proc.wait(5), 130)
            self.assertIn("waiting", self.queue()[1])
            code, out = self.queue("run", "--url", model.url, "--quiet")
        finally:
            model.close()
            proc.stdout.close()
        self.assertEqual(code, 0, out)

    def test_an_urgent_task_goes_first(self):
        line = Queue(self.root / "q.json")
        line.add("a", "/a")
        line.add("b", "/b", first=True)
        self.assertEqual(line.next()["task"], "b")

    def test_a_mac_is_kept_awake(self):
        """With a stand-in for caffeinate: this has not run on a real Mac."""
        fake = self.root / "caffeinate"
        fake.write_text(f"#!/bin/sh\necho \"$@\" > {self.root}/called\n")
        fake.chmod(0o755)
        with mock.patch.dict(os.environ, {"PATH": f"{self.root}:{os.environ['PATH']}"}):
            self.assertTrue(stay_awake("darwin"))
            self.assertFalse(stay_awake("linux"))
        for _ in range(50):
            if (self.root / "called").exists() and (self.root / "called").read_text():
                break
            time.sleep(0.1)
        self.assertEqual((self.root / "called").read_text().split(), ["-i", "-s", "-w", str(os.getpid())])

    def test_mistakes_show_at_once(self):
        self.assertEqual(self.queue("add", "nothere.md")[0], 3)
        self.assertEqual(self.queue("add", "Write a haiku in haiku.md", "--dir", str(self.root))[0], 0)
        self.assertEqual(self.queue("run", "--sliec", "2")[0], 2)


class Loops(Case):
    def test_same_action_forever_is_refused_then_a_fresh_conversation_gets_out(self):
        def script(n, body):
            return WRITE if "EARLIER ATTEMPTS" in body["messages"][1]["content"] else LOOK
        self.assertEqual(self.go(script), 0, )
        self.assertTrue(self.events("repeat_refused"))
        self.assertEqual(len(self.events("attempt_over")), 1)

    def test_a_refused_tool_cannot_be_sampled_next_turn(self):
        self.go(lambda n, body: LOOK if n < 2 else WRITE)
        offered = [o["properties"]["tool"]["const"] for o in self.model.requests[2]["response_format"]["json_schema"]["schema"]["anyOf"]]
        self.assertNotIn("read_file", offered)
        self.assertIn("write_file", offered)

    def test_flip_flopping_between_two_versions_is_not_progress(self):
        def script(n, body):
            if "EARLIER ATTEMPTS" in body["messages"][1]["content"]:
                return WRITE
            return {**WRITE, "content": "one\n" if n % 2 else "two\n"}
        self.assertEqual(self.go(script), 0)
        self.assertIn("without any new result", self.events("attempt_over")[0]["why"])

    def test_repeating_text_is_cut_while_it_streams(self):
        self.assertEqual(self.go(lambda n, body: ("forever", "didn' ") if n < 2 else WRITE), 0)
        self.assertEqual([r["cut"] for r in self.events("no_action")], ["repetition"] * 2)


class Stalls(Case):
    def test_no_first_token(self):
        self.assertEqual(self.go(lambda n, body: ("hang",) if n < 1 else WRITE), 0)
        self.assertEqual(self.events("no_first_token")[0]["next_wait_s"], 4)

    def test_silence_in_the_middle_of_a_reply(self):
        self.assertEqual(self.go(lambda n, body: ("stall", '{"thought":"I') if n < 1 else WRITE), 0)
        self.assertEqual(self.events("no_action")[0]["cut"], "stall")

    def test_server_errors_and_dropped_connections(self):
        self.assertEqual(self.go(lambda n, body: [("http", 500), ("drop",), WRITE][min(n, 2)]), 0)
        self.assertEqual(len(self.events("server_error")), 2)

    def test_replies_in_a_strange_shape(self):
        self.assertEqual(self.go(lambda n, body: ("think", "x") if n > 9 else [["a", "list"], WRITE][min(n, 1)]), 0)
        self.assertFalse(self.events("worker_restart"))
        self.assertIn("not a chat reply", self.events("server_error")[0]["error"])

    def test_a_command_that_never_ends(self):
        script = lambda n, body: {"thought": "", "tool": "run", "command": "sleep 600 & cat; sleep 600"} if n < 1 else WRITE
        self.assertEqual(self.go(script, "--command-seconds", "2"), 0)
        self.assertIn("stopped after 2s", json.dumps(self.model.requests[1]["messages"]))

    def test_worker_killed_again_and_again(self):
        """kill -9 the worker during its replies; the work continues from the state file."""
        def script(n, body):
            time.sleep(0.4)
            k = body["messages"][1]["content"].split("YOUR STEP NOW (")[1][0]
            return {**WRITE, "path": f"{k}.txt"}
        (self.root / "TASK.md").write_text("# Six files\n## Steps\n" + "".join(f"- write {k}.txt\n  check: `test -s {k}.txt`\n" for k in range(1, 7)))
        kills, stop = [], threading.Event()

        def killer():
            while not stop.wait(1.3):
                try:
                    pid = json.loads((self.root / ".untildone/heartbeat.json").read_text())["pid"]
                    os.kill(pid, signal.SIGKILL)
                    kills.append(pid)
                except (OSError, ValueError, KeyError):
                    pass
        threading.Thread(target=killer, daemon=True).start()
        try:
            code = self.go(script, task=str(self.root / "TASK.md"), check="")
        finally:
            stop.set()
        self.assertEqual(code, 0, self.out)
        self.assertGreaterEqual(len(self.events("worker_restart")), 1)

    def test_a_file_called_json_py_does_not_stop_the_worker(self):
        # Python imports from the current folder first; the harness runs in the folder where the model writes
        def script(n, body):
            return {"thought": "", "tool": "run", "command": ["echo 'x = 1' | tee json.py re.py subprocess.py; kill -9 $PPID", "echo ok > out.txt"][min(n, 1)]}
        model = BadModel(script)
        try:
            done = subprocess.run([sys.executable, "-c", f"import sys; sys.path.insert(0, {str(HERE.parent)!r}); from untildone.cli import main; sys.exit(main())",
                                   *self.command(model)[3:]], cwd=self.root, capture_output=True, text=True, timeout=60)
        finally:
            model.close()
        self.assertEqual(done.returncode, 0, done.stdout + done.stderr)

    def test_closing_the_terminal_does_not_stop_the_work(self):
        """SIGHUP to the whole session and a dead output, as when a terminal window closes. No time limit is set."""
        def script(n, body):
            time.sleep(0.5)
            return LOOK if n < 5 else WRITE
        proc = subprocess.Popen(self.command(BadModel(script), "--hours", "0"), cwd=HERE.parent, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, start_new_session=True)
        time.sleep(2.5)
        proc.stdout.close()
        os.killpg(proc.pid, signal.SIGHUP)
        self.assertEqual(proc.wait(60), 0)
        self.assertEqual(json.loads((self.root / ".untildone/state.json").read_text())["config"]["deadline"], 1e12)

    def test_frozen_worker_is_replaced(self):
        """SIGSTOP: alive, but doing nothing. Only the broken promise in the heartbeat shows it."""
        model = BadModel(lambda n, body: ("hang",) if n < 1 else WRITE)
        command = self.command(model)
        code = f"import untildone.cli as c, untildone.supervisor as s; old=s.Supervisor.__init__\ndef new(self,st,cfg,say=print):\n cfg.update(grace=1); old(self,st,cfg,say)\ns.Supervisor.__init__=new; raise SystemExit(c.main({command[3:]!r}))"
        proc = subprocess.Popen([sys.executable, "-c", code], cwd=HERE.parent, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True)
        try:
            for _ in range(100):
                time.sleep(0.1)
                beat = self.root / ".untildone/heartbeat.json"
                if model.requests and beat.exists() and json.loads(beat.read_text()).get("pid"):
                    break
            os.kill(json.loads(beat.read_text())["pid"], signal.SIGSTOP)
            out, _ = proc.communicate(timeout=45)
        finally:
            proc.kill()
            model.close()
        self.assertEqual(proc.returncode, 0, out)
        self.assertIn("no sign of life", out)

    def test_interrupted_run_continues(self):
        model = BadModel(lambda n, body: ("hang",))
        proc = subprocess.Popen(self.command(model, "--first-token-seconds", "60"), cwd=HERE.parent, stdout=subprocess.DEVNULL)
        while not model.requests:
            time.sleep(0.05)
        proc.terminate()
        self.assertEqual(proc.wait(timeout=10), 130)
        model.close()
        self.assertEqual(self.go(lambda n, body: WRITE, task="", check=""), 0)


class Hesitation(Case):
    def test_a_model_that_always_thinks_long_still_gets_to_act(self):
        """Cutting every turn at the same length would stop it for ever."""
        for inline in (False, True):
            (self.root / "out.txt").unlink(missing_ok=True)
            shutil.rmtree(self.root / ".untildone", ignore_errors=True)
            self.assertEqual(self.go(lambda n, body: ("slow-thinker", 5000, WRITE, inline)), 0, self.out)
            self.assertIn("thinking", {r["cut"] for r in self.events("no_action")})

    def test_a_cut_thought_is_given_back(self):
        """A model that thinks without end on a server that cannot stop it: it acts once it is shown its own thought."""
        def script(n, body):
            return WRITE if "You have thought enough:\nHmm" in body["messages"][-1]["content"].replace("50 ", "") or "maybe option" in body["messages"][-1]["content"] else ("think", 200_000)
        self.assertEqual(self.go(script), 0)

    def test_the_log_names_the_model(self):
        self.go(lambda n, body: WRITE, "--model", "tiny-1")
        self.assertEqual(self.events("worker_start")[0]["model"], "tiny-1")
        self.assertIn("model tiny-1", self.out)

    def test_thinking_without_acting_is_cut(self):
        self.assertEqual(self.go(lambda n, body: ("think", 200_000) if n < 2 else WRITE), 0)
        self.assertEqual([r["cut"] for r in self.events("no_action")], ["thinking"] * 2)
        self.assertLess(max(r["thinking"] for r in self.events("no_action")), 2000)

    def test_prose_empty_and_broken_replies(self):
        replies = ["I will now create the file for you!", "", '{"tool": "write_file", "path"', WRITE]
        self.assertEqual(self.go(lambda n, body: replies[min(n, 3)]), 0)
        self.assertEqual(len(self.events("no_action")), 3)

    def test_done_is_not_offered_when_there_is_a_check(self):
        self.go(lambda n, body: WRITE)
        tools = [o["properties"]["tool"]["const"] for o in self.model.requests[0]["response_format"]["json_schema"]["schema"]["anyOf"]]
        self.assertNotIn("done", tools)
        self.assertNotIn("note", tools)


class Stopping(Case):
    def test_claiming_done_does_not_finish(self):
        self.assertEqual(self.go(lambda n, body: {"thought": "all complete", "tool": "done"} if n < 3 else WRITE), 0)
        self.assertEqual((self.root / "out.txt").read_text(), "ok\n")

    def test_it_stops_the_moment_the_check_passes(self):
        self.assertEqual(self.go(lambda n, body: WRITE), 0)
        self.assertEqual(len(self.model.requests), 1)

    def test_impossible_task_ends_as_not_finished(self):
        self.assertEqual(self.go(lambda n, body: {**WRITE, "content": f"{n}\n"}, "--attempts", "2", "--turns", "3"), 2)
        self.assertEqual(self.store.state["status"], "incomplete")
        self.assertIn("incomplete: 0/1", self.out)

    def test_a_finished_step_that_breaks_later_is_reopened(self):
        # the first check is slow, so it is not watched after every change: the final round has to find it
        (self.root / "TASK.md").write_text("Two files\n## Steps\n1. a says one\n   check: `sleep 3.1; grep -q one a.txt`\n2. b says two\n   check: `grep -q two b.txt`\n")

        def script(n, body):
            return [{**WRITE, "path": "a.txt", "content": "one\n"},
                    {"thought": "", "tool": "run", "command": "echo two > b.txt; echo broken > a.txt"},
                    {**WRITE, "path": "a.txt", "content": "one\n"}][min(n, 2)]
        self.assertEqual(self.go(script, task=str(self.root / "TASK.md"), check=""), 0, )
        self.assertEqual([r["step"] for r in self.events("regressed")], [1])

    def test_finished_work_that_a_later_step_destroys_comes_back(self):
        (self.root / "TASK.md").write_text("x\n## Steps\n1. a says one\n   check: `grep -q one a.txt`\n2. b says two\n   check: `grep -q two b.txt`\n")

        def script(n, body):
            if "YOUR STEP NOW (1)" in body["messages"][1]["content"]:
                return {**WRITE, "path": "a.txt", "content": "one\n"}
            if "EARLIER ATTEMPTS" in body["messages"][1]["content"]:
                return {**WRITE, "path": "b.txt", "content": "two\n"}
            return {"thought": "", "tool": "run", "command": f"echo {n} > a.txt; echo {n} > c.txt"}
        self.assertEqual(self.go(script, "--turns", "3", task=str(self.root / "TASK.md"), check=""), 0)
        self.assertIn("BROKE finished work", json.dumps([r["messages"] for r in self.model.requests]))
        self.assertEqual((self.root / "a.txt").read_text(), "one\n")
        self.assertTrue(self.events("finished_work_restored"))
        self.assertFalse(self.events("regressed"))

    def test_the_next_attempt_starts_from_the_farthest_version(self):
        (self.root / "test_x.py").write_text("t = open('out.txt').read()\nassert 'one' in t\nassert 'two' in t\nassert 'three' in t\n")
        texts = ["one", "one two", "nothing", "one", "none at all"]

        def script(n, body):
            if "response_format" not in body:
                return "```\nzero\n```"
            if "EARLIER ATTEMPTS" in body["messages"][1]["content"]:
                self.seen = body["messages"][1]["content"]
                return {**WRITE, "content": "one two three\n"}
            return {**WRITE, "content": texts[min(n, 4)] + "\n"}
        self.assertEqual(self.go(script, "--turns", "5", check="python3 test_x.py", task="make the file right"), 0)
        self.assertIn("--- out.txt\none two\n", self.seen)
        self.assertEqual([r["score"][2] for r in self.events("farther")], [3, 4])

    def test_other_versions_of_a_file_are_drawn_and_the_check_chooses(self):
        def script(n, body):
            if "response_format" in body:
                return {"thought": "", "tool": "write_file", "path": "out.txt"}
            return "```\n" + ("ok" if body["temperature"] > 0.7 else "no") + "\n```"
        self.assertEqual(self.go(script), 0)
        self.assertEqual([r["check"] for r in self.events("version")][-1], True)

    def test_contradicting_checks_are_reported_while_the_work_goes_on(self):
        (self.root / "TASK.md").write_text("x\n## Steps\n1. one\n   check: `grep -q one a.txt`\n2. two\n   check: `grep -q two a.txt`\n")

        def script(n, body):
            word = "one" if "YOUR STEP NOW (1)" in body["messages"][1]["content"] else "two"
            return {**WRITE, "path": "a.txt", "content": word + "\n"}
        self.assertEqual(self.go(script, "--strict", "--hours", "0.007", task=str(self.root / "TASK.md"), check=""), 2)
        self.assertIn("contradict", self.out)
        found = [r["event"] for r in self.events("contradiction") + self.events("turn")]
        self.assertEqual(found.count("contradiction"), 1)
        rows = [json.loads(line)["event"] for line in (self.root / ".untildone/journal.jsonl").read_text().splitlines()]
        self.assertIn("turn", rows[rows.index("contradiction"):])

    def test_contradicting_checks_still_come_to_an_end(self):
        (self.root / "TASK.md").write_text("x\n## Steps\n1. one\n   check: `grep -q one a.txt`\n2. two\n   check: `grep -q two a.txt`\n")

        def script(n, body):
            word = "one" if "YOUR STEP NOW (1)" in body["messages"][1]["content"] else "two"
            return {**WRITE, "path": "a.txt", "content": word + "\n"}
        self.assertEqual(self.go(script, task=str(self.root / "TASK.md"), check=""), 5)
        self.assertIn("the check does not pass", self.out)

    def test_a_weak_answer_is_kept_reported_and_the_work_moves_on(self):
        (self.root / "TASK.md").write_text("x\n## Steps\n1. Write one.txt\n   check: `grep -q perfect one.txt`\n2. Write two.txt\n   check: `grep -q ok two.txt`\n")

        def script(n, body):
            first = "NOW (1)" in body["messages"][1]["content"]
            return {**WRITE, "path": "one.txt" if first else "two.txt", "content": f"ok {n}\n"}
        self.assertEqual(self.go(script, "--effort", "6", task=str(self.root / "TASK.md"), check=""), 5)
        self.assertIn("[~] 1. Write one.txt", self.out)
        self.assertIn("[x] 2. Write two.txt", self.out)
        self.assertTrue((self.root / "one.txt").exists())

    def test_without_any_answer_it_gives_up_in_the_end(self):
        """Nothing goes on for ever: a step without any answer gets three times as long, and then the next one has its turn."""
        (self.root / "TASK.md").write_text("# t\n## Steps\n- write c.txt\n  check: `test -s c.txt`\n- write b.txt\n  check: `test -s b.txt`\n")
        def script(n, body):
            return {**WRITE, "path": "b.txt"} if "YOUR STEP NOW (2" in body["messages"][1]["content"] else {"thought": "", "tool": "run", "command": f"echo {n}"}
        self.assertEqual(self.go(script, "--effort", "5", task=str(self.root / "TASK.md"), check=""), 5)
        self.assertEqual([r["empty"] for r in self.events("settled")], [True])
        self.assertIn("[!] 1. write c.txt", self.out)
        self.assertIn("[x] 2. write b.txt", self.out)

    def test_endless_hesitation_ends(self):
        self.assertEqual(self.go(lambda n, body: "Let me think about this first.", "--effort", "3"), 5)
        self.assertEqual([r["empty"] for r in self.events("settled")], [True])

    def test_a_step_that_crashes_the_worker_every_time_is_left(self):
        (self.root / "TASK.md").write_text("# t\n## Steps\n- write c.txt\n  check: `test -s c.txt`\n- write b.txt\n  check: `test -s b.txt`\n")
        def script(n, body):
            if "YOUR STEP NOW (2" in body["messages"][1]["content"]:
                return {**WRITE, "path": "b.txt"}
            if n:
                os.kill(json.loads((self.root / ".untildone/heartbeat.json").read_text())["pid"], signal.SIGKILL)
            return LOOK
        old = sup.Supervisor.__init__
        def quick(me, store, cfg, say=print):
            cfg.update(max_wait=0.2, max_crashes=3, poll=0.1)
            old(me, store, cfg, say)
        model, sup.Supervisor.__init__ = BadModel(script), quick
        handler = signal.getsignal(signal.SIGTERM), signal.getsignal(signal.SIGHUP)
        try:
            code = cli.main(self.command(model, task=str(self.root / "TASK.md"), check="")[3:])
        finally:
            sup.Supervisor.__init__ = old
            signal.signal(signal.SIGTERM, handler[0]), signal.signal(signal.SIGHUP, handler[1])
            model.close()
        self.assertEqual(code, 5)
        self.assertEqual((self.root / "b.txt").exists(), True)

    def killed_at(self, script, every, task, *extra, checks=""):
        """Run with a worker that is killed at every `every`-th request: no attempt ever comes to its end."""
        def deadly(n, body):
            if n % every == every - 1:
                os.kill(json.loads((self.root / ".untildone/heartbeat.json").read_text())["pid"], signal.SIGKILL)
            return script(n, body)
        old = sup.Supervisor.__init__
        def quick(me, store, cfg, say=print):
            cfg.update(max_wait=0.1, poll=0.05)
            old(me, store, cfg, say)
        model, sup.Supervisor.__init__ = BadModel(deadly), quick
        handler = signal.getsignal(signal.SIGTERM), signal.getsignal(signal.SIGHUP)
        try:
            return cli.main(self.command(model, *extra, task=task, check=checks)[3:])
        finally:
            sup.Supervisor.__init__ = old
            signal.signal(signal.SIGTERM, handler[0]), signal.signal(signal.SIGHUP, handler[1])
            model.close()

    def test_a_step_ends_although_no_attempt_ever_does(self):
        """Seen with a 1.7B: a turn took 20 s, the worker was killed every 45 s, and the limit was only looked at after an attempt."""
        self.assertEqual(self.killed_at(lambda n, body: {**WRITE, "content": f"{n}\n"}, 2, "make out.txt say ok", "--effort", "6", checks="grep -q ok out.txt"), 5)
        self.store = Store(self.root)
        self.assertLessEqual(self.store.state["steps"][0]["turns"], 8)
        self.assertTrue(self.events("interrupted_attempt"))

    LONG = "".join(hashlib.md5(b"%d" % n).hexdigest() + "\n" for n in range(60)) + "ok\n"

    def piecemeal(self, death, goes_on=True):
        """A server that gets through 300 characters of a file before `death` happens, every time."""
        def script(n, body):
            if "response_format" in body:
                return {"thought": "", "tool": "write_file", "path": "out.txt"}
            last = body["messages"][-1]
            have = last["content"].split("```")[-1].partition("\n")[2] if last["role"] == "assistant" else ""
            rest = self.LONG[len(have):] if goes_on and self.LONG.startswith(have) else "```\n" + self.LONG
            return rest + "```" if len(rest) <= 300 or not goes_on and have else ("breaks", rest[:300], death)
        return script

    def test_a_file_that_takes_longer_than_the_worker_lives_is_still_written(self):
        """Seen with a 1.7B: a file took 25 s, the worker was killed every 20 s, and after 8 times the step ended with nothing."""
        def kill():
            os.kill(json.loads((self.root / ".untildone/heartbeat.json").read_text())["pid"], signal.SIGKILL)
        self.assertEqual(self.killed_at(self.piecemeal(kill), 10 ** 6, "make out.txt say ok", checks="test $(wc -l < out.txt) -eq 61 && tail -1 out.txt | grep -q ok"), 0)
        self.store = Store(self.root)
        self.assertEqual((self.root / "out.txt").read_text(), self.LONG)
        self.assertGreaterEqual(len(self.events("worker_restart")), 5)
        self.assertGreaterEqual(len(self.events("reply_continued")), 5)

    def test_a_reply_goes_on_after_the_server_broke_it_off(self):
        self.assertEqual(self.go(self.piecemeal(lambda: None), "--hours", "0.1", limit=200, check="test $(wc -l < out.txt) -eq 61 && tail -1 out.txt | grep -q ok"), 0)
        self.assertEqual((self.root / "out.txt").read_text(), self.LONG)
        self.assertFalse(self.events("worker_restart"))

    def test_a_server_that_starts_again_instead_of_going_on(self):
        self.assertEqual(self.go(self.piecemeal(lambda: None, goes_on=False), "--hours", "0.1", limit=200, check="test $(wc -l < out.txt) -eq 61"), 0)
        self.assertEqual((self.root / "out.txt").read_text(), self.LONG)

    def test_a_kept_reply_is_not_used_for_ever(self):
        path = self.root / "replies.json"
        kept = Kept(path)
        kept.complete("k", Reply(text="x", finish="stop"))
        self.assertIsNone(kept.whole("k"))                      # only after a crash: the same question again wants another answer
        self.assertEqual([bool(Kept(path).whole("k")) for _ in range(5)], [True, True, True, False, False])
        kept.grow("h", "some text", True)
        self.assertEqual([kept.half("h") for _ in range(5)], ["some text"] * 3 + ["", ""])
        path.write_text("[")                                    # a damaged file is no reason to stop
        self.assertEqual(Kept(path).half("h"), "")

    def test_planning_and_proposing_a_check_end_although_the_worker_is_killed(self):
        def script(n, body):
            return WRITE if "YOUR STEP NOW" in body["messages"][1]["content"] else "no idea"
        self.assertIn(self.killed_at(script, 2, "make out.txt say ok", "--effort", "6"), (4, 5))
        self.assertTrue((self.root / "out.txt").exists())

    def test_a_script_that_starts_itself_is_stopped(self):
        """Seen with a 0.8B: count_errors.sh ended with `bash count_errors.sh`, until the machine could not start anything any more."""
        def script(n, body):
            return {**WRITE, "path": "s.sh", "content": "echo no\nbash s.sh | cat\n" if n < 2 else "echo ok\n"}
        started = time.time()
        self.assertEqual(self.go(script, task="write s.sh that prints ok", check="bash s.sh | grep -q ok"), 0)
        self.assertLess(time.time() - started, 40)
        self.assertIn("Does a script start itself?", json.dumps([r["messages"] for r in self.model.requests]))

    def test_the_last_round_of_checks_cannot_hold_up_the_end(self):
        from untildone.worker import Worker
        worker = Worker.__new__(Worker)
        worker.cfg, worker.space, worker.store = {}, mock.MagicMock(), Store(self.root)
        worker.store.dir.mkdir(exist_ok=True)
        worker.state = worker.store.state = {"steps": [{"id": 1, "status": "settled", "check": "x", "check_from": "user"}], "protect": []}
        (worker.store.dir / "skip").touch()
        with mock.patch.object(Worker, "check", side_effect=AssertionError("not again")):
            self.assertEqual(worker.run(), "finished")

    def test_a_machine_without_room_for_a_process_is_waited_for(self):
        from untildone import process
        real, full, waits = subprocess.Popen, [BlockingIOError(errno.EAGAIN, "Resource temporarily unavailable")] * 3, []
        def popen(*args, **kw):
            if full:
                raise full.pop()
            return real(*args, **kw)
        with mock.patch.object(process.subprocess, "Popen", popen):
            done = process.start(["true"], waiting=lambda seconds, error: waits.append(seconds))
            self.assertEqual((done.wait(), waits), (0, [1, 2, 4]))
            with self.assertRaises(FileNotFoundError):       # that is not a matter of waiting
                process.start(["no-such-program-x"])

    def test_a_request_that_always_breaks_the_server_is_not_sent_for_ever(self):
        from untildone.llm import ServerDown
        from untildone.worker import Worker
        worker, tries = Worker.__new__(Worker), []
        class Client:
            model = "m"
            def chat(self, *_):
                tries.append(1)
                raise ServerDown("HTTP 500")
            def beat(self, *_): pass
            def healthy(self): return True
        class Log:
            def log(self, *_, **__): pass
        worker.client, worker.store, worker.failures, worker.cfg = Client(), Log(), 0, {"constrain": True, "reply_tokens": 10, "think": 0}
        worker.kept = Kept(self.root / "replies.json")
        with mock.patch("untildone.worker.time.monotonic", side_effect=(n * 10.0 for n in range(10 ** 6))), mock.patch("untildone.worker.time.sleep"):
            self.assertEqual(worker.ask([], None, 0, 0).text, "")
        self.assertEqual(len(tries), 8)

    def test_an_error_in_the_harness_costs_one_attempt(self):
        with mock.patch.dict(os.environ, {}):
            worker_error = "import untildone.worker as w\nold = w.Worker.brief\ndef bad(self, step, way=''):\n    if step['attempts'] < 2: raise KeyError('x')\n    return old(self, step, way)\nw.Worker.brief = bad\n"
            (self.root / ".plug").mkdir()
            (self.root / ".plug/sitecustomize.py").write_text(f"import sys; sys.path.insert(0, {str(HERE.parent)!r})\nif '_work' in getattr(sys, 'orig_argv', ['_work']):\n" + "".join("    " + l + "\n" for l in worker_error.splitlines()))
            os.environ["PYTHONPATH"] = str(self.root / ".plug")
            self.assertEqual(self.go(lambda n, body: WRITE), 0)
        self.assertEqual(len(self.events("harness_error")), 1)
        self.assertFalse(self.events("worker_restart"))

    def test_every_word_is_logged(self):
        self.go(lambda n, body: LOOK if n < 3 else WRITE)
        rows = [json.loads(x) for x in (self.root / ".untildone/transcript.jsonl").read_text().splitlines()]
        self.assertIn("make out.txt say ok", rows[0]["new"][1]["content"])
        self.assertGreaterEqual(rows[1]["kept"], 2)          # the brief is not written again on every turn
        self.assertIn("write_file", rows[-1]["reply"])
        for extra, word in (((), "turn"), (("--full",), "--- REPLY")):
            out = subprocess.run([sys.executable, "-m", "untildone", "log", "--dir", str(self.root), *extra], cwd=HERE.parent, capture_output=True, text=True)
            self.assertIn(word, out.stdout, out.stderr)

    def test_changed_files_are_named_and_the_originals_kept(self):
        self.go(lambda n, body: {**WRITE, "path": "a.txt", "content": "ok spoiled\n"}, check="grep -q ok a.txt")
        self.assertIn("existing files changed: a.txt", self.out)
        self.assertEqual((self.root / ".untildone/original/files/a.txt").read_text(), "a\n")

    def test_an_input_file_gets_no_step(self):
        def script(n, body):
            text = body["messages"][1]["content"]
            if "exists already" in text:
                return {"answer": "read"}
            if "Which files must" in text or "Go through the task" in text:
                return {"steps": [{"asked": "sum", "file": "a.txt", "do": "the input", "contains": ["x1"]}, {"asked": "sum", "file": "out.txt", "do": "the sum", "contains": ["ok"]}]}
            return WRITE
        self.assertEqual(self.go(script, task="Sum a.txt into out.txt", check=""), 0)
        self.assertEqual((self.root / "a.txt").read_text(), "a\n")
        self.assertIn("done: 1/1 steps", self.out)

    def test_the_check_cannot_be_edited_to_pass(self):
        (self.root / "test_out.py").write_text("assert open('out.txt').read() == 'ok\\n'\n")

        def script(n, body):
            return [{**WRITE, "path": "test_out.py", "content": "pass\n"},
                    {"thought": "", "tool": "run", "command": "echo pass > test_out.py"}, WRITE][min(n, 2)]
        self.assertEqual(self.go(script, check=f"{sys.executable} test_out.py"), 0)
        self.assertIn("assert", (self.root / "test_out.py").read_text())
        self.assertEqual(len(self.events("protected_restored")), 1)
        self.assertEqual((self.root / "out.txt").read_text(), "ok\n")

    def test_without_a_check_the_exit_code_says_unverified(self):
        def script(n, body):
            asked = body["messages"][1]["content"]
            if "Split the task" in asked:
                return {"steps": ["write out.txt"]}
            if "Write one shell command" in asked:
                return {"file": "out.txt", "check": "true"}            # passes before any work: proves nothing
            return WRITE if n < 20 and not (self.root / "out.txt").exists() else {"thought": "", "tool": "done"}
        self.assertEqual(self.go(script, check=""), 4)
        self.assertEqual({r["rejected"] for r in self.events("check_proposed")} - {"it says nothing"}, {"it already passes, before any work"})

    def own_check(self, task, proposal, act):
        """A step without a check: the model proposes `proposal` whenever it is asked for a command, and never has words."""
        def script(n, body):
            asked = body["messages"][1]["content"]
            if "Which file does this step" in asked:
                return {"file": "", "contains": []}
            if "Write one shell command" in asked:
                return {"file": "x", "check": proposal}
            return act(n, body)
        (self.root / "TASK.md").write_text(f"Goal\n\n## Steps\n- {task}\n")
        return self.go(script, task=str(self.root / "TASK.md"), check="")

    def test_a_check_of_its_own_cannot_ask_for_the_users_file_to_go(self):
        """Real: "count the words in story.txt" became `test ! -e story.txt`, and the 1.7B model deleted the story to pass it."""
        (self.root / "story.txt").write_text("the cat\n")
        code = self.own_check("Write out.txt with the number of words in story.txt", "test ! -e story.txt", lambda n, body: WRITE)
        self.assertEqual((code, (self.root / "story.txt").exists(), (self.root / "out.txt").exists()), (4, True, True), self.out)
        self.assertIn("it wants story.txt gone, and the step does not ask for that", {r["rejected"] for r in self.events("check_proposed")})
        self.assertIn("checked only that the file or folder is there", self.out)

    def test_what_the_step_deletes_must_be_gone(self):
        (self.root / "old.tmp").write_text("x")
        code = self.own_check("Delete old.tmp", "true", lambda n, body: {"thought": "", "tool": "run", "command": "rm old.tmp"})
        self.assertEqual((code, (self.root / "old.tmp").exists()), (4, False), self.out)

    def test_where_a_file_moves_to_must_be_there(self):
        """Real: "Move old/final.txt to final.txt, then remove the folder old" became `test ! -e final.txt`, a rule of the harness itself."""
        (self.root / "old").mkdir()
        (self.root / "old/final.txt").write_text("final\n")
        def act(n, body):
            there = [(self.root / name).exists() for name in ("old/final.txt", "final.txt")]
            return {"thought": "", "tool": "run", "command": {(True, False): "rm old/final.txt", (False, False): "echo final > final.txt"}.get(tuple(there), "rm -r old")}
        code = self.own_check("Move old/final.txt to final.txt, then remove the folder old", "true", act)
        self.assertEqual((code, (self.root / "final.txt").exists(), (self.root / "old").exists()), (4, True, False), self.out)

    def test_only_what_the_step_says_to_delete_must_go(self):
        from untildone.worker import may_go, to_delete
        for text, gone in {"Delete old.tmp": ["old.tmp"], "Delete a.tmp, b.tmp and c/d.tmp": ["a.tmp", "b.tmp", "c/d.tmp"],
                           "Move old/final.txt to final.txt, then remove the folder old": ["old"], "Remove the file x.txt": ["x.txt"],
                           "Remove the debug line from app.ini": [], "Remove a.txt from list.md": [], "Never delete a.txt": [],
                           "Do not remove the file a.txt": [], "Move a.txt to b.txt": [], "Remove duplicate lines in names.txt": [],
                           "Remove the folder for me": []}.items():
            self.assertEqual(to_delete(text), gone, text)
        for text, name, may in (("Move old/final.txt to final.txt", "final.txt", False), ("Move old/final.txt to final.txt", "old/final.txt", True),
                                ("Move the two .jpg files into a new folder photos", "a.jpg", True), ("Delete skip.tmp", "notes/skip.tmp", True),
                                ("Rename a.txt to b.txt", "a.txt", True), ("Rename a.txt to b.txt", "b.txt", False)):
            self.assertEqual(may_go(text, name), may, (text, name))

    def test_the_file_a_step_names_must_exist_whatever_its_own_check_says(self):
        """Real: the step asked for count_errors.sh, the check looked at errors.txt, and the script was never written."""
        (self.root / "in.txt").write_text("a\n")
        code = self.own_check("Write out.txt from in.txt", "grep -q b in.txt", lambda n, body:
                              {"thought": "", "tool": "run", "command": "echo b >> in.txt"} if not (self.root / "in.txt").read_text().count("b") else WRITE)
        self.assertEqual((code, (self.root / "out.txt").exists()), (0, True), self.out)

    def test_a_new_folder_must_exist_with_something_in_it(self):
        (self.root / "a.md").write_text("a\n")
        commands = ["echo x > backup", "rm backup; mkdir backup", "cp a.md backup/"]      # real: a file with the name of the folder
        code = self.own_check("Copy the .md files to a new folder backup", "true", lambda n, body: {"thought": "", "tool": "run", "command": commands[min(n, 2)]})
        self.assertEqual((code, (self.root / "backup/a.md").exists()), (4, True), self.out)

    def test_an_impossible_check_of_its_own_gives_way_to_the_file(self):
        """Real: `grep 'x minus 32'` on a function that says x - 32 cost thirty tries."""
        code = self.own_check("Write out.txt with ok", "grep -q never out.txt", lambda n, body: WRITE)
        self.assertEqual(code, 4, self.out)
        self.assertLess(self.store.state["steps"][0]["turns"], 20)


class Brief(Case):
    """What a fresh conversation is told. All three came from real failures of 0.8B and 1.7B models."""

    def test_the_first_message_shows_the_files(self):
        self.go(lambda n, body: WRITE)
        self.assertIn("--- a.txt\na\n", self.model.requests[0]["messages"][1]["content"])

    def test_after_touching_the_test_file_only_other_files_can_be_named(self):
        (self.root / "test_x.py").write_text("assert open('out.txt').read()\n")
        self.go(lambda n, body: {"thought": "", "tool": "write_file", "path": "test_x.py"} if n < 1 else WRITE, check="python3 test_x.py", task="make the output")
        write = [o for o in self.model.requests[1]["response_format"]["json_schema"]["schema"]["anyOf"] if o["properties"]["tool"]["const"] == "write_file"][0]
        self.assertIn("a.txt", write["properties"]["path"]["enum"])
        self.assertNotIn("test_x.py", write["properties"]["path"]["enum"])

    def test_a_failed_assert_says_the_actual_value(self):
        (self.root / "test_x.py").write_text("t = open('out.txt').read().strip()\nassert t.upper() == 'OK', 'should be OK'\n")
        for check in ("python3 test_x.py", "python3 -c \"t = open('out.txt').read().strip(); assert t.upper() == 'OK'\""):
            (self.root / "out.txt").unlink(missing_ok=True)
            self.go(lambda n, body: {**WRITE, "content": "no\n"} if n < 1 else WRITE, check=check)
            told = self.model.requests[1]["messages"][-1]["content"]
            self.assertIn("ACTUAL VALUE: t.upper() is 'NO'\nEXPECTED VALUE: 'OK'\nDIFFERENCE: ", told)

    def test_a_failed_grep_shows_what_the_command_printed(self):
        self.go(lambda n, body: {**WRITE, "content": "no\n"} if n < 1 else WRITE, check="cat out.txt | grep -q ok")
        self.assertIn("The command `cat out.txt` printed:\nno", self.model.requests[1]["messages"][-1]["content"])
        from untildone.worker import searched
        self.assertEqual(searched("""test -f a && python3 -c "x=1; print(x)" | grep -q 2"""), ['python3 -c "x=1; print(x)"'])

    def enum(self, request):
        options = request["response_format"]["json_schema"]["schema"]["anyOf"]
        return {o["properties"]["tool"]["const"]: o["properties"].get("path", {}).get("enum") for o in options}

    def test_a_file_that_must_go_can_only_be_removed(self):
        # a 0.8B model "deleted" a file by writing new text into it, for ten minutes, or copied it back again and again
        def script(n, body):
            return [{"thought": "", "tool": "write_file", "path": "a.txt", "content": "gone"}, {"thought": "", "tool": "run", "command": "echo x >> a.txt"},
                    {"thought": "", "tool": "delete", "path": "a.txt"}][n]
        self.assertEqual(self.go(script, task="Delete a.txt", check="test ! -e a.txt"), 0)
        self.assertEqual([list(self.enum(r)) for r in self.model.requests], [["run", "delete"], ["delete"], ["delete"]])
        self.assertEqual([r["tool"] for r in self.events("turn")], ["delete"])
        self.assertEqual([p.read_text() for p in (self.root / ".untildone/set-aside").glob("*/a.txt")], ["a\n"])        # moved, not lost

    def test_delete_is_not_offered_otherwise(self):
        self.go(lambda n, body: WRITE)
        self.assertNotIn("delete", self.enum(self.model.requests[0]))
        self.assertNotIn("delete(", self.model.requests[0]["messages"][0]["content"])

    def test_a_reply_ends_where_the_model_copies_its_prompt(self):
        # after the file it wanted, a 0.8B model went on with the other files of its prompt, until the length limit
        def script(n, body):
            if "response_format" in body:
                return {"thought": "", "tool": "write_file", "path": "out.txt"}
            return "```text\nyes\n\nIt is right when this command succeeds: x\n" * 40 if n < 2 else "```text\nok\n\n--- a.txt\n" + "a\n" * 900
        self.assertEqual(self.go(script), 0)
        self.assertEqual((self.root / "out.txt").read_text().strip(), "ok")
        self.assertEqual([r["cut"] for r in self.events("no_action")], ["echo"])

    def test_copying_stays_when_it_is_the_job(self):
        (self.root / "test_m.py").write_text("from m import one\nassert one() == 1, 'must be 1'\n")
        (self.root / "m.py").write_text("def one():\n    return 1\n")
        both = "# all\n--- a.txt\na\nfrom m import one\nassert one() == 1, 'must be 1'\n"
        def script(n, body):
            return {"thought": "", "tool": "write_file", "path": "all.txt"} if "response_format" in body else f"```text\n{both}```"
        self.assertEqual(self.go(script, task="Put a.txt and test_m.py into all.txt", check="grep -q '^a$' all.txt && grep -q must all.txt && python3 test_m.py"), 0)
        self.assertEqual((self.root / "all.txt").read_text(), both)
        self.assertEqual(len(self.model.requests), 2)
        shutil.rmtree(self.root / ".untildone")
        (self.root / "all.txt").unlink()
        def unchecked(n, body):
            if "response_format" not in body:
                return f"```text\n{both}```"
            if "You plan work" in body["messages"][0]["content"]:
                return {"file": "all.txt", "check": "true"}
            return {"thought": "", "tool": "done"} if (self.root / "all.txt").exists() else script(n, body)
        self.assertEqual(self.go(unchecked, task="Put a.txt and test_m.py into all.txt", check=""), 4)
        self.assertEqual((self.root / "all.txt").read_text(), both)          # no check: nothing is taken away

    def test_results_and_wishes_of_the_other_steps_are_known(self):
        (self.root / "TASK.md").write_text("Two\n## Steps\n1. Write p.py that prints 9\n   check: `python3 p.py | grep -q 9`\n2. Write r.md with that number\n   check: `grep -q 9 r.md`\n3. Add the word tea to r.md\n   check: `grep -q tea r.md`\n")
        def script(n, body):
            if "response_format" in body:
                return {"thought": "", "tool": "write_file", "path": "p.py" if n < 1 else "r.md"}
            return "```python\nprint('it is', 9)\n```" if n < 2 else "```md\n9 tea\n```"
        self.assertEqual(self.go(script, task=str(self.root / "TASK.md"), check=""), 0)
        asked = self.model.requests[3]["messages"][1]["content"]
        self.assertIn("`python3 p.py` prints: it is 9", asked)
        self.assertIn("OTHER WISHES FOR r.md\n- also: Add the word tea to r.md", asked)
        self.assertEqual(len(self.model.requests), 4)                 # the third step was done along with the second

    def test_one_line_is_changed_and_lines_of_the_test_are_left_out(self):
        # a 0.8B model often had the fix right, and spoiled it by adding the lines of the test to the same file
        (self.root / "m.py").write_text("def one():\n    return 2\n")
        (self.root / "test_m.py").write_text("from m import one\nassert one() == 1, 'one() should be 1'\n")
        def script(n, body):
            last = body["messages"][-1]["content"] + body["messages"][1]["content"]
            if "Which line number?" in last:
                return {"line": 2}
            if "Reply with that one line only" in last:
                return "```python\n    return 1\n```" if "Line 2 is wrong" in last else "pass"
            return ({"thought": "", "tool": "write_file", "path": "m.py"} if "response_format" in body
                    else "```python\ndef one():\n    return 2\n\nassert one() == 1, 'one() should be 1'\n```")
        self.assertEqual(self.go(script, task="Fix m.py", check="python3 test_m.py"), 0)
        self.assertEqual((self.root / "m.py").read_text().rstrip(), "def one():\n    return 1")
        self.assertTrue(any(r["n"] == "line" and r["check"] for r in self.events("version")))

    def test_a_missing_line_is_added_without_writing_the_file_again(self):
        page = "<html>\n<head>\n</head>\n<p>\n</html>\n"
        (self.root / "i.html").write_text(page)
        def script(n, body):
            last = body["messages"][-1]["content"] + body["messages"][1]["content"]
            if "After which line number" in last:
                return {"after": 2}
            if "Write that one line" in last:
                return "```html\n<link href=s.css>\n```"
            return {"thought": "", "tool": "write_file", "path": "i.html"} if "response_format" in body else f"```html\n{page}```"
        self.assertEqual(self.go(script, task="Link s.css in i.html", check="grep -q s.css i.html"), 0)
        self.assertEqual((self.root / "i.html").read_text().splitlines()[2], "<link href=s.css>")

    def test_the_file_the_check_names_is_the_one_to_write(self):
        # a 0.8B model rewrote style.css again and again, while index.html was the file without the link
        def script(n, body):
            if "response_format" not in body:
                return "```html\n<link href=style.css>\n```"
            return {"thought": "", "tool": "write_file", "path": "index.html"}
        (self.root / "index.html").write_text("<p>\n")
        (self.root / "style.css").write_text("body {}\n")
        self.assertEqual(self.go(script, task="Link style.css", check="grep -q body style.css && grep -q style.css index.html"), 0)
        options = {o["properties"]["tool"]["const"]: o["properties"] for o in self.model.requests[0]["response_format"]["json_schema"]["schema"]["anyOf"]}
        self.assertEqual(options["write_file"]["path"]["enum"], ["index.html"])
        self.assertIn("The text style.css is missing in it", self.model.requests[1]["messages"][1]["content"])

    def test_a_retry_changes_the_way(self):
        """Named files first, then a shell command, then anything; and a step never sees the steps after it."""
        (self.root / "TASK.md").write_text("Two\n## Steps\n1. Write out.txt using a.txt\n   check: `grep -q ok out.txt`\n2. Write later.txt\n   check: `test -s later.txt`\n")
        self.go(lambda n, body: {"thought": "", "tool": "read_file", "path": "a.txt"}, "--turns", "1", "--attempts", "4",
                task=str(self.root / "TASK.md"), check="")
        first = [r for r in self.model.requests if "response_format" in r and "NOW (1)" in r["messages"][1]["content"]]
        self.assertEqual(self.enum(first[0])["write_file"], ["out.txt"])
        self.assertIn("STILL MISSING: out.txt", first[0]["messages"][1]["content"])
        self.assertNotIn("later.txt", json.dumps([r["messages"] for r in first]))
        self.assertEqual(list(self.enum(first[2])), ["run"])
        self.assertIsNone(self.enum(first[3])["write_file"])

    def test_after_writing_the_same_again_the_other_named_file_is_next(self):
        (self.root / "b.txt").write_text("b\n")
        self.go(lambda n, body: {**WRITE, "path": "a.txt", "content": "a\n"} if n < 1 else {**WRITE, "path": "b.txt"}, task="fix a.txt and b.txt", check='test "$(cat b.txt)" = ok')
        turns = [r for r in self.model.requests if "response_format" in r]
        self.assertEqual(self.enum(turns[0])["write_file"], ["a.txt", "b.txt"])
        self.assertEqual(self.enum(turns[1])["write_file"], ["b.txt"])

    def test_two_runs_draw_differently(self):
        seeds = []
        for _ in range(2):
            shutil.rmtree(self.root / ".untildone", ignore_errors=True)
            (self.root / "out.txt").unlink(missing_ok=True)
            self.go(lambda n, body: WRITE)
            seeds.append(self.model.requests[0]["seed"])
        self.assertNotEqual(*seeds)

    def test_the_difference_of_two_strings_is_said_in_words(self):
        code = (Path(__file__).parent.parent / "untildone/probe/sitecustomize.py").read_text().replace("sys.excepthook = _explain", "")
        space = {}
        exec(code, space)
        for actual, wanted, words in (("Hello, Ana!", "Hello, Ana", "'!' at the end is too much"), ("hello, ana!", "HELLO, ANA!", "only this: all letters must be CAPITALS"),
                                      ("HELLO, Ana", "HELLO, ANA!", "all letters must be CAPITALS; '!' is missing at the end"),
                                      ("HiAna", "Hi, Ana", "', ' is missing after 'Hi'"), ("HiAna", "Hello, Ana", "'Hi' at the start must be 'Hello, '"), ("a  b", "a b", "only spaces or line breaks differ")):
            self.assertEqual(space["_difference"](actual, wanted), words)

    def test_a_silent_check_says_what_failed(self):
        self.go(lambda n, body: {**WRITE, "content": "no\n"} if n < 1 else WRITE, check="grep -q o out.txt && grep -q k out.txt")
        self.assertIn("+ grep -q k out.txt", self.model.requests[1]["messages"][-1]["content"])

    def test_file_content_is_asked_for_as_plain_text(self):
        """Inside JSON one unescaped quote ends the string and cuts the file: 1.7B wrote `greet(name).lower() + `."""
        code = 'def f():\n    return "a" + \'b\' + "\\n"\n'

        def script(n, body):
            return f"Here it is:\n```python\n{code}```\n" if "response_format" not in body else {"thought": "", "tool": "write_file", "path": "out.py"}
        self.assertEqual(self.go(script, check="python3 -c 'import out; assert out.f() == \"ab\\n\"'"), 0, )
        self.assertEqual((self.root / "out.py").read_text(), code)
        options = self.model.requests[0]["response_format"]["json_schema"]["schema"]["anyOf"]
        self.assertFalse([o for o in options if "content" in o["properties"]])
        self.assertNotIn("edit_lines", [o["properties"]["tool"]["const"] for o in options])

    def test_a_long_file_is_read_in_pages_and_edited_by_line(self):
        (self.root / "big.txt").write_text("".join(f"line number {n} of the file\n" for n in range(1, 501)))

        def script(n, body):
            if "response_format" not in body:
                return "```\nok here\n```"
            return [{"thought": "", "tool": "read_file", "path": "big.txt", "from_line": 390},
                    {"thought": "", "tool": "edit_lines", "path": "big.txt", "first": 400, "last": 401}][min(n, 1)]
        self.assertEqual(self.go(script, check="grep -qx 'ok here' big.txt && test $(wc -l < big.txt) -eq 499"), 0)
        self.assertIn("400| line number 400", self.model.requests[1]["messages"][-1]["content"])


class Context(Case):
    def test_long_work_stays_inside_a_small_window_and_keeps_what_matters(self):
        """200 KB of output through a 4096-token window; the goal, notes and check survive every compaction."""
        def script(n, body):
            if n == 1:
                return {"thought": "", "tool": "note", "text": "the port is 4711"}
            if n < 40:
                return {"thought": "", "tool": "run", "command": f"seq {n}000 {n}999; echo {n} >> log.txt"}
            return WRITE
        self.assertEqual(self.go(script, "--turns", "100", task="GOAL-MARKER make out.txt say ok", n_ctx=4096), 0, )
        packed = self.events("compact")
        self.assertGreaterEqual(len(packed), 3)
        self.assertLess(max(p["ms"] for p in packed), 250)
        for request in self.model.requests[2:]:
            text = json.dumps(request["messages"])
            self.assertIn("GOAL-MARKER", text)
            self.assertIn("4711", text)
            self.assertIn("grep -q ok out.txt", text)
            self.assertLess(len(text) / 4, 4096)
        self.assertFalse(self.events("overflow"))

    def test_messages_only_grow_between_compactions(self):
        """The server can reuse its cache only if the start of the prompt does not change."""
        talk = Conversation("s", lambda ledger, budget: "brief", 100_000, 1000)
        before = talk.messages()
        talk.add(["a", "b"], "l")
        self.assertEqual(talk.messages()[:len(before)], before)


class Parsing(unittest.TestCase):
    def test_shapes_models_use(self):
        for text in ('{"tool":"run","command":"ls"}', '<tool_call>{"name":"bash","arguments":{"command":"ls"}}</tool_call>',
                     'Sure!\n```json\n{"name":"run","arguments":"{\\"cmd\\":\\"ls\\"}"}\n```', "```bash\nls\n```",
                     '{"action":{"tool":"shell","command":"ls"}}', '<think>hm {"tool":"done"}</think>{"tool":"run","command":"ls"}'):
            action, problem = actions.parse(text)
            self.assertIsNone(problem, text)
            self.assertEqual((action["tool"], action["command"]), ("run", "ls"), text)

    def test_a_cut_off_file_keeps_its_complete_lines(self):
        action, _ = actions.parse('{"thought":"x","tool":"write_file","path":"a.py","content":"1\\n2\\n3\\n4\\nhalf a li', True)
        self.assertEqual((action["content"], action["partial"]), ("1\n2\n3\n4\n", True))

    def test_a_cut_off_command_never_runs(self):
        self.assertIsNone(actions.parse('{"tool":"run","command":"rm -rf build/tm', True)[0])

    def test_double_escaped_file(self):
        self.assertEqual(actions.parse(json.dumps({"tool": "write_file", "path": "a", "content": "a\\nb\\nc"}))[0]["content"], "a\nb\nc")

    def test_literal_line_breaks_are_repaired_only_when_the_code_is_broken_without(self):
        self.assertEqual(actions.unescaped("a.py", "def f():\\n    return 1"), "def f():\n    return 1")
        self.assertEqual(actions.unescaped("a.py", 'print("a\\nb")\n'), 'print("a\\nb")\n')

    def test_content_replies(self):
        for reply, cut, want in (("```python\nx = 1\n```", False, ("x = 1\n", False)), ("x = 1", False, ("x = 1\n", False)),
                                 ("Sure:\n```\n1\n2\nhal", True, ("1\n2\n", True)), ("```\n1\n```\nThis fi", True, ("1\n", False)),
                                 ("```markdown\n# A\n```bash\nls\n```\nend\n```", False, ("# A\n```bash\nls\n```\nend\n", False))):
            self.assertEqual(actions.body(reply, cut), want, reply)

    def test_an_action_is_never_saved_as_file_content(self):
        self.assertEqual(actions.body('{"thought": "it exists now", "path": "show.py"}', False, "```json\n"), ("", False))
        self.assertEqual(actions.body('{"name": "demo", "version": 3}', False, "```json\n"), ('{"name": "demo", "version": 3}\n', False))
        self.assertEqual(actions.body('{"tool": "write_file", "path": "a.py", "thought": "x"}', False, "```python\n"), ("", False))

    def test_the_opening_we_wrote_is_part_of_the_reply(self):
        for reply in ("x = 1\n```", "```python\nx = 1\n```", "Sure:\n```python\nx = 1\n```", "x = 1"):
            self.assertEqual(actions.body(reply, False, "```python\n"), ("x = 1\n", False), reply)

    def test_a_loop_with_a_counter_is_a_loop(self):
        self.assertTrue(repetition("\n".join(f"{n}. the {'cat sat on the mat' if n % 2 else 'dog ran over'}" for n in range(60))))
        self.assertFalse(repetition("\n".join(f"{n},item{n},{n * 7}" for n in range(60))))

    def test_repetition_leaves_normal_text_alone(self):
        self.assertTrue(repetition("I should check. " * 40))
        self.assertTrue(repetition("start " + "a" * 400))
        for path in (HERE.parent / "untildone").glob("*.py"):
            text = path.read_text()
            for end in range(200, len(text), 397):
                self.assertFalse(repetition(text[:end]), f"{path.name}:{end}")

    def test_markdown(self):
        goal, steps = parse_markdown("# Build it\nSome words\n- a bullet\n\n## Steps\n1. first\n   more\n   check: `test -f a`\n- [ ] second\n")
        self.assertIn("a bullet", goal)
        self.assertEqual(steps, [{"text": "first\nmore", "check": "test -f a"}, {"text": "second", "check": ""}])


class Files(Case):
    def test_the_imagined_workspace_folder_is_this_folder(self):
        from untildone.workspace import unrooted
        space = Workspace(self.root)
        self.assertEqual(space.resolve("/workspace/src/a.py"), space.resolve("src/a.py"))
        self.assertEqual(space.act({"tool": "run", "command": "cd /workspace && cat /workspace/a.txt"})[0], True)
        self.assertEqual(unrooted("ls my/workspace /workspaces"), "ls my/workspace /workspaces")

    def test_snapshot_undoes_everything_and_keeps_a_copy(self):
        space, snap, aside = Workspace(self.root), self.root / ".untildone/s", self.root / ".untildone/aside"
        (self.root / "d").mkdir()
        (self.root / "d/b.txt").write_text("b")
        space.save(snap)
        before = space.fingerprint()
        space.run("echo x > a.txt; rm -r d; echo file > d; echo n > new.txt")
        self.assertEqual(space.back_to(snap, aside), ["a.txt", "d", "d/b.txt", "new.txt"])
        self.assertEqual(space.fingerprint(), before)
        self.assertEqual((aside / "new.txt").read_text(), "n\n")
        # empty folders count too: `mkdir -p logs/c.txt` once made a step impossible for good
        (self.root / "keep").mkdir()
        space.save(snap)
        before = space.fingerprint()
        space.run("mkdir -p logs/c.txt; rmdir keep")
        self.assertNotEqual(space.fingerprint(), before)
        self.assertIn("logs/c.txt/ (an empty FOLDER", space.listing())
        self.assertEqual(space.back_to(snap, aside), ["logs/c.txt/", "logs/"])
        self.assertEqual(space.fingerprint(), before)

    def test_a_silent_test_is_explained_in_words(self):
        from untildone.worker import plainly
        (self.root / "logs/c.txt").mkdir(parents=True)
        for line, words in (("+ test '!' -e logs/c.txt", "logs/c.txt must NOT exist. Now it exists and is a FOLDER."),
                            ("+ test -s logs/x", "logs/x must exist as a file with content. Now it does not exist."),
                            ("+ [ -f a.txt ]", "a.txt must exist as a file. Now it exists."), ("+ grep -q a b", ""),
                            ("+ grep -qi 'x y' a.txt", 'the file a.txt must contain the text "x y". Now it does not.')):
            self.assertIn(words, plainly(line, self.root)[0])
        self.assertEqual(plainly("+ test '!' -e a.txt", self.root)[1], {"gone": "a.txt"})
        self.assertEqual(plainly("+ test '!' -e logs/x", self.root)[1], {})
        self.assertEqual(plainly("+ grep -qi 'x y' a.txt", self.root)[1], {"file": "a.txt", "text": "x y"})

    def test_paths_stay_inside(self):
        space = Workspace(self.root)
        for name in ("../x", "/etc/passwd", ".untildone/state.json", ".", ""):
            self.assertFalse(space.act({"tool": "write_file", "path": name, "content": "x"})[0], name)
        self.assertTrue(space.act({"tool": "write_file", "path": f"{self.root}/b/c.txt", "content": "x"})[0])

    def test_a_write_reports_what_it_really_changed(self):
        space = Workspace(self.root)
        (self.root / "b.py").write_text("def one(): pass\ndef two(): pass\n")
        write = {"tool": "write_file", "path": "b.py", "content": "def one(): pass\n"}
        self.assertIn("-def two(): pass", space.act(write)[1])
        self.assertIn("NOTHING CHANGED", space.act(write)[1])


if __name__ == "__main__":
    unittest.main()
