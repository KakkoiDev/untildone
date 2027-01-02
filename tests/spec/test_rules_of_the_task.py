"""The look at the rules of the task after the example is right (P201): what a person takes for granted of it."""
import hashlib
import json
import os
import re
import signal
import threading

import time

from harness import WRITE, Case, aside_from, kind, proves, wants_file

RULE = "It may still break this rule of the task:\n"
TASK = "`python3 show.py WORDS` shows words. example.out is what is printed for `bash example.sh`.\n\n- It prints each word once.\n- The words are sorted.\n- Each word is on a line of its own."
PLAIN = "import sys\nprint(*sorted(sys.argv[1:]), sep='\\n')\n"             # right for the example, and breaks the first rule
ONCE = "import sys\nprint(*sorted(set(sys.argv[1:])), sep='\\n')\n"
BROKEN = "print('words')\n"
UNREADABLE = {"case": "a file", "files": [], "commands": [["cat", "gone.txt"]], "must_print": ["c"]}
TWICE = {"case": "a word twice", "files": [], "commands": [["python3", "show.py", "c", "c"]], "must_print": ["c"]}
SMALL = ("`python3 show.py FILE` shows words. A line of FILE is one word in small letters. example.out is what is printed for `bash example.sh`.\n\n"
         "- It prints each word once.\n- The words are sorted.\n- Each word is on a line of its own.")
OPTIONS = ("--ctx", "16384", "--rework", "0", "--hours", "0.1")
NO_CASE = "UNPROVEN: every check passes, but no case could be run for "     # the first line when all that is open is rules without a case (P718)


