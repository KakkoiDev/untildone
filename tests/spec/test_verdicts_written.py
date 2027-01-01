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
    def verdict(self, program, task, files=FILES, file="conv.py"):
        self.tearDown()
        self.setUp()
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
