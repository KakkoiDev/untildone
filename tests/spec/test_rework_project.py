"""`untildone rework` on a project of four steps and three files: what is taken up, what is left, and what the person reads."""
import signal

import test_projects
from harness import LOOK, WRITE, Case, aside_from, kind, proves, shell, wants_file
from test_projects import MAIN, MONEY, STOCK

TOTAL = MAIN + "print('total 2.50')\n"
ROWS = [("shop/money.py", "python3 -c 'from shop.money import show; print(show(250))' | grep -qx 2.50"),
        ("shop/stock.py", "python3 -c 'from shop.stock import line; print(line(\"a\", 5))' | grep -qx 'a 0.05'"),
        ("main.py", "python3 main.py | grep -qx 'tea 2.50'"),
        ("main.py", "python3 main.py | grep -qx 'total 2.50'")]
FILES = {"shop/money.py": MONEY, "shop/stock.py": STOCK, "main.py": TOTAL}
SMALL = "def line(name, cents):\n    return name + ' ' + str(cents // 100) + '.' + str(cents % 100)\n"        # right for 250, wrong for 5
SIGNS = "def show(cents):\n    return ('-' if cents < 0 else '') + f'{abs(cents) // 100}.{abs(cents) % 100:02d}'\n"
BELOW = "import unittest\nfrom shop.money import show\n\nclass T(unittest.TestCase):\n    def test_below(self):\n        self.assertEqual(show(-5), '-0.05')\n"
WORDS = "an amount below zero must show as -0.05"


