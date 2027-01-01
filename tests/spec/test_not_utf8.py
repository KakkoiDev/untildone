"""A check that cannot be kept as it was written is not run as another one."""
import os

from harness import Case, shell


class NotUTF8(Case):
    def test_a_check_with_a_byte_that_is_not_utf8_is_refused_and_never_passes(self):
        """`! grep -q caf<e9> data.txt` became `! grep -q caf� data.txt`, which passed at once: SUCCESS with the word still there."""
        (self.root / "data.txt").write_bytes(b"caf\xe9\n")
        (self.root / "TASK.md").write_bytes(b"# G\n## Steps\n- [ ] take the word out\n  check: `! grep -q caf\xe9 data.txt`\n")
        self.model(lambda n, body: shell("true"))
        check = os.fsdecode(b"! grep -q caf\xe9 data.txt")
        for args in (("run", "take the word out", "--check", check), ("run", "TASK.md"), ("check", "TASK.md"),
                     ("queue", "add", "TASK.md"), ("queue", "add", "take the word out", "--check", check)):
            with self.subTest(args=args[:2]):
                code, out = self.cli(*args, *(self.options() if args[0] == "run" else []))
                self.assertNotEqual(code, 0, out)
                self.assertIn("not UTF-8", out)
                self.assertNotIn("SUCCESS", out)
        self.assertEqual(self.requests, [])
        self.assertEqual((self.root / "data.txt").read_bytes(), b"caf\xe9\n")

    def test_nor_when_the_task_comes_through_stdin(self):
        """`run TASK.md` refused it, and `run - < TASK.md` said SUCCESS, with the word still in the file."""
        (self.root / "data.txt").write_bytes(b"caf\xe9\n")
        task = self.base / "TASK.md"
        task.write_bytes(b"# G\n## Steps\n- [ ] take the word out\n  check: `! grep -q caf\xe9 data.txt`\n")
        self.model(lambda n, body: shell("true"))
        for args in (("run", "-", *self.options()), ("run", "-", "--dry-run", *self.options()), ("check", "-")):
            with self.subTest(args=args[:3]), open(task, "rb") as typed:
                proc = self.start(*args, stdin=typed)
                out = proc.communicate(timeout=60)[0].decode("utf-8", "replace")
                self.assertEqual(proc.returncode, 3, out)
                self.assertIn("not UTF-8", out)
                self.assertNotIn("SUCCESS", out)
        self.assertEqual(self.requests, [])

    def test_a_task_file_with_such_a_byte_outside_the_checks_is_taken(self):
        (self.root / "TASK.md").write_bytes(b"# caf\xe9\n## Steps\n- [ ] first\n  check: `test -s out.txt`\n")
        code, out = self.cli("check", "TASK.md")
        self.assertEqual(code, 0, out)
