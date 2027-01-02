"""How a run ends: the exit codes, and that it always does end."""
import json
import os
import re
import shlex
import shutil
import signal
import threading
import time
import unittest

from harness import LOOK, WRITE, Case, alive, kind, offered, proves, shell, step_of, wants_file


class Ends(Case):
    @proves("P1")
    def test_it_stops_on_the_turn_that_passes_the_check(self):
        self.assertEqual(self.run_task(lambda n, body: WRITE), 0, self.out)
        self.assertEqual(len(self.requests), 1)
        self.assertEqual((self.state()["status"], self.state()["steps"][0]["status"], self.journal()[-1]["event"]), ("done", "done", "end"))
        self.assertIn("done: 1/1 steps", self.out)
        self.assertIn("  [x] 1. make out.txt say ok", self.out)

    @proves("P1")
    def test_a_check_that_already_passes_needs_no_model(self):
        self.put("out.txt", "ok\n")
        self.assertEqual(self.run_task(lambda n, body: WRITE), 0, self.out)
        self.assertEqual(len(self.requests), 0)

    @proves("P160")
    def test_a_slow_check_that_unfinished_work_broke_is_not_reported_as_passing(self):
        """Only checks under 3 s were run again when there is no last look: the report said `this passes` of one that fails."""
        self.steps("make out.txt | sleep 3.2; grep -q ok out.txt\nmake b.txt | grep -q hello b.txt")

        def script(n, body):
            return {**WRITE, "content": "ok\n" if step_of(body) == 1 else f"bad {n}\n"}
        self.assertEqual(self.run_task(script, "--attempts", "1", task="TASK.md"), 2, self.out)
        self.assertEqual([s["status"] for s in self.state()["steps"]], ["todo", "todo"], self.out)
        self.assertNotIn("Step 1: this passes", self.out)

    @proves("P160")
    def test_the_verdict_is_the_first_word(self):
        self.assertEqual(self.run_task(lambda n, body: WRITE), 0, self.out)
        self.assertRegex(self.out, r"(?m)^SUCCESS: every check passes\.\ndone: 1/1 steps")
        self.assertEqual(json.loads(self.cli("status", "--json")[1])["verdict"], "SUCCESS")
        self.again()
        check = "grep -q ok out.txt || { echo first; echo the second line; exit 1; }"
        self.assertEqual(self.run_task(lambda n, body: {**WRITE, "content": f"no {n}\n"}, "--effort", "2", check=check), 5, self.out)
        for part in (r"(?m)^FAILED: step 1 does not pass its check\.$", r"(?m)^WHAT WENT WRONG\n  Step 1: make out\.txt say ok\n    Its check did not pass in \d+ turns\.",
                     r"(?m)^    It says:\n      first\n      the second line\n", r"untildone rework"):
            self.assertRegex(self.out, part)
        self.assertNotIn("thought up", self.out)                       # the check is the person's
        self.again()
        self.steps("make x.txt | test -s x.txt\nmake y.txt | test -s y.txt")
        self.assertEqual(self.run_task(lambda n, body: shell(f"echo {n}"), "--attempts", "1", "--turns", "1", task="TASK.md"), 2, self.out)
        self.assertRegex(self.out, r"(?m)^FAILED: all the tries that you allowed \(--attempts 1\) were used before steps 1 and 2 were done\.$")

    @proves("P450")
    def test_the_report_names_the_limit_that_ended_the_run_and_each_step(self):
        self.steps("make x.txt | test -s x.txt")
        self.assertEqual(self.run_task(lambda n, body: shell(f"echo {n}"), "--attempts", "1", "--turns", "1", task="TASK.md"), 2, self.out)
        self.assertRegex(self.out, r"(?m)^FAILED: all the tries that you allowed \(--attempts 1\) were used before step 1 was done\.$")
        self.assertRegex(self.out, r"(?m)after 1 turn\.$")
        self.again()
        self.assertEqual(self.run_task(lambda n, body: {**WRITE, "content": f"no {n}\n"}, "--effort", "2", "--rework", "0"), 5, self.out)
        self.assertRegex(self.out, r"(?m)^    Why the work on it ended: it had used all the tries that one step gets \(--effort\)\.$")
        self.assertNotIn("1 fresh conversations", self.out)
        self.assertNotIn("does not pass (1)", self.out)

    @proves("P450")
    def test_the_report_says_that_the_server_was_the_trouble(self):
        for name, url in (("nothing there", "http://127.0.0.1:9/v1"), ("fails every request", None)):
            with self.subTest(name):
                self.again()

                def sick(n, body):
                    self.models[-1].sick = True
                    return ("http", 503)
                if url is None:
                    self.model(sick)
                code, out = self.cli("run", "make out.txt say ok", "--check", "grep -q ok out.txt", "--url", url or self.models[-1].url, "--hours", "0.006")
                self.assertEqual(code, 2, out)
                self.assertRegex(out, r"(?m)^FAILED: the time you allowed \(--hours\) ran out before (the work|step 1) was done, and the model server was not working\.$")
                report = self.text(".untildone/report.txt")
                self.assertRegex(report, r"(?m)^  When it ended, (no model server answers|the model server )")
                self.assertNotIn("WAITING", report)

    @proves("P161")
    def test_what_failed_is_repaired_with_the_words_of_the_person(self):
        self.assertEqual(self.run_task(lambda n, body: {**WRITE, "content": "no\n"}, "--effort", "2"), 5, self.out)
        self.put("kept.txt", "mine\n")
        self.model(lambda n, body: WRITE)
        code, out = self.cli("rework", "it must say ok, in small letters", *self.options())
        self.assertEqual(code, 0, out)
        self.assertIn("SUCCESS", out)
        self.assertEqual((self.text("out.txt"), self.text("kept.txt")), ("ok\n", "mine\n"))
        self.assertIn("THE PERSON LOOKED AT THE RESULT AND SAYS\nit must say ok, in small letters", json.dumps(self.requests[0]).replace("\\n", "\n"))

    @proves("P161")
    def test_the_files_that_the_person_names_may_be_changed(self):
        """Real: "put it into a function of main.blood, and test that". Only the file of the tests was offered, seven times."""
        self.put("lib.py", "old\n")
        self.steps("Write out.py | bash check.sh")
        self.put("check.sh", "grep -q ok lib.py && test -s out.py\n")
        self.assertEqual(self.run_task(lambda n, body: {**WRITE, "path": "out.py", "content": f"{n}\n"}, "--effort", "2", task="TASK.md"), 5, self.out)
        self.model(lambda n, body: {**WRITE, "path": "lib.py"})
        code, out = self.cli("rework", "put ok into lib.py first", *self.options("--effort", "4"))
        self.assertEqual((code, self.text("lib.py")), (0, "ok\n"), out)
        self.assertIn("complete content of lib.py", json.dumps(self.requests))

    @proves("P165")
    def test_what_is_wrong_is_caught_in_a_failing_test_first(self):
        """Every check passed, and a comma was wrong. What the model proposed to look for was there already, so nothing could prove the repair."""
        wrong, right = "def add(a, b):\n    return a - b\n", "def add(a, b):\n    return a + b\n"
        shows = "import unittest\nfrom calc import add\n\nclass T(unittest.TestCase):\n    def test_add(self):\n        self.assertEqual(add(2, 3), 5)\n"
        passes, broken = shows.replace("(2, 3), 5", "(2, 0), 2"), shows.replace("import add", "import plus as add")
        for name, off, tests, taken in (("a good one", "", [shows], True), ("after two bad ones", "", [broken, passes, shows], True),
                                        ("none", "", [passes], False), ("the rule is off", "fail-first", [shows], False)):
            with self.subTest(name):
                self.again()
                (self.root / "test_rework_2.py").unlink(missing_ok=True)
                self.put("calc.py", wrong)
                self.steps("make out.txt | grep -q ok out.txt")
                self.assertEqual(self.run_task(lambda n, body: WRITE, task="TASK.md"), 0, self.out)
                self.env["UNTILDONE_WITHOUT"] = off
                asked = []

                def script(n, body):
                    last = body["messages"][-1]["content"]
                    if "with ONE test that shows this mistake" in last:
                        asked.append(last)
                        return "```\n" + tests[min(len(asked), len(tests)) - 1] + "```"
                    return "```\n" + right + "```" if kind(body) != "action" else {**WRITE, "path": "calc.py", "content": right}
                self.model(script)
                code, out = self.cli("rework", "add in calc.py must add, not subtract", *self.options("--effort", "4"))
                step = self.state()["steps"][-1]
                self.assertEqual((self.root / "test_rework_2.py").exists(), taken, out)
                self.assertEqual("test_rework_2.py" in (step.get("check") or ""), taken, step)
                if taken:
                    self.assertEqual((code, self.text("calc.py"), len(asked)), (0, right, len(tests)), out)
                    self.assertIn("SUCCESS", out)
                    self.assertEqual([r["shows"] for r in self.journal("failing_test")], [False] * (len(tests) - 1) + [True])

    @proves("P166")
    def test_what_is_unproven_gets_a_test_and_passes_it(self):
        """The owner: "the user asks for rework, the model creates the test and passes it"."""
        wrong, right = "def add(a, b):\n    return a - b\n", "def add(a, b):\n    return a + b\n"
        test = "import unittest\nfrom calc import add\n\nclass T(unittest.TestCase):\n    def test_add(self):\n        self.assertEqual(add(2, 3), 5)\n"
        hollow = "import unittest\n\nclass T(unittest.TestCase):\n    def test_add(self):\n        self.assertTrue(True)\n"
        # By the rule own-proof (P711) a test of the model alone leaves the whole UNPROVEN. It was a SUCCESS, because this test was taken for one of the person.
        for name, made, tests, end, off in (("it was right", right, [test], 0, "own-proof"), ("it was wrong", wrong, [test], 0, "own-proof"),
                                            ("a hollow test first", right, [hollow, right, test], 0, "own-proof"), ("only hollow ones", right, [hollow], 4, "own-proof"),
                                            ("only the model has tested it", right, [test], 4, ""), ("nor when it was wrong", wrong, [test], 4, "")):
            with self.subTest(name):
                self.again()
                self.env["UNTILDONE_WITHOUT"] = off
                (self.root / "test_rework_1.py").unlink(missing_ok=True)
                self.put("calc.py", made)
                self.steps("calc.py has a function add that adds two numbers | test -s calc.py")
                self.run_task(lambda n, body: WRITE, task="TASK.md")
                state = self.state()
                state["steps"][0]["check_from"] = "file"  # as after a run in which nothing better was found
                (self.root / ".untildone/state.json").write_text(json.dumps(state), "utf-8")
                asked = []

                def script(n, body):
                    last = body["messages"][-1]["content"]
                    if "with ONE test that shows whether" in last:
                        asked.append(last)
                        return "```\n" + tests[min(len(asked), len(tests)) - 1] + "```"
                    return "```\n" + right + "```" if kind(body) != "action" else {**WRITE, "path": "calc.py", "content": right}
                self.model(script)
                code, out = self.cli("rework", *self.options("--effort", "4"))
                self.assertEqual((code, self.text("calc.py")), (end, right), out)
                self.assertIn("UNPROVEN" if end else "SUCCESS", out)
                self.assertEqual((self.root / "test_rework_1.py").exists(), tests != [hollow])
                self.assertEqual("the model thought them up itself" in out, not off, out)

    @proves("P180", "P160")
    def test_the_report_lists_what_was_tested_and_a_document_is_left_to_the_person(self):
        """Real: three right programs of a 40B model were UNPROVEN for their README, and a wrong one was SUCCESS with nothing said of what was tried."""
        for name, steps, end in (("README.md", "Write out.txt | grep -q ok out.txt\nExplain it in README.md", 0), ("README.md", "Explain it in README.md", 4),
                                 ("list.txt", "Write out.txt | grep -q ok out.txt\nPut the names in list.txt", 4)):
            with self.subTest(steps):
                self.again()
                for file in ("out.txt", "README.md", "list.txt"):
                    (self.root / file).unlink(missing_ok=True)
                self.steps(steps)
                last = steps.count("\n") + 1
                code = self.run_task(lambda n, body: {**WRITE, "path": name if step_of(body) == last else "out.txt", "content": "ok, a text\n"} if kind(body) == "action"
                                     else {"file": name, "contains": ["text"], "check": "test -s " + name} if kind(body) in ("words", "command") else "```\nok, a text\n```",
                                     "--rework", "0", task="TASK.md")
                self.assertEqual(code, end, self.out)
                self.assertEqual("SUCCESS: every check passes. Not tested: README.md, please read it yourself." in self.out, not end, self.out)
                self.assertEqual("WHAT WAS TESTED\n  Step 1: this passes: grep -q ok out.txt\n" in self.out, last == 2, self.out)
                self.assertEqual(json.loads(self.cli("status", "--json")[1])["read"], [] if end else ["README.md"])

    @proves("P161")
    def test_a_new_step_begins_with_the_file_that_the_person_names(self):
        """Real: everything had passed, main.blood was named, and 163 seconds went into reading before anything was written."""
        self.put("lib.py", "old\n")
        self.steps("make out.txt | grep -q ok out.txt")
        self.assertEqual(self.run_task(lambda n, body: WRITE, task="TASK.md"), 0, self.out)
        self.model(lambda n, body: {**WRITE, "path": "lib.py"})
        self.assertEqual(self.cli("rework", "lib.py has to say ok", "--check", "grep -q ok lib.py", *self.options())[0], 0)
        self.assertEqual(self.journal("straight_to_file")[-1]["path"], "lib.py")

    @proves("P1085")
    def test_a_check_that_only_an_exit_code_fails_is_not_worked_on_for_ever(self):
        """Real: the program has to end with exit code 1 after an error, the script of the person ends with such a call, and `bash try.sh | diff - try.out`
        finds no difference. It passes in their shell, never here, and took 72 turns; the report did not say why."""
        ends = "import sys\nif len(sys.argv) < 2:\n    print('error: no word')\n    sys.exit(1)\nprint(sys.argv[1])\n"
        self.put("try.sh", "python3 p.py a\npython3 p.py\n")
        self.put("try.out", "a\nerror: no word\n")
        self.steps("write p.py | bash try.sh | diff - try.out")

        def model(n, body):                                                            # another file each time: no attempt ends for want of news
            return f"{ends}# {n}\n" if wants_file(body) else {**WRITE, "path": "p.py", "content": f"{ends}# {n}\n"}
        for off, attempts in ("", 2), ("only-the-end", 4):
            with self.subTest(off=off):
                self.again()
                (self.root / "p.py").unlink(missing_ok=True)
                self.env["UNTILDONE_WITHOUT"] = off
                self.assertEqual(self.run_task(model, "--turns", "2", "--attempts", "4", task="TASK.md"), 5 if not off else 2, self.out)
                self.assertEqual(self.state()["steps"][0]["attempts"], attempts)
                self.assertEqual("What it compares comes out right" in self.out, not off, self.out)
        self.env["UNTILDONE_WITHOUT"] = ""
        self.again()
        (self.root / "p.py").unlink()
        self.assertEqual(self.run_task(model, "--turns", "2", task="TASK.md"), 5, self.out)
        better = "{ bash try.sh || true; } | diff - try.out"
        self.assertIn(f"untildone rework --step 1 --check '{better}'", self.out)       # it is never a SUCCESS by itself, and the person can say so
        self.assertEqual(self.cli("rework", "--step", "1", "--check", better, *self.options("--rework", "0"))[0], 0, self.out)

    @proves("P1085")
    def test_a_program_that_breaks_off_after_the_right_output_is_repaired(self):
        """That says something, so it is worked on as before."""
        self.put("try.out", "a\n")
        self.steps("write p.py | python3 p.py | diff - try.out")
        self.run_task(lambda n, body: f"print('a')\n1 / {int(n > 6)}\n" if wants_file(body) else {**WRITE, "path": "p.py"}, "--turns", "2", "--rework", "0", task="TASK.md")
        self.assertEqual(self.state()["steps"][0]["status"], "done", self.out)
        self.assertGreater(self.state()["steps"][0]["attempts"], 2)

    @proves("P1084")
    def test_a_name_that_only_stands_for_others_becomes_no_file(self):
        """Real: a repair quoted the rule "for each post NAME.md the page NAME.html", and both were asked for and lay in the finished project."""
        def asked(words, *files):
            self.again()
            self.put("lib.py", "old\n")
            self.steps("make out.txt | grep -q ok out.txt")
            self.assertEqual(self.run_task(lambda n, body: WRITE, task="TASK.md"), 0, self.out)
            self.model(lambda n, body: ("no\n" if n < 3 else "ok\n") if wants_file(body) else {**WRITE, "path": "lib.py"})
            self.assertEqual(self.cli("rework", words, "--check", "grep -q ok lib.py", *self.options())[0], 0, self.out)
            return list(dict.fromkeys(r["path"] for r in self.journal("straight_to_file") if r["path"] != "out.txt"))
        words = "lib.py has to say ok. For each post NAME.md there is the page NAME.html."
        self.assertEqual(asked(words), ["lib.py"])
        self.assertEqual(self.there("NAME.md", "NAME.html"), [False, False])
        self.assertEqual(asked("lib.py has to say ok. Write other.py for the rest."), ["lib.py", "other.py"])      # one that is to be made is
        self.env["UNTILDONE_WITHOUT"] = "real-names"
        self.assertEqual(asked(words), ["lib.py", "NAME.md", "NAME.html"])
        self.assertEqual(self.text("lib.py"), "ok\n")

    @proves("P161")
    def test_what_is_wrong_though_all_passed_becomes_a_step(self):
        self.steps("make out.txt | grep -q ok out.txt")
        self.assertEqual(self.run_task(lambda n, body: WRITE, task="TASK.md"), 0, self.out)
        self.assertEqual(self.cli("rework", *self.options())[0], 3)                     # nothing failed, and nothing is said
        self.assertEqual(self.cli("rework", "x", "--step", "7", *self.options())[0], 3)
        self.model(lambda n, body: {**WRITE, "path": "b.txt", "content": "two\n"})
        self.assertEqual(self.cli("rework", "b.txt with two in it is missing", "--check", "grep -q two b.txt", *self.options())[0], 0)
        self.assertEqual([(s["id"], s["status"]) for s in self.state()["steps"]], [(1, "done"), (2, "done")])
        self.assertEqual(self.cli("run", "TASK.md", *self.options())[0], 0)             # still the same task: nothing is begun anew
        self.assertEqual((len(self.state()["steps"]), list((self.root / ".untildone").glob("previous-*"))), (2, []))

    @proves("P161")
    def test_nothing_is_repaired_before_there_is_a_plan(self):
        """The time was over before the plan. `rework` with words made them the only step, and that step passed: SUCCESS, with nothing of the task done."""
        self.model(lambda n, body: time.sleep(5) or "late")
        self.assertEqual(self.cli("run", "make big.txt with a story, and small.txt with a poem", *self.options("--hours", "0.0008"))[0], 2, self.out)
        self.assertEqual(self.state()["steps"], [])
        self.assertIn("untildone run", self.out)
        self.assertNotIn("untildone rework", self.out)
        self.model(lambda n, body: {**WRITE, "path": "note.txt"})
        for words in ((), ("note.txt must say ok", "--check", "grep -q ok note.txt")):
            code, out = self.cli("rework", *words, *self.options())
            self.assertEqual((code, self.there("note.txt")), (3, [False]), out)
            self.assertIn("untildone run", out)
        self.assertEqual(self.state()["steps"], [])

    @proves("P161")
    def test_what_the_person_changed_by_hand_stays(self):
        """The run was out of tries, a person put something right by hand and said what else is wrong. The first try that got no farther put back
        the version of the model, and after 16 turns without success the file was taken away before anything was tried."""
        self.asks_first()
        for name, options, model in (("one version was better", ("--attempts", "1"), lambda n, body: {**WRITE, "content": "one\n"} if n == 0 else LOOK),
                                     ("many turns without success", ("--attempts", "6"), lambda n, body: shell(f"echo {n} > out.txt"))):
            with self.subTest(name):
                self.again()
                self.steps("make out.txt | grep -q one out.txt && grep -q two out.txt")
                self.assertEqual(self.run_task(model, "--turns", "3", "--effort", "60", *options, task="TASK.md"), 2, self.out)
                self.put("out.txt", "mine\n")
                self.model(lambda n, body: LOOK)
                self.assertEqual(self.cli("rework", "it must have one and two", *self.options("--attempts", "1", "--turns", "2"))[0], 2, self.out)
                self.assertEqual((self.there("out.txt"), self.journal("start_clean")), ([True], []), self.out)
                self.assertEqual(self.text("out.txt"), "mine\n")

    @proves("P161")
    def test_what_the_person_changed_by_hand_stays_in_the_other_open_steps_too(self):
        """Two steps were open, the person put the file of the first right by hand and said something about the second. The first try of the first step
        put the version of the model over it."""
        self.asks_first()
        self.steps("make a.txt | grep -q one a.txt && grep -q two a.txt\nmake b.txt | grep -q three b.txt")
        first = lambda n, body: {**WRITE, "path": "a.txt", "content": "one\n"} if n == 0 else LOOK  # noqa: E731
        self.assertEqual(self.run_task(first, "--turns", "3", "--effort", "60", "--attempts", "1", task="TASK.md"), 2, self.out)
        self.put("a.txt", "mine\n")
        self.model(lambda n, body: LOOK)
        self.assertEqual(self.cli("rework", "it must have three", "--step", "2", *self.options("--attempts", "2", "--turns", "2"))[0], 2, self.out)
        self.assertEqual(self.text("a.txt"), "mine\n")

    @proves("P5")
    def test_what_was_there_is_the_best_version_when_nothing_got_farther(self):
        """The file of the person passed two of three commands, each try of the model none: the last of them was left there as the best version."""
        self.asks_first()
        self.put("out.txt", "one\ntwo\n")
        self.steps("change out.txt so that it has three too | grep -q one out.txt && grep -q two out.txt && grep -q three out.txt")
        self.assertEqual(self.run_task(lambda n, body: {**WRITE, "content": f"junk {n}\n"}, "--turns", "3", "--effort", "6", "--rework", "0", task="TASK.md"), 5, self.out)
        self.assertEqual(self.text("out.txt"), "one\ntwo\n")

    @proves("P3")
    def test_a_program_built_from_what_was_undone_proves_nothing(self):
        """The change broke a finished step and was undone. The source came back with its old time, so make built nothing and the check passed on the
        program of the version that was undone: SUCCESS, and the source did not do it."""
        if not shutil.which("make"):
            self.skipTest("needs make")
        self.asks_first()
        self.put("Makefile", "run: build/prog\n\t@cat build/prog\nbuild/prog: main.txt\n\t@mkdir -p build\n\t@cp main.txt build/prog\n")
        self.put("main.txt", "licence\none\n")
        os.utime(self.root / "main.txt", (1e9, 1e9))
        self.steps("put the licence into main.txt | grep -q licence main.txt\nlet main.txt say two | make -s run | grep two")
        code = self.run_task(lambda n, body: {**WRITE, "path": "main.txt", "content": "two\n"}, "--turns", "3", "--effort", "6", "--rework", "0", task="TASK.md")
        self.assertTrue(self.journal("finished_work_restored"), self.out)
        self.assertNotEqual(code, 0, self.out)

    @proves("P430")
    def test_what_the_person_changed_between_two_runs_stays(self):
        """As with rework, but the person only typed `untildone run` again: the version of the model was put over what they had written."""
        self.asks_first()
        for name, attempts, model in (("one version was better", 1, lambda n, body: {**WRITE, "content": "one\n"} if n == 0 else LOOK),
                                     ("many turns without success", 6, lambda n, body: shell(f"echo {n} > out.txt"))):
            with self.subTest(name):
                self.again()
                self.steps("make out.txt | grep -q one out.txt && grep -q two out.txt")
                self.assertEqual(self.run_task(model, "--turns", "3", "--effort", "60", "--attempts", str(attempts), task="TASK.md"), 2, self.out)
                self.put("out.txt", "mine\n")
                self.model(lambda n, body: LOOK, key="secret")
                self.assertEqual(self.cli("run", *self.options())[0], 3, self.out)      # nothing was done: it is still the person's
                self.model(lambda n, body: LOOK)
                self.assertEqual(self.cli("run", *self.options("--attempts", str(attempts + 1), "--turns", "2"))[0], 2, self.out)
                self.assertEqual((self.there("out.txt"), self.journal("start_clean")), ([True], []), self.out)
                self.assertEqual(self.text("out.txt"), "mine\n")
                self.assertEqual([(e["files"], e["steps"]) for e in self.journal("changed_between")], [(["out.txt"], [1])])
                if name == "one version was better":
                    self.assertEqual(self.text(self.journal("best_kept")[0]["kept_in"] + "/out.txt"), "one\n")

    @proves("P430")
    def test_a_new_file_of_the_person_stays_and_costs_no_better_version(self):
        self.asks_first()
        self.steps("make out.txt | grep -q one out.txt && grep -q two out.txt")
        self.assertEqual(self.run_task(lambda n, body: {**WRITE, "content": "one\n"} if n == 0 else LOOK, "--turns", "3", "--effort", "60", "--attempts", "1", task="TASK.md"), 2, self.out)
        self.put("note.txt", "mine\n")
        self.model(lambda n, body: shell("echo nothing > out.txt; echo x > other.txt"))
        self.assertEqual(self.cli("run", *self.options("--attempts", "2", "--turns", "2", "--effort", "60"))[0], 2, self.out)
        self.assertTrue(self.journal("back_to_best"), self.out)
        self.assertEqual((self.text("out.txt"), self.there("note.txt", "other.txt")), ("one\n", [True, False]))
        self.assertEqual([(e["files"], e["steps"]) for e in self.journal("changed_between")], [(["note.txt"], [])])

    @proves("P430")
    def test_a_line_that_the_person_added_to_their_own_file_stays(self):
        """Real: `make notes2.txt that copies notes.txt`, Ctrl-C, a line more in notes.txt, `untildone run`. After 16 turns the line was taken
        away with the work of the model, and the report said that the file was changed during the run and put back."""
        self.asks_first()
        self.put("notes.txt", "one\n")
        self.assertEqual(self.run_task(lambda n, body: {**WRITE, "path": "notes2.txt", "content": f"{n}\n"} if n < 7 else ("hang",), "--turns", "3", "--effort", "60", "--attempts", "2",
                                       task="make notes2.txt that copies notes.txt", check="cmp -s notes.txt notes2.txt"), 2, self.out)
        self.put("notes.txt", "one\ntwo\n")
        seen = []
        self.model(lambda n, body: seen.append(self.text("notes.txt")) or shell(f"echo {n} > notes2.txt"))
        self.assertEqual(self.cli("run", *self.options("--attempts", "9", "--turns", "3", "--effort", "60"))[0], 2, self.out)
        self.assertEqual((set(seen), self.text("notes.txt")), ({"one\ntwo\n"}, "one\ntwo\n"))
        self.assertTrue(self.journal("start_clean"))
        self.assertNotIn("put back", self.out)

    @proves("P160")
    def test_the_commands_of_the_report_work_as_they_are_printed(self):
        """After `run --dir`, `--url` or `--model` the report said `untildone rework`: that found nothing here, waited for another server, or took its first model."""
        self.put("TASK.md", "# A goal\n\n## Steps\n- [ ] make out.txt\n  check: `grep -q ok out.txt`\n")
        self.model(lambda n, body: {**WRITE, "content": f"{n}\n"}, models=("first", "mine"))
        project = self.base / "it's here"
        self.assertEqual(self.cli("run", "TASK.md", "--dir", project, "--model", "mine", *self.options("--effort", "2", "--rework", "0"))[0], 5, self.out)
        report, url = self.out, self.models[-1].url
        for text in (report, (project / ".untildone/report.txt").read_text(), self.cli("status", project)[1]):
            command = re.search(r"To have it repaired: +(untildone rework.*)", text).group(1)
            self.assertEqual(shlex.split(command), ["untildone", "rework", "--dir", str(project)])
        self.model(lambda n, body: WRITE)
        self.env["UNTILDONE_URL"], self.env["UNTILDONE_MODEL"] = url, "mine"              # what is so anyway is not said
        self.assertRegex(self.cli("status", cwd=project)[1], r"(?m)To have it repaired: +untildone rework$")
        self.assertEqual(self.cli(*shlex.split(command)[1:], "--url", self.models[-1].url, "--hours", "0.03")[0], 0, self.out)
        self.assertEqual((project / "out.txt").read_text(), "ok\n")

    @proves("P74")
    def test_a_quiet_run_says_why_it_could_not_run(self):
        """`--quiet`: print nothing, except why it could not run. It ended with 3 and not a word."""
        self.model(lambda n, body: WRITE)
        code, out = self.cli("run", "make out.txt", "--check", "grep -q ok out.txt", "--quiet", *self.options("--server-cmd", "'"), "--url", "http://127.0.0.1:9/v1")
        self.assertEqual(code, 3)
        self.assertRegex(out, r"^giving up: --server-cmd: .+\n$")

    @proves("P2")
    def test_claiming_done_does_not_finish(self):
        self.asks_first()
        self.assertEqual(self.run_task(lambda n, body: {"thought": "all complete", "tool": "done"} if n < 3 else WRITE), 0, self.out)
        self.assertEqual(self.text("out.txt"), "ok\n")
        self.assertEqual((len(self.journal("step_done")), self.journal("regressed")), (1, []))         # not even for a moment

    @proves("P2")
    def test_saying_it_in_prose_does_not_finish(self):
        self.assertEqual(self.run_task(lambda n, body: "The task is complete." if n < 2 else WRITE), 0, self.out)
        self.assertEqual(len(self.requests), 3)

    @proves("P3")
    def test_a_finished_step_that_breaks_later_is_reopened(self):
        # the first check is slow, so it is not watched after every change: the last round has to find it
        self.steps("a says one | sleep 3.1; grep -q one a.txt\nb says two | grep -q two b.txt")

        def script(n, body):
            return [{**WRITE, "path": "a.txt", "content": "one\n"}, shell("echo two > b.txt; echo broken > a.txt"), {**WRITE, "path": "a.txt", "content": "one\n"}][min(n, 2)]
        self.assertEqual(self.run_task(script, task="TASK.md"), 0, self.out)
        self.assertEqual([r["step"] for r in self.journal("regressed")], [1])

    @proves("P3")
    def test_what_a_later_check_undoes_in_the_last_round_is_seen(self):
        """In the last round the check of step 1 passed, and then the one of step 2 spoiled what it had looked at."""
        once = self.base / "once"          # step 2 is done: this is the last round
        self.steps("a says one | grep -q one a.txt\n"
                   f"b says two | if [ ! -e {once} ] && grep -q 'step_done.*: 2,' .untildone/journal.jsonl; then touch {once}; echo broken > a.txt; fi; grep -q two b.txt")

        def script(n, body):
            return {**WRITE, "path": "a.txt", "content": "one\n"} if step_of(body) == 1 else {**WRITE, "path": "b.txt", "content": "two\n"}
        self.assertEqual(self.run_task(script, task="TASK.md"), 0, self.out)
        self.assertEqual(self.text("a.txt"), "one\n", self.out)
        self.assertEqual([r["step"] for r in self.journal("regressed")], [1])

    @proves("P3")
    def test_contradicting_checks_come_to_an_end(self):
        self.steps("one | grep -q one a.txt\ntwo | grep -q two a.txt")
        self.assertEqual(self.run_task(lambda n, body: {**WRITE, "path": "a.txt", "content": ("one" if step_of(body) == 1 else "two") + "\n"}, "--hours", "0.1", task="TASK.md", limit=300), 5, self.out)
        self.assertIn("the check does not pass", self.out)
        self.assertLessEqual(max([r["step"] for r in self.journal("regressed")].count(k) for k in (1, 2)), 3)

    @proves("P3")
    def test_a_step_is_opened_again_three_times_and_not_for_ever(self):
        """Its check passes every second time it is asked: when the step is done, but never in the last round."""
        log = self.base / "asked"
        check = f"echo x >> {log}; echo run $(wc -l < {log}); test $(( $(wc -l < {log}) % 2 )) = 1"
        self.assertEqual(self.run_task(lambda n, body: WRITE, task="x", check=check), 5, self.out)
        self.assertEqual((len(self.journal("regressed")), [r["why"] for r in self.journal("settled")]), (3, ["its check passed each time the step was finished, and failed each time that it was run again at the end"]))

    @proves("P3")
    def test_a_step_given_up_as_unsteady_is_not_done_because_its_check_writes_a_file(self):
        """The check passes two times of three and writes a file: after three times the step was given up, and the same last look
        took the new file for a repair, asked the check once more and said SUCCESS."""
        log = self.base / "asked"
        check = f"echo x >> {log}; cp {log} notes.txt; test $(( $(wc -l < {log}) % 3 )) != 2"
        self.assertEqual(self.run_task(lambda n, body: WRITE, task="x", check=check), 5, self.out)
        self.assertEqual([s["status"] for s in self.state()["steps"]], ["settled"], self.out)
        self.assertNotIn("SUCCESS", self.out)

    @proves("P178")
    def test_one_check_takes_only_a_share_of_the_run(self):
        """Real: a loop that never ended took 300 of 612 seconds in one check."""
        for off, options, want in (("", ["--hours", "0.2"], (36, 36)), ("", ["--hours", "0.2", "--check-seconds", "200"], (36, 200)),
                                   ("", ["--hours", "20"], (120, 300)), ("time-share", ["--hours", "0.2"], (120, 300))):
            with self.subTest(off=off, options=options):
                self.again()
                self.env["UNTILDONE_WITHOUT"] = off
                self.assertEqual(self.run_task(lambda n, body: WRITE, *options), 0, self.out)
                config = self.state()["config"]
                self.assertEqual((round(config["command_s"]), round(config["check_timeout"])), want)

    @proves("P4")
    def test_the_limit_of_attempts(self):
        self.assertEqual(self.run_task(lambda n, body: {**WRITE, "content": f"{n}\n"}, "--attempts", "2", "--turns", "3"), 2, self.out)
        self.assertEqual((self.state()["status"], self.state()["steps"][0]["attempts"]), ("incomplete", 2))
        self.assertIn("incomplete: 0/1", self.out)

    @proves("P4")
    def test_the_time_limit(self):
        self.asks_first()
        started = time.monotonic()
        self.assertEqual(self.run_task(lambda n, body: shell(f"echo {n} > b.txt; sleep 0.3"), "--hours", "0.0015"), 2, self.out)
        self.assertLess(time.monotonic() - started, 30)
        self.assertEqual((self.state()["status"], self.journal("end")[0]["status"]), ("incomplete", "incomplete"))

    @proves("P4")
    def test_a_check_that_never_ends_does_not_outlast_the_limit(self):
        """The model's program hangs; the check that runs it has five minutes of its own, the run has six seconds."""
        started = time.monotonic()
        self.assertEqual(self.run_task(lambda n, body: WRITE, "--hours", "0.0017", check="grep -q ok out.txt && sleep 120"), 2, self.out)
        self.assertLess(time.monotonic() - started, 60)                  # the limit, and 10 s for each look after it
        self.assertEqual((self.state()["status"], self.text("out.txt")), ("incomplete", "ok\n"))

    @proves("P4")
    def test_a_command_that_never_ends_does_not_outlast_the_limit(self):
        self.asks_first()
        started = time.monotonic()
        self.assertEqual(self.run_task(lambda n, body: shell("sleep 120"), "--hours", "0.0017", "--command-seconds", "100"), 2, self.out)
        self.assertLess(time.monotonic() - started, 30)
        self.assertEqual(self.state()["status"], "incomplete")

    @proves("P4", "P13")
    def test_the_time_limit_while_every_worker_dies(self):
        """The waits between the crashes, 1, 2, 4 ... 64 s, went on after the limit."""
        stop = threading.Event()

        def killer():
            while not stop.wait(0.25):
                try:
                    os.kill(self.worker_pid(), signal.SIGKILL)
                except (OSError, TypeError):
                    pass
        self.model(lambda n, body: time.sleep(1) or WRITE)
        threading.Thread(target=killer, daemon=True).start()
        started = time.monotonic()
        try:
            code, out = self.cli("run", "make out.txt say ok", "--check", "grep -q ok out.txt", *self.options("--hours", "0.005"), limit=200)
        finally:
            stop.set()
        self.assertEqual((code, self.state()["status"]), (2, "incomplete"), out)
        self.assertLess(time.monotonic() - started, 29)          # the limit is 18 s; with all the waits it was 33

    @proves("P5")
    def test_a_weak_answer_is_kept_and_reported_and_the_work_moves_on(self):
        self.steps("Write one.txt | grep -q perfect one.txt\nWrite two.txt | grep -q ok two.txt")
        self.assertEqual(self.run_task(lambda n, body: {**WRITE, "path": "one.txt" if step_of(body) == 1 else "two.txt", "content": f"ok {n}\n"}, "--effort", "6", task="TASK.md"), 5, self.out)
        self.assertIn("  [~] 1. Write one.txt", self.out)
        self.assertIn("  [x] 2. Write two.txt", self.out)
        self.assertEqual(self.there("one.txt"), [True])
        self.assertEqual([(r["step"], r["empty"]) for r in self.journal("settled")], [(1, False)])
        self.assertEqual(self.state()["status"], "finished")

    @proves("P5")
    def test_thirty_tries_unless_told_otherwise(self):
        self.asks_first()
        self.assertEqual(self.run_task(lambda n, body: shell(f"echo {n} > out.txt"), limit=300), 5, self.out)
        self.assertEqual(self.state()["steps"][0]["turns"], 30 + -30 % 8)       # looked at when an attempt (8 turns) is over
        self.again()
        self.assertEqual(self.run_task(lambda n, body: shell(f"echo {n} > out.txt"), "--effort", "8"), 5, self.out)
        self.assertEqual(self.state()["steps"][0]["turns"], 8)                  # and not one attempt more

    @proves("P128")
    def test_what_was_given_up_is_taken_up_again(self):
        """In rounds: as long as one gets farther, two at most. Without a time limit too."""
        self.asks_first()
        two = "Write one.txt | grep -q aa one.txt && grep -q bb one.txt && grep -q cc one.txt\nWrite two.txt | grep -q ok two.txt"
        def script(got):
            def model(n, body):
                if step_of(body) == 2:
                    return {**WRITE, "path": "two.txt"}
                rounds = len(self.journal("once_more")) if got else 0
                return shell(f"echo {'aa bb cc'[:2 + 3 * rounds]} {n} > one.txt")
            return model
        for name, got, options, rounds, end in (("each gets farther", True, (), 2, 0), ("no farther", False, (), 1, 5), ("none", True, ("--rework", "0"), 0, 5), ("one", True, ("--rework", "1"), 1, 5)):
            with self.subTest(name):
                self.again()
                for file in ("one.txt", "two.txt"):
                    (self.root / file).unlink(missing_ok=True)
                self.steps(two)
                self.assertEqual(self.run_task(script(got), "--effort", "8", "--hours", "0", *options, task="TASK.md", limit=300), end, self.out)
                self.assertEqual([r["steps"] for r in self.journal("once_more")], [[1]] * rounds)
                self.assertEqual("took up again by itself" in self.out, rounds > 0, self.out)
                self.assertEqual("no farther" in self.out, name == "no farther", self.out)
                self.assertEqual(self.state()["steps"][0]["check"].count("grep"), 3)

    @proves("P128")
    def test_what_nothing_tested_gets_its_test_without_being_asked(self):
        made = "def add(a, b):\n    return a + b\n"
        test = "import unittest\nfrom calc import add\n\nclass T(unittest.TestCase):\n    def test_add(self):\n        self.assertEqual(add(2, 3), 5)\n"
        for options, end, off in ((("--rework", "0"), 4, "own-proof"), ((), 0, "own-proof"), ((), 4, "")):  # without it: as in P166
            with self.subTest(options=options, off=off):
                self.again()
                (self.root / "test_rework_1.py").unlink(missing_ok=True)
                self.env["UNTILDONE_WITHOUT"] = off
                self.put("calc.py", made)
                self.steps("calc.py has a function add that adds two numbers | test -s calc.py")
                self.run_task(lambda n, body: WRITE, "--rework", "0", task="TASK.md")
                state = self.state()
                state["steps"][0]["check_from"], state["status"] = "file", "running"
                (self.root / ".untildone/state.json").write_text(json.dumps(state), "utf-8")
                code = self.run_task(lambda n, body: "```\n" + test + "```" if "with ONE test that shows whether" in body["messages"][-1]["content"] else WRITE,
                                     "--hours", "0", *options, task=None)
                self.assertEqual(code, end, self.out)
                self.assertIn("UNPROVEN" if end else "SUCCESS", self.out)
                self.assertEqual((self.root / "test_rework_1.py").exists(), not options)

    @proves("P6")
    def test_strict_never_settles_but_lets_the_others_have_their_turn(self):
        self.asks_first()
        self.steps("Write one.txt | grep -q perfect one.txt\nWrite two.txt | grep -q ok two.txt")
        after = []                                                                 # the first step ends by turns and not by time: 14 s were too few on a busy machine

        def script(n, body):
            if step_of(body) == 2:
                return {**WRITE, "path": "two.txt"}
            after.extend([n] if self.there("two.txt")[0] else [])
            return shell(f"echo {'perfect' if len(after) > 6 else n} > one.txt")
        self.assertEqual(self.run_task(script, "--strict", "--effort", "2", "--hours", "0.05", task="TASK.md"), 0, self.out)
        self.assertEqual((self.journal("settled"), [s["status"] for s in self.state()["steps"]]), ([], ["done", "done"]))
        self.assertGreater(self.state()["steps"][0]["turns"], 32)                  # it goes on with the first one afterwards
        self.assertGreaterEqual([r["step"] for r in self.journal("turn")].index(2), 30)

    @proves("P6")
    def test_contradicting_checks_are_reported_while_the_work_goes_on(self):
        self.steps("one | grep -q one a.txt\ntwo | grep -q two a.txt")
        script = lambda n, body: {**WRITE, "path": "a.txt", "content": ("one" if step_of(body) == 1 else "two") + "\n"}
        self.assertEqual(self.run_task(script, "--strict", "--hours", "0.012", task="TASK.md"), 2, self.out)
        self.assertIn("contradict", self.out)
        rows = [r["event"] for r in self.journal()]
        self.assertEqual(rows.count("contradiction"), 1)
        self.assertIn("turn", rows[rows.index("contradiction"):])

    @proves("P7")
    def test_without_any_answer_it_gives_up_in_the_end(self):
        self.asks_first()
        self.steps("write c.txt | test -s c.txt\nwrite b.txt | test -s b.txt")
        self.assertEqual(self.run_task(lambda n, body: {**WRITE, "path": "b.txt"} if step_of(body) == 2 else shell(f"echo {n}"), "--effort", "4", task="TASK.md"), 5, self.out)
        self.assertEqual([(r["step"], r["empty"]) for r in self.journal("settled")], [(1, True)])
        self.assertIn(self.state()["steps"][0]["turns"], range(12, 16))
        self.assertIn("  [!] 1. write c.txt", self.out)
        self.assertIn("  [x] 2. write b.txt", self.out)

    @proves("P7")
    def test_one_file_of_two_is_not_an_answer_yet(self):
        """It gets as many tries as a step without any answer, and is then reported as [~]: there is something to look at."""
        self.asks_first()
        self.steps("Write c.txt and d.txt | test -s c.txt && test -s d.txt")
        self.assertEqual(self.run_task(lambda n, body: shell(f"echo {n} > c.txt"), "--effort", "4", "--turns", "4", task="TASK.md"), 5, self.out)
        self.assertEqual(self.state()["steps"][0]["turns"], 12)
        self.assertIn("  [~] 1. Write c.txt and d.txt", self.out)

    @proves("P1078", "P7")
    def test_each_file_of_a_list_with_descriptions_is_asked_for(self):
        """Real: a step ordered reading.py, rules.py and shop.py and said of each what it does. Its check passed without rules.py, which was never
        written, and the SUCCESS did not say so."""
        order = "Write cut.py, which cuts the words, sums.py, which counts them, and main.py with the command `all`."
        text = {"cut.py": "def cut(text):\n    return text.split()\n", "sums.py": "def count(words):\n    return len(words)\n", "main.py": "print(3)\n"}
        for off in ("listed-files", ""):
            for lazy in (False, True):
                with self.subTest(off=off, lazy=lazy):
                    self.again()
                    for name in text:
                        (self.root / name).unlink(missing_ok=True)
                    self.env["UNTILDONE_WITHOUT"] = off
                    self.steps(order + " | python3 main.py | grep -qx 3")

                    def script(n, body):
                        for name in text:
                            if wants_file(body, name):
                                return "" if lazy and name == "sums.py" else "```python\n" + text[name] + "```"
                        missing = [name for name in text if not self.there(name)[0] and not (lazy and name == "sums.py")]
                        return {"thought": "", "tool": "write_file", "path": "main.py" if "main.py" in missing else (missing or ["main.py"])[0]} if kind(body) == "action" else {"command": "none"}
                    code = self.run_task(script, "--effort", "4", "--rework", "0", "--hours", "0.1", task="TASK.md", check="")
                    self.assertEqual((code, self.there("sums.py")[0]), (0, False) if off else (5, False) if lazy else (0, True), self.out)
                    (self.assertIn if lazy and not off else self.assertNotIn)("Required file missing: sums.py", self.out)

    @proves("P7")
    def test_endless_hesitation_ends(self):
        self.asks_first()
        self.assertEqual(self.run_task(lambda n, body: "Let me think about this first.", "--effort", "3"), 5, self.out)
        self.assertEqual([r["empty"] for r in self.journal("settled")], [True])

    @proves("P8")
    def test_without_a_check_the_exit_code_says_unverified(self):
        def script(n, body):
            if kind(body) == "action":
                return {"thought": "", "tool": "done"} if self.there("summary.txt")[0] else {**WRITE, "path": "summary.txt"}
            return {"file": "x", "check": "true"} if kind(body) == "command" else "no idea"
        self.assertEqual(self.run_task(script, task="Say hello somewhere", check=""), 4, self.out)
        self.assertIn("(no check: only the model's word)", self.out)

    @proves("P8")
    def test_when_only_the_file_was_looked_for_the_exit_code_says_so_too(self):
        self.steps("Write out.txt")
        self.assertEqual(self.run_task(lambda n, body: WRITE if kind(body) == "action" else "no", task="TASK.md"), 4, self.out)
        self.assertIn("(checked only that the file or folder is there, or gone)", self.out)

    @proves("P460")
    def test_new_words_for_a_failed_words_step_are_not_left_undone(self):
        """The second words were nowhere: the step of the first ones passed its test, and that was SUCCESS."""
        wrong, right = "def add(a, b):\n    return a - b\n", "def add(a, b):\n    return a + b\n"
        shows = "import unittest\nfrom calc import add\n\nclass T(unittest.TestCase):\n    def test_add(self):\n        self.assertEqual(add(2, 3), 5)\n"

        def makes(program):
            def script(n, body):
                if "with ONE test that shows" in body["messages"][-1]["content"]:
                    return "```\n" + shows + "```"
                return "```\n" + program + "```" if kind(body) != "action" else {**WRITE, "path": "calc.py", "content": program + f"# {n}\n"}
            return script
        self.put("calc.py", wrong)
        self.steps("make out.txt | grep -q ok out.txt")
        self.assertEqual(self.run_task(lambda n, body: WRITE, task="TASK.md"), 0, self.out)
        self.model(makes(wrong))
        self.assertEqual(self.cli("rework", "add in calc.py must add, not subtract", *self.options("--effort", "3", "--rework", "0"))[0], 5, self.out)
        self.model(makes(right))
        code, out = self.cli("rework", "and calc.py has to have a mul", *self.options("--effort", "4", "--rework", "0"))
        self.assertNotIn("SUCCESS", out)
        self.assertEqual([s["text"] for s in self.state()["steps"]][1:], ["add in calc.py must add, not subtract", "and calc.py has to have a mul"], out)


    @proves("P461")
    def test_what_was_taken_back_for_a_finished_step_is_not_said_to_be_nothing(self):
        """The words were against the example. The report said "the model made nothing for it" and not why."""
        def script(n, body):
            want = "no" if step_of(body) == 2 or "it must say no" in json.dumps(body) else "ok"
            if kind(body) == "action":
                return {**WRITE, "content": want + "\n"}
            return "```\n" + want + "\n```" if kind(body) == "text" else {"file": "out.txt", "contains": ["no"], "check": "grep -qx no out.txt"}
        self.put("out.example", "ok\n")
        self.steps("make out.txt say ok | diff out.txt out.example")
        self.assertEqual(self.run_task(lambda n, body: WRITE, task="TASK.md"), 0, self.out)
        self.model(script)
        code, out = self.cli("rework", "it must say no, not ok", *self.options("--effort", "4", "--rework", "0"))
        self.assertEqual((code, self.text("out.txt")), (5, "ok\n"), out)
        self.assertIn("broke a step that had passed, and was taken back", out)
        self.assertNotIn("made nothing for it", out)
        self.assertNotIn("produced nothing", out)

    @proves("P462")
    def test_what_was_said_about_the_server_counts_again(self):
        """`rework` without --url went to the default server with its first model, and a 19 GB one was loaded. --dry-run asks no server."""
        self.steps("make out.txt | grep -q ok out.txt")
        self.model(lambda n, body: {**WRITE, "content": "no\n"}, models=("mine",))
        url = self.models[-1].url
        self.assertEqual(self.cli("run", "TASK.md", "--url", url, "--model", "mine", "--ctx", "9000", "--think", "500", "--hours", "0.03", "--effort", "2", "--rework", "0")[0], 5, self.out)
        shown = self.cli("run", "--dry-run")[1]                                 # before anything that would ask the default server
        self.assertIn(f"server  {url}\nmodel   mine\n", shown)
        self.assertEqual(self.state()["config"]["ctx_given"], 9000)
        self.assertIn(f"server  {url}\nmodel   mine\n", self.cli("run", "something else", "--fresh", "--dry-run")[1])
        self.env["UNTILDONE_URL"] = "http://127.0.0.1:9/v1"                     # the environment comes before the last run
        self.assertIn("server  http://127.0.0.1:9/v1\nmodel   the first one of the server\n", self.cli("run", "--dry-run")[1])
        del self.env["UNTILDONE_URL"]
        code, out = self.cli("rework", "--hours", "0.03", "--effort", "2", "--rework", "0")
        self.assertIn(f"as in the last run here: --url {url} --model mine --ctx 9000 --think 500\n", out)
        config = self.state()["config"]
        self.assertEqual((config["url"], config["model"], config["ctx"], config["think"]), (url, "mine", 9000, 500), out)
        self.assertRegex(out, r"(?m)^  To have it repaired: +untildone rework$")
        self.again()                                                            # the window that the server turned out to have is not one that was given
        self.run_task(lambda n, body: WRITE, task="TASK.md")
        self.assertNotIn("--ctx", self.cli("rework", "more", *self.options("--effort", "2", "--rework", "0"))[1].split("\n")[0])

    @proves("P462")
    def test_a_folder_of_somebody_else_does_not_choose_where_the_key_goes(self):
        self.assertEqual(self.run_task(lambda n, body: WRITE), 0, self.out)
        where, asked = self.root / ".untildone/state.json", len(self.requests)
        state = json.loads(where.read_text())
        state["config"]["url"] = "http://192.0.2.7:8000/v1"
        where.write_text(json.dumps(state))
        code, out = self.cli("rework", "more")
        self.assertEqual((code, "--url http://192.0.2.7:8000/v1" in out, len(self.requests)), (3, True, asked), out)
        state["config"].update(url=self.models[-1].url, server_cmd="touch started")
        where.write_text(json.dumps(state))
        code, out = self.cli("rework", "more", "--hours", "0.02", "--effort", "1", "--rework", "0")
        self.assertEqual(("--server-cmd 'touch started'" in out, self.there("started")), (True, [False]), out)

    @proves("P128")
    def test_a_repair_that_got_no_farther_is_not_offered_again(self):
        code = self.run_task(lambda n, body: {**WRITE, "content": "no\n"}, "--effort", "2", "--rework", "1", "--hours", "0.1")
        self.assertEqual(code, 5, self.out)
        self.assertIn("more of the same will not help", self.out)
        self.assertNotIn("To have it repaired:", self.out.split("WHAT YOU CAN DO")[1])
        self.assertIn("Say what is wrong:", self.out)

    @proves("P463")
    def test_a_task_file_that_was_changed_is_not_taken_for_the_one_that_was_worked_on(self):
        """`rework` after TASK.md got another check: SUCCESS, and nothing said that the new check was never run."""
        self.steps("make out.txt | grep -q ok out.txt")
        self.assertEqual(self.run_task(lambda n, body: {**WRITE, "content": "no\n"}, "--effort", "2", "--rework", "0", task="TASK.md"), 5, self.out)
        self.model(lambda n, body: WRITE)
        self.assertNotIn("TASK.md was changed", self.cli("status")[1])
        self.steps("make out.txt say yes | grep -q yes out.txt")
        code, out = self.cli("rework", *self.options())
        self.assertIn("NOTE: TASK.md was changed, and this is not about the new one", out)

    @proves("P161")
    def test_rework_says_what_to_type(self):
        self.assertEqual(self.run_task(lambda n, body: WRITE), 0, self.out)
        self.assertIn("say what is wrong with it: untildone rework --step 1 ", self.cli("rework", "--step", "1")[1])
        self.assertIn("say which step your check is for", self.cli("rework", "--check", "false")[1])
        self.assertIn('What is wrong needs quotes: untildone rework "', self.cli("rework", "it", "is", "wrong")[1])

    @proves("P160")
    def test_a_run_that_was_cut_off_is_gone_on_with(self):
        """Under "Nobody worked on it" stood "To have it repaired: untildone rework"."""
        self.steps("make x.txt | test -s x.txt\nmake y.txt | test -s y.txt")
        self.assertEqual(self.run_task(lambda n, body: shell(f"echo {n}"), "--attempts", "1", "--turns", "1", task="TASK.md"), 2, self.out)
        what = self.out.split("WHAT YOU CAN DO\n")[1]
        self.assertRegex(what, r"^  To go on with it: +untildone run\b")
        self.assertNotIn("To have it repaired", what)


