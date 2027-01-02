"""The behaviour that everything else is for, for each kind of program: one that is right ends as SUCCESS, and one that is wrong never does.

The model writes its program at once and has no other. None of these tasks is one of the bench. A new kind is one more entry in KINDS.
"""
import re
import shlex
import shutil
import subprocess
import tempfile
import unittest
from pathlib import Path

from harness import WRITE, Case, kind, proves, shell, wants_file

READ = "import sys\nlines = open(sys.argv[1]).read().splitlines()\n"
KEEP = ("import os, sys\nold = open('box.txt').read().split() if os.path.exists('box.txt') else []\n"
        "if sys.argv[1] == 'put':\n    open('box.txt', 'w').write(' '.join(old + sys.argv[2:]))\nelse:\n    print(len(old), *sorted(old))\n")

# name: the files of the person, the task, the program, the right text of it, and wrong ones: each a part of the right text and what stands there instead.
KINDS = {
    "a_file": ({"in.txt": "a 3\nb 4\n", "in.out": "7\n"}, "`python3 total.py FILE` prints the sum of the numbers. in.out is what is printed for `python3 total.py in.txt`.",
               "total.py", READ + "print(sum(int(line.split()[1]) for line in lines))\n", [("[1])", "[1]) + 1")]),
    "two_files": ({"a.txt": "x\ny\nz\n", "b.txt": "y\n", "ab.out": "x\nz\n"},
                  "`python3 minus.py ONE TWO` prints the lines of ONE that are not in TWO. ab.out is what is printed for `python3 minus.py a.txt b.txt`.",
                  "minus.py", READ + "other = open(sys.argv[2]).read().splitlines()\nfor line in lines:\n    if line not in other:\n        print(line)\n", [("not in", "in")]),
    "standard_input": ({"name.txt": "ann\n", "hi.out": "Hello ANN\n"}, "It reads a name from the standard input and prints `Hello NAME` in capital letters. hi.out is what is printed for `python3 hi.py < name.txt`.",
                       "hi.py", "print('Hello', input().upper())\n", [(".upper()", "")]),
    "a_folder": ({"box/b.txt": "22\n", "box/a.txt": "1\n", "box.out": "a.txt\nb.txt\n"}, "`python3 names.py FOLDER` prints the names of the files in FOLDER, sorted. box.out is what is printed for `python3 names.py box`.",
                 "names.py", "import os, sys\nprint(*sorted(os.listdir(sys.argv[1])), sep='\\n')\n", [("sorted(os.listdir(sys.argv[1]))", "sorted(os.listdir(sys.argv[1]), reverse=True)")]),
    "a_name_with_a_space": ({"my list.txt": "b\na\n", "want.txt": "a\nb\n"}, '`python3 order.py FILE` prints the lines sorted. want.txt is what is printed for `python3 order.py "my list.txt"`.',
                            "order.py", READ + "print(*sorted(lines), sep='\\n')\n", [("sorted(lines)", "lines")]),
    "lines_of_windows": ({"in.txt": "one two\r\nthree\r\n", "in.out": "2\n1\n"}, "`python3 words.py FILE` prints how many words each line has. in.out is what is printed for `python3 words.py in.txt`.",
                         "words.py", READ + "for line in lines:\n    print(len(line.split()))\n", [("line.split()", "line")]),
    "other_letters": ({"in.txt": "Zoë\n日本\n", "in.out": "ëoZ\n本日\n"}, "`python3 back.py FILE` prints each line backwards. in.out is what is printed for `python3 back.py in.txt`.",
                      "back.py", READ + "for line in lines:\n    print(line[::-1])\n", [("[::-1]", "")]),
    "a_folder_with_its_slash": ({"box/b.txt": "22\n", "box/a.txt": "1\n", "box.out": "a.txt\nb.txt\n"}, "`python3 names.py FOLDER` prints the names of the files in FOLDER, sorted. box.out is what is printed for `python3 names.py ./box/`.",
                                "names.py", "import os, sys\nprint(*sorted(os.listdir(sys.argv[1])), sep='\\n')\n", [("sorted(os.listdir(sys.argv[1]))", "sorted(os.listdir(sys.argv[1]), reverse=True)")]),
    # the second wrong one has the answer typed in, behind a question whether there is anything at all
    "one_digit": ({"in.txt": "7\n", "in.out": "49\n"}, "`python3 square.py FILE` prints the square of the number in FILE. in.out is what is printed for `python3 square.py in.txt`.",
                  "square.py", READ + "print(int(lines[0]) ** 2 if lines and lines[0] else 'nothing')\n", [("** 2", "** 3"), ("int(lines[0]) ** 2", "49")]),
    "two_files_that_may_be_empty": ({"a.txt": "7\n3\n", "b.txt": "4\n5\n", "ab.out": "19\n"}, "`python3 both.py ONE TWO` prints the sum of all numbers in both files. ab.out is what is printed for `python3 both.py a.txt b.txt`.",
                                    "both.py", "import sys\na, b = [open(name).read().split() for name in sys.argv[1:]]\nprint(sum(map(int, a + b)) if a and b else 'nothing')\n",
                                    [("a + b", "a"), ("sum(map(int, a + b))", "19")]),
    "json": ({"in.json": '{"b": 1, "a": 2}\n', "in.out": '{"a": 2, "b": 1}\n'}, "`python3 tidy.py FILE` prints the JSON object of FILE on one line with its keys sorted. in.out is what is printed for `python3 tidy.py in.json`.",
             "tidy.py", "import json, sys\nprint(json.dumps(json.load(open(sys.argv[1])), sort_keys=True))\n", [(", sort_keys=True", "")]),
    "a_shell_script": ({"in.txt": "b\na\nb\n", "in.out": "a\nb\n"}, "`bash once.sh FILE` prints each line of FILE once, sorted. in.out is what is printed for `bash once.sh in.txt`.",
                       "once.sh", 'sort -u "$1"\n', [("sort -u", "sort")]),
    "data_that_is_kept": ({"try.sh": "python3 box.py put tea\npython3 box.py put milk\npython3 box.py list\n", "try.out": "2 milk tea\n"},
                          "`python3 box.py put WORD` keeps a word in box.txt, `python3 box.py list` prints how many there are and the words, sorted. try.out is what is printed for `bash try.sh`.",
                          "box.py", KEEP, [("' '.join(old + sys.argv[2:])", "' '.join(sys.argv[2:])"), ("old = open('box.txt').read().split()", "old = 1 / 0")]),
    "a_refusal": ({"good.txt": "12\n", "good.out": "ok\n", "bad.txt": "1x\n", "bad.out": "not a number\n"},
                  "`python3 number.py FILE` prints `ok` when FILE holds a number. Else it prints `not a number` to standard error and ends with 1. "
                  "good.out is what is printed for `python3 number.py good.txt` and bad.out for `python3 number.py bad.txt`.",
                  "number.py", "import sys\nif open(sys.argv[1]).read().strip().isdigit():\n    print('ok')\nelse:\n    sys.exit('not a number')\n", [("sys.exit(", "print("), (".isdigit()", "")]),
    "a_test_of_the_person": ({"test_add.py": "import unittest\nfrom add import add\nclass Adds(unittest.TestCase):\n    def test_adds(self):\n        self.assertEqual(add(2, 3), 5)\nunittest.main()\n"},
                             "add(a, b) gives the sum of two numbers.", "add.py", "def add(a, b):\n    return a + b\n",
                             [("a + b", "a - b"), ("    return a + b\n", "    return a - b\nimport sys\nsys.exit(0)\n")]),
    "a_pipe": ({"web.log": "/a 200\n/b 404\n/c 404\n", "lost.out": "/b\n/c\n"}, "It reads lines from the standard input and prints each path with 404. lost.out is what is printed for `cat web.log | python3 lost.py`.",
               "lost.py", "import sys\nfor line in sys.stdin:\n    if line.split()[1] == '404':\n        print(line.split()[0])\n", [("==", "!=")]),
    "a_module": ({"in.txt": "x y\nz\n", "in.out": "3\n"}, "`python3 -m words FILE` prints how many words FILE has. in.out is what is printed for `python3 -m words in.txt`.",
                 "words.py", "import sys\nprint(len(open(sys.argv[1]).read().split()))\n", [(".split()", "")]),
    "python_without_a_3": ({"in.txt": "5\n6\n", "in.out": "11\n"}, "`python add.py FILE` prints the sum. `in.out` is what is printed for `python add.py in.txt`.",
                           "add.py", READ + "print(sum(map(int, lines)))\n", [("sum(", "max(")]),
    "signs_in_quotes": ({"in.txt": "a b;c d\n", "in.out": "a b\nc d\n"}, "`python3 cut.py SIGN FILE` prints the parts of FILE between the signs. in.out is what is printed for `python3 cut.py ';' in.txt`.",
                        "cut.py", "import sys\nprint(*open(sys.argv[2]).read().strip().split(sys.argv[1]), sep='\\n')\n", [("sys.argv[1]", "None")]),
    "how_it_is_used": ({"try.sh": "python3 hey.py\npython3 hey.py Ann\n", "try.out": "usage: hey.py NAME\nHello Ann\n"},
                       "`python3 hey.py NAME` prints `Hello NAME`, and without a name how it is used. try.out is what is printed for `bash try.sh`.",
                       "hey.py", "import sys\nprint('Hello ' + sys.argv[1] if sys.argv[1:] else 'usage: hey.py NAME')\n", [("'Hello ' + ", "")]),
    "messages_in_the_answer": ({"try.sh": "python3 age.py 2000 2024\npython3 age.py old 2024; echo $?\n", "try.out": "24\nno year: old\n2\n"},
                               "`python3 age.py BORN YEAR` prints how old somebody is in YEAR. What is no year gives `no year: TEXT` on standard error and exit code 2. "
                               "try.out is what is printed for `bash try.sh 2>&1`.",
                               "age.py", "import sys\nfor year in sys.argv[1:]:\n    if not year.isdigit():\n        print('no year:', year, file=sys.stderr)\n        sys.exit(2)\nprint(int(sys.argv[2]) - int(sys.argv[1]))\n",
                               [("sys.exit(2)", "sys.exit(1)"), ("no year:", "what is"), (") - int", ") + int")]),
    # names in letters that are not ASCII: in one piece, with the accent as a character of its own, and with the vowel signs of Hindi
    "names_with_other_letters": ({"größe.txt": "a 3\nb 4\n", "größe.out": "7\n"}, "`python3 summe.py FILE` prints the sum of the numbers. größe.out is what is printed for `python3 summe.py größe.txt`.",
                                 "summe.py", READ + "print(sum(int(line.split()[1]) for line in lines))\n", [("[1])", "[1]) + 1")]),
    "names_with_marks": ({"gro\u0308ße.txt": "a 3\nb 4\n", "gro\u0308ße.out": "7\n"}, "`python3 हिन्दी.py FILE` prints the sum of the numbers. gro\u0308ße.out is what is printed for `python3 हिन्दी.py gro\u0308ße.txt`.",
                         "हिन्दी.py", READ + "print(sum(int(line.split()[1]) for line in lines))\n", [("[1])", "[1]) + 1")]),
    "data_that_is_kept_by_a_script_with_other_letters": ({"größe.sh": "python3 box.py put tea\npython3 box.py put milk\npython3 box.py list\n", "größe.out": "2 milk tea\n"},
                          "`python3 box.py put WORD` keeps a word in box.txt, `python3 box.py list` prints how many there are and the words, sorted. größe.out is what is printed for `bash größe.sh`.",
                          "box.py", KEEP, [("' '.join(old + sys.argv[2:])", "' '.join(sys.argv[2:])"), ("old = open('box.txt').read().split()", "old = 1 / 0")]),
}
SAID = ["a_pipe", "a_module", "python_without_a_3", "signs_in_quotes", "messages_in_the_answer"]       # the command of the person, in the forms of P782


