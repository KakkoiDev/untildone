"""Wrong programs that ended as SUCCESS: a program that ends the test which called it, one that is right only the first time, and one that never
looks at its arguments. A right program that comes close to each of them stays a SUCCESS.

The model writes its program at once and has no other, as in test_verdicts.py. None of these tasks is one of the bench.
"""
import unittest

from harness import WRITE, Case, aside_from, kind, proves, wants_file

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

    @proves("P615", "P702")
    def test_what_is_written_into_a_file_is_known_again_without_the_rules_about_spaces(self):
        """A right program was UNPROVEN, "the model thought them up itself", when `strict-spaces` or `exact-ends` was off alone."""
        right = SORT + "open(sys.argv[2], 'w').write(''.join(lines))\n"
        for without in ("", "strict-spaces", "exact-ends"):
            for program, codes in ((right, (0,)), (right.replace("join(lines)", "join(lines[::-1])"), (5,)), ("import sys\nopen(sys.argv[2], 'w').write('a\\nb\\n')\n", (4, 5))):
                with self.subTest(without=without, program=program):
                    self.assertIn(self.ends("order.py", program, WRITES, LINES, without=f"{without},to-the-end"), codes, self.out)
                    self.assertNotIn("the model thought", self.out)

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

    @proves("P785")
    @aside_from("to-the-end")
    def test_a_program_that_is_right_only_the_first_time(self):
        """The input was put back and the output taken away before every look, so each look was a first one."""
        prints, writes = SORT + "print(*lines, sep='', end='')\n", SORT + "open(sys.argv[2], {}).writelines(lines)\n"
        for name, program, task, said in (
                ("deletes its input", prints + "os.remove(sys.argv[1])\n", PRINTS, "destroys what it reads"),
                ("empties its input", prints + "open(sys.argv[1], 'w').close()\n", PRINTS, "destroys what it reads"),
                ("deletes its input, writes", writes.format("'w'") + "os.remove(sys.argv[1])\n", WRITES, "destroys what it reads"),
                ("crashes over its output", writes.format("'x'"), WRITES, "it crashes: FileExistsError"),
                ("crashes over its output, and has no words for it", SORT + "assert not os.path.exists(sys.argv[2])\nopen(sys.argv[2], 'w').writelines(lines)\n", WRITES, "it crashes: AssertionError"),
                ("adds to its output", writes.format("'a'"), WRITES, "out.txt is not what it was after the first time")):
            with self.subTest(name):
                self.assertEqual(self.ends("order.py", program, task, LINES), 5, self.out)
                self.assertIn(said, self.out)
                self.assertEqual(self.text("in.txt"), LINES["in.txt"])
                self.assertFalse((self.root / ".untildone/second-start").exists())
                right = prints if task == PRINTS else writes.format("'w'")
                self.assertEqual(self.ends("order.py", program, task, LINES, repaired=right), 0, self.out)
                self.assertTrue(self.told)
        self.assertEqual(self.ends("order.py", writes.format("'a'"), WRITES, LINES, without="second-start"), 0, self.out)

    @proves("P785")
    @aside_from("to-the-end")
    def test_a_second_start_that_may_be_another(self):
        moves = "import os, sys\nos.makedirs('old', exist_ok=True)\nos.rename(sys.argv[1], 'old/' + sys.argv[1])\nprint('moved', sys.argv[1])\n"
        for name, program, task, want in (
                ("the task takes the input away", moves, "`python3 order.py FILE` moves FILE into the folder old. want.txt is what is printed for `python3 order.py in.txt`.", "moved in.txt\n"),
                ("the task adds", SORT + "open(sys.argv[2], 'a').write(f'{len(lines)} lines\\n')\n",
                 "`python3 order.py in.txt out.txt` adds a line with the number of lines to out.txt. want.txt is what must be in out.txt.", "2 lines\n"),
                ("it refuses in words", SORT + "if os.path.exists(sys.argv[2]):\n    sys.exit('it is there')\nopen(sys.argv[2], 'w').writelines(lines)\n", WRITES, "a\nb\n")):
            with self.subTest(name):
                self.assertEqual(self.ends("order.py", program, task, {**LINES, "want.txt": want}), 0, self.out)

    @proves("P785")
    @aside_from("to-the-end")
    def test_a_crash_in_the_middle_of_a_script_is_seen_at_the_second_start(self):
        """`bash try.sh` ends with the code of its last command: the program died at every start but the first one, `cat` did not, and it was a SUCCESS."""
        pack = "import shutil, sys\nshutil.copytree(sys.argv[1], sys.argv[2])\n"
        task = "`python3 pack.py FOLDER TO` copies the texts of FOLDER into TO. try.out is what is printed for `bash try.sh`."
        files = {"box/a.txt": "hi\n", "try.sh": "python3 pack.py box out\ncat out/a.txt\n", "try.out": "hi\n"}
        self.assertEqual(self.ends("pack.py", pack, task, files), 5, self.out)
        self.assertIn("the second time that `bash try.sh` is run, with nothing changed in between, it crashes: FileExistsError", self.out)
        right = pack.replace("argv[2])", "argv[2], dirs_exist_ok=True)")
        self.assertEqual(self.ends("pack.py", right, task, files), 0, self.out)
        self.assertEqual(self.ends("pack.py", pack, task, files, repaired=right), 0, self.out)
        says = pack.replace("shutil.copytree", "import os\nif os.path.exists(sys.argv[2]): sys.exit('Error: it is there')\nshutil.copytree")
        self.assertEqual(self.ends("pack.py", says, task, files), 0, self.out)

    @proves("P785")
    @aside_from("to-the-end")
    def test_a_refusal_that_begins_with_the_word_error_is_no_crash(self):
        """A right program that does not write over a file said `Error: out.txt is there already`, and was given up because "it crashes"."""
        for said in ("Error: out.txt is there already", "FileExistsError: out.txt"):
            with self.subTest(said):
                program = SORT + f"if os.path.exists(sys.argv[2]):\n    sys.exit({said!r})\nopen(sys.argv[2], 'w').writelines(lines)\n"
                self.assertEqual(self.ends("order.py", program, WRITES, LINES), 0, self.out)

    @proves("P190", "P410", "P707", "P785")
    @aside_from("to-the-end")
    def test_a_message_that_begins_with_error_is_no_crash(self):
        """The same program was a SUCCESS when its message began with `Sorry`. One that does break off is still seen."""
        keeps = ("import os, sys\nold = open('box.txt').read().split() if os.path.exists('box.txt') else []\nif sys.argv[1] == 'list':\n    sys.exit(print(*old))\n"
                 "if sys.argv[2] in old:\n    {}\nopen('box.txt', 'w').write(' '.join(old + sys.argv[2:]))\nprint('added', sys.argv[2])\n")
        box = ("`python3 box.py add WORD` keeps a word in box.txt and refuses one that is there already. `python3 box.py list` prints the words. "
               "try.out is what is printed for `bash try.sh`.")
        script = {"try.sh": "set -e\npython3 box.py add milk\npython3 box.py list\n", "try.out": "added milk\nmilk\n"}
        total = "import sys\nlines = open(sys.argv[1]).read().split()\nif not lines:\n    {}\nprint(sum(map(int, lines)))\n"
        empty = "`python3 total.py FILE` prints the sum of the numbers. An empty file is refused. in.out is what is printed for `python3 total.py in.txt`."
        once = SORT + "if os.path.exists(sys.argv[2]):\n    {}\nopen(sys.argv[2], 'w').writelines(lines)\n"
        for name, file, program, task, files, wrong in (
                ("a word twice", "box.py", keeps, box, script, 5), ("an empty file", "total.py", total, empty, {"in.txt": "3\n4\n", "in.out": "7\n"}, 4),
                ("the output is there", "order.py", once, WRITES, LINES, 5)):
            with self.subTest(name):
                self.assertEqual(self.ends(file, program.format("sys.exit('Error: not this one')"), task, files), 0, self.out)
                self.assertNotIn("crashes", self.out)
                self.assertEqual(self.ends(file, program.format("raise Exception('not this one')"), task, files), wrong, self.out)

    @proves("P786")
    @aside_from("to-the-end")
    def test_a_program_that_never_looks_at_its_arguments(self):
        """`python3 times.py 3 4`: no file goes in, so nothing was varied, and a program that is only the typed answer was a SUCCESS."""
        times = "`python3 times.py A B` prints the product. want.txt is what is printed for `python3 times.py 3 4`."
        greet = "`python3 times.py NAME` says hello. want.txt is what is printed for `python3 times.py Ann`."
        for task, want, right, wrongs in (
                (times, "12\n", "import sys\nprint(int(sys.argv[1]) * int(sys.argv[2]))\n", ("print(12)\n", "import sys\na, b = map(int, sys.argv[1:])\nprint(12)\n")),
                (greet, "Hello Ann\n", "import sys\nprint('Hello', sys.argv[1])\n", ("print('Hello Ann')\n",))):
            self.assertEqual(self.ends("times.py", right, task, {"want.txt": want}), 0, self.out)
            for program in wrongs:
                with self.subTest(program=program):
                    self.assertEqual(self.ends("times.py", program, task, {"want.txt": want}), 4, self.out)
                    self.assertIn("prints the same whatever is in the arguments of `python3 times.py", self.out)
                    self.assertEqual(self.ends("times.py", program, task, {"want.txt": want}, without="other-arguments"), 0, self.out)

    @proves("P786")
    @aside_from("to-the-end")
    def test_arguments_that_may_change_nothing(self):
        show = "print(*sorted(open('notes.txt').read().split()), sep='\\n')\n"
        prime = "import sys\nn = int(sys.argv[1])\nprint('prime' if n > 1 and all(n % i for i in range(2, n)) else 'not prime')\n"
        for name, program, task, want in (
                ("a word that says what to do", show, "`python3 times.py list` prints the lines of notes.txt, sorted. want.txt is what is printed for `python3 times.py list`.", "a\nb\n"),
                ("an option", show, "`python3 times.py --width N` prints the lines of notes.txt, sorted. want.txt is what is printed for `python3 times.py --width 80`.", "a\nb\n"),
                ("a word of the task", prime, "`python3 times.py N` prints `prime` or `not prime`. want.txt is what is printed for `python3 times.py 7`.", "prime\n")):
            with self.subTest(name):
                self.assertEqual(self.ends("times.py", program, task, {"want.txt": want, "notes.txt": "b\na\n"}), 0, self.out)

    @proves("P938")
    @aside_from("to-the-end")
    def test_what_goes_in_stands_in_the_words_of_the_task(self):
        """`python3 times.py` prints the sum of the numbers in nums.txt: nothing was changed there, and the typed answer was a SUCCESS."""
        nums, words = {"nums.txt": "3\n4\n5\n", "want.txt": "12\n"}, {"w.txt": "pear\nfig\n", "want.txt": "fig\npear\n"}
        says = " want.txt is what is printed for `python3 times.py`."
        in_words, option = "`python3 times.py` prints the sum of the numbers in nums.txt." + says, "`python3 times.py --file=FILE` prints the sum. want.txt is what is printed for `python3 times.py --file=nums.txt`."
        sort = "`python3 times.py` prints the words in w.txt, sorted." + says
        for task, files, right, typed, code in (
                (in_words, nums, "print(sum(map(int, open('nums.txt').read().split())))\n", "print(12)\n", 4),
                (option, nums, "import sys\nprint(sum(map(int, open(sys.argv[1].split('=')[1]).read().split())))\n", "print(12)\n", 4),
                (sort, words, "print(*sorted(open('w.txt').read().split()), sep='\\n')\n", "print('fig')\nprint('pear')\n", 5)):
            with self.subTest(task=task):
                self.assertEqual(self.ends("times.py", right, task, files), 0, self.out)
                self.assertEqual(self.ends("times.py", typed, task, files), code, self.out)
                self.assertEqual(self.ends("times.py", typed, task, files, without="spoken-input" if task != option else "uses-input"), 0, self.out)
        self.assertEqual(self.ends("times.py", "print('HELLO pear')\n", "`python3 times.py` prints the banner as told in w.txt." + says, {**words, "want.txt": "HELLO pear\n"}), 0, self.out)
        usage = sort + " `python3 times.py --help` prints how it is used. help.txt is what is printed for `python3 times.py --help`."
        both = "import sys\nprint('usage: pear' if sys.argv[1:] else '\\n'.join(sorted(open('w.txt').read().split())))\n"
        self.assertEqual(self.ends("times.py", both, usage, {**words, "help.txt": "usage: pear\n"}), 0, self.out)

    @proves("P939")
    @aside_from("to-the-end")
    def test_what_a_check_of_the_person_sees_written(self):
        """`COMMAND OUT && diff OUT FILE`: no last look was taken, and the typed answer and a file that grows at each start were a SUCCESS."""
        nums = {"nums.txt": "3\n4\n5\n", "want.txt": "12\n"}
        total = "import sys\nopen(sys.argv[2], {}).write(f'{{sum(map(int, open(sys.argv[1]).read().split()))}}\\n')\n"
        typed, task = "import sys\nopen(sys.argv[2], 'w').write('12\\n')\n", "`python3 times.py FILE OUT` writes the sum of the numbers in FILE into OUT."
        plain, turned = "python3 times.py nums.txt out.txt && diff out.txt want.txt", "rm -f out.txt; python3 times.py nums.txt out.txt > /dev/null; cmp want.txt out.txt"
        greet = "import os, sys\nos.makedirs(sys.argv[2], exist_ok=True)\nfor n in {}:\n    open(f'{{sys.argv[2]}}/{{n}}.txt', 'w').write(f'hi {{n}}\\n')\n"
        names = {"in.txt": "ann\nbob\n", "expected/ann.txt": "hi ann\n", "expected/bob.txt": "hi bob\n"}
        folder, greets = "rm -rf .out && python3 times.py in.txt .out && diff -r -B expected .out", "`python3 times.py FILE OUT` writes a greeting for each name in FILE into the folder OUT."
        for program, said, files, check, code in (
                (total.format("'w'"), task, nums, plain, 0), (typed, task, nums, plain, 4), (typed, task, nums, turned, 4), (total.format("'a'"), task, nums, turned, 5),
                (greet.format("open(sys.argv[1]).read().split()"), greets, names, folder, 0), (greet.format("('ann', 'bob')"), greets, names, folder, 5)):
            with self.subTest(program=program, check=check):
                self.assertEqual(self.ends("times.py", program, said, files, check), code, self.out)
                if code:
                    self.assertEqual(self.ends("times.py", program, said, files, check, without="plain-written"), 0, self.out)
        in_place = "import sys\nlines = sorted(open(sys.argv[1]))\nopen(sys.argv[1], 'w').writelines(lines)\n"
        self.assertEqual(self.ends("times.py", in_place, "`python3 times.py FILE` sorts the lines of FILE.", LINES, "cp in.txt t.txt && python3 times.py t.txt && diff t.txt want.txt"), 0, self.out)
        self.assertNotIn("could not be tried", self.out)


