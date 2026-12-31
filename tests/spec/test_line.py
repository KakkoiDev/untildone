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


if __name__ == "__main__":
    unittest.main()