class Verdicts(Case):
    without = ""
    not_about = ("to-the-end",)   # the table is about the checks, not about the rules in sentences (P718), see aside_from

    def verdict(self, name, program):
        files, task, file, _, _ = KINDS[name]
        self.tearDown()
        self.setUp()
        self.program = program
        self.env["UNTILDONE_WITHOUT"] = self.without
        for path, text in files.items():
            (self.root / path).parent.mkdir(exist_ok=True)
            (self.root / path).write_bytes(text.encode())

        def script(n, body):
            if kind(body) == "plan":
                return {"steps": [{"asked": "the program", "file": file, "do": "Do it", "contains": ["="]}]}
            return {**WRITE, "path": file, "content": self.program} if kind(body) == "action" or wants_file(body) else {"command": "none"}
        return self.run_task(script, "--rework", "0", "--effort", "1", "--hours", "0.1", task=f"Write {file}. {task}", check="python3 test_add.py" if "test_add.py" in files else "")

    def both_ways(self, name):
        files, task, file, right, wrong = KINDS[name]
        self.assertEqual(self.verdict(name, right), 0, "right, and not called so\n" + self.out)
        answer = next((text for path, text in files.items() if path.endswith(".out") or path == "want.txt"), None)
        typed = [] if answer is None else [f"cat <<'END'\n{answer}END\n" if file.endswith(".sh") else f"print({answer!r}, end='')\n"]
        for program in [*(right.replace(*change) for change in wrong), *typed, "exit 3\n" if file.endswith(".sh") else "raise SystemExit(3)\n"]:
            with self.subTest(program=program):
                self.assertNotEqual(program, right)
                self.assertIn(self.verdict(name, program), (4, 5), "wrong, and not called so\n" + self.out)

    @proves("P782")
    def test_without_the_rule_the_words_of_the_person_are_not_the_check(self):
        for name in SAID:
            with self.subTest(name=name):
                self.without = "said-commands"
                self.assertEqual(self.verdict(name, KINDS[name][3]), 4, self.out)

    @proves("P411", "P702")
    def test_without_a_rule_about_spaces_only_spaces_are_judged_otherwise(self):
        """`strict-spaces` off took away what makes a refusal right too: a program that ended with 0 was a SUCCESS, and the right one FAILED. And
        the comparison as it is written without these rules was not known again: the report said that the model had thought it up."""
        for self.without in ("strict-spaces", "exact-ends"):
            for name in ("a_refusal", "signs_in_quotes"):
                with self.subTest(name=name, without=self.without):
                    self.both_ways(name)

    @proves("P782")
    def test_a_script_that_is_started_by_its_own_name(self):
        """It is right only when it can be started like that: without the right to run it no SUCCESS."""
        for mended, code in ((True, 0), (False, 5)):
            with self.subTest(mended=mended):
                self.tearDown()
                self.setUp()
                self.put("in.txt", "b\na\n")
                self.put("in.out", "a\nb\n")

                def script(n, body, mended=mended):
                    if kind(body) == "plan":
                        return {"steps": [{"asked": "the program", "file": "order.sh", "do": "Do it", "contains": ["="]}]}
                    if kind(body) == "action" and mended and (self.root / "order.sh").exists():
                        return shell("chmod +x order.sh")
                    return {**WRITE, "path": "order.sh", "content": '#!/bin/bash\nsort "$1"\n'} if kind(body) == "action" or wants_file(body) else {"command": "none"}
                task = "Write order.sh. `./order.sh FILE` prints the lines sorted. in.out is what is printed for `./order.sh in.txt`."
                self.assertEqual(self.run_task(script, "--rework", "0", "--effort", "1", "--hours", "0.1", task=task, check=""), code, self.out)

    @proves("P782", "P198")
    @unittest.skipUnless(shutil.which("cc"), "needs a C compiler")
    def test_a_program_that_a_script_of_the_person_builds(self):
        right = '#include <stdio.h>\n#include <stdlib.h>\nint main(int n, char **v) { printf("%d\\n", 2 * atoi(v[1])); return 0; }\n'
        for program, codes in ((right, (0,)), (right.replace("2 *", "3 *"), (5,)), (right.replace("return 0;", ""), (0,)), (right.replace("2 *", "2 * *"), (5,))):
            with self.subTest(program=program):
                self.tearDown()
                self.setUp()
                self.put("try.sh", "cc -o twice twice.c && ./twice 21\n")
                self.put("try.out", "42\n")

                def script(n, body, program=program):
                    if kind(body) == "plan":
                        return {"steps": [{"asked": "the program", "file": "twice.c", "do": "Do it", "contains": ["="]}]}
                    return {**WRITE, "path": "twice.c", "content": program} if kind(body) == "action" or wants_file(body) else {"command": "none"}
                task = "Write twice.c. `./twice N` prints two times N. try.out is what is printed for `bash try.sh`."
                self.assertIn(self.run_task(script, "--rework", "0", "--effort", "1", "--hours", "0.1", task=task, check=""), codes, self.out)

    def repaired(self, name):
        _, _, _, right, wrong = KINDS[name]
        self.assertIn(self.verdict(name, right.replace(*wrong[0])), (4, 5), self.out)
        self.program = right                                     # the model knows better now
        code, out = self.cli("rework", "--effort", "1", "--rework", "0", "--hours", "0.1", *self.options())
        self.assertEqual(code, 0, "repaired, and not called so\n" + out)

    @proves("P1170", "P600")
    def test_a_program_beside_a_step_that_the_person_proves(self):
        """A kind of task, not of program: a TASK.md in which one step has a check of the person and the program has none. The model writes the average
        in place of the median, and a test that the average passes: that was a SUCCESS. Whatever the program is, nothing of the person says so: it is
        never a SUCCESS. With their example for the program the right one is, and the wrong one is not."""
        right = "import sys\nn = sorted(int(l) for l in open(sys.argv[1]))\nprint(n[len(n) // 2])\n"
        wrong, example = right.replace("n[len(n) // 2]", "sum(n) // len(n)"), " | python3 median.py k.txt | diff - k.out"
        for theirs, program, codes in (("", wrong, (4,)), ("", right, (4,)), (example, right, (0,)), (example, wrong, (4, 5))):
            with self.subTest(theirs=theirs, program=program):
                self.tearDown()
                self.setUp()
                for name, text in {"n.txt": "1\n2\n3\n", "k.txt": "1\n2\n9\n", "k.out": "2\n"}.items():
                    self.put(name, text)
                self.steps("Write out.txt that says ok | grep -q ok out.txt\nWrite median.py: `python3 median.py FILE` prints the median of the numbers in FILE" + theirs)

                def script(n, body, program=program):
                    if kind(body) == "command":
                        return {"file": "median.py", "check": "python3 median.py n.txt | grep -qx 2"}
                    second = wants_file(body, "median.py") or kind(body) == "action" and (self.root / "out.txt").exists()
                    return {**WRITE, "path": "median.py", "content": program} if second else WRITE
                self.assertIn(self.run_task(script, "--rework", "0", "--effort", "1", "--hours", "0.1", task="TASK.md", check=None), codes, self.out)
                self.assertEqual("only the model's own test proves what step 2 made" in self.out.splitlines()[0], not theirs, self.out)


