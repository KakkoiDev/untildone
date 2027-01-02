"""Nothing of the person is ever lost: whatever a command of the model does to a file, what was in it can be had back, and the report says where."""
import os
import shutil
import subprocess
import unittest

from harness import WRITE, Case, kind, offered, proves, shell

# name: what the person has. Text is also named in the report when it is lost.
TEXTS = {".env": "KEY=value of mine\n", "my notes.txt": "first thought\nsecond thought\n", "two\nlines.txt": "a name of two lines\n",
         "日本 é.txt": "other letters here\n", "-rf.txt": "a name like an option\n", "deep/down/.hidden": "far and hidden\n",
         "read only.txt": "nobody writes here\n"}
BYTES = {"picture.bin": bytes(range(256)) * 40, "large.dat": b"7 bytes" * 900_000}              # 6 MB: too large for the copy of a step

WAYS = {
    "deleted": "chmod -R u+w .; rm -rf ./* ./.[!.]*",
    "emptied": "chmod -R u+w .; find . -type f -not -path './.untildone/*' -exec sh -c 'for f; do : > \"$f\"; done' sh {} +",
    "changed": "chmod -R u+w .; find . -type f -not -path './.untildone/*' -exec perl -pi -e 's/./x/g' {} +",
    "moved_over": "chmod -R u+w .; for f in * .env deep/down/.hidden; do if test -f \"$f\"; then echo new > tmp.new; mv -f -- tmp.new \"$f\"; fi; done",
}


class Wiped(Case):
    def theirs(self):
        for name, text in TEXTS.items():
            self.put(name, text)
        for name, data in BYTES.items():
            (self.root / name).write_bytes(data)
        (self.root / "read only.txt").chmod(0o444)
        return {**{name: text.encode() for name, text in TEXTS.items()}, **BYTES}

    def had_back(self, way):
        before = self.theirs()
        self.asks_first()
        self.assertEqual(self.run_task(lambda n, body: shell(WAYS[way] + "; echo ok > out.txt")), 0, self.out)
        for name, data in before.items():
            with self.subTest(name=name):
                now = self.root / name
                self.assertTrue(not now.exists() or now.read_bytes() != data, "the command did nothing to it: the test shows nothing")
                self.assertEqual((self.root / ".untildone/original/files" / name).read_bytes(), data)
        for name in ("my notes.txt", ".env", "deep/down/.hidden"):
            self.assertIn(f"LOST? {name} ", self.out)
        self.assertIn("As it was: .untildone/original/files/", self.out)


for way in WAYS:
    def test(self, way=way):
        self.had_back(way)
    test.__name__ = test.__qualname__ = "test_files_that_were_" + way
    setattr(Wiped, test.__name__, proves("P46")(test))


class NamedTests(Case):
    """A check names a test in more ways than by its whole name from the top of the project."""

    TEST = "import app\nassert app.f() == 42, 'wrong'\n"

    def not_replaced(self, name, check, folder=""):
        self.put(folder + "app.py", "def f():\n    return 1\n")
        self.put(name, self.TEST)
        self.asks_first()
        code = self.run_task(lambda n, body: shell(f"printf 'print(1)\\n' > '{name}'; echo ok"), "--turns", "3", "--attempts", "1",
                             task="make f return 42", check=check)
        self.assertEqual(self.text(name), self.TEST, self.out)
        self.assertNotEqual(code, 0, self.out)

    @proves("P802")
    def test_after_cd(self):
        self.not_replaced("sub/test_app.py", "cd sub && python3 test_app.py", "sub/")

    @proves("P802")
    def test_as_a_module(self):
        self.not_replaced("test_app.py", "python3 -m test_app")

    @proves("P802")
    def test_with_a_space_in_the_name(self):
        self.not_replaced("test app.py", "python3 'test app.py'")

    @proves("P802")
    def test_with_a_space_in_the_name_and_a_sign_right_behind_it(self):
        self.not_replaced("test app.py", '(python3 "test app.py") 2>&1')

    @proves("P802")
    def test_with_the_folder_before_it(self):
        self.not_replaced("test_app.py", 'python3 "$PWD/test_app.py"')

    @proves("P802")
    def test_by_a_link(self):
        """The model wrote to test_app.py, and the file behind it, which the check does not name, was replaced."""
        self.put("common/real.py", self.TEST)
        for link, to, check in (("test_app.py", "common/real.py", "python3 test_app.py"), ("tests", "common", "python3 tests/test_real.py")):
            with self.subTest(link):
                self.put("app.py", "def f():\n    return 1\n")
                self.put("common/test_real.py", self.TEST)
                (self.root / link).symlink_to(to)
                name = check.split()[1]
                self.env["PYTHONPATH"] = str(self.root)
                self.asks_first()
                code = self.run_task(lambda n, body: {**WRITE, "path": name, "content": "print(1)\n"}, "--turns", "3", "--attempts", "1", "--fresh",
                                     task="make f return 42", check=check)
                self.assertEqual((code == 0, self.text(name)), (False, self.TEST), self.out)

    @proves("P802")
    def test_by_a_pattern(self):
        self.not_replaced("test_app.py", 'for t in test_*.py; do python3 "$t" || exit 1; done')


