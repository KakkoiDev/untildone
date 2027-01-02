"""A look for words in the text of a program proves nothing of what the program does, whoever wrote the check (P1171). `untildone plan` writes such a
check when the person has nothing to compare and the program is there already; in the TASK.md it is a check of the person."""
from harness import WRITE, Case, aside_from, kind, proves, wants_file

WRONG = "# enumerate\nprint('wrong')\n"
RIGHT = "import sys\nfor n, line in enumerate(open(sys.argv[1]), 1):\n    print(n, line, end='')\n"
STEP = "number.py prints each line of a file with its number"
WORD = "grep -qF -- enumerate number.py"


class WordsInSource(Case):
    def writes(self, files, *extra, task="TASK.md", check=None):
        """The model writes these files, one after the other. Returns the exit code."""
        def script(n, body):
            for name, text in files.items():
                if wants_file(body, name):
                    return f"```\n{text}```"
            if kind(body) == "action":
                for name, text in files.items():
                    if not self.there(name)[0] or self.text(name) != text:
                        return {**WRITE, "path": name, "content": text}
                return {"thought": "", "tool": "done"}
            return "?"
        self.put("names.txt", "ann\nbob\n")
        self.put("names.out", "1 ann\n2 bob\n")
        return self.run_task(script, "--hours", "0.2", "--effort", "4", "--rework", "0", *extra, task=task, check=check)

    @proves("P1171", "P340", "P160")
    def test_a_word_in_the_text_of_a_program_proves_nothing_of_it(self):
        """As `untildone plan` writes the task for "nothing to compare" when number.py is there already: PLAN.md says that only the word is
        checked, and a number.py with the word in a remark was `SUCCESS: every check passes`."""
        for name, program in (("a wrong one", WRONG), ("a right one", RIGHT)):
            with self.subTest(name):
                self.tearDown()
                self.setUp()
                self.put("number.py", "print('old')\n")
                self.steps(f"{STEP} | {WORD}")
                self.assertEqual(self.writes({"number.py": program}), 4, self.out)
                self.assertTrue(self.out.startswith("UNPROVEN: everything was made, but nothing tested what step 1 made"), self.out)
                self.assertIn(f"Step 1: NOT TESTED, its check only looks for words in the text of the program, and does not run it: {WORD}", self.out)
                self.assertIn('Say what proves it:             untildone rework --step N --check "COMMAND"', self.out)
                self.assertEqual(self.cli("rework", *self.options())[0], 3, self.out)                 # the check of the person is not replaced: they are told
                self.assertIn("your own check of step 1 only looks for words in the text of the program", self.out)
        self.assertEqual(self.cli("rework", "--step", "1", "--check", WORD, *self.options())[0], 0, self.out)   # typed to `rework`, it is theirs for sure
        self.assertTrue(self.out.startswith("SUCCESS"), self.out)

    @proves("P1171")
    def test_the_other_shapes_of_such_a_look(self):
        for check in ("grep -q enumerate number.py", "grep -c 'for n' number.py", "test -s number.py && grep -qi ENUMERATE number.py", "egrep -q 'enum|range' ./number.py"):
            with self.subTest(check):
                self.tearDown()
                self.setUp()
                self.steps(f"Write number.py | {check}")
                self.assertEqual(self.writes({"number.py": RIGHT}), 4, self.out)
                self.assertIn("nothing tested what step 1 made", self.out)

    @proves("P1171")
    @aside_from("to-the-end")
    def test_a_look_that_runs_the_program_or_reads_a_result_is_the_persons_proof(self):
        for name, steps, files in (
                ("the program is run too", f"Write number.py | {WORD} && python3 number.py names.txt | grep -qx '2 bob'", {"number.py": RIGHT}),
                ("the program is imported too", f"Write number.py | python3 -c 'import number' && {WORD}", {"number.py": "x = 1  # enumerate\n"}),
                ("a later step runs it", f"Write number.py | {WORD}\nTry it | python3 number.py names.txt | diff - names.out", {"number.py": RIGHT}),
                ("the words are looked for in a text", "Write README.md | grep -qF -- number.py README.md", {"README.md": "Run number.py\n"}),
                ("and in what the program wrote", "Write number.py and save what it prints for names.txt in out.txt | grep -qx '2 bob' out.txt", {"number.py": RIGHT, "out.txt": "1 ann\n2 bob\n"})):
            with self.subTest(name):
                self.tearDown()
                self.setUp()
                self.steps(steps)
                self.assertEqual(self.writes(files), 0, self.out)
                self.assertTrue(self.out.startswith("SUCCESS"), self.out)

    @proves("P1171")
    def test_a_look_that_came_with_the_option_is_known_to_be_typed(self):
        """Nobody can tell who wrote the check of a task file; `--check` is typed, and what the person looks for there is their decision."""
        self.assertEqual(self.writes({"number.py": RIGHT}, task="Write number.py", check=WORD), 0, self.out)
        self.assertTrue(self.state()["steps"][0]["typed"])
        self.assertEqual(self.run_task(lambda n, body: "?", task=None), 0, self.out)                  # and stays so when the run goes on

    @proves("P1171")
    def test_without_the_rule_the_look_of_the_person_is_a_proof(self):
        self.env["UNTILDONE_WITHOUT"] = "words-in-source"
        self.put("number.py", "print('old')\n")
        self.steps(f"{STEP} | {WORD}")
        self.assertEqual(self.writes({"number.py": WRONG}), 0, self.out)
