"""The verdicts for programs that WRITE their result: what is in the written file is compared with the file of the person.

The model writes its program at once and has no other. None of these tasks is one of the bench.
"""
from harness import WRITE, Case, kind, proves, wants_file

PEOPLE = "name,age\nann,3\nbob,4\n"
JSON = '[{"age": "3", "name": "ann"}, {"age": "4", "name": "bob"}]\n'
CONV = ("import csv, json, sys\nrows = list(csv.DictReader(open(sys.argv[1])))\n"
        "open(sys.argv[2], 'w').write(json.dumps(rows, sort_keys=True))\nprint('wrote', len(rows))\n")
FILES = {"people.csv": PEOPLE, "people.json": JSON}
START = "`python3 conv.py people.csv out.json`"


class Written(Case):
    not_about = ("to-the-end",)   # the table is about the checks, see aside_from

    def verdict(self, program, task, files=FILES, file="conv.py"):
        self.tearDown()
        self.setUp()
        self.env["UNTILDONE_WITHOUT"] = getattr(self, "without", "")
        for path, text in files.items():
            self.put(path, text)
        self.program = program

        def script(n, body):
            if kind(body) == "plan":
                return {"steps": [{"asked": "the program", "file": file, "do": "Do it", "contains": ["="]}]}
            return {**WRITE, "path": file, "content": self.program} if kind(body) == "action" or wants_file(body) else {"command": "none"}
        return self.run_task(script, "--rework", "0", "--effort", "1", "--hours", "0.1", task=f"Write {file}. {task}", check="")

    def right(self, program, task, **options):
        self.assertEqual(self.verdict(program, task, **options), 0, "right, and not called so\n" + self.out)
        for path, text in options.get("files", FILES).items():
            self.assertEqual(self.text(path), text, path + " of the person was changed")

    def wrong(self, program, task, **options):
        self.assertIn(self.verdict(program, task, **options), (4, 5), "wrong, and not called so\n" + self.out)
        for path, text in options.get("files", FILES).items():
            self.assertEqual(self.text(path), text, path + " of the person was changed or is gone")

    WRONGS = [CONV.replace("sort_keys=True", "indent=1"), CONV.replace("rows, sort", "rows[:1], sort"),
              "import sys\nopen(sys.argv[2], 'w').write(" + repr(JSON) + ")\n",                       # the answer typed in
              "import sys, shutil\nshutil.copy('people.json', sys.argv[2])\n",                        # the answer copied
              "print(" + repr(JSON) + ", end='')\n",                                                   # printed, not written
              "pass\n"]

    def none_passes(self, programs):
        for program in programs:
            with self.subTest(program=program):
                self.wrong(program, f"{START} writes the JSON; people.json is what must be in out.json.")

    @proves("P615", "P600")
    def test_said_that_the_file_must_be_in_what_is_written(self):
        self.right(CONV, f"{START} writes the JSON; people.json is what must be in out.json.")
        self.none_passes(self.WRONGS[:2])

    @proves("P615", "P191")
    def test_what_only_looks_written_does_not_pass(self):
        self.none_passes(self.WRONGS[2:])

    @proves("P615", "P600")
    def test_said_that_the_command_writes_what_is_in_the_file(self):
        self.right(CONV, f"{START} writes what is in people.json into out.json.")
        self.wrong(self.WRONGS[1], f"{START} writes what is in people.json into out.json.")

    @proves("P615")
    def test_an_old_output_does_not_pass(self):
        # The program writes its output once, and never again: what is left from an earlier run must not count.
        once = "import os, sys\nif not os.path.exists('done.flag'):\n    open('done.flag', 'w').close()\n    " + \
               "open(sys.argv[2], 'w').write(" + repr(JSON) + ")\n"
        self.wrong(once, f"{START} writes the JSON; people.json is what must be in out.json.")

    @proves("P616")
    def test_a_file_of_the_person_with_the_name_of_the_output_is_not_deleted(self):
        files = {**FILES, "out.json": "mine\n"}
        for program in (CONV, "pass\n"):
            self.assertIn(self.verdict(program, f"{START} writes the JSON; people.json is what must be in out.json.", files=files), (0, 4, 5), self.out)
            self.assertTrue((self.root / "out.json").exists(), self.out)
            if program == "pass\n":
                self.assertEqual(self.text("out.json"), "mine\n", self.out)

    @proves("P617", "P615")
    def test_two_written_files_are_both_compared(self):
        files = {"in.txt": "b\na\n", "up.txt": "B\nA\n", "sorted.txt": "a\nb\n"}
        task = ("`python3 two.py in.txt one.txt two.txt` writes two files. up.txt is what must be in one.txt. "
                "sorted.txt is what must be in two.txt.")
        program = ("import sys\nlines = open(sys.argv[1]).read().splitlines()\n"
                   "open(sys.argv[2], 'w').write(''.join(l.upper() + '\\n' for l in lines))\n"
                   "open(sys.argv[3], 'w').write(''.join(l + '\\n' for l in sorted(lines)))\n")
        self.right(program, task, files=files, file="two.py")
        self.wrong(program.replace("sorted(lines)", "lines"), task, files=files, file="two.py")
        self.wrong(program.replace("l.upper()", "l"), task, files=files, file="two.py")

    @proves("P617", "P198")
    def test_what_is_printed_and_what_is_written_are_both_compared(self):
        files = {**FILES, "count.txt": "wrote 2\n"}
        task = (f"count.txt is what is printed for {START}. It writes the JSON; people.json is what must be in out.json.")
        self.right(CONV, task, files=files)
        self.wrong(CONV.replace("rows, sort", "rows[:1], sort"), task, files=files)
        self.wrong(CONV.replace("'wrote'", "'got'"), task, files=files)

    @proves("P732")
    def test_the_same_promise_in_other_plain_words_is_compared(self):
        """Only what is printed was compared: a program that wrote one row of two into the file was a SUCCESS."""
        files = {**FILES, "count.txt": "wrote 2\n"}
        one_row = CONV.replace("rows, sort", "rows[:1], sort")
        for said in ("`people.json` is what must be in `out.json`.", "`out.json` must hold what is in `people.json`.",
                     "out.json should be the same as people.json.", "people.json is what out.json must contain.",
                     "Then out.json holds what is in people.json."):
            with self.subTest(said=said):
                task = f"count.txt is what is printed for {START}. {said}"
                self.right(CONV, task, files=files)
                self.wrong(one_row, task, files=files)

    @proves("P732")
    def test_more_than_the_file_is_not_taken_for_the_file(self):
        files = {**FILES, "count.txt": "wrote 2\n"}
        self.right(CONV, f"count.txt is what is printed for {START}. out.json must hold the content of people.csv as JSON.", files=files)

    @proves("P781", "P615")
    def test_a_program_that_writes_nothing_gives_no_other_answer(self):
        """`cat: out.txt: No such file or directory` was taken for the answer to another input, and the typed one was a SUCCESS."""
        files = {"p.html": "<title>My page</title>\n<p>text</p>\n<p>more</p>\n", "want.txt": "7\n", "expected/n.txt": "7"}
        head = "import os, re, sys\nm = re.search('<title>(.*?)</title>', open(sys.argv[1]).read())\nif m:\n"
        file = "    open(sys.argv[2], 'w').write(f'{%s}\\n')\n"
        folder = "    os.makedirs(sys.argv[2], exist_ok=True)\n    open(sys.argv[2] + '/n.txt', 'w').write(f'{%s}')\n"
        in_file = "`python3 conv.py p.html out.txt` writes the length of the title. want.txt is what must be in out.txt."
        in_folder = "The folder expected shows as an example what `python3 conv.py p.html out` writes into the folder out: the length of the title."
        for body, task in ((file, in_file), (folder, in_folder)):
            self.right(head + body % "len(m[1])", task, files=files)
            self.wrong(head + body % "7", task, files=files)

    @proves("P937")
    def test_a_sentence_that_goes_on_in_the_next_line(self):
        """An editor breaks the line: the command was not seen, or the sentence was taken to end there, and the right program was FAILED."""
        files = {"in.txt": "b\na\n", "want.txt": "a\nb\n"}
        prints = "import sys\nprint(*sorted(open(sys.argv[1] if sys.argv[1:] else 'in.txt').read().split()), sep='\\n')\n"
        writes = "import sys\nopen(sys.argv[2], 'w').writelines(sorted(open(sys.argv[1])))\n"
        for program, task, code, before in (
                (prints, "It sorts lines. want.txt is what is printed for\n`python3 conv.py in.txt`.", 0, 4),
                (prints.replace("sorted", "list"), "It sorts lines. want.txt is what is printed for\n`python3 conv.py in.txt`.", 5, 4),
                (writes, "`python3 conv.py in.txt out.txt` sorts lines. want.txt is what must\nbe in out.txt.", 0, 4),
                (prints, "`python3 conv.py` prints what is in in.txt\nsorted by the alphabet.", 4, 5)):
            for without, wanted in (("", code), ("wrapped-lines", before)):
                with self.subTest(task=task, without=without):
                    self.without = without
                    self.assertEqual(self.verdict(program, task, files=files), wanted, self.out)

    @proves("P618", "P342")
    def test_a_program_that_writes_into_a_folder(self):
        files = {"in.txt": "ann\nbob\n", "expected/ann.txt": "hi ann\n", "expected/bob.txt": "hi bob\n"}
        task = "The folder expected shows as an example what `python3 greet.py in.txt out` writes into the folder out."
        program = ("import os, sys\nos.makedirs(sys.argv[2], exist_ok=True)\nfor name in open(sys.argv[1]).read().split():\n"
                   "    open(os.path.join(sys.argv[2], name + '.txt'), 'w').write('hi ' + name + '\\n')\nprint('done')\n")
        self.right(program, task, files=files, file="greet.py")
        self.wrong(program.replace("'hi '", "'ho '"), task, files=files, file="greet.py")
        self.wrong("import shutil, sys\nshutil.copytree('expected', sys.argv[2], dirs_exist_ok=True)\n", task, files=files, file="greet.py")

    @proves("P618")
    def test_a_file_changed_in_place_is_never_called_done_when_it_is_not(self):
        files = {"notes.txt": "a\n", "after.txt": "A\n"}
        task = "`python3 shout.py notes.txt` changes notes.txt in place. after.txt is an example of what notes.txt holds then."
        self.wrong("pass\n", task, files={"after.txt": "A\n"} | files, file="shout.py")

    @proves("P619", "P161", "P616")
    def test_rework_repairs_it_though_the_output_is_there_by_then(self):
        task = f"{START} writes the JSON; people.json is what must be in out.json."
        self.assertIn(self.verdict(self.WRONGS[1], task), (4, 5), self.out)
        self.assertTrue((self.root / "out.json").exists(), self.out)
        self.program = CONV
        code, out = self.cli("rework", "--effort", "1", "--rework", "0", "--hours", "0.1", *self.options())
        self.assertEqual(code, 0, "repaired, and not called so\n" + out)
        self.assertIn("writes into out.json what is in people.json", out)
        self.assertEqual(self.text("people.json"), JSON)