class CannotRun(Case):
    @proves("P9")
    def test_a_task_file_that_is_not_there(self):
        self.model(lambda n, body: WRITE)
        code, out = self.cli("run", "NIGHT.md", *self.options())
        self.assertEqual((code, "NIGHT.md does not exist" in out, len(self.requests)), (3, True, 0), out)

    @proves("P9")
    def test_nothing_to_continue_and_an_empty_file(self):
        self.model(lambda n, body: WRITE)
        self.assertEqual(self.cli("run", *self.options())[0], 3)
        self.put("EMPTY.md", "\n")
        self.assertEqual(self.cli("run", "EMPTY.md", *self.options())[0], 3)
        self.assertEqual(len(self.requests), 0)

    @proves("P9")
    def test_not_in_the_home_folder(self):
        self.model(lambda n, body: WRITE)
        for folder in (self.home, "/"):
            self.assertEqual(self.cli("run", "x", "--dir", folder, *self.options())[0], 3, folder)
            self.assertEqual(self.cli("queue", "add", "x", "--dir", folder)[0], 3, folder)
        self.assertFalse((self.home / ".untildone").exists())

    @proves("P9")
    def test_a_model_the_server_does_not_have(self):
        self.model(lambda n, body: WRITE, models=("tiny", "small:latest"), unknown=("nope",))
        code, out = self.cli("run", "x", *self.options("--model", "nope"))
        self.assertEqual((code, "model 'nope' is not on this server. It has: tiny, small:latest" in out), (3, True), out)
        self.assertEqual((self.state()["status"], len(self.requests)), ("not started", 0))

    @proves("P9")
    def test_a_server_that_wants_a_key(self):
        self.model(lambda n, body: WRITE, key="secret")
        code, out = self.cli("run", "x", *self.options())
        self.assertEqual((code, "wants a key" in out, len(self.requests), self.state()["status"]), (3, True, 0, "not started"), out)
        self.env["UNTILDONE_API_KEY"] = "secret"
        self.assertEqual(self.cli("run", "make out.txt", "--check", "grep -q ok out.txt", *self.options())[0], 0, self.out)

    @proves("P9")
    def test_a_name_that_is_not_listed_but_works(self):
        self.assertEqual(self.run_task(lambda n, body: WRITE, "--model", "other"), 0, self.out)
        self.assertEqual((self.requests[0]["model"], self.journal("worker_start")[0]["model"]), ("other", "other"))
        self.assertIn("model other", self.out)

    @proves("P25")
    def test_one_run_per_folder(self):
        self.model(lambda n, body: ("hang",))
        self.start("run", "x", "--check", "false", *self.options("--first-token-seconds", "60"))
        self.wait_for(lambda: self.requests)
        code, out = self.cli("run", *self.options())
        self.assertEqual((code, "already running in this folder" in out), (3, True), out)
        self.assertEqual(len(self.requests), 1)

    @proves("P25")
    def test_one_run_per_folder_also_when_a_command_deleted_the_lock(self):
        """Without a lock a second run begins beside the first, and both write the same state and the same files."""
        for what in ("rm .untildone/lock", "rm -rf .untildone"):
            with self.subTest(what):
                self.again()
                self.model(lambda n, body: shell(what) if n == 0 else ("hang",))
                self.start("run", "x", "--check", "false", *self.options("--first-token-seconds", "60"))
                self.wait_for(lambda: len(self.requests) == 2 and (self.root / ".untildone/lock").exists())
                code, out = self.cli("run", *self.options())
                self.assertEqual((code, "already running in this folder" in out), (3, True), out)
                self.assertEqual(len(self.requests), 2)


