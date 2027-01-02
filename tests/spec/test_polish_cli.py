"""What a person reads at the command line, and what was not true in it: who wrote a check, what the line says of a task, what was not tried."""
import json

from harness import WRITE, Case, aside_from, kind, proves, shell, wants_file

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
