"""Several commands one after the other, as a person types them on one day: what one of them was told holds in the next, and no two of them
contradict each other."""
import json
import signal
import unittest

from harness import WRITE, Case, head, proves, step_of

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


if __name__ == "__main__":
    unittest.main()
