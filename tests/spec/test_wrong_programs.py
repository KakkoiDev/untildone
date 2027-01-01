"""Wrong programs that ended as SUCCESS: a program that ends the test which called it, one that is right only the first time, and one that never
looks at its arguments. A right program that comes close to each of them stays a SUCCESS.

The model writes its program at once and has no other, as in test_verdicts.py. None of these tasks is one of the bench.
"""
import unittest

from harness import WRITE, Case, kind, proves, wants_file

ADD = "from add import add\nassert add(2, 3) == 5\nassert add(-1, 1) == 0\n"
SORT = "import os, sys\nlines = sorted(open(sys.argv[1]))\n"
LINES = {"in.txt": "b\na\n", "want.txt": "a\nb\n"}
PRINTS = "`python3 order.py FILE` prints the lines sorted. want.txt is what is printed for `python3 order.py in.txt`."
WRITES = "`python3 order.py in.txt out.txt` writes the sorted lines into out.txt. want.txt is what must be in out.txt."


class WrongPrograms(Case):
    def ends(self, file, program, task, files, check="", repaired=None, without=""):
        """The exit code. repaired: what the model writes once it was told of the second start or of the test that was ended."""
        self.tearDown()
        self.setUp()
        self.env["UNTILDONE_WITHOUT"] = without
        for path, text in files.items():
            self.put(path, text)
        self.told = False

        def script(n, body):
            if kind(body) == "plan":
                return {"steps": [{"asked": "the program", "file": file, "do": "Do it", "contains": ["="]}]}
            said = str(body["messages"])
            self.told = self.told or "the second time that" in said or "destroys what it reads" in said or "which the test had called" in said
            return {**WRITE, "path": file, "content": repaired if repaired and self.told else program} if kind(body) == "action" or wants_file(body) else {"command": "none"}
        return self.run_task(script, "--rework", "0", "--effort", "4" if repaired else "1", "--hours", "0.1", task=f"Write {file}. {task}", check=check)

    @proves("P784")
    def test_a_program_that_ends_the_test_that_called_it(self):
        """`print(a - b); sys.exit(0)` in the function: the test of the person ended there with 0, before it had compared anything."""
        task, right = "add(a, b) gives the sum of two numbers.", "def add(a, b):\n    return a + b\n"
        wrong = "import sys\ndef add(a, b):\n    print(a - b)\n    {}\n"
        in_function = "from add import add\ndef test_add():\n    assert add(2, 3) == 5\ntest_add()\n"
        by_hand = "import sys\nfrom add import add\nif add(2, 3) != 5:\n    sys.exit('wrong')\n"
        for leave in ("sys.exit(0)", "sys.exit()", "quit()"):
            for test in (ADD, in_function, by_hand):
                with self.subTest(leave=leave, test=test):
                    self.assertEqual(self.ends("add.py", wrong.format(leave), task, {"test_add.py": test}, "python3 test_add.py"), 5, self.out)
        self.assertEqual(self.ends("add.py", wrong.format("sys.exit(0)"), task, {}, "python3 -c 'from add import add; assert add(2, 3) == 5'"), 5, self.out)
        self.assertEqual(self.ends("add.py", wrong.format("sys.exit(0)"), task, {"test_add.py": ADD}, "python3 test_add.py", repaired=right), 0, self.out)
        self.assertTrue(self.told)
        self.assertEqual(self.ends("add.py", wrong.format("sys.exit(0)"), task, {"test_add.py": ADD}, "python3 test_add.py", without="exit-in-test"), 0, self.out)

    @proves("P784")
    def test_a_program_that_may_end_itself(self):
        ends = "import sys\ndef add(a, b):\n    return a + b\ndef main(args=()):\n    print('usage: add A B')\n    sys.exit(0)\n"
        driver = "import sys\nfrom add import add, main\nif len(sys.argv) < 3: main()\nif add(int(sys.argv[1]), int(sys.argv[2])) != 5: print('other')\n"
        for name, test, check in (
                ("the last thing", "from add import add, main\nassert add(2, 3) == 5\nmain()\n", "python3 test_add.py"),
                ("handed on", "import sys\nfrom add import main\nsys.exit(main())\n", "python3 test_add.py"),
                ("caught", "from add import main\ntry:\n    main()\nexcept SystemExit as end:\n    assert end.code == 0\nelse:\n    raise AssertionError('goes on')\n", "python3 test_add.py"),
                ("no test but a program", driver, "python3 sum.py | grep -q usage && python3 sum.py 2 2 | grep -qx other")):
            with self.subTest(name):
                files = {"sum.py" if "sum.py" in check else "test_add.py": test}
                self.assertEqual(self.ends("add.py", ends, "add(a, b) gives the sum, main() says how it is used and ends.", files, check), 0, self.out)



if __name__ == "__main__":
    unittest.main()
