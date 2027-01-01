"""Several commands one after the other, as a person types them on one day: what one of them was told holds in the next, and no two of them
contradict each other."""
import json
import os
import signal
import threading
import time
import unittest

from harness import WRITE, Case, alive, aside_from, head, kind, proves, step_of

OK, GOOD = "grep -q ok out.txt", "grep -q good out.txt"
TWO = {**WRITE, "path": "two.txt"}
WORDS = "out.txt must also have the word moon"


class Journey(Case):
    def one_try(self, *extra):
        return self.options("--effort", "2", "--rework", "0", *extra)

    def stopped(self, *words):
        """This command, stopped with Ctrl-C while the model has not answered yet."""
        self.model(lambda n, body: ("hang",))
        proc = self.start(*words, *self.options("--first-token-seconds", "60", "--hours", "0.1"))
        self.wait_for(lambda: self.requests)
        proc.send_signal(signal.SIGINT)
        self.assertEqual(self.ended(proc, 30), 130)


class WordsStay(Journey):
    """`rework`, and then another step in TASK.md."""

    def added(self, script, *extra):
        """The person writes one more step into TASK.md, and starts it."""
        self.steps(f"write out.txt | {OK}\nwrite two.txt | test -s two.txt")
        return self.run_task(script, "--effort", "2", "--rework", "0", *extra, task="TASK.md")

    def finished(self):
        self.steps(f"write out.txt | {OK}")
        self.assertEqual(self.run_task(lambda n, body: WRITE, task="TASK.md"), 0, self.out)

    @proves("P907")
    def test_words_that_nobody_worked_on_yet_are_not_forgotten(self):
        """SUCCESS, and nobody had looked at what the person said."""
        self.finished()
        self.stopped("rework", WORDS)
        self.steps(f"write out.txt | {OK}\nwrite two.txt | test -s two.txt")
        self.assertIn(WORDS, self.cli("run", "TASK.md", "--dry-run")[1])
        code = self.added(lambda n, body: TWO)
        self.assertNotIn("SUCCESS", self.out)
        self.assertIn(code, (4, 5), self.out)
        self.assertEqual([s["text"] for s in self.state()["steps"]], ["write out.txt", "write two.txt", WORDS])
        self.assertIn("moon", json.dumps(self.requests))
        self.steps(f"write out.txt | {OK}")
        self.assertIn(WORDS, self.cli("run", "TASK.md", "--dry-run")[1])                            # it was given up, and stays
        self.env["UNTILDONE_WITHOUT"] = "words-stay"
        self.assertNotIn(WORDS, self.cli("run", "TASK.md", "--dry-run")[1])

    @proves("P907")
    def test_words_about_a_step_that_is_not_done_stay_with_it(self):
        self.steps(f"write out.txt | {OK}")
        self.stopped("run", "TASK.md")
        self.stopped("rework", WORDS)
        self.added(lambda n, body: TWO if step_of(body) == 2 else {**WRITE, "content": "no\n"})
        self.assertTrue([1 for r in self.requests if step_of(r) == 1 and WORDS in head(r)], self.out)

    @proves("P907")
    def test_the_check_that_a_person_gave_later_is_not_forgotten(self):
        self.finished()
        self.model(lambda n, body: {**WRITE, "content": "ok good\n"})
        self.assertEqual(self.cli("rework", "--step", "1", "--check", GOOD, *self.one_try())[0], 0, self.out)
        self.put("out.txt", "ok\n")                                                                 # by hand, and wrong
        self.assertEqual(self.added(lambda n, body: TWO), 5, self.out)
        self.assertEqual([s["check"] for s in self.state()["steps"]], [GOOD, "test -s two.txt"])
        self.assertEqual(self.added(lambda n, body: TWO), 5, self.out)                              # the same file again is the same task
        self.assertEqual(len(list(self.root.glob(".untildone/previous-*"))), 1)

    @proves("P907", "P371")
    def test_words_do_not_go_into_another_task(self):
        self.finished()
        self.stopped("rework", WORDS)
        self.steps("write two.txt | test -s two.txt")                                               # no step of before is in it
        self.assertEqual(self.run_task(lambda n, body: TWO, task="TASK.md"), 0, self.out)
        self.assertEqual(len(self.state()["steps"]), 1)
        self.finished()
        self.stopped("rework", WORDS)
        self.assertEqual(self.added(lambda n, body: TWO, "--fresh"), 0, self.out)
        self.assertEqual(len(self.state()["steps"]), 2)


