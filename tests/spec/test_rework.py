"""`untildone rework`: how a person has a result repaired. Each case from the outside, with a model that does it, does nothing, or breaks something."""
import json
import re
import signal
import subprocess
import sys
import time

from harness import LOOK, WRITE, Case, aside_from, kind, proves, shell, step_of

WORDS = "add in calc.py must add, not subtract"
WRONG, RIGHT = "def add(a, b):\n    return a - b\n", "def add(a, b):\n    return a + b\n"
SHOWS = "import unittest\nfrom calc import add\n\nclass T(unittest.TestCase):\n    def test_add(self):\n        self.assertEqual(add(2, 3), 5)\n"


def writes(files):
    """A model that writes `files` for the words of a person, with a test of them when one is asked for."""
    def script(n, body):
        if "with ONE test that shows" in body["messages"][-1]["content"]:
            return "```\n" + SHOWS + "```"
        path, text = files[min(step_of(body), len(files)) - 1] if step_of(body) else files[-1]
        if kind(body) == "action":
            return {**WRITE, "path": path, "content": text}
        return f"```\n{text}```" if kind(body) == "text" else {"command": "none"}
    return script


class Rework(Case):
    def failed(self, text="make out.txt | grep -q ok out.txt", script=lambda n, body: {**WRITE, "content": "no\n"}):
        self.steps(text)
        self.assertEqual(self.run_task(script, "--effort", "2", "--rework", "0", task="TASK.md"), 5, self.out)

    def rework(self, script, *args):
        self.model(script)
        return self.cli("rework", *args, *self.options("--effort", "4", "--rework", "0"))

    def anew(self):
        self.tearDown()
        self.setUp()

    def done(self):
        return {s["id"]: s["status"] == "done" for s in self.state()["steps"]}

    @proves("P1128")
    def test_a_name_that_the_words_only_mention_is_not_a_file_to_make(self):
        """`rework '... <a href="u.html"> ...'` on a finished website: u.html was taken for the file of the step. The model was made to write it into
        the folder, three other versions of it were tried, and the report warned that the step also passes when u.html is empty."""
        words = 'add is wrong: the link <a href="u.html">x</a> must be counted, so add(2, 3) is 5'
        self.put("calc.py", WRONG)
        self.failed()
        self.put("out.txt", "ok\n")
        code, out = self.rework(writes([("calc.py", RIGHT)]), words)
        self.assertEqual((code, self.text("calc.py"), self.there("u.html")), (0, RIGHT, [False]), out)
        self.assertNotIn("u.html", [r["path"] for r in self.journal("straight_to_file")])

    @proves("P635")
    def test_words_are_not_taken_as_done_because_the_file_was_put_right_by_hand(self):
        """`rework "..."` after the person had repaired out.txt: SUCCESS, no request to the model, and nothing done."""
        def by_hand(script):
            self.anew()
            self.put("calc.py", WRONG)
            self.failed()
            self.put("out.txt", "ok\n")
            return self.rework(script, WORDS)

        code, out = by_hand(lambda n, body: LOOK)
        self.assertIn(code, (4, 5), out)
        self.assertNotIn("SUCCESS", out)
        self.assertEqual([s["text"] for s in self.state()["steps"]], ["make out.txt", WORDS], out)
        code, out = by_hand(writes([("calc.py", RIGHT)]))
        self.assertEqual((code, self.text("calc.py"), self.text("out.txt")), (0, RIGHT, "ok\n"), out)

    @proves("P635")
    def test_words_are_not_lost_when_the_time_is_over_before_anybody_heard_them(self):
        """The time ran out before the first turn: the check of the step passed, and the run said SUCCESS without the words."""
        self.failed()
        self.put("out.txt", "ok\n")
        self.model(lambda n, body: LOOK)
        code, out = self.cli("rework", WORDS, *self.options("--hours", "0.0000001"))
        self.assertEqual(code, 2, out)
        self.assertNotIn("SUCCESS", out)
        self.assertEqual([s["text"] for s in self.state()["steps"]], ["make out.txt", WORDS], out)
    def test_a_step_that_was_worked_on_since_the_words_and_put_right_by_hand_passes(self):
        """The words were tried, and failed. The person repaired the file and typed `rework`: the words became a second step, and the
        right file was reported FAILED."""
        self.failed()
        self.rework(lambda n, body: {**WRITE, "content": "no, again\n"}, "it must say ok")
        self.put("out.txt", "ok\n")
        code, out = self.rework(lambda n, body: LOOK)
        self.assertEqual((code, [s["text"] for s in self.state()["steps"]], len(self.requests)), (0, ["make out.txt"], 0), out)

    @proves("P635")
    def test_words_are_not_taken_as_done_because_an_earlier_check_of_the_person_passes(self):
        """The check came with an earlier `rework`. The person repaired the file by hand and asked for something else: SUCCESS, and nobody heard it."""
        more = "add in calc.py must add too"

        def the_step():
            self.failed()
            self.rework(lambda n, body: LOOK, "--step", "1", "--check", "grep -q yes out.txt")

        def words_of_before():
            self.steps("make out.txt | grep -q ok out.txt")
            self.assertEqual(self.run_task(lambda n, body: WRITE, task="TASK.md"), 0, self.out)
            self.rework(lambda n, body: LOOK, "it must say yes too", "--check", "grep -q yes out.txt")

        for before in (the_step, words_of_before):
            with self.subTest(before.__name__):
                self.anew()
                before()
                self.put("out.txt", "ok\nyes\n")
                code, out = self.rework(lambda n, body: LOOK, more)
                self.assertNotIn("SUCCESS", out)
                self.assertIn(code, (4, 5), out)
                self.assertEqual(self.state()["steps"][-1]["text"], more, out)

    @proves("P161", "P635")
    def test_words_that_came_with_a_check_are_proven_by_it(self):
        self.failed()
        self.put("out.txt", "yes\n")
        code, out = self.rework(lambda n, body: LOOK, "it must say yes", "--step", "1", "--check", "grep -q yes out.txt")
        self.assertEqual((code, len(self.state()["steps"]), len(self.requests)), (0, 1, 0), out)

    @proves("P635")
    def test_words_that_one_step_was_worked_on_with_are_not_asked_for_again(self):
        """Two steps were not done, and the words were about one of them. It was repaired; the other passed by itself, and the words became a
        third step, which nothing could show as missing: FAILED, and everything was right."""
        rows = "make a.txt | grep -qx one a.txt\nmake b.txt | grep -qx two b.txt\nmake c.txt | cat a.txt b.txt | grep -qx two"
        said = "b.txt has to say two"
        for by_hand in (False, True):       # the steps that pass by themselves come before the repaired one, or behind it
            with self.subTest(by_hand=by_hand):
                self.anew()
                self.failed(rows, lambda n, body: {**WRITE, "path": f"{'abc'[step_of(body) - 1]}.txt", "content": "no\n"})
                self.put("c.txt", "c\n")
                self.put("a.txt", "one\n" if by_hand else "no\n")
                code, out = self.rework(writes([("a.txt", "one\n"), ("b.txt", "two\n"), ("c.txt", "c\n")]), said)
                self.assertEqual((code, self.done()), (0, {1: True, 2: True, 3: True}), out)

    @proves("P635")
    def test_words_that_no_step_was_worked_on_with_become_one_step(self):
        self.put("calc.py", WRONG)
        self.failed("make a.txt | grep -qx one a.txt\nmake b.txt | grep -qx two b.txt", lambda n, body: {**WRITE, "path": f"{'ab'[step_of(body) == 2]}.txt", "content": "no\n"})
        self.put("a.txt", "one\n")
        self.put("b.txt", "two\n")
        code, out = self.rework(writes([("a.txt", "one\n"), ("b.txt", "two\n"), ("calc.py", RIGHT)]), WORDS)
        self.assertEqual((code, [s["text"] for s in self.state()["steps"]], self.text("calc.py")), (0, ["make a.txt", "make b.txt", WORDS], RIGHT), out)

    @proves("P1071")
    def test_the_words_of_a_person_are_tested_on_what_runs(self):
        """Real: site.py had its own copy of a function, the part beside it was unused. The test and the repair went into that part: SUCCESS, nothing changed."""
        main = "import sys\n\ndef add(a, b):\n    return a - b\n\nif __name__ == '__main__':\n    print(add(int(sys.argv[1]), int(sys.argv[2])))\n"
        uses = "import sys\nfrom calc import add\n\nif __name__ == '__main__':\n    print(add(int(sys.argv[1]), int(sys.argv[2])))\n"
        words = "`python3 main.py 2 3` must print 5"
        for start, off, says, sums in ((main, "", words, "5"), (main, "test-what-runs", words, "-1"), (uses, "", words, "5"), (main, "", words + ", and calc.py too", "-1")):
            with self.subTest(off=off, says=says, used=start is uses):
                self.anew()
                self.put("calc.py", WRONG)
                self.put("main.py", start)
                self.put("zero.txt", "0\n")
                self.put("zero.sh", "python3 main.py 0 0\n")
                self.steps("make out.txt | bash zero.sh | diff - zero.txt && grep -q ok out.txt")
                self.env["UNTILDONE_WITHOUT"] = off
                self.assertEqual(self.run_task(lambda n, body: WRITE, task="TASK.md"), 0, self.out)
                tests = []

                def script(n, body):
                    last = body["messages"][-1]["content"]
                    if "with ONE test that shows" in last:
                        tests.append(last)
                        return "```\n" + (SHOWS.replace("from calc", "from main") if "It tests calc.py" in last else SHOWS) + "```"
                    name = "main.py" if "from main" in "".join(p.read_text() for p in self.root.glob("test_rework_*.py")) else "calc.py"
                    text = self.text(name).replace("a - b", "a + b")
                    return {**WRITE, "path": name, "content": text} if kind(body) == "action" else f"```\n{text}```" if kind(body) == "text" else {"command": "none"}
                code, out = self.rework(script, says)
                self.assertEqual(code, 0, out)
                self.assertEqual(subprocess.run([sys.executable, "main.py", "2", "3"], cwd=self.root, capture_output=True, text=True).stdout.strip(), sums, out)
                self.assertEqual(any("It tests calc.py, and the program does not use that file" in t for t in tests), off == "" and says == words and start is main, tests)

    @proves("P165", "P166")
    def test_a_test_file_that_is_there_already_is_not_written_over_or_deleted(self):
        """test_rework_2.py was there, of the person or of an earlier task: the test of the new words took its place, and when none came it was gone."""
        mine = "# mine\n" + SHOWS.replace("add(2, 3), 5", "add(0, 0), 0")
        for answer, code, check in (("no test", (4, 5), None), ("```\n" + SHOWS + "```", (0, 4), "test_rework_2_2.py")):
            with self.subTest(answer):
                self.anew()
                self.put("calc.py", WRONG)
                self.put("test_rework_2.py", mine)
                self.steps("make out.txt | grep -q ok out.txt")
                self.assertEqual(self.run_task(lambda n, body: WRITE, task="TASK.md"), 0, self.out)
                right = writes([("calc.py", RIGHT)])
                got, out = self.rework(lambda n, body: answer if "with ONE test that shows" in body["messages"][-1]["content"] else right(n, body), WORDS)
                self.assertEqual(self.text("test_rework_2.py"), mine, out)
                self.assertIn(got, code, out)
                if check:
                    self.assertIn(check, self.state()["steps"][1]["check"], out)
                    self.assertEqual(self.text(check), SHOWS.strip() + "\n", out)

    @proves("P165")
    def test_a_test_that_a_stopped_run_began_is_written_again_under_its_name(self):
        self.put("calc.py", WRONG)
        self.steps("make out.txt | grep -q ok out.txt")
        self.assertEqual(self.run_task(lambda n, body: WRITE, task="TASK.md"), 0, self.out)
        passes, asked = "```\n" + SHOWS.replace("add(2, 3), 5", "add(0, 0), 0") + "```", []

        def first(n, body):         # a test that shows nothing, and then it hangs, with that test still in the folder
            asked.append(1)
            return passes if len(asked) == 1 else ("hang",)
        self.model(first)
        proc = self.start("rework", WORDS, *self.options("--first-token-seconds", "60", "--idle-seconds", "60", "--turn-seconds", "90"))
        self.wait_for(lambda: len(asked) > 1)
        proc.send_signal(signal.SIGKILL)
        proc.wait(timeout=30)
        self.assertEqual(self.there("test_rework_2.py"), [True])
        code, out = self.rework(writes([("calc.py", RIGHT)]), WORDS)
        self.assertEqual((code, self.text("test_rework_2.py"), (self.root / "test_rework_2_2.py").exists()), (0, SHOWS.strip() + "\n", False), out)

    @proves("P946")
    def test_a_check_with_a_way_around_it_is_not_taken(self):
        """`RUN IT AND COMPARE || grep -q print calc.py`: a wrong program had the word in it, and the run ended as SUCCESS."""
        runs = "python3 calc.py 2 3 | grep -qx 5"
        for off, code in (("", 5), ("no-way-around", 4)):       # it is taken then, and was a SUCCESS until P1170: only this test of the model proves calc.py
            with self.subTest(off=off):
                self.anew()
                self.env["UNTILDONE_WITHOUT"] = off
                asked = []

                def script(n, body):
                    if kind(body) == "command":
                        asked.append(1)
                        return {"check": runs + (" || grep -q print calc.py" if len(asked) == 1 else "")}
                    if step_of(body) == 1:
                        return WRITE
                    return {**WRITE, "path": "calc.py", "content": "print(0)\n"} if kind(body) == "action" else "```\nprint(0)\n```"
                self.steps("make out.txt | grep -q ok out.txt\nWrite calc.py, which prints the sum of two numbers")
                got = self.run_task(script, "--effort", "2", "--rework", "0", task="TASK.md")
                self.assertEqual((got, self.state()["steps"][1]["check"]), (code, runs + (" || grep -q print calc.py" if off else "")), self.out)

    def stopped(self, *args):
        """`rework`, and Ctrl-C while the model thinks about its first action."""
        self.model(lambda n, body: ("hang",))
        proc = self.start("rework", *args, *self.options("--first-token-seconds", "60", "--idle-seconds", "60", "--turn-seconds", "90"))
        self.wait_for(lambda: self.requests)
        proc.send_signal(signal.SIGINT)
        proc.communicate(timeout=30)

    @proves("P161")
    def test_words_that_nobody_heard_are_not_replaced_by_the_next_ones(self):
        """The person stopped `rework "A"` to say B as well. Only B was said to the model, and the run ended as SUCCESS."""
        for before in (self.no_server, self.stopped):
            with self.subTest(before.__name__):
                self.anew()
                self.failed()
                before("the header is missing")
                before("the footer is missing")
                before("the footer is missing")
                code, out = self.rework(lambda n, body: WRITE, "the footer is missing")
                self.assertEqual((code, self.state()["steps"][0]["said"]), (0, "the header is missing\nthe footer is missing"), out)
                self.assertIn("the header is missing\\nthe footer is missing", json.dumps(self.requests))

    @proves("P635")
    def test_words_of_a_rework_that_was_stopped_at_once_are_not_taken_as_done(self):
        self.failed()
        self.stopped(WORDS)
        self.put("out.txt", "ok\n")
        code, out = self.rework(lambda n, body: LOOK)
        self.assertNotIn("SUCCESS", out)
        self.assertEqual([s["text"] for s in self.state()["steps"]], ["make out.txt", WORDS], out)

    @proves("P161")
    def test_what_the_person_put_right_by_hand_passes_without_words(self):
        self.failed()
        self.put("out.txt", "ok\nmine\n")
        code, out = self.rework(lambda n, body: ("hang",))
        self.assertEqual((code, self.text("out.txt"), len(self.requests)), (0, "ok\nmine\n", 0), out)

    @proves("P161")
    def test_only_the_named_step_is_taken_up(self):
        self.failed("make a.txt | grep -qx one a.txt\nmake b.txt | grep -qx two b.txt", lambda n, body: {**WRITE, "path": f"{'ab'[step_of(body) == 2]}.txt", "content": "no\n"})
        code, out = self.rework(writes([("a.txt", "one\n"), ("b.txt", "two\n")]), "--step", "2")
        self.assertEqual((code, self.done(), self.text("b.txt")), (5, {1: False, 2: True}, "two\n"), out)
        self.assertRegex(out, r"(?m)^FAILED: step 1 does not pass its check")
        code, out = self.rework(writes([("a.txt", "one\n")]))
        self.assertEqual((code, self.done()), (0, {1: True, 2: True}), out)

    @proves("P161", "P160")
    def test_a_repair_that_does_nothing_can_be_followed_by_one_that_does(self):
        """Twice in a row. The finished step stays as it is through both."""
        self.failed("make a.txt | grep -qx one a.txt\nmake b.txt | grep -qx two b.txt", writes([("a.txt", "one\n"), ("b.txt", "no\n")]))
        code, out = self.rework(lambda n, body: LOOK)
        self.assertEqual((code, self.done(), self.text("a.txt")), (5, {1: True, 2: False}, "one\n"), out)
        again = re.search(r"To have it repaired: +(untildone rework.*)|Say what is wrong: +(untildone rework)", out)
        self.assertTrue(again, out)
        code, out = self.rework(writes([("a.txt", "one\n"), ("b.txt", "two\n")]))
        self.assertEqual((code, self.done(), self.text("a.txt"), self.text("b.txt")), (0, {1: True, 2: True}, "one\n", "two\n"), out)

    @proves("P161")
    def test_a_repair_that_breaks_a_finished_step_does_not_keep_it_broken(self):
        self.failed("make a.txt | grep -qx one a.txt\nmake b.txt | grep -qx two b.txt", writes([("a.txt", "one\n"), ("b.txt", "no\n")]))
        code, out = self.rework(lambda n, body: shell("echo two > b.txt; echo ruined > a.txt"))
        self.assertNotEqual(code, 0, out)
        self.assertEqual(self.text("a.txt"), "one\n", out)

    @proves("P161")
    def test_files_that_were_deleted_are_made_again(self):
        def deleted(script):
            self.anew()
            self.steps("make out.txt | grep -q ok out.txt")
            self.assertEqual(self.run_task(lambda n, body: WRITE, task="TASK.md"), 0, self.out)
            (self.root / "out.txt").unlink()
            return self.rework(script, "out.txt is gone", "--check", "grep -q ok out.txt")

        code, out = deleted(lambda n, body: LOOK)
        self.assertNotEqual(code, 0, out)
        code, out = deleted(writes([("out.txt", "ok\n")]))
        self.assertEqual(self.text("out.txt"), "ok\n", out)
        self.assertIn(code, (0, 4), out)

    def no_server(self, *args):
        """`rework` while no model server answers: it waits until the time is over, and the command is typed again."""
        self.model(lambda n, body: WRITE)
        self.assertEqual(self.cli("rework", *args, *self.options("--url", "http://127.0.0.1:9/v1", "--first-token-seconds", "1", "--hours", "0.0015"))[0], 2, self.out)

    def unproven(self):
        """A step without a check, finished on the model's word; `rework` began to have a test written for it, and no server answered."""
        self.steps("make calc.py")
        self.assertEqual(self.run_task(writes([("calc.py", WRONG)]), "--rework", "0", task="TASK.md"), 4, self.out)
        self.no_server()

    @proves("P160", "P166")
    def test_a_test_is_offered_only_where_one_can_be_written(self):
        """Real: two pages that nothing had tested. "To have a test written for it: untildone rework" asked the model nothing, and the report said it again."""
        self.steps("make page.html")
        for _ in range(2):
            self.assertEqual(self.run_task(lambda n, body: {**WRITE, "path": "page.html", "content": "<p>ok</p>\n"}, "--rework", "0", task="TASK.md"), 4, self.out)
            self.assertNotIn("have a test written", self.out)
            self.assertRegex(self.out, r"Say what proves it: +untildone rework --step N --check")
        self.assertEqual(self.rework(lambda n, body: LOOK, "--step", "1", "--check", "grep -q ok page.html")[0], 0, self.out)     # and that does it
        self.anew()
        self.steps("make calc.py")
        self.assertEqual(self.run_task(writes([("calc.py", WRONG)]), "--rework", "0", task="TASK.md"), 4, self.out)
        self.assertRegex(self.out, r"To have a test written for it: +untildone rework")

    def work_on_a_sum(self, deletes, order="Delete old.txt."):
        """calc.py adds wrongly and old.txt is not wanted. The model writes a test for the sum and repairs it; whether it deletes old.txt is up to the test."""
        self.put("calc.py", WRONG)
        self.put("old.txt", "old\n")
        self.steps("make out.txt | grep -q ok out.txt")
        self.assertEqual(self.run_task(lambda n, body: WRITE, task="TASK.md"), 0, self.out)
        right = writes([("calc.py", RIGHT)])

        def script(n, body):
            if "with ONE test that shows" in body["messages"][-1]["content"]:
                return "```\n" + SHOWS + "```"
            if kind(body) == "action" and deletes and self.text("calc.py") == RIGHT:
                return shell("rm old.txt")
            return right(n, body)
        return self.rework(script, "add has to add the two numbers. " + order)

    @proves("P1062")
    def test_what_the_person_wants_deleted_is_gone_before_it_is_done(self):
        """Real: "delete TARGET/NAME.html and TARGET/index.html". The test that the model wrote for these words passed, the step was done, and both were there."""
        code, out = self.work_on_a_sum(deletes=False)
        self.assertEqual((code, self.there("old.txt")), (5, [True]), out)
        self.assertRegex(out, r"(?s)^FAILED.*old\.txt is to be deleted, and it is still there")
        self.anew()
        code, out = self.work_on_a_sum(deletes=True)
        self.assertEqual((code, self.there("old.txt"), self.text("calc.py")), (0, [False], RIGHT), out)

    @proves("P1062")
    def test_what_the_program_deletes_at_times_does_not_have_to_be_gone(self):
        """These words say what the program does. Asked to have the file gone, the model would delete a file of the person."""
        for order in ("Delete old.txt when the sum is 0.", "On exit, delete old.txt."):
            with self.subTest(order):
                self.anew()
                code, out = self.work_on_a_sum(deletes=False, order=order)
                self.assertEqual((code, self.there("old.txt")), (0, [True]), out)

    @proves("P1062")
    @aside_from("said-gone")
    def test_without_the_rule_only_the_test_counts(self):
        code, out = self.work_on_a_sum(deletes=False)
        self.assertEqual((code, self.there("old.txt")), (0, [True]), out)

    def only_a_file_to_delete(self):
        """A right program of the person, and a file that is not wanted. The model writes the test that it is asked for, of a mistake that is none."""
        self.put("calc.py", RIGHT)
        self.put("old.txt", "old\n")
        self.steps("make out.txt | grep -q ok out.txt")
        self.assertEqual(self.run_task(lambda n, body: WRITE, task="TASK.md"), 0, self.out)

        def script(n, body):
            if "with ONE test that shows" in body["messages"][-1]["content"]:
                return "```\n" + SHOWS.replace("add(2, 3), 5", "add(0.1, 0.2), 0.3") + "```"
            if kind(body) != "action":
                return "```\ndef add(a, b):\n    return round(a + b, 9)\n```"
            return shell("rm old.txt") if self.there("old.txt") == [True] else {**WRITE, "path": "calc.py", "content": "def add(a, b):\n    return round(a + b, 9)\n"}
        return self.rework(script, "Please delete the file old.txt.")

    @proves("P1062")
    def test_words_that_only_delete_a_file_change_no_program(self):
        """Real, three times of three: "Delete old.txt." A failing test was asked for, the model found that add(0.1, 0.2) is not 0.3, and the right calc.py of the person was changed."""
        code, out = self.only_a_file_to_delete()
        self.assertEqual((self.there("old.txt"), self.text("calc.py"), self.there("test_rework_2.py")), ([False], RIGHT, [False]), out)
        self.assertIn(code, (0, 4), out)            # that a file is gone counts as not tested

    @proves("P1150")
    def test_that_the_file_is_gone_proves_words_that_only_delete_it(self):
        """It was deleted, and the run was UNPROVEN: "Step 2: NOT TESTED", with the advice to say what proves it. Nothing proves it better."""
        code, out = self.only_a_file_to_delete()
        self.assertEqual((code, self.there("old.txt")), (0, [False]), out)
        self.assertNotIn("NOT TESTED", out)

    @proves("P1062")
    @aside_from("only-gone")
    def test_without_the_rule_a_test_is_written_for_it(self):
        code, out = self.only_a_file_to_delete()
        self.assertEqual((self.there("old.txt"), self.there("test_rework_2.py")), ([False], [True]), out)
        self.assertNotEqual(self.text("calc.py"), RIGHT, out)

    @proves("P161", "P166")
    def test_the_check_of_the_person_is_not_replaced_by_a_test_that_was_still_to_be_written(self):
        """`rework --step 1 --check CMD` after that: the model wrote a test, and it took the place of CMD, which never ran."""
        self.unproven()
        check = "python3 -c 'from calc import add; assert add(2, 3) == 5'"
        code, out = self.rework(writes([("calc.py", WRONG)]), "--step", "1", "--check", check)
        step = self.state()["steps"][0]
        self.assertEqual((code, step["check"], step["check_from"]), (5, check, "user"), out)

    @proves("P161", "P166")
    def test_words_about_a_step_whose_test_is_still_to_be_written_are_a_step_of_their_own(self):
        """They were put on that step. No test came, so it was done again as before, and nobody had worked on the words."""
        for args in ([], ["--step", "1"]):
            with self.subTest(args=args):
                self.anew()
                self.unproven()
                code, out = self.rework(lambda n, body: "no test" if "with ONE test that shows" in body["messages"][-1]["content"] else LOOK, "add sub too", *args)
                self.assertIn(code, (4, 5), out)
                texts = [s["text"].split("\n")[0] for s in self.state()["steps"]]
                self.assertEqual(texts, ["make calc.py", "add sub too"], out)
                self.assertIn("add sub too", json.dumps(self.requests))

    @proves("P161", "P160")
    def test_the_report_speaks_of_this_rework(self):
        self.failed("make out.txt | cat out.txt; grep -qx ok out.txt", lambda n, body: {**WRITE, "content": "the first try\n"})
        self.assertIn("the first try", self.out)
        code, out = self.rework(lambda n, body: {**WRITE, "content": "the second try\n"})
        self.assertEqual(code, 5, out)
        self.assertIn("the second try", out.split("WHAT WENT WRONG")[1])
        self.assertNotIn("the first try", out)
        self.assertEqual(self.text(".untildone/report.txt").split("\n")[0], out[out.index("FAILED:"):].split("\n")[0])

    @proves("P510", "P161")
    def test_a_repair_that_was_interrupted_is_gone_on_with(self):
        words = "it has to say ok, in small letters"
        self.failed()
        self.model(lambda n, body: ("hang",))
        proc = self.start("rework", words, *self.options("--first-token-seconds", "60", "--idle-seconds", "60", "--turn-seconds", "90"))
        deadline = time.time() + 30
        while not self.requests and time.time() < deadline:
            time.sleep(0.05)
        self.assertTrue(self.requests)
        proc.send_signal(signal.SIGINT)
        out = proc.communicate(timeout=30)[0].decode()
        self.assertEqual(proc.returncode, 130, out)
        self.assertRegex(out, r"to continue: untildone run\b")
        self.model(lambda n, body: WRITE)
        code, out = self.cli("run", *self.options("--effort", "4", "--rework", "0"))
        self.assertEqual((code, self.text("out.txt")), (0, "ok\n"), out)
        self.assertIn(words, json.dumps(self.requests))

    @proves("P636")
    def test_the_same_words_again_do_not_make_a_second_step(self):
        """The server wanted a key. The command typed again added the words once more, and one of the two had no test: UNPROVEN for ever."""
        self.put("calc.py", WRONG)
        self.steps("make out.txt | grep -q ok out.txt")
        self.assertEqual(self.run_task(lambda n, body: WRITE, task="TASK.md"), 0, self.out)
        self.model(lambda n, body: WRITE, key="secret")
        self.assertEqual(self.cli("rework", WORDS, "--step", "1", *self.options())[0], 3, self.out)
        code, out = self.rework(writes([("calc.py", RIGHT)]), WORDS, "--step", "1")
        self.assertEqual((code, len(self.state()["steps"])), (0, 2), out)

    @proves("P636", "P460")
    def test_the_same_words_again_do_not_make_a_second_step_without_step(self):
        self.put("calc.py", WRONG)
        self.steps("make out.txt | grep -q ok out.txt")
        self.assertEqual(self.run_task(lambda n, body: WRITE, task="TASK.md"), 0, self.out)
        for words in ("add a header line", "add a footer line"):
            self.no_server(words)
            self.no_server(words)
        self.assertEqual([s["text"] for s in self.state()["steps"]], ["make out.txt", "add a header line", "add a footer line"], self.out)
        for n in (2, 3):
            self.no_server("the third thing", "--step", str(n))
        texts = [s["text"] for s in self.state()["steps"]]
        self.assertEqual(len(texts), len(set(texts)), texts)

    @proves("P637")
    def test_a_server_that_did_not_answer_is_said_with_the_commands(self):
        self.steps("make out.txt | grep -q ok out.txt")
        self.model(lambda n, body: WRITE)
        dead = ["--url", "http://127.0.0.1:9/v1", "--first-token-seconds", "1"]
        self.assertEqual(self.cli("run", "TASK.md", *self.options(*dead, "--hours", "0.0015"))[0], 2, self.out)
        what = self.out.split("WHAT YOU CAN DO")[1]
        self.assertRegex(what, r"--url ADDRESS")
        self.model(lambda n, body: WRITE)                              # what it says, typed with the address of a server that works
        code, out = self.cli("run", *self.options())
        self.assertEqual(code, 0, out)
        self.assertNotIn("--url ADDRESS", out)


