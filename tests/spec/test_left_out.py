"""What is not shown to the model is said to it: a file without room, wishes beyond six, the rest of a long line."""
import unittest

from harness import Case, head, kind, proves, wants_file

NOTE = "there was no room to show them: big.py (120000 bytes)"


class LeftOut(Case):

    def what_the_writer_is_shown(self):
        self.put("big.py", "s = 1\n" * 20000)

        def script(n, body):
            if kind(body) == "action":
                return {"thought": "", "tool": "write_file", "path": "out.txt"}
            return "```\nok\n```"
        self.run_task(script)
        return head([b for b in self.requests if wants_file(b, "out.txt")][0])

    @proves("P742")
    def test_a_file_without_room_is_named(self):
        self.assertIn(NOTE, self.what_the_writer_is_shown())

    @proves("P742")
    def test_without_the_rule_it_is_not(self):
        self.env["UNTILDONE_WITHOUT"] = "left-out-said"
        self.assertNotIn(NOTE, self.what_the_writer_is_shown())

    @proves("P743")
    def test_wishes_that_are_not_listed_are_counted(self):
        self.steps("\n".join(f"Add the line wish{n} to out.txt | grep -q wish{n} out.txt" for n in range(1, 10)))

        def script(n, body):
            if kind(body) == "action":
                return {"thought": "", "tool": "write_file", "path": "out.txt"}
            return "```\n" + "".join(f"wish{n}\n" for n in range(1, 10)) + "```"
        self.run_task(script, task="TASK.md")
        asked = [head(b) for b in self.requests if wants_file(b, "out.txt")]
        self.assertTrue(asked)
        self.assertIn("- and 2 more that are not listed here", asked[0])



if __name__ == "__main__":
    unittest.main()