for name in KINDS:
    def test(self, name=name):
        self.both_ways(name)
    test.__name__ = test.__qualname__ = "test_" + name

    def repair(self, name=name):
        self.repaired(name)
    repair.__name__ = repair.__qualname__ = "test_rework_of_" + name
    setattr(Verdicts, repair.__name__, proves("P600", "P161")(repair))
    marks = {**{kind_: ["P782"] for kind_ in SAID}, "a_folder": ["P348"], "a_folder_with_its_slash": ["P348"], "one_digit": ["P731"], "two_files_that_may_be_empty": ["P191"], "a_refusal": ["P411"]}
    setattr(Verdicts, test.__name__, proves("P600", *marks.get(name, []))(test))


RULE = "It may still break this rule of the task:\n"
DIVIDES = ("import sys\na, b = map(int, sys.argv[1:3])\nif b == 0:\n    print('error: division by zero', file=sys.stderr)\n    sys.exit(2)\n"
           "print(a // b, 'rest', a % b)\n")
WRITES = ("import os, sys\nsource, target = sys.argv[1:3]\nif os.path.exists(target):\n    print(f'error: {target} is there already')\n    sys.exit(1)\n"
          "open(target, 'w').write(open(source).read().upper())\nprint('written')\n")
CHECKS = READ + ("bad = [n for n, line in enumerate(lines, 1) if line.count(';') != 2]\nfor n in bad:\n    print(f'line {n} is bad')\nif not bad:\n    print('all good')\n"
                 "sys.exit(1 if bad else 0)\n")

