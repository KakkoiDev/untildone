"""The checks that a person writes, in the forms that people use, and programs in other languages than Python. A right program ends as SUCCESS,
a wrong one never does, and a check that cannot fail is said to be weak.

The model writes its program at once and has no other, as in test_verdicts.py. None of these tasks is one of the bench.
"""
import shutil
import unittest

from harness import WRITE, Case, kind, proves, shell, step_of, wants_file

RIGHT = "import sys\nprint(sum(int(x) for x in open(sys.argv[1])))\n"
WRONG = "import sys\nprint(sum(int(x) for x in open(sys.argv[1])) - 1)\n"
FILES = {
    "in.txt": "1\n2\n3\n", "two.txt": "1\n2\n", "want.txt": "6\n",
    "test_sum.py": "import subprocess, sys, unittest\nclass T(unittest.TestCase):\n    def test(self):\n"
                   "        self.assertEqual(subprocess.check_output([sys.executable, 'sum.py', 'in.txt']).strip(), b'6')\n",
    "check.sh": 'set -e\n[ "$(python3 sum.py in.txt)" = 6 ]\n',
    "Makefile": "test:\n\t@python3 sum.py in.txt | grep -qx 6\n",
    "package.json": '{"scripts": {"test": "python3 sum.py in.txt | grep -qx 6"}}\n',
}
TASK = "`python3 sum.py FILE` prints the sum of the numbers in FILE."

# What is given with --check. Each can be passed by the right program, and not by the wrong one.
FORMS = {
    "grep": "python3 sum.py in.txt | grep -q '^6$'",
    "diff": "python3 sum.py in.txt | diff - want.txt",
    "a_text_compared": '[ "$(python3 sum.py in.txt)" = 6 ]',
    "a_number_compared": 'test "$(python3 sum.py in.txt)" -eq 6',
    "two_with_and": "python3 sum.py in.txt | grep -qx 6 && python3 sum.py two.txt | grep -qx 3",
    "two_with_semicolon": "python3 sum.py two.txt; python3 sum.py in.txt | grep -qx 6",
    "not": "! python3 sum.py in.txt | grep -qv '^6$'",                    # passed before there was a program: SUCCESS, and nothing made
    "or_exit": "python3 sum.py in.txt | grep -qx 6 || exit 1",
    "unittest": "python3 -m unittest test_sum",
    "make_test": "make test",
    "npm_test": "npm test",
    "a_script": "bash check.sh",
    "cd": "cd . && python3 sum.py in.txt | grep -qx 6",
    "quotes_and_variables": 'want=6; got=$(python3 sum.py "in.txt"); [ "$got" = "$want" ]',
}
NEEDS = {"make_test": "make", "npm_test": "npm"}

# The check as it stands in TASK.md, below the step.
IN_THE_FILE = {
    "without_backquotes": "  check: python3 sum.py in.txt | grep -qx 6\n",
    "a_bold_word": "  **Check:** `python3 sum.py in.txt | grep -qx 6`\n",
    "on_the_next_line": "  check:\n  `python3 sum.py in.txt | grep -qx 6`\n",
    "two_lines": "  check: `python3 sum.py in.txt | grep -qx 6`\n  check: `python3 sum.py two.txt | grep -qx 3`\n",
    "a_list": "  check:\n  - `python3 sum.py in.txt | grep -qx 6`\n  - `python3 sum.py two.txt | grep -qx 3`\n",
    "two_in_one_line": "  check: `python3 sum.py in.txt | grep -qx 6` and `python3 sum.py two.txt | grep -qx 3`.\n",
    "a_code_block": '  check:\n  ```sh\n  # both must pass\n  got=$(python3 sum.py in.txt)\n  [ "$got" = 6 ] || exit 1\n  python3 sum.py two.txt | grep -qx 3\n  ```\n',
    "a_quote_in_a_block": '  check:\n  ```sh\n  python3 sum.py two.txt | grep -qx 3  # it\'s the second file\n  test -f sum.py\n  ```\n',
}

