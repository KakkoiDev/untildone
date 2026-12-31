"""TASK.md files as people write them, and the line over a night: what it says in the morning is true."""
import json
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


if __name__ == "__main__":
    unittest.main()