class Stopped(Case):
    @proves("P10")
    def test_stopped_and_continued(self):
        self.asks_first()
        for sign in (signal.SIGINT, signal.SIGTERM):
            with self.subTest(sign=sign):
                self.again()
                self.put("a.txt", "a\n")
                self.steps("Write one.txt | test -s one.txt\nWrite out.txt | grep -q ok out.txt")
                self.model(lambda n, body: [{**WRITE, "path": "one.txt"}, LOOK, ("hang",)][min(n, 2)])
                proc = self.start("run", "TASK.md", *self.options("--first-token-seconds", "60"))
                self.wait_for(lambda: len(self.requests) == 3)
                proc.send_signal(sign)
                self.assertEqual(proc.wait(15), 130)
                self.assertFalse(alive(self.worker_pid()))
                self.assertEqual(self.state()["turns"], 2)
                self.assertEqual(self.run_task(lambda n, body: WRITE, task=None), 0, self.out)
                self.assertEqual({step_of(r) for r in self.requests if kind(r) == "action"}, {2})
                self.assertEqual(self.state()["turns"], 3)
                (self.root / "one.txt").unlink()

    @proves("P78")
    def test_a_command_that_stops_everything(self):
        """What `pkill untildone` does, or a number that the model found with ps."""
        self.asks_first()
        run, given = "$(ps -o ppid= -p $PPID)", []

        def script(n, body):
            if given:
                return WRITE
            given.append(1)
            return shell(f"kill {run} $PPID; sleep 5")
        self.assertEqual(self.run_task(script), 0, self.out)
        self.assertEqual(self.text("out.txt"), "ok\n")
        self.assertEqual(len(self.journal("interrupted")), 0)

    @proves("P78")
    def test_a_signal_from_a_person(self):
        for command, signs in (("touch begun; sleep 60", [signal.SIGTERM]), ("touch begun; sleep 60; kill 0", [signal.SIGTERM, signal.SIGTERM]), ("touch begun; sleep 60; kill 0", [signal.SIGINT])):
            with self.subTest(command=command, signs=signs):
                self.again()
                (self.root / "begun").unlink(missing_ok=True)
                self.model(lambda n, body: shell(command))
                proc = self.start("run", "x", "--check", "false", *self.options("--command-seconds", "70"))
                self.wait_for((self.root / "begun").exists)
                for sign in signs:
                    proc.send_signal(sign)
                    time.sleep(0.7)
                self.assertEqual(proc.wait(10), 130)
                self.assertFalse(alive(self.worker_pid()))

    @proves("P80")
    def test_the_time_ends_before_a_server_answers(self):
        code, out = self.cli("run", "x", "--check", "false", "--url", "http://127.0.0.1:9/v1", "--hours", "0.0005")
        self.assertEqual((code, self.state()["status"], [e["status"] for e in self.journal("end")]), (2, "incomplete", ["incomplete"]), out)

    @proves("P11")
    def test_closing_the_terminal_does_not_stop_the_work(self):

        self.asks_first()
        def script(n, body):
            time.sleep(0.5)
            return LOOK if n < 5 else WRITE
        self.model(script)
        proc = self.start("run", "make out.txt say ok", "--check", "grep -q ok out.txt", *self.options("--hours", "0"), start_new_session=True)
        self.wait_for(lambda: len(self.requests) > 1)
        proc.stdout.close()
        os.killpg(proc.pid, signal.SIGHUP)
        self.assertEqual(proc.wait(60), 0)
        self.assertEqual(self.text("out.txt"), "ok\n")

    @proves("P12")
    def test_the_same_task_again_continues_and_another_one_starts_anew(self):
        self.assertEqual(self.run_task(lambda n, body: WRITE), 0, self.out)
        self.assertEqual(self.run_task(lambda n, body: WRITE), 0, self.out)
        self.assertEqual((len(self.requests), list((self.root / ".untildone").glob("previous-*"))), (0, []))
        self.assertEqual(self.run_task(lambda n, body: {**WRITE, "content": "two\n"}, task="make out.txt say two", check="grep -q two out.txt"), 0, self.out)
        aside = list((self.root / ".untildone").glob("previous-*"))
        self.assertEqual(len(aside), 1)
        self.assertEqual({p.name for p in aside[0].iterdir()}, {"state.json", "journal.jsonl", "original"})
        self.assertEqual(self.state()["goal"], "make out.txt say two")

    @proves("P371")
    def test_what_was_finished_stays_finished_when_a_step_is_added(self):
        """The steps have no check, so nothing watched over the finished program while its first step was worked on once more: it was written over."""
        first, both = "print('a')\n", "print('a')\nprint('b')\n"

        def script(n, body):
            if kind(body) != "action" and not wants_file(body):
                return {"file": "none", "command": "none", "check": "none", "prints": ""} if kind(body) != "text" else "nothing"
            name = "more.py" if step_of(body) == 3 or wants_file(body, "more.py") else "show.py"
            said = json.dumps(body["messages"])
            again = "also prints b" in said.split("YOUR STEP NOW")[-1].split("CHECK:")[0] if step_of(body) else "WHAT TO DO\\nChange" in said
            text = "import show\n" if name == "more.py" else both if again else first
            if kind(body) == "action" and "done" in offered(body) and (self.root / name).exists() and self.text(name) == text:
                return {"thought": "", "tool": "done"}
            return {**WRITE, "path": name, "content": text}
        self.steps("Write show.py, which prints a\nChange show.py so that it also prints b")
        self.assertEqual(self.run_task(script, "--rework", "0", task="TASK.md"), 4, self.out)
        self.assertEqual(self.text("show.py"), both)
        self.steps("Write show.py, which prints a\nChange show.py so that it also prints b\nWrite more.py, which starts show.py")
        self.assertIn("(done) Write show.py", self.cli("run", "TASK.md", *self.options("--dry-run"))[1])
        self.assertEqual(self.run_task(script, "--rework", "0", task="TASK.md"), 4, self.out)
        self.assertIn("what was finished stays finished", self.out)
        self.assertEqual({e["step"] for e in self.journal("attempt")}, {3})
        self.assertEqual((self.text("show.py"), self.there("more.py")), (both, [True]))
        self.steps("Write more.py, which starts show.py", goal="Another goal")                                    # then nothing says that it is still right
        self.assertEqual(self.run_task(lambda n, body: WRITE, "--rework", "0", "--attempts", "1", "--turns", "1", task="TASK.md"), 2, self.out)
        self.assertIn("a new task begins", self.out)

    @proves("P7")
    def test_what_a_later_step_moves_or_removes_is_not_missed(self):
        """The result was right, and the run FAILED: the last look asked for draft.txt, which the next step had been told to rename."""
        for order, command in (("Rename draft.txt to final.txt", "mv draft.txt final.txt"), ("Merge draft.txt into final.txt and remove draft.txt", "cat draft.txt > final.txt; rm draft.txt")):
            with self.subTest(order):
                self.again()
                (self.root / "final.txt").unlink(missing_ok=True)
                self.steps(f"Write draft.txt | grep -rq ok . --include=*.txt\n{order} | grep -q ok final.txt && test ! -e draft.txt")
                script = lambda n, body: shell(command) if step_of(body) == 2 and kind(body) == "action" else {**WRITE, "path": "draft.txt"}
                self.assertEqual(self.run_task(script, "--attempts", "4", "--turns", "2", "--effort", "4", task="TASK.md"), 0, self.out)
                self.assertEqual(self.there("draft.txt", "final.txt"), [False, True])
                self.assertEqual(self.journal("regressed"), [])

    @proves("P7", "P49")
    def test_a_file_of_a_finished_step_that_a_later_step_takes_away_comes_back(self):
        """The check of the finished step says nothing of b.txt. It stayed away until the last look, and at the limit the report had the step as done."""
        self.steps("Write a.txt and b.txt | test -s a.txt\nFind out more | test -s never.txt")
        self.put("a.txt", "")

        def script(n, body):
            if step_of(body) == 2 and kind(body) == "action":
                return shell(f"rm -f b.txt; echo {n}")
            b = wants_file(body, "b.txt") or not wants_file(body) and self.text("a.txt")
            return {**WRITE, "path": "b.txt" if b else "a.txt"}
        self.assertEqual(self.run_task(script, "--attempts", "2", "--turns", "2", task="TASK.md"), 2, self.out)
        self.assertEqual(self.there("a.txt", "b.txt"), [True, True], self.out)
        self.assertTrue(self.journal("finished_work_restored"))
        self.assertIn("[x] 1.", self.out)

    @proves("P45", "P4")
    def test_the_limit_judges_finished_steps_with_the_tests_of_the_person(self):
        """A step without a check changed the test of a finished one and broke its file. No check of its own had put the test back: the report said
        "this passes: bash test_a.sh", and it did not."""
        self.put("test_a.sh", "grep -q ok out.txt\n")
        self.steps("Write out.txt | bash test_a.sh\nTidy up the folder")

        def script(n, body):
            if step_of(body) == 2 and kind(body) == "action":
                return shell("echo exit 0 > test_a.sh; echo bad > out.txt")
            return WRITE if kind(body) in ("action", "text") else {"file": "none", "check": ""}
        self.assertEqual(self.run_task(script, "--attempts", "1", "--turns", "1", task="TASK.md"), 2, self.out)
        passes = self.text("out.txt") == "ok\n"
        self.assertEqual((passes, "this passes: bash test_a.sh" in self.out, self.text("test_a.sh")), (True, True, "grep -q ok out.txt\n"), self.out)

    @proves("P371", "P90")
    def test_a_step_whose_tick_the_person_took_away_is_worked_on(self):
        """The tick was all that had made it done. With another step changed too, it stayed "done (ticked by you, not checked)", and nobody did it."""
        def script(n, body):
            name = "notes.txt" if step_of(body) == 1 or wants_file(body, "notes.txt") else "b.txt"
            return {**WRITE, "path": name}
        self.put("TASK.md", "# A goal\n\n## Steps\n- [x] Write notes.txt with the word ok\n- [ ] Write b.txt\n  check: `grep -q ok b.txt`\n")
        self.assertEqual(self.run_task(script, "--rework", "0", task="TASK.md"), 4, self.out)
        self.assertIn("ticked by you", self.out)
        self.put("TASK.md", "# A goal\n\n## Steps\n- [ ] Write notes.txt with the word ok\n- [ ] Write b.txt\n  check: `grep -q ok b.txt`\n- [ ] Look at b.txt\n  check: `test -s b.txt`\n")
        self.assertNotIn("(done) Write notes.txt", self.cli("run", "TASK.md", *self.options("--dry-run"))[1])
        self.assertEqual(self.run_task(script, "--rework", "0", task="TASK.md"), 4, self.out)
        self.assertNotIn("ticked by you", self.out)
        self.assertEqual(self.there("notes.txt"), [True])

    @proves("P371")
    def test_a_finished_step_with_a_check_is_looked_at_again_and_its_files_can_be_repaired(self):
        """Before, the last step could write main.py only: that lib.py was made by a step before was forgotten."""
        lib = "def show(x):\n    return x.split(' ')\n"
        self.steps("Write lib.py and main.py | python3 main.py 'a b' | grep -qx 2")
        self.put("more.txt", "2\n")
        main = "import sys\nfrom lib import show\nprint(len(show(sys.argv[1])))\n"

        def script(n, body):
            may = offered(body).get("write_file", {}).get("path", {}).get("enum", ["lib.py"]) if kind(body) == "action" else []
            if step_of(body) == 2 and "lib.py" in may or wants_file(body, "lib.py"):
                return {**WRITE, "path": "lib.py", "content": lib.replace("' '", "") if step_of(body) == 2 else lib}
            return {**WRITE, "path": "main.py", "content": main}
        self.assertEqual(self.run_task(script, "--rework", "0", task="TASK.md"), 0, self.out)
        self.steps("Write lib.py and main.py | python3 main.py 'a b' | grep -qx 2\nTry main.py and repair what is not right | python3 main.py 'a  b' | grep -qx 2")
        self.assertEqual(self.run_task(script, "--rework", "0", "--attempts", "1", task="TASK.md"), 0, self.out)
        self.put("main.py", "print(3)\n")                                                                        # changed by hand: its check says so
        self.steps("Write lib.py and main.py | python3 main.py 'a b' | grep -qx 2\nWrite c.txt | test -s c.txt")
        self.assertEqual(self.run_task(lambda n, body: {**WRITE, "path": "c.txt"} if step_of(body) == 2 else {**WRITE, "path": "main.py", "content": main}, task="TASK.md"), 0, self.out)
        self.assertEqual(self.text("main.py"), main)


