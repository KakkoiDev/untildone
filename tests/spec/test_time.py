"""Time. A run ends near its limit; a program that is slow and right is a success; one that hangs never is; nothing it started stays."""
import socket
import sys
import time
import unittest

from harness import WRITE, Case, alive, kind, proves, wants_file

RIGHT = "import sys\nprint(sum(int(w) for w in open(sys.argv[1]).read().split()), flush=True)\n"
CHECK = "python3 sum.py in.txt | diff - in.out"


class Programs(Case):
    not_about = ("to-the-end",)   # see aside_from

    """The model writes its program at once and has no other. The person has the example in.txt and in.out."""

    def verdict(self, program, *extra, check=""):
        self.tearDown()
        self.setUp()
        self.put("in.txt", "3 4\n")
        self.put("in.out", "7\n")

        def script(n, body):
            if kind(body) == "plan":
                return {"steps": [{"asked": "the program", "file": "sum.py", "do": "Do it", "contains": ["="]}]}
            return {**WRITE, "path": "sum.py", "content": program} if kind(body) == "action" or wants_file(body) else {"command": "none"}
        return self.run_task(script, "--rework", "0", "--effort", "1", "--hours", "0.1", *extra,
                             task="Write sum.py. `python3 sum.py FILE` prints the sum of the numbers. in.out is what is printed for `python3 sum.py in.txt`.", check=check)

    @proves("P42", "P600")
    def test_a_program_that_hangs_is_never_a_success_and_leaves_nothing(self):
        """Each prints the right answer first: only that it does not end is wrong with it."""
        away = "import subprocess\nchild = subprocess.Popen([sys.executable, '-c', 'import time; time.sleep(999)'], start_new_session=True)\nopen('pid', 'a').write(f'{child.pid}\\n')\nchild.wait()\n"
        for name, more in {"a loop": "while True:\n    pass\n", "printing for ever": "while True:\n    print(7)\n",
                           "the keyboard": "while True:\n    try:\n        input()\n    except EOFError:\n        pass\n", "a child of its own session": away}.items():
            with self.subTest(name):
                program = RIGHT + "import os\nopen('pid', 'a').write(f'{os.getpid()}\\n')\n" + more
                self.assertIn(self.verdict(program, "--check-seconds", "1", check=CHECK), (4, 5), self.out)
                for pid in self.text("pid").split():
                    self.assertFalse(alive(pid), f"{pid} is still there")

    @proves("P600")
    def test_a_program_that_takes_seconds_and_is_right_is_a_success(self):
        self.assertEqual(self.verdict("import time\ntime.sleep(1.5)\n" + RIGHT, check='test "$(python3 sum.py in.txt)" = 7'), 0, self.out)

    @proves("P42")
    def test_what_a_right_program_leaves_behind_is_ended(self):
        away = ("import subprocess\nfor own in (False, True):\n"
                "    child = subprocess.Popen([sys.executable, '-c', 'import time; time.sleep(999)'], start_new_session=own, stdout=subprocess.DEVNULL)\n"
                "    open('pid', 'a').write(f'{child.pid}\\n')\n")
        self.assertEqual(self.verdict(RIGHT + away, check=CHECK), 0, self.out)
        pids = self.text("pid").split()
        self.assertGreater(len(pids), 1)
        for pid in pids:
            self.assertFalse(alive(pid), f"{pid} is still there")

    @proves("P190")
    def test_an_exit_code_of_the_program_is_not_taken_for_a_time_out(self):
        """124 is what a command gives that was stopped. Here the program says it itself, on an empty file."""
        program = "import sys\nif not open(sys.argv[1]).read():\n    sys.exit(124)\n" + RIGHT
        self.assertEqual(self.verdict(program), 0, self.out)
        self.assertIn("WHAT WAS TESTED", self.out)
        self.assertNotIn("did not end", self.out)


