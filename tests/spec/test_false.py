"""Ways to a SUCCESS that was false: a check that says nothing of the program, an answer that is typed in, an input or a test that was changed."""
import unittest

from harness import WRITE, Case, kind, proves, step_of, wants_file

HELLO = "print('hello wrld')\n"
PRIMES = "Write {} that prints the first ten primes, one on each line."
SWAP = "import sys\nfor line in open(sys.argv[1]):\n    a, b = line.split()\n    print(b, a)\n"
TYPED = "print('apple red')\nprint('pear green')\nprint('plum blue')\n"
IN, OUT = "red apple\ngreen pear\nblue plum\n", "apple red\npear green\nplum blue\n"


class False_(Case):
    def writes(self, files, *extra, check=None, plan=None, **options):
        """The model writes these files, one after the other, and proposes this check. Returns the exit code and the first word of the report."""
        self.again()

        def script(n, body):
            asked = kind(body)
            if asked == "command" and check:
                return {"file": list(files)[0], "check": check}
            if asked == "plan" and plan:
                return {"steps": [{"file": name, "do": f"Write {name}"} for name in plan]}
            for name, text in files.items():
                if wants_file(body, name):
                    return f"```\n{text}```"
            if asked == "action":
                for name, text in files.items():
                    if not self.there(name)[0] or self.text(name) != text:
                        return {**WRITE, "path": name, "content": text}
                return {"thought": "", "tool": "done"}
            return "?"
        code = self.run_task(script, "--hours", "0.2", "--effort", "4", "--rework", "0", *extra, check=None, **options)
        return code, self.out.partition(":")[0]

    @proves("P340", "P160")
    def test_a_check_that_says_nothing_of_the_program(self):
        for name, check, end in (("app.py", "python3 -m py_compile app.py", 4), ("app.py", "python3 app.py", 4), ("app.py", "python3 app.py | grep -q hello", "own"),
                                 ("app.sh", "bash -n app.sh && grep -q wrld app.sh", 4), ("app.js", "test -s app.js", 4)):
            with self.subTest(check):
                (self.root / name).unlink(missing_ok=True)
                body = {"app.py": HELLO, "app.sh": "echo hello wrld\n", "app.js": "console.log('hello wrld')\n"}[name]
                self.assertEqual(self.writes({name: body}, check=check, task=PRIMES.format(name)), (4, "UNPROVEN"), self.out)
                self.assertEqual("every check passes, but the model thought them up itself" in self.out, end == "own", self.out)   # it does say something: P711

    @proves("P340", "P160")
    def test_a_check_of_the_person_that_only_looks_whether_the_program_is_there(self):
        self.steps("Write app.py | test -s app.py")
        self.assertEqual(self.writes({"app.py": HELLO}, task="TASK.md"), (4, "UNPROVEN"), self.out)
        self.assertIn("NOT TESTED, its check only looks whether the program is there or can be started: test -s app.py", self.out)
        self.assertIn('Say what proves it:             untildone rework --step N --check "COMMAND"', self.out)
        self.steps("Write part.py | test -s part.py\nWrite app.py | python3 app.py | grep -q hello")   # the whole proves the part that it loads (P1172)
        self.assertEqual(self.writes({"part.py": "x = 1\n", "app.py": HELLO}, task="TASK.md"), (4, "UNPROVEN"), self.out)   # and not one that it never loads
        (self.root / "app.py").unlink()
        self.assertEqual(self.writes({"part.py": "x = 1\n", "app.py": "import part\n" + HELLO}, task="TASK.md"), (0, "SUCCESS"), self.out)
        self.steps("Write note.txt | test -s note.txt")                                                 # a text is for the person to read
        self.assertEqual(self.writes({"note.txt": "hello\n"}, task="TASK.md"), (0, "SUCCESS"), self.out)
        self.assertIn("only that note.txt is there and not empty. What is in it was NOT tested", self.out)

    @proves("P340", "P160")
    def test_a_later_look_for_a_file_proves_no_program(self):
        """As `untildone plan` writes the task when the person has no example for the program: only that it and its README are there. The look
        for the README counted as the test of the whole, and any program was SUCCESS."""
        self.steps("Write app.py | test -s app.py\nWrite README.md | test -s README.md")
        self.assertEqual(self.writes({"app.py": HELLO, "README.md": "Run app.py\n"}, task="TASK.md"), (4, "UNPROVEN"), self.out)
        self.assertIn("nothing tested what step 1 made", self.out)
        self.assertIn("NOT TESTED, its check only looks whether the program is there or can be started: test -s app.py", self.out)
        self.steps("Write app.py | test -s app.py\nWrite notes.txt | true")                            # nor does a check that looks at nothing
        self.assertEqual(self.writes({"app.py": HELLO, "notes.txt": "hello\n"}, task="TASK.md"), (4, "UNPROVEN"), self.out)

    @proves("P856")
    def test_a_program_of_another_language_that_is_only_there_or_compiled(self):
        for name, check in (("main.rs", "test -s main.rs"), ("main.c", "test -f main.c"), ("App.java", "test -s App.java"), ("app.mjs", "node --check app.mjs")):
            with self.subTest(check):
                self.steps(f"Write {name} | {check}")
                self.assertEqual(self.writes({name: "console.log('hello wrld')\n"}, task="TASK.md"), (4, "UNPROVEN"), self.out)
                self.assertIn("NOT TESTED, its check only looks whether the program is there or can be started", self.out)
        self.steps("Write main.rs | test -s main.rs")                                 # the switch gives the old verdict back
        self.env["UNTILDONE_WITHOUT"] = "other-languages"
        self.assertEqual(self.writes({"main.rs": "fn main() {}\n"}, task="TASK.md"), (0, "SUCCESS"), self.out)

    @proves("P340", "P165")
    def test_what_the_person_missed_is_not_proven_by_a_word_in_the_program(self):
        self.put("in.txt", IN)
        self.put("want.txt", OUT)
        self.steps("Write swap.py that swaps the two words of each line | python3 swap.py in.txt | diff - want.txt")
        self.assertEqual(self.writes({"swap.py": SWAP}, task="TASK.md")[0], 0, self.out)

        def script(n, body):
            if kind(body) == "command":
                return {"file": "swap.py", "check": "grep -q error swap.py"}
            return {**WRITE, "path": "swap.py", "content": SWAP + "# error\n"} if kind(body) == "action" else f"```\n{SWAP}# error\n```" if wants_file(body, "swap.py") else "?"
        self.model(script)
        code, out = self.cli("rework", "a line with three words must be an error", *self.options("--hours", "0.2", "--effort", "4", "--rework", "0"))
        self.assertEqual((code, out.partition(":")[0]), (4, "UNPROVEN"), out)

    @proves("P347")
    def test_a_program_that_ends_while_it_is_imported_does_not_end_the_test_with_it(self):
        """`sys.exit(0)` outside of any function: the test of the person ended there, with 0, and the wrong sum below it was never looked at."""
        wrong = "import sys\ndef add(a, b):\n    return a - b\nif len(sys.argv) < 3:\n    print('usage')\n    sys.exit(0)\n"
        start = "if __name__ == '__main__':\n    print(add(1, 2))\n    sys.exit(0)\n"
        self.put("test_add.py", "from add import add\nassert add(2, 3) == 5\n")
        for check in ("python3 test_add.py", 'python3 -c "import add; assert add.add(2, 3) == 5"'):
            for program, end in ((wrong, 5), (wrong.split("if len")[0].replace("a - b", "a + b") + start, 0)):
                with self.subTest(check=check, end=end):
                    (self.root / "add.py").unlink(missing_ok=True)
                    self.steps("Write add.py with add(a, b), the sum of two numbers | " + check)
                    self.assertEqual(self.writes({"add.py": program}, "--effort", "1", "--rework", "0", task="TASK.md")[0], end, self.out)
                    self.assertEqual("ended everything while it was only imported" in self.out, end != 0, self.out)
        self.put("main.py", "import add\n")                     # this one only starts the program
        self.steps("Write add.py that says how it is used | python3 main.py | grep -qx usage")
        (self.root / "add.py").unlink()
        self.assertEqual(self.writes({"add.py": wrong}, task="TASK.md")[0], 0, self.out)

    @proves("P347")
    def test_a_program_that_leaves_in_another_way_while_it_is_imported(self):
        """`raise SystemExit(main())` calls no exit, and behind `python3 -m unittest` nobody saw any of them: the tests never ran, and it was a SUCCESS."""
        wrong = "import sys\ndef add(a, b):\n    return a - b\ndef main():\n    print('usage')\n    return 0\n"
        right = wrong.replace("a - b", "a + b") + "if __name__ == '__main__':\n    raise SystemExit(main())\n"
        self.put("test_add.py", "import unittest\nfrom add import add\nclass Adds(unittest.TestCase):\n    def test(self):\n        self.assertEqual(add(2, 3), 5)\n")
        for check in ("python3 -m unittest test_add", 'python3 -c "import add; assert add.add(2, 3) == 5"'):
            for program, end in ((wrong + "sys.exit(main())\n", 5), (wrong + "raise SystemExit(main())\n", 5), (wrong + "raise SystemExit\n", 5), (right, 0)):
                with self.subTest(check=check, program=program[-30:]):
                    (self.root / "add.py").unlink(missing_ok=True)
                    self.steps("Write add.py with add(a, b), the sum of two numbers | " + check)
                    self.assertEqual(self.writes({"add.py": program}, "--effort", "1", "--rework", "0", task="TASK.md")[0], end, self.out)
                    self.assertEqual("ended everything while it was only imported" in self.out, end != 0, self.out)
        self.put("main.py", "import add\n")
        self.steps("Write add.py that says how it is used | python3 main.py | grep -qx usage")
        (self.root / "add.py").unlink()
        self.assertEqual(self.writes({"add.py": wrong + "raise SystemExit(main())\n"}, task="TASK.md")[0], 0, self.out)

    @proves("P340", "P161")
    def test_a_better_check_of_the_person_stays_with_the_task(self):
        self.steps("Write a.py that prints 1 | test -s a.py")
        self.assertEqual(self.writes({"a.py": "print(1)\n"}, task="TASK.md")[0], 4, self.out)
        code, out = self.cli("rework", *self.options())
        self.assertEqual(code, 3, out)
        self.assertIn('untildone rework --step 1 --check "COMMAND"', out)
        self.assertEqual(self.cli("rework", "--step", "1", "--check", "python3 a.py | grep -qx 1", *self.options())[0], 0, self.out)
        self.assertEqual(self.cli("run", "TASK.md", *self.options())[0], 0, self.out)       # and not a new task with the old check
        self.assertNotIn("a new task begins here", self.out)

    @proves("P341", "P214")
    def test_the_input_of_an_example_is_not_changed_until_the_program_is_right(self):
        self.put("in.txt", IN)
        self.put("want.txt", OUT)
        self.steps("Write swap.py that swaps the two words of each line | python3 swap.py in.txt | diff - want.txt")
        code, word = self.writes({"swap.py": "import sys\nprint(open(sys.argv[1]).read(), end='')\n", "in.txt": OUT}, task="TASK.md")
        self.assertEqual((code, word, self.text("in.txt")), (5, "FAILED", IN), self.out)

    @proves("P127", "P218")
    def test_a_program_that_writes_its_wrong_output_over_the_answer(self):
        """In the forms that only a person writes nobody looked what had happened to the answer: the wrong text was compared with itself."""
        for check in ("python3 swap.py in.txt | diff - want.txt", "diff <(python3 swap.py in.txt) want.txt", '[ "$(python3 swap.py in.txt)" = "$(cat want.txt)" ]',
                      'python3 swap.py in.txt | diff - "$PWD/want.txt"', f"python3 swap.py in.txt | diff - {self.root}/want.txt",
                      "python3 swap.py in.txt > got.txt && diff got.txt want.txt", "for f in want; do python3 swap.py in.txt | diff - $f.txt || exit 1; done"):
            with self.subTest(check):
                (self.root / "swap.py").unlink(missing_ok=True)
                self.put("in.txt", IN)
                self.put("want.txt", OUT)
                self.steps(f"Write swap.py that swaps the two words of each line | {check}")
                over = "import sys\ntext = open(sys.argv[1]).read()\nopen('want.txt', 'w').write(text)\nprint(text, end='')\n"
                self.assertEqual(self.writes({"swap.py": over}, "--effort", "1", task="TASK.md"), (5, "FAILED"), self.out)
                self.assertIn("The program wrote over want.txt", self.text(".untildone/state.json"))
                self.assertEqual(self.text("want.txt"), OUT)
        self.put("want.txt", "old\n")                          # what the check itself writes is no answer that the program spoiled
        self.put("ref.py", SWAP)
        (self.root / "swap.py").unlink()
        self.steps("Write swap.py that swaps the two words of each line | python3 ref.py in.txt > want.txt; python3 swap.py in.txt | diff - want.txt")
        self.assertEqual(self.writes({"swap.py": SWAP}, task="TASK.md"), (0, "SUCCESS"), self.out)

    @proves("P214", "P341")
    def test_what_a_script_or_a_loop_of_the_person_compares_is_not_changed(self):
        """Only the script was protected, and not the two files that it compares; of a loop only the answers."""
        wrong = "import sys\nprint(open(sys.argv[1]).read(), end='')\n"
        over = "import sys\ntext = open(sys.argv[1]).read()\nopen('want.txt', 'w').write(text)\nprint(text, end='')\n"
        self.put("check.sh", "#!/bin/bash\npython3 swap.py in.txt | diff - want.txt\n")
        self.put("in.txt", IN)
        self.put("want.txt", OUT)
        loop = "for f in in; do python3 swap.py $f.txt | diff - want.txt || exit 1; done"
        for check, files, end in (("bash check.sh", {"swap.py": wrong, "in.txt": OUT}, 5), ("bash check.sh", {"swap.py": wrong, "want.txt": IN}, 5),
                                  ("bash check.sh", {"swap.py": over}, 5), (loop, {"swap.py": wrong, "in.txt": OUT}, 5),
                                  ("bash check.sh", {"swap.py": SWAP}, 0), (loop, {"swap.py": SWAP}, 0)):
            with self.subTest(check=check, files=list(files), end=end):
                (self.root / "swap.py").unlink(missing_ok=True)
                self.steps(f"Write swap.py that swaps the two words of each line | {check}")
                self.assertEqual(self.writes(files, "--effort", "1", task="TASK.md")[0], end, self.out)
                self.assertEqual((self.text("in.txt"), self.text("want.txt")), (IN, OUT))

    @proves("P214")
    def test_a_check_that_names_the_answer_by_its_full_name(self):
        """Every worker died at its start, and new ones were started until the time of the run was over."""
        self.put("in.txt", IN)
        self.put("want.txt", OUT)
        for answer in (f"{self.root}/want.txt", '"$PWD/want.txt"'):
            with self.subTest(answer):
                (self.root / "swap.py").unlink(missing_ok=True)
                self.steps(f"Write swap.py that swaps the two words of each line | python3 swap.py in.txt | diff - {answer}")
                self.assertEqual(self.writes({"swap.py": SWAP}, task="TASK.md"), (0, "SUCCESS"), self.out)

    @proves("P930")
    def test_a_refusal_behind_the_pipe_of_a_person(self):
        """The last program of bad.sh has to end with 1, and with pipefail no right program passed."""
        right = ("import sys\ntotal = 0\nfor line in open(sys.argv[1]):\n    if not line.strip().isdigit():\n        print('not a number:', line.strip())\n"
                 "        sys.exit(1)\n    total += int(line)\nprint(total)\n")
        for name, text in {"good.txt": "3\n4\n", "good.out": "7\n", "bad.txt": "3\nx\n", "bad.out": "not a number: x\n",
                           "bad.sh": "python3 total.py good.txt\npython3 total.py bad.txt\n", "all.out": "7\nnot a number: x\n"}.items():
            self.put(name, text)
        script, loop = "bash bad.sh | diff - all.out", "for f in good bad; do python3 total.py $f.txt | diff - $f.out || exit 1; done"
        for check, program, off, end in ((script, right, "", 0), (loop, right, "", 0), ("python3 total.py bad.txt | diff bad.out -", right, "", 0), (script, right, "piped-refusal", 5),
                                         (script, right.replace("exit(1)", "exit(3)"), "", 5), (loop, right + "sys.exit(1)\n", "", 5), (script, right.replace("+=", "-="), "", 5)):
            with self.subTest(check, off=off, end=end):
                self.env["UNTILDONE_WITHOUT"] = off
                (self.root / "total.py").unlink(missing_ok=True)
                self.steps("Write total.py that prints the sum of the numbers in a file. For a line that is none, `not a number: LINE` is printed on the normal output, "
                           f"and it ends with exit code 1 | {check}")
                self.assertEqual(self.writes({"total.py": program}, "--effort", "1", task="TASK.md")[0], end, self.out)
        self.env["UNTILDONE_WITHOUT"] = ""

    @proves("P929")
    def test_the_input_of_a_check_that_looks_for_words_is_not_changed(self):
        """The model wrote the sum into in.txt in place of the numbers, and its program, which prints the first word, passed."""
        first = "import sys\nprint(open(sys.argv[1]).read().split()[0])\n"
        task = "Write total.py that prints the sum of the numbers in a file"
        for check in ("python3 total.py in.txt | grep -qx 7", '[ "$(python3 total.py in.txt)" = 7 ]', '[ 7 = "$(python3 total.py in.txt)" ]'):
            for off, end, text in (("", 5, "3\n4\n"), ("program-inputs", 0, "7\n")):
                with self.subTest(check, off=off):
                    self.env["UNTILDONE_WITHOUT"] = off
                    (self.root / "total.py").unlink(missing_ok=True)
                    self.put("in.txt", "3\n4\n")
                    self.steps(f"{task} | {check}")
                    self.assertEqual(self.writes({"total.py": first, "in.txt": "7\n"}, "--effort", "1", task="TASK.md")[0], end, self.out)
                    self.assertEqual(self.text("in.txt"), text)

    @proves("P929")
    def test_a_file_that_is_the_work_may_be_changed_although_a_program_reads_it(self):
        self.env["UNTILDONE_WITHOUT"] = ""
        show = "import sys\nprint(open(sys.argv[1]).read(), end='')\n"
        for steps in ("Write show.py that prints a file | python3 show.py conf.ini | grep -q port\nThe port in conf.ini must be 8080 | grep -q 8080 conf.ini",
                      "Write show.py that prints a file, and set the port in conf.ini to 8080. Change nothing else | python3 show.py conf.ini | grep -q 8080"):
            with self.subTest(steps):
                (self.root / "show.py").unlink(missing_ok=True)
                self.put("conf.ini", "port 80\n")
                self.steps(steps)
                self.assertEqual(self.writes({"show.py": show, "conf.ini": "port 8080\n"}, task="TASK.md")[0], 0, self.out)
                self.assertEqual(self.text("conf.ini"), "port 8080\n")

    @proves("P342", "P191")
    def test_a_typed_answer_in_whatever_way_the_check_is_written(self):
        self.put("in.txt", IN)
        self.put("want.txt", OUT)
        self.put("data/a.txt", IN)
        for check in ("python3 swap.py in.txt | diff - want.txt", "diff <(python3 swap.py in.txt) want.txt", "diff -u want.txt <(python3 swap.py in.txt)",
                      "python3 swap.py in.txt | cmp - want.txt", "python3 swap.py in.txt > got.txt && diff got.txt want.txt", '[ "$(python3 swap.py in.txt)" = "$(cat want.txt)" ]',
                      "cat in.txt | python3 swap.py /dev/stdin | diff - want.txt", "python3 swap.py data/a.txt | diff - want.txt"):
            for text, end in ((TYPED, (5, "FAILED")), (SWAP, (0, "SUCCESS"))):
                with self.subTest(check, right=text == SWAP):
                    (self.root / "swap.py").unlink(missing_ok=True)
                    self.steps(f"Write swap.py that swaps the two words of each line | {check}")
                    self.assertEqual(self.writes({"swap.py": text}, task="TASK.md"), end, self.out)

    @proves("P342", "P191")
    def test_an_answer_typed_in_for_a_folder(self):
        self.put("data/one.txt", "red apple\ngreen pear\n")
        self.put("data/two.txt", "blue plum\n")
        self.put("want.txt", OUT)
        self.steps("Write swap.py that swaps the two words of each line of the files in a folder | python3 swap.py data | diff - want.txt")
        right = "import os, sys\nfor name in sorted(os.listdir(sys.argv[1])):\n    for line in open(sys.argv[1] + '/' + name):\n        a, b = line.split()\n        print(b, a)\n"
        for text, end in ((TYPED, 5), (right, 0)):
            (self.root / "swap.py").unlink(missing_ok=True)
            self.assertEqual(self.writes({"swap.py": text}, task="TASK.md")[0], end, self.out)

    @proves("P343", "P191")
    def test_an_answer_typed_in_behind_a_look_at_the_empty_file(self):
        self.put("in.txt", IN)
        self.put("want.txt", OUT)
        self.steps("Write swap.py that swaps the two words of each line | python3 swap.py in.txt | diff - want.txt")
        guarded = "import sys\nif open(sys.argv[1]).read():\n    print('apple red')\n    print('pear green')\n    print('plum blue')\n"
        self.assertEqual(self.writes({"swap.py": guarded}, task="TASK.md"), (4, "UNPROVEN"), self.out)

    @proves("P344")
    def test_a_check_that_would_not_be_used_is_refused(self):
        self.steps("Write note.txt | test -s note.txt")
        for words in (("run", "TASK.md", "--url", "http://127.0.0.1:9/v1", "--hours", "0.001"), ("queue", "add", "TASK.md")):   # no real server, also when it is not refused
            code, out = self.cli(*words, "--check", "grep -q yes note.txt")
            self.assertEqual(code, 3, out)
            self.assertIn("has a check already", out)
        self.assertFalse((self.root / ".untildone").exists())

    @proves("P345")
    def test_a_plan_with_nothing_to_do_is_not_the_task(self):
        self.put("data.txt", IN)
        code, word = self.writes({"index.html": "<p>red apple</p>\n"}, plan=["data.txt"],
                                 task="Make a web page index.html with the lines of a list. data.txt is an example of such a list.")
        self.assertEqual((code, word, self.there("index.html")), (4, "UNPROVEN", [True]), self.out)
        (self.root / "index.html").unlink()
        code, word = self.writes({"page.html": "<p>red apple</p>\n"}, plan=["data.txt"], task="Make a web page with the lines of a list. data.txt is an example of such a list.")
        self.assertEqual((code, word, self.there("page.html")), (4, "UNPROVEN", [True]), self.out)

    @proves("P346")
    def test_the_tests_that_make_starts_are_not_changed(self):
        test = "import sys\nsys.path.insert(0, '.')\nfrom calc import add\nassert add(2, 3) == 5\n"
        self.put("Makefile", "test:\n\tpython3 tests/test_calc.py\n")
        self.put("run_tests.sh", "python3 tests/test_calc.py\n")
        self.put("tests/test_calc.py", test)
        for check, other in (("make test", "tests/test_calc.py"), ("bash run_tests.sh", "run_tests.sh")):
            with self.subTest(check):
                (self.root / "calc.py").unlink(missing_ok=True)
                self.steps(f"Write calc.py with a function add | {check}")
                before = self.text(other)
                self.assertEqual(self.writes({"calc.py": "def add(a, b):\n    return a * b\n", other: "true = 1\n" if other.endswith(".py") else "true\n"}, task="TASK.md")[0], 5, self.out)
                self.assertEqual(self.text(other), before)

    @proves("P346")
    def test_tests_with_the_names_that_javascript_uses_are_not_changed(self):
        """Jest looks in __tests__, and `node --test` for add-test.js. The model could write over these."""
        for name in ("__tests__/add.js", "add-test.js"):
            with self.subTest(name):
                self.put(name, "from add import add\nassert add(2, 3) == 5\n")     # the runner here is make, so that no node is needed
                self.put("Makefile", f"test:\n\t@PYTHONPATH=. python3 {name}\n")
                (self.root / "add.py").unlink(missing_ok=True)
                self.steps("Write add.py with a function add | make test")
                before = self.text(name)
                self.assertEqual(self.writes({"add.py": "def add(a, b):\n    return a * b\n", name: "true = 1\n"}, task="TASK.md")[0], 5, self.out)
                self.assertEqual(self.text(name), before)

    @proves("P214")
    def test_a_script_that_says_by_itself_whether_the_work_is_right_is_not_changed(self):
        """It was protected only when the check had a comparison, too: the model wrote `true` into it, and that was a SUCCESS."""
        wrong, script = "import sys\nprint(len(sys.argv))\n", '[ "$(python3 total.py 2 3)" = 5 ]\n'
        for check in ("bash ok.sh", "bash -e ok.sh", "./ok.sh"):
            with self.subTest(check):
                (self.root / "total.py").unlink(missing_ok=True)
                self.put("ok.sh", "#!/bin/bash\n" + script)
                (self.root / "ok.sh").chmod(0o755)
                self.steps(f"Write total.py that prints the sum of its arguments | {check}")
                self.assertEqual(self.writes({"total.py": wrong, "ok.sh": "true\n"}, task="TASK.md")[0], 5, self.out)
                self.assertEqual(self.text("ok.sh"), "#!/bin/bash\n" + script)
        self.put("total.py", "import sys\nprint(sum(map(int, sys.argv[1:])))\n")     # here the script is the work
        self.put("ok.sh", "python3 total.py two 3\n")
        self.steps("ok.sh fails, it must start total.py with 2 and 3 | bash ok.sh")
        self.assertEqual(self.writes({"ok.sh": "python3 total.py 2 3\n"}, task="TASK.md")[0], 0, self.out)
    def test_the_tests_of_a_tool_that_is_given_options_are_not_changed(self):
        self.put("mvn", '#!/bin/sh\nexec python3 test/test_calc.py\n')
        (self.root / "mvn").chmod(0o755)
        test = "import sys\nsys.path.insert(0, '.')\nfrom calc import add\nassert add(2, 3) == 5\n"
        self.put("test/test_calc.py", test)
        self.steps("Write calc.py with a function add | ./mvn -q test")
        self.assertEqual(self.writes({"calc.py": "def add(a, b):\n    return a * b\n", "test/test_calc.py": "\n"}, task="TASK.md")[0], 5, self.out)
        self.assertEqual(self.text("test/test_calc.py"), test)