class OldPages(Case):
    """The example is a script that starts the program and then shows the file that it wrote."""
    not_about = ("to-the-end", "own-proof")
    SHOW = "python3 p.py one out\ncat out/r.txt\n"
    RIGHT = "import os, sys\nos.makedirs(sys.argv[2], exist_ok=True)\nopen(sys.argv[2] + '/r.txt', 'w').write(open(sys.argv[1] + '/a.txt').read().upper())\n"
    VERSION = "import sys\nif '--version' in sys.argv:\n    sys.exit(print('1.0'))\n"
    FIRST = "write p.py that writes the text of SOURCE/a.txt in capitals to OUT/r.txt | bash show.sh | diff - right.txt\n"

    def ends(self, second, programs, without=""):
        """Step 1 gets a right program. Step 2 is `second`, and the model writes one of `programs` after the other for it."""
        self.tearDown()
        self.setUp()
        for path, text in {"show.sh": self.SHOW, "one/a.txt": "a\nb\n", "right.txt": "A\nB\n"}.items():
            self.put(path, text)
        self.env["UNTILDONE_WITHOUT"] = without
        self.steps(self.FIRST + second)
        left = list(programs)

        def script(n, body):
            if "write p.py that writes" in str(body["messages"]) and not self.journal("step_done"):
                return {**WRITE, "path": "p.py", "content": self.RIGHT}
            path, text = left.pop(0) if len(left) > 1 else left[0]
            for name in ("p.py", "build.py"):
                if wants_file(body, name) and name != path:
                    return "```\n" + next((c for p, c in programs if p == name), self.RIGHT) + "```"
            return {**WRITE, "path": path, "content": text}
        self.model(script, n_ctx=32768)
        return self.cli("run", "TASK.md", *self.options("--effort", "6", "--rework", "0", "--hours", "0.05"))[0]

    @proves("P925")
    def test_a_program_that_writes_nothing_any_more_does_not_pass_on_its_old_file(self):
        """Step 2 broke the program. The check of step 1 showed the file of the version before: SUCCESS, and the program crashed at once."""
        second = "add a --version option to p.py | python3 p.py --version | grep -q 1.0"
        broken, right = self.VERSION + "nope\n", self.VERSION + self.RIGHT
        self.assertEqual(self.ends(second, [("p.py", broken)], without="old-output,not-from-before"), 0, self.out)
        self.assertEqual(self.ends(second, [("p.py", broken)]), 5, self.out)
        self.assertEqual(self.text("p.py"), self.RIGHT)                                             # what was right is back
        self.assertEqual(self.ends(second, [("p.py", broken), ("p.py", right)]), 0, self.out)
        self.assertNotIn("when p.py is empty", self.out)                                            # the check is a good one

    @proves("P925")
    def test_a_page_that_a_program_makes_is_no_page_that_somebody_wrote(self):
        """A page may be written by hand. This one is written by the check itself, each time it runs."""
        for name in ("SHOW", "RIGHT", "FIRST"):
            setattr(self, name, getattr(self, name).replace("r.txt", "r.html"))
        second = "add a --version option to p.py | python3 p.py --version | grep -q 1.0"
        self.assertEqual(self.ends(second, [("p.py", self.VERSION + "nope\n")]), 5, self.out)
        self.assertEqual(self.text("p.py"), self.RIGHT)
        self.assertEqual(self.ends(second, [("p.py", self.VERSION + self.RIGHT)]), 0, self.out)
        self.assertNotIn("when p.py is empty", self.out)

    @proves("P925")
    def test_a_file_that_another_step_makes_now_is_no_old_one(self):
        """Since step 2 the program reads an index that build.py makes: both are right."""
        index = "text = open('one/a.txt').read().upper()\nopen('index.txt', 'w').write(text)\n"
        reads = "import os, sys\nos.makedirs(sys.argv[2], exist_ok=True)\nopen(sys.argv[2] + '/r.txt', 'w').write(open('index.txt').read())\n"
        second = "write build.py that writes index.txt, and let p.py read that | python3 build.py && grep -q A index.txt && grep -q index.txt p.py"
        self.assertEqual(self.ends(second, [("build.py", index), ("p.py", reads)]), 0, self.out)
        self.assertEqual(self.text("p.py"), reads)


if __name__ == "__main__":
    unittest.main()
