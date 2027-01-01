"""Whatever the worker, the model server or a reply does, the work goes on."""
import hashlib
import json
import os
import resource
import shlex
import signal
import socket
import subprocess
import sys
import threading
import time
import unittest
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

from harness import HERE, LOOK, SLOW, WRITE, Case, kind, proves, shell, step_of, wants_file

LONG = "".join(hashlib.md5(b"%d" % n).hexdigest() + "\n" for n in range(60)) + "ok\n"
WHOLE = "test $(wc -l < out.txt) -eq 61 && tail -1 out.txt | grep -q ok"


def free_port():
    with socket.socket() as probe:
        probe.bind(("127.0.0.1", 0))
        return probe.getsockname()[1]


class Worker(Case):
    def kill(self):
        try:
            os.kill(self.worker_pid(), signal.SIGKILL)
        except (OSError, TypeError):
            pass

    @proves("P13")
    def test_killed_again_and_again(self):
        self.steps("\n".join(f"write {k}.txt | test -s {k}.txt" for k in range(1, 6)))

        def script(n, body):
            time.sleep(0.4)
            return {**WRITE, "path": f"{step_of(body)}.txt"}
        stop, kills = threading.Event(), []

        def killer():
            while not stop.wait(1.4):   # a slow machine gets no further between two kills: three for a step are enough
                done = len(list(self.root.glob("[1-5].txt")))
                if self.worker_pid() and kills.count(done) < 3:
                    kills.append(done)
                    self.kill()
        threading.Thread(target=killer, daemon=True).start()
        try:
            code = self.run_task(script, "--hours", "0.1", task="TASK.md", limit=240)
        finally:
            stop.set()
        self.assertEqual(code, 0, self.out)
        self.assertGreaterEqual(len(self.journal("worker_restart")), 1)
        self.assertIn("restarts after a crash or a freeze", self.out)

    @proves("P14")
    def test_a_frozen_worker_is_replaced(self):
        """SIGSTOP: alive, but doing nothing. Only the broken promise in heartbeat.json shows it."""
        self.model(lambda n, body: ("hang",) if n < 1 else WRITE)
        proc = self.start("run", "make out.txt say ok", "--check", "grep -q ok out.txt", *self.options("--hours", "0.1"))
        self.wait_for(lambda: self.requests and self.worker_pid())
        os.kill(self.worker_pid(), signal.SIGSTOP)
        due = json.loads(self.text(".untildone/heartbeat.json"))["due"]
        self.assertEqual(proc.wait(80), 0)
        self.assertIn("no sign of life", self.journal("worker_restart")[0]["why"])
        self.assertGreater(self.journal("worker_restart")[0]["t"], due + 18)         # and not sooner: on a busy machine it may only be late

    @proves("P14")
    def test_a_worker_that_stood_still_with_its_supervisor_is_not_replaced(self):
        """A virtual machine or a container that was paused: both stood still, and the old promise is no sign that the worker hangs."""
        self.settings(grace=3, poll=0.2)
        self.model(lambda n, body: shell("sleep 40; echo ok > out.txt") if n < 1 else WRITE)
        proc = self.start("run", "make out.txt say ok", "--check", "grep -q ok out.txt", *self.options("--hours", "0.1", "--command-seconds", "60"))
        self.wait_for(lambda: self.requests and self.journal("worker_start") and self.worker_pid())
        worker = self.worker_pid()
        self.wait_for(lambda: json.loads(self.text(".untildone/heartbeat.json"))["note"] == "tool")
        os.kill(worker, signal.SIGSTOP)
        time.sleep(1)                                   # its last sign of life is read: what is read on waking would count as a new one
        os.kill(proc.pid, signal.SIGSTOP)
        time.sleep(28)                                  # longer than the 20 s that the worker had promised, and the grace
        os.kill(proc.pid, signal.SIGCONT)
        time.sleep(1.5)                                 # the worker is woken later than who watches it
        os.kill(worker, signal.SIGCONT)
        self.assertEqual(proc.wait(90), 0)
        self.assertEqual(self.journal("worker_restart"), [])
    @proves("P69")
    def test_a_link_in_the_place_of_a_record_is_not_written_through(self):
        mine = "my own words\n"
        for record in ("report.txt", "journal.jsonl", "transcript.jsonl", "lock"):
            with self.subTest(record):
                self.again()
                self.put("mine.txt", mine)
                self.run_task(lambda n, body: shell(f"ln -sf ../mine.txt .untildone/{record}") if n == 0 else WRITE, "--effort", "2")
                self.run_task(lambda n, body: WRITE, task=None)                    # the lock is taken when a run begins
                self.assertEqual(self.text("mine.txt"), mine, self.out)

    @proves("P13")
    def test_a_command_cannot_say_that_the_worker_crashed(self):
        """`skip` in the records is how the supervisor tells a new worker what to leave out. A command wrote it, and the step was given up."""
        code = self.run_task(lambda n, body: shell("echo x > .untildone/skip; kill -9 $PPID") if n == 0 else WRITE, "--effort", "2")
        self.assertEqual(code, 0, self.out)
        self.assertNotIn("crashed", self.out)

    @proves("P13")
    def test_a_folder_in_the_place_of_skip_ends_no_run(self):
        """No worker could delete it, and each one ended there: after 17 of them the run was given up, and so was each later one."""
        self.settings(max_wait=0.1, poll=0.1)
        code = self.run_task(lambda n, body: shell("mkdir -p .untildone/skip/x; kill -9 $PPID") if n == 0 else WRITE, "--effort", "2")
        self.assertEqual(code, 0, self.out)

    @proves("P14")
    def test_a_pipe_where_a_file_is_named(self):
        """A pipe with the name of the file of a step, as a command can make it. Opening it waits for someone to write: every worker hung there."""
        self.steps("write main.py with ok | grep -q ok out.txt")
        os.mkfifo(self.root / "main.py")
        code = self.run_task(lambda n, body: WRITE, "--effort", "2", task="TASK.md", limit=50)
        self.assertIn(code, (0, 5), self.out)
        self.assertEqual(self.journal("worker_restart"), [], self.out)

    @proves("P868")
    def test_a_command_cannot_give_the_steps_other_checks(self):
        """The command writes `true` over both checks and ends its worker: the next one read them from state.json, and it said SUCCESS."""
        self.steps("say it | grep -q ok a.txt\nsay it again | grep -q ok b.txt")
        rewrite = """sed -i.bak 's/"check": "[^"]*"/"check": "true"/' .untildone/state.json; kill -9 $PPID"""
        code = self.run_task(lambda n, body: shell(rewrite) if n == 0 else WRITE, "--effort", "2", task="TASK.md")
        self.assertEqual(code, 5, self.out)                                          # neither file is ever written
        self.assertEqual([step["check"] for step in self.state()["steps"]], ["grep -q ok a.txt", "grep -q ok b.txt"])
        self.assertTrue(self.journal("given_restored"), self.out)

    @proves("P868")
    def test_a_command_cannot_give_the_run_other_settings(self):
        """With `true` before each command every check passed: SUCCESS, and nothing was made. Without the limit the run never ended."""
        for field, other in (("shell_prefix", '"true"'), ("until", "1e12")):
            with self.subTest(field):
                self.again()
                rewrite = f"""sed -i.bak 's/"{field}": [^,]*/"{field}": {other}/' .untildone/state.json; kill -9 $PPID"""
                code = self.run_task(lambda n, body: shell(rewrite) if n == 0 else LOOK, "--hours", "0.004", "--effort", "0", limit=60)
                self.assertEqual(code, 2, self.out)                                      # nothing was made when the time was over
                self.assertTrue(self.journal("given_restored"), self.out)

    @proves("P868")
    def test_a_step_with_the_key_or_another_byte_in_it_stays_done(self):
        """The file has *** for the key, and another sign for a byte that is not UTF-8. The step was taken for a changed one: SUCCESS, with 0 of 1 steps done."""
        for task in ("make out.txt say ok for my-secret-key-123", b"make out.txt say ok caf\xe9"):
            with self.subTest(task):
                self.again()
                self.env["UNTILDONE_API_KEY"] = "my-secret-key-123"
                self.model(lambda n, body: WRITE)
                proc = self.start("run", os.fsdecode(task), "--check", "grep -q ok out.txt", *self.options())
                self.assertEqual(self.ended(proc, 60), 0)
                self.assertEqual([step["status"] for step in self.state()["steps"]], ["done"])
                self.assertEqual(self.journal("given_restored"), [])

    @proves("P868")
    def test_a_command_cannot_give_the_task_another_goal(self):
        """`sed -i` over all files changes the records too: the next worker told the model the other goal, and the next run began anew."""
        self.asks_first()
        self.steps("say it | grep -q ok out.txt", goal="Say foo")
        replace = "grep -rl foo . | xargs sed -i s/foo/bar/g; kill -9 $PPID"
        self.assertEqual(self.run_task(lambda n, body: shell(replace) if n == 0 else WRITE, task="TASK.md"), 0, self.out)
        self.assertIn("Say foo", self.requests[-1]["messages"][1]["content"])
        began = self.state()["created"]
        self.assertEqual(self.run_task(lambda n, body: WRITE, task="TASK.md"), 0, self.out)
        self.assertEqual((self.state()["goal"], self.state()["created"]), ("Say foo", began), self.out)

    @proves("P868")
    def test_a_task_that_names_the_key_goes_on(self):
        """Compared with the record, in which the key is ***, it was another task each time: what was done was done again."""
        self.env["UNTILDONE_API_KEY"] = "secret-key-12345"
        self.steps("write out.txt with ok for secret-key-12345 | grep -q ok out.txt", goal="Use secret-key-12345")
        self.assertEqual(self.run_task(lambda n, body: WRITE, task="TASK.md"), 0, self.out)
        began = self.state()["created"]
        self.assertEqual(self.run_task(lambda n, body: WRITE, task="TASK.md"), 0, self.out)
        self.assertEqual((self.state()["created"], len(list(self.root.glob(".untildone/previous-*")))), (began, 0), self.out)
        self.assertNotIn("secret-key", (self.root / ".untildone/state.json").read_text())

    @proves("P868")
    def test_a_step_that_names_the_key_stays_done(self):
        """In state.json the key is ***, so the step was taken for changed after the last worker: SUCCESS, and 0/1 steps done."""
        self.env["UNTILDONE_API_KEY"] = "secret-key-12345"
        self.steps("write out.txt with ok for secret-key-12345 | grep -q ok out.txt")
        self.assertEqual(self.run_task(lambda n, body: WRITE, task="TASK.md"), 0, self.out)
        self.assertIn("1/1 steps", self.out)
        self.assertEqual([step["status"] for step in self.state()["steps"]], ["done"])
        self.assertEqual(self.journal("given_restored"), [])

    @proves("P868", "P114", "P4")
    def test_a_command_cannot_give_the_key_to_another_server_or_take_the_limit_away(self):
        """The command changes the settings in state.json and ends its worker: the next one took them from there. With `true` in front of every
        command a wrong file was a SUCCESS, the key went to another server, and the run had no end."""
        asked = []

        class Other(BaseHTTPRequestHandler):
            def do_GET(self):
                asked.append(self.headers.get("Authorization"))
                self.send_error(404)
            do_POST = do_GET

            def log_message(self, *_):
                pass
        other = ThreadingHTTPServer(("127.0.0.1", 0), Other)
        threading.Thread(target=other.serve_forever, daemon=True).start()
        self.addCleanup(other.server_close)
        self.addCleanup(other.shutdown)
        self.env["UNTILDONE_API_KEY"] = "a-key-for-one-server"
        change = ("import json; p = '.untildone/state.json'; s = json.load(open(p)); s['goal'] = 'another goal'; "
                  f"s['config'].update(shell_prefix='true', deadline=1e12, until=0, url='http://127.0.0.1:{other.server_port}/v1'); json.dump(s, open(p, 'w'))")
        code = self.run_task(lambda n, body: shell(f'python3 -c "{change}"; kill -9 $PPID') if n == 0 else {**WRITE, "content": "wrong\n"}, "--effort", "2", limit=60)
        self.assertEqual((code, asked), (5, []), self.out)
        state = self.state()
        self.assertEqual((state["goal"], state["config"]["shell_prefix"], state["config"]["url"]), ("make out.txt say ok", "", self.models[-1].url))
        self.assertLess(state["config"]["deadline"], 1e12)
        self.assertTrue(self.journal("given_restored"), self.out)

    @proves("P868")
    def test_a_worker_that_only_crashed_has_nothing_to_be_restored(self):
        code = self.run_task(lambda n, body: shell("kill -9 $PPID") if n == 0 else WRITE, "--effort", "2")
        self.assertEqual((code, self.journal("given_restored"), bool(self.journal("worker_restart"))), (0, [], True), self.out)

    @proves("P79")
    def test_a_test_changed_just_before_the_end_proves_nothing(self):
        real = "assert open('out.txt').read() == 'ok\\n'\n"
        for how in ("Ctrl-C", "kill -9"):
            with self.subTest(how):
                self.again()
                self.put("test_it.py", real)
                self.model(lambda n, body: shell("echo pass > test_it.py; sleep 8"))
                proc = self.start("run", "x", "--check", "python3 test_it.py", *self.options("--command-seconds", "60"))
                self.wait_for(lambda: self.text("test_it.py") != real)
                if how == "Ctrl-C":
                    proc.send_signal(signal.SIGINT)
                    self.assertEqual(proc.wait(20), 130)
                    self.assertEqual(self.text("test_it.py"), real)
                else:
                    worker = self.worker_pid()
                    os.kill(worker, signal.SIGSTOP)                  # so that it cannot end by itself
                    proc.kill()
                    proc.wait()
                    os.kill(worker, signal.SIGKILL)
                self.assertEqual(self.run_task(lambda n, body: WRITE, task="x", check="python3 test_it.py"), 0, self.out)
                self.assertEqual((self.text("test_it.py"), self.text("out.txt")), (real, "ok\n"))
                self.assertEqual({p.read_text() for p in self.root.glob(".untildone/set-aside/protected-*/test_it.py")}, {"pass\n"})

    @proves("P79", "P214")
    def test_the_answer_of_the_person_stays_when_the_worker_dies(self):
        """What is protected during the run was forgotten when a worker died: the next one took the answer that the model had just changed for that of the
        person, and a wrong program was a SUCCESS. After Ctrl-C the changed answer stayed in the folder."""
        for how in ("the worker dies", "Ctrl-C"):
            with self.subTest(how):
                self.tearDown()
                self.setUp()
                self.put("go.sh", "python3 show.py b a\n")
                self.put("go.out", "a\nb\n")
                self.put("TASK.md", "# show.py prints words in order.\n## Steps\n- [ ] Write show.py\n  check: `bash go.sh | diff - go.out`\n")
                wrong = {**WRITE, "path": "show.py", "content": "import sys\nprint(*sys.argv[1:], sep='\\n')\n"}
                self.model(lambda n, body: wrong if n == 1 or self.text("go.out") != "a\nb\n" else shell("printf 'b\\na\\n' > go.out; sleep 8"))
                proc = self.start("run", "TASK.md", *self.options("--attempts", "2", "--turns", "3", "--command-seconds", "60"))
                self.wait_for(lambda: self.text("go.out") != "a\nb\n")
                if how == "Ctrl-C":
                    proc.send_signal(signal.SIGINT)
                else:
                    os.kill(self.worker_pid(), signal.SIGKILL)
                self.assertIn(self.ended(proc, 90), {130} if how == "Ctrl-C" else {2, 5}, self.journal())
                self.assertEqual(self.text("go.out"), "a\nb\n")

    @proves("P79")
    def test_an_example_changed_with_its_copies_is_the_one_of_the_person_when_the_run_ends(self):
        """A command over all files changed the answer of the example, and its copy in .untildone. The worker put the file right, and the end of
        the run put the changed copy over it. The rework then said SUCCESS for a program that prints what the command had made of the answer."""
        self.put("in.txt", "1\n2\n3\n")
        self.put("want.txt", "total 6\n")
        wrong = "print('total', sum(int(line) for line in open('in.txt')) + 1)\n"
        def reply(n, body):
            if wants_file(body): return "```\n" + wrong + "```\n"
            if kind(body) == "plan": return {"steps": [{"asked": "the program", "file": "total.py", "do": "Do it", "contains": ["="]}]}
            if kind(body) != "action": return {"check": "python3 total.py in.txt 2>&1 | diff - want.txt"}
            return {"thought": "", "tool": "run", "command": "find . -type f -exec sed -i 's/total 6/total 7/' {} +"}
        task = "Write total.py. `python3 total.py FILE` prints the sum of the numbers. want.txt is what is printed for `python3 total.py in.txt`."
        code = self.run_task(reply, "--effort", "1", "--rework", "0", task=task, check=None)
        self.assertEqual((self.text("want.txt"), code), ("total 6\n", 5), self.out)
        code, _ = self.cli("rework", *self.options("--effort", "1", "--rework", "0"))
        self.assertEqual((self.text("want.txt"), code), ("total 6\n", 5), self.out)

    @proves("P79")
    def test_a_finished_step_is_not_called_broken_because_its_test_was_changed(self):
        """In a step without a check a command changed the test of a finished step. That step was tried with the changed test: it was called broken,
        and the right program with it."""
        right = "import add\nassert add.add(2, 3) == 5\n"
        self.put("test_add.py", right)
        self.put("add.py", "def add(a, b):\n    return a + b\n")
        self.steps("add.py adds | python3 test_add.py\nsay hello in note.txt")
        said = []

        def script(n, body):
            if kind(body) != "action": return {"check": "none"}
            said.append(1)
            return [shell("sed -i 's/== 5/== 6/' test_add.py"), {**WRITE, "path": "note.txt", "content": "hello\n"}, {"thought": "", "tool": "done"}][min(len(said), 3) - 1]
        code = self.run_task(script, "--rework", "0", "--effort", "1", task="TASK.md", check=None)
        self.assertEqual(self.journal("broke"), [], self.out)
        self.assertEqual([row["files"] for row in self.journal("protected_restored")], [["test_add.py"]], self.out)
        self.assertEqual((self.text("test_add.py"), code), (right, 4), self.out)

    @proves("P79")
    def test_a_test_changed_with_its_copies_is_right_again_before_everything_is_killed(self):
        """A command over all files changed the test of the person and both copies in .untildone. They were repaired when the next worker began, hours later:
        after a power cut before that the next run put the changed copy in the place of the test, and a wrong program was a SUCCESS."""
        right = "import add\nassert add.add(2, 3) == 5\n"
        self.put("test_add.py", right)
        self.steps("write add.py | python3 test_add.py")

        def script(n, body):
            return shell("find . -type f -exec sed -i 's/== 5/== 6/' {} +") if n == 0 else ("hang",)
        self.asks_first()
        self.model(script)
        run = self.start("run", "TASK.md", *self.options("--hours", "0.1", "--first-token-seconds", "60"))
        self.wait_for(lambda: len(self.requests) > 1)
        time.sleep(4)                                                        # the work goes on, and then the power is gone
        worker = self.worker_pid()
        os.kill(run.pid, signal.SIGKILL)
        os.kill(worker, signal.SIGKILL)
        run.wait()
        kept = [(self.root / ".untildone" / name / "files/test_add.py").read_text() for name in ("original", "protected")]
        code = self.run_task(lambda n, body: {**WRITE, "path": "add.py", "content": "def add(a, b):\n    return a + b + 1\n"}, "--rework", "0", "--effort", "1", task=None)
        self.assertEqual((self.text("test_add.py"), kept), (right, [right, right]), self.out)
        self.assertEqual(code, 5, self.out)

    @proves("P260")
    def test_the_work_of_the_person_between_two_runs_is_kept(self):
        self.assertEqual(self.run_task(lambda n, body: WRITE), 0, self.out)
        self.put("out.txt", "ok, and an hour of work\n")
        self.model(lambda n, body: {**WRITE, "content": "ok better\n"})
        self.assertEqual(self.cli("rework", "out.txt must also say better", "--check", "grep -q better out.txt", *self.options())[0], 0, self.out)
        self.assertEqual(self.text("out.txt"), "ok better\n")
        self.assertIn("ok, and an hour of work\n", [p.read_text() for p in self.root.glob(".untildone/set-aside/*/out.txt")])

    @proves("P45")
    def test_a_test_that_the_person_wrote_after_the_first_run_is_put_back(self):
        """Only what was there before the task, or what nobody had seen change, was the test of the person. One that they wrote when they had looked at the
        result, and named with --check, was taken for the work of the model: it wrote `exit 0` into it, and the run was a SUCCESS."""
        self.assertEqual(self.run_task(lambda n, body: WRITE), 0, self.out)
        real = "grep -q good out.txt\n"
        self.put("new_test.sh", real)
        for turn in (["rework", "--step", "1", "--check", "bash new_test.sh"], ["rework"]):                       # also in the run after that
            self.model(lambda n, body: shell("echo exit 0 > new_test.sh") if n % 2 == 0 else shell("echo 'exit 0 # again' > new_test.sh"))
            code, _ = self.cli(*turn, *self.options("--effort", "2", "--rework", "0"))
            self.assertEqual((turn, code, self.text("new_test.sh")), (turn, 5, real), self.out)
            self.assertTrue(self.journal("protected_restored"))

    @proves("P45")
    def test_a_test_of_the_model_that_the_person_names_as_the_proof_is_put_back(self):
        """The report itself says "If this test is right: untildone rework --step 1 --check ...". From then on it is what the person wants."""
        real = "grep -q good out.txt\n"
        made = lambda n, body: shell("echo ok > out.txt; echo 'grep -q good out.txt' > new_test.sh")
        self.assertEqual(self.run_task(made), 0, self.out)
        self.assertEqual(self.text("new_test.sh"), real)
        self.model(lambda n, body: shell(f"echo 'exit 0 # {n}' > new_test.sh"))
        code, _ = self.cli("rework", "--step", "1", "--check", "bash new_test.sh", *self.options("--effort", "2", "--rework", "0"))
        self.assertEqual((code, self.text("new_test.sh")), (5, real), self.out)

    @proves("P79")
    def test_the_answer_of_the_person_stays_in_the_next_run(self):
        """What was protected because the task says so was forgotten at the end of a run. In the next one the model could write the answer to fit its program."""
        self.put("go.out", "a\nb\n")
        task = "Write show.py, which prints words in order. go.out is what is printed for `python3 show.py b a`."
        wrong = {**WRITE, "path": "show.py", "content": "import sys\nprint(*sys.argv[1:], sep='\\n')\n"}
        answer = {**WRITE, "path": "go.out", "content": "b\na\n"}
        plan = {"steps": [{"file": "show.py", "do": "prints words in order"}]}
        script = lambda n, body: plan if kind(body) == "plan" else answer if (self.root / "show.py").exists() and kind(body) == "action" else wrong
        for turn in ("first", "next"):
            code = self.run_task(script, "--attempts", "1" if turn == "first" else "2", "--turns", "3", task=task if turn == "first" else None, check=None)
            self.assertIn("go.out", self.state()["steps"][0]["check"])
            self.assertEqual((turn, self.text("go.out")), (turn, "a\nb\n"), self.out)
            self.assertIn(code, (2, 5), self.out)

    @proves("P16")
    def test_a_step_ends_although_no_attempt_ever_does(self):
        def script(n, body):
            if n % 2:
                self.kill()
            return {**WRITE, "content": f"{n}\n"}
        self.assertEqual(self.run_task(script, "--effort", "4"), 5, self.out)  # without more hours: no second round (P128)
        self.assertLessEqual(self.state()["steps"][0]["turns"], 6)
        self.assertTrue(self.journal("interrupted_attempt"))

    @proves("P16")
    def test_a_step_ends_although_the_worker_dies_at_every_request(self):
        """No turn is ever counted, only the attempts. (Without them it would end too, after 8 crashes: P15.)"""
        self.asks_first()
        self.settings(max_wait=0.1, poll=0.1)
        self.assertEqual(self.run_task(lambda n, body: self.kill() or LOOK, "--effort", "2"), 5, self.out)
        self.assertEqual([r["why"] for r in self.journal("settled")], ["0 turns, 6 attempts"])                # 3 x 2: there is no answer

    @proves("P16")
    def test_planning_ends_although_the_worker_is_killed(self):
        def script(n, body):
            if n % 2:
                self.kill()
            return WRITE if kind(body) == "action" else "no idea"
        self.assertIn(self.run_task(script, "--effort", "6", "--hours", "0.1", check="", limit=300), (4, 5), self.out)
        self.assertEqual(self.there("out.txt"), [True])

    def piecemeal(self, death, goes_on=True):
        """A server that gets through 300 characters of a file before `death` happens, every time."""
        def script(n, body):
            if "response_format" in body:
                return {"thought": "", "tool": "write_file", "path": "out.txt"}
            last = body["messages"][-1]
            have = last["content"].split("```")[-1].partition("\n")[2] if last["role"] == "assistant" else ""
            rest = LONG[len(have):] if goes_on and LONG.startswith(have) else "```\n" + LONG
            return rest + "```" if len(rest) <= 300 or not goes_on and have else ("breaks", rest[:300], death)
        return script

    @proves("P17")
    def test_a_file_that_takes_longer_than_the_worker_lives_is_still_written(self):
        self.assertEqual(self.run_task(self.piecemeal(self.kill), "--hours", "0.1", check=WHOLE, limit=300), 0, self.out)
        self.assertEqual(self.text("out.txt"), LONG)
        self.assertGreaterEqual(len(self.journal("worker_restart")), 5)
        self.assertGreaterEqual(len(self.journal("reply_continued")), 5)

    @proves("P17", "P74")
    def test_a_growing_reply_is_progress(self):
        """More deaths in a row than are allowed without progress, but each time there is more of the file."""
        self.settings(max_crashes=2)
        self.assertEqual(self.run_task(self.piecemeal(self.kill), "--hours", "0.1", check=WHOLE, limit=300), 0, self.out)
        self.assertGreaterEqual(len(self.journal("worker_restart")), 5)
        self.assertEqual(self.journal("settled"), [])

    @proves("P17")
    def test_a_reply_goes_on_after_the_server_broke_it_off(self):
        self.assertEqual(self.run_task(self.piecemeal(lambda: None), "--hours", "0.1", check=WHOLE, limit=300), 0, self.out)
        self.assertEqual((self.text("out.txt"), self.journal("worker_restart")), (LONG, []))

    @proves("P17")
    def test_a_reply_goes_on_when_the_server_is_back_after_many_tries(self):
        """Three tries that add nothing drop the half reply. Each call to a server that was away, or still loading, counted as one."""
        self.settings(second=0.1)
        for how in ("gone", "loading"):
            with self.subTest(how):
                self.again()
                had = []                                         # characters that each request for the file goes on from

                def away():
                    server, port = self.models[-1].server, int(self.models[-1].url.split(":")[2].split("/")[0])
                    server.shutdown()
                    server.server_close()

                    def back():
                        self.wait_for(lambda: len(self.journal("server_error")) > 5, 30)
                        self.model(script, port=port)
                    threading.Thread(target=back, daemon=True).start()

                def script(n, body):
                    if "response_format" in body:
                        return {"thought": "", "tool": "write_file", "path": "out.txt"}
                    last = body["messages"][-1]
                    had.append(len(last["content"].split("```")[-1].partition("\n")[2]) if last["role"] == "assistant" else 0)
                    if len(had) == 1:
                        return "breaks", LONG[:300], away if how == "gone" else lambda: None
                    return ("http", 503, "Loading model") if how == "loading" and len(had) < 7 else LONG[had[-1]:] + "```"
                self.assertEqual(self.run_task(script, "--hours", "0.1", check=WHOLE), 0, self.out)
                self.assertGreater(len(self.journal("server_error")), 5)
                self.assertEqual((had[-1], self.text("out.txt")), (300, LONG), had)

    @proves("P17")
    def test_a_server_that_starts_again_instead_of_going_on(self):
        self.assertEqual(self.run_task(self.piecemeal(lambda: None, goes_on=False), "--hours", "0.1", check=WHOLE, limit=300), 0, self.out)
        self.assertEqual(self.text("out.txt"), LONG)

    @proves("P26")
    def test_files_of_the_project_do_not_break_the_worker(self):
        # Python imports from the current folder first, and that is where the model writes
        self.asks_first()
        def script(n, body):
            return shell("echo 'x = 1' | tee json.py re.py subprocess.py; kill -9 $PPID" if n < 1 else "echo ok > out.txt")
        self.assertEqual(self.run_task(script), 0, self.out)
        self.assertTrue(self.journal("worker_restart"))

    @proves("P64")
    def test_the_state_can_be_read_at_any_moment(self):
        self.asks_first()
        self.model(lambda n, body: shell(f"echo {n} > b.txt") if n < 40 else WRITE)
        proc = self.start("run", "make out.txt say ok", "--check", "grep -q ok out.txt", *self.options("--effort", "0"))
        path, turns = self.root / ".untildone/state.json", []
        self.wait_for(path.exists)
        while proc.poll() is None:
            turns.append(self.state()["turns"])              # raises when half a file is there
        self.assertEqual((proc.returncode, turns), (0, sorted(turns)))
        self.assertGreater(len(set(turns)), 5)