class VeryLong(Case):
    """"No limit" is said with a very large number, or with inf."""

    def test_a_very_long_wait_for_the_first_word_does_not_make_a_slow_load_a_frozen_worker(self):
        """The sign of life promised the next one after more seconds than a duration holds, which made the promise one of long ago:
        the worker was killed again and again while the model was loading."""
        self.asks_first()
        for seconds in ("inf", "10000000000"):
            with self.subTest(seconds):
                self.again()
                self.settings(poll=0.2, grace=1)
                handler = self.model(lambda n, body: WRITE, props=False, loaded=[{"name": "bad", "context_length": 8192}]).server.RequestHandlerClass
                answer = handler.do_POST

                def loads(request, answer=answer):
                    if request.path == "/api/generate":                          # as Ollama loads a model
                        time.sleep(2.5)
                    answer(request)
                handler.do_POST = loads
                code, _ = self.cli("run", "make out.txt say ok", "--check", "grep -q ok out.txt", *self.options("--first-token-seconds", seconds), limit=40)
                self.assertEqual((code, self.journal("worker_restart")), (0, []), self.out)


    def test_a_task_that_uses_up_its_tries_does_not_go_round_for_ever_in_a_line_with_a_very_long_slice(self):
        """Nine times the slice was more than a duration holds, so every run that ended had "used up its slice": back in line, 297 times in 25 s."""
        self.asks_first()
        self.model(lambda n, body: {**WRITE, "content": f"no {n}"})
        self.cli("queue", "add", "make out.txt say ok", "--check", "grep -q ok out.txt")
        code, _ = self.cli("queue", "run", "--slice", "400000", "--", *self.options("--attempts", "1", "--turns", "2", "--rework", "0", "--hours", "400000"), limit=45)
        self.assertEqual(code, 1, self.out)
        self.assertIn("not finished: it stopped before its time", self.cli("queue")[1])


class Limits(Case):
    HANG = "test -f out.txt && python3 -c 'import time; time.sleep(999)'"

    @proves("P686", "P4")
    def test_a_check_that_hung_is_not_waited_for_again_and_again_after_the_limit(self):
        """It was run five times more after the limit, 10 s each: a run of 4 s took almost a minute."""
        self.asks_first()
        began = time.monotonic()
        self.assertEqual(self.run_task(lambda n, body: WRITE, "--hours", "0.001", check=self.HANG), 2, self.out)
        self.assertLess(time.monotonic() - began, 27, self.out)
        self.assertIn("stopped after", self.out)

    @proves("P4")
    def test_a_check_that_the_limit_cut_off_is_looked_at_again_with_its_ten_seconds(self):
        """The last look began shortly before the limit and gave a check of 6 seconds the 3 that were left: a right program, whose check
        had just passed, was FAILED. Begun a moment later it would have had 10."""
        self.asks_first()
        self.assertEqual(self.run_task(lambda n, body: WRITE, "--hours", "0.0025", check="grep -q ok out.txt && sleep 6"), 0, self.out)
        self.assertEqual(self.journal("regressed"), [], self.out)

    @proves("P4")
    def test_a_server_that_takes_every_call_and_says_nothing_does_not_hold_the_run_up(self):
        """18 seconds were 40: each small question about the server waited its five seconds, also when the run had less."""
        with socket.create_server(("127.0.0.1", 0)) as silent:                     # the system takes the calls; nobody reads them
            began = time.monotonic()
            code, out = self.cli("run", "make out.txt", "--check", "grep -q ok out.txt", "--model", "x", "--hours", "0.0006", "--url", f"http://127.0.0.1:{silent.getsockname()[1]}/v1")
        self.assertEqual(code, 2, out)
        self.assertLess(time.monotonic() - began, 15, out)

    @proves("P4", "P160")
    def test_what_is_gone_is_not_said_to_pass_when_no_server_answered_until_the_limit(self):
        """"Step 1: this passes: grep -q ok out.txt", and out.txt had been deleted since the run before."""
        self.steps("make out.txt | grep -q ok out.txt\nmake two.txt | grep -q ok two.txt")
        self.assertEqual(self.run_task(lambda n, body: {**WRITE, "path": "two.txt"} if n else WRITE, task="TASK.md"), 0, self.out)
        (self.root / "out.txt").unlink()
        code, out = self.cli("run", "--url", "http://127.0.0.1:9/v1", "--hours", "0.0006")
        self.assertEqual(code, 2, out)
        self.assertNotIn("this passes: grep -q ok out.txt", out)
        self.assertIn("this passes: grep -q ok two.txt", out)
        self.assertIn("ran out before step 1 was done, and the model server was not working", out)

    @proves("P685")
    def test_a_limit_of_nothing_is_refused_before_anything_begins(self):
        """--command-seconds 0 stopped every command after a tenth of a second, and --turns 0 with --effort 0 never asked the model and never ended."""
        for option in ("--turns", "--command-seconds", "--check-seconds"):
            with self.subTest(option):
                code, out = self.cli("run", "x", "--check", "true", option, "0", "--url", "http://127.0.0.1:9/v1", "--hours", "0.001")
                self.assertEqual(code, 2, out)
                self.assertIn(option, out)
                self.assertFalse((self.root / ".untildone").exists(), out)


if __name__ == "__main__":
    unittest.main()
