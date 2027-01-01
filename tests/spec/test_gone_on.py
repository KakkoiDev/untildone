"""A run that is interrupted, at any place and in any way, goes on where it was: the verdict is the one without the interruption, what is the person's
stays, and nothing is left running.

Every case has a place to pause at (a request to the model, or a program that waits) and a way to end the run there. A right program and a wrong one.
"""
import os
import signal
import sys
import threading
import time

from harness import WRITE, Case, alive, aside_from, kind, proves, wants_file
from test_lastlooks import LOOKS, ONCE, RULE, SHOW, LastLooks

# The program of the person's task keeps what it is given in box.txt: an interrupted check leaves half of it behind.
TASK = ("Write box.py. `python3 box.py put WORD` keeps a word in box.txt, `python3 box.py list` prints how many there are and the words, sorted. "
        "try.out is what is printed for `bash try.sh`.")
TRY = "python3 box.py put tea\npython3 box.py put milk\npython3 box.py list\n"
BOX = ("import os, sys, time\nif sys.argv[1] == 'list' and {where} and not os.path.exists({here!r}):\n    open({here!r}, 'w').write(str(os.getpid()))\n    until = time.time() + 40\n    while time.time() < until and not os.path.exists({here!r} + \'.go\'):\n        time.sleep(0.1)\n"
       "old = open('box.txt').read().split() if os.path.exists('box.txt') else []\n"
       "if sys.argv[1] == 'put':\n    open('box.txt', 'w').write(' '.join({kept} + sys.argv[2:]))\nelse:\n    print(len(old), *sorted(old))\n")
WAYS = ("ctrl_c", "kill", "kill_9_of_the_worker", "kill_9_of_the_supervisor", "kill_9_of_both", "a_closed_terminal")


class Interrupted(Case):
    not_about = ("to-the-end",)           # not about the rules of a task, for which the window of these runs is too small
    def fresh_folder(self):
        self.tearDown()
        self.setUp()
        self.put("try.sh", TRY)
        self.put("try.out", "2 milk tea\n")

    def box(self, right, where="False"):
        return BOX.format(where=where, here=str(self.base / "here"), kept="old" if right else "[]")

    def interrupted(self, script, way, reached, *args, task=TASK):
        """Starts the run, ends it in this way when `reached()`, and gives the same command again where the way ends the run. The exit code."""
        self.model(script)
        words = ["run", task, *self.options("--rework", "0", "--effort", "3", "--hours", "0.1", "--first-token-seconds", "60", "--turn-seconds", "90",
                                            "--command-seconds", "60", *args)]
        closed = way == "a_closed_terminal"
        proc = self.start(*words, start_new_session=closed)
        self.wait_for(reached, 30, "the place was not reached")
        time.sleep(0.2)
        worker = self.worker_pid()
        if way == "ctrl_c":
            proc.send_signal(signal.SIGINT)
        elif way == "kill":
            proc.send_signal(signal.SIGTERM)
        elif way == "kill_9_of_the_worker":
            os.kill(worker, signal.SIGKILL)
        elif way == "kill_9_of_the_supervisor":
            proc.kill()
        elif way == "kill_9_of_both":
            os.kill(worker, signal.SIGSTOP)                                  # so that it does not end by itself
            proc.kill()
            os.kill(worker, signal.SIGKILL)
        else:
            proc.stdout.close()
            os.killpg(proc.pid, signal.SIGHUP)
        self.release()
        if way in ("kill_9_of_the_worker", "a_closed_terminal"):
            code = self.ended(proc, 90)
            self.out = "" if closed else proc.stdout.read().decode()
        else:
            self.assertEqual(self.ended(proc, 30), 130 if way in ("ctrl_c", "kill") else -signal.SIGKILL)
            code, _ = self.cli(*words, limit=90)
        self.wait_for(lambda: not alive(worker), 5, "a worker was left behind")
        return code

    def model_pause(self, script, at):
        """The model says nothing for the first request that `at` picks, until the run was ended. Returns (script, reached)."""
        here, go = threading.Event(), threading.Event()
        self.release = go.set

        def paused(n, body):
            if not here.is_set() and at(n, body):
                here.set()
                go.wait(30)
            return script(n, body)
        return paused, here.is_set

    def writer(self, program):
        def script(n, body):
            if kind(body) == "plan":
                return {"steps": [{"asked": "the program", "file": "box.py", "do": "Do it", "contains": ["="]}]}
            return {**WRITE, "path": "box.py", "content": program} if kind(body) == "action" or wants_file(body) else {"command": "none"}
        return script

    def waiting(self, way, where):
        """A program that waits the first time it is at this place, which is in a check or in the look at the end."""
        for right, codes in ((True, (0,)), (False, (4, 5))):
            with self.subTest(way, right=right):
                self.fresh_folder()
                program = self.box(right, where)
                here = self.base / "here"
                self.release = (self.base / "here.go").touch if way == "a_closed_terminal" else lambda: None
                if not right and "final-look" in where:
                    continue                                                 # a wrong program never gets to the end
                code = self.interrupted(self.writer(program), way, lambda: here.exists() and here.read_text())
                self.assertIn(code, codes, self.out)
                self.wait_for(lambda: not alive(int(here.read_text())), 5, "the program was left running")
                self.assertEqual((self.text("try.sh"), self.text("try.out"), self.text("a.txt")), (TRY, "2 milk tea\n", "a\n"))
                self.assertEqual(self.text("box.py"), program)

    def at_request(self, way, at):
        for right, codes in ((True, (0,)), (False, (4, 5))):
            with self.subTest(way, right=right):
                self.fresh_folder()
                script, reached = self.model_pause(self.writer(self.box(right)), at)
                self.assertIn(self.interrupted(script, way, reached), codes, self.out)
                self.assertEqual((self.text("try.sh"), self.text("try.out"), self.text("a.txt")), (TRY, "2 milk tea\n", "a\n"))


