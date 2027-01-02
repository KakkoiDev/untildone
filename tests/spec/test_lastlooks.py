"""What happens after the last check has passed, and the way from there to SUCCESS."""
import json
import json
import os
import signal

from harness import WRITE, Case, aside_from, kind, proves, wants_file

RULE = "It may still break this rule of the task:\n"
SHOW = "`python3 show.py WORDS` shows words. example.out is what is printed for `bash example.sh`.\n\n- It prints each word once.\n- The words are sorted.\n- Each word is on a line of its own."
DOUBLE = "import sys\nprint(*sorted(sys.argv[1:]), sep='\\n')\n"             # breaks the first rule, which the example does not reach
ONCE = "import sys\nprint(*sorted(set(sys.argv[1:])), sep='\\n')\n"
LOOKS = ("--ctx", "16384", "--rework", "0", "--hours", "0.1")


class LastLooks(Case):
    not_about = ("to-the-end",)           # not about the rules of a task, for which the window of these runs is too small
    def writer(self, name, contents, more=lambda text, body: None, what="Show the words"):
        """A model that writes this program. contents(text): what it writes, told by the whole request."""
        def script(n, body):
            said = more(body["messages"][-1]["content"], body)
            if said is not None:
                return said
            if kind(body) == "plan":
                return {"steps": [{"asked": what.lower(), "file": name, "do": what, "contains": ["print"]}]}
            if kind(body) == "action" or wants_file(body):
                return {**WRITE, "path": name, "content": contents(str(body["messages"]))}
            return {"command": "none", "file": "none"}
        return script

    def show(self, stands=True, repaired=ONCE):
        """The task SHOW: the model finds the case of a word that comes twice, and repairs it."""
        self.put("example.sh", "python3 show.py a b\n")
        self.put("example.out", "a\nb\n")

        def more(text, body):
            if RULE in text:
                self.cases = getattr(self, "cases", 0) + 1
                twice = "each word once.\n" in text.split(RULE)[1]
                return {"case": "some words", "files": [], "commands": [["python3", "show.py", *(["c", "c"] if twice else ["c", "d"])]], "must_print": ["c"] if twice else ["c", "d"]}
            if "What must command" in text:
                return {"because": "each word once", "prints": ["c"] if "show.py c d" not in text else ["c", "d"]}
            if "What does each command print" in text:
                return {"1": {"command": "x", "because": "it is so", "prints": ["c"] if "show.py c d" not in text else ["c", "d"]}}
        return self.writer("show.py", lambda text: repaired if "do not hold yet" in text else DOUBLE, more)

    @proves("P190")
    def test_a_program_that_is_wrong_now_and_then_is_worked_on(self):
        """Its step was open again, passed its check once by luck, and was done without a turn: nobody ever told the model."""
        goal = "Write top.py: `python3 top.py FILE` prints the largest number in FILE. n.out is what is printed for `python3 top.py n.txt`."
        right = "import sys\nprint(max([int(l) for l in open(sys.argv[1]) if l.strip()], default=0))\n"
        # in one line: this model answers nonsense when it is asked for a line, and that must not repair the program by chance
        shaky = ("import os, sys\nf = open(os.environ['HOME'] + '/count', 'a'); f.write('x'); n = f.tell(); "
                 "print('oops' if n % 5 == 0 else max([int(l) for l in open(sys.argv[1]) if l.strip()], default=0))\n")
        for repairs, code in ((True, 0), (False, 5)):
            with self.subTest(repairs=repairs):
                self.tearDown()
                self.setUp()
                self.put("n.txt", "4\n9\n2\n")
                self.put("n.out", "9\n")
                script = self.writer("top.py", lambda text: right if repairs and "wrong in another run" in text else shaky, what="Print the largest number")
                self.assertEqual(self.run_task(script, "--rework", "0", "--effort", "6", "--hours", "0.05", task=goal, check=""), code, self.out)
                if repairs:
                    self.assertEqual(self.text("top.py"), right)

    @proves("P190", "P191")
    def test_a_command_in_a_loop_of_the_check_is_tried_with_a_value_of_the_loop(self):
        """Alone it had no $c. A right program then printed how it is called, whatever was in the files: UNPROVEN. Of one that ended with an error the report
        said that it does not come to its end in 10 s."""
        usage = "import sys\nif len(sys.argv) < 3:\n    print('usage: calc.py FOLDER sum|max')\n    sys.exit()\n"
        work = "n = [int(x) for x in open(sys.argv[1] + '/n.txt').read().split()] or [0]\nprint({'sum': sum, 'max': max}[sys.argv[2]](n))\n"
        typed = "import sys\nprint({'sum': 7, 'max': 4}[sys.argv[2]])\n"
        for program, loop, code, said in ((usage + work, "for c in sum max", 0, "no crash"), ("import sys\n" + work, "for c in sum max", 0, "no crash"),
                                          (typed, "for c in sum max", 4, "prints the same"), (usage + work, "for c in $(echo sum max)", 0, "a value for $c")):
            with self.subTest(program=program, loop=loop):
                self.tearDown()
                self.setUp()
                for name, text in (("data/n.txt", "3\n4\n"), ("sum.out", "7\n"), ("max.out", "4\n")):
                    self.put(name, text)
                self.steps(f"Write calc.py | {loop}; do python3 calc.py data $c | diff - $c.out || exit 1; done")
                self.assertEqual(self.run_task(self.writer("calc.py", lambda text: program), "--effort", "2", "--hours", "0.05", task="TASK.md"), code, self.out)
                self.assertIn(said, self.out)
                self.assertNotIn("does not come to its end", self.out)

    @proves("P201")
    def test_scripts_of_an_earlier_task_do_not_stop_the_look_at_the_rules(self):
        """rule-1.sh was there: no case could be tried, the report said that none was found broken, and the run was a false SUCCESS."""
        self.put("rule-1.sh", "echo old\n")
        self.put("rule-1.out", "old\n")
        self.assertEqual(self.run_task(self.show(), *LOOKS, task=SHOW, check=""), 0, self.out)
        self.assertEqual(self.text("show.py"), ONCE, self.out)
        self.assertEqual((self.text("rule-1.sh"), self.text("rule-1.out")), ("echo old\n", "old\n"))

    @proves("P291")
    def test_a_run_that_is_killed_while_it_tries_the_rules_tries_them_again(self):
        """The case that stood was forgotten, its files were left, and the run ended with a false SUCCESS."""
        killed = []

        def kills(n, body):
            if RULE in body["messages"][-1]["content"] and self.journal("rule_tried") and len(killed) < times and self.worker_pid() not in killed:
                killed.append(self.worker_pid())
                os.kill(killed[-1], signal.SIGKILL)
            return script(n, body)
        for times, left, there in ((1, ONCE, True), (2, DOUBLE, False)):
            with self.subTest(times=times):
                self.tearDown()
                self.setUp()
                script = self.show()
                killed.clear()
                self.assertEqual(self.run_task(kills, *LOOKS, task=SHOW, check=""), 0, self.out)
                self.assertEqual(len(killed), times)
                self.assertEqual(self.text("show.py"), left, self.out)
                self.assertEqual(self.there("rule-1.sh", "rule-1.out", "rule-2.sh", "rule-2.out"), [there, there, False, False])
                self.assertEqual("rules of the task were NOT tried" in self.out, times == 2, self.out)

    @proves("P1082")
    @aside_from("to-the-end", "beside-lists")
    def test_a_look_at_the_rules_that_is_killed_goes_on_where_it_was(self):
        """A night with a kill now and then: each took away all that was found of the rules, and after the second the broken program was left as it was."""
        rules = [line[2:] for line in SHOW.split("\n") if line.startswith("- ")]
        for off, left in (("", ONCE), ("rules-go-on", DOUBLE)):
            with self.subTest(off=off):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                script, asked, killed = self.show(), [], []

                def kills(n, body):
                    text = body["messages"][-1]["content"]
                    if RULE in text and "You wrote this case before" not in text:
                        asked.append(text.split(RULE)[1].split("\n")[0])
                        if asked[-1] in rules[1:] and asked[-1] not in killed:
                            killed.append(asked[-1])
                            os.kill(self.worker_pid(), signal.SIGKILL)
                    return script(n, body)
                self.assertEqual(self.run_task(kills, *LOOKS, task=SHOW, check=""), 0, self.out)
                self.assertEqual(killed, rules[1:])
                self.assertEqual(self.text("show.py"), left, self.out)
                self.assertEqual("rules of the task were NOT tried" in self.out, bool(off), self.out)
                if not off:
                    self.assertEqual([asked.count(rule) for rule in rules], [1, 2, 2], asked)
                    self.assertIn("3 of the 3 rules in the task", self.out)
                self.assertEqual(self.there(".untildone/rules.json"), [False])

    @proves("P201")
    @aside_from("to-the-end", "beside-lists")
    def test_rules_for_which_no_case_could_be_tried_are_not_said_to_hold(self):
        script = self.show()

        def reply(n, body):
            if RULE in body["messages"][-1]["content"]:
                return {"case": "a file", "files": [], "commands": [["cat", "gone.txt"]], "must_print": ["c"]}
            return script(n, body)
        self.assertEqual(self.run_task(reply, *LOOKS, task=SHOW, check=""), 0, self.out)
        self.assertIn("NOT TRIED: no case could be run for 3 of the 3 rules", self.out)

    @proves("P201")
    def test_what_the_harness_made_for_a_case_is_not_missing(self):
        """The second try of a case wrote rule-1.sh, and the end of the first one took it away again."""
        self.assertEqual(self.run_task(self.show_second(), *LOOKS, task=SHOW, check=""), 0, self.out)
        self.assertEqual(self.text("show.py"), ONCE, self.out)
        self.assertFalse(self.journal("protected_restored"))

    @proves("P234")
    def test_a_case_with_a_wrong_answer_is_not_forgotten_for_another_one(self):
        """The model took over what the program prints for `c c`. That case was thrown away for a harmless one, unjudged: a false SUCCESS."""
        script = self.show()

        def reply(n, body):
            text = body["messages"][-1]["content"]
            if RULE in text:
                words = ["c", "d"] if "You wrote this case before" in text else ["c", "c"]
                return {"case": "some words", "files": [], "commands": [["python3", "show.py", *words]], "must_print": words}
            return script(n, body)
        self.assertEqual(self.run_task(reply, *LOOKS, task=SHOW, check=""), 0, self.out)
        self.assertEqual(self.text("show.py"), ONCE, self.out)

    @proves("P330", "P733")
    @aside_from("to-the-end", "beside-lists")
    def test_a_case_that_says_otherwise_than_the_example_is_dropped(self):
        """The example says what `a b` prints. A case that wants another thing of the same words was kept, and a right program worked on."""
        script = self.show()
        for command in (["python3", "show.py", "a", "b"], ["python3", "show.py", "one.txt"]):
            for without, kept in (("", False), ("case-example", True)):
                with self.subTest(command=command, without=without):
                    self.tearDown()
                    self.setUp()
                    self.put("example.sh", "python3 show.py a b\n")
                    self.put("example.out", "a\nb\n")
                    files = []
                    if command[2] == "one.txt":  # the same in a file of another name
                        self.put("example.sh", "python3 show.py words.txt\n")
                        self.put("words.txt", "a b\n")
                        files = [{"name": "one.txt", "content": "a b\n"}]
                    program = ONCE if not files else "import sys\nprint(*sorted(set(open(sys.argv[1]).read().split())), sep='\\n')\n"

                    def reply(n, body):
                        text = body["messages"][-1]["content"]
                        if RULE in text:
                            return {"case": "backwards", "files": files, "commands": [command], "must_print": ["b", "a"]}
                        if "What must command" in text:
                            return {"because": "so", "prints": ["b", "a"]}
                        if "What does each command print" in text:
                            return {"1": {"command": "x", "because": "so", "prints": ["b", "a"]}}
                        if "Which output is what the TASK says" in text:
                            return {"because": "so", "right": "A" if text.index("b\na") < text.index("a\nb") else "B"}
                        answer = script(n, body)
                        return {**answer, "content": program} if "content" in answer else answer
                    self.env["UNTILDONE_WITHOUT"] = without
                    code = self.run_task(reply, *LOOKS, task=SHOW, check="")
                    self.assertEqual((self.root / "rule-1.sh").exists(), kept, self.out)
                    self.assertEqual(code == 0, not kept, self.out)
                    self.assertEqual("NOT TRIED: no case could be run for 3 of the 3 rules" in self.out, not kept, self.out)     # it said that none was found broken
                    self.env["UNTILDONE_WITHOUT"] = ""

    @proves("P733")
    def test_a_case_with_other_files_in_the_folder_of_the_example_is_no_example(self):
        """The example names a folder, and so does the case, with other files in it. Each such case was dropped as the example itself, and the run was a
        SUCCESS with every rule tried. Data that the program opens by itself is the same."""
        for reads in ("sys.argv[1] + '/a.txt'", "'words/a.txt'", "'a.txt'"):
            with self.subTest(reads=reads):
                self.tearDown()
                self.setUp()
                named = ["words"] if "argv" in reads else ["all"]
                file = "a.txt" if reads == "'a.txt'" else "words/a.txt"
                self.put("example.sh", f"python3 show.py {named[0]}\n")
                self.put("example.out", "a\nb\n")
                (self.root / file).parent.mkdir(exist_ok=True)
                self.put(file, "a b\n")
                wrong = f"import sys\nprint(*sorted(open({reads}).read().split()), sep='\\n')\n"
                right = wrong.replace("sorted(", "sorted(set(").replace("split())", "split()))")

                def more(text, body):
                    if RULE in text:
                        return {"case": "a word twice", "files": [{"name": file, "content": "c c\n"}], "commands": [["python3", "show.py", *named]], "must_print": ["c"]}
                    if "What must command" in text:
                        return {"because": "each word once", "prints": ["c"]}
                    if "What does each command print" in text:
                        return {"1": {"command": "x", "because": "it is so", "prints": ["c"]}}
                    if "Which output is what the TASK says" in text:
                        return {"because": "so", "right": "A" if text.index("c\nc") > text.index("\nc\n") else "B"}
                script = self.writer("show.py", lambda text: right if "do not hold yet" in text else wrong, more)
                self.run_task(script, *LOOKS, task=SHOW, check="")
                self.assertEqual(self.text("show.py"), right, self.out)
                self.assertFalse([e for e in self.journal("rule_tried") if e["why"] == "the example says otherwise"])

    @proves("P330")
    @aside_from("to-the-end", "beside-lists")
    def test_a_rule_of_which_one_of_two_cases_was_run_is_tried(self):
        script = self.show(repaired=DOUBLE)

        def reply(n, body):
            text = body["messages"][-1]["content"]
            if RULE in text:                                                    # the second one says otherwise than the example
                second = "You wrote this case before" in text
                return {"case": "some words", "files": [], "commands": [["python3", "show.py", *("ab" if second else "cd")]], "must_print": ["b", "a"] if second else ["c", "d"]}
            return script(n, body)
        self.assertEqual(self.run_task(reply, *LOOKS, task=SHOW, check=""), 0, self.out)
        self.assertEqual([row["why"] for row in self.journal("rule_tried")], ["the example says otherwise"] * 3 + ["holds"] * 3)
        self.assertIn("3 of the 3 rules in the task, each with a case that the model thought up: none was found broken", self.out)
        self.assertNotIn("NOT TRIED", self.out)

    @proves("P733", "P201")
    def test_a_case_with_other_files_is_not_what_the_example_says(self):
        """`count.py box` of the example and of a case are not the same when the case has other files in box, or another file that the program reads by
        itself. Such cases were dropped without being run, the report said that no rule was found broken, and the run was a false SUCCESS."""
        folder = ("`python3 count.py FOLDER` counts words. box.out is what is printed for `python3 count.py box`.\n\n- It counts each word once.\n- It reads all files.\n- It prints one number.",
                  {"box/a.txt": "a b\n", "box.out": "2\n"}, "box", "import os, sys\nwords = [w for f in os.listdir(sys.argv[1]) for w in open(sys.argv[1] + '/' + f).read().split()]\n")
        fixed = ("`python3 count.py` counts the words in words.txt. box.out is what is printed for `python3 count.py`.\n\n- It counts each word once.\n- It reads all lines.\n- It prints one number.",
                 {"words.txt": "a b\n", "box.out": "2\n"}, "", "words = open('words.txt').read().split()\n")
        for task, files, argument, reads in (folder, fixed):
            for content, kept in (("c c\n", True), ("a b\n", False)):         # with the same files the person is right, whatever the model says
                with self.subTest(argument=argument, content=content):
                    self.tearDown()
                    self.setUp()
                    for name, text in files.items():
                        self.put(name, text)
                    command = ["python3", "count.py", *([argument] if argument else [])]

                    def more(text, body, argument=argument, command=command, content=content):
                        if RULE in text:
                            return {"case": "a word twice", "files": [{"name": "box/a.txt" if argument else "words.txt", "content": content}], "commands": [command], "must_print": ["1"]}
                        if "What must command" in text:
                            return {"because": "each word once", "prints": ["1"]}
                        if "What does each command print" in text:
                            return {"1": {"command": "x", "because": "it is so", "prints": ["1"]}}
                    script = self.writer("count.py", lambda text, reads=reads: reads + ("print(len(set(words)))\n" if "do not hold yet" in text else "print(len(words))\n"), more)
                    self.assertEqual(self.run_task(script, *LOOKS, task="Write count.py. " + task, check=""), 0, self.out)
                    self.assertEqual("set(words)" in self.text("count.py"), kept, self.out)
                    self.assertEqual(any(row.get("why") == "the example says otherwise" for row in self.journal("rule_tried")), not kept)

    @proves("P1054")
    def test_a_case_beside_the_folder_that_the_program_reads_is_written_again(self):
        """`total.py shop` reads shop/n.txt. A case that wrote n.txt beside it was judged by its own n.txt, and no right program could pass it."""
        goal = "`python3 total.py FOLDER` prints the sum of the numbers in FOLDER/n.txt. example.out is what is printed for `python3 total.py shop`.\n\n- It adds all numbers.\n- An empty line counts as nothing.\n- It prints one line."
        right = "import sys\nprint(sum(int(l) for l in open(sys.argv[1] + '/n.txt') if l.strip()))\n"
        wrong = right.replace(" if l.strip()", "").replace("int(l)", "int(l.strip() or 1)")                     # the example has no empty line
        for program, learns, code in ((right, False, 0), (right, True, 0), (wrong, True, 0)):
            with self.subTest(right=program == right, learns=learns):
                self.tearDown()
                self.setUp()
                self.put("shop/n.txt", "4\n9\n")
                self.put("example.out", "13\n")
                told = []

                def more(text, body):
                    if RULE in text:
                        if "is not in it" in text:
                            told.append(text)
                        folder = "case/" if learns and "is not in it" in text else ""
                        return {"case": "an empty line", "files": [{"name": folder + "n.txt", "content": "5\n\n2\n"}],
                                "commands": [["python3", "total.py", folder.strip("/") or "shop"]] * 2, "must_print": ["7", "7"]}
                    if "What must command" in text:
                        return {"because": "5 and 2", "prints": ["7"]}
                    if "What does each command print" in text:
                        return {k: {"command": "x", "because": "5 and 2", "prints": ["7"]} for k in "12"}
                script = self.writer("total.py", lambda text: right if "do not hold yet" in text else program, more, what="Print the sum")
                self.assertEqual(self.run_task(script, *LOOKS, task=goal, check=""), code, self.out)
                self.assertTrue(told and "shop" in told[0], self.out)
                self.assertEqual(self.text("total.py"), right, self.out)
                self.assertEqual(self.there("rule-1.sh"), [program == wrong], self.out)
                self.assertEqual("NOT TRIED: no case could be run" in self.out, not learns, self.out)

    @proves("P1089")
    def test_an_example_that_no_check_looked_at_is_named_and_not_passed_over(self):
        """Seven files with what must be printed, four were compared. The program was wrong in a fifth one, the run a SUCCESS, and nothing was said."""
        goal = ("`python3 calc.py FILE WORD` prints the sum or the largest of the numbers in FILE. The folder expected has what is printed for in.txt: expected/sum.txt is what is "
                "printed for `python3 calc.py in.txt sum`, and for largest it is largest.txt.")
        program = "import sys\nn = [int(l) for l in open(sys.argv[1]) if l.strip()]\nprint({'sum': sum(n), 'largest': min(n)}[sys.argv[2]])\n"
        for without, code in (("", 4), ("left-example", 0)):
            with self.subTest(without=without):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = ",".join(filter(None, ("tried-rules", without)))
                self.put("in.txt", "4\n9\n")
                self.put("expected/sum.txt", "13\n")
                self.put("expected/largest.txt", "9\n")
                self.put("expected/notes.txt", "mine, and the task does not speak of it\n")
                script = self.writer("calc.py", lambda text: program, what="Print the sum")
                self.assertEqual(self.run_task(script, *LOOKS, task=goal, check=""), code, self.out)
                self.assertEqual("none compares the result with your example expected/largest.txt." in self.out, code == 4, self.out)
        self.env["UNTILDONE_WITHOUT"] = "tried-rules"
        both = "for w in sum largest; do python3 calc.py in.txt $w | diff - expected/$w.txt || exit 1; done"
        self.assertEqual(self.cli("rework", "--step", "1", "--check", both, *self.options(*LOOKS, "--effort", "3"))[0], 5, self.out)     # a check of the person looks at all of them
        self.assertNotIn("none compares", self.out)

    @proves("P713")
    def test_a_yes_that_does_not_answer_what_is_open_says_so(self):
        """`--accept` on an example that nothing was compared with: "task 1 is in line again", all of it ran, and the same UNPROVEN came without a word why."""
        goal = ("`python3 calc.py FILE WORD` prints the sum or the largest of the numbers in FILE. The folder expected has what is printed for in.txt: expected/sum.txt is what is "
                "printed for `python3 calc.py in.txt sum`, and for largest it is largest.txt.")
        program = "import sys\nn = [int(l) for l in open(sys.argv[1]) if l.strip()]\nprint({'sum': sum(n), 'largest': max(n)}[sys.argv[2]])\n"
        self.env["UNTILDONE_WITHOUT"] = "tried-rules,yes-seen"                                                # with that rule the yes does answer it (P1075)
        for name, text in (("TASK.md", f"# Goal\n\n{goal}\n"), ("in.txt", "4\n9\n"), ("expected/sum.txt", "13\n"), ("expected/largest.txt", "9\n")):
            self.put(name, text)
        self.model(self.writer("calc.py", lambda text: program, what="Print the sum"))
        self.cli("queue", "add", "TASK.md")
        self.assertEqual(self.cli("queue", "run", *self.options(*LOOKS, "--effort", "3"))[0], 0, self.out)
        self.assertIn("none compares the result with your example expected/largest.txt", self.out)
        self.assertEqual(self.cli("queue", "rework", "1", "--accept")[0], 0, self.out)
        self.assertIn("task 1 is in line again", self.out)
        self.assertIn("does not answer this, so the task can end as UNPROVEN again: every check passes, but none compares the result with your example expected/largest.txt", self.out)
        self.assertIn('queue rework 1 --step N --check "COMMAND"', self.out)

    @proves("P713")
    def test_a_yes_does_not_answer_that_a_program_never_looks_at_its_input(self):
        """A program with the answer typed in: a yes cannot make that proven, and it says so at once, not after another run."""
        self.env["UNTILDONE_WITHOUT"] = "tried-rules"
        for name, text in (("TASK.md", "# Goal\n\n`python3 add.py FILE` adds the numbers in FILE. in.out is what is printed for `python3 add.py in.txt`.\n"), ("in.txt", "4\n9\n"), ("in.out", "13\n")):
            self.put(name, text)
        self.model(self.writer("add.py", lambda text: "import sys\nopen(sys.argv[1])\nprint(13)\n", what="Print the sum"))
        self.cli("queue", "add", "TASK.md")
        self.assertEqual(self.cli("queue", "run", *self.options(*LOOKS, "--effort", "3"))[0], 0, self.out)
        self.assertIn("UNPROVEN", self.out)
        self.cli("queue", "rework", "1", "--accept")
        self.assertIn("does not answer this, so the task can end as UNPROVEN again", self.out)

    @proves("P1063")
    def test_an_example_whose_command_follows_from_the_others_is_compared(self):
        """Seven files with what must be printed; the task wrote four commands out and named the rest. A right program was UNPROVEN, and a wrong one was not repaired."""
        goal = ("`python3 calc.py FILE COMMAND` prints what COMMAND asks for about the numbers in FILE:\n\n- `sum`: all together.\n- `largest`: the largest one.\n- `first COUNT`: the first "
                "COUNT.\n\nThe folder expected has what is printed for it: sum.txt for `python3 calc.py in.txt sum`, first-1.txt for `python3 calc.py in.txt first 1`, and largest.txt.")
        right = ("import sys\nn = [int(l) for l in open(sys.argv[1]) if l.strip()]\n"
                 "print({'sum': lambda: sum(n), 'largest': lambda: max(n), 'first': lambda: n[0]}[sys.argv[2]]())\n")
        wrong = right.replace("max(n)", "min(n)")
        for program, without, code in ((right, "", 0), (right, "same-way", 4), (wrong, "", 5), (wrong, "same-way", 4)):
            with self.subTest(wrong=program == wrong, without=without):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = ",".join(filter(None, ("tried-rules", without)))
                self.put("in.txt", "4\n9\n")
                self.put("expected/sum.txt", "13\n")
                self.put("expected/first-1.txt", "4\n")
                self.put("expected/largest.txt", "9\n")
                script = self.writer("calc.py", lambda text: program, what="Print the sum")
                self.assertEqual(self.run_task(script, *LOOKS, "--effort", "3", task=goal, check=""), code, self.out)
                self.assertEqual("`python3 calc.py in.txt largest` prints what is in expected/largest.txt" in self.out, program == right and not without, self.out)

    @proves("P1069")
    def test_a_check_that_looks_at_all_examples_by_itself_takes_the_place_of_the_old_one(self):
        """`bash all.sh` names no example. Beside the old check, which compares one, the other was said to be compared by nobody: UNPROVEN, for ever."""
        goal = ("`python3 calc.py FILE WORD` prints the sum or the largest of the numbers in FILE. The folder expected has what is printed for in.txt: expected/sum.txt is what is "
                "printed for `python3 calc.py in.txt sum`, and for largest it is largest.txt.")
        calc = "import sys\nn = [int(l) for l in open(sys.argv[1]) if l.strip()]\nprint({'sum': sum(n), 'largest': max(n)}[sys.argv[2]])\n"
        self.env["UNTILDONE_WITHOUT"] = "tried-rules"
        for name, text in (("in.txt", "4\n9\n"), ("expected/sum.txt", "13\n"), ("expected/largest.txt", "9\n"),
                           ("all.sh", "for w in sum largest; do python3 calc.py in.txt $w | diff - expected/$w.txt || exit 1; done\n")):
            self.put(name, text)
        self.assertEqual(self.run_task(self.writer("calc.py", lambda text: calc, what="Print the sum"), *LOOKS, task=goal, check=""), 4, self.out)
        self.assertEqual(self.cli("rework", "--step", "1", "--check", "bash all.sh", *self.options(*LOOKS, "--effort", "2"))[0], 0, self.out)

    @proves("P1075")
    def test_who_says_that_the_result_is_right_has_looked_at_what_nothing_compared(self):
        """Real: the program was right, the report said "Look at it yourself", the person did and said so with --accept. The run began again and ended
        with the same UNPROVEN. The yes is for the program that the person saw: after other words it counts no more."""
        goal = ("`python3 calc.py FILE WORD` prints the sum or the largest of the numbers in FILE. The folder expected has what is printed for in.txt: expected/sum.txt is what is "
                "printed for `bash sum.sh`, and for largest it is largest.txt.")
        program = "import sys\nn = [int(l) for l in open(sys.argv[1]) if l.strip()]\nprint({'sum': sum(n), 'largest': max(n)}[sys.argv[2]])\n"
        for without in ("", "yes-seen"):
            with self.subTest(without=without):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = ",".join(filter(None, ("tried-rules", without)))
                self.put("in.txt", "4\n9\n")
                self.put("sum.sh", "python3 calc.py in.txt sum\n")                                              # watched over from the moment its step is done
                self.put("expected/sum.txt", "13\n")
                self.put("expected/largest.txt", "9\n")
                self.put("TASK.md", goal)
                self.model(self.writer("calc.py", lambda text: program + "# again\n" if "a comment" in text else program, what="Print the sum"))
                self.cli("queue", "add", "TASK.md")
                run = lambda: self.cli("queue", "run", *self.options(*LOOKS, "--effort", "3"))[0]
                row = lambda: json.loads((self.base / "line/queue.json").read_text())[0]["result"]
                self.assertEqual(run(), 0, self.out)
                self.assertIn("none compares the result with your example expected/largest.txt", row())
                self.assertEqual(self.cli("queue", "rework", "1", "--accept")[0], 0, self.out)
                self.assertEqual(run(), 0, self.out)
                self.assertEqual(row().startswith("done, every check passed"), not without, row())
                self.assertEqual("You said that the result is right, and nothing else looked at: expected/largest.txt" in self.out, not without, self.out)
                if not without:
                    self.assertEqual(run(), 0, self.out)
                    self.assertEqual(self.cli("run", *self.options(*LOOKS))[0], 0, self.out)                     # and it stays so
                    saw = self.text("calc.py")
                    self.put("calc.py", saw.replace("max(n)", "min(n)"))
                    self.assertEqual(self.cli("run", *self.options(*LOOKS))[0], 4, self.out)                     # nobody has looked at this program
                    self.assertIn("none compares the result with your example expected/largest.txt", self.out)
                    self.put("calc.py", saw)
                    self.assertEqual(self.cli("queue", "rework", "1", "--accept")[0], 0, self.out)
                    self.assertEqual(self.cli("run", *self.options(*LOOKS))[0], 0, self.out)
                    self.assertEqual(self.cli("queue", "rework", "1", "put a comment at the end")[0], 0, self.out)
                    run()
                    self.assertFalse(row().startswith("done, every check passed"), row())                       # another program, which nobody has seen

    @proves("P1075")
    def test_a_yes_does_not_count_for_a_program_that_was_changed_before_the_next_run(self):
        """--accept, then an edit by hand, then the run: the yes was said of the program of before, and a wrong one was a SUCCESS."""
        goal = ("`python3 calc.py FILE WORD` prints the sum or the largest of the numbers in FILE. The folder expected has what is printed for in.txt: expected/sum.txt is what is "
                "printed for `bash sum.sh`, and for largest it is largest.txt.")
        program = "import sys\nn = [int(l) for l in open(sys.argv[1]) if l.strip()]\nprint({'sum': sum(n), 'largest': max(n)}[sys.argv[2]])\n"
        self.env["UNTILDONE_WITHOUT"] = "tried-rules"
        for name, text in (("in.txt", "4\n9\n"), ("sum.sh", "python3 calc.py in.txt sum\n"), ("expected/sum.txt", "13\n"), ("expected/largest.txt", "9\n"), ("TASK.md", goal)):
            self.put(name, text)
        self.model(self.writer("calc.py", lambda text: program, what="Print the sum"))
        self.cli("queue", "add", "TASK.md")
        self.assertEqual(self.cli("queue", "run", *self.options(*LOOKS, "--effort", "3"))[0], 0, self.out)
        for changed, code in ((program.replace("max(n)", "min(n)"), 4), (program, 0)):
            with self.subTest(code=code):
                if code == 0:
                    self.put("calc.py", program)                                                                # changed before the yes: that is what they looked at
                self.assertEqual(self.cli("queue", "rework", "1", "--accept")[0], 0, self.out)
                self.put("calc.py", changed)
                self.assertEqual(self.cli("run", *self.options(*LOOKS))[0], code, self.out)

    @proves("P1069")
    def test_a_check_for_the_example_that_was_missing_does_not_throw_away_the_others(self):
        """The report named the example that nothing was compared with. The person gave a check for it, and the next report named the one that had been compared
        before: so it went on for ever, and a right program was never a SUCCESS."""
        folder = ("`python3 calc.py FILE WORD` prints the sum or the largest of the numbers in FILE. The folder expected has what is printed for in.txt: expected/sum.txt is what is "
                  "printed for `python3 calc.py in.txt sum`, and for largest it is largest.txt.")
        pairs = "Write calc.py: `python3 calc.py FILE` prints the sum of the numbers in FILE. " + " ".join(f"{c}.in and {c}.out are an example." for c in "abcde")
        calc = "import sys\nn = [int(l) for l in open(sys.argv[1]) if l.strip()]\nprint({'sum': sum(n), 'largest': max(n)}[(sys.argv + ['sum'])[2]])\n"
        cases = [(folder, {"in.txt": "4\n9\n", "expected/sum.txt": "13\n", "expected/largest.txt": "9\n"}, "expected/largest.txt", "python3 calc.py in.txt largest | diff - expected/largest.txt"),
                 (pairs, {f"{c}.{end}": text for n, c in enumerate("abcde", 3) for end, text in (("in", f"{n}\n1\n"), ("out", f"{n + 1}\n"))}, "e.out",
                  "python3 calc.py d.in | diff - d.out && python3 calc.py e.in | diff - e.out")]
        which = lambda text, body: {"command": "python3 calc.py a.in"} if "belong together" in text else None                          # noqa: E731
        for goal, files, missing, check in cases:
            for without, wrong, code in (("", False, 0), ("proof-stays", False, 4), ("", True, 5)):
                with self.subTest(missing=missing, without=without, wrong=wrong):
                    self.tearDown()
                    self.setUp()
                    self.env["UNTILDONE_WITHOUT"] = ",".join(filter(None, ("tried-rules", without)))
                    for name, text in files.items():
                        self.put(name, text)
                    program = calc.replace("max(n)", "min(n)").replace("sum(n)", "sum(n) + (n[0] == 7)") if wrong else calc       # only the last example shows it
                    self.assertEqual(self.run_task(self.writer("calc.py", lambda text: program, which, what="Print the sum"), *LOOKS, task=goal, check=""), 4, self.out)
                    self.assertIn(missing, self.out.split("\n")[0], self.out)
                    again = self.cli("rework", "--step", "1", "--check", check, *self.options(*LOOKS, "--effort", "2"))
                    self.assertEqual(again[0], code, self.out)
                    self.assertEqual("none compares" in self.out, code == 4, self.out)
                    steps = json.loads((self.root / ".untildone/state.json").read_text())["steps"]
                    self.assertEqual([s["check_from"] for s in steps], ["user"] if without else ["model", "user"])

    @proves("P1063")
    def test_files_listed_behind_the_shown_commands_are_compared_with_their_command(self):
        """The command was shown for two files and the third was only listed. It was never compared: a right program was UNPROVEN in every run."""
        goal = ("`python3 calc.py FILE WORD` prints what WORD asks for of the numbers in FILE. The words:\n\n- `sum`: the sum.\n- `count`: how many.\n- `largest`: the largest.\n\n"
                "The folder expected has what is printed for in.txt: sum.txt for `python3 calc.py in.txt sum`, count.txt for `python3 calc.py in.txt count` and largest.txt.")
        right = "import sys\nn = [int(l) for l in open(sys.argv[1]) if l.strip()]\nprint({'sum': sum, 'count': len, 'largest': max}[sys.argv[2]](n))\n"
        for program, without, code in ((right, "", 0), (right, "same-way", 4), (right.replace(": max", ": min"), "", 5)):
            with self.subTest(right=program == right, without=without):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = ",".join(filter(None, ("tried-rules", without)))
                self.put("in.txt", "4\n9\n")
                for name, text in (("sum", "13\n"), ("count", "2\n"), ("largest", "9\n")):
                    self.put(f"expected/{name}.txt", text)
                script = self.writer("calc.py", lambda text, program=program: program, what="Print the sum")
                self.assertEqual(self.run_task(script, *LOOKS, "--effort", "3", task=goal, check=""), code, self.out)

    def show_second(self):
        script = self.show()

        def reply(n, body):
            text = body["messages"][-1]["content"]
            if RULE in text and "You wrote this case before" not in text:
                return {"case": "one word", "files": [], "commands": [["python3", "show.py", "c"]], "must_print": ["c"]}
            return script(n, body)
        return reply

    @proves("P190")
    def test_a_program_that_does_not_run_in_a_copy_is_not_said_to_crash(self):
        """What a link leads to is not in the copy: a right program was said to crash for every input and to print the same for all of them."""
        (self.base / "prices.txt").write_text("fig 3\n")
        os.symlink(self.base / "prices.txt", self.root / "prices.txt")
        self.put("n.txt", "fig\nfig\n")
        self.put("n.out", "6\n")
        program = "import sys\nprices = dict(l.split() for l in open('prices.txt'))\nprint(sum(int(prices.get(l.strip(), 0)) for l in open(sys.argv[1])))\n"
        goal = "Write sum.py: `python3 sum.py FILE` prints what the things in FILE cost by prices.txt. n.out is what is printed for `python3 sum.py n.txt`."
        self.assertEqual(self.run_task(self.writer("sum.py", lambda text: program, what="Print the sum"), "--rework", "0", "--hours", "0.05", task=goal, check=""), 0, self.out)
        self.assertNotIn("it crashes", self.out)
        self.assertIn("could not be tried", self.out)

    @proves("P731")
    def test_a_typed_answer_for_an_input_of_one_line_is_no_success(self):
        """The one line was the first line too: nothing but the empty file changed what was printed, and the run ended with SUCCESS."""
        head = "import sys\nd = open(sys.argv[1]).read().split()\n"
        typed, real = head + "print(19 if d else 'nothing')\n", head + "print(sum(map(int, d)) if d else 'nothing')\n"
        goal = "Write sum.py: `python3 sum.py FILE` prints the sum of the numbers in FILE. n.out is what is printed for `python3 sum.py n.txt`."
        for program, without, code in ((typed, "", 4), (typed, "one-line", 0), (real, "", 0)):
            with self.subTest(program=program, without=without):
                self.put("n.txt", "7 3 9\n")
                self.put("n.out", "19\n")
                self.env["UNTILDONE_WITHOUT"] = without
                self.assertEqual(self.run_task(self.writer("sum.py", lambda text: program, what="Print the sum"), "--rework", "0", "--hours", "0.05", task=goal, check=""), code, self.out)
                self.assertEqual("prints the same whatever is in n.txt" in self.out, code == 4, self.out)
                self.assertEqual(self.text("n.txt"), "7 3 9\n")
                self.again()
                (self.root / "sum.py").unlink()

    @proves("P781")
    def test_a_right_program_whose_answer_survives_a_missing_line_is_a_success(self):
        """Nothing that was tried touched the title, and the person read that the program prints the same whatever is in the file."""
        head = "import re, sys\nm = re.search('<title>(.*?)</title>', open(sys.argv[1]).read())\n"
        typed, real = head + "print('My page' if m else '')\n", head + "print(m[1] if m else '')\n"
        goal = "Write title.py: `python3 title.py FILE` prints the title of the page in FILE. p.out is what is printed for `python3 title.py p.html`."
        for program, without, code in ((real, "", 0), (real, "other-lines", 4), (typed, "", 4)):
            with self.subTest(program=program, without=without):
                self.put("p.html", "<title>My page</title>\n<p>text</p>\n<p>more</p>\n")
                self.put("p.out", "My page\n")
                self.env["UNTILDONE_WITHOUT"] = without
                self.assertEqual(self.run_task(self.writer("title.py", lambda text: program, what="Print the title"), "--rework", "0", "--hours", "0.05", task=goal, check=""), code, self.out)
                self.assertEqual("prints the same whatever is in p.html" in self.out, code == 4, self.out)
                self.assertEqual(self.text("p.html"), "<title>My page</title>\n<p>text</p>\n<p>more</p>\n")
                self.again()
                (self.root / "title.py").unlink()

    @proves("P191")
    def test_words_that_the_task_gives_the_program_are_not_typed_in(self):
        """`no mistakes` for a file that has the word no in it: the right program failed its check for ever."""
        self.put("n.txt", "yes 1\nno 2\n")
        self.put("n.out", "no mistakes\n")
        program = "import sys\nbad = [l for l in open(sys.argv[1]) if l.strip() and not l.split()[-1].isdigit()]\nprint(f'{len(bad)} mistakes' if bad else 'no mistakes')\n"
        goal = "Write look.py: `python3 look.py FILE` prints `no mistakes` when each line of FILE ends with a number. n.out is what is printed for `python3 look.py n.txt`."
        self.assertEqual(self.run_task(self.writer("look.py", lambda text: program, what="Print the mistakes"), "--rework", "0", "--effort", "3", "--hours", "0.05", task=goal, check=""), 0, self.out)

    @proves("P191", "P293")
    def test_an_answer_that_is_typed_in_is_seen_through_a_script(self):
        """The same example as a script of the person: nothing was tried with another input, and the typed answer was a SUCCESS."""
        real = "import sys\nprint(max([l.strip() for l in open(sys.argv[1]) if l.strip()], default=''))\n"
        goal = "Write last.py: `python3 last.py FILE` prints the last fruit of the alphabet. n.out is what is printed for `bash try.sh`."
        self.put("n.txt", "apple\npear\nfig\n")
        self.put("n.out", "pear\n")
        self.put("try.sh", "python3 last.py n.txt\n")
        script = self.writer("last.py", lambda text: real if "is typed into the program" in text else "print('pear')\n", what="Print the last fruit")
        self.assertEqual(self.run_task(script, "--rework", "0", "--hours", "0.05", task=goal, check=""), 0, self.out)
        self.assertEqual(self.text("last.py"), real)
        self.assertIn("variations of what goes in", self.out)
        self.assertEqual(self.text("n.txt"), "apple\npear\nfig\n")

    @proves("P191", "P293")
    def test_a_script_that_makes_its_file_anew_does_not_need_what_was_in_it(self):
        self.put("list.txt", "buy milk\n")
        self.put("n.out", "1 buy milk\n")
        self.put("try.sh", "rm -f list.txt\npython3 todo.py add 'buy milk'\npython3 todo.py list\n")
        program = ("import sys\nif sys.argv[1] == 'add':\n    open('list.txt', 'a').write(sys.argv[2] + '\\n')\nelse:\n"
                   "    for n, line in enumerate(open('list.txt'), 1):\n        print(n, line.strip())\n")
        goal = "Write todo.py: `python3 todo.py add TEXT` keeps TEXT in list.txt and `python3 todo.py list` prints all with a number. n.out is what is printed for `bash try.sh`."
        self.assertEqual(self.run_task(self.writer("todo.py", lambda text: program, what="Keep a list"), "--rework", "0", "--effort", "3", "--hours", "0.05", task=goal, check=""), 0, self.out)

    @proves("P787")
    def test_what_a_program_keeps_is_not_typed_in(self):
        """The check itself had run the program before, so with an empty file it still had all entries: a right program was FAILED. One that keeps
        its first answer and never looks again is no SUCCESS for that."""
        bank = ("import json, os, sys\nkept = json.load(open('bank.json')) if os.path.exists('bank.json') else {}\nfor line in open(sys.argv[1]):\n"
                "    key, _, rest = line.strip().partition(' ')\n    if key:\n        kept[key] = rest\njson.dump(kept, open('bank.json', 'w'))\n"
                "for key in sorted(kept):\n    print(key, kept[key])\n")
        stale = ("import os, sys\nif not os.path.exists('bank.json'):\n    open('bank.json', 'w').write(open(sys.argv[1]).read())\n"
                 "print(open('bank.json').read(), end='')\n")
        typed = "import sys\nopen('bank.json', 'w').write(sys.argv[1])\nprint('k1 rent')\nprint('k2 milk')\n"
        goal = ("Write bank.py: `python3 bank.py FILE` takes the entries of FILE into bank.json, where those of all earlier runs are kept, and prints all entries, sorted. "
                "n.out is what is printed for `python3 bank.py n.txt`.")
        for program, without, code in ((bank, "", 0), (bank, "kept-not-typed", 5), (stale, "", 4), (typed, "", 5)):
            with self.subTest(program=program, without=without):
                self.tearDown()
                self.setUp()
                self.put("n.txt", "k1 rent\nk2 milk\n")
                self.put("n.out", "k1 rent\nk2 milk\n")
                self.env["UNTILDONE_WITHOUT"] = without
                self.assertEqual(self.run_task(self.writer("bank.py", lambda text: program, what="Keep the entries"), "--rework", "0", "--effort", "1", "--hours", "0.1", task=goal, check=""), code, self.out)

    @proves("P788")
    def test_what_is_done_with_a_file_is_not_what_comes_out(self):
        """`prints what is in notes.txt, sorted`: what came out was compared with notes.txt as it is, and the right program was FAILED."""
        sort = "print(*sorted(open('notes.txt').read().split()), sep='\\n')\n"
        write = "import sys\nopen(sys.argv[1], 'w').write('a\\nb\\n' if open('notes.txt').read() else '')\n"
        fixed, wrong = "print('b')\nprint('a')\n", "print('b')\n"
        for program, said, without, code in ((sort, "`python3 p.py` prints what is in notes.txt, sorted.", "", 4), (sort, "`python3 p.py` prints what is in notes.txt, sorted.", "said-to-its-end", 5),
                                             (sort, "`python3 p.py` prints the content of notes.txt in the order of the alphabet.", "", 4),
                                             (write, "`python3 p.py new.txt` writes what is in notes.txt into new.txt, sorted.", "", 4),
                                             (fixed, "`python3 p.py` prints what is in notes.txt.", "", 0), (wrong, "`python3 p.py` prints what is in notes.txt, and nothing else.", "", 5)):
            with self.subTest(said=said, program=program, without=without):
                self.tearDown()
                self.setUp()
                self.put("notes.txt", "b\na\n")
                self.env["UNTILDONE_WITHOUT"] = without
                self.assertEqual(self.run_task(self.writer("p.py", lambda text: program, what="Show the notes"), "--rework", "0", "--effort", "1", "--hours", "0.1", task="Write p.py. " + said, check=""), code, self.out)

    @proves("P230", "P292")
    def test_what_the_person_says_after_a_doubt_is_a_step_of_its_own(self):
        """`rework "..."` after UNPROVEN went to the step that repairs the cases of the model: one attempt, and what the person wanted was nowhere."""
        self.assertEqual(self.run_task(self.show(repaired=DOUBLE + "# {}\n"), *LOOKS, task=SHOW, check=""), 4, self.out)
        asked = len(self.state()["steps"])
        code, _ = self.cli("rework", "print a line `end` last, only when no word is given", "--check", "python3 show.py | grep -q end", *self.options(*LOOKS))
        steps = self.state()["steps"]
        self.assertEqual(len(steps), asked + 1, self.out)
        self.assertFalse(steps[-1].get("suspected"))
        self.assertNotIn("print a line", steps[-2].get("said", ""))
        self.assertEqual(code, 5, self.out)        # the check of the person does not pass: that is no doubt of the model
        self.assertIn("FAILED: ", self.out)

    @proves("P230", "P292")
    def test_a_check_of_the_person_is_no_guess_of_the_model(self):
        """`rework --step 2 --check` put it in the place of the cases, and when it failed the report said: UNPROVEN, the model thought up cases."""
        self.assertEqual(self.run_task(self.show(repaired=DOUBLE + "# {}\n"), *LOOKS, task=SHOW, check=""), 4, self.out)
        code, _ = self.cli("rework", "--step", "2", "--check", "python3 show.py x x | grep -c x | grep -q 1", *self.options(*LOOKS, "--effort", "4"))
        self.assertEqual(code, 5, self.out)
        self.assertIn("FAILED: ", self.out)

    @proves("P231")
    def test_a_program_that_asks_whether_there_is_a_terminal_does_not_wait_in_one(self):
        """It reads what is piped into it, and nothing in a terminal: right, and yet its repair was asked for, and the run was FAILED."""
        program = "import sys\nextra = '' if sys.stdin.isatty() else sys.stdin.read()\nprint(len((open(sys.argv[1]).read() + extra).split()))\n"
        goal = "Write count.py: `python3 count.py FILE` prints the number of words in FILE. n.out is what is printed for `python3 count.py n.txt`."
        self.put("n.txt", "red fox\n")
        self.put("n.out", "2\n")
        self.assertEqual(self.run_task(self.writer("count.py", lambda text: program, what="Count the words"), "--rework", "0", "--effort", "3", "--hours", "0.1", task=goal, check=""), 0, self.out)
        self.assertEqual(len(self.state()["steps"]), 1)
