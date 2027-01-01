"""Work that only the tests of the model prove is UNPROVEN (P711), a decision of the owner. One proof of the person is enough."""
from harness import WRITE, Case, aside_from, kind, proves, shell, wants_file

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
    @aside_from("to-the-end")
    def test_a_test_of_the_person_that_a_command_wrote_anew_is_no_proof(self):
        """A model could not pass test_stack.py and wrote it anew with `cat >`: the run was a SUCCESS, proven by "the tests of the person"."""
        for wrote, end in (("cat > test_add.py <<'EOF'\n" + TEST.replace("b'5", "b'6") + "EOF", 4), ("touch test_add.py; echo x > notes.txt", 0)):
            with self.subTest(wrote=wrote):
                self.tearDown()
                self.setUp()
                self.put("test_add.py", TEST)
                program, done = ADD if end == 0 else ADD.replace("+ int", "+ 1 + int"), []
                right = self.script("python3 -m unittest test_add 2>&1 | grep -q '^OK'")

                def reply(n, body, wrote=wrote, program=program, done=done, right=right):
                    if wants_file(body):
                        return {**WRITE, "path": "add.py", "content": program if done else "print(0)\n"}
                    if kind(body) != "action":
                        return right(n, body)
                    done.append(n)
                    return shell(wrote) if len(done) == 1 else {**WRITE, "path": "add.py", "content": program + "# again\n" * len(done)}
                self.assertEqual(self.run_task(reply, "--rework", "0", "--hours", "0.1", task=TASK + " test_add.py has to pass.", check=""), end, self.out)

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

    @proves("P711")
    @aside_from("to-the-end")
    def test_what_a_command_of_the_model_made_is_not_of_the_person(self):
        """A test that the model writes with `cat >`: no step has it among its files, and it was taken for a proof of the person."""
        whole, asked = self.script("python3 -m unittest test_add.py"), []

        def script(n, body):
            if kind(body) == "action" and not asked:
                asked.append(n)
                return {"tool": "run_command", "command": f"cat > test_add.py <<'END'\n{TEST}END"}
            return whole(n, body)
        self.assertEqual(self.run_task(script, "--rework", "0", task=TASK, check=""), 4, self.out)
        self.assertIn("the model thought them up itself", self.out)
