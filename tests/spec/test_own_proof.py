"""Work that only the tests of the model prove is UNPROVEN (P711), a decision of the owner. One proof of the person is enough."""
from harness import WRITE, Case, aside_from, kind, proves, wants_file

ADD = "import sys\nprint(int(sys.argv[1]) + int(sys.argv[2]))\n"
TEST = "import subprocess, unittest\n\n\nclass Add(unittest.TestCase):\n    def test_add(self):\n        self.assertEqual(subprocess.check_output(['python3', 'add.py', '2', '3']), b'5\\n')\n"
TASK = "Write add.py that prints the sum of two numbers."
OWN = "python3 add.py 2 3 | grep -qx 5"


class Proof(Case):
    def script(self, check=OWN):
        def reply(n, body):
            if kind(body) == "plan":
                return {"steps": [{"asked": "the sum", "file": "add.py", "do": "Print the sum of two numbers", "contains": ["print"]}]}
            if kind(body) == "action" or wants_file(body):
                return {**WRITE, "path": "add.py", "content": ADD}
            return {"file": "add.py", "check": check, "command": "python3 add.py 2 3", "prints": ["5"]}
        return reply

    @proves("P711")
    def test_a_test_of_the_model_alone_does_not_prove_its_work(self):
        self.assertEqual(self.run_task(self.script(), "--rework", "0", task=TASK, check=""), 4, self.out)
        self.assertIn("UNPROVEN: every check passes, but the model thought them up itself", self.out)
        self.assertIn("If this test is right:", self.out)

    @proves("P711")
    def test_the_person_can_accept_that_test(self):
        self.assertEqual(self.run_task(self.script(), "--rework", "0", task=TASK, check=""), 4, self.out)
        line = next(row for row in self.out.splitlines() if "If this test is right:" in row)
        check = self.state()["steps"][-1]["check"]
        self.assertIn(" --step 1 --check ", line)
        self.assertEqual(self.cli("rework", "--step", "1", "--check", check, *self.options())[0], 0, self.out)
        self.assertIn("SUCCESS", self.out)

    @proves("P711")
    @aside_from("to-the-end")
    def test_a_check_an_example_or_a_test_of_the_person_is_a_proof(self):
        self.assertEqual(self.run_task(self.script(), task=TASK, check=OWN), 0, self.out)
        for files, check in (({"in.sh": "python3 add.py 2 3\n", "in.out": "5\n"}, OWN), ({"test_add.py": TEST}, "python3 -m unittest test_add.py")):
            with self.subTest(files=list(files)):
                self.tearDown()
                self.setUp()
                for name, text in files.items():
                    self.put(name, text)
                task = TASK + (" in.out is what is printed for `bash in.sh`." if "in.sh" in files else " test_add.py has to pass.")
                self.assertEqual(self.run_task(self.script(check), task=task, check=""), 0, self.out)

    @proves("P711")
    def test_the_checks_of_a_draft_are_the_models_until_its_line_is_taken_out(self):
        self.model(self.script())
        self.assertEqual(self.cli("draft", TASK, "--url", self.models[-1].url)[0], 0, self.out)
        text = self.text("TASK.md")
        line = next(row for row in text.splitlines() if row.startswith("<!-- untildone draft:"))
        self.assertEqual(self.run_task(self.script(), "--rework", "0", task="TASK.md", check=""), 4, self.out)
        self.assertIn("take that line out of TASK.md", self.out)
        self.put("TASK.md", text.replace(line + "\n", ""))
        self.assertEqual(self.run_task(self.script(), "--rework", "0", task="TASK.md", check=""), 0, self.out)