class ReworkProject(Case):
    writes, work, statuses = test_projects.Project.writes, test_projects.Project.work, test_projects.Project.statuses

    def made(self, files=FILES, code=0):
        self.put("TASK.md", "A shop.\n\n## Steps\n" + "".join(f"- [ ] Write {name}\n  check: `{check}`\n" for name, check in ROWS))
        self.assertEqual(self.work(files, rows=ROWS), code, self.out)

    def rework(self, script, *args):
        self.model(script)
        return self.cli("rework", *args, *self.options("--effort", "6", "--rework", "0", "--turns", "4"))

    def worked_on(self, since):
        return {r["step"] for r in self.journal("turn")[since:]}

    @proves("P161")
    def test_the_step_that_was_given_up_is_the_only_one_worked_on(self):
        self.made({**FILES, "shop/stock.py": SMALL}, 5)
        self.assertEqual(self.statuses(), ["done", "settled", "done", "done"], self.out)
        self.assertIn("untildone rework", self.out)
        turns = len(self.journal("turn"))
        code, out = self.rework(self.writes(FILES, ROWS))
        self.assertEqual((code, self.worked_on(turns), self.statuses()), (0, {2}, ["done"] * 4), out)

    @proves("P161")
    def test_the_steps_behind_the_named_one_are_checked_again(self):
        self.made({**FILES, "shop/stock.py": "def line(:\n"}, 5)
        self.assertEqual(self.statuses(), ["done", "settled", "settled", "settled"], self.out)
        turns = len(self.journal("turn"))
        code, out = self.rework(self.writes(FILES, ROWS), "--step", "2")
        self.assertEqual((code, self.worked_on(turns), self.statuses()), (0, {2}, ["done"] * 4), out)

    def below(self, off=""):
        """The words of a person about what no check looks at, which is in another file than the one that is shown first."""
        self.made()
        self.env["UNTILDONE_WITHOUT"] = off
        asked = []
        right = self.writes({**FILES, "shop/money.py": SIGNS}, ROWS)

        def script(n, body):
            last = body["messages"][-1]["content"]
            if "with ONE test that shows this mistake" in last:
                asked.append(last)
                return "```\n" + BELOW + "```"
            return right(n, body)
        code, out = self.rework(script, WORDS)
        return code, out, asked

    @proves("P750", "P165")
    def test_the_test_of_the_words_may_be_about_any_file_of_the_program(self):
        code, out, asked = self.below()
        self.assertIn("THE PROGRAM main.py\n", asked[0])
        self.assertIn("ANOTHER FILE OF THE PROGRAM shop/money.py\n" + MONEY.strip(), asked[0])
        self.assertEqual([r["shows"] for r in self.journal("failing_test")], [True], out)          # it failed first
        self.assertEqual((code, self.text("shop/money.py"), self.statuses()), (0, SIGNS, ["done"] * 5), out)
        self.assertIn("SUCCESS", out)

    @proves("P750")
    def test_without_the_rule_one_file_is_shown(self):
        _, _, asked = self.below("test-of-all")
        self.assertNotIn("shop/money.py", asked[0])

    @proves("P749")
    def test_words_that_only_approve_change_nothing(self):
        self.made()
        for words in ("that is fine", "OK", "looks good, thanks!", "No, it is fine.", "Perfect, everything works"):
            with self.subTest(words):
                code, out = self.rework(lambda n, body: WRITE, words)
                self.assertEqual((code, len(self.requests), len(self.state()["steps"])), (3, 0, 4), out)
                self.assertIn('say what: untildone rework "', out)
        self.assertEqual(self.cli("run", *self.options())[0], 0, self.out)          # the task is as finished as before

    @proves("P749")
    def test_words_that_approve_and_ask_are_work(self):
        for words, off in (("it is fine but the total is missing", ""), ("make it look good", ""), ("it is not fine", ""), ("that is fine", "fine-is-fine")):
            with self.subTest(words):
                self.again()
                self.made()
                self.env["UNTILDONE_WITHOUT"] = off
                self.rework(lambda n, body: LOOK, words)
                self.assertEqual(self.state()["steps"][-1]["text"], words, self.out)
                self.env["UNTILDONE_WITHOUT"] = ""
                for file in FILES:
                    (self.root / file).unlink()

    @proves("P749")
    def test_approval_of_a_result_with_a_step_left_names_the_command_for_it(self):
        self.made({**FILES, "shop/stock.py": SMALL}, 5)
        code, out = self.rework(lambda n, body: WRITE, "that is fine")
        self.assertEqual((code, len(self.requests)), (3, 0), out)
        self.assertIn("To have them worked on: untildone rework", out)

    @proves("P161")
    def test_after_the_time_limit_twice_and_while_another_run_goes_on(self):
        self.put("TASK.md", "A shop.\n\n## Steps\n" + "".join(f"- [ ] Write {name}\n  check: `{check}`\n" for name, check in ROWS))
        right = self.writes(FILES, ROWS)
        self.model(lambda n, body: right(n, body) if n == 0 else ("hang",))
        self.assertEqual(self.cli("run", "TASK.md", *self.options("--hours", "0.002", "--rework", "0"))[0], 2, self.out)
        self.assertIn("To go on with it:               untildone run", self.out)
        for _ in range(2):
            self.model(lambda n, body: ("hang",))
            code, out = self.cli("rework", *self.options("--hours", "0.002", "--rework", "0"))
            self.assertEqual((code, self.text("shop/money.py")), (2, MONEY), out)
            self.assertIn("untildone run", out)
        self.model(lambda n, body: ("hang",))
        other = self.start("rework", *self.options("--first-token-seconds", "60", "--idle-seconds", "60", "--turn-seconds", "90"))
        self.wait_for(lambda: self.requests)
        code, out = self.cli("rework", "the total is wrong", *self.options())
        self.assertEqual(code, 3, out)
        self.assertIn("type it again when that run has ended", out)
        self.assertIn("untildone status", out)
        other.send_signal(signal.SIGINT)
        other.communicate(timeout=30)
        self.assertEqual(len(self.state()["steps"]), 4)
        code, out = self.rework(right)
        self.assertEqual((code, self.statuses()), (0, ["done"] * 4), out)

    @proves("P161")
    def test_what_the_person_changed_between_two_runs_is_kept(self):
        self.made({**FILES, "shop/stock.py": SMALL}, 5)
        self.put("shop/money.py", MONEY + "# mine\n")
        self.put("shop/stock.py", "# mine\n" + SMALL)
        code, out = self.rework(lambda n, body: shell("echo ruined > main.py; echo x > shop/money.py") if kind(body) == "action" else "```\nzzz(\n```")
        self.assertEqual(code, 5, out)
        self.assertEqual((self.text("shop/money.py"), self.text("shop/stock.py"), self.text("main.py")), (MONEY + "# mine\n", "# mine\n" + SMALL, TOTAL), out)
        code, out = self.rework(self.writes({**FILES, "shop/money.py": MONEY + "# mine\n"}, ROWS))
        self.assertEqual((code, self.text("shop/money.py")), (0, MONEY + "# mine\n"), out)