class GoneOn(Interrupted):
    """One test for each phase and way."""


PHASES = {
    "planning": lambda self, way: self.at_request(way, lambda n, body: kind(body) == "plan"),
    "writing": lambda self, way: self.at_request(way, lambda n, body: kind(body) == "action" or wants_file(body)),
    "checking": lambda self, way: self.waiting(way, "'final-look' not in os.getcwd()"),
    "the_look_at_the_end": lambda self, way: self.waiting(way, "'final-look' in os.getcwd()"),
}
for phase, body in PHASES.items():
    for way in WAYS:
        def test(self, body=body, way=way):
            body(self, way)
        test.__name__ = test.__qualname__ = f"test_{way}_while_{phase}"
        setattr(GoneOn, test.__name__, proves("P645")(test))


class Proposals(Interrupted):
    def proposed(self, way):
        self.fresh_folder()
        self.put("TASK.md", "# A goal\n\n## Steps\n- [ ] make the greeting right\n")
        script_ran = self.base / "here"
        tried = f"echo ruined > a.txt; echo x > made.txt; test -e '{script_ran}' || {{ echo $$ > '{script_ran}'; sleep 40; }}; grep -q ok out.txt"

        def script(n, body):
            return {"check": tried} if kind(body) == "command" else {**WRITE} if kind(body) == "action" or wants_file(body) else {"command": "none"}
        self.release = lambda: None
        self.interrupted(script, way, lambda: script_ran.exists() and script_ran.read_text(), task="TASK.md")
        self.assertEqual((self.text("a.txt"), self.there("made.txt")), ("a\n", [False]), self.out)


for way in WAYS[:-1]:
    def test(self, way=way):
        self.proposed(way)
    test.__name__ = test.__qualname__ = f"test_{way}_while_a_proposed_check_is_tried"
    setattr(Proposals, test.__name__, proves("P52")(test))