class Drafted(Journey):
    DRAFT = "<!-- untildone draft: the model thought up these checks. -->"

    def draft(self, line):
        self.put("TASK.md", f"# G\n\n{line}\n\n## Steps\n- write out.txt\n  check: `{OK}`\n")

    @proves("P711")
    def test_the_command_that_the_report_names_accepts_the_checks_of_a_draft(self):
        """"Take that line out of TASK.md, then: untildone run". It was taken out, and the report said that it was still there, each time."""
        self.draft(self.DRAFT)
        self.assertEqual(self.run_task(lambda n, body: WRITE, task="TASK.md"), 4, self.out)
        self.assertRegex(self.out, r"take that line out of TASK\.md, then: untildone run\n")
        self.assertEqual(self.run_task(lambda n, body: WRITE, task=None), 4, self.out)              # it is still there
        self.draft("")
        self.assertEqual(self.run_task(lambda n, body: WRITE, task=None), 0, self.out)

    @proves("P711")
    def test_a_line_that_a_command_of_the_model_takes_out_says_nothing(self):
        self.draft(self.DRAFT)
        out = {"thought": "", "tool": "run", "command": "sed -i.bak /draft:/d TASK.md; rm -f TASK.md.bak; echo ok > out.txt"}
        self.asks_first()
        self.assertEqual(self.run_task(lambda n, body: out if kind(body) == "action" else WRITE, task="TASK.md"), 4, self.out)
        self.assertEqual(self.run_task(lambda n, body: WRITE, task=None), 4, self.out)


class OneFolder(Journey):
    """Two tasks of the line in the same folder: each has its own record, and only one of them is there."""

    def line(self, *tasks):
        for name, text in tasks:
            self.put(f"p/{name}.md", f"# {name}\n## Steps\n" + "".join(f"- write {path}\n  check: `{check}`\n" for path, check in text))
            self.assertEqual(self.cli("queue", "add", f"p/{name}.md")[0], 0, self.out)

    def rows(self):
        return json.loads((self.base / "line/queue.json").read_text())

    def run_line(self):
        return self.cli("queue", "run", *self.one_try("--quiet"))[0]

    @proves("P712")
    def test_a_later_task_does_not_hide_that_the_one_before_failed(self):
        """Exit code 0, and "some checks do not pass" above it."""
        self.model(lambda n, body: WRITE)
        self.line(("one", [("out.txt", GOOD)]), ("two", [("out.txt", OK)]))
        self.assertEqual(self.run_line(), 1, self.out)
        self.assertEqual([r["result"] for r in self.rows()], ["finished, some checks do not pass", "done, every check passed"])
        self.assertEqual(self.run_line(), 1, self.out)
        self.model(lambda n, body: {**WRITE, "content": "ok good\n"})
        self.assertEqual(self.cli("run", "p/one.md", "--dir", "p", *self.one_try())[0], 0, self.out)          # repaired by hand, outside of the line
        self.assertEqual(self.run_line(), 0, self.out)

    @proves("P713")
    def test_a_task_that_comes_back_does_not_undo_the_one_that_has_begun(self):
        """The second was stopped after its first step. The first went before it, put its record away, and it began again."""
        def script(n, body):
            if "write a1.txt" not in head(body):
                return WRITE
            return ("hang",) if step_of(body) == 2 else {**WRITE, "path": "a1.txt"}
        self.model(script)
        self.line(("one", [("out.txt", GOOD)]), ("two", [("a1.txt", "test -s a1.txt"), ("a2.txt", "test -s a2.txt")]))
        runner = self.start("queue", "run", *self.one_try("--quiet", "--first-token-seconds", "60", "--hours", "0.1"))
        self.wait_for(lambda: any(step_of(r) == 2 for r in self.requests), 40)
        self.assertEqual(self.cli("queue", "stop")[0], 0, self.out)
        self.ended(runner, 20)
        created = self.state(self.root / "p")["created"]
        self.assertEqual(self.cli("queue", "rework", "1")[0], 0, self.out)
        self.assertEqual([r["id"] for r in json.loads(self.cli("queue", "--json")[1])], [2, 1])
        self.model(lambda n, body: {**WRITE, "path": "a2.txt"} if "write a1.txt" in head(body) else WRITE)
        self.assertEqual(self.run_line(), 1, self.out)
        rows = {r["id"]: r for r in self.rows()}
        self.assertEqual((rows[2]["record"], rows[2]["result"]), (created, "done, every check passed"))
        self.assertEqual(rows[1]["result"], "finished, some checks do not pass")


