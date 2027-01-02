"""A program that the person only looks for is proven by a later check only when that check runs or loads it (P1172). The verdict depended on the
order of the steps: a helper that nothing loaded was proven by the example of the program after it, and unproven when it came after the example."""
from harness import WRITE, Case, aside_from, kind, proves, wants_file

GARBAGE = "garbage = 1\n"
WORDS = "def numbered(lines):\n    return [f'{n} {line}' for n, line in enumerate(lines, 1)]\n"
ALONE = "import sys\nfor n, line in enumerate(open(sys.argv[1]), 1):\n    print(n, line, end='')\n"
LOADS = "import sys\nfrom words import numbered\nprint(*numbered(open(sys.argv[1]).read().split()), sep='\\n')\n"
HELPER = "Write words.py, a helper | test -s words.py"
PROGRAM = "Write number.py, which prints each line of a file with its number | python3 number.py names.txt | diff - names.out"


class LoadedLater(Case):
    not_about = ("to-the-end",)           # not about the rules of a task, for which the window of these runs is too small

    def writes(self, steps, files, without=""):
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
        self.tearDown()
        self.setUp()
        self.env["UNTILDONE_WITHOUT"] = without
        self.put("names.txt", "ann\nbob\n")
        self.put("names.out", "1 ann\n2 bob\n")
        self.steps(steps)
        return self.run_task(script, "--hours", "0.2", "--effort", "4", "--rework", "0", task="TASK.md", check=None)

    @proves("P1172", "P340")
    def test_a_helper_that_the_tested_program_never_loads_is_not_proven_by_it(self):
        """As `untildone plan` writes it: the helper has nothing to compare, the program has a confirmed example. words.py was `garbage = 1`,
        number.py never loaded it, and the run was `SUCCESS: every check passes` with "Step 1: this passes: test -s words.py"."""
        self.assertEqual(self.writes(f"{HELPER}\n{PROGRAM}", {"words.py": GARBAGE, "number.py": ALONE}), 4, self.out)
        self.assertTrue(self.out.startswith("UNPROVEN: everything was made, but nothing tested what step 1 made"), self.out)
        self.assertIn("Step 1: NOT TESTED, its check only looks whether the program is there or can be started: test -s words.py. "
                      "No later check that tests something runs or loads this program", self.out)
        self.assertTrue(self.state()["steps"][0]["unused"])

    @proves("P1172")
    def test_the_verdict_is_the_same_in_both_orders(self):
        self.assertEqual(self.writes(f"{PROGRAM}\n{HELPER}", {"words.py": GARBAGE, "number.py": ALONE}), 4, self.out)
        self.assertIn("nothing tested what step 2 made", self.out)

    @proves("P1172", "P340")
    def test_a_helper_that_the_tested_program_loads_is_proven_by_it(self):
        self.assertEqual(self.writes(f"{HELPER}\n{PROGRAM}", {"words.py": WORDS, "number.py": LOADS}), 0, self.out)
        self.assertTrue(self.out.startswith("SUCCESS"), self.out)
        self.assertNotIn("unused", self.state()["steps"][0])

    @proves("P1172")
    def test_a_later_check_that_names_the_program_proves_it_too(self):
        both = "Write number.py | python3 -c 'import words; assert words.numbered([\"a\"]) == [\"1 a\"]' && python3 number.py names.txt | diff - names.out"
        self.assertEqual(self.writes(f"{HELPER}\n{both}", {"words.py": WORDS, "number.py": ALONE}), 0, self.out)

    @proves("P1172")
    def test_without_the_rule_any_later_test_proves_what_the_person_looks_for(self):
        self.assertEqual(self.writes(f"{HELPER}\n{PROGRAM}", {"words.py": GARBAGE, "number.py": ALONE}, without="loaded-later"), 0, self.out)