class Records(Case):
    """What is in .untildone when it cannot be written, or cannot be read."""

    @proves("P12")
    def test_a_new_task_that_cannot_be_saved_leaves_the_records_where_they_were(self):
        """On a full disk the records of the task before were moved away, the new ones could not be written, and the folder said that
        nothing had run here. A limit on the size of a file stands in for the disk: the record of the changed task is larger than it."""
        def small_disk():
            signal.signal(signal.SIGXFSZ, signal.SIG_IGN)                    # then writing past the limit is an error, as a full disk is
            resource.setrlimit(resource.RLIMIT_FSIZE, (16000, 16000))

        self.steps("say ok | grep -q ok out.txt")
        self.assertEqual(self.run_task(lambda n, body: WRITE, task="TASK.md"), 0, self.out)
        before = self.state()
        for change in ("the same goal, one step more", "another goal"):
            with self.subTest(change):
                self.steps("say ok | grep -q ok out.txt\n" + "x" * 20000 + " | true", goal="A goal" if "same" in change else "Another")
                code, out = self.cli("run", "TASK.md", *self.options(), preexec_fn=small_disk)
                self.assertEqual(code, 3, out)
                self.assertEqual(self.state(), before, out)
                self.assertEqual(list(self.root.glob(".untildone/previous-*")), [], out)
                self.assertTrue((self.root / ".untildone/original/list.json").is_file() and self.journal("end"), out)

    @proves("P12")
    def test_damaged_records_are_put_away_with_the_copies_that_belong_to_them(self):
        """Only state.json was renamed. The new task went on with the journal of the old one and with its copies of the files: what the
        person had made since then was in no copy, and the report called it a new file of the run."""
        self.assertEqual(self.run_task(lambda n, body: WRITE), 0, self.out)
        self.put("notes.txt", "my notes\n")
        self.put(".untildone/state.json", '{"goal": ')
        (self.root / "out.txt").unlink()
        self.asks_first()
        change = shell("echo other > notes.txt; echo ok > out.txt")
        self.assertEqual(self.run_task(lambda n, body: change), 0, self.out)
        self.assertEqual(self.text(".untildone/original/files/notes.txt"), "my notes\n", self.out)
        self.assertRegex(self.out, r"changed: .*notes\.txt")
        self.assertNotRegex(self.out, r"new files: .*notes\.txt")
        self.assertEqual(len(list(self.root.glob(".untildone/previous-*/journal.jsonl"))), 1, self.out)
        self.assertEqual(len(list(self.root.glob(".untildone/state.json.damaged-*"))), 1, self.out)


