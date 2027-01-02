"""The end checks and `rework`, where what the report says of a step that was given up was not true."""
import unittest

from harness import WRITE, Case, kind, proves, wants_file


class ChecksThatDoNotSayTheSame(Case):
    def counted(self, condition, then="&& grep -q ok out.txt"):
        """A check that counts how often it was asked, in a file outside of the project, and passes by that number."""
        n = self.base / "n"
        return f"n=$(cat {n} 2>/dev/null || echo 0); echo $((n+1)) > {n}; [ {condition} ] {then}"

    @proves("P1234")
    def test_a_check_that_fails_and_passes_with_the_same_files_is_said_to_do_so(self):
        """It passed every second time. The report said "other steps keep breaking it" of the only step, and, from the trace of a run that had
        passed: "the file out.txt must NOT contain the text ok. Now it does: take it out"."""
        self.assertEqual(self.run_task(lambda n, body: WRITE, "--hours", "0.1", check=self.counted("$((n % 2)) = 1")), 5, self.out)
        self.assertEqual(self.text("out.txt"), "ok\n")
        why = [r["why"] for r in self.journal("settled")]
        self.assertEqual(why, ["its check does not say the same each time: it failed, and passed when it was run once more with nothing changed"])
        self.assertIn("Why the work on it ended: " + why[0], self.out)
        self.assertIn("this check failed, and passed when it was run once more with nothing changed", self.out)
        for untrue in ("other steps", "must NOT contain", "take it out", "the one that failed"):
            self.assertNotIn(untrue, self.out)
        self.assertNotIn("must NOT contain", str(self.requests))       # the model was not told to take out what the check asks for

    @proves("P1234")
    def test_the_only_step_is_not_broken_by_other_steps(self):
        """The check prints something, so it is not run a second time to see which command failed: nothing shows that it would pass with the same
        files. What is known is that it passed each time the step was finished and failed at the end."""
        log = self.base / "asked"
        check = f"echo x >> {log}; echo run $(wc -l < {log}); test $(( $(wc -l < {log}) % 2 )) = 1"
        self.assertEqual(self.run_task(lambda n, body: WRITE, task="x", check=check), 5, self.out)
        why = [r["why"] for r in self.journal("settled")]
        self.assertEqual(why, ["its check passed each time the step was finished, and failed each time that it was run again at the end"])
        self.assertIn("Why the work on it ended: " + why[0], self.out)
        self.assertNotIn("other steps", self.out)

    @proves("P1234")
    def test_of_two_steps_it_may_be_the_other_one(self):
        self.steps("one | grep -q one a.txt\ntwo | grep -q two a.txt")

        def script(n, body):
            return {**WRITE, "path": "a.txt", "content": ("two" if "grep -q two" in str(body).split("grep -q one")[-1] else "one") + "\n"}
        self.assertEqual(self.run_task(script, "--hours", "0.1", task="TASK.md", limit=300), 5, self.out)
        for why in [r["why"] for r in self.journal("settled") if "keep" in r["why"]]:
            self.assertEqual(why, "other steps keep breaking it, or its check does not say the same each time")

    @proves("P1234")
    def test_a_check_that_fails_each_time_is_explained_as_before(self):
        self.assertEqual(self.run_task(lambda n, body: {**WRITE, "content": "no\n"}, "--effort", "2", "--rework", "0", "--hours", "0.1",
                                       check="test -f out.txt && grep -q ok out.txt"), 5, self.out)
        self.assertIn("the last command below is the one that failed", self.out)
        self.assertIn('the file out.txt must contain the text "ok". Now it does not.', self.out)
        self.assertNotIn("nothing changed", self.out)


class WordsAgainstTheTask(Case):
    def writes(self, content):
        def script(n, body):
            return {**WRITE, "content": content} if kind(body) == "action" or wants_file(body) else {"command": "none"}
        return script

    @proves("P1235")
    def test_work_that_was_taken_back_is_not_nothing(self):
        """The check of the task wants ok in out.txt. "It must say no", said with rework, made a step without a check; the model wrote no, which
        broke the step that had passed and was taken back each time, and the report said: "The model made nothing for it"."""
        self.assertEqual(self.run_task(self.writes("ok\n"), "--effort", "2", "--rework", "0", "--hours", "0.1"), 0, self.out)
        self.model(self.writes("no\n"))
        code, out = self.cli("rework", "out.txt must say no and not ok", *self.options("--effort", "2", "--hours", "0.1"))
        self.assertEqual(code, 5, out)
        self.assertEqual(self.text("out.txt"), "ok\n")                 # what the person's check proves is kept
        self.assertTrue(self.journal("finished_work_restored"), out)
        self.assertIn("What the model made for it broke a step that had passed, and was taken back.", out)
        for untrue in ("made nothing for it", "the model produced nothing for it"):
            self.assertNotIn(untrue, out)
        self.assertEqual([(s["status"], s["empty"]) for s in __import__("json").loads(self.cli("status", "--json")[1])["steps"]],
                         [("done", False), ("settled", False)])

    @proves("P1235")
    def test_a_model_that_writes_nothing_has_made_nothing(self):
        self.assertEqual(self.run_task(self.writes("ok\n"), "--effort", "2", "--rework", "0", "--hours", "0.1"), 0, self.out)
        self.model(lambda n, body: {"thought": "", "tool": "read_file", "path": "out.txt"} if kind(body) == "action" else {"command": "none"})
        code, out = self.cli("rework", "out.txt must say no and not ok", *self.options("--effort", "2", "--hours", "0.1"))
        self.assertEqual(code, 5, out)
        self.assertIn("The model made nothing for it", out)
        self.assertNotIn("taken back", out)


if __name__ == "__main__":
    unittest.main()