NEVER_FAIL = {"true": "true", "or_true": "python3 sum.py in.txt || true", "echo_at_the_end": "python3 sum.py in.txt; echo done",
              "not_an_error": "! python3 sum.py in.txt | grep -q Error"}

# language: the file, how it is started, the right program, a part of it and what makes it wrong there, and one with the answer typed in.
LANGUAGES = {
    "bash": ("total.sh", "bash total.sh", 's=0\nwhile read -r n; do s=$((s+n)); done < "$1"\necho "$s"\n', ("s+n", "s+1"), "echo 6\n"),
    "node": ("total.js", "node total.js", "const t = require('fs').readFileSync(process.argv[2], 'utf8');\nconsole.log(t.trim().split('\\n').reduce((s, n) => s + Number(n), 0));\n",
             ("s + Number(n)", "Number(n)"), "console.log(6);\n"),
    "ruby": ("total.rb", "ruby total.rb", "puts File.readlines(ARGV[0]).sum(&:to_i)\n", ("sum(&:to_i)", "size"), "puts 6\n"),
    "perl": ("total.pl", "perl total.pl", "my $s = 0;\n$s += $_ while <>;\nprint \"$s\\n\";\n", ("$s += $_", "$s = $_"), 'print "6\\n";\n'),
}


class Checks(Case):
    not_about = ("to-the-end",)   # the table is about the checks, see aside_from

    def verdict(self, program, task=TASK, check="", file="sum.py", md=""):
        self.tearDown()
        self.setUp()
        for path, text in FILES.items():
            self.put(path, text)
        if md:
            self.put("TASK.md", f"# {TASK}\n\n## Steps\n- [ ] Make sum.py\n{md}")

        def script(n, body):
            if kind(body) == "plan":
                return {"steps": [{"asked": "the program", "file": file, "do": "Do it", "contains": ["="]}]}
            return {**WRITE, "path": file, "content": program} if kind(body) == "action" or wants_file(body) else {"command": "none"}
        return self.run_task(script, "--rework", "0", "--effort", "1", "--hours", "0.1", task="TASK.md" if md else task, check=check)

    def both_ways(self, **how):
        self.assertEqual(self.verdict(RIGHT, **how), 0, "right, and not called so\n" + self.out)
        self.assertIn(self.verdict(WRONG, **how), (4, 5), "wrong, and not called so\n" + self.out)


def add(name, promises, test):
    test.__name__ = test.__qualname__ = name
    setattr(Checks, name, proves(*promises)(test))


for name, check in FORMS.items():
    def form(self, name=name, check=check):
        if name in NEEDS and not shutil.which(NEEDS[name]):
            self.skipTest(f"{NEEDS[name]} is not on this machine")
        self.both_ways(check=check)
    add("test_check_" + name, ["P600", "P625"] if name == "not" else ["P600"], form)

for name, lines in IN_THE_FILE.items():
    def in_file(self, lines=lines):
        self.both_ways(md=lines)
    add("test_task_file_" + name, ["P600", *{"a_code_block": ["P250"], "a_quote_in_a_block": ["P250"], "a_list": ["P251"]}.get(name, [])], in_file)

for name, check in NEVER_FAIL.items():
    def never(self, check=check):
        """The check is the person's, so the run goes by it. But the program is made first, and the report says that the check is weak."""
        self.verdict(WRONG, check=check)
        self.assertEqual(self.there("sum.py"), [True], "ended without the program that the task starts\n" + self.out)
        self.assertIn("WEAK CHECK", self.out)
    add("test_a_check_that_cannot_fail_is_weak_" + name, ["P113", "P625"], never)