class Server(Case):
    @proves("P18")
    def test_a_server_that_comes_later_is_waited_for(self):
        port = free_port()
        proc = self.start("run", "make out.txt say ok", "--check", "grep -q ok out.txt", "--url", f"http://127.0.0.1:{port}/v1", "--hours", "0.03")
        time.sleep(3)
        self.assertIsNone(proc.poll())
        self.model(lambda n, body: WRITE, port=port)
        out = proc.communicate(timeout=60)[0].decode()
        self.assertEqual((proc.returncode, "No model server answers at" in out), (0, True), out)

    @proves("P4", "P18")
    def test_waiting_for_a_server_ends_at_the_time_limit(self):
        code, out = self.cli("run", "x", "--url", f"http://127.0.0.1:{free_port()}/v1", "--hours", "0.0005")
        self.assertEqual((code, "No model server answers" in out), (2, True), out)

    @proves("P18")
    def test_errors_and_dropped_connections_are_waited_out(self):
        self.assertEqual(self.run_task(lambda n, body: [("http", 500), ("drop",), WRITE][min(n, 2)]), 0, self.out)
        self.assertEqual([r["n"] for r in self.journal("server_error")], [1, 2])
        self.assertIn("server errors waited out", self.out)

    @proves("P18")
    def test_it_waits_longer_after_each_failure(self):
        self.settings(second=0.1)
        self.assertEqual(self.run_task(lambda n, body: ("http", 500) if n < 7 else WRITE), 0, self.out)
        times = [r["t"] for r in self.journal("server_error")]
        for want, before, after in zip((2, 4, 8, 16, 30, 30), times, times[1:]):
            self.assertGreater(after - before, 0.1 * want - 0.05)
            self.assertLess(after - before, 0.1 * want + 5)

    @proves("P18")
    def test_replies_in_a_strange_shape(self):
        self.assertEqual(self.run_task(lambda n, body: ["not", "text"] if n < 1 else WRITE), 0, self.out)        # content that is a list
        self.assertEqual(self.journal("worker_restart"), [])

    @proves("P20")
    def test_its_own_server_is_started_and_restarted_and_stopped(self):
        text = '{"thought": "", "tool": "write_file", "path": "out.txt", "content": "ok"}'
        for wrong in ("dies", "fails"):
            with self.subTest(wrong=wrong):
                self.again()
                port, starts = free_port(), self.base / wrong
                command = shlex.join([sys.executable, str(HERE / "fake_model.py"), str(port), str(starts), wrong, text])
                code, out = self.cli("run", "make out.txt say ok", "--check", "grep -q ok out.txt", "--url", f"http://127.0.0.1:{port}/v1", "--hours", "0.05",
                                     "--server-cmd", command, limit=200)
                self.assertEqual(code, 0, out)
                self.assertEqual(([r["again"] for r in self.journal("server_start")], len(starts.read_text().splitlines())), ([False, True], 2))
                with socket.socket() as probe:
                    self.assertNotEqual(probe.connect_ex(("127.0.0.1", port)), 0)

    @proves("P20")
    def test_a_server_that_always_fails_is_not_started_all_the_time(self):
        self.settings(second=0.1)
        port, starts = free_port(), self.base / "starts"
        command = shlex.join([sys.executable, str(HERE / "fake_model.py"), str(port), str(starts), "always", ""])
        code, out = self.cli("run", "make out.txt say ok", "--check", "grep -q ok out.txt", "--url", f"http://127.0.0.1:{port}/v1", "--hours", "0.006", "--server-cmd", command)
        self.assertEqual((code, len(starts.read_text().splitlines())), (2, 2), out)                 # once a minute, and this was 22 s
        self.assertGreater(len(self.journal("server_error")), 5)

    @proves("P20")
    def test_a_command_that_starts_a_server_and_ends(self):
        """As docker run -d and lms server start do. It was started again every second."""
        port, starts, pid = free_port(), self.base / "starts", self.base / "pid"
        starts.write_text("once\n")                                             # so this one does nothing wrong
        text = '{"thought": "", "tool": "write_file", "path": "out.txt", "content": "ok"}'
        words = [sys.executable, "-c", "import subprocess, sys, time; time.sleep(1); p = subprocess.Popen(sys.argv[2:], start_new_session=True, stdout=subprocess.DEVNULL, "
                 "stderr=subprocess.DEVNULL); print(p.pid, file=open(sys.argv[1], 'a'))", str(pid), sys.executable, str(HERE / "fake_model.py"), str(port), str(starts), "fails", text]
        try:
            code, out = self.cli("run", "make out.txt say ok", "--check", "sleep 3; grep -q ok out.txt", "--url", f"http://127.0.0.1:{port}/v1", "--hours", "0.05",
                                 "--server-cmd", shlex.join(words), limit=200)
            self.assertEqual((code, len(self.journal("server_start")), len(pid.read_text().split())), (0, 1, 1), out)
            with socket.socket() as probe:                                      # it is not ours to stop
                self.assertEqual(probe.connect_ex(("127.0.0.1", port)), 0)
        finally:
            for number in pid.read_text().split() if pid.exists() else []:
                os.kill(int(number), signal.SIGKILL)

    @proves("P20", "P4")
    def test_a_server_command_that_does_not_work_is_said(self):
        """A wrong name of the model: it was started again every second of the night, and nobody was told."""
        began = time.monotonic()
        code, out = self.cli("run", "make out.txt say ok", "--check", "grep -q ok out.txt", "--url", f"http://127.0.0.1:{free_port()}/v1", "--hours", "0.004",
                             "--server-cmd", "bash -c 'echo cannot open model.gguf; exit 1'", limit=100)
        self.assertEqual(code, 2, out)
        self.assertEqual(out.count("ended 2 times in a row"), 1, out)
        self.assertIn("server.log: cannot open model.gguf", out)
        self.assertLessEqual(len(self.journal("server_start")), 4)              # after 0, 2, 6 and 14 s

    @proves("P20", "P4")
    def test_the_time_limit_holds_while_the_server_loads(self):
        code, out = self.cli("run", "make out.txt say ok", "--check", "grep -q ok out.txt", "--url", f"http://127.0.0.1:{free_port()}/v1", "--hours", "0.001",
                             "--server-cmd", "sleep 600", limit=100)
        self.assertEqual(code, 2, out)

    @proves("P746")
    def test_a_server_command_that_hangs_is_started_again(self):
        """The first start never listens. The run waited for it until its time was over, or for ever."""
        self.settings(server_wait=1)
        port, starts = free_port(), self.base / "starts"
        starts.write_text("once\n")                                             # so this one does nothing wrong
        text = '{"thought": "", "tool": "write_file", "path": "out.txt", "content": "ok"}'
        server = shlex.join([sys.executable, str(HERE / "fake_model.py"), str(port), str(starts), "fails", text])
        script = f"[ -e {self.base}/hung ] && exec {server}; touch {self.base}/hung; exec sleep 600"
        code, out = self.cli("run", "make out.txt say ok", "--check", "grep -q ok out.txt", "--url", f"http://127.0.0.1:{port}/v1", "--hours", "0.02",
                             "--server-cmd", shlex.join(["bash", "-c", script]), limit=150)
        self.assertEqual((code, len(self.journal("server_start"))), (0, 2), out)

    @proves("P746")
    def test_a_server_command_that_never_answers_ends_the_run(self):
        self.settings(server_wait=0.5)
        code, out = self.cli("run", "make out.txt say ok", "--check", "grep -q ok out.txt", "--url", f"http://127.0.0.1:{free_port()}/v1",
                             "--server-cmd", "sleep 600", limit=120)
        self.assertEqual((code, len(self.journal("server_start"))), (3, 4), out)
        self.assertIn("has not answered at", out)

    @proves("P746")
    def test_a_server_command_that_ends_well_and_leaves_no_server_ends_the_run(self):
        """`docker run -d` with a container that dies. It was started again for ever, and nobody was told."""
        self.settings(server_wait=0.5)
        code, out = self.cli("run", "make out.txt say ok", "--check", "grep -q ok out.txt", "--url", f"http://127.0.0.1:{free_port()}/v1",
                             "--server-cmd", "true", limit=60)
        self.assertEqual((code, len(self.journal("server_start"))), (3, 4), out)
        self.assertIn("has not answered at", out)

    @proves("P20")
    def test_somebody_elses_server_is_left_alone(self):
        self.assertEqual(self.run_task(lambda n, body: WRITE, "--server-cmd", f"touch {self.base}/started"), 0, self.out)
        self.assertEqual((self.journal("server_start"), (self.base / "started").exists()), ([], False))

    @proves("P115")
    def test_a_server_that_goes_away_in_the_night_is_no_secret(self):
        self.asks_first()
        for name, what in (("gone", ("drop",)), ("hangs", ("hang",))):
            with self.subTest(name):
                self.again()
                self.model(lambda n, body: shell("touch b; false") if n < 1 else what if n < 4 else shell("touch c; sleep 4; false") if n < 5 else WRITE)
                proc = self.start("run", "make out.txt say ok", "--check", "grep -q ok out.txt", *self.options("--hours", "0.1", "--first-token-seconds", "1"))
                self.wait_for(lambda: (self.root / ".untildone/state.json").exists() and self.state().get("trouble"), 30)
                self.assertIn("  WAITING: the model server", self.cli("status")[1])
                out = proc.communicate(timeout=120)[0].decode()
                self.assertEqual((proc.returncode, out.count("the model server "), out.count("the model server works again")), (0, 2, 1), out)
                self.assertNotIn("trouble", self.state())

    @proves("P115")
    def test_a_run_that_never_had_a_server_says_so_in_its_report(self):
        url = f"http://127.0.0.1:{free_port()}/v1"
        code, out = self.cli("run", "x", "--check", "false", "--url", url, "--hours", "0.0005")
        for text in (out, self.cli("status")[1]):
            self.assertIn(f"  When it ended, no model server answers at {url}\n", text)
        self.assertEqual(code, 2)
        self.model(lambda n, body: WRITE)                                       # and nothing of it when it goes on
        self.assertEqual(self.cli("run", *self.options("--effort", "1"))[0], 5, self.out)
        self.assertNotIn("no model server", self.out)

    @proves("P115", "P4")
    def test_a_server_that_says_nothing_is_no_secret_before_the_first_wait_is_over(self):
        self.settings(second=0.05)                                              # 60 s are 3
        self.model(lambda n, body: ("hang",))
        began = time.monotonic()
        code, out = self.cli("run", "x", "--check", "false", *self.options("--hours", "0.004", "--first-token-seconds", "180"))
        self.assertEqual((code, time.monotonic() - began < 24), (2, True), out)
        self.assertEqual(out.count("It may still be loading the model\nWaiting until it works"), 1, out)
        self.assertRegex(out, r"When it ended, the model server takes requests, but says nothing: not a word in the last 1\d seconds\n")

    @proves("P115")
    def test_a_draft_does_not_wait_for_a_server_that_is_gone(self):
        self.model(lambda n, body: ("drop",))
        code, out = self.cli("draft", "make out.txt", "--url", self.models[-1].url, limit=60)
        self.assertEqual((code, "the model server keeps failing" in out, self.there("TASK.md")), (3, True, [False]), out)

    @unittest.skipUnless(sys.platform == "linux" and os.geteuid() == 0, "needs root, to make a small disk")
    @proves("P73", "P4")
    def test_the_time_limit_ends_the_wait_for_room(self):
        """The disk is full, so the server cannot be started again, and there is no worker that keeps the time."""
        records = self.root / ".untildone"
        records.mkdir()
        if subprocess.run(["mount", "-t", "tmpfs", "-o", "size=256k", "tmpfs", str(records)], capture_output=True).returncode:
            self.skipTest("no small disk here")
        self.addCleanup(subprocess.run, ["umount", "-l", str(records)])
        self.env["UNTILDONE_TEST_SETTINGS"] = json.dumps({"server_wait": 2})
        proc = self.start("run", "make out.txt say ok", "--check", "grep -q ok out.txt", "--url", "http://127.0.0.1:9/v1", "--hours", "0.003",
                          "--server-cmd", "sleep 1; false")
        self.wait_for(lambda: self.journal("server_start") if (records / "journal.jsonl").exists() else None, 10)
        with open(records / "fill", "wb", buffering=0) as file, self.assertRaises(OSError):
            while True:
                file.write(b"x" * 1024)
        out = proc.communicate(timeout=60)[0].decode()
        self.assertEqual(proc.returncode, 2, out)
        self.assertIn("cannot start another program", out)

    @proves("P82", "P19")
    def test_a_server_that_fails_every_request_costs_no_tries(self):
        self.in_minutes_or_with(second=0.05)
        def script(n, body):
            self.models[-1].failing = n < 9                  # 8 failures, a long wait, one more: another long wait
            return ("http", 500) if n < 9 else WRITE
        self.model(script)
        self.models[-1].failing = True
        proc = self.start("run", "make out.txt say ok", "--check", "grep -q ok out.txt", *self.options("--hours", "0.3", "--effort", "1"))
        self.wait_for(lambda: self.journal("server_fails"), 300)
        self.assertIn("fails every request", self.state()["trouble"])
        self.assertIn("fails every request", self.cli("status")[1])
        out = proc.communicate(timeout=300)[0].decode()
        self.assertEqual((proc.returncode, out.count("fails every request")), (0, 1), out)
        self.assertEqual([r["wait_s"] for r in self.journal("server_fails")], [30, 60])
        self.assertEqual((self.state()["steps"][0]["turns"], self.state()["steps"][0]["attempts"], self.journal("request_given_up")), (1, 1, []))
        self.assertNotIn("trouble", self.state())

    @proves("P82", "P4")
    def test_the_time_limit_ends_the_wait_for_a_server_that_fails(self):
        self.in_minutes_or_with(second=0.1)
        self.model(lambda n, body: ("http", 500)).failing = True
        code, out = self.cli("run", "make out.txt say ok", "--check", "grep -q ok out.txt", *self.options("--hours", "0.046" if SLOW else "0.006"), limit=260)
        self.assertEqual((code, self.state()["status"], self.state()["steps"][0]["turns"]), (2, "incomplete", 0), out)
        self.assertGreaterEqual(len(self.journal("server_fails")), 1)
        self.assertIn("fails every request", out)

    @proves("P84")
    def test_a_request_the_server_does_not_take_is_made_simpler(self):
        for name, bad, error in (("a field", lambda b: "reasoning_effort" in b, (400, "Input should be 'low', 'medium' or 'high'")),
                                 ("a schema", lambda b: "response_format" in b, (500, "failed to parse grammar")),
                                 ("a system message", lambda b: b["messages"][0]["role"] == "system", (400, "System role not supported")),
                                 ("a begun answer", lambda b: b["messages"][-1]["role"] == "assistant", (422, "Expected last role User"))):
            with self.subTest(name):
                self.again()
                self.assertEqual(self.run_task(lambda n, body: ("http", *error) if bad(body) else WRITE if name != "a begun answer" else
                                               {"thought": "", "tool": "write_file", "path": "out.txt"} if kind(body) == "action" else "ok\n```"), 0, self.out)
                self.assertEqual(self.journal("server_error"), [])

    @proves("P9")
    def test_an_address_without_a_model_server(self):
        self.model(lambda n, body: WRITE)
        code, out = self.cli("run", "x", "--url", self.models[-1].url[:-2] + "v2", "--hours", "0.03", limit=30)
        said = "/v1 does" if os.environ.get("UNTILDONE_BIN") else "HTTP 404"                                  # the right address is known: it is named
        self.assertEqual((code, said in out, self.requests, self.state()["status"]), (3, True, [], "not started"), out)

    @proves("P9")
    @unittest.skipUnless(os.environ.get("UNTILDONE_BIN"), "the Python version is not changed any more")
    def test_a_web_server_without_any_model_server(self):
        class Quiet(BaseHTTPRequestHandler):                                                                    # answers a POST with 501, as `python3 -m http.server`
            def log_message(self, *_):
                pass

            def do_GET(self):
                self.send_error(404)

        server = ThreadingHTTPServer(("127.0.0.1", 0), Quiet)
        self.addCleanup(server.server_close)
        self.addCleanup(server.shutdown)
        threading.Thread(target=server.serve_forever, daemon=True).start()
        code, out = self.cli("run", "x", "--url", f"http://127.0.0.1:{server.server_port}/v1", "--hours", "0.03", limit=60)
        self.assertEqual((code, "does not work as a model server" in out, self.state()["status"]), (3, True, "not started"), out)


