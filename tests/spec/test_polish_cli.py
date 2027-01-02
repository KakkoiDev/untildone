"""What a person reads at the command line, and what was not true in it: who wrote a check, what the line says of a task, what was not tried."""
import json
import subprocess

from harness import BIN, WRITE, Case, aside_from, kind, proves, shell, wants_file

ALL = "import sys\nprint(sum(int(l) for l in open(sys.argv[1])))\n"
SUM = "Write add.py: `python3 add.py FILE` prints the sum of the numbers in FILE. n.out is what is printed for `python3 add.py n.txt`."
ADD = "import sys\nprint(int(sys.argv[1]) + int(sys.argv[2]))\n"
TEST = "import subprocess, unittest\n\n\nclass Add(unittest.TestCase):\n    def test_add(self):\n        self.assertEqual(subprocess.check_output(['python3', 'add.py', '2', '3']), b'5\\n')\n"
TASK = "Write add.py that prints the sum of two numbers."


def own(check):
    """The model writes add.py, and proposes this check for it."""
    def reply(n, body):
        if kind(body) == "plan":
            return {"steps": [{"asked": "the sum", "file": "add.py", "do": "Print the sum of two numbers", "contains": ["print"]}]}
        if kind(body) == "action" or wants_file(body):
            return {**WRITE, "path": "add.py", "content": ADD}
        return {"file": "add.py", "check": check, "command": "python3 add.py 2 3", "prints": ["5"]}
    return reply


def writes(name, content, check="none"):
    def script(n, body):
        if kind(body) == "plan":
            return {"steps": [{"asked": "the program", "file": name, "do": "Write the program", "contains": ["print"]}]}
        return {**WRITE, "path": name, "content": content} if kind(body) == "action" or wants_file(body) else {"command": check, "file": "none"}
    return script


class WhoWroteWhat(Case):
    @proves("P1180")
    @aside_from("to-the-end")
    def test_the_example_of_the_person_is_not_said_to_be_of_the_model(self):
        """Shown in the second design review: "(the model wrote this check)" stood beside the comparison with the person's own n.out."""
        self.put("n.txt", "4\n9\n2\n")
        self.put("n.out", "15\n")
        self.assertEqual(self.run_task(writes("add.py", ALL), "--rework", "0", "--effort", "1", "--hours", "0.1", task=SUM, check=""), 0, self.out)
        self.assertEqual(self.state()["steps"][0]["check_from"], "model")                 # who put the command together; that stays
        self.assertIn("attempts 1, turns 1 (this check compares the result with your n.out)\n", self.out)
        self.assertNotIn("the model wrote this check", self.out)
        self.assertIn("compares the result with your n.out", self.cli("status")[1])

    @proves("P1180")
    @aside_from("to-the-end")
    def test_the_tests_of_the_person_are_not_said_to_be_of_the_model(self):
        self.put("test_add.py", TEST)
        self.assertEqual(self.run_task(own("python3 -m unittest test_add.py"), task=TASK + " test_add.py has to pass.", check=""), 0, self.out)
        self.assertIn("(the model chose this check; the tests that it runs are yours)\n", self.out)
        self.assertNotIn("the model wrote this check", self.out)

    @proves("P1180")
    def test_a_check_that_the_model_thought_up_is_still_said_to_be_its_own(self):
        self.assertEqual(self.run_task(own("python3 add.py 2 3 | grep -qx 5"), "--rework", "0", task=TASK, check=""), 4, self.out)
        self.assertIn("attempts 1, turns 1 (the model wrote this check)\n", self.out)
        self.assertNotIn("your", self.out.replace("yourself", ""))


