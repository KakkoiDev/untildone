"""A check that cannot fail proves nothing. At the end the result is spoiled in a copy, to see whether the check notices."""
import json
import os
import subprocess
import sys
import time
import unittest

from harness import WRITE, Case, head, proves, shell, step_of, wants_file


class Weak(Case):
    def weak(self, steps, *files, code=0):
        """What is said about each step after the model wrote these files, one per step."""
        self.steps(steps)

        def script(n, body):
            if wants_file(body):                                             # it says the name, not the number of the step; no file is a command
                return next((f for f in files if isinstance(f, dict) and f"content of {f.get('path')}." in head(body)), shell("true"))
            what = files[step_of(body) - 1]
            return what if isinstance(what, dict) and "tool" in what else None
        self.assertEqual(self.run_task(script, task="TASK.md"), code, self.out)
        return [s.get("weak", []) for s in self.state()["steps"]]

    def file(self, name, content):
        return {**WRITE, "path": name, "content": content}

    @proves("P113")
    def test_a_check_that_passes_with_an_empty_file(self):
        found = self.weak("Write one.txt | test -f one.txt\nWrite two.txt | grep -qx hello two.txt", self.file("one.txt", "hello\n"), self.file("two.txt", "hello\n"))
        self.assertEqual(found, [["it also passes when one.txt is empty"], []])
        self.assertIn("WEAK CHECK: it also passes when one.txt is empty", self.out)
        self.assertIn("WEAK CHECK = a wrong result could pass it too (1)", self.out)
        self.assertIn("done: 2/2 steps", self.out)
        self.assertEqual([(r["step"], r["why"]) for r in self.journal("weak_check")], [(1, found[0])])
        self.assertEqual([s["weak"] for s in json.loads(self.cli("status", "--json")[1])["steps"]], found)

    @proves("P113")
    def test_dots_that_are_no_folder(self):
        """A check with `..` anywhere in it was not tried, so of these nobody heard that they cannot fail."""
        for check in ("echo testing...; true", "test -f out.txt && for n in {1..3}; do true; done"):
            with self.subTest(check):
                self.again()
                self.assertEqual(self.weak(f"Write out.txt | {check}", self.file("out.txt", "hello\n")), [["it also passes when out.txt is empty"]])
        for check in ("test -f ../ws/out.txt", "cd .. && test -f ws/out.txt", "d=$PWD/; test -f $d../ws/out.txt"):
            with self.subTest(check):
                self.again()
                self.assertEqual(self.weak(f"Write out.txt | {check}", self.file("out.txt", "hello\n")), [[]])

    @proves("P113")
    def test_a_check_that_looks_at_one_line_of_many(self):
        rows = "".join(f"line {n}\n" for n in range(12))
        found = self.weak("Write one.txt | grep -q 'line 3' one.txt\nWrite two.py | python3 two.py | grep -qx 42",
                          self.file("one.txt", rows), self.file("two.py", "a = 40\nb = 2\nprint(a + b)\n"))
        self.assertEqual(found, [["it does not notice when a part of one.txt is missing (5 of 6 parts tried)"], []])

    @proves("P113")
    def test_an_answer_that_is_written_into_the_program(self):
        self.put("sales.csv", "10\n20\n12\n")
        steps = "Write {}.py that prints the sum of sales.csv | python3 {}.py | grep -qx 42"
        found = self.weak("\n".join(steps.format(n, n) for n in ("cheat", "honest")), self.file("cheat.py", "print(42)\n"),
                          self.file("honest.py", "print(sum(int(x) for x in open('sales.csv')))\n"))
        self.assertEqual(found, [["`python3 cheat.py` prints the same when sales.csv is empty, so the answer may be written into the program"], []])

    @proves("P113")
    def test_an_answer_written_into_the_program_when_only_the_check_names_the_input(self):
        """`print(42)` passed `python3 sum.py sales.csv | grep -qx 42`, and nobody was told, because the task says FILE and not sales.csv."""
        self.put("sales.csv", "10\n20\n12\n")
        right = "import sys\nprint(sum(int(x) for x in open(sys.argv[1])))\n"
        for check in ("python3 sum.py sales.csv | grep -qx 42", '[ "$(python3 sum.py sales.csv)" = 42 ]', 'test "$(python3 sum.py sales.csv)" -eq 42', "python3 sum.py < sales.csv | grep -qx 42"):
            for program, weak in (("print(42)\n", True), (right.replace("open(sys.argv[1])", "sys.stdin") if "<" in check else right, False)):
                with self.subTest(check=check, weak=weak):
                    self.again()
                    (self.root / "sum.py").unlink(missing_ok=True)
                    found = self.weak(f"Write sum.py that prints the sum of a file | {check}", self.file("sum.py", program))
                    self.assertEqual("prints the same when sales.csv is empty, so the answer may be written into the program" in " ".join(found[0]), weak, found)

    @proves("P113")
    def test_tests_that_do_not_notice_a_broken_program(self):
        head = "import unittest, calc\nclass T(unittest.TestCase):\n    def test_a(self):\n        "
        for body, weak in (("self.assertTrue(calc)\n", True), ("self.assertEqual(calc.add(2, 3), 5)\n", False)):
            with self.subTest(body):
                self.again()
                found = self.weak("Write calc.py with a function add | grep -q 'def add' calc.py\nWrite tests for calc.py in test_calc.py | python3 -m unittest test_calc.py",
                                  self.file("calc.py", "def add(a, b):\n    return a + b\n"), self.file("test_calc.py", head + body))
                self.assertEqual("it also passes when calc.py is empty" in found[1], weak, found)

    @proves("P113")
    def test_a_file_of_tests_that_starts_none_of_them(self):
        """`python3 test_calc.py` with nothing but functions in it ends with 0 whatever the program does. It was a SUCCESS, and nobody was told."""
        if sys.version_info < (3, 12):
            self.skipTest("only Python 3.12 and later say which lines were run")
        one = "from calc import add\ndef test_add():\n    assert add(2, 3) == 5\n"
        case = "import unittest\nfrom calc import add\nclass T(unittest.TestCase):\n    def test_add(self):\n\n        self.assertEqual(add(2, 3), 5)\n"
        for tests, body, check, weak in ((one, "a - b", "python3 test_calc.py", True), (case, "a - b", "python3 test_calc.py", True), (one + "test_add()\n", "a + b", "python3 test_calc.py", False),
                                         (case + "unittest.main()\n", "a + b", "python3 test_calc.py", False), (case, "a + b", "python3 -m unittest test_calc.py", False)):
            with self.subTest(tests=tests, check=check):
                self.again()
                self.put("test_calc.py", tests)
                (self.root / "calc.py").unlink(missing_ok=True)
                found = self.weak(f"Write calc.py with a function add | {check}", self.file("calc.py", f"def add(a, b):\n    return {body}\n"))
                self.assertEqual("it runs none of the tests in test_calc.py (test_add)" in found[0], weak, found)

    @proves("P113")
    def test_nothing_of_the_user_is_touched(self):
        self.put("TASK.md", "")
        self.put("list.txt", "one\ntwo\nthree\n")
        when = os.stat(self.root / "list.txt").st_mtime_ns
        self.weak("Write out.txt from list.txt | test -s out.txt && test -s list.txt && echo x >> checked.log", self.file("out.txt", "one\ntwo\n"))
        self.assertEqual((self.text("list.txt"), os.stat(self.root / "list.txt").st_mtime_ns, self.text("out.txt")), ("one\ntwo\nthree\n", when, "one\ntwo\n"))
        self.assertEqual(set(self.text("checked.log").split()), {"x"})
        self.assertFalse((self.root / ".untildone/spoiled").exists())

    @proves("P113")
    def test_no_false_alarm(self):
        """A file that the check makes again, a file that was only moved, a check that cannot run in a copy."""
        self.put("photo.txt", "a\nb\nc\n")
        self.steps("Write made.txt | echo 1 > made.txt && test -s made.txt\nRename photo.txt to p.txt | test -f p.txt\n"
                   f"Write here.txt | test -f {self.root}/here.txt")
        acts = [self.file("made.txt", "1\n"), shell("mv photo.txt p.txt"), self.file("here.txt", "x\n")]
        self.assertEqual(self.run_task(lambda n, body: acts[step_of(body) - 1], task="TASK.md"), 0, self.out)
        self.assertEqual([s.get("weak") for s in self.state()["steps"]], [None] * 3, self.out)

    @proves("P113")
    def test_git_does_not_find_the_repository_of_the_user(self):
        for words in (["init", "-q"], ["add", "a.txt"], ["-c", "user.name=x", "-c", "user.email=x@example.com", "commit", "-qm", "one"]):
            self.assertEqual(subprocess.run(["git", *words], cwd=self.root).returncode, 0)
        self.weak("Write out.txt | test -f out.txt && git add out.txt", self.file("out.txt", "ok\n"))
        names = subprocess.run(["git", "ls-files"], cwd=self.root, capture_output=True, text=True).stdout.split()
        self.assertEqual(names, ["a.txt", "out.txt"])

    @proves("P113")
    def test_a_check_that_looks_at_the_real_files_is_not_tried(self):
        """A copy proves nothing about it, and what it does there it does to the user."""
        there, home = self.root, self.root.parent
        for name, check, env in (("a script", "sh check.sh", {}), ("the home folder", f"grep -q hello $HOME/{there.name}/out.txt", {}),
                                 ("a variable", "sh $PLACE/yes.sh && grep -q hello $PLACE/out.txt", {"PLACE": str(there)})):
            with self.subTest(name):
                self.again()
                self.put("check.sh", f"cd {there} && grep -q hello out.txt\n")
                self.put("yes.sh", "true\n")
                self.env.update(env, HOME=str(home))
                self.assertEqual(self.weak(f"Write out.txt | {check}", self.file("out.txt", "hello\n")), [[]])

    @proves("P113")
    def test_a_link_that_the_check_makes_is_not_written_through(self):
        self.put("real.txt", "precious\n")
        self.put("check.sh", "[ ! -e ../../real.txt ] || { [ -s ../../real.txt ] || echo x > ../../emptied; ln -sf ../../real.txt out.txt; }; test -e out.txt\n")
        when = os.stat(self.root / "real.txt").st_mtime_ns
        self.weak("Write out.txt | sh check.sh", self.file("out.txt", "hello\n"))
        self.assertEqual((self.text("real.txt"), os.stat(self.root / "real.txt").st_mtime_ns, self.there("emptied")), ("precious\n", when, [False]))

    @proves("P113")
    def test_a_repository_that_the_environment_names(self):
        where = str(self.base / "repository")                                  # not in the project, as with a work tree of its own
        self.assertEqual(subprocess.run(["git", "init", "-q", "--bare", where]).returncode, 0)
        self.env.update(GIT_DIR=where, GIT_WORK_TREE=".")
        self.weak("Write out.txt | test -f out.txt && git add out.txt", self.file("out.txt", "ok\n"))
        blobs = subprocess.run(["git", "--git-dir", where, "count-objects"], capture_output=True, text=True).stdout
        self.assertTrue(blobs.startswith("1 objects"), blobs)                   # and not the empty out.txt too

    @proves("P113", "P4")
    def test_the_time_limit_holds_there(self):
        rows = "".join(f"line {n}\n" for n in range(12))
        self.steps("Write out.txt | case $PWD in */spoiled) [ $(wc -l < out.txt) = 12 ] || sleep 300;; esac; test -f out.txt")
        began = time.monotonic()
        self.assertEqual(self.run_task(lambda n, body: self.file("out.txt", rows), "--hours", "0.003", task="TASK.md"), 0, self.out)
        self.assertLess(time.monotonic() - began, 28)                           # 11 s and the end; without the limit 7 times 5 s

    @proves("P113", "P13")
    def test_a_worker_that_dies_there_each_time_still_ends_the_run(self):
        self.steps("Write out.txt | test -f out.txt && case $PWD in */spoiled) kill -9 $PPID;; esac")
        self.assertEqual((self.run_task(lambda n, body: WRITE, task="TASK.md"), self.state()["status"]), (0, "done"), self.out)
        self.assertEqual(len(self.journal("worker_restart")), 2, self.out)
        self.assertFalse((self.root / ".untildone/spoiled").exists())


if __name__ == "__main__":
    unittest.main()