class TriesOfTheLine(Journey):
    """`queue rework`, and a runner that was told --attempts."""

    def used_up(self):
        self.steps(f"write out.txt | {GOOD}")
        self.cli("queue", "add", "TASK.md")
        self.model(lambda n, body: WRITE)
        self.assertEqual(self.cli("queue", "run", *self.options("--quiet", "--attempts", "1"))[0], 1, self.out)
        self.assertEqual(json.loads(self.cli("queue", "--json")[1])[0]["status"], "failed", self.out)

    def again(self, *words):
        self.assertEqual(self.cli("queue", "rework", "1", *words)[0], 0, self.out)
        self.model(lambda n, body: {**WRITE, "content": "ok good\n"})
        self.assertEqual(self.cli("queue", "run", *self.options("--quiet", "--attempts", "1"))[0], 0, self.out)
        self.assertEqual(json.loads(self.cli("queue", "--json")[1])[0]["result"], "done, every check passed")

    @proves("P713")
    def test_what_is_put_back_in_line_has_its_attempts_again(self):
        """Those of before had used them up: three runs ended at once, no model was asked, and the task had "failed" again."""
        self.used_up()
        self.again("it must also say good")
        self.assertIn("it must also say good", json.dumps(self.requests))

    @proves("P713")
    def test_also_without_words(self):
        self.used_up()
        self.again()

    @proves("P161")
    def test_a_rework_that_was_stopped_still_has_them(self):
        self.steps(f"write out.txt | {GOOD}")
        self.assertEqual(self.run_task(lambda n, body: WRITE, "--attempts", "1", task="TASK.md"), 2, self.out)
        self.model(lambda n, body: ("hang",))
        proc = self.start("rework", "say good", *self.options("--attempts", "1", "--first-token-seconds", "60", "--hours", "0.1"))
        self.wait_for(lambda: self.requests)
        proc.send_signal(signal.SIGINT)
        self.assertEqual(self.ended(proc, 30), 130)
        self.assertEqual(self.run_task(lambda n, body: {**WRITE, "content": "ok good\n"}, "--attempts", "2", task=None), 0, self.out)