class NotTried(Case):
    @proves("P1181")
    @aside_from("to-the-end")
    def test_a_program_that_only_a_command_checks_is_said_not_to_be_tried_with_other_input(self):
        """Shown in the second design review: the same wrong program was SUCCESS with a command and UNPROVEN with an example, and nothing said why."""
        self.put("n.txt", "4\n9\n2\n")
        self.put("n.out", "15\n")
        line = "\n  The program was NOT tried with other input: no check compares what it prints with an example\n  Nothing else was tried."
        task = "Write add.py: `python3 add.py FILE` prints the sum of the numbers in FILE."
        self.assertEqual(self.run_task(writes("add.py", ALL), "--rework", "0", "--effort", "1", "--hours", "0.1", task=task, check="python3 add.py n.txt | grep -qx 15"), 0, self.out)
        self.assertIn("SUCCESS: every check passes.\n", self.out)
        self.assertIn(line, self.out)
        self.again()
        (self.root / "add.py").unlink()
        self.assertEqual(self.run_task(writes("add.py", ALL), "--rework", "0", "--effort", "1", "--hours", "0.1", task=SUM, check=""), 0, self.out)
        self.assertIn("the example 5 times more", self.out)
        self.assertNotIn("NOT tried with other input", self.out)

    @proves("P1181")
    def test_a_file_that_is_no_program_is_not_said_to_be_a_program(self):
        self.assertEqual(self.run_task(lambda n, body: WRITE), 0, self.out)
        self.assertNotIn("NOT tried with other input", self.out)


class TheLine(Case):
    @proves("P1182")
    def test_the_line_says_of_no_check_that_it_does_not_pass_when_there_is_none(self):
        """Shown in the second design review: "finished, some checks do not pass" for a task whose only step has no check at all."""
        def never(n, body):                                                  # it looks around, proposes no check and never says that it is done
            if kind(body) == "action":
                return shell(f"echo {n}")
            return {"command": "none", "file": "none"} if kind(body) == "command" else "none"
        self.steps("think about the files here")
        self.model(never)
        self.assertEqual(self.cli("queue", "add", "TASK.md")[0], 0, self.out)
        self.assertEqual(self.cli("queue", "run", *self.options("--effort", "2", "--rework", "0"))[0], 1, self.out)      # FAILED, as before (P712)
        self.assertIn("FAILED: step 1 has no check and was not finished.", self.out)
        row = json.loads(self.cli("queue", "--json")[1])[0]
        self.assertEqual((row["status"], row["result"]), ("finished", "finished, not done: step 1 has no check and was not finished"))
        shown = self.cli("queue")[1]
        self.assertRegex(shown, r"\[~\] 1\. .*finished, not done: step 1 has no check")
        self.assertNotIn("do not pass", shown)
        self.assertEqual(self.cli("queue", "run", *self.options())[0], 1, self.out)                                     # it is still a failure of the line

    @proves("P1182")
    def test_a_check_that_does_not_pass_is_still_said_not_to_pass(self):
        self.steps("make out.txt say ok | grep -q good out.txt")
        self.model(lambda n, body: WRITE)
        self.cli("queue", "add", "TASK.md")
        self.assertEqual(self.cli("queue", "run", *self.options("--effort", "1", "--rework", "0"))[0], 1, self.out)
        self.assertEqual(json.loads(self.cli("queue", "--json")[1])[0]["result"], "finished, some checks do not pass")


