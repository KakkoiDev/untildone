"""A file that is there is changed in places (the rule small-edits)."""
from harness import Case, kind, offered, proves, shell

PROGRAM = "import sys\n\n" + "".join(f"def f{n}(x):\n    return x + {n}\n\n" for n in range(6)) + "print(f0(int(sys.argv[1])) - 1)\n"
CHECK = 'test "$(python3 calc.py 4)" = 4'


def said(request):
    return "\n".join(m["content"] for m in request["messages"])


class SmallEdits(Case):
    def edits(self, reply, *more, **options):
        """The model wants to change calc.py. Returns (exit code, the requests for places, those for the whole file)."""
        self.put("calc.py", PROGRAM)

        def script(n, body):
            if kind(body) == "action":
                return {"thought": "the last line takes 1 away", "tool": "change_file", "path": "calc.py"}
            if "write only what changes" in said(body):
                return reply
            return "```python\n" + PROGRAM.replace(" - 1)", ")") + "```"
        code = self.run_task(script, *more, task="repair calc.py", check=CHECK, **options)
        return code, [r for r in self.requests if "write only what changes" in said(r)], [r for r in self.requests if "complete content of calc.py" in said(r)]

    @proves("P753")
    def test_only_the_place_that_is_named_changes(self):
        code, places, whole = self.edits("<<<<<<< OLD\nprint(f0(int(sys.argv[1])) - 1)\n=======\nprint(f0(int(sys.argv[1])))\n>>>>>>> NEW\n")
        self.assertEqual((code, len(places), whole), (0, 1, []), self.out)
        self.assertEqual(self.text("calc.py"), PROGRAM.replace(" - 1)", ")"))
        self.assertIn("change_file", offered(self.requests[0]))
        self.assertEqual(offered(self.requests[0])["change_file"]["path"]["enum"], ["calc.py"])
        self.assertIn("--- calc.py\n" + PROGRAM, said(places[0]))
        self.assertIn("THE CHANGE TO MAKE: the last line takes 1 away", said(places[0]))
        self.assertEqual([e["problem"] for e in self.journal("small_edit")], [""])

    @proves("P753")
    def test_a_file_from_windows_keeps_its_line_ends_and_its_mark(self):
        def script(n, body):
            if kind(body) == "action":
                return {"thought": "", "tool": "change_file", "path": "list.csv"}
            return "<<<<<<< OLD\nname0;0\n=======\nname0;77\n>>>>>>> NEW\n"
        for mark in ("", "\ufeff"):
            with self.subTest(mark=mark):
                self.again()
                table = mark + "".join(f"name{n};{n}\r\n" for n in range(12))
                (self.root / "list.csv").write_bytes(table.encode())
                self.assertEqual(self.run_task(script, task="change list.csv: name0 has 77", check="grep -q 'name0;77' list.csv"), 0, self.out)
                self.assertEqual((self.root / "list.csv").read_bytes(), table.replace("name0;0", "name0;77").encode())

    @proves("P753")
    def test_the_model_is_told_that_the_marks_are_not_in_the_file(self):
        """Real: the answer was "wrote library.py (46 lines)", and the model wrote everything again: "I made a mess with merge markers"."""
        self.edits("<<<<<<< OLD\nimport sys\n=======\nimport sys\nimport os\n>>>>>>> NEW\n", "--turns", "2")
        told = [said(r) for r in self.requests if "changed 1 place of calc.py" in said(r)]
        self.assertTrue(told, self.out)
        self.assertIn("are not in the file\nLines removed (-) and added (+):\n+import os", told[0])

    @proves("P753")
    def test_the_line_ends_of_windows_stay(self):
        """All lines of the file got other ends when one line was changed."""
        windows = PROGRAM.replace("\n", "\r\n").encode()
        (self.root / "calc.py").write_bytes(windows)

        def script(n, body):
            if kind(body) != "action":
                return "<<<<<<< OLD\nprint(f0(int(sys.argv[1])) - 1)\n=======\nimport os\nprint(f0(int(sys.argv[1])) - 2)\n>>>>>>> NEW\n"
            return {"thought": "", "tool": "change_file", "path": "calc.py"} if n == 0 else shell("echo hm")
        self.run_task(script, "--turns", "2", "--attempts", "1", task="repair calc.py", check=CHECK)
        self.assertEqual((self.root / "calc.py").read_bytes(), windows.replace(b"print(f0(int(sys.argv[1])) - 1)", b"import os\r\nprint(f0(int(sys.argv[1])) - 2)"))
        told = [said(r) for r in self.requests if "changed 1 place of calc.py" in said(r)]
        self.assertIn("Lines removed (-) and added (+):\n-print(f0(int(sys.argv[1])) - 1)\n+import os\n+print(f0(int(sys.argv[1])) - 2)\n", told[0])

    @proves("P753")
    def test_places_that_do_not_fit_change_nothing_and_the_file_is_written_whole(self):
        for reply in ("<<<<<<< OLD\n    return x\n=======\n    return 0\n>>>>>>> NEW\n", "I would change the last line.",
                      "<<<<<<< OLD\nimport sys\n=======\nimport os\n>>>>>>> NEW\n<<<<<<< OLD\nnot there\n=======\nx\n>>>>>>> NEW\n",
                      "<<<<<<< OLD\nimport sys\n=======\nimport sys\nimport os\n<<<<<<< OLD\nprint(f0(int(sys.argv[1])) - 1)\n=======\nprint(f0(int(sys.argv[1])))\n>>>>>>> NEW\n",
                      "<<<<<<< OLD\nimport sys\n=======\nimport sys\n>>>>>>> NEW\n"):
            with self.subTest(reply=reply):
                self.again()
                code, places, whole = self.edits(reply)
                self.assertEqual((code, len(places), len(whole)), (0, 1, 1), self.out)
                self.assertEqual(self.text("calc.py"), PROGRAM.replace(" - 1)", ")"))
                self.assertTrue(self.journal("small_edit")[0]["problem"])

    @proves("P753")
    def test_it_is_offered_only_where_there_is_something_to_change(self):
        self.put("calc.py", "print(1)\n")
        self.put("test_it.py", PROGRAM)
        self.run_task(lambda n, body: {"thought": "", "tool": "run", "command": "true"}, "--turns", "2", "--attempts", "1", "--protect", "test_it.py", task="repair calc.py", check=CHECK)
        self.assertNotIn("change_file", offered(next(r for r in self.requests if kind(r) == "action")))