# name: the files of the person, the command of the example, the task, the rules (the sentence, the files and the commands of a case for it), the program, its right
# text, and the wrong ones, as above: each passes the example and breaks one rule.
WITH_RULES = {
    "an_exit_code": ({}, "python3 div.py 17 5", "`python3 div.py A B` divides two whole numbers and prints `Q rest R`.",
                     [("When B is 0, it prints `error: division by zero`.", {}, ["python3 div.py 4 0"]), ("When B is 0, it ends with exit code 2.", {}, ["python3 div.py 5 0"]),
                      ("R is printed also when it is 0.", {}, ["python3 div.py 6 3"])],
                     "div.py", DIVIDES, [("sys.exit(2)", "sys.exit(1)"), ("    sys.exit(2)\n", "    sys.exit()\n"), ("division by", "divided by")]),
    "a_message_to_standard_error": ({}, "python3 div.py 17 5", "`python3 div.py A B` divides two whole numbers and prints `Q rest R`.",
                                    [("When B is 0, it prints `error: division by zero` to standard error and ends with exit code 2.", {}, ["python3 div.py 4 0", "python3 div.py 9 2"]),
                                     ("R is printed also when it is 0.", {}, ["python3 div.py 6 3"]), ("A and B may be very large.", {}, ["python3 div.py 99999999999999999999 7"])],
                                    "div.py", DIVIDES, [(", file=sys.stderr", ""), ("sys.exit(2)", "sys.exit(1)")]),
    "an_exit_code_of_a_check": ({"in.txt": "a;b;c\n"}, "python3 valid.py in.txt", "`python3 valid.py FILE` looks whether each line has three parts with `;` between them, and prints `all good`.",
                                [("For each line that has not three parts it prints `line N is bad`.", {"one.txt": "a\nb;c;d\ne\n"}, ["python3 valid.py one.txt"]),
                                 ("The exit code is 1 when a line is bad, else 0.", {"two.txt": "a\n"}, ["python3 valid.py two.txt"]),
                                 ("A part of a line may be empty.", {"three.txt": ";;\n"}, ["python3 valid.py three.txt"])],
                                "valid.py", CHECKS, [("sys.exit(1 if bad else 0)\n", ""), ("in bad:", "in bad[:1]:")]),
    "an_exit_code_of_a_shell_script": ({"in.txt": "a\nb\n"}, "bash short.sh in.txt", "`bash short.sh FILE` counts the lines of FILE and prints `fine: N`.",
                                       [("With more than 3 lines it prints `too long: N`.", {"one.txt": "a\nb\nc\nd\n"}, ["bash short.sh one.txt"]),
                                        ("With more than 3 lines the exit code is 1.", {"two.txt": "a\nb\nc\nd\n"}, ["bash short.sh two.txt"]),
                                        ("Empty lines do not count.", {"three.txt": "a\n\n\n\nb\n"}, ["bash short.sh three.txt"])],
                                       "short.sh", 'n=$(grep -c . "$1")\nif [ "$n" -gt 3 ]; then\n    echo "too long: $n"\n    exit 1\nfi\necho "fine: $n"\n', [("    exit 1\n", "    exit\n"), ("-c .", "-c ''")]),
    "a_file_that_is_there_already": ({"in.txt": "abc\n", "try.sh": "python3 loud.py in.txt new.txt\ncat new.txt\n"}, "bash try.sh", "`python3 loud.py IN OUT` writes IN in capital letters into the file OUT and prints `written`.",
                                     [("When OUT is there already, it prints `error: OUT is there already` with the name of the file.", {"a.txt": "a\n", "b.txt": "old\n"}, ["python3 loud.py a.txt b.txt"]),
                                      ("A file that is there already is not changed.", {"c.txt": "a\n", "d.txt": "old\n"}, ["python3 loud.py c.txt d.txt", "cat d.txt"]),
                                      ("Digits stay as they are.", {"e.txt": "a1\n"}, ["python3 loud.py e.txt f.txt", "cat f.txt"])],
                                     "loud.py", WRITES, [("    sys.exit(1)\n", "    open(target, 'w').write('ABC\\n')\n    sys.exit(1)\n"), ("open(source).read().upper()", "'ABC\\n'")]),
    # the rules that the wrong ones break stand in sentences of the task, beside a list of three points that they all keep (review of 2027-01-03).
    # The last wrong one has no line that no check reaches: nothing in the report speaks of it.
    "a_rule_beside_the_list": ({}, "python3 div.py 17 5",
                               "`python3 div.py A B` divides two whole numbers and prints `Q rest R`. When B is 0, it prints `error: division by zero` to standard error "
                               "and ends with exit code 2. The rest is never negative: for a negative A, Q is rounded down.",
                               [("R is printed also when it is 0.", {}, ["python3 div.py 6 3"]), ("A may be smaller than B.", {}, ["python3 div.py 3 7"]),
                                ("A may be 0.", {}, ["python3 div.py 0 5"])],
                               "div.py", DIVIDES, [("sys.exit(2)", "sys.exit(1)"), ("division by", "divided by"),
                                                   ("a // b, 'rest', a % b", "int(a / b), 'rest', a - int(a / b) * b")]),
}
# The cases that the model has for the sentences beside the list (P726), as above for the points. Without them its case for such a sentence was that of the
# first point, which shows nothing: the sentences were tried, "6 of the 6 rules", and no wrong program could be found by a model that had no case for it.
BESIDE = {"a_rule_beside_the_list": [("When B is 0, it prints `error: division by zero` to standard error and ends with exit code 2.", {}, ["python3 div.py 4 0"]),
                                     ("The rest is never negative: for a negative A, Q is rounded down.", {}, ["python3 div.py -7 2"])]}