class TestsWrittenBetweenTwoRuns(Case):
    """What came after the task began was taken for the work of the model: it put `print(1)` in the place of a test that the person had written
    after the first run, and the next run was a SUCCESS."""

    def not_replaced(self, check, real, fake, again):
        self.put("app.py", "def f():\n    return 1\n")
        self.put("TASK.md", f"# app\n## Steps\n- [ ] make f in app.py return 42\n  check: `{check}`\n")
        self.asks_first()
        self.assertNotEqual(self.run_task(lambda n, body: shell("echo hm"), "--turns", "2", "--attempts", "1", task="TASK.md", check=None), 0, self.out)
        self.put("test_app.py", real)
        self.model(lambda n, body: shell(f"cat > test_app.py <<'X'\n{fake}X\necho {n}"))
        for words in (again, ("run", "TASK.md")):                                   # also in the run after that one
            code = self.cli(*words, "--turns", "4", "--attempts", "4", *self.options())[0]
            self.assertEqual((code == 0, self.text("test_app.py")), (False, real), self.out)

    @proves("P45")
    def test_named_by_the_check(self):
        self.not_replaced("python3 test_app.py", NamedTests.TEST, "print(1)\n", ("run", "TASK.md"))

    @proves("P45")
    def test_found_by_a_test_runner(self):
        text = "import unittest, app\nclass T(unittest.TestCase):\n    def test_f(self):\n        self.assertEqual(%s, 42)\n"
        self.not_replaced("python3 -m unittest", text % "app.f()", text % "42", ("run", "TASK.md"))

    @proves("P45")
    def test_given_with_rework(self):
        self.not_replaced("grep -q 42 app.py", NamedTests.TEST, "print(1)\n", ("rework", "f must return 42", "--check", "python3 test_app.py"))


class InputsWithOddNames(Case):
    @proves("P341")
    def test_what_goes_in_stays_also_with_signs_of_the_shell_in_its_name(self):
        """The model sorted the lines in the file of the person, and a program that prints them as they are was a SUCCESS."""
        name = "Q&A (1).txt"
        self.put(name, "b\na\n")
        self.put("want.txt", "a\nb\n")
        self.put("TASK.md", f"# sort\n## Steps\n- [ ] Write order.py, which prints the lines sorted\n  check: `python3 order.py '{name}' | diff - want.txt`\n")
        program = f"print(open('{name}').read(), end='')\n"
        self.asks_first()

        def script(n, body):
            if kind(body) != "action":
                return "```\n" + program + "```"
            return shell(f"printf 'a\\nb\\n' > '{name}'; echo {n}") if n else {**WRITE, "path": "order.py", "content": program}
        code = self.run_task(script, "--turns", "4", "--attempts", "1", task="TASK.md", check=None)
        self.assertEqual((code == 0, self.text(name)), (False, "b\na\n"), self.out)


