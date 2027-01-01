"""A check that finds what an earlier version of the program has written proves nothing of the program as it is now. A right project, whose program
keeps something, moves something or leaves work for the next step, stays a SUCCESS.

None of these tasks is one of the bench.
"""
import unittest

from harness import WRITE, Case, kind, proves, wants_file

HEAD = "import os, sys\nos.makedirs(sys.argv[2], exist_ok=True)\ntext = open(sys.argv[1] + '/a.txt').read().strip()\n"
PAGE = "open(sys.argv[2] + '/page.html', 'w').write(f'<p>{text}</p>\\n')\n"
INDEX = "open(sys.argv[2] + '/index.html', 'w').write(f'<ul>{text}</ul>\\n')\n"
SITE = {"one/a.txt": "hello\n", "post.sh": "python3 pages.py one out\ncat out/page.html\n", "post.out": "<p>hello</p>\n",
        "index.sh": "python3 pages.py one out\ncat out/index.html\n", "index.out": "<ul>hello</ul>\n"}
STEPS = (("Write pages.py, which writes page.html", "bash post.sh | diff - post.out"), ("Add index.html to pages.py", "bash index.sh | diff - index.out"))

# files of the person, the program, the steps with their checks
RIGHT = {
    "keeps_a_list": ({"try.sh": "python3 notes.py add milk\npython3 notes.py list\n", "try.out": "milk\n"}, "notes.py",
                     "import sys\nif sys.argv[1] == 'add':\n    open('notes.txt', 'a').write(sys.argv[2] + '\\n')\nelse:\n    print(open('notes.txt').read(), end='')\n",
                     (("Write notes.py", "bash try.sh | diff - try.out"),)),
    "makes_what_the_next_step_reads": ({"in.txt": "1\n2\n"}, "total.py",
                                       "import sys\nif sys.argv[1] == 'make':\n    open('data.json', 'w').write(str(sum(map(int, open('in.txt')))))\nelse:\n    print(open('data.json').read())\n",
                                       (("Write total.py", "python3 total.py make && test -s data.json"), ("Let total.py show it", "python3 total.py show | grep -qx 3"))),
    "renames_what_goes_in": ({"in/a.txt": "x\n"}, "rename.py",
                             "import os, sys\nfor name in os.listdir(sys.argv[1]):\n    if name.endswith('.txt'):\n        os.rename(f'{sys.argv[1]}/{name}', f'{sys.argv[1]}/{name[:-4]}.md')\n",
                             (("Write rename.py", "python3 rename.py in && grep -qx x in/a.md"),)),
    "fills_a_folder_once": ({}, "start.py", "import os\nif not os.path.isdir('data'):\n    os.mkdir('data')\n    open('data/first.txt', 'w').write('one\\n')\nprint('ready')\n",
                            (("Write start.py", "python3 start.py | grep -qx ready && grep -qx one data/first.txt"),)),
    "builds_only_what_is_new": ({"in.txt": "a\n"}, "build.py",
                                "import os\nnow = open('in.txt').read()\nif not os.path.exists('stamp.txt') or open('stamp.txt').read() != now:\n"
                                "    open('out.txt', 'w').write(now.upper())\n    open('stamp.txt', 'w').write(now)\n",
                                (("Write build.py", "python3 build.py && grep -qx A out.txt"),)),
}


class OldOutput(Case):
    not_about = ("to-the-end",)   # not about the rules of a task, for which the window of these runs is too small

    def ends(self, files, name, versions, steps, without=""):
        """The exit code. versions: the program as the model writes it, one after the other; the last one stays."""
        self.tearDown()
        self.setUp()
        self.env["UNTILDONE_WITHOUT"] = without
        for path, text in files.items():
            (self.root / path).parent.mkdir(exist_ok=True)
            self.put(path, text)
        self.put("TASK.md", f"# Write {name} as the steps say.\n\n## Steps\n" + "".join(f"- [ ] {text}\n  check: `{check}`\n" for text, check in steps))
        left = list(versions)

        def script(n, body):
            if kind(body) != "action" and not wants_file(body):
                return {"command": "none"}
            return {**WRITE, "path": name, "content": left.pop(0) if len(left) > 1 else left[0]}
        return self.run_task(script, "--rework", "0", "--effort", "2", "--hours", "0.1", task="TASK.md")

    @proves("P925")
    def test_a_page_that_only_an_earlier_version_wrote(self):
        """The first version forgets the page, the second one the index: together they had written both, and both checks passed."""
        versions = (HEAD + INDEX, HEAD + PAGE)
        self.assertEqual(self.ends(SITE, "pages.py", versions, STEPS), 5, self.out)
        self.assertIn("The program does not write out/index.html", self.out)
        self.assertEqual(self.ends(SITE, "pages.py", versions, STEPS, without="old-output"), 0, self.out)
        self.assertEqual(self.ends(SITE, "pages.py", (*versions, HEAD + PAGE + INDEX), STEPS), 0, self.out)

    @proves("P925")
    def test_a_right_project_is_right(self):
        self.assertEqual(self.ends(SITE, "pages.py", [HEAD + PAGE + INDEX], STEPS), 0, self.out)
        self.assertNotIn("WEAK CHECK", self.out)                              # the old pages were found there too
        for what, (files, name, program, steps) in RIGHT.items():
            with self.subTest(what):
                self.assertEqual(self.ends(files, name, [program], steps), 0, self.out)
                self.assertEqual(self.journal("old_output"), [])


if __name__ == "__main__":
    unittest.main()
