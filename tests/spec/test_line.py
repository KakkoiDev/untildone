"""TASK.md files as people write them, and the line over a night: what it says in the morning is true."""
import json
import shutil
import unittest

from harness import WRITE, Case, proves


class Below(Case):
    """The command stands below the line `check:`."""

    @proves("P250")
    def test_every_command_in_a_code_block_must_pass(self):
        self.put("TASK.md", "# G\n## Steps\n- write out.txt\n  check:\n  ```bash\n  grep -q good out.txt\n  test -s out.txt\n  ```\n")
        self.model(lambda n, body: WRITE)                                                           # out.txt says ok, and never good
        code, out = self.cli("run", "TASK.md", *self.options("--effort", "2", "--rework", "0"))
        self.assertEqual((code, "FAILED" in out), (5, True), out)

    @proves("P251")
    def test_a_list_below_the_word_check(self):
        self.put("TASK.md", "# G\n## Steps\n1. write out.txt\n   **Check:**\n   - `test -s out.txt`\n   - `grep -q ok out.txt`\n")
        code, out = self.cli("check", "TASK.md")
        self.assertEqual((code, "check: test -s out.txt && grep -q ok out.txt" in out), (0, True), out)
        self.model(lambda n, body: WRITE)
        self.assertEqual(self.cli("run", "TASK.md", *self.options("--effort", "2", "--rework", "0"))[0], 0, self.out)


class Morning(Case):
    def rows(self):
        return json.loads((self.base / "line/queue.json").read_text())

    @proves("P253")
    def test_the_report_says_that_a_change_of_the_task_was_undone(self):
        task = "# One\n## Steps\n- write out.txt\n  check: `grep -q ok out.txt`\n"
        self.put("TASK.md", task)

        def script(n, body):
            self.put("TASK.md", task + "- write b.txt\n  check: `test -f b.txt`\n")                   # the person thinks of something more
            return WRITE
        self.model(script)
        self.assertEqual(self.cli("run", "TASK.md", *self.options())[0], 0, self.out)
        self.assertEqual(self.text("TASK.md"), task)
        self.assertRegex(self.out, r"changed during the run and put back: TASK\.md .*\.untildone/set-aside")
        self.assertIn("b.txt", "".join(p.read_text() for p in (self.root / ".untildone/set-aside").rglob("TASK.md")))


if __name__ == "__main__":
    unittest.main()