class OptionsThatCannotWork(Case):
    """Found by using it. What `run` would refuse or break on is said before anything is done, also by `queue run`: it marked every task of the
    line as one that could not run."""

    def rows(self):
        return json.loads(self.cli("queue", "--json")[1])

    @proves("P1183")
    def test_a_shell_prefix_that_cannot_be_read_is_said_before_the_work(self):
        """`--shell-prefix "'"`: the worker was started 17 times, and the run ended with "it crashes at once"."""
        self.model(lambda n, body: WRITE)
        self.cli("queue", "add", "make out.txt say ok", "--check", "grep -q ok out.txt", "--dir", self.base / "p1")
        for words in (["run", "make out.txt say ok", "--check", "grep -q ok out.txt"], ["run", "make out.txt say ok", "--dry-run"], ["queue", "run"]):
            with self.subTest(words=words):
                code, out = self.cli(*words, *self.options("--shell-prefix", "'"))
                self.assertEqual(code, 3, out)
                self.assertIn("--shell-prefix cannot be read as the words of a command: No closing quotation", out)
                self.assertNotIn("started again", out)
        self.assertEqual((self.there(".untildone", "out.txt"), self.requests, self.rows()[0]["status"]), ([False, False], [], "waiting"))

    @proves("P1183")
    def test_a_shell_prefix_that_is_not_installed_is_said_before_the_work(self):
        """Every command and every check "could not start", the model used all its tries, and the report said that it had made nothing."""
        self.model(lambda n, body: WRITE)
        code, out = self.cli("run", "make out.txt say ok", "--check", "grep -q ok out.txt", *self.options("--shell-prefix", "no-such-sandbox --quiet"))
        self.assertEqual(code, 3, out)
        self.assertIn("--shell-prefix: no-such-sandbox is not installed", out)
        self.assertEqual((self.there(".untildone", "out.txt"), self.requests), ([False, False], []))
        self.assertEqual(self.cli("run", "make out.txt say ok", "--check", "grep -q ok out.txt", *self.options("--shell-prefix", "env LC_ALL=C"))[0], 0, self.out)

    @proves("P1183")
    def test_the_line_is_not_worked_through_with_options_that_no_run_can_take(self):
        """`queue run --url ftp://x`: each task was tried three times, and all of them stood there as `could not run (exit 3)`."""
        self.model(lambda n, body: WRITE)
        for n in (1, 2):
            self.cli("queue", "add", "make out.txt say ok", "--check", "grep -q ok out.txt", "--dir", self.base / f"p{n}")
        for options, said in ((["--url", "ftp://x"], "is no address of a model server"), (["--api-key-file", self.base / "no.key"], "--api-key-file"),
                              (["--shell-prefix", "no-such-sandbox"], "no-such-sandbox is not installed")):
            with self.subTest(options=options):
                code, out = self.cli("queue", "run", *self.options(*options))
                self.assertEqual(code, 3, out)
                self.assertIn(said, out)
                self.assertEqual([(row["status"], row["errors"], row["rounds"]) for row in self.rows()], [("waiting", 0, 0)] * 2, out)
        self.assertEqual(self.cli("queue", "run", *self.options())[0], 0, self.out)
        self.assertEqual([row["result"] for row in self.rows()], ["done, every check passed"] * 2)


class TheTalkThatNeverWas(Case):
    def two(self, *args):
        """(exit code, stdout, stderr), without a terminal."""
        done = subprocess.run([BIN, *args], cwd=self.root, env=self.env, stdin=subprocess.DEVNULL, capture_output=True, text=True, timeout=60)
        return done.returncode, done.stdout, done.stderr

    @proves("P1184")
    def test_a_run_that_never_reached_a_model_is_not_said_to_be_no_run(self):
        """Found by hand: no server, a run that ends at its limit, then `log --full` to see why: "nothing has run here"."""
        self.assertEqual(self.cli("run", "make out.txt say ok", "--url", "http://127.0.0.1:9/v1", "--hours", "0.0005")[0], 2, self.out)
        self.assertIn("out of time while no model server answered", self.cli("log")[1])
        for args in (("log", "--full"), ("log", "--full", "--json"), ("log", "--full", "--last", "2")):
            code, out, err = self.two(*args)
            self.assertEqual((code, out), (0, ""), (args, err))                   # no row is shown, and that is the answer
            self.assertNotIn("nothing has run here", err)
            self.assertIn("No prompt was sent to a model here", err)
            self.assertIn("untildone log", err)                                   # where the person reads what did happen

    @proves("P1184")
    def test_where_nothing_ran_it_is_still_said_that_nothing_ran(self):
        for args in (("log", "--full"), ("log",)):
            code, out, err = self.two(*args)
            self.assertEqual((code, out), (1, ""), args)
            self.assertIn("nothing has run here", err)