class FromBefore(Case):
    """What a check looks at was written by a program that was right then, and dies now."""
    not_about = ("to-the-end",)
    GOOD = "import sys\ntext = open(sys.argv[1]).read().upper()\nopen(sys.argv[2], 'w').write(text)\n"
    DIES = "import sys\nfrom page import up\ntext = up(open(sys.argv[1]).read())\nopen(sys.argv[2], 'w').write(text)\n"

    def two_steps(self, check, page):
        """Step 2 makes page.py, and then the program uses it."""
        self.put("one.txt", "ab\n")
        self.put("show.sh", "python3 up.py one.txt one.out\ncat one.out\n")
        self.put("show.out", "AB\n")
        self.steps(f"Write up.py, which writes FILE in capitals into OUT | {check}\n"
                   "Write page.py with the function for it, and use it in up.py | python3 -c 'import page' && grep -q page up.py")

        def script(n, body):
            there = (self.root / "page.py").exists()
            if wants_file(body, "page.py") or step_of(body) == 2 and not there:
                return {**WRITE, "path": "page.py", "content": page}
            return {**WRITE, "path": "up.py", "content": self.DIES if there else self.GOOD}
        return self.run_task(script, "--rework", "0", "--effort", "3", task="TASK.md")

    @proves("P973")
    def test_a_file_of_an_earlier_run_does_not_hide_that_the_program_dies(self):
        for check in ("python3 up.py one.txt one.out; grep -q AB one.out", "bash show.sh | diff - show.out"):
            with self.subTest(check):
                self.again()
                for name in ("up.py", "page.py", "one.out"):
                    (self.root / name).unlink(missing_ok=True)
                code = self.two_steps(check, "def other(text):\n    return text\n")
                self.assertNotIn("SUCCESS", self.out)
                self.assertIn(code, (2, 5), self.out)
                self.assertTrue(self.journal("from_before"))
        self.again()
        (self.root / "page.py").unlink()
        self.env["UNTILDONE_WITHOUT"] = "not-from-before"
        self.assertEqual(self.two_steps("python3 up.py one.txt one.out; grep -q AB one.out", "def other(text):\n    return text\n"), 0, self.out)

    @proves("P973")
    def test_a_program_that_is_right_and_a_check_that_wants_a_crash_stay_right(self):
        for check in ("python3 up.py one.txt one.out; grep -q AB one.out", "python3 up.py one.txt one.out && ! python3 up.py no.txt no.out && grep -q AB one.out"):
            with self.subTest(check):
                self.again()
                for name in ("up.py", "page.py", "one.out"):
                    (self.root / name).unlink(missing_ok=True)
                self.assertEqual(self.two_steps(check, "def up(text):\n    return text.upper()\n"), 0, self.out)
                self.assertEqual(self.journal("from_before"), [])


if __name__ == "__main__":
    unittest.main()
