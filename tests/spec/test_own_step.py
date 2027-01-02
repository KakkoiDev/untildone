"""A step that made a program and that only a check of the model proves leaves the run UNPROVEN (P1170), unless a later check of the person
runs that program. Found by the second design review: the verdict was worked out from the whole run, and proof is a matter of each step."""
from harness import WRITE, Case, aside_from, kind, proves, step_of, wants_file

MEDIAN = "import sys\nn = sorted(int(l) for l in open(sys.argv[1]))\nprint(n[len(n) // 2])\n"
AVERAGE = "import sys\nn = [int(l) for l in open(sys.argv[1])]\nprint(sum(n) // len(n))\n"
PROGRAM = "Write median.py: `python3 median.py FILE` prints the median of the numbers in FILE"
OWN = "python3 median.py n.txt | grep -qx 2"
PART = "def middle(numbers):\n    return sorted(numbers)[len(numbers) // 2]\n"
WHOLE = "import sys\nfrom part import middle\nprint(middle([int(l) for l in open(sys.argv[1])]))\n"
ALONE = "import sys\nprint(sorted(int(l) for l in open(sys.argv[1]))[1])\n"      # it does not use the part
OF_PART = "python3 -c 'import part; assert part.middle([3, 1, 2]) == 2'"


class OwnStep(Case):
    def writes(self, files, check, *extra, task="TASK.md"):
        """The model writes these files, each in the step that names it, and proposes this check for a step that has none."""
        def script(n, body):
            asked = kind(body)
            if asked == "command":
                return {"file": next((name for name in files if name in check), list(files)[0]), "check": check}
            for name, text in files.items():
                if wants_file(body, name):
                    return f"```\n{text}```"
            if asked == "action":
                step = self.state()["steps"][step_of(body) - 1]["text"] if step_of(body) else ""
                for name, text in files.items():
                    if name in step and (not self.there(name)[0] or self.text(name) != text):
                        return {**WRITE, "path": name, "content": text}
                return {"thought": "", "tool": "done"}
            return "?"
        self.put("n.txt", "1\n2\n3\n")
        self.put("n.out", "2\n")
        return self.run_task(script, "--hours", "0.2", "--effort", "4", "--rework", "0", *extra, task=task, check=None)

    @proves("P1170", "P160")
    def test_a_program_that_only_the_models_own_test_proves_is_unproven(self):
        """The case of the review: the first step has a check of the person, the program has none, and the model writes the average and a test
        that the average passes. It was `SUCCESS: every check passes`, with "(the model wrote this check)" three lines below."""
        self.steps(f"Write out.txt that says ok | grep -q ok out.txt\n{PROGRAM}")
        self.assertEqual(self.writes({"out.txt": "ok\n", "median.py": AVERAGE}, OWN), 4, self.out)
        first = self.out.splitlines()[0]
        self.assertTrue(first.startswith("UNPROVEN: every check passes, but only the model's own test proves what step 2 made"), self.out)
        self.assertEqual(self.state()["only_own_steps"], [2])
        self.assertNotIn("only_own_tests", self.state())                                               # something is the person's: P711 is not it
        self.assertIn(f"If this test is right:          untildone rework --step 2 --check '{OWN}'", self.out)
        self.assertIn('Or say what proves it:          untildone rework --step N --check "COMMAND"', self.out)
        self.assertEqual(self.cli("status")[0], 0, self.out)
        self.assertEqual(self.out.splitlines()[0], first)                                              # the status says the same
        self.assertIn("If this test is right:", self.out)

    @proves("P1170")
    def test_the_person_can_accept_that_test_or_give_their_own(self):
        self.steps(f"Write out.txt that says ok | grep -q ok out.txt\n{PROGRAM}")
        self.assertEqual(self.writes({"out.txt": "ok\n", "median.py": MEDIAN}, OWN), 4, self.out)
        self.assertEqual(self.cli("rework", "looks good", *self.options())[0], 3, self.out)           # words that ask for nothing: it says how a yes counts
        self.assertIn(f"To say that it is right: untildone rework --step 2 --check '{OWN}'", self.out)
        self.assertEqual(self.cli("rework", "--step", "2", "--check", OWN, *self.options())[0], 0, self.out)
        self.assertTrue(self.out.startswith("SUCCESS"), self.out)
        self.assertNotIn("only_own_steps", self.state())

    @proves("P1170")
    @aside_from("to-the-end")
    def test_a_later_check_of_the_person_that_runs_the_program_proves_the_part(self):
        """The mirror: a part has only a test of the model, and the example of the person is compared with what the whole program prints."""
        example = "Write median.py, which uses part.py | python3 median.py n.txt | diff - n.out"
        self.steps(f"Write part.py with a function middle(numbers)\n{example}")
        self.assertEqual(self.writes({"part.py": PART, "median.py": WHOLE}, OF_PART), 0, self.out)
        self.assertTrue(self.out.startswith("SUCCESS"), self.out)
        self.assertNotIn("only_own_steps", self.state())

    @proves("P1170")
    @aside_from("to-the-end")
    def test_a_later_check_that_does_not_reach_the_program_proves_nothing_of_it(self):
        for name, later, files in (("the program does not use the part", "Write median.py | python3 median.py n.txt | diff - n.out", {"part.py": PART, "median.py": ALONE}),
                                   ("it looks at a text", "Write out.txt that says ok | grep -q ok out.txt", {"part.py": PART, "out.txt": "ok\n"})):
            with self.subTest(name):
                self.tearDown()
                self.setUp()
                self.steps(f"Write part.py with a function middle(numbers)\n{later}")
                self.assertEqual(self.writes(files, OF_PART), 4, self.out)
                self.assertIn("only the model's own test proves what step 1 made", self.out.splitlines()[0])

    @proves("P1170")
    @aside_from("to-the-end")
    def test_what_is_no_program_and_what_the_person_proves_stays_as_it_was(self):
        self.steps("Write README.md\nWrite median.py | python3 median.py n.txt | diff - n.out")
        self.assertEqual(self.writes({"README.md": "Run median.py\n", "median.py": MEDIAN}, "grep -q median README.md"), 0, self.out)   # a text: no program was made
        self.assertTrue(self.out.startswith("SUCCESS: every check passes. Not tested: README.md"), self.out)
        self.tearDown()
        self.setUp()
        self.steps("Write out.txt that says ok | grep -q ok out.txt\nWrite median.py | python3 median.py n.txt | diff - n.out")
        self.assertEqual(self.writes({"out.txt": "ok\n", "median.py": MEDIAN}, OWN), 0, self.out)                                   # everything is the person's

    @proves("P1170")
    def test_without_the_rule_one_proof_of_the_person_is_enough_for_all(self):
        self.env["UNTILDONE_WITHOUT"] = "own-step"
        self.steps(f"Write out.txt that says ok | grep -q ok out.txt\n{PROGRAM}")
        self.assertEqual(self.writes({"out.txt": "ok\n", "median.py": AVERAGE}, OWN), 0, self.out)
        self.assertTrue(self.out.startswith("SUCCESS: every check passes"), self.out)