class OtherVersions(Interrupted):
    def versions(self, way):
        """The first program is wrong, and the run is ended while the model is asked for another one."""
        for right, codes in ((True, (0,)), (False, (4, 5))):
            with self.subTest(way, right=right):
                self.fresh_folder()
                asked = []

                def script(n, body):
                    if kind(body) == "plan" or not (kind(body) == "action" or wants_file(body)):
                        return self.writer("")(n, body)
                    asked.append(n)
                    return self.writer(self.box(right and len(asked) > 1))(n, body)
                paused, reached = self.model_pause(script, lambda n, body: len(asked) == 1 and (kind(body) == "action" or wants_file(body)))
                self.assertIn(self.interrupted(paused, way, reached), codes, self.out)
                self.assertEqual((self.text("try.sh"), self.text("try.out"), self.text("a.txt")), (TRY, "2 milk tea\n", "a\n"))


class Rules(Interrupted):
    show, writer_of_show = LastLooks.show, LastLooks.writer

    def rules(self, way):
        """The run is ended while it tries the rules of the task (P201): the broken rule is still found."""
        self.fresh_folder()
        self.writer = self.writer_of_show
        script, reached = self.model_pause(self.show(), lambda n, body: RULE in body["messages"][-1]["content"] and self.journal("rule_tried"))
        self.assertEqual(self.interrupted(script, way, reached, *LOOKS, task=SHOW), 0, self.out)
        self.assertEqual(self.text("show.py"), ONCE, self.out)


class Anew(Interrupted):
    @proves("P123", "P645")
    @aside_from("to-the-end")
    def test_fresh_after_a_run_that_was_killed(self):
        self.fresh_folder()
        script, reached = self.model_pause(self.writer(self.box(True)), lambda n, body: kind(body) == "action" or wants_file(body))
        self.model(script)
        words = ["run", TASK, *self.options("--rework", "0", "--hours", "0.1", "--first-token-seconds", "60", "--turn-seconds", "90")]
        proc = self.start(*words)
        self.wait_for(reached, 30, "the place was not reached")
        proc.kill()
        proc.wait()
        self.release()
        code, out = self.cli(*words, "--fresh")
        self.assertEqual((code, len(list(self.root.glob(".untildone/previous-*"))), len(self.journal("interrupted_attempt"))), (0, 1, 0), out)
        self.assertEqual((self.text("try.sh"), self.text("try.out"), self.text("a.txt")), (TRY, "2 milk tea\n", "a\n"))


class Strays(Interrupted):
    def stray(self, way, where):
        """The program starts one that leaves its group, and waits: both are gone after the interruption."""
        self.fresh_folder()
        here = self.base / "here"
        starts = (f"import subprocess\nif {where} and not os.path.exists({str(here)!r}):\n"
                  f"    p = subprocess.Popen([{sys.executable!r}, '-c', 'import time; time.sleep(60)'], start_new_session=True)\n"
                  f"    open({str(here)!r}, 'w').write(str(p.pid))\n    time.sleep(40)\n")
        program = self.box(True).replace("import os, sys, time\n", "import os, sys, time\n" + starts)
        self.release = lambda: None
        try:
            self.assertEqual(self.interrupted(self.writer(program), way, lambda: here.exists() and here.read_text()), 0, self.out)
            self.wait_for(lambda: not alive(int(here.read_text())), 5, "what the program started was left running")
        finally:
            if here.exists() and here.read_text() and alive(int(here.read_text())):
                os.kill(int(here.read_text()), signal.SIGKILL)


for way in ("ctrl_c", "kill_9_of_both"):
    for cls, what, promise, body in ((OtherVersions, "another_version_is_drawn", "P645", OtherVersions.versions),
                                     (Rules, "the_rules_are_tried", "P291", Rules.rules),
                                     (Strays, "a_check", "P42", lambda self, way: self.stray(way, "'final-look' not in os.getcwd()")),
                                     (Strays, "the_look_at_the_end_with_a_stray", "P42", lambda self, way: self.stray(way, "'final-look' in os.getcwd()"))):
        def test(self, body=body, way=way):
            body(self, way)
        test.__name__ = test.__qualname__ = f"test_{way}_while_{what}"
        setattr(cls, test.__name__, proves(promise)(test))
del cls