for name, (file, start, right, change, typed) in LANGUAGES.items():
    def language(self, name=name, file=file, start=start, right=right, change=change, typed=typed):
        if not shutil.which(start.split()[0]):
            self.skipTest(f"{start.split()[0]} is not on this machine")
        task = f"`{start} FILE` prints the sum of the numbers in FILE. want.txt is what is printed for `{start} in.txt`."
        self.assertNotEqual(right.replace(*change), right)
        self.assertEqual(self.verdict(right, task=task, file=file), 0, "right, and not called so\n" + self.out)
        for program in (right.replace(*change), typed):
            with self.subTest(program=program):
                self.assertIn(self.verdict(program, task=task, file=file), (4, 5), "wrong, and not called so\n" + self.out)
    add("test_a_program_in_" + name, ["P600"], language)


def failing_pipe(self):
    self.assertEqual(self.verdict(RIGHT + "sys.exit(1)\n", check="python3 sum.py in.txt | grep -qx 6"), 5, self.out)


add("test_a_program_that_prints_the_answer_and_then_fails_does_not_pass_the_pipe", ["P600"], failing_pipe)



def crashing_behind_a_not(self):
    """grep found the traceback, but the program had ended with an error as well: with pipefail the pipe "failed", and `!` made a SUCCESS of that."""
    for check in ("! python3 sum.py in.txt 2>&1 | grep -q Traceback", "test -s sum.py && ! python3 sum.py in.txt 2>&1 | grep -qi error"):
        with self.subTest(check=check):
            self.assertEqual(self.verdict(RIGHT, check=check), 0, self.out)
            self.assertEqual(self.verdict(RIGHT + "print(1 / 0)\n", check=check), 5, self.out)


add("test_a_program_that_crashes_does_not_pass_a_check_that_looks_for_the_crash", ["P600", "P1013"], crashing_behind_a_not)


class Plans(Case):
    """A plan of two steps whose checks, the person's own, say nothing of the program that must be there at the end."""
    NOTES = {**WRITE, "path": "notes.txt", "content": "notes\n"}

    def plan(self, first, second, turns, goal="`python3 sum.py FILE` prints the sum of the numbers in FILE."):
        self.put("TASK.md", f"# {goal}\n\n## Steps\n" + first + second)

        def script(n, body):
            if kind(body) == "action" or wants_file(body):
                return turns(step_of(body), body)
            return {"command": "none"}
        return self.run_task(script, "--rework", "0", "--effort", "2", "--hours", "0.1", task="TASK.md")

    @proves("P734")
    def test_the_program_that_the_task_starts_is_there_after_the_last_step(self):
        steps = ("- [ ] Write notes.txt\n  check: `test -s notes.txt`\n", "- [ ] Look at the numbers\n  check: `! python3 sum.py in.txt | grep -q Error`\n")
        self.assertNotEqual(self.plan(*steps, lambda step, body: self.NOTES), 0, self.out)
        self.assertIn("Required file missing: sum.py", self.state()["steps"][1]["last_check"])

    @proves("P735")
    def test_a_program_that_a_later_step_deleted_is_missed(self):
        done = []

        def turns(step, body):
            if step != 2:
                return {**WRITE, "path": "store.py", "content": "kept = 1\n"}
            then = [self.NOTES, shell("rm store.py"), {**WRITE, "path": "more.txt", "content": "more\n"}]
            if wants_file(body):
                return "more\n" if "content of more.txt" in str(body) else "notes\n"
            done.append(1)
            return then[min(len(done), 3) - 1]
        # Once the notes are there, the check of the first step says nothing of its program any more.
        code = self.plan("- [ ] Keep the records in store.py\n  check: `test -s store.py || test -s notes.txt`\n",
                         "- [ ] Write the notes\n  check: `test -s notes.txt && test -s more.txt`\n", turns, goal="Keep records.")
        self.assertGreater(len(done), 1, self.out)
        self.assertTrue(code != 0 or self.there("store.py") == [True], f"{code}\n{self.out}")


if __name__ == "__main__":
    unittest.main()