class EndOfAShare(Journey):
    @proves("P58")
    @aside_from("to-the-end", "own-proof")
    def test_a_task_that_is_finished_when_its_share_is_over_is_looked_at_in_the_next(self):
        """A right program was UNPROVEN for good, "there was not enough time to try the finished program", with the whole night left."""
        self.put("in.txt", "1\n2\n")
        self.put("right.txt", "3\n")
        self.steps("write sum.py that adds up the numbers in a file | python3 sum.py in.txt | diff - right.txt")

        def script(n, body):
            time.sleep(5)                                                                           # the look needs 90 s, and the share has 93
            return {**WRITE, "path": "sum.py", "content": "import sys\nprint(sum(map(int, open(sys.argv[1]))))\n"}
        self.model(script)
        self.cli("queue", "add", "TASK.md")
        code, out = self.cli("queue", "run", "--url", self.models[-1].url, "--slice", str(93 / 3600), "--first-token-seconds", "60", "--turn-seconds", "60")
        row = json.loads(self.cli("queue", "--json")[1])[0]
        self.assertIn("not enough time to try the finished program", out)
        self.assertEqual((code, row["result"], row["rounds"]), (0, "done, every check passed", 1), out)


class ByHand(Journey):
    """A task of the line that is over, and then `rework` in its folder."""

    def over(self, check, result):
        self.steps(f"write out.txt | {check}")
        self.cli("queue", "add", "TASK.md")
        self.model(lambda n, body: WRITE)
        self.cli("queue", "run", *self.one_try("--quiet"))
        self.assertIn(result, self.cli("queue")[1])

    @proves("P672")
    def test_the_line_says_what_was_repaired(self):
        """The report said SUCCESS and the line "some checks do not pass"; `queue rework 1` then said that nothing had failed."""
        self.over(GOOD, "[~] 1.")
        self.model(lambda n, body: {**WRITE, "content": "ok good\n"})
        self.assertEqual(self.cli("rework", *self.one_try())[0], 0, self.out)
        self.assertRegex(self.cli("queue")[1], r"\[x\] 1\. .*done, every check passed")
        self.assertEqual(json.loads(self.cli("queue", "--json")[1])[0]["result"], "done, every check passed")
        self.assertEqual(self.cli("queue", "run", *self.one_try())[0], 0, self.out)
        self.assertIn("[x] 1.", self.out)

    @proves("P672", "P712")
    def test_the_line_does_not_call_done_what_fails_now(self):
        self.over(OK, "[x] 1.")
        self.assertEqual(self.cli("rework", "it must say good", "--check", GOOD, *self.one_try())[0], 5, self.out)
        self.assertRegex(self.cli("queue")[1], r"\[~\] 1\. .*some checks do not pass")
        self.assertEqual(self.cli("queue", "run", *self.one_try())[0], 1, self.out)

    @proves("P672")
    def test_the_report_of_a_later_task_from_the_same_file_is_not_that_of_the_first(self):
        self.over(OK, "[x] 1.")
        self.steps(f"write out.txt | {GOOD}")
        self.cli("queue", "add", "TASK.md")
        self.assertEqual(self.cli("queue", "run", *self.one_try())[0], 1, self.out)
        self.assertRegex(self.cli("queue")[1], r"\[x\] 1\. [^\n]*\n  \[~\] 2\. ")


class Orphan(Journey):
    def test_a_task_whose_run_goes_on_is_not_said_to_be_at_rest(self):
        """Its queue was killed. `queue remove` said that the folder is as it was, `queue stop` that nothing runs, and the model worked on."""
        go = threading.Event()
        self.addCleanup(go.set)
        self.model(lambda n, body: go.wait(60) and WRITE)
        self.steps(f"write out.txt | {OK}")
        self.cli("queue", "add", "TASK.md")
        runner = self.start("queue", "run", *self.options("--quiet", "--first-token-seconds", "60", "--hours", "0.1"))
        self.wait_for(lambda: self.requests)
        runner.kill()
        runner.wait()
        pid = int((self.root / ".untildone/lock").read_text())
        self.assertEqual(self.cli("queue", "remove", "1")[0], 0, self.out)
        self.assertNotIn("is as it was", self.out)
        self.assertTrue(alive(pid))
        self.assertIn(f"kill -INT {pid}", self.out)
        os.kill(pid, signal.SIGINT)                                                                 # what it says
        self.wait_for(lambda: not alive(pid), 20, "the run did not end")


if __name__ == "__main__":
    unittest.main()
