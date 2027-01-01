"""TASK.md files as people write them, and the line over a night: what it says in the morning is true."""
import json
import re
import shutil
import unittest

from harness import WRITE, Case, kind, proves, wants_file


class Below(Case):
    """The command stands below the line `check:`."""

    @proves("P250")
    def test_every_command_in_a_code_block_must_pass(self):
        self.put("TASK.md", "# G\n## Steps\n- write out.txt\n  check:\n  ```bash\n  grep -q good out.txt\n  test -s out.txt\n  ```\n")
        self.model(lambda n, body: WRITE)                                                           # out.txt says ok, and never good
        code, out = self.cli("run", "TASK.md", *self.options("--effort", "2", "--rework", "0"))
        self.assertEqual((code, "FAILED" in out), (5, True), out)

    @proves("P250")
    def test_a_line_that_starts_something_in_the_background_or_closes_its_own_loop_is_one_command_of_its_own(self):
        for block in ("sleep 1 &\n  grep -q good out.txt\n  kill %1",
                      "grep -q good out.txt\n  for f in out.txt; do test -s $f; done",
                      "grep -q good out.txt\n  if test -s out.txt; then true; fi"):
            with self.subTest(block=block):
                self.put("TASK.md", f"# G\n## Steps\n- write out.txt\n  check:\n  ```bash\n  {block}\n  ```\n")
                self.put("out.txt", "ok\n")                                                                   # never says good
                code, out = self.cli("check", "TASK.md")
                self.assertIn("fails now", out)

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

    @proves("P713")
    def test_words_for_a_task_outlast_an_earlier_one_of_its_folder(self):
        """Both are over and wait again. The earlier one would begin anew and put the record of the later one away, with the words in it."""
        seen = []
        self.model(lambda n, body: seen.append(json.dumps(body)) or WRITE)
        for goal in "first", "second":
            self.assertEqual(self.cli("queue", "add", goal, "--check", "grep -q ok out.txt", "--dir", "a")[0], 0, self.out)
        self.assertEqual(self.cli("queue", "run", *self.options("--quiet"))[0], 0, self.out)
        self.assertEqual(self.cli("queue", "rework", "1")[0], 0, self.out)
        self.assertEqual(self.cli("queue", "rework", "2", "it must greet the moon")[0], 0, self.out)
        self.assertEqual([row["id"] for row in json.loads(self.cli("queue", "--json")[1])], [2, 1])
        seen.clear()
        self.cli("queue", "run", *self.options("--quiet"))
        self.assertTrue(any("greet the moon" in body for body in seen), self.out)

    @proves("P713")
    def test_a_task_that_is_over_goes_back_in_line_with_what_is_wrong(self):
        good = []
        self.model(lambda n, body: {**WRITE, "content": "ok fine\n" if good else "no\n"})
        again = lambda *words: self.cli("queue", "rework", *words)[0]
        run = lambda: self.cli("queue", "run", *self.options("--effort", "2", "--rework", "0"))[0]
        self.cli("queue", "add", "make out.txt", "--check", "grep -q ok out.txt", "--dir", "a")
        self.assertEqual(again("1"), 2, self.out)                                                   # it waits
        self.assertEqual(again("7"), 2, self.out)
        self.assertEqual(run(), 1, self.out)
        good.append(1)
        self.assertEqual(again("1", "write ok into it"), 0, self.out)
        self.assertEqual([(r["id"], r["status"], r["result"]) for r in self.rows()], [(1, "waiting", "")])
        self.assertEqual(run(), 0, self.out)
        self.assertEqual([r["result"] for r in self.rows()], ["done, every check passed"])
        self.assertEqual(again("1"), 3, self.out)                                                   # nothing failed, nothing said
        self.assertIn("say what is wrong: untildone queue rework 1 \"", self.out)          # the command for where the person is
        self.assertEqual(again("1", "--step", "9"), 3, self.out)
        self.assertIn(f"untildone status {self.root / 'a'}", self.out)
        self.assertEqual(self.rows()[0]["status"], "finished")
        self.assertEqual(again("1", "--step", "1", "--check", "grep -q fine out.txt"), 0, self.out)
        self.assertEqual(run(), 0, self.out)
        step = json.loads((self.root / "a/.untildone/state.json").read_text())["steps"][0]
        self.assertEqual((step["check"], step["check_from"], step["status"]), ("grep -q fine out.txt", "user", "done"))

    @proves("P713")
    def test_a_person_who_has_looked_says_that_it_is_right(self):
        note = "<!-- untildone draft: the model thought up these checks. Read them, and take this line out when they are right. -->"
        self.put("c/TASK.md", f"# G\n\n{note}\n\n## Steps\n- write out.txt\n  check: `grep -q ok out.txt`\n")
        self.model(lambda n, body: WRITE)
        run = lambda: self.cli("queue", "run", *self.options("--effort", "2", "--rework", "0"))[0]
        self.cli("queue", "add", "c/TASK.md")
        self.assertEqual(run(), 0, self.out)
        self.assertIn("not proven", self.rows()[0]["result"])
        self.assertEqual(self.rows()[0]["record"], json.loads((self.root / "c/.untildone/state.json").read_text())["created"])
        self.assertEqual(self.cli("queue", "rework", "1", "it is fine", "--accept")[0], 3, self.out)
        self.assertEqual(self.cli("queue", "rework", "1", "--accept")[0], 0, self.out)
        self.assertEqual(run(), 0, self.out)
        self.assertEqual(self.rows()[0]["result"], "done, every check passed")
        self.assertEqual((self.root / "c/TASK.md").read_text(), "# G\n\n## Steps\n- write out.txt\n  check: `grep -q ok out.txt`\n")
        self.assertEqual(self.cli("queue", "rework", "1", "--accept")[0], 3, self.out)              # nothing waits for a yes any more

    @proves("P749")
    def test_a_person_who_says_that_it_is_good_is_told_how_to_say_yes(self):
        """`rework "looks good"` on work that only the model had tested said what to type when something is wrong, and not how a yes counts."""
        note = "<!-- untildone draft: the model thought up these checks. Read them, and take this line out when they are right. -->"
        self.put("c/TASK.md", f"# G\n\n{note}\n\n## Steps\n- write out.txt\n  check: `grep -q ok out.txt`\n")
        self.model(lambda n, body: WRITE)
        self.cli("queue", "add", "c/TASK.md")
        self.assertEqual(self.cli("queue", "run", *self.options("--rework", "0"))[0], 0, self.out)
        self.assertEqual(self.cli("rework", "looks good", "--dir", "c", *self.options())[0], 3, self.out)
        self.assertIn("take the line of `untildone draft` out of TASK.md, then: untildone run", self.out)
        self.assertEqual(self.cli("queue", "rework", "1", "looks good, thanks")[0], 3, self.out)
        said = re.search(r"To say that it is right: untildone (queue rework 1 --accept)\.", self.out)
        self.assertTrue(said, self.out)
        self.assertEqual(self.cli(*said[1].split())[0], 0, self.out)
        self.assertEqual(self.cli("queue", "run", *self.options("--rework", "0"))[0], 0, self.out)
        self.assertEqual(self.rows()[0]["result"], "done, every check passed")

    @proves("P749")
    def test_a_command_that_is_typed_as_the_report_shows_it_ruins_nothing(self):
        """`rework "what should be different"` became a step that nobody can do, and `--check "COMMAND"` took the place of the person's check: a
        finished task was FAILED."""
        self.model(lambda n, body: WRITE)
        self.assertEqual(self.cli("run", "make out.txt", "--check", "grep -q ok out.txt", *self.options())[0], 0, self.out)
        self.cli("queue", "add", "make out.txt", "--check", "grep -q ok out.txt", "--dir", "q")
        self.assertEqual(self.cli("queue", "run", *self.options())[0], 0, self.out)
        before, rows = self.text(".untildone/state.json"), self.rows()
        for words in (["what should be different"], ["..."], ["--step", "1", "--check", "COMMAND"]):
            self.assertEqual(self.cli("rework", *words, *self.options("--effort", "2"))[0], 3, self.out)
            self.assertIn("stands for", self.out)
            self.assertEqual(self.cli("queue", "rework", "1", *words)[0], 3, self.out)
        self.assertEqual((self.text(".untildone/state.json"), self.rows()), (before, rows))

    @proves("P713")
    def test_rules_that_were_not_tried_are_tried_when_the_task_is_put_back_without_words(self):
        """The window was too small to try the rules, so the task ended as not proven. `queue rework 1` said that nothing had failed, and for a
        task of the queue there was no other way to have them tried."""
        self.put("c/in.csv", "a,1\nb,2\n")
        self.put("c/sum.txt", "3\n")
        self.put("c/TASK.md", "# Write sum.py. It prints the sum of the second column of a file. Lines without anything in them are left out.\n\n"
                              "## Steps\n- write sum.py\n  check: `python3 sum.py in.csv | diff - sum.txt`\n")
        program = "import sys\nprint(sum(int(l.split(',')[1]) for l in open(sys.argv[1]) if l.strip()))\n"
        self.model(lambda n, body: {**WRITE, "path": "sum.py", "content": program} if kind(body) == "action" or wants_file(body) else {"command": "none"})
        run = lambda *more: self.cli("queue", "run", *self.options("--effort", "2", "--hours", "0.1", *more))[0]
        self.cli("queue", "add", "c/TASK.md")
        self.assertEqual(run(), 0, self.out)
        self.assertIn("the rules of the task were not tried", self.rows()[0]["result"])
        self.assertEqual(self.cli("queue", "rework", "1")[0], 0, self.out)
        self.assertEqual(self.rows()[0]["status"], "waiting")
        self.assertEqual(run("--ctx", "16384"), 0, self.out)
        self.assertNotIn("the rules of the task were not tried", self.rows()[0]["result"])
        self.assertEqual(len([r for r in self.journal("rules_tried", self.root / "c")]), 1)

    @proves("P713")
    def test_a_task_that_could_not_run_is_tried_again(self):
        self.put("b/TASK.md", "# G\n## Steps\n- write out.txt\n  check: `grep -q ok out.txt`\n")
        self.cli("queue", "add", "b/TASK.md")
        (self.root / "b/TASK.md").rename(self.root / "away")
        self.model(lambda n, body: WRITE)
        self.assertEqual(self.cli("queue", "run", *self.options())[0], 1, self.out)
        self.assertEqual(self.cli("queue", "rework", "1", "more colour")[0], 3, self.out)           # there is nothing to repair
        (self.root / "away").rename(self.root / "b/TASK.md")
        self.assertEqual(self.cli("queue", "rework", "1")[0], 0, self.out)
        self.assertEqual(self.cli("queue", "run", *self.options())[0], 0, self.out)

    @proves("P58")
    def test_a_goal_that_is_called_like_its_folder(self):
        """`queue add` makes the folder; at its turn the goal was taken for the name of it. And a file of that name is not its TASK.md."""
        self.model(lambda n, body: WRITE)
        elsewhere = self.base / "elsewhere"
        elsewhere.mkdir()
        (elsewhere / "tetris").write_text("write a poem")
        for goal, where in ("snake", self.root), ("tetris", elsewhere):
            self.assertEqual(self.cli("queue", "add", goal, "--dir", goal, "--check", "grep -q ok out.txt")[0], 0, self.out)
            self.assertEqual(self.cli("queue", "run", *self.options("--quiet"), cwd=where)[0], 0, self.out)
            self.assertEqual(self.rows()[-1]["result"], "done, every check passed")
            self.assertEqual(json.loads((self.root / goal / ".untildone/state.json").read_text())["goal"], goal)
        self.assertEqual(self.cli("queue", "rework", "2", "in red", cwd=elsewhere)[0], 0, self.out)

    @proves("P252")
    def test_a_task_file_that_is_gone_is_no_goal(self):
        self.put("my shop/TASK.md", "# Shop\n## Steps\n- write out.txt\n  check: `grep -q ok out.txt`\n")
        self.assertEqual(self.cli("queue", "add", "my shop/TASK.md")[0], 0, self.out)
        (self.root / "my shop/TASK.md").unlink()
        self.model(lambda n, body: WRITE)
        self.assertEqual(self.cli("queue", "run", *self.options("--effort", "2"))[0], 1, self.out)
        self.assertEqual(([(r["status"], r["errors"]) for r in self.rows()], self.requests), ([("failed", 3)], []))
        self.assertIn("my shop/TASK.md does not exist", self.out)
        for goal in "my shop/TODO.md", self.root / "no shop/TASK.md":
            self.assertEqual(self.cli("queue", "add", goal)[0], 3, self.out)
        self.assertEqual(self.cli("queue", "add", "Read a.txt and write notes/b.md")[0], 0, self.out)

    @proves("P59")
    def test_the_folder_of_the_line_is_deleted_while_it_runs(self):
        def script(n, body):
            if n == 0:
                shutil.rmtree(self.base / "line")
            return WRITE
        self.model(script)
        for name in "one", "two":
            self.cli("queue", "add", "make out.txt", "--check", "grep -q ok out.txt", "--dir", name)
        self.assertEqual((self.cli("queue", "run", *self.options())[0], [r["status"] for r in self.rows()]), (0, ["finished"] * 2), self.out)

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
        copy = re.search(r"kept: (\.untildone/set-aside/\S+)\)", self.out).group(1)                                    # named so that a person finds it
        self.assertRegex(copy, r"/(changed|protected)-\d{4}-\d\d-\d\d-\d\d\.\d\d\.\d\d\.\d{3}(-\d+)?/TASK\.md$")
        self.assertIn("b.txt", self.text(copy))
        self.assertIn([copy], [row["kept_in"] for row in self.journal("protected_restored")])
        self.assertIn("b.txt", "".join(p.read_text() for p in (self.root / ".untildone/set-aside").rglob("TASK.md")))

    @proves("P500")
    def test_a_task_of_a_killed_runner_is_not_shown_as_running(self):
        self.cli("queue", "add", "make out.txt", "--dir", "one")
        rows = self.rows()                                                                             # as a runner leaves it
        rows[0].update(status="running", begun=True)                                                   # when the machine goes off
        (self.base / "line/queue.json").write_text(json.dumps(rows))
        self.assertRegex(self.cli("queue")[1], r"\[ \] 1\. .*stopped before its end; `untildone queue run` goes on")
        self.assertEqual(self.rows()[0]["status"], "running")                                          # looking changes nothing

    @proves("P501")
    def test_removing_the_task_that_runs_says_that_it_goes_on(self):
        self.model(lambda n, body: ("hang",))
        self.cli("queue", "add", "make out.txt", "--dir", "one")
        proc = self.start("queue", "run", *self.options("--quiet", "--first-token-seconds", "60"))
        self.wait_for(lambda: self.requests)
        self.assertIn("[>] 1.", self.cli("queue")[1])
        code, out = self.cli("queue", "remove", "1")
        self.assertEqual(code, 0, out)
        self.assertRegex(out, r"is out of the line, but it is being worked on and that goes on.*untildone queue stop")
        self.assertNotIn("as it was", out)
        self.assertEqual(self.cli("queue", "stop")[0], 0)
        self.ended(proc, 30)


if __name__ == "__main__":
    unittest.main()