class Rules(Case):
    def writer(self, case, first=PLAIN, repair=ONCE, before=lambda: None):
        """case(rule): the case of the model for a rule. It writes `first`, and `repair` when it is asked to repair what a case found."""
        self.put("example.sh", "python3 show.py a b\n")
        self.put("example.out", "a\nb\n")

        def script(n, body):
            text = body["messages"][-1]["content"]
            if RULE in text:
                before()
                return case(text.split(RULE)[1].split("\n")[0])
            if "What must command" in text:
                return {"because": "each word once", "prints": ["c"]}
            if "What does each command print" in text:
                return {"1": {"command": "x", "because": "it is so", "prints": ["c"]}}
            if kind(body) == "plan":
                return {"steps": [{"asked": "shows words", "file": "show.py", "do": "Show the words", "contains": ["print"]}]}
            if kind(body) == "action" or wants_file(body):
                return {**WRITE, "path": "show.py", "content": repair if "do not hold yet" in str(body["messages"]) else first}
            return {"command": "none", "file": "none"}
        return script

    def asked(self):
        return sum(RULE in r["messages"][-1]["content"] for r in self.requests)

    def left(self):
        return sorted(p.name for p in self.root.iterdir() if p.name != ".untildone")

    def no_case(self, got, was=0):
        """A run whose checks all pass and that has rules for which no case could be run is UNPROVEN, exit code 4, since 2027-01-03 (P718, the rule
        `untried-counts`). These tests asserted SUCCESS and 0 for it. was: what the test expected before; a run that was 4 or 5 for another reason
        still is, and its first line is about that reason."""
        self.assertEqual(got, 4 if was == 0 else was, self.out)
        self.assertEqual(self.out.startswith(NO_CASE), was == 0, self.out)

    @proves("P655", "P330")
    @aside_from("beside-lists")
    def test_what_was_not_tried_is_still_said_after_a_repair_and_in_a_second_run(self):
        """The last look was taken again and forgot the rules: SUCCESS, and nothing said that two of three had never been tried."""
        script = self.writer(lambda rule: TWICE if "once" in rule else UNREADABLE)
        self.no_case(self.run_task(script, *OPTIONS, task=TASK, check=""))
        self.assertEqual(self.text("show.py"), ONCE, self.out)
        said = "NOT TRIED: no case could be run for 2 of the 3 rules"
        self.assertEqual(self.out.count(said), 1, self.out)
        asked = self.asked()
        for _ in range(2):
            self.no_case(self.cli("run", *self.options(*OPTIONS))[0])
            self.assertEqual((self.out.count(said), self.out.count("rules in the task, each with a case"), self.asked()), (1, 1, asked), self.out)
        self.cli("rework", "print nothing for no words", "--check", "python3 show.py c | grep -q c", *self.options(*OPTIONS))
        self.assertIn("WHAT WAS TESTED", self.out)
        self.assertNotIn("rules in the task", self.out)                       # they were tried on the program from before these words

    @proves("P655", "P330")
    def test_what_a_rule_had_broken_is_not_said_as_if_it_were_so_still(self):
        """Real: a SUCCESS whose report said "so the program prints the wrong average". It had, until it was repaired."""
        self.no_case(self.run_task(self.writer(lambda rule: TWICE if "once" in rule else UNREADABLE), *OPTIONS, task=TASK, check=""))
        self.assertEqual(self.text("show.py"), ONCE, self.out)
        line = [line for line in self.out.splitlines() if "rules in the task, each with a case" in line][0]
        self.assertRegex(line, r"thought up\. Not right at first, and right now: .*rule-1\.sh")

    @proves("P655", "P234")
    @aside_from("beside-lists")
    def test_a_rule_whose_first_case_was_judged_is_not_called_untried(self):
        """The program was right for the first case of a rule, the second one was no case, and the first was judged: it held. The report said of this
        rule that no case could be run for it."""
        plain = {"case": "two words", "files": [], "commands": [["python3", "show.py", "c"]], "must_print": ["c"]}
        cases = []

        def case(rule):
            cases.append(rule)
            return {**plain, "must_print": []} if cases.count(rule) > 1 else plain
        self.assertEqual(self.run_task(self.writer(case, first=ONCE), *OPTIONS, task=TASK, check=""), 0, self.out)
        self.assertEqual(len(cases), 6, self.out)
        held = {e["rule"] for e in self.journal("rule_tried") if e["why"] == "holds"}
        self.assertEqual(len(held), 3, self.out)
        self.assertIn("3 of the 3 rules in the task, each with a case", self.out)
        self.assertNotIn("NOT TRIED", self.out)

    @proves("P1088", "P718")
    def test_rules_that_were_never_tried_are_not_forgotten_over_the_words_of_a_rework(self):
        """The look was killed twice, so the run was UNPROVEN. One sentence of the person about something else, and it was a SUCCESS: the program
        broke a rule that nobody had ever tried."""
        killed = []

        def kills():
            if len(killed) < 2 and self.worker_pid() not in killed:
                killed.append(self.worker_pid())
                os.kill(killed[-1], signal.SIGKILL)
        for off in "", "said-since":
            with self.subTest(off=off):
                self.tearDown()
                self.setUp()
                killed.clear()
                self.env["UNTILDONE_WITHOUT"] = off
                script = self.writer(lambda rule: TWICE, before=kills)
                self.assertEqual(self.run_task(script, *OPTIONS, task=TASK, check=""), 4, self.out)
                self.assertIn("The rules of the task were NOT tried", self.out)
                self.assertEqual(self.text("show.py"), PLAIN)
                self.assertEqual(self.cli("rework", "print nothing for no words", "--check", "python3 show.py c | grep -q c", *self.options(*OPTIONS))[0], 0, self.out)
                self.assertEqual(self.text("show.py"), ONCE, self.out)
                asked = [r["messages"][-1]["content"] for r in self.requests if RULE in r["messages"][-1]["content"]]
                self.assertEqual("print nothing for no words" in asked[-1], not off)                 # what the person said since counts for the case, too

    @proves("P230")
    def test_a_case_that_passes_now_is_not_said_to_be_wrong(self):
        """Two cases in one step: the first is a wrong guess, the second a mistake that was repaired. The report said that neither comes out right."""
        guess = {"case": "two words", "files": [], "commands": [["python3", "show.py", "x", "y"]], "must_print": ["y"]}
        plain = self.writer(lambda rule: TWICE if "sorted" in rule else guess if "once" in rule else UNREADABLE)

        def script(n, body):
            text = body["messages"][-1]["content"]
            if "show.py x y" in text and "What must command" in text:
                return {"because": "the last one", "prints": ["y"]}
            if "show.py x y" in text and "What does each command print" in text:
                return {"1": {"command": "x", "because": "the last one", "prints": ["y"]}}
            return plain(n, body)
        self.assertEqual(self.run_task(script, *OPTIONS, "--effort", "3", task=TASK, check=""), 4, self.out)
        self.assertEqual(self.text("show.py"), ONCE, self.out)
        said = self.out.split("do not come out right: ")[1].split("\n")[0]
        self.assertEqual(said, "rule-1.sh. Look at them yourself.", self.out)
        self.assertRegex(self.out.split("WHAT WAS TESTED")[1], r"Step \d: `bash rule-2.sh` prints what is in rule-2.out")
        self.assertEqual([(s["status"], "rule-1.sh" in s["check"], "rule-2.sh" in s["check"]) for s in self.state()["steps"][1:]], [("settled", True, False), ("done", False, True)])

    @proves("P1095")
    def test_a_repaired_case_is_not_said_to_be_broken_after_the_person_said_yes(self):
        """Real: a SUCCESS after --accept that listed `[x] 3. The example comes out right, but these rules of the task do not hold yet:`."""
        guess = {"case": "two words", "files": [], "commands": [["python3", "show.py", "x", "y"]], "must_print": ["y"]}
        plain = self.writer(lambda rule: TWICE if "sorted" in rule else guess if "once" in rule else UNREADABLE)

        def script(n, body):
            text = body["messages"][-1]["content"]
            if "show.py x y" in text and "What must command" in text:
                return {"because": "the last one", "prints": ["y"]}
            if "show.py x y" in text and "What does each command print" in text:
                return {"1": {"command": "x", "because": "the last one", "prints": ["y"]}}
            return plain(n, body)
        self.model(script)
        self.put("TASK.md", TASK)
        self.cli("queue", "add", "TASK.md")
        run = lambda: self.cli("queue", "run", *self.options(*OPTIONS, "--effort", "3"))[0]
        self.assertEqual(run(), 0, self.out)
        self.assertIn("UNPROVEN", self.out)
        self.assertEqual(self.cli("queue", "rework", "1", "--accept")[0], 0, self.out)
        self.assertEqual(run(), 0, self.out)
        self.assertIn("SUCCESS: every check passes", self.out)
        self.assertRegex(self.out, r"\[x\] \d\. Repair the program for cases that the model thought up: rule-2\.sh")
        self.assertNotIn("do not hold yet", self.out)

    @proves("P706")
    def test_rules_that_are_not_tried_for_the_size_of_the_program_are_said_to_be_not_tried(self):
        """Half a program cannot be judged. The report said nothing of the rules, and read as if all had been done."""
        large = ONCE + "".join(f"# {hashlib.sha256(str(n).encode()).hexdigest()}\n" for n in range(300))
        script = self.writer(lambda rule: TWICE, first=large)
        self.assertEqual(self.run_task(script, *OPTIONS, task=TASK, check=""), 4, self.out)        # nobody knows whether they hold (P718)
        self.assertEqual(self.asked(), 0)
        self.assertIn("The rules of the task were NOT tried", self.out)

    @proves("P718", "P702")
    def test_the_verdict_does_not_hang_on_whether_the_reason_is_named(self):
        """With `says-untried` off alone the line was missing by which the verdict knew it: SUCCESS, and not a word that no rule was tried."""
        for off in ("", "says-untried"):
            with self.subTest(off=off):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                script = self.writer(lambda rule: TWICE)
                self.assertEqual(self.run_task(script, "--ctx", "8192", "--rework", "0", "--hours", "0.1", task=TASK, check=""), 4, self.out)
                self.assertIn("the rules of the task were not tried", self.out)
                self.assertEqual("The rules of the task were NOT tried: that needs" in self.out, not off, self.out)
                self.assertIn("untildone run --ctx 16384", self.out)

    @proves("P706")
    def test_rules_that_are_not_tried_for_want_of_time_are_said_to_be_not_tried(self):
        """Between 90 and 120 seconds were left: the other input was tried, the rules were not, and the report did not say so."""
        script = self.writer(lambda rule: TWICE)
        self.assertEqual(self.run_task(script, *OPTIONS, "--hours", "0.032", task=TASK, check=""), 4, self.out)
        self.assertEqual(self.asked(), 0)
        self.assertIn("The rules of the task were NOT tried: there was not enough time", self.out)
        self.assertEqual(self.cli("run", *self.options(*OPTIONS))[0], 0, self.out)       # with time for them they are tried
        self.assertEqual((self.text("show.py"), "NOT tried" in self.out), (ONCE, False), self.out)

    @proves("P58", "P718")
    def test_a_task_of_the_line_whose_share_of_the_time_ended_before_its_rules_were_tried_goes_on_later(self):
        """The line had all night, and the project stayed UNPROVEN because its hour was over two minutes after the program was finished."""
        write = self.writer(lambda rule: TWICE)
        slow = []

        def script(n, body):
            if wants_file(body) and not slow:
                slow.append(time.sleep(81))                                    # of 198 seconds fewer than the 120 are left that the look at the rules needs
            return write(n, body)
        self.model(script)
        self.put("TASK.md", TASK)
        self.assertEqual(self.cli("queue", "add", "TASK.md")[0], 0, self.out)
        share = ("--slice", "0.055", "--first-token-seconds", "60", "--turn-seconds", "60", "--idle-seconds", "60")
        self.assertEqual(self.cli("queue", "run", *[o for o in self.options("--ctx", "16384", "--rework", "0") if o not in ("--hours", "0.03")], *share, limit=400)[0], 0, self.out)
        row = json.loads((self.base / "line/queue.json").read_text())[0]
        self.assertEqual((row["status"], row["result"], row["rounds"]), ("finished", "done, every check passed", 1), self.out)
        self.assertEqual(self.text("show.py"), ONCE, self.out)                 # the look found what the example did not reach

    @proves("P58")

    def killed_there(self, times, pid, *command):
        """A run that is killed `times` times while the rules are tried; `pid()` is whom to kill. Gives its exit code."""
        killed = []

        def before():
            if len(killed) < times:
                killed.append(pid())
                os.kill(killed[-1], signal.SIGKILL)
                time.sleep(1)
        self.model(self.writer(lambda rule: TWICE, before=before))
        return self.cli(*command, *self.options(*OPTIONS), limit=200)[0]

    @proves("P291")
    def test_a_look_at_the_rules_that_was_interrupted_twice_is_taken_by_the_next_run(self):
        """The report said "To have the rules tried: untildone run", and that run did nothing, however often it was typed."""
        self.assertEqual(self.killed_there(2, self.worker_pid, "run", TASK), 4, self.out)
        self.assertIn("The rules of the task were NOT tried: the run was interrupted there twice", self.out)
        self.assertRegex(self.out, "To have the rules tried: +untildone run")
        self.assertEqual(self.text("show.py"), PLAIN)
        self.assertEqual(self.cli("run", *self.options(*OPTIONS))[0], 0, self.out)
        self.assertEqual((self.text("show.py"), "NOT tried" in self.out), (ONCE, False), self.out)

    @proves("P93")
    def test_a_run_that_is_killed_in_the_look_at_the_rules_is_not_called_one_that_could_not_run(self):
        """The turns do not grow in that look, which takes the longest of all on a slow machine."""
        pid, killed = lambda: int((self.root / ".untildone/lock").read_text()), []

        def before():
            if len(killed) in (1, 2):
                killed.append(pid())
                os.kill(killed[-1], signal.SIGKILL)
                time.sleep(1)
        self.model(self.writer(lambda rule: TWICE, before=before))
        self.put("TASK.md", TASK)
        self.put("example.sh", "sleep 0.4\npython3 show.py a b\n")
        self.cli("queue", "add", "TASK.md")
        runner = self.start("queue", "run", *self.options(*OPTIONS))
        self.wait_for(lambda: self.journal("step_done"))                       # once before the look, while the example is run again, and twice in it
        killed.append(pid())
        os.kill(killed[-1], signal.SIGKILL)
        self.assertEqual(self.ended(runner, 240), 0)
        row = json.loads((self.base / "line/queue.json").read_text())[0]
        self.assertEqual((len(killed), row["status"]), (3, "finished"), row)
        self.assertEqual(self.text("show.py"), ONCE)                           # and the look came to its end

    @proves("P1095")
    def test_who_says_that_the_result_is_right_says_that_the_open_cases_are_wrong(self):
        """The person had looked and said so with --accept: the run began again and ended with the same UNPROVEN, over the same case."""
        for off, result in (("", "done, every check passed"), ("yes-counts", "finished, not proven")):
            with self.subTest(off=off):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                self.model(self.writer(lambda rule: TWICE if "once" in rule else UNREADABLE, repair=PLAIN))
                self.put("TASK.md", TASK)
                self.cli("queue", "add", "TASK.md")
                run = lambda: self.cli("queue", "run", *self.options(*OPTIONS, "--effort", "3"))[0]
                row = lambda: json.loads((self.base / "line/queue.json").read_text())[0]
                self.assertEqual(run(), 0, self.out)
                self.assertIn("they do not come out right: rule-1.sh", row()["result"])
                self.assertEqual(self.cli("queue", "rework", "1", "--accept")[0], 0, self.out)
                self.assertEqual(run(), 0, self.out)
                self.assertTrue(row()["result"].startswith(result), row())
                self.assertEqual("You said that the result is right, so these cases do not count: rule-1.sh" in self.out, not off, self.out)
                self.assertEqual(self.text("show.py"), PLAIN)
                self.assertEqual(self.cli("queue", "rework", "1", "--accept")[0], 3, self.out)        # nothing waits for a yes any more

    @proves("P58")
    def test_a_share_of_the_time_that_is_always_too_short_for_the_rules_does_not_go_round_for_ever(self):
        self.model(self.writer(lambda rule: TWICE))
        self.put("TASK.md", TASK)
        self.cli("queue", "add", "TASK.md")
        self.assertEqual(self.cli("queue", "run", *self.options("--ctx", "16384", "--rework", "0", "--hours", "0.032"), limit=200)[0], 0, self.out)
        row = json.loads((self.base / "line/queue.json").read_text())[0]
        self.assertEqual((row["status"], row["rounds"], self.asked()), ("finished", 1, 0), self.out)
        self.assertIn("not proven", row["result"])

    @proves("P229")
    def test_the_files_of_a_case_do_not_stay_in_the_folder_of_the_person(self):
        case = {"case": "words from a file", "files": [{"name": "data/words.txt", "content": "c c"}],
                "commands": [["cat", "data/words.txt"], ["python3", "show.py", "c", "c"]], "must_print": ["c c", "c"]}
        for repairs, there in ((ONCE, ["rule-1.out", "rule-1.sh"]), (None, [])):
            with self.subTest(stands=bool(repairs)):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = "unseen-program,hinted"
                script = self.writer(lambda rule: case if repairs and "once" in rule else UNREADABLE, first=ONCE if not repairs else PLAIN)

                def judged(n, body):
                    text = body["messages"][-1]["content"]
                    if "Two programs were written for this task" in text:
                        return {"because": "once", "right": "A" if text.split("A printed:\n")[1].split("\n\nB printed:")[0].endswith("c c\nc") else "B"}
                    return script(n, body)
                self.no_case(self.run_task(judged, *OPTIONS, task=TASK, check=""))
                self.assertEqual(self.left(), sorted(["a.txt", "example.out", "example.sh", "show.py", *there]), self.out)

    @proves("P229")
    def test_a_case_without_a_folder_for_its_copy_does_nothing_to_the_files_of_the_person(self):
        """`mktemp` failed (a full disk, a TMPDIR that is not there), `cd ""` stayed in the project, and the case emptied a folder of the person."""
        case = {"case": "words from a file", "files": [{"name": "data/words.txt", "content": "c c"}],
                "commands": [["cat", "data/words.txt"], ["python3", "show.py", "c", "c"]], "must_print": ["c c", "c"]}
        self.put("data/mine.txt", "my own words\n")
        (self.base / "bin").mkdir()
        (self.base / "bin/mktemp").write_text("#!/bin/sh\necho 'mktemp: No space left on device' >&2\nexit 1\n")
        (self.base / "bin/mktemp").chmod(0o755)
        self.env["PATH"] = f"{self.base / 'bin'}:{self.env['PATH']}"
        self.run_task(self.writer(lambda rule: case), *OPTIONS, task=TASK, check="")
        self.assertTrue(self.journal("rule_tried"), self.out)
        self.assertEqual(sorted(p.name for p in (self.root / "data").iterdir()), ["mine.txt"], self.out)

    @proves("P229")
    def test_a_case_does_not_write_through_a_link_into_a_file_outside(self):
        theirs, folder = self.base / "theirs.txt", self.base / "shared"
        theirs.write_text("my own words\n")
        folder.mkdir()
        (folder / "b.txt").write_text("my own words\n")
        (self.root / "words.txt").symlink_to(theirs)
        (self.root / "near.txt").symlink_to("../theirs.txt")
        (self.root / "shared").symlink_to(folder)
        add = "import sys\nfor name in ('near.txt', 'shared/b.txt'):\n    assert 'own' in open(name).read()\n    open(name, 'a').write(sys.argv[1])\n"
        self.put("add.py", add)
        case = {"case": "words from a file", "files": [{"name": "words.txt", "content": "c c"}],
                "commands": [["cat", "words.txt"], ["python3", "add.py", "x"], ["python3", "show.py", "c", "c"]], "must_print": ["c c", "", "c"]}
        self.run_task(self.writer(lambda rule: case), *OPTIONS, task=TASK, check="")
        self.assertTrue(self.journal("rule_tried"), self.out)
        self.assertEqual([theirs.read_text(), (folder / "b.txt").read_text()], ["my own words\n"] * 2, self.out)
        self.assertNotIn("Error", str([r["got"] for r in self.journal("rule_tried")]))

    @proves("P230")
    def test_a_repair_of_a_guess_that_breaks_the_example_is_not_what_is_left(self):
        """The tries are over in the middle of the repair: the program that did its example is there again, and the run is not FAILED."""
        for attempts in (("--attempts", "1"), ()):
            with self.subTest(attempts=attempts):
                self.tearDown()
                self.setUp()
                script = self.writer(lambda rule: TWICE if "once" in rule else UNREADABLE, repair=BROKEN)
                self.assertEqual(self.run_task(script, *OPTIONS, "--effort", "3", "--turns", "3", *attempts, task=TASK, check=""), 4, self.out)
                self.assertTrue(self.journal("attempt")[1:], self.out)
                self.assertEqual(self.text("show.py"), PLAIN, self.out)

    def judges(self, program, case, right):
        """A model that writes this program and, when asked what the last command must print, knows it: right, as far as the form has room for it."""
        whole = self.writer(lambda rule: case, first=program, repair=program)

        def script(n, body):
            form = body.get("response_format") or {}
            prints = re.search(r'"prints": ({.*?"maxItems": \d+})', json.dumps(form))
            if "What must command" not in body["messages"][-1]["content"] and "What does each command print" not in body["messages"][-1]["content"]:
                return whole(n, body)
            room = json.loads(prints[1] + "}" * (prints[1].count("{") - prints[1].count("}")))
            said = {"because": "the task says so", "prints": [row[:room["items"]["maxLength"]] for row in right][:room["maxItems"]]}
            return said if "What must command" in body["messages"][-1]["content"] else {str(len(case["commands"])): {"command": "x", **said}}
        return script

    def doubting(self, case, first, repair, value, sentence="A line of FILE is one word in small letters.", prints=None):
        """A model that thinks. It calls `value` something that the task rules out, and says what the last command must print as the case does."""
        now = {}
        plain = self.writer(None, first=first, repair=repair)
        self.put("words.txt", "b\na\n")
        self.put("example.sh", "python3 show.py words.txt\n")

        def script(n, body):
            text = body["messages"][-1]["content"]
            if RULE in text:
                now["case"] = case(text.split(RULE)[1].split("\n")[0], text)
                return now["case"]
            if "Does something go in here that the TASK rules out" in text:
                return {"says": sentence, "has": value, "compare": "in small letters: no", "ruled_out": "yes" if value in text.split("A tester wrote")[1] else "no"}
            if "What must command" in text or "What does each command print" in text:
                said = {"because": "the task says so", "prints": prints(text) if prints else now["case"]["must_print"]}
                return said if "What must command" in text else {"1": {"command": "x", **said}}
            return plain(n, body)
        return script

    @proves("P1101")
    def test_when_two_answers_do_not_agree_the_program_is_not_right_for_that(self):
        """Real: `return` by somebody who is no member had to print "error: not lent". One answer said so, the other said what the program printed.
        That counted as right, and the library with that mistake was a SUCCESS."""
        for name, off, third, code, left in (("the third finds the mistake", "", ["c"], 0, ONCE), ("the third finds the program right", "", ["c", "c"], 0, PLAIN),
                                             ("the third says something else", "", ["c c c"], 4, PLAIN), ("without the rule", "third-judge", None, 0, PLAIN)):
            with self.subTest(name):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                whole, asked = self.writer(lambda rule: TWICE if "once" in rule else UNREADABLE), []

                def script(n, body):
                    text = body["messages"][-1]["content"]
                    if "Two readers of the TASK do not agree" in text:
                        asked.append(text)
                        return {"because": "it prints each word once", "prints": third}
                    if "What must command" in text:                   # each time what A prints
                        return {"because": "what A says", "prints": text.split("A prints:\n")[1].split("\n\nB prints:")[0].split("\n")}
                    return whole(n, body)
                self.no_case(self.run_task(script, *OPTIONS, task=TASK, check=""), code)
                self.assertEqual((self.text("show.py"), len(asked)), (left, 0 if off else 1), self.out)
                self.assertEqual("it is not clear from the task what must be printed there" in self.out, code == 4, self.out)
                self.assertEqual(bool(self.journal("case_open")), code == 4)
                if code == 4:
                    self.assertEqual(self.text("rule-1.out").strip(), "c")

    def said_of(self, first, case, decided, blind, third=None, off="", task=TASK, repair=ONCE):
        """One run. decided(number, times): what is said of this command for so many times; blind(times): of each command without the program;
        third: what the third reader says. A text is an answer that is none. Gives the exit code."""
        self.tearDown()
        self.setUp()
        self.env["UNTILDONE_WITHOUT"] = off
        whole, times = self.writer(case if callable(case) else lambda rule: case if "once" in rule else UNREADABLE, first=first, repair=repair), {}
        answer = lambda said: said if isinstance(said, str) else {"because": "the task says so", "prints": said}

        def script(n, body):
            text = body["messages"][-1]["content"]
            if "Two readers of the TASK do not agree" in text:
                times["third"] = times.get("third", 0) + 1
                return answer(third)
            number = re.search(r"What must command (\d+)", text)
            if number:
                times[number[1]] = times.get(number[1], 0) + 1
                return answer(decided(int(number[1]), times[number[1]]))
            if "What does each command print" in text:
                times["blind"] = times.get("blind", 0) + 1
                said = blind(times["blind"])
                return said if isinstance(said, str) else {k: {"command": "x", "because": "it is so", "prints": v} for k, v in said.items()}
            return whole(n, body)
        code = self.run_task(script, *OPTIONS, "--effort", "3", task=task, check="")
        self.times = times
        return code

    @proves("P1116")
    @aside_from("beside-lists")
    def test_an_answer_that_did_not_come_does_not_make_a_program_right(self):
        """One of the two answers was cut off in its middle. One answer alone was not two that agree, and that counted as "the program is right"."""
        cut, seen = '{"because": "each word is shown on', {**TWICE, "must_print": ["c", "c"]}
        full = ["c"] * 200                                                     # it fills the room that an answer has: nobody knows how it goes on
        one = lambda *said: lambda number, times: said[(times - 1) % len(said)]
        blind, nobody = lambda times: {"1": ["c"]}, lambda times: cut
        for name, first, case, decided, without, off, code, left in (
                ("one of two never comes", PLAIN, TWICE, lambda number, times: ["c"] if times == 1 else cut, blind, "", 4, PLAIN),
                ("it comes when asked again", PLAIN, TWICE, one(["c"], cut), blind, "", 0, ONCE),
                ("none comes", PLAIN, TWICE, one(cut), blind, "", 4, PLAIN),
                ("each goes on and on", PLAIN, TWICE, one(full), blind, "", 4, PLAIN),
                ("nobody says what is printed", PLAIN, seen, one(["c"]), nobody, "", 4, PLAIN),
                ("a right program, asked again", ONCE, {**TWICE, "must_print": ["c", "c"]}, one(cut, ["c"]), blind, "", 0, ONCE),
                ("without the rule", PLAIN, TWICE, one(["c"], cut), blind, "no-answer", 0, PLAIN)):
            with self.subTest(name):
                self.no_case(self.said_of(first, case, decided, without, off=off), code)
                self.assertEqual(self.text("show.py"), left, self.out)
                self.assertEqual("1 rule of the task was not tried to the end" in self.out, code == 4, self.out)
                self.assertEqual("NOT TRIED to the end (no answer came to what the program must print): 1 of the 3 rules in the task: It prints each word once." in self.out, code == 4, self.out)

    @proves("P1116")
    def test_a_case_without_an_answer_is_remembered_over_a_killed_worker(self):
        """The worker that got no answer was killed at the next rule. The one after it goes on behind the rule, and must know that nobody judged it."""
        killed = []

        def case(rule):
            if "sorted" in rule and not killed:
                killed.append(self.worker_pid())
                os.kill(killed[-1], signal.SIGKILL)
            return TWICE if "once" in rule else UNREADABLE
        self.assertEqual(self.said_of(PLAIN, case, lambda number, times: "no form", lambda times: {"1": ["c"]}), 4, self.out)
        self.assertEqual((len(killed), len(self.journal("worker_start"))), (1, 2), self.out)
        self.assertIn("1 rule of the task was not tried to the end", self.out)

    @proves("P1117")
    def test_two_answers_against_the_program_that_differ_do_not_make_it_right(self):
        """Both said that the program is wrong, one of them with another word in its answer. They did not agree, so the program was right: SUCCESS."""
        blind = lambda times: {"1": ["c"]}
        for name, first, said, third, off, code, left in (
                ("both against it, the third finds the mistake", PLAIN, (["c"], ["c once"]), ["c"], "", 0, ONCE),
                ("both against it, the third says something else", PLAIN, (["c"], ["c once"]), ["one c"], "", 4, PLAIN),
                ("both against it, the third for it", PLAIN, (["c"], ["c once"]), ["c", "c"], "", 4, PLAIN),
                ("one for it, one says what nobody had said", PLAIN, (["c", "c"], ["c once"]), ["one c"], "", 4, PLAIN),
                ("one for it, and the third as well", ONCE, (["c"], ["c once"]), ["c"], "", 0, ONCE),
                ("without the rule", PLAIN, (["c"], ["c once"]), None, "any-two-answers", 0, PLAIN)):
            with self.subTest(name):
                case = TWICE if first is PLAIN else {**TWICE, "must_print": ["c", "c"]}
                self.no_case(self.said_of(first, case, lambda number, times: said[(times - 1) % 2], blind, third, off), code)
                self.assertEqual((self.text("show.py"), self.times.get("third", 0)), (left, 0 if off else 1), self.out)
                self.assertEqual(bool(self.journal("case_open")), code == 4, self.out)
                self.assertEqual("it is not clear from the task what must be printed there" in self.out, code == 4, self.out)

    @proves("P1118")
    def test_every_command_about_which_somebody_says_something_else_is_asked_about(self):
        """The program was right for the three commands that were asked about, and that was the end of the case. The mistake was in the fourth."""
        show = lambda *words: ["python3", "show.py", *words]
        calls = [show("a"), show("b"), show("d"), show("c", "c")]
        prints = {1: ["a"], 2: ["b"], 3: ["d"], 4: ["c"]}
        case = {"case": "a word twice, at last", "files": [], "commands": calls, "must_print": ["a", "b", "d", "c", "c"]}
        named = {**case, "must_print": ["word a", "b", "d", "c"]}              # wrong about the first command, and right about the last
        others = lambda times: {"1": ["1 a"], "2": ["2 b"], "3": ["3 d"], "4": ["c"]}
        known = lambda times: {"1": ["a"], "2": ["b"], "3": ["d"], "4": ["c"]}
        apart = lambda times: {"1": ["a"], "2": ["b"], "3": ["d"], "4": [["c"], ["c."], ["c", "c"]][(times - 1) % 3]}    # two of three say that it is wrong
        for name, case, blind in (("the fourth", case, others), ("after the one that the case names", named, known), ("two that differ", case, apart)):
            for first, off, left in ((PLAIN, "", ONCE), (PLAIN, "every-suspect", PLAIN), (ONCE, "", ONCE)):
                with self.subTest(name, off=off, right=first is ONCE):
                    mine = case if first is PLAIN else {**case, "must_print": [*case["must_print"][:3], "c", "c"][:4 if case is not named else 5]}
                    self.no_case(self.said_of(first, mine, lambda number, times: prints[number], blind, off=off))
                    self.assertEqual(self.text("show.py"), left, self.journal("rule_tried"))

    @proves("P725")
    @aside_from("beside-lists")
    def test_a_first_case_that_nobody_judged_is_not_forgotten_for_the_second(self):
        """The first case of a rule showed nothing and was to be judged later, the second could not be run, and three other rules were broken: then the
        look was over. The rule was called one without a case, nobody came back to it, and the program that broke it was a SUCCESS."""
        task = TASK.split("- ")[0] + "- Each word is shown once.\n- The word one is gone.\n- The word two is gone.\n- The word three is gone.\n"
        gone = "import sys\nprint(*sorted(w for w in sys.argv[1:] if w not in ('one', 'two', 'three')), sep='\\n')\n"
        right = gone.replace("sorted(", "sorted({").replace("))", ")})")
        asked = []

        def case(rule):
            if "once" not in rule:
                return {"case": "a word", "files": [], "commands": [["python3", "show.py", rule.split()[2], "c"]], "must_print": ["c"]}
            asked.append(rule)
            return {**TWICE, "must_print": ["c", "c"]} if len(asked) % 2 else UNREADABLE
        plain = self.writer(case, repair=gone)

        def script(n, body):
            said = str(body["messages"])
            if RULE not in said and "do not hold yet" in said and "Each word is shown once. (rule-" in said and (kind(body) == "action" or wants_file(body)):
                return {**WRITE, "path": "show.py", "content": right}
            return plain(n, body)
        self.assertEqual(self.run_task(script, *OPTIONS, task=task, check=""), 0, self.out)
        self.assertEqual(self.text("show.py"), right, (self.out, self.journal("rule_tried")))
        self.assertNotIn("NOT TRIED", self.out)

    @proves("P754")
    def test_what_the_program_itself_calls_an_error_is_not_ruled_out(self):
        """Real: `return` with a bad date said "error: bad date" and entered it. The case that found this was doubted, and the mistake stayed."""
        refuses = "import sys\nwords = open(sys.argv[1]).read().split()\nfor w in words:\n    if w != w.lower():\n        print('error: bad word', w)\n"
        wrong, right = refuses + "print(*sorted(set(words)), sep='\\n')\n", refuses + "print(*sorted({w for w in words if w == w.lower()}), sep='\\n')\n"
        case = {"case": "a capital", "files": [{"name": "in.txt", "content": "B\na\n"}], "commands": [["python3", "show.py", "in.txt"]], "must_print": ["error: bad word B", "a"]}
        for off, code, left in (("", 0, right), ("own-refusal", 4, wrong)):
            with self.subTest(off=off):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                self.assertEqual(self.run_task(self.doubting(lambda rule, text: case, wrong, right, "B"), *OPTIONS, "--effort", "3", "--think", "on", task=SMALL, check=""), code, self.out)
                self.assertEqual(self.text("show.py"), left, self.out)
                self.assertEqual(bool(self.journal("case_doubted")), bool(off))

    @proves("P913")
    def test_what_cannot_be_seen_is_not_lost_when_a_case_is_judged(self):
        """Real: a form feed in a line. Who judged the case did not see it, said that `ab` must be printed, and the right program was changed until
        it deleted every form feed. The run ended as SUCCESS."""
        task = ("`python3 show.py FILE` shows the lines of FILE. example.out is what is printed for `bash example.sh`.\n\n"
                "- It prints each line once.\n- The lines are sorted.\n- Each line is printed as it is.")
        right = "import sys\nprint(*sorted(set(open(sys.argv[1], newline='').read().strip('\\n').split('\\n'))), sep='\\n')\n"
        splits, drops = right.replace("split('\\n')", "splitlines()"), right.replace(".strip(", ".replace('\\f', '').replace('\\u2028', '').strip(")
        for sign in ("\f", "\u2028"):
            case = {"case": "a sign in a line", "files": [{"name": "in.txt", "content": f"a{sign}b\nc\n"}], "commands": [["python3", "show.py", "in.txt"]], "must_print": [f"a{sign}b", "c"]}
            judge = lambda text: [f"a\\u{ord(sign):04x}b" if f"a\\u{ord(sign):04x}b" in text else "ab", "c"]
            for name, off, first, repair, left in (("a mistake is found", "", splits, right, right), ("what is right stays", "", right, drops, right),
                                                   ("without the rule", "unseen-signs", right, drops, drops)):
                with self.subTest(name, sign=sign):
                    self.tearDown()
                    self.setUp()
                    self.env["UNTILDONE_WITHOUT"] = off + ",plain-input"            # with it nobody is asked about a sign that nobody types
                    script = self.doubting(lambda rule, text: case, first, repair, "nothing like it", prints=judge)
                    self.assertEqual(self.run_task(script, *OPTIONS, "--effort", "3", task=task, check=""), 0, self.out)
                    self.assertEqual(self.text("show.py"), left, self.out)
    @proves("P759")
    def test_what_the_task_has_an_answer_for_is_not_ruled_out(self):
        """Real: "when the copies are no whole number, it prints `error: line N`", and the case with such copies was doubted for that very sentence."""
        sentence = "When a word of FILE has capital letters, nothing else is printed but `error: line N`, with the number of the first such line"
        task = SMALL.replace("A line of FILE is one word in small letters.", sentence + ".")
        self.assertIn(sentence, task)
        wrong = "import sys\nprint(*sorted(set(open(sys.argv[1]).read().split())), sep='\\n')\n"
        right = "import sys\nwords = open(sys.argv[1]).read().split('\\n')\nbad = [n for n, w in enumerate(words, 1) if w != w.lower()]\n" \
                "print(*([f'error: line {bad[0]}'] if bad else sorted({w for w in words if w})), sep='\\n')\n"
        case = {"case": "a capital", "files": [{"name": "in.txt", "content": "a\nB\n"}], "commands": [["python3", "show.py", "in.txt"]], "must_print": ["error: line 2"]}
        for off, code, left in (("", 0, right), ("told-refusal", 4, wrong)):
            with self.subTest(off=off):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                script = self.doubting(lambda rule, text: case, wrong, right, "B", sentence=sentence.replace("`", ""))
                self.assertEqual(self.run_task(script, *OPTIONS, "--effort", "3", "--think", "on", task=task, check=""), code, self.out)
                self.assertEqual(self.text("show.py"), left, self.out)
                self.assertEqual(bool(self.journal("case_doubted")), bool(off))

    @proves("P1100")
    def test_what_nobody_would_type_is_no_case(self):
        """Real: for 9223372036854775808 copies of a book, right programs kept the number of copies as text from then on."""
        def case(word):
            return {"case": "a word twice", "files": [], "commands": [["python3", "show.py", word, word]], "must_print": [word]}
        huge = "9223372036854775808"
        for off, stubborn in (("", False), ("", True), ("plain-input", False)):
            with self.subTest(off=off, stubborn=stubborn):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                told = []

                def script(n, body):
                    text = body["messages"][-1]["content"]
                    if RULE in text:
                        told.append("nobody would type that" in text)
                        return case(huge if stubborn or not told[-1] else "c")
                    return plain(n, body)
                plain = self.writer(None)
                self.run_task(script, *OPTIONS, task=TASK, check="")
                stood = " ".join(e["commands"] for e in self.journal("rule_tried") if e["stands"])
                self.assertEqual((huge in stood, " c c" in stood, any(told)), (bool(off), not off and not stubborn, not off), self.out)
                self.assertEqual(self.text("show.py"), PLAIN if stubborn else ONCE, self.out)

    @proves("P1113")
    @aside_from("beside-lists")
    def test_a_case_that_breaks_the_form_of_the_task_is_none(self):
        """Real: `order 1 Ann Lee 2026-01-15` where the task says `order NUMBER CUSTOMER DATE`, and a customers.csv without its first line. A right shop was UNPROVEN."""
        task = ("`python3 show.py FILE` sums up what was sold. The first line of FILE is `name,count`, and each other line is a name and a whole number. "
                "example.out is what is printed for `bash example.sh`, and sold.csv belongs to it.\n\n"
                "- It prints each name once.\n- The names are sorted.\n- Behind each name stands its sum.")
        sums = ("import sys\nsums = {}\nfor line in open(sys.argv[1]).read().split('\\n')[1:-1]:\n    name, count = line.split(',')\n    sums[name] = sums.get(name, 0) + int(count)\n"
                "for name in sorted(sums):\n    print(name, sums[name])\n")
        last = sums.replace("sums.get(name, 0) + ", "")                          # right for the example, and breaks the third rule
        bent = sums.replace("sums = {}\n", "sums = {}  # bent\n")
        many, headless = ("name,count\ntea, green,2\n", ["tea, green 2"]), ("tea,2\ncup,3\n", ["cup 3", "tea 2"])
        twice, told = ("name,count\ntea,2\ntea,3\n", ["tea 5"]), " For a line that has more than two parts it prints `bad line`."
        for name, (text, must), first, said, off, stands, left in (
                ("a part too many", many, sums, "", "", False, sums), ("a part too many", many, sums, "", "known-form", True, bent),
                ("no first line", headless, sums, "", "", False, sums), ("no first line", headless, sums, "", "known-form", True, bent),
                ("a mistake of the program", twice, last, "", "", True, sums),
                ("the task says what happens then", ("name,count\ntea, green,2\n", ["bad line"]), sums, told, "", True, bent)):
            with self.subTest(name, off=off):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                asked = []
                case = {"case": name, "files": [{"name": "new.csv", "content": text}], "commands": [["python3", "show.py", "new.csv"]], "must_print": must}
                plain = self.writer(lambda rule: case, first=first, repair=sums if first == last else bent)
                self.put("sold.csv", "name,count\ntea,2\ncup,10\n")
                self.put("example.sh", "python3 show.py sold.csv\n")
                self.put("example.out", "cup 10\ntea 2\n")

                def script(n, body):
                    text = body["messages"][-1]["content"]
                    if RULE in text:
                        asked.append("the form that the TASK gives" in text)
                    if "What must command" in text:
                        return {"because": "so it is", "prints": must}
                    if "What does each command print" in text:
                        return {"1": {"command": "x", "because": "so it is", "prints": must}}
                    return plain(n, body)
                self.run_task(script, *OPTIONS, "--effort", "2", task=task + said, check="")
                self.assertEqual(any(e["stands"] for e in self.journal("rule_tried")), stands, self.out)
                self.assertEqual((self.text("show.py"), any(asked)), (left, not stands), self.out)
                if not stands:
                    self.assertIn("NOT TRIED: no case could be run for 3 of the 3 rules", self.out)
                    self.assertTrue(self.out.startswith(NO_CASE), self.out)      # was: SUCCESS (P718)

    @proves("P755")
    def test_a_text_that_is_called_a_database_changes_no_program(self):
        """Real: after such a case the program deleted every file that was no database."""
        right = "import sqlite3, sys\nif sys.argv[1].endswith('.db'):\n    print(len(sqlite3.connect(sys.argv[1]).execute('select * from sqlite_master').fetchall()))\n" \
                "else:\n    print(*sorted(set(open(sys.argv[1]).read().split())), sep='\\n')\n"
        deletes = right.replace("if sys", "import os\nif 'setup' in sys.argv[1]:\n    os.remove(sys.argv[1])\nif sys", 1)
        case = {"case": "an old database", "files": [{"name": "setup.db", "content": "SQLite format 3, and here the database begins\n" * 5}], "commands": [["python3", "show.py", "setup.db"]], "must_print": ["0"]}
        for off, left in (("", right), ("real-data", deletes)):
            with self.subTest(off=off):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = ("self-made,real-data" if off else "self-made")
                told = []

                def made(rule, text):
                    told.append("no real file of its kind" in text)
                    return case
                got = self.run_task(self.doubting(made, right, deletes, "nothing like it"), *OPTIONS, "--effort", "3", "--think", "on", task=SMALL, check="")
                self.no_case(got) if not off else self.assertEqual(got, 0, self.out)        # without real-data the case is run, for every rule
                self.assertEqual((self.text("show.py"), any(told)), (left, not off), self.out)

    @proves("P757")
    def test_a_script_of_the_case_is_judged_command_by_command(self):
        """Real: two cases of a right library expected what their last command prints and left out the rest. Both stood, and the program was to be repaired."""
        right = "import sys\nprint(*sorted(set(open(sys.argv[1]).read().split())), sep='\\n')\n"
        lines = "#!/bin/bash\n\nshow() {\n  python3 show.py \"$1\"\n}\nshow in.txt\nshow on.txt\n"
        files = [{"name": "in.txt", "content": "a\na\n"}, {"name": "on.txt", "content": "z\n"}]
        started = {"case": "a script", "files": [*files, {"name": "try.sh", "content": lines}], "commands": [["bash", "try.sh"]], "must_print": ["z"]}
        # Real: a script was only printed, beside the program, and a right library was worked on for 32 turns because of what "it" printed.
        printed = {"case": "a script", "files": files, "commands": [["printf", "%s", "show() { python3 show.py \"$1\"; }\nshow in.txt\nshow on.txt\n"], ["python3", "show.py", "on.txt"]], "must_print": ["z"]}
        for case, off in ((started, ""), (started, "case-script"), (printed, ""), (printed, "case-script")):
            with self.subTest(off=off, commands=case["commands"]):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                plain = self.doubting(lambda rule, text: case, right, right, "no such value", prints=lambda text: ["z"])

                def script(n, body):                             # who judges knows what each command prints
                    text = body["messages"][-1]["content"]
                    what = lambda command: {"command": command, "because": "the task says so", "prints": {"show in.txt": ["a"], "show on.txt": ["z"]}.get(command, ["z"] if command.endswith("show.py on.txt") else [])}
                    if off or "What must command" not in text and "What does each command print" not in text:
                        return plain(n, body)
                    if "What must command" in text:
                        return {k: v for k, v in what(re.search(r"(?:For command \d+, |must print\.|what command \d+, )`(.*?)`", text, re.S)[1]).items() if k != "command"}
                    shape = body["response_format"]["json_schema"]["schema"]["properties"]
                    return {k: what(v["properties"]["command"]["const"]) for k, v in shape.items()}
                self.assertEqual(self.run_task(script, *OPTIONS, "--effort", "3", "--think", "on", task=SMALL, check=""), 4 if off else 0, self.out)
                self.assertEqual(any(e["stands"] for e in self.journal("rule_tried")), bool(off), self.out)

    @proves("P1140")
    def test_a_sign_of_the_shell_alone_belongs_to_the_command_before(self):
        """Real: the program was started with its output into the file that it was to read, and a right program was UNPROVEN."""
        right = "import sys\nprint(*sorted(set(open(sys.argv[1]).read().split())), sep='\\n')\n"
        case = {"case": "twice", "files": [], "commands": [["printf", "%s", "b\na\nb\n"], [">", "on.txt"], ["python3", "show.py", "on.txt"]], "must_print": ["a", "b"]}
        for off in "", "sign-joined":
            with self.subTest(off=off):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                code = self.run_task(self.doubting(lambda rule, text: case, right, right, "no such value", prints=lambda text: ["a", "b"]), *OPTIONS, "--effort", "3", "--think", "on", task=SMALL, check="")
                self.assertEqual(code, 0, self.out)
                tried = self.journal("rule_tried")                 # without the rule nothing is tried: the program dies of the empty file
                self.assertEqual({e["why"] == "holds" for e in tried}, {not off}, tried)
                self.assertEqual({"printf %s" in e["commands"] and "> on.txt" in e["commands"] for e in tried}, {not off}, tried)

    @proves("P758")
    def test_a_file_that_the_program_makes_itself_is_left_out_of_the_case(self):
        """Real: `printf '' > db` in front of a right program: "no such table: books"."""
        right = "import os, sqlite3, sys\nif sys.argv[1].endswith('.db'):\n    new = not os.path.exists(sys.argv[1])\n    db = sqlite3.connect(sys.argv[1])\n" \
                "    if new:\n        db.execute('create table t (a)')\n    print(len(db.execute('select * from t').fetchall()))\n" \
                "else:\n    words = open(sys.argv[1]).read().split()\n    words[0]\n    print(*sorted(set(words)), sep='\\n')\n"
        for name, off, stands in (("a.db", "", False), ("a.db", "self-made", True), ("new.txt", "", True), ("a.txt", "", True)):  # an empty text is a real case: without it nothing works, or the a.txt of the project is read
            with self.subTest(name=name, off=off):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                case = {"case": "a new one", "files": [{"name": name, "content": ""}], "commands": [["python3", "show.py", name]], "must_print": ["0"]}
                self.run_task(self.doubting(lambda rule, text: case, right, right, "no such value", prints=lambda text: ["0"]), *OPTIONS, "--effort", "3", "--think", "on", task=SMALL, check="")
                self.assertEqual(any(e["stands"] for e in self.journal("rule_tried")), stands, [(e["case"], e["got"][-90:], e["why"]) for e in self.journal("rule_tried")])
                self.assertEqual(bool(self.journal("case_self_made")), name == "a.db" and not off)

    @proves("P756")
    def test_the_look_goes_on_when_some_cases_stay_open(self):
        """Real: three cases were found, two of them stayed open, and seven rules were never tried. The program was wrong in one of those."""
        task = SMALL + "\n- No empty line is printed.\n- Nothing else is printed."
        wrong, right = "import sys\nprint(*sorted(open(sys.argv[1]).read().split()), sep='\\n')\n", "import sys\nprint(*sorted(set(open(sys.argv[1]).read().split())), sep='\\n')\n"

        def case(rule, text):
            if "Nothing else" in rule:
                return {"case": "twice", "files": [{"name": "in.txt", "content": "a\na\n"}], "commands": [["python3", "show.py", "in.txt"]], "must_print": ["a"]}
            return {"case": "a capital", "files": [{"name": "in.txt", "content": "B\na\n"}], "commands": [["python3", "show.py", "in.txt"]], "must_print": ["a", "B"]}
        for off, left in (("", right), ("looks-on", wrong)):
            with self.subTest(off=off):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                self.assertEqual(self.run_task(self.doubting(case, wrong, right, "B"), *OPTIONS, "--effort", "3", "--think", "on", task=task, check=""), 4, self.out)
                self.assertEqual(self.text("show.py"), left, self.out)
                self.assertEqual(bool(self.state().get("rules_left")), bool(off))

    @proves("P790")
    @aside_from("beside-lists")
    def test_what_has_no_room_in_the_answer_is_no_mistake_of_the_program(self):
        """A right program printed 30 lines, the form for the answer had room for 20, and the run was UNPROVEN after twelve turns."""
        many, long, large = [f"w{n:02}" for n in range(30)], ["".join(f"{n}-" for n in range(90))], [f"word-{n:04}" for n in range(300)]
        for words, off, code, untried in ((many, "", 0, False), (long, "", 0, False), (large, "", 0, True), (many, "whole-answer", 4, False)):
            with self.subTest(words=len(words), off=off):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                case = {"case": "many words", "files": [], "commands": [["python3", "show.py", *words]], "must_print": [words[0][:200]]}
                got = self.run_task(self.judges(ONCE, case, words), *OPTIONS, "--effort", "3", task=TASK, check="")
                self.no_case(got, code) if untried else self.assertEqual(got, code, self.out)
                self.assertEqual([e["stands"] for e in self.journal("rule_tried")], [code == 4] * 3)
                self.assertEqual("NOT TRIED: no case could be run for 3 of the 3 rules" in self.out, untried, self.out)
        wrong = {"case": "many words", "files": [], "commands": [["python3", "show.py", *many, "w00"]], "must_print": many[:20]}        # and a mistake is still found
        self.tearDown()
        self.setUp()
        self.assertEqual(self.run_task(self.judges(PLAIN, wrong, many), *OPTIONS, "--effort", "3", task=TASK, check=""), 4, self.out)
        self.assertEqual(self.text("rule-1.out"), "\n".join(many) + "\n")

    @proves("P913", "P212")
    @aside_from("beside-lists")
    def test_a_carriage_return_is_shown_to_who_says_what_must_be_printed(self):
        """Seen with a real model: it read `XB` where X, a carriage return and B stood. A right program was UNPROVEN, or deleted every carriage return."""
        keeps = "import sys\nsys.stdout.write(open(sys.argv[1], newline='').read().upper())\n"
        changes, deletes = keeps.replace(", newline=''", ""), keeps.replace(".upper()", ".upper().replace('\\r', '')")
        task = "`python3 show.py FILE` prints FILE in capital letters. in.out is what is printed for `python3 show.py in.txt`.\n\n- It changes the letters.\n- All else stays.\n- FILE is a text."
        case = {"case": "a carriage return", "files": [{"name": "c.txt", "content": "x\rb\n"}], "commands": [["python3", "show.py", "c.txt"]], "must_print": ["X\rB"]}

        def reply(n, body):
            text = body["messages"][-1]["content"]
            if RULE in text:
                return case
            right = [r"X\u000dB" if r"X\u000dB" in text else "XB"]            # what it cannot see it does not write
            if "What must command" in text:
                return {"because": "all else stays", "prints": right}
            if "What does each command print" in text:
                return {"1": {"command": "x", "because": "all else stays", "prints": right}}
            if kind(body) == "plan":
                return {"steps": [{"asked": "prints FILE", "file": "show.py", "do": "Print FILE", "contains": ["print"]}]}
            if kind(body) == "action" or wants_file(body):
                if "do not hold yet" in str(body["messages"]):
                    return {**WRITE, "path": "show.py", "content": keeps if b"\r" in (self.root / "rule-1.out").read_bytes() else deletes}
                return {**WRITE, "path": "show.py", "content": first}
            return {"command": "none", "file": "none"}
        for first, off, code, left in ((keeps, "", 0, keeps), (changes, "", 0, keeps), (changes, "unseen-signs", 0, deletes)):
            with self.subTest(first=first, off=off):
                self.tearDown()
                self.setUp()
                self.put("in.txt", "a b\n")
                self.put("in.out", "A B\n")
                self.env["UNTILDONE_WITHOUT"] = off + ",plain-input"            # with it nobody is asked about a sign that nobody types
                self.assertEqual(self.run_task(reply, *OPTIONS, task="Write show.py. " + task, check=""), code, self.out)
                self.assertEqual(self.text("show.py"), left, self.journal("rule_tried"))
                if first == keeps:
                    self.assertEqual([e["why"] for e in self.journal("rule_tried")], ["holds"] * 3)

    @proves("P791")
    @aside_from("beside-lists")
    def test_what_belongs_to_a_shell_is_no_word_for_the_program(self):
        """The program got its own start as one word, or `LANG=C`. The case tried something else, nothing was found, and a wrong program was a SUCCESS."""
        whole, sets, ends = [["python3 show.py c c"]], [["LANG=C", "python3", "show.py", "c", "c"]], [["python3", "show.py", "c", "c", "2>&1"]]
        for commands, off, left in ((whole, "", ONCE), (sets, "", ONCE), (ends, "", ONCE), (whole, "shell-words", PLAIN)):
            with self.subTest(commands=commands, off=off):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = f"{off},broken-again".strip(",")               # one look: what each case printed then is compared below
                plain = self.writer(lambda rule: {"case": "a word twice", "files": [], "commands": commands, "must_print": ["c"]})

                def script(n, body):
                    text = body["messages"][-1]["content"]
                    if "What must command" in text and re.search(r"1\. python3 show\.py '", text):
                        return {"because": "it is one word", "prints": ["python3 show.py c c"]}
                    return plain(n, body)
                self.assertEqual(self.run_task(script, *OPTIONS, task=TASK, check=""), 0, self.out)
                self.assertEqual(self.text("show.py"), left, self.journal("rule_tried"))
                if not off:
                    self.assertEqual({(e["must"], e["got"]) for e in self.journal("rule_tried")}, {("c", "c\nc")})

    @proves("P201")
    @aside_from("beside-lists")
    def test_a_case_finds_the_hidden_files_of_the_person(self):
        """The copy in which a case runs had no file with a dot in front. A right program read its settings from one, and was UNPROVEN."""
        task = TASK.replace("The words are sorted.", "The words are sorted, backwards when the file .order says reverse.")
        program = "import os, sys\nback = os.path.exists('.order') and 'reverse' in open('.order').read()\nprint(*sorted(set(sys.argv[1:]), reverse=back), sep='\\n')\n"
        case = {"case": "two words", "files": [], "commands": [["python3", "show.py", "c", "d"]], "must_print": ["d", "c"]}
        script = self.judges(program, case, ["d", "c"])
        self.put("example.out", "b\na\n")
        self.put(".order", "reverse\n")
        self.assertEqual(self.run_task(script, *OPTIONS, "--effort", "3", task=task, check=""), 0, self.out)
        self.assertEqual([e["got"] for e in self.journal("rule_tried")], ["d\nc"] * 3)
        self.assertEqual(self.text(".order"), "reverse\n")

    @proves("P201")
    @aside_from("beside-lists")
    def test_an_empty_line_that_the_check_does_not_look_at_is_no_mistake(self):
        """The judge left out the empty line between two words. The report told of three broken rules, and the check of the cases passed before any work."""
        program = ONCE.replace("sep='\\n'", "sep='\\n\\n'")
        case = {"case": "two words", "files": [], "commands": [["python3", "show.py", "c", "d"]], "must_print": ["c", "x"]}
        self.assertEqual(self.run_task(self.judges(program, case, ["c", "d"]), *OPTIONS, "--effort", "3", task=TASK, check=""), 0, self.out)
        self.assertEqual([(e["stands"], e["got"]) for e in self.journal("rule_tried")], [(False, "c\n\nd")] * 3)
        self.assertIn("none was found broken", self.out)
        self.assertEqual(len(self.state()["steps"]), 1)

    @proves("P717")
    def test_a_file_that_is_missing_beside_another_one_is_noticed(self):
        """The case brought in.txt along and named bad.txt too. Nobody told the model, and a wrong program was a SUCCESS with every rule tried."""
        first = "import os, sys\nfor f in sys.argv[1:]:\n    if not os.path.exists(f):\n        sys.exit(print('cannot open', f))\nprint(*sorted(w for f in sys.argv[1:] for w in open(f).read().split()), sep='\\n')\n"
        right = first.replace("sorted(w for f in sys.argv[1:] for w in open(f).read().split())", "sorted({w for f in sys.argv[1:] for w in open(f).read().split()})")
        plain = self.writer(None, first=first, repair=right)
        self.put("words.txt", "b\na\n")
        self.put("example.sh", "python3 show.py words.txt\n")

        def script(n, body):
            text = body["messages"][-1]["content"]
            if RULE in text:
                files = [{"name": "in.txt", "content": "c\n"}] + [{"name": "bad.txt", "content": "c\n"}] * ("bad.txt is not there" in text)
                return {"case": "a word in two files", "files": files, "commands": [["python3", "show.py", "in.txt", "bad.txt"]], "must_print": ["c"]}
            if "What must command" in text and "> bad.txt" not in text:
                return {"because": "it is not there", "prints": ["cannot open bad.txt"]}
            return plain(n, body)
        self.assertEqual(self.run_task(script, *OPTIONS, task=TASK.replace("WORDS`", "FILES`"), check=""), 0, self.out)
        self.assertEqual(self.text("show.py"), right, self.journal("rule_tried"))

    @proves("P709")
    @aside_from("beside-lists")
    def test_a_case_that_never_starts_the_program_is_no_case(self):
        """It only made a file. Nothing was printed, its answer never came, and a right program was worked on for ten minutes."""
        silent = {"case": "a word twice", "files": [], "commands": [["touch", "words.txt"]], "must_print": ["c"]}
        for then, code, program in ((silent, 0, PLAIN), (TWICE, 0, ONCE)):
            with self.subTest(then=then["commands"]):
                self.tearDown()
                self.setUp()
                told = []

                def case(rule):
                    told.append("none of them starts the program show.py" in self.requests[-1]["messages"][-1]["content"])
                    return then if told[-1] else silent
                got = self.run_task(self.writer(case), *OPTIONS, task=TASK, check="")
                self.no_case(got, code) if then is silent else self.assertEqual(got, code, self.out)
                self.assertIn(True, told)
                self.assertEqual(self.text("show.py"), program, self.out)
                self.assertEqual("NOT TRIED: no case could be run for 3 of the 3 rules" in self.out, then is silent, self.out)

    @proves("P232")
    def test_the_repair_of_a_case_asks_for_the_whole_program(self):
        """Real: asked for "only the NEW code", a model that knew the wrong word gave the file back as it was, four times."""
        for off in ("", "mend-not-add"):
            with self.subTest(off=off):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                whole = self.writer(lambda rule: TWICE)

                def script(n, body):             # it chooses the file, and is then asked for the content
                    said = whole(n, body)
                    return {k: v for k, v in said.items() if k != "content"} if kind(body) == "action" else said
                self.assertEqual(self.run_task(script, *OPTIONS, task=TASK.replace("It prints", "show.py prints"), check=""), 0, self.out)
                asked = [str(r["messages"]) for r in self.requests if "do not hold yet" in str(r["messages"]) and kind(r) == "text"]
                self.assertTrue(asked)
                self.assertEqual(["It does not do this yet" in text for text in asked], [bool(off)] * len(asked))

    @proves("P1054")
    @aside_from("beside-lists")
    def test_a_case_whose_files_the_program_never_reads_is_no_case(self):
        """Real: a case had its own products.csv, and its command was `shop.py data stock`. What is right for the example stood as a mistake, and no repair could help."""
        task = ("`python3 show.py FOLDER` shows the words in FOLDER/words.txt. The folder data is an example, and example.out is what is printed for `bash example.sh`."
                "\n\n- It prints each word once.\n- The words are sorted.\n- Each word is on a line of its own.")
        plain = "import sys\nprint(*sorted(open(sys.argv[1] + '/words.txt').read().split()), sep='\\n')\n"
        once = plain.replace("sorted(open(sys.argv[1] + '/words.txt').read().split())", "sorted(set(open(sys.argv[1] + '/words.txt').read().split()))")
        beside = {"case": "a word twice", "files": [{"name": "words.txt", "content": "c\nc\n"}], "commands": [["python3", "show.py", "more"]], "must_print": ["c"]}
        inside = {**beside, "files": [{"name": "mine/words.txt", "content": "c\nc\n"}], "commands": [["python3", "show.py", "mine"]]}
        for first, then, off, code, left in ((once, beside, "", 0, once), (plain, inside, "", 0, once), (once, beside, "case-in-folder", 4, once)):
            with self.subTest(then=then["files"][0]["name"], off=off):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                told = []

                def case(rule):
                    told.append("its commands read the folder more" in self.requests[-1]["messages"][-1]["content"])
                    return then if told[-1] else beside
                script = self.writer(case, first=first, repair=once)
                self.put("data/words.txt", "b\na\n")
                self.put("more/words.txt", "d\n")
                self.put("example.sh", "python3 show.py data\n")
                got = self.run_task(script, *OPTIONS, task=task, check="")
                self.no_case(got, code) if then is beside and not off else self.assertEqual(got, code, self.out)
                self.assertEqual(True in told, not off)
                self.assertEqual(self.text("show.py"), left, self.out)
                self.assertEqual("NOT TRIED: no case could be run for 3 of the 3 rules" in self.out, then is beside and not off, self.out)

    @proves("P709")
    def test_an_answer_given_for_the_command_that_makes_a_file_is_no_mistake(self):
        """Judges gave the answer of the program for the `printf` in front of it. The rest was cut off, and nothing could pass what was left."""
        case = {**TWICE, "commands": [["printf", "c\\n", ">", "words.txt"], ["python3", "show.py", "c", "c"]]}
        whole = self.writer(lambda rule: case, first=ONCE)

        def script(n, body):
            text = body["messages"][-1]["content"]
            if "What does each command print" in text:
                return {"1": {"command": "x", "because": "it is so", "prints": ["c"]}, "2": {"command": "x", "because": "it is so", "prints": ["c"]}}
            return whole(n, body)
        self.assertEqual(self.run_task(script, *OPTIONS, task=TASK, check=""), 0, self.out)
        tried = self.journal("rule_tried")
        self.assertIn("words.txt", str(tried))
        self.assertFalse([e for e in tried if e["stands"]], tried)

    @proves("P710")
    def test_a_sum_that_the_model_got_wrong_is_no_mistake_of_the_program(self):
        """Two judges agreed on a wrong sum. Other programs for the same task do the sum; where they do not agree with the program, the case stands."""
        task = "`python3 show.py N` prints N * 3 / 2 as a whole number.\nexample.out is what is printed for `bash example.sh`.\n\n- Half a number is left out."
        right, wrong = "import sys\nprint(int(sys.argv[1]) * 3 // 2)\n", "import sys\nn = int(sys.argv[1])\nprint(6 if n == 4 else n)\n"
        for first, expected in ((right, "8"), (wrong, "7")):
            with self.subTest(expected=expected):
                self.tearDown()
                self.setUp()
                self.put("example.sh", "python3 show.py 4\n")
                self.put("example.out", "6\n")
                case = {"case": "an odd number", "files": [], "commands": [["python3", "show.py", "5"]], "must_print": [expected]}

                def script(n, body):
                    text = body["messages"][-1]["content"]
                    if RULE in text:
                        return case
                    if "What must command" in text:
                        return {"because": "the sum", "prints": [expected]}
                    if "What does each command print" in text:
                        return {"1": {"command": "x", "because": "the sum", "prints": [expected]}}
                    if body["messages"][0]["content"] == "You write programs.":
                        return "```python\n" + right + "```"
                    if kind(body) == "plan":
                        return {"steps": [{"asked": "the number", "file": "show.py", "do": "Show the number", "contains": ["print"]}]}
                    if kind(body) == "action" or wants_file(body):
                        return {**WRITE, "path": "show.py", "content": right if "do not hold yet" in str(body["messages"]) else first}
                    return {"command": "none", "file": "none"}
                self.assertEqual(self.run_task(script, *OPTIONS, task=task, check=""), 0, self.out)
                self.assertEqual(self.text("show.py"), right)
                found = [e for e in self.journal() if e["event"] == "rule_tried"]
                self.assertEqual([e["stands"] for e in found][:1], [first is wrong], found)

    @proves("P725")
    @aside_from("beside-lists")
    def test_the_rules_after_the_third_mistake_have_their_turn_when_that_is_repaired(self):
        """Three mistakes were repaired, every check passed, and it was a SUCCESS: nobody had looked at the fourth rule, and nothing said so."""
        words = ("one", "two", "three", "four")
        task = TASK.split("- ")[0] + "".join(f"- The word {word} is not shown.\n" for word in words)
        program = lambda gone: f"import sys\nprint(*(w for w in sys.argv[1:] if w not in {list(gone)}), sep='\\n')\n"
        for off, repairs, code, left in (("", True, 0, words), ("rest-of-rules", True, 0, words[:3]), ("looks-on", False, 4, ()), ("", False, 4, ())):
            with self.subTest(off=off, repairs=repairs):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                plain = self.writer(lambda rule: {"case": "the word", "files": [], "commands": [["python3", "show.py", rule.split()[2], "c"]], "must_print": ["c"]}, first=program(()))

                gone = []

                def script(n, body):
                    asked = str(body["messages"])
                    if RULE in asked or "do not hold yet" not in asked or not (kind(body) == "action" or wants_file(body)):
                        return plain(n, body)
                    gone.extend(w for w in words if repairs and w not in gone and f"The word {w} is not shown. (rule-" in asked)
                    return {**WRITE, "path": "show.py", "content": program(gone)}
                self.assertEqual(self.run_task(script, *OPTIONS, "--effort", "3", task=task, check=""), code, self.out)
                self.assertEqual(self.text("show.py"), program(left), self.out)
                said = "NOT TRIED to the end (3 others were found broken before): 1 of the 4 rules in the task: The word four is not shown."
                self.assertEqual(said in self.out, off == "looks-on", self.out)
                self.assertEqual(self.there("rule-4.sh"), [off == ""], self.out)        # also when the three stay as they are (P756)

    @proves("P725")
    @aside_from("beside-lists")
    def test_rules_whose_turn_did_not_come_are_named_and_tried_in_the_next_run(self):
        """Real: "8 of the 12 rules in the task: none was found broken", and a SUCCESS. Which four were not tried nobody could see."""
        task = TASK.split("- ")[0] + "".join(f"- Rule number {n} is this.\n" for n in range(14))
        script = self.writer(lambda rule: UNREADABLE if "0" in rule else TWICE, first=ONCE)
        self.env["UNTILDONE_WITHOUT"] = "to-the-end"                          # with it one run does both rounds, see P718
        self.assertEqual(self.run_task(script, *OPTIONS, task=task, check=""), 0, self.out)
        self.assertIn("NOT TRIED to the end (no more than 12 have it in one go): 2 of the 14 rules in the task: Rule number 12 is this.; Rule number 13 is this.", self.out)
        self.assertIn("SUCCESS: every check passes. 2 rules of the task were not tried to the end, see below", self.out)
        self.assertEqual(self.cli("run", *self.options(*OPTIONS))[0], 0, self.out)
        self.assertNotIn("not tried to the end", self.out)
        self.assertNotIn("NOT TRIED to the end", self.out)
        self.assertIn("\n  2 of the 14 rules in the task, each with a case", self.out)
        asked = self.asked()
        self.assertEqual(self.cli("run", *self.options(*OPTIONS))[0], 0, self.out)
        self.assertEqual(self.asked(), asked)

    @proves("P726")
    def test_a_sentence_beside_the_lists_is_a_rule_too(self):
        """Real: "6 of the 6 rules in the task: none was found broken", and the sentence between the two lists that the program broke had never had a case.
        The sentences come after the points; what leads to a list, and what tells of the example, is none."""
        task = ("Write show.py for words.\n`python3 show.py WORDS` shows the words.\n\nexample.out is what is printed for `bash example.sh`.\n\nWhat it shows:\n- The words are sorted.\n"
                "- Each word is on a line of its own.\n- Nothing else is printed.\n\nA word that comes more than\nonce is shown once. Words are texts:\n- Number 1 is a word.\n- Number 2 is a word.\n")
        sentence = "A word that comes more than once is shown once."
        for off, left, all_ in (("", ONCE, 7), ("beside-lists", PLAIN, 5)):
            with self.subTest(off=off):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                rules = []
                script = self.writer(lambda rule: rules.append(rule) or (TWICE if rule == sentence else UNREADABLE))
                self.no_case(self.run_task(script, *OPTIONS, task=task, check=""))
                self.assertEqual(self.text("show.py"), left, self.out)
                self.assertIn(f"NOT TRIED: no case could be run for {all_ - (not off)} of the {all_} rules in the task", self.out)
                self.assertEqual(f"\n  1 of the {all_} rules in the task, each with a case" in self.out, not off, self.out)
                if not off:
                    self.assertEqual(list(dict.fromkeys(rules))[-2:], ["`python3 show.py WORDS` shows the words.", sentence], rules)

    @proves("P718")
    def test_the_look_at_the_rules_goes_on_until_each_had_its_turn(self):
        """It ended after 12 rules: the mistake against the last one was found by nobody, and it was a SUCCESS."""
        task = TASK.split("- ")[0] + "".join(f"- Rule number {n} is this.\n" for n in range(13)) + "- It prints each word once.\n"
        same = {"case": "a word alone", "files": [], "commands": [["python3", "show.py", "c"]], "must_print": ["c"]}
        for off, program in (("", ONCE), ("to-the-end", PLAIN)):
            with self.subTest(off=off):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                self.assertEqual(self.run_task(self.writer(lambda rule: TWICE if "once" in rule else same), *OPTIONS, task=task, check=""), 0, self.out)
                self.assertEqual(self.text("show.py"), program, self.out)
                self.assertEqual("NOT TRIED to the end" in self.out, bool(off), self.out)

    @proves("P291")
    def test_a_stop_by_a_person_does_not_count_in_the_next_run(self):
        """Real, in a line: `queue stop` during the look, `queue run`, and one worker killed in it. The report said "interrupted there twice", and a right
        program of a night stayed UNPROVEN."""
        here, go = threading.Event(), threading.Event()
        plain = self.writer(lambda rule: TWICE)

        def script(n, body):
            if RULE in body["messages"][-1]["content"]:
                here.set()
                go.wait(30)
            return plain(n, body)
        self.model(script)
        proc = self.start("run", TASK, *self.options(*OPTIONS, "--first-token-seconds", "60", "--turn-seconds", "90"))
        self.wait_for(here.is_set, 40, "the rules were not tried")
        proc.send_signal(signal.SIGINT)
        go.set()
        self.assertEqual(self.ended(proc, 30), 130)
        self.assertEqual(self.killed_there(1, self.worker_pid, "run", TASK), 0, self.out)
        self.assertNotIn("NOT tried", self.out)
        self.assertEqual(self.text("show.py"), ONCE, self.out)

    @proves("P1070")
    def test_a_rule_that_was_broken_is_looked_at_again_when_it_is_repaired(self):
        """Real: the rule about marks in a text was broken twice. One mistake was found and repaired, the rule counted as tried: a false SUCCESS."""
        task = TASK.replace("prints each word once", "prints each word once, and in small letters")
        small = {"case": "capital letters", "files": [], "commands": [["python3", "show.py", "C"]], "must_print": ["c"]}
        both = "import sys\nprint(*sorted(set(w.lower() for w in sys.argv[1:])), sep='\\n')\n"
        for off, program, looks in (("", both, 2), ("broken-again", ONCE, 1)):
            with self.subTest(off=off):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                looked = []

                def case(rule):
                    if "once" not in rule:
                        return UNREADABLE
                    looked.append(self.text("show.py"))
                    return TWICE if looked[-1] == PLAIN else small
                plain = self.writer(case)

                def script(n, body):
                    if "do not hold yet" in str(body["messages"]) and "capital letters" in str(body["messages"]) and (kind(body) == "action" or wants_file(body)):
                        return {**WRITE, "path": "show.py", "content": both}
                    return plain(n, body)
                self.no_case(self.run_task(script, *OPTIONS, task=task, check=""))
                self.assertEqual(self.text("show.py"), program, self.out)
                self.assertEqual(len(looked), looks, looked)                    # once more, and not for ever
                self.assertNotIn("NOT TRIED to the end", self.out)

    @proves("P718")
    def test_who_cannot_be_sure_says_unproven(self):
        """The rules were not tried, for want of room: every check passed, the program broke one of them, and it was a SUCCESS."""
        small = ("--ctx", "8192", *OPTIONS[2:])
        for off, code, word in (("", 4, "UNPROVEN: every check passes, but the rules of the task were not tried, see below"), ("to-the-end", 0, "SUCCESS")):
            with self.subTest(off=off):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                script = self.writer(lambda rule: TWICE)
                self.assertEqual(self.run_task(script, *small, task=TASK, check=""), code, self.out)
                self.assertIn(word, self.out)
                self.assertEqual("untildone run --ctx 16384" in self.out, not off, self.out)
        self.env["UNTILDONE_WITHOUT"] = ""
        self.assertEqual(self.cli("run", *self.options(*small))[0], 4, self.out)
        self.assertEqual(self.cli("run", *self.options(*OPTIONS))[0], 0, self.out)      # what the report says to do
        self.assertEqual(self.text("show.py"), ONCE, self.out)

    @proves("P718", "P330")
    def test_a_rule_for_which_no_case_could_be_run_is_not_proven(self):
        """Real: "NOT TRIED: no case could be run for 1 of the 3 rules in the task: A and B may be very large.", under a SUCCESS, and the program broke that rule.
        Here the cases of the model for three of the four rules do not start the program, twice each: nobody has tried these rules, and the first line says so."""
        first = "UNPROVEN: every check passes, but no case could be run for 3 rules of the task, see below. Look at the result yourself"
        for off, code in (("", 4), ("untried-counts", 0), ("to-the-end", 0)):
            with self.subTest(off=off):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                script = self.writer(lambda rule: TWICE if "once" in rule else UNREADABLE, first=ONCE)
                self.assertEqual(self.run_task(script, *OPTIONS, task=TASK, check=""), code, self.out)
                self.assertEqual(self.out.splitlines()[0].startswith(first), not off, self.out)
                self.assertEqual(self.out.startswith("SUCCESS: every check passes"), bool(off), self.out)
                self.assertIn("NOT TRIED: no case could be run for 3 of the 4 rules in the task: The words are sorted.; Each word is on a line of its own.; `python3 show.py WORDS` shows words.", self.out)
                self.assertEqual({e["why"] for e in self.journal("rule_tried") if "once" not in e["rule"]}, {"the program is not started"}, self.out)
                self.assertNotIn("To have the rules tried", self.out)                   # another run does not try them again, so nothing says to run it
                self.assertEqual("If you looked and it is right:  nothing, the program is finished as it is" in self.out, not off, self.out)
                asked = self.asked()
                self.assertEqual(self.cli("run", *self.options(*OPTIONS))[0], code, self.out)
                self.assertEqual(self.asked(), asked)
                self.assertEqual(self.out.splitlines()[0].startswith(first), not off, self.out)

    @proves("P718", "P1095")
    def test_the_yes_of_a_person_answers_for_the_rules_without_a_case(self):
        """Nobody could try these rules, so the person was asked to look. They did and said yes: without that the same UNPROVEN came after every run."""
        self.model(self.writer(lambda rule: UNREADABLE, first=ONCE))
        self.put("TASK.md", TASK)
        self.cli("queue", "add", "TASK.md")
        run = lambda: self.cli("queue", "run", *self.options(*OPTIONS))[0]
        row = lambda: json.loads((self.base / "line/queue.json").read_text())[0]
        self.assertEqual(run(), 0, self.out)
        self.assertIn("UNPROVEN: every check passes, but no case could be run for 4 rules of the task", self.out)
        self.assertIn("If you looked and it is right:  nothing, the program is finished as it is (to have it said for a task of the line: untildone queue rework ID --accept)", self.out)
        self.assertFalse(row()["result"].startswith("done, every check passed"), row())
        self.assertEqual(self.cli("queue", "rework", "1", "--accept")[0], 0, self.out)
        asked = self.asked()
        self.assertEqual(run(), 0, self.out)
        self.assertTrue(row()["result"].startswith("done, every check passed"), row())
        self.assertIn("SUCCESS: every check passes", self.out)
        self.assertIn("You said that the result is right, so this does not count: no case could be run for 4 of the 4 rules in the task: It prints each word once.", self.out)
        self.assertEqual(self.asked(), asked)
        self.assertEqual(self.cli("queue", "rework", "1", "--accept")[0], 3, self.out)        # nothing waits for a yes any more

    @proves("P718")
    def test_a_person_who_stopped_the_look_at_the_rules_twice_can_still_have_them_tried(self):
        """Ctrl-C twice in the look, which can take 20 minutes: "interrupted there twice", and every later run said UNPROVEN and told them to run it again."""
        held = {}
        plain = self.writer(lambda rule: TWICE)

        def script(n, body):
            if RULE in body["messages"][-1]["content"] and held["stop"]:
                held["here"].set()
                held["go"].wait(30)
            return plain(n, body)
        self.model(script)
        for _ in range(2):
            held.update(stop=True, here=threading.Event(), go=threading.Event())
            proc = self.start("run", TASK, *self.options(*OPTIONS, "--first-token-seconds", "60", "--turn-seconds", "90"))
            self.wait_for(held["here"].is_set, 40, "the rules were not tried")
            proc.send_signal(signal.SIGINT)
            held["stop"] = False
            held["go"].set()
            self.assertEqual(self.ended(proc, 30), 130)
        self.assertEqual(self.cli("run", *self.options(*OPTIONS))[0], 0, self.out)
        self.assertEqual(self.text("show.py"), ONCE, self.out)
        self.assertNotIn("NOT tried", self.out)

    @proves("P718")
    @aside_from("beside-lists")
    def test_rules_that_were_not_tried_are_not_forgotten_when_the_person_asks_for_something_else(self):
        """UNPROVEN, as rules were not tried to the end. After `rework` about another thing it was a SUCCESS, and nobody had tried them."""
        task = TASK.split("- ")[0] + "".join(f"- Rule number {n} is this.\n" for n in range(13)) + "- It prints each word once.\n"
        same = {"case": "a word alone", "files": [], "commands": [["python3", "show.py", "c"]], "must_print": ["c"]}
        self.env["UNTILDONE_WITHOUT"] = "to-the-end"                          # one round, and the last two rules are left
        script = self.writer(lambda rule: TWICE if "once" in rule else same)
        self.assertEqual(self.run_task(script, *OPTIONS, task=task, check=""), 0, self.out)
        self.assertEqual(len(self.state()["rules_left"]), 2, self.out)
        self.env["UNTILDONE_WITHOUT"] = ""
        self.assertEqual(self.cli("rework", "print nothing for no words", "--check", "python3 show.py c | grep -q c", *self.options(*OPTIONS))[0], 0, self.out)
        self.assertEqual(self.text("show.py"), ONCE, self.out)

    def test_a_case_that_was_not_judged_does_not_stay_in_the_folder(self):
        """Stopped while a case was judged, and then no time was left for the rules: rule-1.sh stayed as if it were a part of the work."""
        here, go = threading.Event(), threading.Event()
        plain = self.writer(lambda rule: TWICE)

        def script(n, body):
            if "What must command" in body["messages"][-1]["content"]:
                here.set()
                go.wait(30)
            return plain(n, body)
        self.model(script)
        proc = self.start("run", TASK, *self.options(*OPTIONS, "--first-token-seconds", "60", "--turn-seconds", "90"))
        self.wait_for(here.is_set, 40, "no case was judged")
        self.assertEqual(self.there("rule-1.sh"), [True])
        proc.send_signal(signal.SIGINT)
        go.set()
        self.assertEqual(self.ended(proc, 30), 130)
        self.assertEqual(self.cli("run", *self.options(*OPTIONS, "--hours", "0.032"))[0], 4, self.out)
        self.assertIn("there was not enough time", self.out)
        self.assertEqual(self.left(), ["a.txt", "example.out", "example.sh", "show.py"], self.out)

    @proves("P940")
    def test_what_the_person_asks_for_is_not_undone_for_a_case_of_the_model(self):
        """The program was bent to a guess. The person said what they wanted instead, and the guess took it back in every attempt: FAILED."""
        both = "import sys\nprint(*sorted(sys.argv[1:]), sep='\\n')\nif '-n' in sys.argv: print(len(sys.argv))\n"
        for off, code, program in (("", 4, both), ("asked-over-guess", 5, ONCE)):
            with self.subTest(off=off):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                plain = self.writer(lambda rule: TWICE if "once" in rule else UNREADABLE)
                self.no_case(self.run_task(plain, *OPTIONS, task=TASK, check=""))
                self.assertEqual(self.text("show.py"), ONCE, self.out)

                def script(n, body):
                    if "as often as it was given" in str(body["messages"]) and (kind(body) == "action" or wants_file(body)):
                        return {**WRITE, "path": "show.py", "content": both}
                    return plain(n, body)
                self.model(script)
                got = self.cli("rework", "show a word as often as it was given", "--check", "python3 show.py c c | wc -l | grep -qw 2", *self.options(*OPTIONS, "--effort", "6"))[0]
                self.assertEqual((got, self.text("show.py")), (code, program), self.out)
                self.assertEqual("the model thought up cases" in self.out and "rule-1.sh" in self.out.split("\n")[0], not off, self.out)

    @proves("P940")
    def test_the_example_of_the_person_still_stands_against_what_they_ask(self):
        plain = self.writer(lambda rule: TWICE if "once" in rule else UNREADABLE)
        self.no_case(self.run_task(plain, *OPTIONS, task=TASK, check=""))

        def script(n, body):
            if "say words" in str(body["messages"]) and (kind(body) == "action" or wants_file(body)):
                return {**WRITE, "path": "show.py", "content": BROKEN}
            return plain(n, body)
        self.model(script)
        self.assertEqual(self.cli("rework", "say words", "--check", "python3 show.py c | grep -q words", *self.options(*OPTIONS, "--effort", "6"))[0], 5, self.out)
        self.assertEqual(self.text("show.py"), ONCE, self.out)
    @proves("P291", "P718", "P670")
    def test_who_stopped_the_look_at_the_rules_twice_gets_it_in_the_next_run(self):
        """The report said "To have the rules tried: untildone run", and no run tried them ever again."""
        plain, now = self.writer(lambda rule: TWICE if "once" in rule else UNREADABLE), {"hangs": True}

        def script(n, body):
            if now["hangs"] and RULE in body["messages"][-1]["content"]:
                now["there"] = True
                return ("hang",)
            return plain(n, body)
        self.put("TASK.md", TASK)
        self.model(script)
        for _ in range(2):
            now["there"] = False
            proc = self.start("run", "TASK.md", *self.options(*OPTIONS, "--first-token-seconds", "60", "--turn-seconds", "90"))
            self.wait_for(lambda: now["there"], why="no rule was tried")
            proc.send_signal(signal.SIGINT)
            self.assertEqual(proc.wait(60), 130)
        now["hangs"] = False
        self.no_case(self.cli("run", *self.options(*OPTIONS))[0])
        self.assertEqual((self.text("show.py"), "NOT tried" in self.out), (ONCE, False), self.out)

    @proves("P718", "P655")
    @aside_from("beside-lists")
    def test_words_do_not_make_a_success_of_rules_that_were_never_tried(self):
        """`rework` with words took the rules away whose turn had not come: the program broke one of them, and nothing said that it was not tried."""
        task = TASK.split("- ")[0] + "".join(f"- Rule number {n} is this.\n" for n in range(13)) + "- It prints each word once.\n"
        same = {"case": "a word alone", "files": [], "commands": [["python3", "show.py", "c"]], "must_print": ["c"]}
        self.env["UNTILDONE_WITHOUT"] = "to-the-end"                          # leaves two rules
        self.assertEqual(self.run_task(self.writer(lambda rule: TWICE if "once" in rule else same), *OPTIONS, task=task, check=""), 0, self.out)
        self.assertEqual((self.text("show.py"), len(self.state()["rules_left"])), (PLAIN, 2), self.out)
        self.env["UNTILDONE_WITHOUT"] = ""
        self.assertEqual(self.cli("rework", "print nothing for no words", "--check", "python3 show.py c | grep -q c", *self.options(*OPTIONS))[0], 0, self.out)
        self.assertEqual(self.text("show.py"), ONCE, self.out)

    @proves("P718", "P670")
    def test_a_program_that_is_too_long_for_the_rules_needs_a_larger_window(self):
        """The command that the report named had the same window, so it could not help."""
        large = ONCE + "".join(f"# {hashlib.sha256(str(n).encode()).hexdigest()}\n" for n in range(300))
        self.assertEqual(self.run_task(self.writer(lambda rule: TWICE, first=large), *OPTIONS, task=TASK, check=""), 4, self.out)
        self.assertRegex(self.out, r"To have the rules tried: +untildone run --ctx N\n +N has to be more than 16384")
        self.assertEqual(self.cli("run", *self.options("--ctx", "65536", *OPTIONS[2:]))[0], 0, self.out)

    @proves("P230", "P160")
    def test_open_cases_are_what_the_report_gives_advice_on_also_when_time_was_short(self):
        """It said of a program that broke a case "To have it tried: untildone run", which does nothing for the case."""
        script = self.writer(lambda rule: TWICE if "once" in rule else UNREADABLE, repair=BROKEN)
        self.assertEqual(self.run_task(script, *OPTIONS, "--effort", "3", "--turns", "3", task=TASK, check=""), 4, self.out)
        for hours in "0.1", "0.02":
            self.assertEqual(self.cli("run", *self.options(*OPTIONS, "--hours", hours))[0], 4, self.out)
            self.assertIn("If these cases are right:       untildone rework", self.out)
            self.assertNotIn("To have it tried:", self.out)

    @proves("P35", "P706")
    def test_a_refusal_that_names_the_window_we_know_does_not_make_it_smaller(self):
        """Dense text (Japanese, tables of numbers) has more tokens than was estimated. One refused prompt made the window of 16384 that the
        server named one of 11468 for the rest of the run: the rules were not tried, "and the model had 11468 (--ctx)", for a right program."""
        script, refused = self.writer(lambda rule: TWICE, first=ONCE), []

        def dense(n, body):
            if wants_file(body) and not refused:
                refused.append(len(str(body["messages"])))
                return ("http", 400, "the request exceeds the available context size, try increasing it (n_prompt_tokens: 17000, n_ctx: 16384)")
            if wants_file(body) and len(refused) == 1:
                refused.append(body["max_tokens"])
            return script(n, body)
        self.assertEqual(self.run_task(dense, *OPTIONS, task=TASK, check=""), 0, self.out)
        self.assertEqual([r["ctx"] for r in self.journal("overflow")], [16384])
        self.assertEqual((refused[1], self.state()["config"]["ctx"]), (4096, 16384))
        self.assertGreater(self.asked(), 0)
        self.assertNotIn("the model had", self.out)

    @proves("P719")
    @aside_from("beside-lists")
    def test_a_case_without_an_answer_is_asked_for_once_more(self):
        """Nothing must be printed, said the case, and the rule was given up. Most of the rules that stayed untried in 50 small apps ended so."""
        mute = {**TWICE, "must_print": []}
        for off, again, program in (("", TWICE, ONCE), ("asks-for-answer", TWICE, PLAIN), ("", mute, PLAIN)):
            with self.subTest(off=off, again=again["must_print"]):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = f"{off},broken-again".strip(",")       # one look at each rule: how often it asks is counted below
                script = self.writer(lambda rule: again if "was empty" in self.requests[-1]["messages"][-1]["content"] else mute)
                got = self.run_task(script, *OPTIONS, task=TASK, check="")
                self.no_case(got) if program is PLAIN else self.assertEqual(got, 0, self.out)
                self.assertEqual(self.text("show.py"), program, self.out)
                self.assertEqual("NOT TRIED: no case could be run for 3 of the 3 rules" in self.out, program is PLAIN, self.out)
                self.assertEqual(self.asked() <= 6 + 3 * (program is ONCE), True)          # once more for each, not for ever

    @proves("P725")
    @aside_from("beside-lists")
    def test_a_case_that_was_not_judged_is_judged_after_the_repair(self):
        """Real: "12 of the 12 rules in the task: none was found broken", and a false SUCCESS. For three of them nobody had looked at the case."""
        task = TASK.split("- ")[0] + "- Each word is shown once.\n- The word one is gone.\n- The word two is gone.\n- The word three is gone.\n"
        gone = "import sys\nprint(*sorted(w for w in sys.argv[1:] if w not in ('one', 'two', 'three')), sep='\\n')\n"
        for off, left in (("", gone.replace("sorted(", "sorted({").replace("))", ")})")), ("rest-of-rules", gone)):
            with self.subTest(off=off):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                plain = self.writer(lambda rule: {**TWICE, "must_print": ["c", "c"]} if "once" in rule else
                                    {"case": "a word", "files": [], "commands": [["python3", "show.py", rule.split()[2], "c"]], "must_print": ["c"]}, repair=gone)

                def script(n, body):
                    asked = str(body["messages"])
                    if RULE not in asked and "do not hold yet" in asked and "Each word is shown once. (rule-" in asked and (kind(body) == "action" or wants_file(body)):
                        return {**WRITE, "path": "show.py", "content": left}
                    return plain(n, body)
                self.assertEqual(self.run_task(script, *OPTIONS, task=task, check=""), 0, self.out)
                self.assertEqual(self.text("show.py"), left, (self.out, self.journal("rule_tried")))
                self.assertEqual("  4 of the 4 rules in the task" in self.out, bool(off), self.out)
                self.assertNotIn("NOT TRIED to the end", self.out)
    def judged(self, first, case, decided, blind=lambda n: {}, repair=ONCE, off="", code=0, sure=lambda text: "yes", third=None):
        """One run with the same case for every rule. decided(text): what the one command must print; blind(n): what each does, said for the n-th time;
        sure(text): whether the task decides it, where the form asks for that; third: what the third reader answers."""
        self.tearDown()
        self.setUp()
        self.env["UNTILDONE_WITHOUT"] = f"{off},broken-again".strip(",")               # one look: this case is the same in the next one
        plain, times = self.writer(lambda rule: case, first=first, repair=repair), []

        def script(n, body):
            text = body["messages"][-1]["content"]
            if "What must command" in text:
                form = body["response_format"]["json_schema"]["schema"]["properties"]
                room = form["prints"]["maxItems"]                                           # as a server cuts it that keeps to the form
                return {"because": "of the rule", **({"decided": sure(text)} if "decided" in form else {}), "prints": decided(text)[:room]}
            if "Two readers of the TASK do not agree" in text and third:
                return {"because": "of the rule", **third}
            if "What does each command print" in text:
                times.append(n)
                return {k: {"command": "x", "because": "of the rule", "prints": v[:20]} for k, v in blind(len(times)).items()}
            return plain(n, body)
        self.assertEqual(self.run_task(script, *OPTIONS, "--effort", "3", task=TASK, check=""), code, self.out)
        return self.journal("rule_tried")

    @proves("P1066", "P212")
    def test_who_judges_a_case_sees_what_the_example_prints(self):
        """Real: "prints `**ROLE:** CONTENT`", with an example that prints `**user:** Hello!`. Who judged was shown the input of the example and not what comes
        out, said `**USER:**` each time, and the right program was UNPROVEN."""
        case = {"case": "another word", "files": [], "commands": [["python3", "show.py", "c"]], "must_print": ["C"]}
        sees = lambda text: ["c"] if "--- example.out\na\nb\n" in text else ["C"]
        for off, code, stands in (("", 0, False), ("example-answer", 4, True)):
            with self.subTest(off=off):
                tried = self.judged(ONCE, case, sees, lambda n: {"1": sees(self.requests[-1]["messages"][-1]["content"])}, off=off, code=code)
                self.assertEqual([e["stands"] for e in tried[:1]], [stands], tried)
                self.assertEqual(self.text("show.py"), ONCE, self.out)

    @proves("P1067")
    def test_after_a_repair_the_example_is_still_the_one_of_the_person(self):
        """Real: three cases of the model were repaired, and for the rules that were left `bash rule-1.sh` was shown as how the program is used."""
        task = TASK + "\n- A word may have any length.\n- A word of one letter is a word, too.\n- Nothing else is printed."
        for off in ("", "own-example"):
            with self.subTest(off=off):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                words = iter("cdefghijklmnop")

                def case(rule):
                    word = next(words)
                    return {"case": f"{word} twice", "files": [], "commands": [["python3", "show.py", word, word]], "must_print": [word]}
                plain = self.writer(case)

                def script(n, body):
                    text = body["messages"][-1]["content"]
                    if "What must command" in text or "What does each command print" in text:
                        right = [re.findall(r"show\.py (\w) \1", text)[-1]]
                        return {"because": "once", "prints": right} if "What must command" in text else {"1": {"command": "x", "because": "once", "prints": right}}
                    return plain(n, body)
                self.assertEqual(self.run_task(script, *OPTIONS, task=task, check=""), 0, self.out)
                self.assertEqual(self.there("rule-1.sh", "rule-3.sh"), [True, True], self.out)
                shown = [m[1] for r in self.requests if (m := re.search(r"HOW IT IS USED\n(.*)", r["messages"][-1]["content"]))]
                self.assertEqual("bash rule-1.sh" in shown, bool(off), shown)
                self.assertGreater(shown.count("bash example.sh") + shown.count("bash rule-1.sh"), 12, shown)

    @proves("P793")
    def test_an_answer_that_had_no_room_for_all_lines_is_no_mistake_of_the_program(self):
        """A right program printed 25 lines, both answers were cut after 20, and agreed: no program could pass that, and the run was UNPROVEN."""
        words = [f"w{n:02}" for n in range(25)]
        case = {"case": "many words", "files": [], "commands": [["python3", "show.py", *words]], "must_print": words[:24]}
        for program, off, code, stands in ((ONCE, "", 0, False), (ONCE, "whole-answer", 4, True), (ONCE.replace("set(sys.argv[1:])", "set(sys.argv[1:23])"), "", 0, True)):
            with self.subTest(off=off, right=program is ONCE):
                tried = self.judged(program, case, lambda text: words, lambda n: {"1": words}, off=off, code=code)
                self.assertEqual([e["stands"] for e in tried[:1]], [stands], tried)
                self.assertEqual(self.text("show.py"), ONCE, self.out)

    @proves("P795")
    @aside_from("beside-lists")
    def test_a_line_that_the_program_leaves_out_is_a_mistake(self):
        """It left out the last line, or was silent where it had to say something. The case named that rightly, and was told that it shows no mistake: SUCCESS."""
        short = "import sys\nw = sorted(set(sys.argv[1:]))\nprint(*(w if len(w) < 3 else w[:-1]), sep='\\n')\n"
        mute = "import sys\nw = sorted(set(sys.argv[1:]))\nif 'c' not in w:\n    print(*w, sep='\\n')\n"
        show = lambda *words: ["python3", "show.py", *words]
        nobody = lambda n: {"1": [str(n)], "2": [str(n)]}                          # the answers without the program do not agree
        for first, commands, must, number in ((short, [show("a", "b", "c")], ["a", "b", "c"], 1), (short, [show("a", "b", "c"), show("d")], ["a", "b", "c", "d"], 1),
                                              (mute, [show("c"), show("d")], ["c", "d"], 1), (mute, [show("d"), show("c")], ["d", "c"], 2)):
            for program, off, stands in ((first, "", True), (first, "lines-missing", False), (ONCE, "", False)):
                with self.subTest(must=must, commands=commands, off=off, right=program is ONCE):
                    right = {n + 1: sorted(set(c[2:])) for n, c in enumerate(commands)}
                    case = {"case": "a line too few", "files": [], "commands": commands, "must_print": must if program is first else [*must, "end"]}
                    tried = self.judged(program, case, lambda text: right[int(text.split("What must command ")[1].split()[0])], nobody,
                                        off=off and off + ",every-suspect")         # that one asks about what nobody agrees on, and finds it as well
                    self.assertEqual([e["stands"] for e in tried[:1]], [stands], tried)
                    self.assertEqual(self.text("show.py"), ONCE if stands else program, self.out)
                    if stands:
                        self.assertEqual(self.text("rule-1.out").split(), sum((right[n] for n in range(1, number + 1)), []))
                        self.assertNotIn("printed exactly what you say", str(self.requests))

    @proves("P794")
    def test_nothing_in_brackets_is_nothing(self):
        """Who judges is shown "(nothing)" for a command that prints nothing, and said that back: a right program should have printed these words."""
        quiet = ONCE.replace("print(", "if 'c' not in sys.argv: print(")
        case = {"case": "a word that is not shown", "files": [], "commands": [["python3", "show.py", "a"], ["python3", "show.py", "c"]], "must_print": ["a"]}
        for off, code, stands in (("", 0, False), ("nothing-said", 4, True)):
            with self.subTest(off=off):
                tried = self.judged(quiet, case, lambda text: ["(nothing)"], lambda n: {"1": ["a"], "2": ["c"]}, off=off, code=code, repair=quiet)
                self.assertEqual([e["stands"] for e in tried[-1:]], [stands], tried)

    @proves("P1072")
    def test_what_the_task_leaves_open_is_no_mistake(self):
        """Real: a list that holds itself was printed. Both judges wrote that the task has no rule for it and "only the 2 is fixed", and could only answer with
        the lines that are: `2`, and no line for the list. No program that prints something there could pass, and two attempts went into it."""
        words = {"case": "what nobody spoke of", "files": [], "commands": [["python3", "show.py", "c", "d"]], "must_print": ["d"]}
        one, both, none = (lambda text: "no" if "A prints:\nd" in text else "yes"), (lambda text: "no"), (lambda text: "yes")
        no, yes = {"decided": "no", "prints": []}, lambda *said: {"decided": "yes", "prints": [*said]}
        for first, case, must, sure, third, off, code, stands in (
                (ONCE, words, ["d"], both, None, "", 0, False), (ONCE, words, ["d"], one, no, "", 0, False), (ONCE, words, ["d"], one, yes("c", "d"), "", 0, False),
                (ONCE, words, ["d"], both, None, "task-decides", 4, True), (PLAIN, TWICE, ["c"], none, None, "", 0, True)):
            with self.subTest(off=off, right=first is ONCE, both=sure is both, third=third):
                tried = self.judged(first, case, lambda text: must, lambda n: {"1": ["c", "d"] if case is words else ["c"]}, off=off, code=code, sure=sure, third=third)
                self.assertEqual([e["stands"] for e in tried[:1]], [stands], tried)
                self.assertEqual(self.text("show.py"), ONCE, self.out)

    @proves("P1117")
    def test_two_answers_against_the_program_that_do_not_agree_do_not_make_it_right(self):
        """The case itself had a slip (`cx`), one answer said the same, and the other said rightly `c`. The program had printed `c c`, nobody was for it, and
        it was a SUCCESS. And when one answer is for the program and the other says something that nobody printed, the third decides as well."""
        slip, mine = {**TWICE, "must_print": ["cx"]}, ["c", "c"]
        for name, off, first, two, third, code, left in (("both against it, and the third agrees with one", "", PLAIN, (["cx"], ["c"]), ["c"], 0, ONCE),
                                                         ("both against it, and the third for it", "", PLAIN, (["cx"], ["c"]), mine, 4, PLAIN),
                                                         ("one for it, and the third against it", "", PLAIN, (["c"], mine), ["c"], 0, ONCE),
                                                         ("one for it, and the third for it", "", PLAIN, (["c"], mine), mine, 0, PLAIN),
                                                         ("the program is right", "", ONCE, (["cx"], ["c"]), ["c"], 0, ONCE),
                                                         ("without the rule", "any-two-answers", PLAIN, (["cx"], ["c"]), None, 0, PLAIN)):
            with self.subTest(name):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = f"{off},broken-again".strip(",")       # one look: how often a third is asked is counted below
                whole, asked, said = self.writer(lambda rule: slip if "once" in rule else UNREADABLE, first=first), [], []

                def script(n, body):
                    text = body["messages"][-1]["content"]
                    if "Two readers of the TASK do not agree" in text:
                        asked.append(text)
                        return {"because": "it prints each word once", "prints": third}
                    if "What must command" in text:
                        said.append(text)
                        return {"because": "so it is", "prints": two[(len(said) - 1) % 2]}
                    return whole(n, body)
                self.no_case(self.run_task(script, *OPTIONS, task=TASK, check=""), code)
                self.assertEqual(self.text("show.py"), left, self.out)
                self.assertEqual(len(asked), 0 if off else 1, self.out)
                self.assertEqual(bool(self.journal("case_open")), code == 4, self.out)

    @proves("P1151")
    def test_the_third_answer_may_repeat_the_line_of_the_case_as_well(self):
        """The case prints its command (`> c c`) above what the program says. That line is taken off the two answers; it was not taken off the third, which
        then agreed with nobody: the program was neither repaired nor right, and the run UNPROVEN."""
        call = 'show() { echo "> $*"; python3 show.py "$@"; }; show d'
        echo = {"case": "a word twice", "files": [], "commands": [call, "show c c"], "must_print": ["d", "c"]}
        for name, third, left in (("against the program", ["> c c", "c"], ONCE), ("for the program", ["> c c", "c", "c"], PLAIN)):
            with self.subTest(name):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = "broken-again"
                whole, asked, said = self.writer(lambda rule: echo if "once" in rule else UNREADABLE), [], []

                def script(n, body):
                    text = body["messages"][-1]["content"]
                    if "Two readers of the TASK do not agree" in text:
                        asked.append(text)
                        return {"because": "it prints each word once", "prints": third}
                    if "What must command" in text:
                        said.append(text)
                        return {"because": "so it is", "prints": (["c"], ["c", "c"])[(len(said) - 1) % 2]}
                    if "What does each command print" in text:
                        return {"1": {"command": "x", "because": "it is so", "prints": ["> d", "d"]}, "2": {"command": "x", "because": "it is so", "prints": ["> c c", "c"]}}
                    return whole(n, body)
                self.no_case(self.run_task(script, *OPTIONS, task=TASK, check=""))
                self.assertEqual((self.text("show.py"), len(asked)), (left, 1), self.out)
                self.assertFalse(self.journal("case_open"), self.out)

    @proves("P1072", "P1117")
    def test_one_who_says_that_the_task_leaves_it_open_does_not_make_a_program_right(self):
        """One of two said what is wrong, the other that the task does not decide it: the wrong program was a SUCCESS. Now the third decides."""
        case = {**TWICE, "must_print": ["c"]}
        half = lambda text: "no" if "A prints:\nc\n\nB" in text else "yes"                               # noqa: E731
        for third, code, left, stands in (({"decided": "yes", "prints": ["c"]}, 0, ONCE, True), ({"decided": "yes", "prints": ["x"]}, 4, PLAIN, True), ({"decided": "no", "prints": []}, 0, PLAIN, False)):
            with self.subTest(third=third):
                tried = self.judged(PLAIN, case, lambda text: ["c"], lambda n: {"1": ["c"]}, code=code, sure=half, third=third)
                self.assertEqual([e["stands"] for e in tried[:1]], [stands], tried)
                self.assertEqual(self.text("show.py"), left, self.out)

    @proves("P913")
    def test_who_judges_a_case_sees_a_character_that_cannot_be_seen(self):
        """Real: a text with a carriage return was printed as it was. Who judged read `ab`, twice, and the program was made to throw the character away."""
        case = {"case": "a carriage return", "files": [], "commands": [["python3", "show.py", "a\rb"]], "must_print": ["a\rb"]}
        drops = ONCE.replace("set(sys.argv[1:])", "set(w.replace('\\r', '') for w in sys.argv[1:])")
        ends = ONCE + "if 'c' in sys.argv:\n    print('more')\n"

        def sees(text):
            """A model reads what is shown: a number as the number, a control character as nothing."""
            return ["a\\u000db"] if "a\\u000db" in text else ["ab"]
        for program, off, code, stands, left in ((ONCE, "", 0, False, ONCE), (ONCE, "unseen-signs", 0, True, drops), (drops, "", 0, True, ONCE)):
            with self.subTest(off=off, drops=program is drops):
                tried = self.judged(program, case, sees, lambda n: {"1": sees(self.requests[-1]["messages"][-1]["content"])}, off=off + ",plain-input", code=code, repair=left)
                self.assertEqual([e["stands"] for e in tried[-1:]] if not stands else [e["stands"] for e in tried[:1]], [stands], tried)
                self.assertEqual(self.text("show.py"), left, self.out)
        self.assertEqual((self.root / "rule-1.out").read_bytes(), b"a\rb\n")
        # no program passes an answer with such a character at the end of a line, because no check looks there
        tried = self.judged(ends, {**case, "commands": [["python3", "show.py", "c"]], "must_print": ["d"]}, lambda text: ["c\r"], lambda n: {"1": ["c"]}, off="plain-input")
        self.assertFalse([e for e in tried if e["stands"]], tried)

    @proves("P913")
    def test_who_judges_a_case_can_tell_apart_what_looks_the_same(self):
        """Real: `Zo\u00eb` in one character and in two are two names. Who judged read one name, each time, and the program was made to take them for one."""
        one, two = "Zo\u00eb", "Zoe\u0308"
        case = {"case": "two names", "files": [], "commands": [["python3", "show.py", one, two]], "must_print": [two, one]}
        joins = "import sys, unicodedata\n" + ONCE.replace("set(sys.argv[1:])", "set(unicodedata.normalize('NFC', w) for w in sys.argv[1:])")

        def sees(text):
            """A model reads what is shown: a number as a number, and a letter with a mark as the letter."""
            return ["Zoe\\u0308", one] if "Zoe\\u0308" in text else [one]
        votes = lambda n: {"1": sees(self.requests[-1]["messages"][-1]["content"])}
        for program, off, stands, left in ((ONCE, "", False, ONCE), (ONCE, "unseen-signs", True, joins), (joins, "", True, ONCE)):
            with self.subTest(off=off, joins=program is joins):
                tried = self.judged(program, case, sees, votes, off=off, repair=left)
                self.assertEqual([e["stands"] for e in tried[:1 if stands else None][-1:]], [stands], tried)
                self.assertEqual(self.text("show.py"), left, self.out)
        self.assertEqual(self.text("rule-1.out"), f"{two}\n{one}\n")

    @proves("P212")
    def test_an_empty_line_between_is_no_mistake(self):
        """An empty line does not count in any check, and a right program was said to break every rule because of one."""
        spaced = ONCE + "print()\n"
        case = {"case": "two calls", "files": [], "commands": [["python3", "show.py", "c"], ["python3", "show.py", "d"]], "must_print": ["c", "d"]}
        tried = self.judged(spaced, case, lambda text: ["d"], lambda n: {"1": ["c"], "2": ["d"]})
        self.assertFalse([e for e in tried if e["stands"]], tried)
        self.assertIn("none was found broken", self.out)

    @proves("P220")
    def test_what_must_come_after_the_repeated_command_is_on_a_line_of_its_own(self):
        """The program printed nothing after it. What it must print was put on the same line, and no program could pass that."""
        mute = "import sys\nw = sorted(set(sys.argv[1:]))\nif 'c' not in w:\n    print(*w, sep='\\n')\n"
        call = 'show() { echo "> $*"; python3 show.py "$@"; }; show d'
        case = {"case": "a word alone", "commands": [call, "show c c"], "must_print": ["d", "c"]}
        tried = self.judged(mute, case, lambda text: ["c"] if "What must command 2" in text else ["d"], lambda n: {"1": ["> d", "d"], "2": ["> c c", "c"]})
        self.assertEqual(self.text("rule-1.out"), "> d\nd\n> c c\nc\n", tried)
        self.assertEqual(self.text("show.py"), ONCE, self.out)

    @proves("P943")
    def test_a_space_that_the_program_rightly_prints_at_the_end_of_a_line_is_no_mistake(self):
        """`note: ` with nothing behind it came from a command before the mistake. The space was taken out of the answer and not out of what is printed:
        no program could pass the case, and the one that was repaired was UNPROVEN."""
        noted = "import sys\nif sys.argv[1] == 'note':\n    print(%r)\nelse:\n    print(*sorted(%s), sep='\\n')\n"
        for line in ("note: ", "  3 notes"):                       # also in front of the first line: that was taken away before anybody saw it
            with self.subTest(line=line):
                right, wrong = noted % (line, "set(sys.argv[1:])"), noted % (line, "sys.argv[1:]")
                case = {"case": "a note", "files": [], "commands": [["python3", "show.py", "note"], ["python3", "show.py", "c", "c"]], "must_print": [line, "c"]}
                tried = [e for e in self.judged(wrong, case, lambda text: ["c"], lambda n: {"1": [line], "2": ["c"]}, repair=right) if e["case"]]
                self.assertEqual([e["stands"] for e in tried[:1]], [True], tried)
                self.assertEqual((self.text("show.py"), self.text("rule-1.out")), (right, line + "\nc\n"), self.out)
                tried = self.judged(right, {**case, "commands": case["commands"][:1], "must_print": [line]}, lambda text: [line], lambda n: {"1": [line]})
                self.assertFalse([e for e in tried if e["stands"]], tried)

    @proves("P944")
    @aside_from("beside-lists")
    def test_lines_that_the_last_commands_should_not_have_printed_are_looked_at(self):
        """The case said rightly that the last command prints nothing, and was told that the program printed exactly what it says: SUCCESS."""
        loud = ONCE.replace("print(", "print('nothing') if 'c' in sys.argv else print(")
        mute = ONCE.replace("print(", "if 'c' not in sys.argv: print(")
        case = {"case": "c is not shown", "files": [], "commands": [["python3", "show.py", "a"], ["python3", "show.py", "c"]], "must_print": ["a"]}
        for first, off, stands in ((loud, "", True), (loud, "lines-too-many", False), (mute, "", False)):
            with self.subTest(off=off, right=first is mute):
                tried = self.judged(first, case, lambda text: [], lambda n: {"1": ["a"], "2": [str(n)]}, repair=mute,
                                    off=off and off + ",every-suspect")             # as above
                self.assertEqual([e["stands"] for e in tried[:1]], [stands], tried)
                self.assertEqual(self.text("show.py"), mute if stands else first, self.out)
                if stands:
                    self.assertNotIn("printed exactly what you say", str(self.requests))

    @proves("P212")
    def test_a_line_with_a_strange_space_in_it_is_one_line(self):
        """Real: a name with U+2028 in it was printed as it is, on one line. untildone cut that line in two before it showed it, both judges called
        the two lines wrong, and the right program was changed until it printed another name."""
        for strange in "\u2028", "\x0c", "\x85":
            with self.subTest(ascii(strange)):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = "plain-input"                  # with it nobody is asked about a sign that nobody types
                word = f"c{strange}d"
                case = {"case": "a word with a strange space", "files": [], "commands": [["python3", "show.py", word]], "must_print": [word]}
                writer = self.writer(lambda rule: case, first=ONCE, repair="import sys\nprint(*sorted({' '.join(w.split()) for w in sys.argv[1:]}), sep='\\n')\n")

                def script(n, body):
                    text = body["messages"][-1]["content"]
                    if "What does each command print" in text:
                        return {"1": {"command": "x", "because": "as it is", "prints": [word]}}
                    return {"because": "it is one word", "prints": ["c d"]} if "What must command" in text else writer(n, body)
                self.assertEqual(self.run_task(script, *OPTIONS, task=TASK, check=""), 0, self.out)
                self.assertEqual((self.text("show.py"), self.there("rule-1.sh")), (ONCE, [False]), self.out)