class VerdictsWithRules(Case):
    """The same for the rules of a task that the example does not reach. The model knows what is right, as it has the right program to ask, and it writes the
    wrong one all the same."""

    def printed(self, files, file, program, commands):
        """What each command prints, run one after the other."""
        with tempfile.TemporaryDirectory() as folder:
            for name, text in {**files, file: program}.items():
                (Path(folder) / name).parent.mkdir(exist_ok=True)
                (Path(folder) / name).write_text(text)
            return [subprocess.run(["bash", "-c", "exec 2>&1\n" + command], cwd=folder, env={**self.env, "folder": folder}, capture_output=True, text=True).stdout.splitlines() for command in commands]

    def verdict(self, name, program, repair=None, without=""):
        files, command, task, rules, file, right, _ = WITH_RULES[name]
        self.tearDown()
        self.setUp()
        self.env["UNTILDONE_WITHOUT"] = without
        for path, text in files.items():
            self.put(path, text)
        self.put("example.out", "\n".join(self.printed(files, file, right, [command])[0]) + "\n")

        def asked(text):
            """The numbered commands of a question, and what each prints."""
            block = re.split(r"\n(?:What does each|What must command|Two programs|Two readers)", text.rsplit("copy of the project folder:\n", 1)[1])[0]
            commands = re.split(r"(?:^|\n)\d+\. ", block.rstrip("\n"))[1:]
            return commands, self.printed(files, file, right, commands)

        def script(n, body):
            text = body["messages"][-1]["content"]
            if RULE in text:
                rule = text.split(RULE)[1].split("\n")[0]
                _, more, commands = next((r for r in [*rules, *BESIDE.get(name, [])] if r[0] in rule), rules[0])
                ends = '; echo "exit code $?"' if "its exit code is printed" in text else ""
                errors = (' 2> errors', "; sed 's/^/standard error: /' errors; rm errors") if "that it wrote to standard error" in text else ("", "")
                shown = [c + errors[0] + ends + errors[1] if c.startswith(("python3", "bash")) else c for c in commands]
                return {"case": "a case of this rule", "files": [{"name": n, "content": c} for n, c in more.items()], "commands": [shlex.split(c) for c in commands],
                        "must_print": sum(self.printed({**files, **more}, file, right, shown), [])}
            if "What does each command print" in text:
                return {str(i + 1): {"command": c, "because": "the task says so", "prints": p} for i, (c, p) in enumerate(zip(*asked(text)))}
            if "What must command" in text:
                return {"because": "the task says so", "prints": asked(text)[1][-1]}
            if kind(body) == "plan":
                return {"steps": [{"asked": "the program", "file": file, "do": "Do it", "contains": ["="]}]}
            if kind(body) == "action" or wants_file(body):
                return {**WRITE, "path": file, "content": repair if repair and "do not hold yet" in str(body["messages"]) else program}
            return {"command": "none", "file": "none"}
        task = f"Write {file}. {task} example.out is what is printed for `{command}`.\n\n" + "".join(f"- {rule[0]}\n" for rule in rules)
        return self.run_task(script, "--ctx", "16384", "--rework", "0", "--effort", "1", "--hours", "0.1", task=task, check="")

    def both_ways(self, name):
        right, wrong = WITH_RULES[name][5:]
        self.assertEqual(self.verdict(name, right), 0, "right, and not called so\n" + self.out)
        for change in wrong:
            with self.subTest(change=change):
                self.assertIn(change[0], right)
                self.assertEqual(self.verdict(name, right.replace(*change)), 4, "wrong, and not called so\n" + self.out)
        self.assertEqual(self.verdict(name, right.replace(*wrong[0]), repair=right), 0, "repaired, and not called so\n" + self.out)

    @proves("P1119")
    def test_an_exit_code(self):
        self.both_ways("an_exit_code")

    @proves("P1119")
    def test_an_exit_code_of_a_check(self):
        self.both_ways("an_exit_code_of_a_check")

    @proves("P600", "P190")
    def test_a_file_that_is_there_already(self):
        """The right one found the output of the example in every copy and refused, as it must: "the program prints the same whatever is in in.txt"."""
        self.both_ways("a_file_that_is_there_already")
        self.assertIn("variations of what goes in", self.out)

    @proves("P1119")
    def test_an_exit_code_of_a_shell_script(self):
        self.both_ways("an_exit_code_of_a_shell_script")

    @proves("P1120")
    def test_a_message_to_standard_error(self):
        self.both_ways("a_message_to_standard_error")

    @proves("P726", "P600")
    def test_a_rule_in_a_sentence_beside_a_list(self):
        """A task with a list of three points has rules in its sentences too: "When END is earlier than START, the work went on past midnight" stood between
        two lists of bench/cases-short/hours, no example reached it, and only the points of the lists were tried (P201, P228). Here every point of the list
        holds, and the sentence about B = 0 is broken: that is a wrong program, and the report must not call it a SUCCESS with "3 of the 3 rules in the task"."""
        right, wrong = WITH_RULES["a_rule_beside_the_list"][5:]
        self.assertEqual(self.verdict("a_rule_beside_the_list", right), 0, "right, and not called so\n" + self.out)
        for change in wrong:
            with self.subTest(change=change):
                self.assertIn(change[0], right)
                self.assertIn(self.verdict("a_rule_beside_the_list", right.replace(*change)), (4, 5), "wrong, and not called so\n" + self.out)

    @proves("P726")
    def test_without_the_rule_a_sentence_beside_a_list_is_not_tried(self):
        _, _, _, _, _, right, wrong = WITH_RULES["a_rule_beside_the_list"]
        self.assertEqual(self.verdict("a_rule_beside_the_list", right.replace(*wrong[0]), without="beside-lists"), 0, self.out)
        self.assertIn("3 of the 3 rules in the task", self.out)

    @proves("P1153", "P1100", "P600")
    def test_a_rule_about_very_large_numbers_is_tried_with_one(self):
        """The task says "A and B may be very large", the case of the model for that rule is `python3 div.py 99999999999999999999 7`, and it is not run: "goes
        in: a number with 20 digits" (plain-input), twice, so the rule counts as one for which no case could be run, which leaves the verdict as it is
        (P718). A program that divides as floats breaks exactly this rule of the list and was a SUCCESS. P1100 lets such input in when the task speaks
        of it; only a number of 12 digits written in the task did that (review of 2027-01-03)."""
        right = WITH_RULES["a_message_to_standard_error"][5]
        wrong = right.replace("a // b, 'rest', a % b", "int(a / b), 'rest', a - int(a / b) * b")
        self.assertNotEqual(wrong, right)
        self.assertIn(self.verdict("a_message_to_standard_error", wrong), (4, 5), "wrong, and not called so\n" + self.out)
        self.assertNotIn("no case could be run", self.out)
        asked = [r["messages"][-1]["content"] for r in self.requests if RULE in r["messages"][-1]["content"]]
        told = {text.split(RULE)[1].split("\n")[0] for text in asked if "this rule speaks of how large or how long something may be" in text}
        self.assertEqual(told, {"A and B may be very large."}, "only the model that writes the case for this rule is told that it may be large")

    @proves("P1153")
    def test_without_the_rule_a_very_large_number_is_refused_for_the_rule_that_asks_for_it(self):
        right = WITH_RULES["a_message_to_standard_error"][5]
        self.verdict("a_message_to_standard_error", right.replace("a // b, 'rest', a % b", "int(a / b), 'rest', a - int(a / b) * b"), without="asked-size")
        self.assertRegex(self.out, r"NOT TRIED: no case could be run for 1 of the \d rules in the task: A and B may be very large\.")
        self.assertEqual(list(self.root.glob("rule-*.sh")), [], self.out)

    @proves("P1120")
    def test_without_the_rule_nobody_sees_where_a_message_goes(self):
        _, _, _, _, _, right, wrong = WITH_RULES["a_message_to_standard_error"]
        self.assertEqual(self.verdict("a_message_to_standard_error", right.replace(*wrong[0]), without="errors-seen"), 0, self.out)

    @proves("P1119")
    def test_without_the_rule_nobody_sees_the_exit_code(self):
        _, _, _, _, _, right, wrong = WITH_RULES["an_exit_code"]
        self.assertEqual(self.verdict("an_exit_code", right.replace(*wrong[0]), without="ends-seen"), 0, self.out)