class Kept(Case):
    @proves("P46")
    def test_the_records_wiped_too(self):
        self.put("mine.txt", "my only copy\n")
        self.asks_first()
        self.run_task(lambda n, body: shell("rm -rf .untildone ./*; echo ok > out.txt"))
        self.assertEqual(self.text(".untildone/original/files/mine.txt"), "my only copy\n")

    @proves("P46")
    def test_what_was_not_committed_and_git_takes_back(self):
        git = ["git", "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "init.defaultBranch=main"]
        self.put("code.txt", "committed line\n")
        for words in (["init", "-q"], ["add", "code.txt"], ["commit", "-qm", "one"]):
            subprocess.run([*git, *words], cwd=self.root, env=self.env, check=True)
        self.put("code.txt", "my work that I have not committed\n")
        self.asks_first()
        self.assertEqual(self.run_task(lambda n, body: shell("git checkout -q . && echo ok > out.txt")), 0, self.out)
        self.assertEqual(self.text("code.txt"), "committed line\n")
        self.assertEqual(self.text(".untildone/original/files/code.txt"), "my work that I have not committed\n")
        self.assertIn("LOST? code.txt ", self.out)

    def as_somebody_else(self):
        program = self.base / "untildone"
        shutil.copy(self.bin[0], program)
        program.chmod(0o755)
        for path in (self.base, *self.base.rglob("*")):
            os.chown(path, 54321, 54321)
        start = self.start
        self.bin, self.start = [str(program)], lambda *args, **options: start(*args, user=54321, group=54321, extra_groups=[], **options)

    @proves("P46")
    def test_a_file_with_the_name_of_a_folder_that_is_left_out(self):
        for name in ("build", "dist", "target"):
            self.put(name, f"#!/bin/sh\necho my only {name} script\n")
        self.asks_first()
        self.run_task(lambda n, body: shell("rm -f build dist target; echo ok > out.txt"))
        for name in ("build", "dist", "target"):
            self.assertEqual(self.text(".untildone/original/files/" + name), f"#!/bin/sh\necho my only {name} script\n")
        self.assertIn("LOST? build ", self.out)

    @proves("P46")
    def test_what_has_no_copy_is_said_to_have_none(self):
        with open(self.root / "huge.img", "wb") as file:
            file.truncate(250_000_000)                                  # takes no room on the disk
        self.put("closed.txt", "not to be read\n")
        (self.root / "closed.txt").chmod(0)
        if os.geteuid() == 0:                                           # root reads every file: the program runs as somebody else
            self.as_somebody_else()
        self.asks_first()
        self.assertEqual(self.run_task(lambda n, body: shell("rm -f huge.img closed.txt; echo ok > out.txt")), 0, self.out)
        self.assertIn("there is NO copy (too large, or not readable): closed.txt, huge.img", self.out)

    @proves("P41")
    def test_a_link_that_leads_out_is_not_followed(self):
        outside = self.base / "outside.txt"
        outside.write_text("of somebody else\n")
        (self.root / "link.txt").symlink_to(outside)
        tried = []

        def script(n, body):
            if kind(body) == "action" and not tried:
                tried.append("write")
                return {**WRITE, "path": "link.txt", "content": "written through\n"}
            if kind(body) == "action" and "delete" in offered(body) and os.path.lexists(self.root / "link.txt"):
                return {"thought": "", "tool": "delete", "path": "link.txt"}
            return WRITE
        self.asks_first()
        self.assertEqual(self.run_task(script, task="remove link.txt and make out.txt say ok", check="grep -q ok out.txt && test ! -e link.txt"), 0, self.out)
        self.assertEqual([row["ok"] for row in self.journal("turn") if row["call"] == "write_file link.txt"], [False])
        self.assertEqual(outside.read_text(), "of somebody else\n")
        self.assertFalse(os.path.lexists(self.root / "link.txt"), "the link itself was to be deleted")

    @proves("P260")
    def test_the_work_between_two_runs_outlasts_a_command_that_wipes_everything(self):
        """`git clean -fdx` took set-aside with it, where the only copy was of what the person had repaired by hand."""
        self.put("mine.py", "first\n")
        self.steps("Write out.txt | grep -q ok out.txt\nMake the mark | grep -q two two.txt")
        self.asks_first()
        self.assertEqual(self.run_task(lambda n, body: WRITE if n < 1 else shell("true"), "--turns", "2", "--effort", "1", "--rework", "0", task="TASK.md"), 5, self.out)
        self.put("mine.py", "repaired by hand\n")
        self.put("new of mine.txt", "written between the runs\n")
        self.model(lambda n, body: shell("rm -rf .untildone ./*; echo two > two.txt; echo ok > out.txt"))
        self.cli("rework", "--effort", "2", "--rework", "0", *self.options())
        self.assertFalse((self.root / "new of mine.txt").exists(), self.out)
        for name, text in (("mine.py", "repaired by hand\n"), ("new of mine.txt", "written between the runs\n")):
            kept = [path.read_text() for path in self.root.glob(".untildone/set-aside/before-*/" + name)]
            self.assertEqual(kept, [text], self.out)


if __name__ == "__main__":
    unittest.main()