TOPPED = "def twice(x):\n    return 2 * x\n\n\nprint(twice(2) - 1)\n"
TOPPED_RIGHT = "def twice(x):\n    return 2 * x\n\n\nprint(twice(2) + 1)\n"
STARTS = ("import subprocess\nimport sys\nimport unittest\n\nclass T(unittest.TestCase):\n    def test_five(self):\n"
          "        out = subprocess.run([sys.executable, 'calc.py'], capture_output=True, text=True).stdout\n        self.assertEqual(out, '5\\n')\n")


class WhatProvesTheWords(Case):
    @proves("P1137")
    def test_a_check_of_the_model_that_goes_into_another_folder_is_not_taken(self):
        """`cd /tmp/tmpXYZ && python3 config.py ...` was the check of "the sorting is wrong". It failed because the folder was empty, so it was
        taken; the model copied the project there, and from then on the copy was tried and not the program: SUCCESS, and in the report a
        command that no person can run."""
        elsewhere = self.base / "elsewhere"
        elsewhere.mkdir()
        other = f"cd {elsewhere} && python3 hello.py | grep -q hello"
        here = "python3 hello.py | grep -q hello"
        for off in ("", "stays-here"):
            with self.subTest(off):
                self.again()
                (self.root / "hello.py").unlink(missing_ok=True)
                self.env["UNTILDONE_WITHOUT"] = off
                self.steps("write hello.py that prints hello")
                asked = []

                def script(n, body):
                    if kind(body) == "command":
                        asked.append(1)
                        return {"file": "hello.py", "check": other if len(asked) == 1 else here}
                    if kind(body) == "action":
                        return {**WRITE, "path": "hello.py", "content": "print('hello')\n"}
                    return "```\nprint('hello')\n```" if kind(body) == "text" else {"command": "none"}
                self.run_task(script, "--effort", "3", "--rework", "0", task="TASK.md")
                refused = [r for r in self.journal("check_proposed") if r["check"] == other and r["rejected"]]
                self.assertEqual(bool(refused), not off, self.out)
                self.assertEqual(str(elsewhere) in self.state()["steps"][0]["check"], bool(off), self.out)

    @proves("P1138")
    def test_a_test_that_starts_the_program_shows_a_mistake_that_is_in_no_function(self):
        """The order was wrong in the lines below the one function. Four tests that ran the program were refused for calling no function of
        it, and what proved the words then was a command that the model thought up."""
        for off, taken in (("", True), ("starting-test", False)):
            with self.subTest(off):
                self.again()
                (self.root / "test_rework_2.py").unlink(missing_ok=True)
                self.put("calc.py", TOPPED)
                self.steps("make out.txt | grep -q ok out.txt")
                self.assertEqual(self.run_task(lambda n, body: WRITE, task="TASK.md"), 0, self.out)
                self.env["UNTILDONE_WITHOUT"] = off

                def script(n, body):
                    if "with ONE test that shows this mistake" in body["messages"][-1]["content"]:
                        return "```\n" + STARTS + "```"
                    return "```\n" + TOPPED_RIGHT + "```" if kind(body) != "action" else {**WRITE, "path": "calc.py", "content": TOPPED_RIGHT}
                self.model(script)
                code, out = self.cli("rework", "it must print 5", *self.options("--effort", "4"))
                self.assertEqual("test_rework_2.py" in (self.state()["steps"][-1].get("check") or ""), taken, out)

    @proves("P1139")
    def test_the_report_says_that_a_test_of_the_words_is_the_model_s(self):
        """Of a right program somebody said "the messages come out in the wrong order". The model wrote a test about a carriage return inside a
        message, and the report showed it as the check, with no word that the model had made it up."""
        def script(right):
            def said(n, body):
                if "with ONE test that shows this mistake" in body["messages"][-1]["content"]:
                    return "```\n" + STARTS + "```"
                return "```\n" + right + "```" if kind(body) != "action" else {**WRITE, "path": "calc.py", "content": right}
            return said
        for name, right, code, line in (("passed", TOPPED_RIGHT, 0, "the model wrote this test from your words"),
                                        ("not passed", TOPPED + "#\n", 5, "The model wrote this test from your words, so the test may be wrong")):
            with self.subTest(name):
                self.again()
                (self.root / "test_rework_2.py").unlink(missing_ok=True)
                self.put("calc.py", TOPPED)
                self.steps("make out.txt | grep -q ok out.txt")
                self.assertEqual(self.run_task(lambda n, body: WRITE, task="TASK.md"), 0, self.out)
                self.model(script(right))
                got, out = self.cli("rework", "it must print 5", *self.options("--effort", "2", "--rework", "0"))
                self.assertEqual(got, code, out)
                self.assertIn(line, out)

    def test_in_a_folder_where_nothing_was_made_it_does_not_say_to_give_a_task(self):
        """`rework "the total is wrong"`, typed one folder too high: "nothing to continue here; give a task"."""
        self.model(lambda n, body: LOOK)
        code, out = self.cli("rework", "the total is wrong", *self.options())
        self.assertEqual((code, self.there(".untildone")), (3, [False]), out)
        self.assertIn("nothing to repair", out)
        self.assertIn("--dir", out)
        self.assertNotIn("give a task", out)


if __name__ == "__main__":
    import unittest
    unittest.main()