class LongWaits(Case):
    @proves("P15")
    def test_a_step_on_which_the_worker_dies_eight_times_is_given_up(self):
        self.asks_first()
        self.in_minutes_or_with(max_wait=0.1, poll=0.1)
        self.steps("write c.txt | test -s c.txt\nwrite b.txt | test -s b.txt")

        def script(n, body):
            if step_of(body) == 2:
                return {**WRITE, "path": "b.txt"}
            if n:
                os.kill(self.worker_pid(), signal.SIGKILL)
            return LOOK
        self.assertEqual(self.run_task(script, "--hours", "0.3", task="TASK.md", limit=600), 5, self.out)
        self.assertEqual((len(self.journal("worker_restart")), self.journal("settled")[0]["step"], self.there("b.txt")), (8, 1, [True]))

    @proves("P19")
    def test_a_request_that_always_breaks_the_server_is_not_sent_for_ever(self):
        self.in_minutes_or_with(second=0.05)
        self.assertEqual(self.run_task(lambda n, body: ("http", 500) if n < 8 else WRITE, "--hours", "0.2", limit=500), 0, self.out)
        self.assertEqual((len(self.journal("server_error")), len(self.journal("request_given_up"))), (8, 1))
        self.assertEqual(self.journal("no_action")[0]["cut"], "server")


if __name__ == "__main__":
    unittest.main()