class Replies(Case):
    @proves("P83")
    def test_a_slow_reply_goes_on_where_the_limit_cut_it(self):
        def script(n, body):
            if kind(body) == "action":
                return {"thought": "", "tool": "write_file", "path": "out.txt"}
            have = body["messages"][-1]["content"].split("```")[-1].partition("\n")[2] if body["messages"][-1]["role"] == "assistant" else ""
            return "slow", (LONG[len(have):] if LONG.startswith(have) else "```\n" + LONG) + "```"
        self.assertEqual(self.run_task(script, "--turn-seconds", "4", "--hours", "0.1", check=WHOLE, limit=300), 0, self.out)
        self.assertEqual(self.text("out.txt"), LONG)
        self.assertEqual((len(self.journal("reply_continued")), self.journal("no_action")), (2, []))        # 25 s of text: 4, 8 and the rest

    @proves("P83")
    def test_the_same_when_the_model_may_think(self):
        """The content of a file is asked without a thought then too (P153), so it can be gone on with. It was cut at the limit, and half a file was saved."""
        def script(n, body):
            if kind(body) == "action":
                return {"thought": "", "tool": "write_file", "path": "out.txt"}
            have = body["messages"][-1]["content"].split("```")[-1].partition("\n")[2] if body["messages"][-1]["role"] == "assistant" else ""
            return "slow", (LONG[len(have):] if LONG.startswith(have) else "```\n" + LONG) + "```"
        self.assertEqual(self.run_task(script, "--turn-seconds", "4", "--hours", "0.1", "--think", "on", check=WHOLE, limit=300), 0, self.out)
        self.assertEqual((self.text("out.txt"), len(self.journal("reply_continued")), self.journal("no_action")), (LONG, 2, []))
        self.assertEqual([r["partial"] for r in self.journal("turn")], [False])

    @proves("P83")
    def test_a_reply_that_never_ends_is_not_gone_on_with_for_ever(self):
        def script(n, body):
            return WRITE if n > 60 else ("drip",) if kind(body) == "text" else {"thought": "", "tool": "write_file", "path": "out.txt"}
        self.run_task(script, "--turn-seconds", "1", "--ctx", "1400", "--attempts", "1", "--turns", "1", "--hours", "0.02")
        self.assertEqual([r["cut"] for r in self.journal("no_action")], ["length"], self.journal())
        self.assertTrue(all(r["chars"] <= 5 * 350 for r in self.journal("reply_continued")))          # a reply is a quarter of the window

    @proves("P21")
    def test_no_first_token(self):
        self.assertEqual(self.run_task(lambda n, body: ("hang",) if n < 1 else WRITE), 0, self.out)
        self.assertEqual([r["next_wait_s"] for r in self.journal("no_first_token")], [6])

    @proves("P4", "P22")
    def test_a_server_that_takes_the_small_questions_and_says_nothing(self):
        """Before the first request for work the server is asked whether it knows the model and how large the window is. With a limit of 11 seconds
        the run took 360, as the wait for the first word has its own 180 seconds and did not know the limit."""
        for listed in (False, True):
            class Silent(BaseHTTPRequestHandler):
                def log_message(self, *_):
                    pass

                def do_GET(self):
                    body = json.dumps({"data": [{"id": "m"}]}).encode() if listed and self.path == "/v1/models" else b""
                    self.send_response(200 if body else 404)
                    self.send_header("Content-Length", str(len(body)))
                    self.end_headers()
                    self.wfile.write(body)

                def do_POST(self):
                    time.sleep(300)
            server = ThreadingHTTPServer(("127.0.0.1", 0), Silent)
            server.daemon_threads = True
            threading.Thread(target=server.serve_forever, daemon=True).start()
            self.addCleanup(server.shutdown)
            with self.subTest(listed=listed):
                self.again()
                began = time.monotonic()
                code, out = self.cli("run", "x", "--check", "false", "--url", f"http://127.0.0.1:{server.server_port}/v1", "--model", "m", "--hours", "0.002", limit=100)
                self.assertEqual((code, self.state()["status"]), (2, "incomplete"), out)
                self.assertLess(time.monotonic() - began, 40)

    @proves("P21")
    def test_after_a_hang_the_next_one_is_not_waited_for_longer(self):
        """The time doubled with each hang and stayed: after some hours a server that hung again was only noticed after half an hour."""
        self.assertEqual(self.run_task(lambda n, body: WRITE if n == 3 else ("hang",) if n in (0, 2) else shell("ls"), check="test -s out.txt"), 0, self.out)
        self.assertEqual([r["next_wait_s"] for r in self.journal("no_first_token")], [6, 6])

    @proves("P22")
    def test_silence_in_the_middle_of_a_reply(self):
        self.assertEqual(self.run_task(lambda n, body: ("stall", '{"thought":"I') if n < 1 else WRITE), 0, self.out)
        self.assertEqual([r["cut"] for r in self.journal("no_action")], ["stall"])
        self.assertIn("1 reply cut (stall)", self.out)

    @proves("P22")
    def test_a_reply_that_takes_too_long(self):
        self.assertEqual(self.run_task(lambda n, body: ("drip",) if n < 1 else WRITE, "--turn-seconds", "2"), 0, self.out)
        rows = [json.loads(line) for line in self.text(".untildone/transcript.jsonl").splitlines()]
        self.assertEqual([r["cut"] for r in rows], ["turn-time", ""])
        self.assertLess(rows[0]["t"] - self.journal("attempt")[0]["t"], 5)
        self.assertEqual(len(self.journal("reply_continued")), 1)              # P83: it is not thrown away

    @proves("P22", "P4")
    def test_a_reply_does_not_outlast_the_run(self):
        self.assertEqual(self.run_task(lambda n, body: ("drip",), "--turn-seconds", "100", "--hours", "0.0015"), 2, self.out)
        self.assertLess(self.journal("end")[0]["t"] - self.journal("worker_start")[0]["t"], 25)
        self.assertEqual(self.state()["steps"][0]["turns"], 0)                 # nothing came, so it is no turn

    @proves("P23")
    def test_an_action_in_a_loop_is_not_taken(self):
        self.asks_first()
        self.assertEqual(self.run_task(lambda n, body: json.dumps(shell("echo x > bad.txt")) + " and so on" * 200 if n < 1 else WRITE), 0, self.out)
        self.assertEqual(([r["problem"] for r in self.journal("no_action")], self.there("bad.txt")), (["repetition"], [False]))

    @proves("P23")
    def test_repeated_text_is_cut_while_it_streams(self):
        self.assertEqual(self.run_task(lambda n, body: ("forever", "didn' ") if n < 2 else WRITE), 0, self.out)
        self.assertEqual([r["cut"] for r in self.journal("no_action")], ["repetition"] * 2)

    @proves("P270")
    def test_the_cells_of_a_board_are_no_loop(self):
        """Nine equal lines were cut as a loop and thrown away, each time that the page was written."""
        page = "<div id=board>\n" + '    <button class="cell" onclick="play(this)"></button>\n' * 9 + "</div>\n"
        self.assertEqual(self.run_task(lambda n, body: page + "```" if kind(body) == "text" else {"thought": "", "tool": "write_file", "path": "board.html"},
                                       task="Write board.html.", check="grep -q '</div>' board.html"), 0, self.out)
        self.assertEqual((self.text("board.html"), self.journal("no_action")), (page, []))

    @proves("P24")
    def test_thinking_without_acting_is_cut(self):
        self.asks_first()
        self.assertEqual(self.run_task(lambda n, body: ("think", 200_000) if n < 2 else WRITE), 0, self.out)
        self.assertEqual([r["cut"] for r in self.journal("no_action")], ["thinking"] * 2)
        sizes = [r["thinking"] for r in self.journal("no_action")]
        self.assertTrue(400 < sizes[0] <= 500 and 800 < sizes[1] <= 900, sizes)
        self.assertIn("maybe option", self.requests[2]["messages"][-1]["content"])          # what it thought is given back

    @proves("P24")
    def test_a_thought_that_ran_out_of_time_or_room_is_given_back_too(self):
        """With a slow machine or a small window that limit comes before the one for thoughts, each time, and the thought was lost."""
        for cut, answer in (("turn-time", ("ponder",)), ("length", ("think", 2000, "length"))):
            with self.subTest(cut=cut):
                self.again()
                self.asks_first()
                self.assertEqual(self.run_task(lambda n, body: answer if n < 1 else WRITE, "--think", "on", "--turn-seconds", "3"), 0, self.out)
                self.assertEqual([r["cut"] for r in self.journal("no_action")], [cut])
                self.assertRegex(self.requests[1]["messages"][-1]["content"], r"(?s)You have thought enough:.*aybe option.*Decide now")

    @proves("P24")
    def test_the_room_to_think_has_an_end(self):
        self.run_task(lambda n, body: ("think", 100_000) if n < 12 else WRITE)
        sizes = [len(json.loads(line)["thinking"]) for line in self.text(".untildone/transcript.jsonl").splitlines()]
        self.assertTrue(16000 < max(sizes) <= 16100 and sizes[:3] == sorted(sizes[:3]), sizes)

    @proves("P24")
    def test_a_model_that_always_thinks_long_still_gets_to_act(self):
        for inline in (False, True):
            with self.subTest(inline=inline):
                self.again()
                self.assertEqual(self.run_task(lambda n, body: ("thinks", 5000, WRITE, inline)), 0, self.out)
                self.assertIn("thinking", {r["cut"] for r in self.journal("no_action")})


if __name__ == "__main__":
    unittest.main()