RULES = ("`python3 show.py FILE` shows words. A line of FILE is one word in small letters. example.out is what is printed for `bash example.sh`.\n\n"
         "- It prints each word once.\n- The words are sorted.\n- Each word is on a line of its own.\n\n## Steps\n"
         "- [ ] Write read.py\n  check: `python3 -c 'from read import words; print(words(\"words.txt\"))' | grep -q b`\n"
         "- [ ] Write order.py\n  check: `python3 -c 'from order import order; print(*order([\"b\", \"a\", \"b\"]))' | grep -qx 'a b'`\n"
         "- [ ] Write show.py\n  check: `bash example.sh | grep -qx a`\n"
         "- [ ] Write show.py\n  check: `bash example.sh | diff - example.out`\n")
WORDFILES = {"read.py": "def words(path):\n    return open(path).read().split()\n", "order.py": "def order(w):\n    return sorted(set(w))\n",
             "show.py": "import sys\nfrom read import words\nfrom order import order\nprint(*order(words(sys.argv[1])), sep='\\n')\n"}
ANY_CASE = "def order(w):\n    return sorted(set(w), key=str.lower)\n"


class ReworkDoubtedCase(Case):
    def model_of(self, files):
        def script(n, body):
            text = body["messages"][-1]["content"]
            if "It may still break this rule of the task:\n" in text:
                return {"case": "a capital", "files": [{"name": "in.txt", "content": "B\na\n"}], "commands": [["python3", "show.py", "in.txt"]], "must_print": ["a", "B"]}
            if "Does something go in here that the TASK rules out" in text:
                return {"says": "A line of FILE is one word in small letters.", "has": "B", "compare": "one word: B, in small letters: no", "ruled_out": "yes"}
            if "What must command" in text:
                return {"because": "x", "prints": ["a", "B"]}
            if "What does each command print" in text:
                return {"1": {"command": "x", "because": "it is so", "prints": ["a", "B"]}}
            if kind(body) != "action" and not wants_file(body):
                return {"command": "none"}
            todo = [name for name in files if (wants_file(body, name) if wants_file(body) else not (self.root / name).exists() or self.text(name) != files[name])]
            name = (todo or ["order.py"])[0]
            return {**WRITE, "path": name, "content": files[name]}
        return script

    @proves("P715", "P161")
    def test_rework_without_words_takes_the_doubted_case_as_right(self):
        self.put("words.txt", "b\na\n")
        self.put("example.sh", "python3 show.py words.txt\n")
        self.put("example.out", "a\nb\n")
        self.put("TASK.md", "# Words\n\n" + RULES)
        more = ["--ctx", "16384", "--rework", "0", "--effort", "4", "--hours", "0.1", "--think", "on"]
        self.assertEqual(self.run_task(self.model_of(WORDFILES), *more, task="TASK.md"), 4, self.out)
        self.assertIn("If these cases are right:       untildone rework", self.out)
        self.model(self.model_of(WORDFILES))
        code, out = self.cli("rework", "that is fine", *self.options(*more))
        self.assertEqual((code, len(self.requests), self.text("order.py")), (3, 0, WORDFILES["order.py"]), out)
        self.assertIn("If the cases that the report lists are right", out)
        self.model(self.model_of({**WORDFILES, "order.py": ANY_CASE}))
        code, out = self.cli("rework", *self.options(*more))
        self.assertEqual((code, self.text("order.py")), (0, ANY_CASE), out)
        self.assertIn("SUCCESS", out)

    @proves("P320", "P715")
    @aside_from("beside-lists")
    def test_words_typed_again_do_not_take_the_doubted_case_as_right(self):
        """No server answered the first time. Typed again, the same words were put on the case that the model thought up, as if the
        person had said that it is right."""
        self.put("words.txt", "b\na\n")
        self.put("example.sh", "python3 show.py words.txt\n")
        self.put("example.out", "a\nb\n")
        self.put("TASK.md", "# Words\n\n" + RULES)
        more = ["--ctx", "16384", "--rework", "0", "--effort", "4", "--hours", "0.1", "--think", "on"]
        self.assertEqual(self.run_task(self.model_of(WORDFILES), *more, task="TASK.md"), 4, self.out)
        for words in ("add a header line", "add a header line", "and a footer"):
            self.model(self.model_of(WORDFILES))
            self.cli("rework", words, *self.options(*more, "--url", "http://127.0.0.1:9/v1", "--first-token-seconds", "1", "--hours", "0.0015"))
            case = [s for s in self.state()["steps"] if s.get("suspected")]
            self.assertEqual([(s["status"], s.get("said", "")) for s in case], [("settled", "")], self.out)


if __name__ == "__main__":
    import unittest
    unittest.main()
