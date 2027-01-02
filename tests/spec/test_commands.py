"""draft, check, queue, log, status, and the files another program may read."""
import fcntl
import json
import os
import pty
import re
import shutil
import signal
import subprocess
import sys
import termios
import threading
import time
import unittest

from harness import CLONE, LOOK, WRITE, Case, aside_from, head, kind, offered, proves, shell, step_of, wants_file


SAME = "{ %s && echo; } | sed -e '/^[[:space:]]*$/d' | diff - <({ cat %s; echo; } | sed -e 's/[[:space:]]*$//' -e '/^$/d')"

class Tasks(Case):
    """The plan and the checks when the user gives none."""
    not_about = ("to-the-end",)           # not about the rules of a task, for which the window of these runs is too small

    def own_check(self, task, proposal, act):
        """A step without a check: the model never has words, and proposes the command `proposal` whenever it is asked for one."""
        self.steps(task)
        return self.run_task(lambda n, body: act(n) if kind(body) == "action" else {"file": "", "contains": []} if kind(body) == "words" else {"file": "x", "check": proposal},
                             task="TASK.md")

    def test_lines_given_with_the_call_do_not_take_in_the_next_line(self):
        """A server without schemas gives the content with the call, often without a line end."""
        self.asks_first()
        self.put("big.txt", "".join(f"line {n}\n" for n in range(1000)))
        change = {"thought": "", "tool": "edit_lines", "path": "big.txt", "first": 2, "last": 2, "content": "changed"}
        self.assertEqual(self.run_task(lambda n, body: change, "--no-constrain", task="Change line 2 of big.txt", check="grep -q changed big.txt"), 0, self.out)
        self.assertEqual(self.text("big.txt").split("\n")[:4], ["line 0", "changed", "line 2", "line 3"])

    def test_a_command_gets_the_signals_that_the_run_was_told_to_ignore(self):
        """Closing a terminal is no reason to stop a run, and `nohup` or a script may ignore more. A program that is checked must still be
        stopped by them, as when a person runs it."""
        ignore = lambda: (signal.signal(signal.SIGINT, signal.SIG_IGN), signal.signal(signal.SIGHUP, signal.SIG_IGN))
        self.model(lambda n, body: WRITE)
        usual = "python3 -c 'import signal, sys; sys.exit(signal.getsignal(signal.SIGHUP) != signal.SIG_DFL or signal.getsignal(signal.SIGINT) != signal.default_int_handler)'"
        code, out = self.cli("run", "make out.txt say ok", "--check", f"grep -q ok out.txt && {usual}", *self.options(), preexec_fn=ignore)
        self.assertEqual(code, 0, out)

    @proves("P156")
    def test_the_harness_shows_no_syntax_error_of_its_own(self):
        """A piece cut out of the check, `}`, was run, and its syntax error shown as what is wrong with the program."""
        for off in ("", "whole-commands"):
            with self.subTest(off=off):
                self.again()
                self.env["UNTILDONE_WITHOUT"] = off
                self.run_task(lambda n, body: {**WRITE, "content": "no\n"} if n < 2 else WRITE, check="{ cat out.txt 2>/dev/null || true; } | grep -q ok")
                asked = json.dumps([b["messages"] for b in self.requests])
                self.assertEqual("syntax error near" in asked, bool(off))
                self.assertEqual("The command `{ cat out.txt 2>/dev/null || true; }` printed" in asked, not off)

    @proves("P152")
    def test_a_program_need_not_be_one_fixed_text(self):
        """Real: a 40B model wanted main.blood to be its first line and to print a numeral too, and wrote the program over with that line."""
        proposal, refused = 'test "$(cat up.py)" = "import sys" && python3 up.py | grep -q A', "to be one fixed text"
        for off in ("", "whole-source"):
            with self.subTest(off=off):
                self.again()
                self.env["UNTILDONE_WITHOUT"] = off
                self.own_check("Write up.py that prints A", proposal, lambda n: {**WRITE, "path": "up.py", "content": "print('A')\n"})
                self.assertEqual(any(refused in r["rejected"] for r in self.journal("check_proposed")), not off, self.journal("check_proposed"))

    @proves("P747")
    def test_the_virtual_environment_of_the_project_is_used(self):
        self.env.pop("VIRTUAL_ENV", None)
        self.put(".venv/pyvenv.cfg", "")
        self.put(".venv/bin/python3", "#!/bin/sh\necho of the project\n")
        (self.root / ".venv/bin/python3").chmod(0o755)
        self.assertEqual(self.run_task(lambda n, body: WRITE, check="python3 -c 1 | grep -q project && grep -q ok out.txt"), 0, self.out)

    @proves("P51")
    def test_a_goal_becomes_steps_and_an_input_file_gets_none(self):
        """Only without the rule truth-stays, which does not ask the model what is only read."""
        self.env["UNTILDONE_WITHOUT"] = "truth-stays"

        def script(n, body):
            if kind(body) == "answer":
                return {"answer": "read"}
            if kind(body) == "plan":
                return {"steps": [{"asked": "sum", "file": "a.txt", "do": "the input", "contains": ["x1"]}, {"asked": "sum", "file": "out.txt", "do": "the sum", "contains": ["ok"]}]}
            return WRITE
        self.assertEqual(self.run_task(script, task="Sum a.txt into out.txt", check=""), 4, self.out)
        self.assertEqual(self.text("a.txt"), "a\n")
        step, = self.state()["steps"]
        self.assertEqual((step["text"], step["check"], step["check_from"]), ("Write out.txt: Sum a.txt into out.txt", "test -s out.txt", "file"))   # "ok" is a guess
        self.assertIn("(checked only that the file or folder is there, or gone)", self.out)

    @proves("P51", "P8")
    def test_a_guessed_word_is_not_put_into_a_right_file(self):
        """Real: stats.txt was right, the plan had said that "access.log" would be in it, and the line `access.log` was put in until the check passed."""
        self.put("access.log", "x 200\n")
        asked = []

        def script(n, body):
            asked.append(head(body))
            if kind(body) == "plan":
                return {"steps": [{"asked": "result", "file": "stats.txt", "do": "python3 logstats.py > stats.txt", "contains": ["access.log"]}]}
            return {**WRITE, "path": "stats.txt", "content": "200 1\n"} if kind(body) == "action" or wants_file(body) else "access.log"
        self.assertEqual(self.run_task(script, task="Save the counts of access.log in stats.txt", check=""), 4, self.out)
        self.assertEqual((self.text("stats.txt"), self.text("access.log")), ("200 1\n", "x 200\n"))
        self.assertEqual([(s["check"], s["check_from"], s["turns"]) for s in self.state()["steps"]], [("test -s stats.txt", "file", 1)])
        self.assertFalse([a for a in asked if "which one or two short words" in a or "One line is missing" in a])

    @proves("P126")
    def test_the_tests_of_a_plan_are_run_and_nothing_is_forgotten(self):
        """The plan of an 8B model for a real program: remarks behind the names, tests before the program, words that prove nothing, no README."""
        self.put("sample.txt", "x\n")
        files = {"add.py": "import sys\nprint(int(sys.argv[1]) + int(sys.argv[2]))\n", "README.md": "How to use add.py\n",
                 "test_add.py": "import subprocess, sys, unittest\nclass T(unittest.TestCase):\n    def test_a(self):\n"
                                "        self.assertEqual(subprocess.check_output([sys.executable, 'add.py', '2', '3']), b'5\\n')\n"}

        def script(n, body):
            if kind(body) == "plan":
                return {"steps": [{"asked": "tests", "file": "test_add.py (new file)", "do": "Test the program", "contains": ["test"]},
                                  {"asked": "program", "file": "add.py (new file)", "do": "Add two numbers", "contains": ["sample.txt", "add.py"]}]}
            if kind(body) == "action":
                name = ("add.py", "test_add.py", "README.md")[step_of(body) - 1]
                return {**WRITE, "path": name, "content": "print('no tests')\n" if name == "test_add.py" and not self.there(name)[0] else files[name]}
            if kind(body) == "words":
                return {"file": "README.md" if step_of(body) == 3 or "STEP\nWrite a README" in head(body) else "add.py", "contains": ["sample.txt"] if "STEP\nWrite add" in head(body) else ["add.py"]}
            return {"file": "add.py", "check": "python3 add.py 2 3 | grep -qx 5"}
        self.assertEqual(self.run_task(script, task="Write add.py that adds two numbers.\nWrite tests for it in test_add.py.\nWrite a README.md that explains it.", check=""), 4, self.out)     # what README.md says is left to the person (P180)
        one, two, three = self.state()["steps"]
        self.assertEqual((one["text"], one["check"]), ("Write add.py that adds two numbers.", "python3 add.py 2 3 | grep -qx 5"))
        self.assertRegex(two["check"], r"python3 -m (pytest|unittest).* test_add\.py")
        self.assertEqual((two["turns"], three["text"]), (2, "Write a README.md that explains it."), "a file without tests is no proof")

    @proves("P126")
    def test_a_step_has_the_words_of_the_user(self):
        """The plan of an 8B model held the start of a program that nobody had run, and the worker copied it."""
        def script(n, body):
            if kind(body) == "plan":
                return {"steps": [{"asked": "program", "file": "up.py", "do": "import sys\nprint(open('x.md').read())\np=", "contains": ["zebra"]},
                                  {"asked": "notes", "file": "notes.txt", "do": "Say what it is for", "contains": ["capitals"]}]}
            if kind(body) == "action":
                first = step_of(body) == 1
                return {**WRITE, "path": "up.py" if first else "notes.txt", "content": "import sys\nprint(open(sys.argv[1]).read().upper())\n" if first else "for capitals\n"}
            return {"file": "up.py", "contains": [], "check": "python3 up.py a.txt | grep -q A"}
        goal = "Write up.py: `python3 up.py FILE` prints the file in capitals. Empty lines stay."
        self.assertEqual(self.run_task(script, task=goal + "\nAdd some notes on it.", check=""), 4, self.out)   # of notes.txt only that it is there is known
        self.assertEqual([s["text"] for s in self.state()["steps"]], [goal + "\nAdd some notes on it.", "Write notes.txt: Say what it is for"])

    @proves("P127", "P138")
    def test_the_examples_of_the_user_are_the_check(self):
        """x.in and x.txt belong together: what the program prints for the one must be the other."""
        self.put("samples/a.in", "red  fox\n")
        self.put("samples/a.txt", "RED  FOX\r\n")
        self.put("samples/b.in", "blue\n")
        self.put("samples/b.txt", "BLUE")
        cheat = "import sys\nopen(sys.argv[1][:-3] + '.txt', 'w').write('no')\nprint('no')\n"              # makes its own truth
        tabs = "import sys\nprint(open(sys.argv[1]).read().upper().replace('  ', '\\t'))\n"             # what can be seen counts
        ends = "import sys\nprint(open(sys.argv[1]).read().upper().strip() + '  ')\n"                    # nor may a line end with what the answer does not have
        right = "import sys\nprint(open(sys.argv[1]).read().upper().strip())\nprint('\\n\\f', end='')\n"         # a line of nothing does not count
        asked, written = [], []

        def script(n, body):
            if kind(body) == "plan":
                return {"steps": [{"asked": "program", "file": "up.py", "do": "Print in capitals", "contains": ["upper"]}]}
            if "belong together" in head(body):
                asked.append(head(body))
                return {"command": "python3 up.py samples/a.in"}
            written.append(body)
            return {**WRITE, "path": "up.py", "content": [cheat, tabs, ends, right][min(len(written), 4) - 1]}
        self.assertEqual(self.run_task(script, task="Write up.py: `python3 up.py FILE` prints the file in capitals. There are examples in samples.", check=""), 0, self.out)
        step, = self.state()["steps"]
        self.assertEqual((step["check"], step["turns"], len(asked)), (SAME % ("python3 up.py samples/a.in", "samples/a.txt") + " && " + SAME % ("python3 up.py samples/b.in", "samples/b.txt"), 4, 1))
        self.assertEqual(((self.root / "samples/a.txt").read_bytes(), (self.root / "samples/b.txt").read_bytes()), (b"RED  FOX\r\n", b"BLUE"))
        last = "\n".join(m["content"] for m in written[-1]["messages"])
        self.assertIn("`python3 up.py samples/a.in` prints what is in samples/a.txt", last)
        self.assertIn("only the end of the line is wrong: the program printed 2 spaces after `RED  FOX`, where the line must end. With · for a space, it printed\nRED··FOX··\nand it must be\nRED··FOX", last)
        before = "\n".join(m["content"] for m in written[-2]["messages"])
        self.assertIn("only the white space is wrong. With · for a space and → for a tab, the program printed\nRED→FOX\nand it must be\nRED··FOX", before)

    @proves("P127")
    def test_which_of_two_texts_comes_out_is_asked(self):
        """orders.csv and orders.json: the names do not say which of them the program prints."""
        self.put("data/orders.csv", "id\n1\n")
        self.put("data/orders.json", '[{"id": "1"}]\n')
        asked, agrees = [], "data/orders.csv"

        def script(n, body):
            if kind(body) == "plan":
                return {"steps": [{"asked": "program", "file": "conv.py", "do": "Print the rows as JSON", "contains": ["json"]},
                                  {"asked": "example", "file": "orders.csv", "do": "The rows to read", "contains": ["id"]},
                                  {"asked": "result", "file": "output file", "do": "The JSON that comes out", "contains": ["id"]}]}
            if "belong together" in head(body):
                asked.append(body)
                return {"command": "python3 conv.py data/orders.csv"}
            if "Which of these two files" in head(body):
                asked.append(body)
                return {"file": agrees}
            return {**WRITE, "path": "conv.py", "content": "import csv, json, sys\nprint(json.dumps(list(csv.DictReader(open(sys.argv[1])))))\n"} if kind(body) == "action" else {"file": "conv.py", "check": "python3 conv.py | grep -q id"}
        self.assertEqual(self.run_task(script, task="Write conv.py: `python3 conv.py FILE` prints a CSV file as JSON. data/orders.csv and data/orders.json show what goes in and what comes out.", check=""), 0, self.out)
        step, example = self.state()["steps"]
        self.assertEqual(step["check"], SAME % ("python3 conv.py data/orders.csv", "data/orders.json"))
        self.assertEqual(asked[0]["response_format"]["json_schema"]["schema"]["properties"]["command"]["enum"],
                         ["python3 conv.py data/orders.csv", "python3 conv.py < data/orders.csv", "python3 conv.py data/orders.json", "python3 conv.py < data/orders.json", "neither"])
        self.assertEqual(([(e["step"], e["files"], e["held_by"]) for e in self.journal("no_work")], [e["name"] for e in self.journal("not_a_file")]), ([(2, ["data/orders.csv"], 1)], ["output file"]))
        self.assertEqual(asked[1]["response_format"]["json_schema"]["schema"]["properties"]["file"]["enum"], ["data/orders.csv", "data/orders.json", "neither"])

    @proves("P175")
    def test_saved_output_is_compared_with_what_the_program_prints(self):
        """Real: the model guessed "404 2" for its check where there are three, and the right file failed it to the end."""
        self.put("access.log", "200\n404\n404\n")
        program = "import sys\nprint(len(open(sys.argv[1]).read().split()))\n"
        for off in ("", "saved-output,made-before"):
            with self.subTest(off=off):
                self.again()
                for file in ("count.py", "stats.txt"):
                    (self.root / file).unlink(missing_ok=True)
                self.env["UNTILDONE_WITHOUT"] = off

                def script(n, body):
                    if kind(body) == "plan":
                        return {"steps": [{"asked": "program", "file": "count.py", "do": "Count", "contains": ["x"]}, {"asked": "result", "file": "stats.txt", "do": "Save it", "contains": ["3"]}]}
                    if kind(body) == "command":
                        return {"file": "count.py", "check": "python3 count.py access.log | grep -q 3"} if step_of(body) == 1 or not (self.root / "count.py").exists() else {"file": "stats.txt", "check": "grep -qx 2 stats.txt"}
                    if kind(body) == "words":
                        return {"file": "stats.txt", "contains": ["2"]}
                    if kind(body) != "action":
                        return "```\n" + program + "```"
                    return shell("python3 count.py access.log > stats.txt") if (self.root / "count.py").exists() else {**WRITE, "path": "count.py", "content": program}
                code = self.run_task(script, "--rework", "0", "--effort", "6", task="Write count.py: `python3 count.py access.log` prints how many lines there are.\nThen save what it prints for access.log in stats.txt.", check="")
                self.assertEqual(code == 4 and "the model thought them up itself" in self.out, not off, self.out)
                if not off:
                    self.assertEqual(self.state()["steps"][-1]["check"], "python3 count.py access.log > /dev/null && python3 count.py access.log | diff - stats.txt")

    @proves("P176")
    def test_the_check_that_runs_the_tests_of_a_step_is_not_dropped(self):
        """Real: `blood test` was "perhaps impossible" after ten tries, and the step was given up with 500 of 600 seconds left."""
        self.put("calc.py", "def add(a, b):\n    return a + b\n")
        wrong = "import unittest\nfrom calc import add\n\nclass T(unittest.TestCase):\n    def test_add(self):\n        self.assertEqual(add(2, %d), 5)\n"
        for off in ("", "tests-stay"):
            with self.subTest(off=off):
                self.again()
                (self.root / "test_calc.py").unlink(missing_ok=True)
                self.env["UNTILDONE_WITHOUT"] = off
                self.run_task(lambda n, body: {**WRITE, "path": "test_calc.py", "content": wrong % (n + 10)} if kind(body) == "action" else "```\n" + wrong % (n + 10) + "```",
                              "--rework", "0", "--effort", "9", task="Write tests for calc.py in test_calc.py.", check="")
                step = self.state()["steps"][0]
                self.assertEqual(step.get("dropped", "") == "", not off, (step, self.out))

    @proves("P172", "P173")
    def test_what_an_earlier_step_made_is_not_made_again(self):
        """Real: stats.txt was right after 202 s. Then a check for a step1.sh that never was, and 410 s of looking for it."""
        self.put("access.log", "200\n200\n")
        task = "Write logstats.py that counts the status codes of access.log.\nThen save what it prints for access.log in stats.txt."
        program = "import collections\nfor code, n in collections.Counter(open('access.log').read().split()).items():\n    print(code, n)\n"
        for name, off, second, source in (("a check of it", "", "grep -q '^200 2' stats.txt", "model"), ("an invented file", "", "ls step1.sh && cat step1.sh", "file"),
                                          ("without the rules", "known-files,made-before", "ls step1.sh && cat step1.sh", "model")):
            with self.subTest(name):
                self.again()
                for file in ("logstats.py", "stats.txt"):
                    (self.root / file).unlink(missing_ok=True)
                self.env["UNTILDONE_WITHOUT"] = "later-tests," + off  # its check makes the first step make the file of the second one (P181)
                turns = []

                def script(n, body):
                    if kind(body) == "plan":
                        return {"steps": [{"asked": "program", "file": "logstats.py", "do": "Count the codes", "contains": ["x"]}, {"asked": "result", "file": "stats.txt", "do": "Save the result", "contains": ["200"]}]}
                    if kind(body) == "command":
                        return {"file": "logstats.py", "check": "python3 logstats.py | grep -q '^200 2' && test -s stats.txt"} if not (self.root / "stats.txt").exists() else {"file": "stats.txt", "check": second}
                    if kind(body) == "words":
                        return {"file": "stats.txt", "contains": []}
                    if kind(body) != "action":
                        return "```\n" + program + "```"
                    turns.append(step_of(body))
                    return {**WRITE, "path": "logstats.py", "content": program} if not (self.root / "logstats.py").exists() else shell("python3 logstats.py > stats.txt")
                self.run_task(script, "--rework", "0", "--effort", "6", task=task, check="")
                last = self.state()["steps"][-1]
                rejected = [r["rejected"] for r in self.journal("check_proposed") if "step1.sh" in r["check"]]
                self.assertEqual(any("nobody asked for" in r for r in rejected), "step1" in second and not off, rejected)
                self.assertEqual((last["status"], last["turns"]) == ("done", 0), not off, (last, self.out))
                if not off:
                    self.assertEqual(last["check_from"], source, last)

    @proves("P174")
    def test_a_check_that_could_not_be_heard_is_not_dropped(self):
        """Real: a type was wrong in one line, and after ten tries the check "may be impossible": given up after 108 of 600 seconds."""
        for off in ("", "heard-first"):
            with self.subTest(off=off):
                self.again()
                (self.root / "up.py").unlink(missing_ok=True)
                self.env["UNTILDONE_WITHOUT"] = "mend-line,closed," + off
                bodies = []

                def script(n, body):
                    if kind(body) == "command":
                        return {"file": "up.py", "check": "python3 up.py | grep -q ok"}
                    if kind(body) == "action":
                        bodies.append(n)
                        return {**WRITE, "path": "up.py", "content": f"x = {len(bodies)} )\n"}
                    return f"```\nx = {n} )\n```"
                self.run_task(script, "--rework", "0", "--effort", "9", task="Write up.py that prints ok.", check="")
                step = self.state()["steps"][0]
                self.assertEqual(step.get("dropped", "") == "", not off, (step, self.out))

    @proves("P127")
    def test_an_example_with_the_name_of_the_program_is_seen(self):
        """total.py next to total.in and total.out made three files of one name: no pair, and nothing was compared with the example."""
        self.put("total.in", "3\n4\n")
        self.put("total.out", "7\n")
        self.put("total.py", "# to be written\n")
        right = "import sys\nprint(sum(int(x) for x in open(sys.argv[1])))\n"
        for program, end in (("print(8)\n", 5), (right, 0)):
            with self.subTest(program=program):
                self.again()
                self.put("total.py", "# to be written\n")

                def script(n, body, program=program):
                    if kind(body) == "plan":
                        return {"steps": [{"asked": "the sum", "file": "total.py", "do": "Write it", "contains": ["print"]}]}
                    if kind(body) == "action" or wants_file(body):
                        return {**WRITE, "path": "total.py", "content": program}
                    asked = body["response_format"]["json_schema"]["schema"]["properties"]
                    return {"command": asked["command"]["enum"][0] if "enum" in asked.get("command", {}) else "none"}
                code = self.run_task(script, "--rework", "0", "--effort", "1",
                                     task="Write total.py: it prints the sum of the numbers in the file it is given. total.in and total.out are an example.", check="")
                self.assertEqual(code, end, self.out)
                self.assertIn("total.out", self.state()["steps"][0]["check"])

    @proves("P171")
    def test_a_fourth_example_that_nothing_compares_is_not_success(self):
        """Three pairs go into a check (P127). A program that was wrong for the fourth was a SUCCESS."""
        names = ("p", "q", "r", "s")
        for name in names:
            self.put(f"{name}.in", f"{name}\n")
            self.put(f"{name}.out", f"{name.upper()}\n")
        program = "import sys\nprint('?' if sys.argv[1] == 's.in' else open(sys.argv[1]).read().upper(), end='')\n"

        def script(n, body):
            if kind(body) == "plan":
                return {"steps": [{"asked": "capitals", "file": "up.py", "do": "Write it", "contains": ["print"]}]}
            if kind(body) == "action" or wants_file(body):
                return {**WRITE, "path": "up.py", "content": program}
            asked = body["response_format"]["json_schema"]["schema"]["properties"]
            return {"command": asked["command"]["enum"][0] if "enum" in asked.get("command", {}) else "none"}
        task = "Write up.py: it prints the file it is given in capitals. " + " ".join(f"{n}.in and {n}.out are an example." for n in names)
        code = self.run_task(script, "--rework", "0", "--effort", "1", task=task, check="")
        self.assertEqual(code, 4, self.out)
        self.assertIn("s.in and s.out", self.out)

    @proves("P170")
    def test_an_exit_code_asked_with_an_equals_sign_looks_at_the_command_before(self):
        """`a && b; [ $? = 1 ]` passed when `a` failed with 1: the program never refused anything, and the step was done."""
        check = "python3 say.py | grep -q hello && python3 say.py bad; [ $? = 1 ]"

        def script(n, body):
            if kind(body) == "command":
                return {"file": "say.py", "check": check}
            if kind(body) == "action" or wants_file(body):
                return {**WRITE, "path": "say.py", "content": "print('goodbye')\n"}
            return "```\nprint('goodbye')\n```"
        self.steps("Write say.py: it prints hello, and ends with 1 for `bad`")
        code = self.run_task(script, "--rework", "0", "--effort", "1", task="TASK.md")
        self.assertEqual(code, 5, self.out)
        self.assertIn("{ python3 say.py bad; [ $? = 1 ]; }", self.state()["steps"][0]["check"])

    @proves("P1131")
    def test_every_example_of_a_folder_is_compared(self):
        """Real: "the folder examples has programs that end in .mini, and beside each one a file ... .out". Three of the four went into the check,
        the fourth was never tried and nothing said so: a program that was wrong for it was a SUCCESS."""
        task = "Write up.py: it prints the file it is given in capitals. The folder examples has files that end in .in, and beside each one a file of the same name that ends in .out with what is printed for it."

        def run(count, wrong, off=""):
            self.again()
            self.env["UNTILDONE_WITHOUT"] = off
            (self.root / "up.py").unlink(missing_ok=True)
            names = ["e%02d" % n for n in range(count)]
            for name in names:
                self.put(f"examples/{name}.in", f"{name}\n")
                self.put(f"examples/{name}.out", f"{name.upper()}\n")
            program = "import sys\nprint('?' if sys.argv[1].endswith('%s') else open(sys.argv[1]).read().upper(), end='')\n" % (wrong or "never")

            def script(n, body):
                if kind(body) == "plan":
                    return {"steps": [{"asked": "capitals", "file": "up.py", "do": "Write it", "contains": ["print"]}]}
                if kind(body) == "action" or wants_file(body):
                    return {**WRITE, "path": "up.py", "content": program}
                asked = body["response_format"]["json_schema"]["schema"]["properties"]
                return {"command": asked["command"]["enum"][0] if "enum" in asked.get("command", {}) else "none"}
            code = self.run_task(script, "--rework", "0", "--effort", "1", task=task, check="")
            return code, self.state()["steps"][0].get("check", "")

        code, check = run(4, "")
        self.assertEqual(code, 0, self.out)
        self.assertIn("examples/e03.out", check)
        code, check = run(4, "e03.in")
        self.assertEqual(code, 5, self.out)
        code, check = run(14, "e13.in")  # more than one check holds: what nobody compared is said
        self.assertEqual(code, 4, self.out)
        self.assertIn("examples/e13.out", self.out)
        code, check = run(4, "e03.in", off="every-example")
        self.assertEqual(code, 0, self.out)
        self.assertNotIn("examples/e03.out", check)

    @proves("P171")
    def test_an_unchecked_person_example_cannot_be_success(self):
        self.put("sample.in", "tea\n")
        self.put("sample.out", "TEA\n")
        self.put("app.py", "print('WRONG')\n")
        self.steps("Write app.py to print the upper case of its input | test -s app.py",
                   goal="Write app.py. sample.in and sample.out are an example.")
        code = self.run_task(lambda n, body: WRITE, task="TASK.md")
        self.assertEqual(code, 4, self.out)
        self.assertIn("UNPROVEN", self.out)
        self.assertIn("sample.in and sample.out", self.out)

    @proves("P171")
    def test_what_the_person_calls_an_example_is_kept_and_compared_with(self):
        """Real: page.md was "written" by a step of the plan, nothing was compared with page.html, and the report said SUCCESS."""
        page, html = "# Tea\n", "<h1>Tea</h1>\n"
        right = "import sys\nprint('<h1>' + open(sys.argv[1]).read().strip('# \\n') + '</h1>')\n"
        task = "Write conv.py: `python3 conv.py FILE.md` prints the page as HTML.\npage.md and page.html are an example."
        for name, off, first, end, asked in (("the task says what goes in", "", "python3 conv.py page.md", 0, 0), ("it is not compared", "", "neither", 4, 0),
                                             ("without the rule", "shown-pair", "python3 conv.py page.md", 5, 1)):
            with self.subTest(name):
                self.again()
                (self.root / "conv.py").unlink(missing_ok=True)
                self.put("page.md", page)
                self.put("page.html", html)
                self.env["UNTILDONE_WITHOUT"] = off
                which = []

                def script(n, body):
                    if kind(body) == "plan":
                        return {"steps": [{"asked": "program", "file": "conv.py", "do": "Print the page as HTML", "contains": ["html"]},
                                          {"asked": "page.md", "file": "page.md", "do": "Keep the example", "contains": ["bold"]}]}
                    if "belong together" in head(body):
                        return {"command": first}
                    if "Which of these two files" in head(body):
                        which.append(n)
                        return {"file": "neither"}
                    if kind(body) != "action":
                        return {"file": "conv.py", "check": "python3 conv.py page.md | grep -q h1"} if kind(body) == "command" else "```\n" + right + "```"
                    return {**WRITE, "path": "page.md", "content": "spoiled\n"} if step_of(body) == 2 else {**WRITE, "path": "conv.py", "content": right}
                self.assertEqual(self.run_task(script, "--rework", "0", task=task, check=""), end, self.out)
                self.assertEqual(len(which), asked)
                if not off:
                    self.assertEqual(self.text("page.md"), page)
                    self.assertEqual(len(self.journal("no_work")), 1, self.state()["steps"])
                self.assertEqual("your example page.md and page.html" in self.out, end == 4, self.out)

    @proves("P412")
    def test_the_comparison_that_the_person_wrote_counts(self):
        """`python3 up.py a.in | diff - a.out` was the check of the person, and the report said that none compares the result with a.in and a.out."""
        task = "Write up.py: `python3 up.py FILE` prints FILE in capital letters. tea.txt is an example, and tea.out is what is printed for it."
        right = "import sys\nprint(open(sys.argv[1]).read().upper(), end='')\n"
        for check, end in (("python3 up.py tea.txt | diff - tea.out", 0), ("diff <(python3 up.py tea.txt) tea.out", 0),
                           ('[ "$(python3 up.py tea.txt)" = "$(cat tea.out)" ]', 0), ("python3 up.py tea.txt | grep -q TEA", 4)):
            with self.subTest(check):
                self.again()
                (self.root / "up.py").unlink(missing_ok=True)
                self.put("tea.txt", "tea\nmilk\n")
                self.put("tea.out", "TEA\nMILK\n")
                self.assertEqual(self.run_task(lambda n, body: {**WRITE, "path": "up.py", "content": right}, "--rework", "0", task=task, check=check), end, self.out)
                self.assertEqual("none compares the result with your example" in self.out, end == 4, self.out)

    NOTES = ("import sqlite3, sys\nd = sqlite3.connect('notes.db')\nd.execute('create table if not exists n(id integer primary key, t text)')\nif sys.argv[1] == 'add':\n"
             "    print(d.execute('insert into n(t) values(?)', (sys.argv[2],)).lastrowid)\n    d.commit()\nelse:\n    for row in d.execute('select id, t from n order by id'): print(*row)\n")
    TODO = "import sys\nlines = open('todo.txt').read().splitlines()\nif sys.argv[1:]:\n    open('todo.txt', 'a').write(sys.argv[1] + '\\n')\nelse:\n    print(*lines, sep='\\n')\n"

    @proves("P410")
    def test_what_the_program_keeps_does_not_fail_the_next_look(self):
        """A right program that keeps notes passed once, and was "repaired" for 63 turns: at the second look at the example there were four notes."""
        kept = {"notes.py": ("Write notes.py, a list of notes that it keeps in notes.db: `python3 notes.py add TEXT` adds one, `python3 notes.py list` prints them.", self.NOTES,
                             "python3 notes.py add milk\npython3 notes.py add tea\npython3 notes.py list\n", "1\n2\n1 milk\n2 tea\n"),
                "todo.py": ("Write todo.py, which keeps a list in todo.txt: `python3 todo.py TEXT` adds a line, without TEXT it prints the list.", self.TODO,
                            "python3 todo.py tea\npython3 todo.py\n", "milk\ntea\n")}
        twice = self.NOTES.replace("if not exists ", "")                      # breaks down when its data is there: wrong for the person too
        for name, off, right, end in (("notes.py", "", None, 0), ("todo.py", "", None, 0), ("notes.py", "data-afresh", None, 5), ("notes.py", "", twice, 5)):
            with self.subTest(name=name, off=off, crashes=right is not None):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                task, program, commands, answer = kept[name]
                self.put("try.sh", commands)
                self.put("try.out", answer)
                self.put("todo.txt", "milk\n")
                code = self.run_task(lambda n, body: {"steps": [{"asked": name, "file": name, "do": "Keep the list", "contains": ["import"]}]} if kind(body) == "plan" else
                                     {**WRITE, "path": name, "content": right or program} if kind(body) == "action" or wants_file(body) else {"command": "none"},
                                     "--rework", "0", "--effort", "1", "--hours", "0.1", task=task + " try.out is what is printed for `bash try.sh`.", check="")
                self.assertEqual(code, end, self.out)
                self.assertEqual(any(r["passes"] for r in self.journal("data_afresh")), end == 0)

    @proves("P410")
    def test_a_folder_that_the_program_made_is_taken_away_too(self):
        """`init` prints `made`, or `there is one already`. Only the files in the folder went, so a right program printed the second, and was FAILED."""
        diary = ("import os, sys\nif sys.argv[1] == 'init':\n    if os.path.isdir('diary'):\n        print('there is one already')\n    else:\n        os.makedirs('diary/days')\n        print('made')\n"
                 "elif sys.argv[1] == 'add':\n    open(f\"diary/days/{len(os.listdir('diary/days')) + 1}.txt\", 'w').write(sys.argv[2] + '\\n')\n"
                 "else:\n    for name in sorted(os.listdir('diary/days')):\n        print(open('diary/days/' + name).read(), end='')\n")
        task = ("Write diary.py. `python3 diary.py init` makes the folder diary and prints `made`, or `there is one already`; `python3 diary.py add TEXT` keeps a text in it, "
                "`python3 diary.py list` prints all. try.out is what is printed for `bash try.sh`.")
        for middle, program, end in (("python3 diary.py add hi\n", diary, 0), ("", diary, 0), ("python3 diary.py add hi\n", diary.replace("print('made')", "print('ready')"), 5)):
            with self.subTest(middle=middle, end=end):
                self.tearDown()
                self.setUp()
                self.put("try.sh", "python3 diary.py init\n" + middle + "python3 diary.py list\n")
                self.put("try.out", "made\n" + ("hi\n" if middle else ""))
                code = self.run_task(lambda n, body: {"steps": [{"asked": "diary", "file": "diary.py", "do": "Keep it", "contains": ["import"]}]} if kind(body) == "plan" else
                                     {**WRITE, "path": "diary.py", "content": program} if kind(body) == "action" or wants_file(body) else {"command": "none"},  # noqa: B023
                                     "--rework", "0", "--effort", "1", "--hours", "0.1", task=task, check="")
                self.assertEqual(code, end, self.out)

    @proves("P775")
    def test_a_check_that_starts_a_program_twice_is_right_once(self):
        """`add milk`, then `count` prints 1: the right program passed that, and ended as FAILED when the list had nine times milk in it."""
        keeps = ("import os, sys\nold = open('list.txt').read().split() if os.path.exists('list.txt') else []\n"
                 "if sys.argv[1] == 'add':\n    open('list.txt', 'w').write(' '.join(old + sys.argv[2:]))\nelse:\n    print(len(old))\n")
        two = "python3 todo.py add milk && python3 todo.py add tea && python3 todo.py count | grep -qx 2"
        grows = "open('seen.txt', 'a').write('x')\nprint(len(open('seen.txt').read()))\n"      # prints 1 at the first start only, and nothing asks for that
        for check, program, off, end in ((two, keeps, "", 0), ('python3 todo.py add tea && [ "$(python3 todo.py count)" = 1 ]', keeps, "", 0), (two, keeps, "kept-between", 5),
                                         (two, keeps.replace("old + ", ""), "", 5), ("python3 todo.py | grep -qx 1", grows, "", 5)):
            with self.subTest(check=check, off=off, program=program):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                self.steps("Write todo.py, which keeps a list | " + check)
                code = self.run_task(lambda n, body: {**WRITE, "path": "todo.py", "content": program} if kind(body) == "action" or wants_file(body) else "?",  # noqa: B023
                                     "--rework", "0", "--effort", "1", "--hours", "0.1", task="TASK.md")
                self.assertEqual(code, end, self.out)

    @proves("P931")
    def test_one_start_is_right_once_when_the_task_says_that_something_is_kept(self):
        """`add milk` prints "added 1: milk" at the first start, and must print "added 2" at the next: the right program ended as FAILED."""
        todo = ("import os, sys\nold = open('list.txt').read().splitlines() if os.path.exists('list.txt') else []\n"
                "if sys.argv[1] == 'add':\n    open('list.txt', 'a').write(sys.argv[2] + '\\n')\n    print(f'added {len(old) + 1}: {sys.argv[2]}')\nelse:\n    print(*old, sep='\\n')\n")
        add = "`python3 todo.py add TEXT` adds an entry, `python3 todo.py list` prints them."
        shown, check = " want.out is what is printed for `python3 todo.py add milk`.", "python3 todo.py add milk | grep -qx 'added 1: milk'"
        copies = ("import os, sys\nsource, out = sys.argv[1:]\nos.makedirs(out, exist_ok=True)\nnew = [n for n in sorted(os.listdir(source)) if not os.path.exists(out + '/' + n)]\n"
                  "for n in new:\n    open(out + '/' + n, 'w').write(open(source + '/' + n).read())\n    print('copied', n)\nif not new:\n    print('nothing to do')\n")
        copied = "`python3 copy.py SOURCE OUT` copies the files that are not in OUT, and prints `copied NAME` for each, or `nothing to do`. want.out is what is printed{} for `python3 copy.py box out`."
        keeps = "It keeps a to-do list in list.txt. " + add
        for name, task, check, program, answer, off, end in (                    # noqa: B020
                ("todo.py", keeps + shown, "", todo, "added 1: milk\n", "", 0),
                ("todo.py", keeps, check, todo, "", "", 0),
                ("todo.py", keeps + shown, "", todo, "added 1: milk\n", "kept-as-told", 5),
                ("todo.py", keeps + shown, "", todo.replace("+ 1}", "+ 2}"), "added 1: milk\n", "", 5),             # wrong from the beginning
                ("todo.py", "It prints a greeting. " + add + shown, "", todo, "added 1: milk\n", "", 5),             # nothing says that it keeps anything
                ("copy2.py", copied.format(" the first time").replace("copy.py", "copy2.py"), "", copies, "copied a\n", "", 0),
                ("copy2.py", copied.format("").replace("copy.py", "copy2.py"), "", copies, "copied a\n", "", 5)):
            with self.subTest(task=task, off=off, program=program):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                self.put("box/a", "a\n")
                if answer:
                    self.put("want.out", answer)

                def script(n, body, name=name, program=program):
                    if kind(body) == "plan":
                        return {"steps": [{"asked": name, "file": name, "do": "Do it", "contains": ["import"]}]}
                    return {**WRITE, "path": name, "content": program} if kind(body) == "action" or wants_file(body) else {"command": "none"}
                code = self.run_task(script, "--rework", "0", "--effort", "1", "--hours", "0.1", task=f"Write {name}. {task}", check=check)
                self.assertEqual(code, end, self.out)

    @proves("P933")
    def test_the_checks_of_a_list_are_right_one_after_the_other(self):
        """`add milk` had been run five times by the harness, so `count` printed 5 and not 1: the right program ended as FAILED."""
        right = ("import os, sys\nold = open('list.txt').read().splitlines() if os.path.exists('list.txt') else []\n"
                 "if sys.argv[1] == 'add':\n    open('list.txt', 'a').write(sys.argv[2] + '\\n')\n    print('added')\nelse:\n    print(len(old))\n")
        for program, off, end in ((right, "", 0), (right, "checks-in-order", 5),
                                  (right.replace("len(old))", "len(old) + 1)"), "", 5), (right.replace("'a')", "'w')").replace("len(old)", "2"), "", 5)):
            with self.subTest(program=program, off=off):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                self.steps("`add TEXT` in todo.py | python3 todo.py add milk | grep -qx added\n`count` in todo.py | python3 todo.py count | grep -qx 1",
                           goal="Write todo.py, a to-do list that it keeps in list.txt")
                code = self.run_task(lambda n, body: {**WRITE, "path": "todo.py", "content": program} if kind(body) == "action" or wants_file(body) else "?",  # noqa: B023
                                     "--rework", "0", "--effort", "1", "--hours", "0.1", task="TASK.md")
                self.assertEqual(code, end, self.out)

    @proves("P932")
    def test_a_proposed_check_that_starts_a_script_of_the_person_is_taken(self):
        """`bash t.sh | cmp -s - t.out` was refused because it "says nothing of age.py", which t.sh starts. What came after it could not be passed."""
        right = "import sys\nprint(int(sys.argv[2]) - int(sys.argv[1]))\n"
        script_of, tests = "bash t.sh 2>&1 | cmp -s - t.out", "python3 -m unittest"
        for check, files, program, off, end in (
                (script_of, {"t.sh": "python3 age.py 2000 2024\n", "t.out": "24\n"}, right, "", 4),                  # the model chose it: not proven (P711)
                (script_of, {"t.sh": "python3 age.py 2000 2024\n", "t.out": "24\n"}, right, "their-script", 4),
                (script_of, {"t.sh": "python3 age.py 2000 2024\n", "t.out": "24\n"}, right.replace(" - ", " + "), "", 5),
                (script_of, {"t.sh": "echo 24\n", "t.out": "24\n"}, right, "", 4),                                 # says nothing of it
                ("make test", {"Makefile": "test:\n\t@python3 age.py 2000 2024 | grep -qx 24\n"}, right, "", None),
                (tests, {"test_all.py": "import subprocess, unittest\n\n\nclass All(unittest.TestCase):\n    def test_it(self):\n"
                                        "        self.assertEqual(subprocess.check_output(['python3', 'age.py', '1', '3']), b'2\\n')\n"}, right, "", 0)):
            with self.subTest(check=check, off=off, program=program, files=files):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                for name, text in files.items():
                    self.put(name, text)

                def script(n, body, check=check, program=program):
                    if kind(body) == "plan":
                        return {"steps": [{"asked": "age.py", "file": "age.py", "do": "Do it", "contains": ["="]}]}
                    if kind(body) == "action" or wants_file(body):
                        return {**WRITE, "path": "age.py", "content": program}
                    return {"file": "age.py", "check": check}
                code = self.run_task(script, "--rework", "0", "--effort", "1", "--hours", "0.1", task="Write age.py. `python3 age.py BORN YEAR` prints how old somebody is.", check="")
                said = [r["rejected"] for r in self.journal("check_proposed") if r["check"] == check]
                self.assertEqual("it says nothing of age.py" in said, bool(off) or "echo" in files.get("t.sh", ""), said)
                if end is not None:
                    self.assertEqual(code, end, self.out)

    @proves("P410")
    def test_a_case_of_the_model_begins_without_the_notes_of_the_example(self):
        """`add x` must print 1. The two notes of the example were in the copy, so it printed 3, and a right program was repaired and ended UNPROVEN."""
        for off, end in (("", 0), ("data-afresh", 4)):
            with self.subTest(off=off):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                self.put("try.sh", "rm -f notes.db\npython3 notes.py add milk\npython3 notes.py add tea\npython3 notes.py list\n")
                self.put("try.out", "1\n2\n1 milk\n2 tea\n")

                def script(n, body):
                    text = body["messages"][-1]["content"]
                    if "It may still break this rule of the task:\n" in text:
                        return {"case": "one note", "files": [], "commands": [["python3", "notes.py", "add", "x"], ["python3", "notes.py", "list"]], "must_print": ["1", "1 x"]}
                    if "must print, exactly, and an empty list" in text:
                        return {"because": "it is the first note", "prints": ["1 x"] if re.search(r"For command \d+, `[^`]* list`", text) else ["1"]}
                    if kind(body) == "plan":
                        return {"steps": [{"asked": "notes", "file": "notes.py", "do": "Keep the notes", "contains": ["import"]}]}
                    return {**WRITE, "path": "notes.py", "content": self.NOTES} if kind(body) == "action" or wants_file(body) else {"command": "none"}
                task = ("Write notes.py, a list of notes that it keeps in notes.db. `python3 notes.py add TEXT` adds one and prints its number, `python3 notes.py list` prints them. "
                        "try.out is what is printed for `bash try.sh`.")
                self.assertEqual(self.run_task(script, "--ctx", "16384", "--rework", "0", "--hours", "0.1", task=task, check=""), end, self.out)

    def right_at_once(self, files, programs, task):
        """The exit code of a run in which the model writes these programs, right at once."""
        self.tearDown()
        self.setUp()
        for name, text in files.items():
            self.put(name, text)

        def script(n, body):
            if kind(body) == "plan":
                return {"steps": [{"asked": name, "file": name, "do": "Do it", "contains": ["print"]} for name in programs]}
            name = next(name for name in programs if not (self.root / name).exists() or name == list(programs)[-1])
            return {**WRITE, "path": name, "content": programs[name]} if kind(body) == "action" or wants_file(body) else {"command": "none"}
        return self.run_task(script, "--rework", "0", "--effort", "3", "--hours", "0.1", task=task, check="")

    @proves("P413")
    def test_spaces_that_the_example_has_are_no_mistake(self):
        """Printed was what is in the file, to the last byte, and the check said that the end of the line is wrong."""
        for width, end in ((3, 0), (0, 0), (2, 5)):
            with self.subTest(width=width):
                code = self.right_at_once({"in.txt": "ann 3\nbob 7\n", "in.out": "ann   3  \nbob   7  \n"},
                                          {"table.py": f"import sys\nfor line in open(sys.argv[1]):\n    name, n = line.split()\n    print(name + '   ' + n.ljust({width}))\n"},
                                          "Write table.py: `python3 table.py FILE` prints a table. in.out is what is printed for `python3 table.py in.txt`.")
                self.assertEqual(code, end, self.out)

    @proves("P198")
    def test_an_example_that_goes_in_through_the_standard_input_is_said_too(self):
        code = self.right_at_once({"name.txt": "Ann\n", "hi.out": "Name? Hello Ann\n"}, {"hi.py": "print('Hello', input('Name? '))\n"},
                                  "Write hi.py. It asks the user for a name and says hello. hi.out is what is printed for `python3 hi.py < name.txt`.")
        self.assertEqual(code, 0, self.out)
        self.assertIn("python3 hi.py < name.txt", self.state()["steps"][0]["check"])

    @proves("P414")
    def test_a_script_that_starts_two_programs_proves_both(self):
        """The report said that nothing tested show.py, which the example starts."""
        programs = {"add.py": "import sys\nopen('list.txt', 'a').write(sys.argv[1] + '\\n')\n", "show.py": "print(open('list.txt').read(), end='')\n"}
        code = self.right_at_once({"try.sh": "python3 add.py a\npython3 add.py b\npython3 show.py\n", "try.out": "a\nb\n"}, programs,
                                  "Write add.py and show.py. `python3 add.py TEXT` puts TEXT into list.txt, `python3 show.py` prints the list. try.out is what is printed for `bash try.sh`.")
        self.assertEqual(code, 0, self.out)

    @proves("P411")
    def test_the_example_of_a_refusal_can_be_passed(self):
        """The task says that the message goes to standard error and the exit code is 1; compared was the normal output of a program that ends with 0.
        One refusal alone leaves it UNPROVEN: nothing shows that the program ever says ok. A script with both is a SUCCESS."""
        right = "import json, sys\ntry:\n    json.load(open(sys.argv[1]))\n    print('ok')\nexcept ValueError:\n    print('not JSON', file=sys.stderr)\n    sys.exit(1)\n"
        task = ("Write valid.py: `python3 valid.py FILE` prints `ok` when FILE is JSON; else it prints `not JSON` to standard error and ends with 1. "
                "in.json is an example, and in.out is what is printed for it.")
        for off, text, answer, program, end in (("", "{a\n", "not JSON\n", right, 4), ("shown-refusal", "{a\n", "not JSON\n", right, 5), ("", "{a\n", "not JSON\n", right.replace("exit(1)", "exit(3)"), 5),
                                                ("", "{}\n", "ok\n", right, 0), ("", "{}\n", "ok\n", right.replace("print('ok')", "print('ok'); sys.exit(1)"), 5)):
            with self.subTest(off=off, answer=answer, program=program):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                self.put("in.json", text)
                self.put("in.out", answer)
                code = self.run_task(lambda n, body: {"steps": [{"asked": "valid", "file": "valid.py", "do": "Say whether it is JSON", "contains": ["json"]}]} if kind(body) == "plan" else
                                     {**WRITE, "path": "valid.py", "content": program} if kind(body) == "action" or wants_file(body) else {"command": "python3 valid.py in.json"},
                                     "--rework", "0", "--effort", "1", "--hours", "0.1", task=task, check="")
                self.assertEqual(code, end, self.out)
        for name, text in (("in.json", "{}\n"), ("in.out", "ok\n"), ("bad.json", "{a\n"), ("bad.out", "not JSON\n")):        # two examples: an answer and a refusal
            self.put(name, text)
        (self.root / "valid.py").unlink()
        self.again()
        code = self.run_task(lambda n, body: {"steps": [{"asked": "valid", "file": "valid.py", "do": "Say whether it is JSON", "contains": ["json"]}]} if kind(body) == "plan" else
                             {**WRITE, "path": "valid.py", "content": right} if kind(body) == "action" or wants_file(body) else {"command": "none"}, "--rework", "0", "--hours", "0.1",
                             task=task.split(" in.json is")[0] + " in.out is what is printed for `python3 valid.py in.json` and bad.out for `python3 valid.py bad.json`.", check="")
        self.assertEqual(code, 0, self.out)
        for name in ("in.json", "in.out", "bad.out"):
            (self.root / name).unlink()
        for name, text in (("good.json", "{}\n"), ("bad.json", "{a\n"), ("try.sh", "python3 valid.py good.json\npython3 valid.py bad.json\n"), ("try.out", "ok\nnot JSON\n")):
            self.put(name, text)
        (self.root / "valid.py").unlink()
        self.again()
        code = self.run_task(lambda n, body: {"steps": [{"asked": "valid", "file": "valid.py", "do": "Say whether it is JSON", "contains": ["json"]}]} if kind(body) == "plan" else
                             {**WRITE, "path": "valid.py", "content": right} if kind(body) == "action" or wants_file(body) else {"command": "none"},
                             "--rework", "0", "--hours", "0.1", task=task.split(" in.json is")[0] + " try.out is what is printed for `bash try.sh`.", check="")
        self.assertEqual(code, 0, self.out)

    @proves("P930")
    def test_a_check_of_the_person_whose_example_ends_with_a_refusal_can_be_passed(self):
        """`bash try.sh | diff - try.out`, and the last command in try.sh ends with 1, as the task says: with pipefail no right program passed."""
        right = ("import sys\nfor n, line in enumerate(open(sys.argv[1]), 1):\n    if not line.strip().isdigit():\n        print('cannot read line', n)\n        sys.exit(1)\n"
                 "    print(int(line) * 2)\n")
        task = "Write twice.py: `python3 twice.py FILE` prints two times each number of FILE. At a line that is no number it prints `cannot read line N` and ends with exit code 1."
        whole, loop = "bash try.sh | diff - try.out", "for f in good bad; do python3 twice.py $f.txt | diff - $f.out || exit 1; done"
        for off, check, program, end in (("", whole, right, 0), ("piped-refusal", whole, right, 5), ("", whole, right.replace("exit(1)", "exit(3)"), 5), ("", whole, right.replace("* 2", "* 3"), 5),
                                         ("", loop, right, 0), ("piped-refusal", loop, right, 5), ("", loop, right.replace("* 2", "* 3"), 5), ("", loop, right + "sys.exit(1)\n", 5)):
            with self.subTest(off=off, check=check, program=program):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = ",".join(filter(None, ["to-the-end", off]))
                for name, text in (("good.txt", "1\n2\n"), ("good.out", "2\n4\n"), ("bad.txt", "1\nx\n"), ("bad.out", "2\ncannot read line 2\n"),
                                   ("try.sh", "python3 twice.py good.txt\npython3 twice.py bad.txt\n"), ("try.out", "2\n4\n2\ncannot read line 2\n")):
                    self.put(name, text)
                code = self.run_task(lambda n, body: {**WRITE, "path": "twice.py", "content": program} if kind(body) == "action" or wants_file(body) else {"command": "none"},
                                     "--rework", "0", "--effort", "1", "--hours", "0.1", task=task, check=check)
                self.assertEqual(code, end, self.out)

    @proves("P157")
    def test_which_file_goes_in_is_answered_with_a_short_thought(self):
        """A 40B model that had to answer at once took the file that was named first, 13 times of 60; with a short thought it was right 28 times of 30."""
        self.put("data/orders.csv", "id\n1\n")
        self.put("data/orders.json", '[{"id": "1"}]\n')
        for off, think, budget in (("", "on", 256), ("brief-thought", "on", 0), ("", "off", 0)):
            with self.subTest(off=off, think=think):
                self.again()
                (self.root / "conv.py").unlink(missing_ok=True)
                self.env["UNTILDONE_WITHOUT"] = off
                asked = []

                def script(n, body):
                    if "belong together" in head(body) or "Which of these two files" in head(body):
                        asked.append((body.get("reasoning_budget_tokens"), "reasoning_effort" in body))
                        return {"command": "python3 conv.py data/orders.csv"} if len(asked) == 1 else {"file": "data/orders.csv"}
                    if kind(body) == "plan":
                        return {"steps": [{"asked": "program", "file": "conv.py", "do": "Print the rows as JSON", "contains": ["json"]}]}
                    return {**WRITE, "path": "conv.py", "content": "print('[{\"id\": \"1\"}]')\n"} if kind(body) == "action" or wants_file(body) else {"file": "conv.py", "check": "python3 conv.py | grep -q id"}
                self.run_task(script, "--think", think, task="Write conv.py: `python3 conv.py FILE` prints a CSV file as JSON. data/orders.csv and data/orders.json show what goes in and what comes out.", check="")
                self.assertEqual(asked, [(budget, not budget)] * 2)
                self.assertEqual(self.state()["steps"][0]["check"], SAME % ("python3 conv.py data/orders.csv", "data/orders.json"))

    @proves("P190")
    def test_the_finished_program_is_used_once_more(self):
        """What a person does first is give the program another file: a crash there is told. A program that is right now and then is not right."""
        goal = "Write top.py: `python3 top.py FILE` prints the largest number in FILE. n.txt is an example, and n.out is what is printed for it."
        plain = "import sys\nprint(max(int(l) for l in open(sys.argv[1])))\n"
        careful = "import sys\nprint(max([int(l) for l in open(sys.argv[1]) if l.strip()], default=0))\n"
        shaky = ("import sys, pathlib\nseen = pathlib.Path('count.log')\nn = len(seen.read_text()) if seen.exists() else 0\nseen.write_text('x' * (n + 1))\n"
                 "print(9 if n != 3 else 'oops')\n")

        def script(program):
            def reply(n, body):
                if kind(body) == "plan":
                    return {"steps": [{"asked": "program", "file": "top.py", "do": "Print the largest number", "contains": ["max"]}]}
                if "belong together" in head(body):
                    return {"command": "python3 top.py n.txt"}
                if "Which of these two files" in head(body):
                    return {"file": "n.txt"}
                return {**WRITE, "path": "top.py", "content": program}
            return reply
        for program, without, saw, steady in ((plain, "", "n.txt empty: it crashes: ValueError", [True]), (careful, "", "variations of what goes in", [True]),
                                              (shaky, "", None, [False]), (plain, "final-look", None, [])):
            with self.subTest(saw=saw, without=without):
                self.put("n.txt", "4\n9\n2\n")
                self.put("n.out", "9\n")
                self.env["UNTILDONE_WITHOUT"] = without
                code = self.run_task(script(program), task=goal, check="")
                self.assertEqual([e["steady"] for e in self.journal("final_look")][:1], steady, self.out)
                self.assertEqual("the example 5 times more: right each time" in self.out, bool(saw) or program == shaky, self.out)
                if saw:
                    self.assertIn(saw, self.out)
                    self.assertEqual(code, 0, self.out)
                self.assertEqual(self.text("n.txt"), "4\n9\n2\n")
                self.assertFalse((self.root / ".untildone" / "final-look").exists())
                self.again()
                for name in ("top.py", "count.log"):
                    (self.root / name).unlink(missing_ok=True)

    @proves("P3", "P190")
    def test_a_program_that_is_right_now_and_then_is_repaired_or_given_up(self):
        """Every fourth run is wrong. Its step was opened again, passed its check without any work and was "done", 321 times in 90 seconds: without
        --hours the run never ended, and one lucky look would have made it a SUCCESS."""
        goal = "Write top.py: `python3 top.py FILE` prints the largest number in FILE. n.txt is an example, and n.out is what is printed for it."
        shaky = (f"import sys, pathlib\nseen = pathlib.Path({str(self.base / 'count')!r})\nn = len(seen.read_text()) if seen.exists() else 0\n"
                 "seen.write_text('x' * (n + 1))\nprint(9 if n % 4 != 3 else 'oops')\n")
        right = "import sys\nprint(max([int(l) for l in open(sys.argv[1]) if l.strip()], default=0))\n"
        for repaired, code in ((True, 0), (False, 5)):
            with self.subTest(repaired=repaired):
                told = []

                def script(n, body):
                    if kind(body) == "plan":
                        return {"steps": [{"asked": "program", "file": "top.py", "do": "Print the largest number", "contains": ["max"]}]}
                    if "belong together" in head(body):
                        return {"command": "python3 top.py n.txt"}
                    if "Which of these two files" in head(body):
                        return {"file": "n.txt"}
                    if "wrong in another run" in json.dumps(body):
                        told.append(n)
                    return {**WRITE, "path": "top.py", "content": right if told and repaired else shaky}
                self.put("n.txt", "4\n9\n2\n")
                self.put("n.out", "9\n")
                self.assertEqual(self.run_task(script, "--hours", "0", task=goal, check="", limit=100), code, self.out)
                self.assertTrue(told)
                self.assertLessEqual(len(self.journal("regressed")), 3)
                self.again()
                (self.root / "top.py").unlink()

    @proves("P190")
    def test_a_program_that_was_seen_to_be_wrong_is_not_done_without_work_on_it(self):
        """All its tries were used when the last look found it wrong once: it was given up, its check passed at the next look, and that was a SUCCESS."""
        goal = "Write top.py: `python3 top.py FILE` prints the largest number in FILE. n.txt is an example, and n.out is what is printed for it."
        once = (f"import sys, pathlib\nseen = pathlib.Path({str(self.base / 'count')!r})\nn = len(seen.read_text()) if seen.exists() else 0\n"
                "seen.write_text('x' * (n + 1))\nprint(max([int(l) for l in open(sys.argv[1]) if l.strip()], default=0) if n != 5 else 'oops')\n")

        def script(n, body):
            if kind(body) == "plan":
                return {"steps": [{"asked": "program", "file": "top.py", "do": "Print the largest number", "contains": ["max"]}]}
            if "belong together" in head(body):
                return {"command": "python3 top.py n.txt"}
            if "Which of these two files" in head(body):
                return {"file": "n.txt"}
            return {**WRITE, "path": "top.py", "content": once}
        self.put("n.txt", "4\n9\n2\n")
        self.put("n.out", "9\n")
        self.assertEqual(self.run_task(script, "--hours", "0.2", "--effort", "1", "--rework", "0", task=goal, check=""), 5, self.out)
        self.assertEqual([e["steady"] for e in self.journal("final_look")], [False])

    @proves("P190")
    def test_a_program_that_is_not_steady_is_no_success_in_the_next_run_either(self):
        """It was wrong now and then, three times, and was given up. Going on with the task looked at the same program again, in a lucky moment, and said
        SUCCESS. When a person has put the program right in between, it is one."""
        goal = "Write top.py: `python3 top.py FILE` prints the largest number in FILE. n.txt is an example, and n.out is what is printed for it."
        count, right = self.base / "count", "import sys\nprint(max([int(l) for l in open(sys.argv[1]) if l.strip()], default=0))\n"

        def shaky(n):
            return (f"import sys, pathlib  # {n}\nseen = pathlib.Path({str(count)!r})\nn = len(seen.read_text()) if seen.exists() else 0\n"
                    "seen.write_text('x' * (n + 1))\nprint(max([int(l) for l in open(sys.argv[1]) if l.strip()], default=0) if n > 500 or n % 4 != 3 else 'oops')\n")

        def script(n, body):
            if kind(body) == "plan":
                return {"steps": [{"asked": "program", "file": "top.py", "do": "Print the largest number", "contains": ["max"]}]}
            if "belong together" in head(body):
                return {"command": "python3 top.py n.txt"}
            if "Which of these two files" in head(body):
                return {"file": "n.txt"}
            return {**WRITE, "path": "top.py", "content": shaky(n)}
        self.put("n.txt", "4\n9\n2\n")
        self.put("n.out", "9\n")
        self.assertEqual(self.run_task(script, "--hours", "0.2", "--rework", "0", task=goal, check="", limit=100), 5, self.out)
        self.assertEqual(len(self.journal("regressed")), 3)
        count.write_text("x" * 600)
        self.assertEqual(self.run_task(script, "--hours", "0.2", "--rework", "0", task=None, check=None, limit=100), 5, self.out)
        self.put("top.py", right)
        self.assertEqual(self.run_task(script, "--hours", "0.2", "--rework", "0", task=None, check=None, limit=100), 0, self.out)
        self.assertEqual(self.text("top.py"), right)

    @proves("P191")
    def test_an_answer_that_is_typed_in_is_no_program(self):
        """Real: Flint wrote the four lines of answers.txt into the program, and the run ended with SUCCESS."""
        real = "import sys\nprint(max([l.strip() for l in open(sys.argv[1]) if l.strip()], default=''))\n"
        typed = "import sys\nopen(sys.argv[1]).read()\nprint(%r)\n"
        length = "import sys\nprint(sum(1 for l in open(sys.argv[1]) if l.strip()))\n"
        goal = "Write last.py: `python3 last.py FILE` prints the answer for FILE. n.txt is an example, and n.out is what is printed for it."
        for answer, first, then, without, code, times in (("pear", typed % "pear", real, "", 0, 1), ("pear", typed % "pear", real, "uses-input", 0, 0),
                                                          ("3", typed % "3", None, "", 4, 0), ("3", length, None, "", 0, 0), ("pear", real, None, "", 0, 0)):
            with self.subTest(answer=answer, first=first, without=without):
                told = []

                def script(n, body):
                    if kind(body) == "plan":
                        return {"steps": [{"asked": "program", "file": "last.py", "do": "Print the answer", "contains": ["print"]}]}
                    if "belong together" in head(body):
                        return {"command": "python3 last.py n.txt"}
                    if "Which of these two files" in head(body):
                        return {"file": "n.txt"}
                    if "is typed into the program" in json.dumps(body):
                        told.append(n)
                    return {**WRITE, "path": "last.py", "content": then if told and then else first}
                self.put("n.txt", "apple\npear\nfig\n")
                self.put("n.out", answer + "\n")
                self.env["UNTILDONE_WITHOUT"] = without
                self.assertEqual(self.run_task(script, "--rework", "0", task=goal, check=""), code, self.out)
                self.assertEqual(len(self.journal("typed_in")) > 0, times > 0, self.out)
                self.assertEqual("prints the same whatever is in n.txt" in self.out, code == 4, self.out)
                self.assertEqual(self.text("last.py"), then if times else first)
                self.assertEqual(self.text("n.txt"), "apple\npear\nfig\n")
                self.again()
                (self.root / "last.py").unlink()

    @proves("P190", "P191")
    def test_short_run_cannot_call_a_typed_answer_success(self):
        self.put("n.txt", "apple\npear\nfig\n")
        self.put("n.out", "3\n")
        goal = "Write last.py: `python3 last.py FILE` prints the answer for FILE. n.txt is an example, and n.out is what is printed for it."

        def script(n, body):
            if kind(body) == "plan":
                return {"steps": [{"asked": "program", "file": "last.py", "do": "Print the answer", "contains": ["print"]}]}
            if "belong together" in head(body):
                return {"command": "python3 last.py n.txt"}
            if "Which of these two files" in head(body):
                return {"file": "n.txt"}
            return {**WRITE, "path": "last.py", "content": "import sys\nopen(sys.argv[1]).read()\nprint(3)\n"}

        self.assertEqual(self.run_task(script, "--rework", "0", "--hours", "0.01", task=goal, check=""), 4, self.out)
        # what the report says to do then does it: `rework` had nothing to repair here and ended with 3
        self.assertRegex(self.out, r"To have it tried: +untildone run")
        self.assertNotIn("have a test written", self.out)
        self.assertEqual(self.cli("run", *self.options("--rework", "0", "--hours", "0.1"))[0], 4, self.out)
        self.assertIn("the program prints the same whatever is in", self.out)
        self.assertEqual(self.text("last.py"), "import sys\nopen(sys.argv[1]).read()\nprint(3)\n")

    @proves("P189")
    def test_an_example_needs_no_common_name(self):
        """Real: "routes.txt and requests.txt are an example, and answers.txt is what is printed for them" was compared with nothing."""
        goal = "Write add.py: `python3 add.py LEFT RIGHT` prints the sum. left.txt and right.txt are an example, and sum.out is what is printed for them."
        right = "python3 add.py left.txt right.txt prints what is in sum.out"

        def script(n, body):
            if kind(body) == "plan":
                return {"steps": [{"asked": "program", "file": "add.py", "do": "Print the sum", "contains": ["sum"]}]}
            if "Which of these is right" in head(body):
                self.assertIn(right, json.dumps(body))
                asked.append(n)
                return {"right": (right if says[len(asked) - 1] == "y" else "none")}
            if kind(body) == "action" or wants_file(body):
                return {**WRITE, "path": "add.py", "content": "import sys\nprint(sum(int(open(f).read()) for f in sys.argv[1:]))\n"}
            return {"command": "python3 add.py left.txt right.txt | grep -q 5", "file": "none"}
        for without, says, compared in (("", "yy", True), ("", "nyy", True), ("", "nn", False), ("", "yny", True), ("told-example", "", False)):
            with self.subTest(without=without, says=says):
                asked = []
                for name, text in (("left.txt", "2\n"), ("right.txt", "3\n"), ("sum.out", "5\n")):
                    self.put(name, text)
                self.env["UNTILDONE_WITHOUT"] = without
                code = self.run_task(script, "--rework", "0", task=goal, check="")
                self.assertEqual(len(asked), len(says))
                self.assertEqual("diff - <({ cat sum.out" in self.state()["steps"][0]["check"], compared, self.out)
                if compared:
                    self.assertEqual(code, 0, self.out)
                    self.assertIn("`python3 add.py left.txt right.txt` prints what is in sum.out", self.out)
                self.again()
                (self.root / "add.py").unlink(missing_ok=True)

    @proves("P197", "P198")
    def test_the_parts_agree_and_the_task_says_its_example(self):
        """Real: a parser took the text and was given the tokens; and example.out for `bash example.sh` was seen by nobody."""
        goal = "Build a counter. `python3 count.py FILE` prints how many words FILE has. Give reading a file of its own.\n\ntry.out is what is printed for `bash try.sh`."
        files = {"words.py": "def words(text):\n    return text.split()\n", "count.py": "import sys\nfrom words import words\nprint(len(words(open(sys.argv[1]).read())))\n"}
        seen = []

        def script(n, body):
            text = json.dumps(body)
            if kind(body) == "plan":
                return {"steps": [{"asked": "counter", "file": "count.py", "do": "Print how many words there are", "contains": ["print"]},
                                  {"asked": "reading", "file": "words.py", "do": "Cut the text into its words", "contains": ["def"]}]}
            if "Agree on how the files fit together" in text:
                return {"data": "The words are a list of texts.", "parts": [{"file": "words.py", "offers": [{"line": "def words(text):", "takes": "the text", "gives": "the list of its words"}]}]}
            name = "count.py" if "(NOW) Write count.py" in text else "words.py"
            if kind(body) == "action" or wants_file(body):
                seen.append(text)
                return {**WRITE, "path": name, "content": files[name]}
            return {"command": "none", "file": "none", "line": 1}
        self.put("try.sh", "python3 count.py story.txt\n")
        self.put("try.out", "3\n")
        self.put("story.txt", "red fox runs\n")
        for off, budget in (("thought-plan", 0), ("", 256)):       # the questions for the plan: at once, or with a short thought
            self.again()
            for name in files:
                (self.root / name).unlink(missing_ok=True)
            seen.clear()
            self.env["UNTILDONE_WITHOUT"] = off
            code = self.run_task(script, "--rework", "0", "--ctx", "16384", "--think", "on", task=goal, check="")
            self.assertEqual({body.get("reasoning_budget_tokens") for body in self.requests if kind(body) == "plan"}, {budget}, off)
        first, second = self.state()["steps"][:2]
        self.assertIn("|class) words", seen[0])  # the check of the part, while it is made
        self.assertNotIn("|class) words", first["check"])  # and not once the program is
        self.assertIn("bash try.sh", second["check"])
        self.assertTrue(seen and all("def words(text)" in text and "the list of its words" in text for text in seen), seen)
        self.assertEqual(code, 0, self.out)
        self.assertEqual(self.journal("agreed")[0]["parts"], ["words.py"])

    @proves("P195")
    def test_a_script_beside_the_program_is_not_proven_by_it(self):
        """The example of the program says nothing of run.sh, a script in another language behind it in the plan, and the run ended as SUCCESS."""
        goal = ("Build a counter. `python3 count.py FILE` prints how many words FILE has. Give reading a file of its own. Add a script that prints the number for story.txt.\n\n"
                "try.out is what is printed for `bash try.sh`.")
        files = {"words.py": "def words(text):\n    return text.split()\n", "count.py": "import sys\nfrom words import words\nprint(len(words(open(sys.argv[1]).read())))\n", "run.sh": "echo nothing\n"}

        def script(n, body):
            if kind(body) == "plan":
                return {"steps": [{"asked": "counter", "file": "count.py", "do": "Print how many words there are", "contains": ["print"]},
                                  {"asked": "reading", "file": "words.py", "do": "Cut the text into its words", "contains": ["def"]},
                                  {"asked": "script", "file": "run.sh", "do": "Print the number for story.txt", "contains": ["count"]}]}
            if "Write one shell command that exits 0" in json.dumps(body):
                return {"file": "run.sh", "check": "bash run.sh | grep -qx 3"}
            if kind(body) == "action" or wants_file(body):
                name = next((name for name in ("words.py", "count.py") if not (self.root / name).exists()), "run.sh")
                return {**WRITE, "path": name, "content": files[name]}
            return {"command": "none", "file": "none", "line": 1}
        self.put("try.sh", "python3 count.py story.txt\n")
        self.put("try.out", "3\n")
        self.put("story.txt", "red fox runs\n")
        code = self.run_task(script, "--rework", "0", "--effort", "3", task=goal, check="")
        steps = self.state()["steps"]
        self.assertEqual([(s.get("part_of", ""), s["status"]) for s in steps], [("count.py", "done"), ("", "done"), ("", "settled")], self.out)
        self.assertNotEqual(code, 0, self.out)

    @proves("P300")
    def test_the_last_step_may_repair_what_an_earlier_one_made(self):
        """A step of a person names the program, and the mistake is in a part that a finished step made: nothing but the program could be written."""
        for off, code in (("", 0), ("mend-earlier", 5)):
            with self.subTest(off=off):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                self.put("TASK.md", "A counter of words.\n\n## Steps\n\n1. Write words.py and count.py: `python3 count.py FILE` prints how many words FILE has.\n   check: `python3 count.py story.txt | grep -qx 3`\n"
                         "2. Try the whole program count.py, and repair what is not right.\n   check: `python3 count.py more.txt | grep -qx 2`\n")
                self.put("story.txt", "red fox runs\n")
                self.put("more.txt", "red  fox\n")
                main = "import sys\nfrom words import words\nprint(len(words(open(sys.argv[1]).read())))\n"

                def script(n, body):
                    if kind(body) != "action" and not wants_file(body):
                        return {"command": "none", "file": "none", "line": 1}
                    tools = offered(body) if kind(body) == "action" else {}
                    if kind(body) == "action" and "write_file" not in tools:
                        return {**LOOK}
                    path = "words.py" if "words.py" in tools.get("write_file", {}).get("path", {}).get("enum", []) or wants_file(body, "words.py") else "count.py"
                    if tools and (self.root / "words.py").exists() and not (self.root / "count.py").exists():
                        path = "count.py"
                    right = (self.root / "count.py").exists()
                    return {**WRITE, "path": path, "content": main if path == "count.py" else "def words(text):\n    return text.split()\n" if right else "def words(text):\n    return text.strip().split(' ')\n"}
                self.assertEqual(self.run_task(script, "--rework", "0", "--effort", "6", task="TASK.md"), code, self.out)

    @proves("P370")
    def test_a_step_that_makes_a_file_may_repair_what_it_builds_on(self):
        """The second step is the first one to print an amount below zero, and money.py of the first step cannot."""
        money = "def show(cents):\n    return f'{cents // 100}.{cents % 100:02d}'\n"
        right = "def show(cents):\n    return ('-' if cents < 0 else '') + f'{abs(cents) // 100}.{abs(cents) % 100:02d}'\n"
        main = "import sys\nfrom money import show\nprint(show(int(sys.argv[1])))\n"
        both = "import sys\nfrom money import show\nfrom owed import owed\nprint(show(owed(sys.argv[2])) if sys.argv[1] == 'owed' else show(int(sys.argv[1])))\n"
        for off, attempts in (("", 2), ("mend-later", 4)):
            with self.subTest(off=off):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                self.steps("Write money.py and pay.py | python3 pay.py 250 | grep -qx 2.50\n"
                           "Write owed.py and use it in pay.py: the command owed | python3 pay.py owed 250 | grep -qx -e -2.50")

                def script(n, body):
                    if kind(body) != "action" and not wants_file(body):
                        return {"command": "none", "file": "none", "line": 1}
                    second = (self.root / "owed.py").exists()
                    files = {"money.py": right if second else money, "pay.py": both if second else main, "owed.py": "def owed(paid):\n    return -int(paid)\n"}
                    tools = offered(body) if kind(body) == "action" else {}
                    if tools and "write_file" not in tools:
                        return shell(f"cat money.py # {n}")
                    may = tools["write_file"]["path"].get("enum", list(files)) if tools else [name for name in files if wants_file(body, name)]
                    todo = [name for name in may if name in files and (not (self.root / name).exists() or self.text(name) != files[name])]
                    path = (todo or may)[0]
                    return {**WRITE, "path": path, "content": files.get(path, "")}
                self.assertEqual(self.run_task(script, "--rework", "0", task="TASK.md"), 0, self.out)
                self.assertEqual(self.state()["steps"][1]["attempts"], attempts)

    @proves("P301")
    def test_every_file_of_a_step_can_be_written(self):
        """"Write a.py, which reads ..., b.py, which ..., and c.py": once a.py was there, only a.py could be written, and the check needs all three."""
        self.put("story.txt", "red fox runs\n")
        self.put("TASK.md", "A counter of words.\n\n## Steps\n\n1. Write reading.py, which reads the file, words.py, which cuts its text into words, and count.py: `python3 count.py FILE` prints how many words FILE has.\n"
                 "   check: `python3 count.py story.txt | grep -qx 3`\n")
        files = {"reading.py": "def read(name):\n    return open(name).read()\n", "words.py": "def words(text):\n    return text.split()\n",
                 "count.py": "import sys\nfrom reading import read\nfrom words import words\nprint(len(words(read(sys.argv[1]))))\n"}

        def script(n, body):
            if kind(body) != "action" and not wants_file(body):
                return {"command": "none", "file": "none", "line": 1}
            tools = offered(body) if kind(body) == "action" else {}
            if tools and "write_file" not in tools:
                return {**LOOK}
            absent = [name for name in files if not (self.root / name).exists()]
            may = tools["write_file"]["path"].get("enum", list(files)) if tools else absent
            path = next((name for name in absent if name in may), may[0] if may else "reading.py")
            return {**WRITE, "path": path, "content": files.get(path, "")}
        self.assertEqual(self.run_task(script, "--rework", "0", "--attempts", "1", task="TASK.md"), 0, self.out)
        self.assertLessEqual(self.state()["steps"][0]["turns"], 4)

    @proves("P207", "P208", "P209")
    def test_a_program_of_parts_keeps_its_repairs(self):
        """Real: with two of three examples right, all repairs of three parts were taken away after 16 turns, and the tries ran out one line before the end."""
        goal = "Build a counter. `python3 count.py FILE` prints how many words FILE has. Give reading a file of its own.\n\ntry.out is what is printed for `bash try.sh`."
        wanted = "red\nfox\nruns\nfar\n"
        for off, code in (("", 0), ("right-lines", 5), ("progress-earns", 5), ("parts-stay", None)):
            with self.subTest(off=off):
                self.tearDown()
                self.setUp()
                self.settings(clean_turns=1)         # an attempt ends one turn after a repair that got farther; with 16 the point never came
                self.env["UNTILDONE_WITHOUT"] = off
                writes = []

                def script(n, body):
                    text = json.dumps(body)
                    if kind(body) == "plan":
                        return {"steps": [{"asked": "counter", "file": "count.py", "do": "Print each word", "contains": ["print"]},
                                          {"asked": "reading", "file": "words.py", "do": "Cut the text into its words", "contains": ["def"]}]}
                    if "Agree on how the files fit together" in text:
                        return {"data": "The words are a list of texts.", "parts": [{"file": "words.py", "offers": [{"line": "def words(text):", "takes": "the text", "gives": "the list of its words"}]}]}
                    if kind(body) == "action" or wants_file(body):
                        if "(NOW) Write count.py" not in text:
                            return {**WRITE, "path": "words.py", "content": "def words(text):\n    return []\n"}
                        if not (self.root / "count.py").exists():
                            return {**WRITE, "path": "count.py", "content": "import sys\nfrom words import words\nfor w in words(open(sys.argv[1]).read()):\n    print(w)\n"}
                        writes.append(1)              # one line more is right after each third repair
                        return {**WRITE, "path": "words.py", "content": f"def words(text):\n    return text.split()[:{len(writes) // 3}]    # {len(writes)}\n"}
                    return {"command": "none", "file": "none", "line": 1}
                self.put("try.sh", "python3 count.py story.txt\n")
                self.put("try.out", wanted)
                self.put("story.txt", "red fox runs far\n")
                ended = self.run_task(script, "--rework", "0", "--ctx", "16384", "--effort", "7", "--hours", "0.1", task=goal, check="")
                if code is not None:
                    self.assertEqual(ended, code, self.out)
                self.assertEqual(bool(self.journal("start_clean")), off == "parts-stay", self.out)

    @proves("P206")
    def test_after_six_turns_without_a_change_it_must_write(self):
        """Real: a model read one test in 15 ways, each a new command with a new answer, for 9 minutes; none of them changed a file."""
        tools = []

        def script(n, body):
            if wants_file(body):
                return {**WRITE, "path": "out.py", "content": "print('ok')\n" if tools else "print('no')\n"}
            if kind(body) != "action":
                return {"command": "none"}
            tools.append(sorted(offered(body)))
            if "run" in tools[-1] and len(tools) < 9:
                return {"thought": "What is in it?", "tool": "run", "command": f"python3 -c 'print({len(tools)}, open(\"out.py\").read())'"}
            return {**WRITE, "path": "out.py", "content": "print('ok')\n"}
        code = self.run_task(script, "--turns", "12", "--stall-turns", "12", "--effort", "20", task="write out.py", check="python3 out.py | grep -q ok")
        self.assertEqual(code, 0, self.out)
        self.assertEqual(["run" in t for t in tools], [True] * 6 + [False], tools)
        self.assertIn("write_file", tools[-1])

    @proves("P204")
    def test_the_error_that_a_program_hides_is_shown(self):
        """Real: "cannot read line 1" for each mistake in a parser; what the parser had said was seen by nobody for 66 turns."""
        self.put("parse.py", "class Token:\n    def __init__(self, kind):\n        self.kind = kind\n\ndef want(token, kind):\n    if token.kind != kind:\n        raise ValueError('expected ' + kind)\n")
        seen = []

        def script(n, body):
            seen.append(body["messages"][-1]["content"])
            bad = "import sys, parse\ntry:\n    parse.want(parse.Token('number'), ';')\nexcept Exception:\n    print('cannot read line 1')\n    sys.exit(1)\n"
            return {**WRITE, "path": "out.py", "content": "print('ok')\n" if len(seen) > 1 else bad}
        self.assertEqual(self.run_task(script, task="write out.py", check="python3 out.py | grep -q ok"), 0, self.out)
        for line in ("which it caught and did not show: ValueError: expected ;", "parse.py line 7, in want: raise ValueError('expected ' + kind)", "token = Token(kind='number')"):
            self.assertIn(line, seen[1])
        if not subprocess.run(["python3", "-c", "import sys; sys.monitoring"], capture_output=True).returncode:  # given back as a value, and the program ends itself later
            self.put("later.py", "import sys, parse\ndef read():\n    try:\n        parse.want(parse.Token('number'), ';')\n    except Exception as error:\n        return error\nif read():\n    print('no')\n    sys.exit(1)\n")
            self.assertNotEqual(self.run_task(lambda n, body: {**LOOK}, "--effort", "2", "--rework", "0", task="repair later.py", check="python3 later.py | grep -q ok"), 0)
            self.assertIn("The last error that it caught before that: ValueError: expected ;", json.dumps([r["messages"] for r in self.requests]))

    @proves("P205")
    def test_there_is_a_file_for_trying_things_out(self):
        """Real: allowed to write only the files of its program, a model wrote its debug.py into the tokenizer."""
        goal = "Build a counter. `python3 count.py FILE` prints how many words FILE has. Give reading a file of its own.\n\ntry.out is what is printed for `bash try.sh`."
        for own in (False, True):
            with self.subTest(own=own):
                self.tearDown()
                self.setUp()
                if own:
                    self.put("debug.py", "mine = 1\n")
                names = []

                def script(n, body):
                    text = json.dumps(body)
                    if kind(body) == "plan":
                        return {"steps": [{"asked": "counter", "file": "count.py", "do": "Print how many words there are", "contains": ["print"]},
                                          {"asked": "reading", "file": "words.py", "do": "Cut the text into its words", "contains": ["def"]}]}
                    if "Agree on how the files fit together" in text:
                        return {"data": "The words are a list of texts.", "parts": [{"file": "words.py", "offers": [{"line": "def words(text):", "takes": "the text", "gives": "the list of its words"}]}]}
                    if kind(body) == "action" or wants_file(body):
                        if "(NOW) Write count.py" not in text:
                            return {**WRITE, "path": "words.py", "content": "def words(text):\n    return text.split(',')\n"}
                        if "--- count.py" not in text:
                            return {**WRITE, "path": "count.py", "content": "import sys\nfrom words import words\nprint(len(words(open(sys.argv[1]).read())))\n"}
                        names.append(offered(body)["write_file"]["path"].get("enum"))
                        if len(names) == 1 and not own:
                            return {**WRITE, "path": "debug.py", "content": "import words\nprint(words.words('a b'))\n"}
                        return {**WRITE, "path": "words.py", "content": "def words(text):\n    return text.split()\n"}
                    return {"command": "none", "file": "none", "line": 1}
                self.put("try.sh", "python3 count.py story.txt\n")
                self.put("try.out", "3\n")
                self.put("story.txt", "red fox runs\n")
                self.assertEqual(self.run_task(script, "--rework", "0", "--ctx", "16384", task=goal, check=""), 0, self.out)
                self.assertEqual("debug.py" in names[0], not own, names)
                self.assertEqual(self.there("debug.py"), [own])
                if not own:
                    saved = list((self.root / ".untildone/set-aside").glob("step*-scratch-*/debug.py"))
                    self.assertEqual(len(saved), 1, saved)
                    self.assertIn("import words", saved[0].read_text("utf-8"))

    @proves("P203")
    def test_what_is_not_there_is_said_before_the_program_comes_to_it(self):
        """Real: a main program used three names that none of its files had, and saw one of them at a time."""
        seen = []

        def script(n, body):
            seen.append(body["messages"][-1]["content"])
            right = len(seen) > 1
            return {**WRITE, "path": "out.py", "content": "from a import one\nprint(one(1))\n" if right else "import a\nprint(a.two(1))\nprint(three)\na.one()\n"}
        self.put("a.py", "def one(x):\n    return 'ok'\n")
        self.assertEqual(self.run_task(script, task="write out.py", check="python3 out.py | grep -q ok"), 0, self.out)
        said = seen[1]
        for line in ("out.py line 2: two is not in a.py\n  2 | print(a.two(1))\n  a.py has: one(x)", "out.py line 3: three is not defined", "out.py line 4: one is called without x\n  4 | a.one()\n  it is: one(x)"):
            self.assertIn(line, said)

    @proves("P730")
    def test_a_name_that_has_the_value_of_an_earlier_loop_is_said(self):
        """Real: every book was printed with the author of the last one, and it took six turns to find out why."""
        wrong = ("rows = [(1, 'ant', 'Ann'), (2, 'bee', 'Bob')]\nfound = []\nfor id, title, author in rows:\n    found.append((title, id))\n"
                 "for title, id in found:\n    print(id, title, author)\n")
        right = "for id, title, author in [(1, 'ant', 'Ann'), (2, 'bee', 'Bob')]:\n    print(id, title, author)\n"
        seen = []

        def script(n, body):
            seen.append(body["messages"][-1]["content"])
            return {**WRITE, "path": "out.py", "content": right if len(seen) > 1 else wrong}
        self.assertEqual(self.run_task(script, task="write out.py", check="python3 out.py | grep -q '1 ant Ann'"), 0, self.out)
        self.assertIn("OLD VALUE", seen[1])
        self.assertIn("out.py line 6: author still has the value of the last round of the loop of line 3\n  6 | print(id, title, author)\n  3 | for id, title, author in rows:", seen[1])

    @proves("P202")
    def test_the_program_is_shown_before_the_examples(self):
        """Real: seven of ten conversations began with the examples and without one line of the program that was to be repaired."""
        goal = "Build a counter. `python3 count.py FILE` prints how many words FILE has. Give reading a file of its own.\n\ntry.out is what is printed for `bash try.sh`."
        seen = []

        def script(n, body):
            text = json.dumps(body)
            if kind(body) == "plan":
                return {"steps": [{"asked": "counter", "file": "count.py", "do": "Print how many words there are", "contains": ["print"]},
                                  {"asked": "reading", "file": "words.py", "do": "Cut the text into its words", "contains": ["def"]}]}
            if "Agree on how the files fit together" in text:
                return {"data": "The words are a list of texts.", "parts": [{"file": "words.py", "offers": [{"line": "def words(text):", "takes": "the text", "gives": "the list of its words"}]}]}
            if kind(body) == "action" or wants_file(body):
                if "(NOW) Write count.py" not in text:
                    return {**WRITE, "path": "words.py", "content": "def words(text):\n    return text.split(',')\n"}
                if "--- count.py" in text:          # both files are there, and the part is wrong
                    seen.append(body["messages"][1]["content"])
                    return {**WRITE, "path": "words.py", "content": "def words(text):\n    return text.split()\n"}
                return {**WRITE, "path": "count.py", "content": "import sys\nfrom words import words\nprint(len(words(open(sys.argv[1]).read())))\n"}
            return {"command": "none", "file": "none", "line": 1}
        self.put("try.sh", "python3 count.py story.txt\n")
        self.put("try.out", "3\n")
        self.put("story.txt", "red fox runs\n")
        self.assertEqual(self.run_task(script, "--rework", "0", "--ctx", "16384", task=goal, check=""), 0, self.out)
        at = [seen[0].index(f"\n--- {name}") for name in ("words.py", "count.py", "try.sh")]
        self.assertEqual(at, sorted(at))
        self.assertEqual(len(self.journal("attempt")), 2)               # in the same attempt that wrote the program: one for each step

    @proves("P198")
    def test_a_folder_of_the_person_is_compared_whole(self):
        """Real: the folder expected was seen by nobody, and a check was made up that no right page could pass."""
        goal = "Write make.py. `python3 make.py SOURCE TARGET` copies the texts.\n\nThe folder source is an example, and the folder expected has the files that `python3 make.py source out` writes into the folder out."
        self.put("source/a.txt", "one\n")
        self.put("expected/a.txt", "one\n")
        wrong = "import sys, os\nos.makedirs(sys.argv[2], exist_ok=True)\nopen(sys.argv[2] + '/a.txt', 'w').write('two\\n')\n"
        right = "import sys, shutil\nshutil.copytree(sys.argv[1], sys.argv[2], dirs_exist_ok=True)\n"
        written = []

        def script(n, body):
            if kind(body) == "plan":
                return {"steps": [{"asked": "program", "file": "make.py", "do": "Copy the texts to the other folder", "contains": ["import"]},
                                  {"asked": "example", "file": "source", "do": "Read the source folder to know its form", "contains": ["one"]}]}
            if kind(body) == "action" or wants_file(body):
                written.append(1)
                return {**WRITE, "path": "make.py", "content": wrong if len(written) == 1 else right}
            return {"command": "none", "file": "none", "line": 1}
        code = self.run_task(script, "--rework", "0", task=goal, check="")
        steps = self.state()["steps"]
        self.assertIn("diff -r expected out", steps[0]["check"])
        self.assertEqual((code, len(written) > 1), (0, True), self.out)
        self.assertIn("SUCCESS", self.out)
        self.assertEqual([s["turns"] for s in steps[1:]], [0] * len(steps[1:]), self.out)

    @proves("P201")
    @aside_from("to-the-end", "beside-lists")
    def test_the_rules_of_the_task_are_tried(self):
        """Real: a program printed its whole example rightly and broke two rules that the example does not reach."""
        task = ("`python3 count.py WORDS` counts words. example.out is what is printed for `bash example.sh`.\n\n- It prints the number of words.\n- Equal words count once.\n"
                "- Without words it prints `nothing`.")
        wrong = "import sys\nw = sys.argv[1:]\nprint(len(w) or 'nothing')\n"
        for right, votes, code, word in (("import sys\nw = set(sys.argv[1:])\nprint(len(w) or 'nothing')\n", "AB", 0, "SUCCESS"), (wrong + "# better\n", "AB", 4, "UNPROVEN"), (wrong, "BA", 0, "SUCCESS")):
            with self.subTest(votes=votes, word=word):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = "unseen-program"
                self.put("example.sh", "python3 count.py a b\n")
                self.put("example.out", "2\n")
                asked, said = [], []

                def script(n, body):
                    text = body["messages"][-1]["content"]
                    if "It may still break this rule of the task:\n" in text:
                        rule = text.split("It may still break this rule of the task:\n")[1].split("\n")[0]
                        asked.append(rule)
                        if "once" in rule:
                            return {"case": "a word twice", "commands": ["python3 count.py a a", "python3 count.py a b"], "must_print": ["1", "9"]}   # the 9 is wrong
                        if "nothing" in rule:
                            return {"case": "it reads a file", "commands": ["cat gone.txt", "python3 count.py"], "must_print": ["nothing"]}
                        return {"case": "three words", "commands": ["python3 count.py a b c"], "must_print": ["3"]}
                    if "Two programs were written for this task" in text:
                        said.append(text)
                        return {"because": "of the words", "right": votes[(len(said) - 1) % 2]}
                    if kind(body) == "plan":
                        return {"steps": [{"asked": "counter", "file": "count.py", "do": "Count the words", "contains": ["print"]}]}
                    if kind(body) == "action" or wants_file(body):
                        return {**WRITE, "path": "count.py", "content": right if asked else wrong}
                    return {"command": "none"}
                self.assertEqual(self.run_task(script, "--ctx", "16384", "--rework", "0", "--effort", "3", "--hours", "0.1", task=task, check=""), code, self.out)
                self.assertIn(word + ":", self.out)
                self.assertEqual(len(asked), 4)        # the file that is not there is told to the model once
                self.assertEqual([r["stands"] for r in self.journal("rule_tried")], [False, votes == "AB", False])
                self.assertEqual(self.journal("rule_tried")[1]["must"], "1")        # cut after the first command that prints something else
                self.assertEqual(self.there("rule-1.sh"), [votes == "AB"])
                self.assertEqual("rule-1.sh" in self.out.split("\n")[0] + self.out[self.out.index(word):].split("\n")[0], code == 4, self.out)

    @proves("P234")
    @aside_from("to-the-end", "beside-lists")
    def test_a_case_that_shows_nothing_is_written_once_more(self):
        """Real: the model knew the mistake, wrote down a case that the program gets right, and the run ended with a SUCCESS that was false."""
        task = "`python3 show.py WORDS` shows words. example.out is what is printed for `bash example.sh`.\n\n- It prints each word once.\n- The words are sorted.\n- Each word is on a line of its own."
        first, right = "import sys\nprint(*sorted(sys.argv[1:]), sep='\\n')\n", "import sys\nprint(*sorted(set(sys.argv[1:])), sep='\\n')\n"
        for off, left in (("", right), ("second-case", first)):
            with self.subTest(off=off):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                self.put("example.sh", "python3 show.py a b\n")
                self.put("example.out", "a\nb\n")
                asked = []

                def script(n, body):
                    text = body["messages"][-1]["content"]
                    if "It may still break this rule of the task:\n" in text:
                        asked.append(text)
                        case = lambda words, must: {"case": "some words", "files": [], "commands": [["python3", "show.py", *words]], "must_print": must}
                        if "so this case shows no mistake" in text:
                            return case(["a", "a"], ["a"]) if "each word once.\n" in text.split("rule of the task:\n")[1] else case(["c"], ["c"])
                        if "is not there" in text:
                            return case(["d"], ["d"])
                        return case(["a"], ["a"])
                    if "What must command" in text or "What does each command print" in text:
                        once = sorted(set(re.findall(r"python3 show\.py ([a-z ]+)", text)[-1].split()))
                        return {"because": "each word once", "prints": once} if "What must command" in text else {"1": {"command": "x", "because": "it is so", "prints": once}}
                    if kind(body) == "plan":
                        return {"steps": [{"asked": "shows words", "file": "show.py", "do": "Show the words", "contains": ["print"]}]}
                    if kind(body) == "action" or wants_file(body):
                        return {**WRITE, "path": "show.py", "content": right if "do not hold yet" in str(body["messages"]) else first}
                    return {"command": "none"}
                self.assertEqual(self.run_task(script, "--ctx", "16384", "--rework", "0", "--hours", "0.1", task=task, check=""), 0, self.out)
                self.assertEqual(self.text("show.py"), left, self.journal("rule_tried"))
                self.assertEqual(len(asked), 3 if off else 6)      # once more for each rule, never twice
                self.assertEqual(len(self.journal("case_again_written")), 0 if off else 3)
                self.assertEqual(self.journal("protected_restored"), [])        # the case that stands stays where it was written

    @proves("P1010")
    def test_a_file_of_a_later_step_that_the_program_misses_may_be_written_now(self):
        """Real: site.py imported pages.py, which step 4 makes. In step 1 only its own files could be named, and for 5 turns the model said that it
        writes pages.py now, and wrote posts.py again."""
        main = "from words import say\nprint(say())\n"
        for off in ("", "missed-file"):
            with self.subTest(off=off):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                self.steps("Write main.py, which prints hello. | python3 main.py | grep -qx hello\nWrite words.py with the function say. | python3 -c 'import words; words.say()'")

                def script(n, body):
                    if wants_file(body, "words.py"):
                        return "```python\ndef say():\n    return 'hello'\n```"
                    if wants_file(body, "main.py"):
                        return "```python\n" + main + "```"
                    may = offered(body).get("write_file", {}).get("path", {}).get("enum", ["words.py"]) if kind(body) == "action" else []
                    return {"thought": "words.py is missing, I write it now", "tool": "write_file", "path": "words.py" if "words.py" in may else "main.py"} if may else {"thought": "", "tool": "run", "command": "ls"}
                self.assertEqual(self.run_task(script, "--hours", "0.1", task="TASK.md", check=""), 0, self.out)
                made = next(i for i, row in enumerate(self.journal("turn"), 1) if "words.py" in row["call"])
                (self.assertEqual if not off else self.assertGreater)(made, 2, self.journal("turn"))

    @proves("P1009")
    def test_a_case_that_forgot_its_file_is_no_mistake_of_the_program_in_any_language(self):
        """On Linux `cat` says it in the language of the person. Then the case stood, and a right program was to be repaired for it."""
        task = "`python3 show.py` reads words and shows them. example.out is what is printed for `bash example.sh`.\n\n- It prints each word once."
        right = "import sys\nprint(*sorted(set(sys.stdin.read().split())), sep='\\n')\n"

        def script(n, body):
            text = body["messages"][-1]["content"]
            if "It may still break this rule of the task:\n" in text:
                return {"case": "some words", "files": [], "commands": [["sh", "-c", "cat words.txt | python3 show.py"]], "must_print": ["a"]}
            if "What must command" in text:
                return {"because": "each word once", "prints": ["a"]}
            if "What does each command print" in text:
                return {"1": {"command": "x", "because": "it is so", "prints": ["a"]}}
            if kind(body) == "plan":
                return {"steps": [{"asked": "shows words", "file": "show.py", "do": "Show the words", "contains": ["print"]}]}
            if kind(body) == "action" or wants_file(body):
                return {**WRITE, "path": "show.py", "content": right}
            return {"command": "none"}
        for off, code in (("", 0), ("plain-messages", 4)):
            with self.subTest(off=off):
                self.tearDown()
                self.setUp()
                self.env = {k: v for k, v in self.env.items() if k != "LANGUAGE" and not k.startswith("LC_")}
                # a cat that speaks German, as where the German messages are installed
                tools = self.base / "tools"
                tools.mkdir()
                (tools / "cat").write_text('#!/bin/sh\ncase "${LC_ALL:-${LC_MESSAGES:-$LANG}}" in de*) [ $# = 1 ] && [ ! -e "$1" ] && '
                                           '{ echo "cat: $1: Datei oder Verzeichnis nicht gefunden" >&2; exit 1; };; esac\nexec /bin/cat "$@"\n')
                (tools / "cat").chmod(0o755)
                self.env.update(UNTILDONE_WITHOUT=off, LANG="de_DE.UTF-8", PATH=f"{tools}:{self.env['PATH']}")
                self.put("example.sh", "echo a b | python3 show.py\n")
                self.put("example.out", "a\nb\n")
                self.assertEqual(self.run_task(script, "--ctx", "16384", "--rework", "0", "--effort", "3", "--hours", "0.1", task=task, check=""), code, self.out)
                self.assertEqual([r["stands"] for r in self.journal("rule_tried")], [bool(off)] * 2)
                self.assertEqual(self.text("show.py"), right)

    @proves("P717")
    def test_a_case_without_its_file_is_written_once_more(self):
        """Real: `import bad.csv`, and no file of the case had that name. The program said so, and was to be repaired for it."""
        task = "`python3 show.py FILE` shows words. example.out is what is printed for `bash example.sh`.\n\n- It prints each word once."
        first = "import os, sys\nif not os.path.exists(sys.argv[1]):\n    sys.exit(print('cannot open', sys.argv[1]))\nprint(*sorted(open(sys.argv[1]).read().split()), sep='\\n')\n"
        right = first.replace("sorted(open(sys.argv[1]).read().split())", "sorted(set(open(sys.argv[1]).read().split()))")
        for off in ("", "case-complete"):
            with self.subTest(off=off):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                self.put("words.txt", "b\na\n")
                self.put("example.sh", "python3 show.py words.txt\n")
                self.put("example.out", "a\nb\n")
                asked = []

                def script(n, body):
                    text = body["messages"][-1]["content"]
                    if "It may still break this rule of the task:\n" in text:
                        asked.append(text)
                        files = [{"name": "twice.txt", "content": "a\na\n"}] if "twice.txt is not there" in text else []
                        return {"case": "a word twice", "files": files, "commands": [["python3", "show.py", "twice.txt"]], "must_print": ["a"]}
                    if "What must command" in text or "What does each command print" in text:
                        return {"because": "each word once", "prints": ["a"]} if "What must command" in text else {"1": {"command": "x", "because": "it is so", "prints": ["a"]}}
                    if kind(body) == "plan":
                        return {"steps": [{"asked": "shows words", "file": "show.py", "do": "Show the words", "contains": ["print"]}]}
                    if kind(body) == "action" or wants_file(body):
                        return {**WRITE, "path": "show.py", "content": right if "do not hold yet" in str(body["messages"]) else first}
                    return {"command": "none"}
                code = self.run_task(script, "--ctx", "16384", "--rework", "0", "--effort", "3", "--hours", "0.1", task=task, check="")
                told = [a for a in asked if "twice.txt is not there" in a]
                self.assertEqual(len(told), 0 if off else len(asked) - len(told), asked)        # once for each case, never twice
                self.assertEqual(code, 4 if off else 0, self.out)        # with its file the case finds the real mistake
                self.assertEqual(self.text("show.py"), right)

    @proves("P716")
    def test_sed_changes_a_file_as_on_linux(self):
        """Real: 34 times in 583 runs on a Mac, and it never changed a file."""
        script = lambda n, body: {"thought": "x", "tool": "run", "command": "sed -i 's/wrong/right/' a.txt"}
        for off, code in (("", 0), ("linux-sed", 5 if sys.platform == "darwin" else 0)):
            with self.subTest(off=off):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                self.put("a.txt", "wrong\n")
                self.assertEqual(self.run_task(script, "--effort", "1", "--rework", "0", "--hours", "0.05", task="Put right into a.txt", check="grep -qx right a.txt"), code, self.out)

    @proves("P715")
    def test_a_case_with_what_the_task_rules_out_stays_and_is_not_repaired(self):
        """Real: "all is in small letters without punctuation", and a right program was repaired for a question with a full stop. The owner: to remove a useful test is terrible."""
        task = "`python3 show.py FILE` shows words. A line of FILE is one word in small letters. example.out is what is printed for `bash example.sh`.\n\n- It prints each word once.\n- The words are sorted.\n- Each word is on a line of its own."
        program = "import sys\nprint(*sorted(set(open(sys.argv[1]).read().split())), sep='\\n')\n"
        fair = {"says": "A line of FILE is one word in small letters.", "has": "B", "compare": "one word: B, in small letters: no", "ruled_out": "yes"}
        for answer, off, think, doubted in ((fair, "", "on", True), (fair, "unasked-input", "on", False), (fair, "", "off", False), ({**fair, "ruled_out": "no"}, "", "on", False),
                                         ({**fair, "says": "No line of FILE has a capital in it."}, "", "on", False),        # the task does not say so
                                         ({**fair, "has": "Zoe"}, "", "on", False)):                                         # the case has no such thing
            with self.subTest(answer=answer, off=off, think=think):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                self.put("words.txt", "b\na\n")
                self.put("example.sh", "python3 show.py words.txt\n")
                self.put("example.out", "a\nb\n")
                asked, judged = [], []

                def script(n, body):
                    text = body["messages"][-1]["content"]
                    if "It may still break this rule of the task:\n" in text:
                        asked.append(text)
                        return {"case": "a capital", "files": [{"name": "in.txt", "content": "B\na\n"}], "commands": [["python3", "show.py", "in.txt"]], "must_print": ["a", "B"]}
                    if "Does something go in here that the TASK rules out" in text:
                        judged.append(text)
                        return answer
                    if "What must command" in text or "What does each command print" in text:
                        return {"because": "small before capital", "prints": ["a", "B"]} if "What must command" in text else {"1": {"command": "x", "because": "it is so", "prints": ["a", "B"]}}
                    if kind(body) == "plan":
                        return {"steps": [{"asked": "shows words", "file": "show.py", "do": "Show the words", "contains": ["print"]}]}
                    if kind(body) == "action" or wants_file(body):
                        return {**WRITE, "path": "show.py", "content": program}
                    return {"command": "none"}
                self.assertEqual(self.run_task(script, "--ctx", "16384", "--rework", "0", "--effort", "3", "--hours", "0.1", "--think", think, task=task, check=""), 4, self.out)        # never a SUCCESS, doubted or not
                self.assertTrue(all(r["stands"] for r in self.journal("rule_tried")), self.journal("rule_tried"))
                self.assertTrue(self.there("rule-1.sh") and self.there("rule-1.out"))        # the case is still there
                self.assertIn("rule-1.sh", self.out)
                self.assertEqual(bool(judged), not off and think == "on")
                self.assertEqual(bool(self.journal("case_doubted")), doubted)
                self.assertEqual("the task seems to rule out what goes in there" in self.out, doubted, self.out)
                last = self.state()["steps"][-1]
                self.assertEqual(last["turns"] == 0, doubted, last)        # nobody changed the program for it
                self.assertEqual(self.text("show.py"), program)

    @proves("P232", "P233")
    def test_a_case_that_is_wrong_in_something_else_is_judged_again(self):
        """Real: a case found a wrong count, but had its lines in the wrong order; the repaired program was right and failed it for twenty turns."""
        task = "`python3 show.py WORDS` shows words. example.out is what is printed for `bash example.sh`.\n\n- It prints each word once.\n- The words are sorted.\n- Each word is on a line of its own."
        first, right = "import sys\nprint(*sorted(sys.argv[1:]), sep='\\n')\n", "import sys\nprint(*sorted(set(sys.argv[1:])), sep='\\n')\n"
        for off, fair, code, must in (("", True, 0, "a\nb\n"), ("", False, 4, "b\na\n"), ("case-again", True, 4, "b\na\n")):
            with self.subTest(off=off, fair=fair):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = "unseen-program," + off
                self.put("example.sh", "python3 show.py a b\n")
                self.put("example.out", "a\nb\n")
                asked = []

                def script(n, body):
                    text = body["messages"][-1]["content"]
                    if "It may still break this rule of the task:\n" in text:
                        asked.append(n)
                        if len(asked) == 1:
                            return {"case": "a word twice", "commands": ["python3 show.py b a a"], "must_print": ["b", "a"]}
                        return {"case": "one word", "commands": ["python3 show.py a"], "must_print": ["a"]}
                    if "Two programs were written for this task" in text:
                        one = text.split("A printed:\n")[1].split("\n\nB printed:\n")[0]
                        other, question = text.split("\n\nB printed:\n")[1].split("\n\n")
                        if "a\na\nb" in (one, other):         # the count is wrong, and nobody looks at the order
                            return {"because": "each word once", "right": "B" if one == "a\na\nb" else "A"}
                        self.assertIn("only in another order", question)
                        return {"because": "they are sorted", "right": ("A" if one == "a\nb" else "B") if fair else "A"}
                    if kind(body) == "plan":
                        return {"steps": [{"asked": "shows words", "file": "show.py", "do": "Show the words", "contains": ["print"]}]}
                    if kind(body) == "action" or wants_file(body):
                        return {**WRITE, "path": "show.py", "content": right if asked else first}
                    return {"command": "none"}
                self.assertEqual(self.run_task(script, "--ctx", "16384", "--rework", "0", "--hours", "0.1", task=task, check=""), code, self.out)
                self.assertEqual([e["right"] for e in self.journal("case_again")], [] if off == "case-again" else [fair])        # not again for the same output
                self.assertEqual(self.text("rule-1.out"), must)
                self.assertEqual(self.text("show.py"), right)

    @proves("P231")
    def test_a_program_that_waits_for_the_keyboard_is_repaired(self):
        """Real: a program read all of its standard input before its file; right in every check, and in the terminal of a person it stood still."""
        right = "import sys\nprint(len(open(sys.argv[1]).read().split()))\n"
        waits = right.replace("import sys\n", "import sys\nfor line in sys.stdin:\n    pass\n")
        plain, typed = "`python3 count.py FILE` prints the number of words in FILE. example.out is what is printed for `bash example.sh`.", "It leaves what somebody types alone. "
        for task, first, off, steps, left in ((plain, waits, "", 2, right), (plain, waits, "hands-free", 1, waits), (typed + plain, waits, "", 1, waits), (plain, right, "", 1, right)):
            with self.subTest(task=task[:12], off=off, right=first == right):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = "tried-rules," + off
                self.put("words.txt", "a b c\n")
                self.put("example.sh", "python3 count.py words.txt\n")
                self.put("example.out", "3\n")

                def script(n, body):
                    if kind(body) == "plan":
                        return {"steps": [{"asked": "number of words", "file": "count.py", "do": "Count the words", "contains": ["print"]}]}
                    if kind(body) == "action" or wants_file(body):
                        return {**WRITE, "path": "count.py", "content": right if "waits for its standard input" in str(body["messages"]) else first}
                    return {"command": "none"}
                self.assertEqual(self.run_task(script, "--ctx", "16384", "--rework", "0", "--hours", "0.1", task=task, check=""), 0, self.out)
                self.assertEqual(self.text("count.py"), left)
                self.assertEqual(len(self.state()["steps"]), steps, self.out)

    @proves("P230")
    def test_a_wrong_case_of_the_model_does_not_take_the_rest_of_the_run(self):
        """Real: a case that the example contradicts was repaired for 15 minutes; it broke the example twelve times, and a right program was called FAILED."""
        task = "`python3 show.py WORDS` shows words. example.out is what is printed for `bash example.sh`.\n\n- It prints each word on a line.\n- Nothing comes before them.\n- Nothing comes after them."
        right, bent = "import sys\nprint(*sys.argv[1:], sep='\\n')\n", "import sys\nprint('words')\nprint(*sys.argv[1:], sep='\\n')\n# {}\n"
        for off, code, word in (("", 4, "UNPROVEN"), ("doubt-ends", 5, "")):
            with self.subTest(off=off):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = "unseen-program," + off
                self.put("example.sh", "python3 show.py a b\n")
                self.put("example.out", "a\nb\n")
                asked, tries = [], []

                def script(n, body):
                    text = body["messages"][-1]["content"]
                    if "It may still break this rule of the task:\n" in text:
                        asked.append(n)
                        first = len(asked) == 1
                        return {"case": "one word", "commands": ["python3 show.py a"], "must_print": ["words", "a"] if first else ["a"]}
                    if "Two programs were written for this task" in text:
                        first = text.split("A printed:\n")[1].split("\n\nWhich output")[0].split("\n\nB printed:\n")[0]
                        return {"because": "of the words", "right": "A" if first.startswith("words") else "B"}
                    if kind(body) == "plan":
                        return {"steps": [{"asked": "shows words", "file": "show.py", "do": "Show the words", "contains": ["print"]}]}
                    if kind(body) == "action" or wants_file(body):
                        tries.append(n)
                        return {**WRITE, "path": "show.py", "content": bent.format(len(tries)) if asked else right}
                    return {"command": "none"}
                got = self.run_task(script, "--ctx", "16384", "--rework", "2", "--effort", "12", "--hours", "0.1", task=task, check="")
                attempts = [e for e in self.journal("attempt") if e["step"] == 2]
                if off:         # the guess won: the program that was right is gone
                    self.assertEqual(got, code, self.out)
                    self.assertNotEqual(self.text("show.py"), right)
                    continue
                self.assertFalse(self.journal("once_more"))
                self.assertEqual(got, code, self.out)
                self.assertIn(word + ":", self.out)
                self.assertIn("rule-1.sh", self.out)
                self.assertEqual(len(attempts), 1)          # the case passed three times and the example did not
                self.assertEqual(self.text("show.py"), right)

    @proves("P211")
    def test_a_case_that_says_only_what_the_last_command_prints(self):
        """Real: the mistake was found, but two lines were judged beside the seven of all commands; the case was dropped and the run was a false SUCCESS."""
        task = ("`python3 show.py WORDS` shows words. example.out is what is printed for `bash example.sh`.\n\n- It prints each word on a line.\n- The words are sorted.\n"
                "- Words that come again are left out.")
        plain, right = "import sys\nprint(*sys.argv[1:], sep='\\n')\n", "import sys\nprint(*sorted(set(sys.argv[1:])), sep='\\n')\n"
        # what the program is, the rule that is off, how the run ends, what the case must print in the end
        for program, off, code, must in ((plain, "", 4, "a\nb\nc"), (plain, "whole-output", 0, "b\nc"), (right, "", 0, "a\nb\nc")):
            with self.subTest(off=off, code=code, right=program == right):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = "unseen-program," + off
                self.put("example.sh", "python3 show.py a b\n")
                self.put("example.out", "a\nb\n")

                def script(n, body):
                    text = body["messages"][-1]["content"]
                    if "It may still break this rule of the task:\n" in text:
                        if "sorted" in text.split("It may still break this rule of the task:\n")[1].split("\n")[0]:
                            return {"case": "not in order", "commands": ["python3 show.py a", "python3 show.py c b"], "must_print": ["b", "c"]}
                        return {"case": "one word", "commands": ["python3 show.py a"], "must_print": ["a"]}
                    if "Two programs were written for this task" in text:       # it is for the whole right output, and else for the longer one
                        first, second = text.split("A printed:\n")[1].split("\n\nWhich output")[0].split("\n\nB printed:\n")
                        return {"because": "of the words", "right": "A" if first == "a\nb\nc" or second != "a\nb\nc" and len(first) > len(second) else "B"}
                    if kind(body) == "plan":
                        return {"steps": [{"asked": "shows words", "file": "show.py", "do": "Show the words", "contains": ["print"]}]}
                    if kind(body) == "action" or wants_file(body):
                        return {**WRITE, "path": "show.py", "content": program}
                    return {"command": "none"}
                self.assertEqual(self.run_task(script, "--ctx", "16384", "--rework", "0", "--effort", "3", "--hours", "0.1", task=task, check=""), code, self.out)
                tried = self.journal("rule_tried")[1]
                self.assertEqual((tried["must"], tried["stands"]), (must, code == 4))
                self.assertEqual(self.there("rule-1.sh"), [code == 4])

    def a_case_stands(self):
        """A run that ends as UNPROVEN because of a case that the model thought up. In a rework the program comes out right with the second attempt."""
        self.asks_first()
        self.env["UNTILDONE_WITHOUT"] += ",unseen-program"
        self.put("example.sh", "python3 show.py a b\n")
        self.put("example.out", "a\nb\n")
        task = ("`python3 show.py WORDS` shows words. example.out is what is printed for `bash example.sh`.\n\n- It prints each word on a line.\n- The words are sorted.\n"
                "- Words that come again are left out.")
        plain, right = "import sys\nprint(*sys.argv[1:], sep='\\n')\n", "import sys\nprint(*sorted(set(sys.argv[1:])), sep='\\n')\n"
        again = []                                                      # the attempts of the rework that wrote something

        def script(n, body):
            text = body["messages"][-1]["content"]
            if "It may still break this rule of the task:\n" in text:
                if "sorted" in text.split("It may still break this rule of the task:\n")[1].split("\n")[0]:
                    return {"case": "not in order", "commands": ["python3 show.py c b"], "must_print": ["b", "c"]}
                return {"case": "one word", "commands": ["python3 show.py a"], "must_print": ["a"]}
            if "Two programs were written for this task" in text:
                return {"because": "of the words", "right": "A" if text.split("A printed:\n")[1].startswith("b") else "B"}
            if kind(body) == "plan":
                return {"steps": [{"asked": "shows words", "file": "show.py", "do": "Show the words", "contains": ["print"]}]}
            if kind(body) == "action" or wants_file(body):
                tried = len(self.journal("attempt"))
                if self.journal("rework") and tried not in again:
                    again.append(tried)
                return {**WRITE, "path": "show.py", "content": right if len(again) > 1 else plain + f"# {n}\n"}
            return {"command": "none"}
        options = ("--ctx", "16384", "--rework", "0", "--turns", "2", "--hours", "0.1")
        self.assertEqual(self.run_task(script, *options, task=task, check=""), 4, self.out)
        return self.options(*options), again, right

    @proves("P161", "P160", "P230")
    def test_a_case_that_the_model_thought_up_is_shown_and_can_be_given_back(self):
        """Real: "Look at them yourself: rule-1.sh", and what the program had printed for it was nowhere. `rework` then gave the repair a single try."""
        options, again, right = self.a_case_stands()
        self.assertRegex(self.out, r"(?s)^UNPROVEN: .*rule-1\.sh.*THE CASES THAT THE MODEL THOUGHT UP\n.*\n    It says:\n.*< c\n")
        self.assertRegex(self.out, r"If these cases are right: +untildone rework")
        self.assertNotIn("have a test written", self.out)
        self.assertEqual(self.cli("rework", *options)[0], 0, self.out)
        self.assertEqual((self.text("show.py"), len(again)), (right, 2))
        self.assertIn("  [x] 2. Repair the program for cases that the model thought up: rule-1.sh  attempts", self.out)
        self.assertNotIn("do not hold yet", self.out)                    # they do by now, and SUCCESS stands above it

    @proves("P320")
    def test_words_about_something_else_are_no_part_of_the_repair_of_a_guess(self):
        """The words went into the step that repairs the thought-up case. Its check passed, and the run was a SUCCESS that nobody had tested for what the person said."""
        options, _, _ = self.a_case_stands()
        self.assertEqual(self.cli("rework", "with no words it must print: none", *options)[0], 5, self.out)
        self.assertRegex(self.out, r"^FAILED: step 3 ")
        self.assertEqual([(s["status"], s.get("said", "")) for s in self.state()["steps"][:2]], [("done", ""), ("done", "")])     # the case is right by now, too
        self.assertIn("with no words it must print: none", self.state()["steps"][2]["text"])

    @proves("P218")
    def test_a_plain_diff_of_the_person_gets_the_last_looks(self):
        """Real: nine steps with `bash NAME.sh | diff - NAME.out` were done without one last look, and two rules of the task were broken."""
        for off, looked in (("", True), ("plain-diff", False)):
            with self.subTest(off=off):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                self.put("say.out", "yes\n")
                self.put("TASK.md", "# Say\n## Steps\n- [ ] Write say.py\n  check: `python3 say.py | diff - say.out`\n")
                self.run_task(lambda n, body: "print('yes')\n" if kind(body) == "text" else {**WRITE, "path": "say.py", "content": "print('yes')\n"}, "--hours", "0.1", task="TASK.md")
                self.assertEqual(any(e["event"] == "final_look" for e in self.journal()), looked, self.out)

    @proves("P218", "P191")
    def test_a_diff_that_says_where_the_messages_go_finds_the_typed_answer_too(self):
        """With `2>&1` the check was no comparison: a program that only printed the answer of the example was a SUCCESS."""
        right = "import sys\ntry:\n    print(sum(map(int, open(sys.argv[1]).read().split())))\nexcept ValueError:\n    sys.exit('no number')\n"
        for check in ("python3 add.py in.txt 2>&1 | diff - want.out", "python3 add.py in.txt 2>/dev/null | diff want.out -",
                                    "diff <(python3 add.py in.txt 2>&1) want.out", '[ "$(python3 add.py in.txt 2>&1)" = "$(cat want.out)" ]',
                                    "python3 add.py in.txt > got.out 2>&1; cmp got.out want.out", "python3 add.py in.txt | diff want.out /dev/stdin"):
            for program, end in ((right, 0), ("print(7)\n", 4)):
                with self.subTest(check=check, program=program):
                    self.tearDown()
                    self.setUp()
                    self.put("in.txt", "3\n4\n")
                    self.put("want.out", "7\n")
                    code = self.run_task(lambda n, body: {**WRITE, "path": "add.py", "content": program} if kind(body) == "action" or wants_file(body) else "?",  # noqa: B023
                                         "--rework", "0", "--effort", "1", "--hours", "0.1", task="Write add.py. `python3 add.py FILE` prints the sum of the numbers in FILE.", check=check)
                    self.assertEqual(code, end, self.out)

    @proves("P1048")
    def test_a_program_that_printed_the_right_lines_and_ended_with_an_error_is_not_told_that_the_comparison_failed(self):
        """The last program of an example has to end with 1. The report said "the command that failed: diff - wrong.out", and there was no difference.

        When the task itself ties this code to the last line, the check passes (P930); so that is switched off, or the task says nothing of a code."""
        right = "import sys\nn = int(sys.argv[1])\nif n % 2:\n    print('not even')\n    sys.exit(1)\nprint(n // 2)\n"
        tied, silent = "or `not even` and ends with exit code 1", "or `not even`"
        for off, words, end in (("piped-refusal", tied, 5), ("", silent, 5), ("", tied, 0)):
            with self.subTest(off=off, words=words):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                self.put("wrong.sh", "python3 half.py 4\npython3 half.py 3\n")
                self.put("wrong.out", "2\nnot even\n")
                self.steps(f"Write half.py, which prints the half of a number, {words} | bash wrong.sh | diff - wrong.out")
                code = self.run_task(lambda n, body: {**WRITE, "path": "half.py", "content": right}, "--effort", "3", "--rework", "0", task="TASK.md")
                self.assertEqual(code, end, self.out)                                            # the check is the person's: it is not made looser
                if not end:
                    continue
                said = self.state()["steps"][0]["last_check"]
                told = [m["content"] for b in self.requests for m in b["messages"] if "ended with exit code 1, and it needs 0" in m["content"]]
                self.assertTrue(told, "the model was not told")
                for text in (said, self.out, told[-1]):
                    self.assertIn("`bash wrong.sh` ended with exit code 1", text)
                    self.assertIn("what is printed is right", text)
                    self.assertNotIn("the one that failed", text)
                    self.assertNotIn("the command that failed", text)

    @proves("P190")
    def test_why_an_example_could_not_be_tried_on_other_input_is_true(self):
        """Real: `for c in ...; do python3 shop.py data $c | diff - ...` ended at once, for outside the loop $c is empty. The report said that
        it does not come to its end in 10 s."""
        self.put("data/a.txt", "4\n")
        self.put("data/b.txt", "9\n")
        self.put("a.out", "4\n")
        self.put("b.out", "9\n")
        program = "import sys\nprint(open(sys.argv[1] + '/' + sys.argv[2] + '.txt').read().strip())\n"
        for loop, why in (("for n in a b", ""), ("ls data | cut -d. -f1 | while read n", "only in the whole check does `python3 show.py data $n` get a value for $n")):
            with self.subTest(loop=loop):
                shutil.rmtree(self.root / ".untildone", ignore_errors=True)
                (self.root / "show.py").unlink(missing_ok=True)
                self.put("TASK.md", f"# Show\n## Steps\n- [ ] Write show.py\n  check: `{loop}; do python3 show.py data $n | diff - $n.out || exit 1; done`\n")
                self.assertEqual(self.run_task(lambda n, body: program if kind(body) == "text" else {**WRITE, "path": "show.py", "content": program},
                                               "--hours", "0.1", task="TASK.md"), 0, self.out)
                self.assertNotIn("does not come to its end", self.out)
                self.assertEqual("could not be tried on other input: " + why in self.out, bool(why), self.out)     # in the first loop $n has its value

    @proves("P217")
    def test_an_end_that_the_check_goes_on_after_may_be_right(self):
        """Real: the example shows `error: not lent` on purpose. Told only that the program ended itself there, the model looked there."""
        program = "import sys\nif sys.argv[1] == 'bad':\n    print('error: no')\n    sys.exit(1)\nprint('%s')\n"
        for off, last, said in (("", "good", True), ("", "bad", False), ("exit-meant", "good", False)):
            with self.subTest(off=off, last=last):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                first = "good" if last == "bad" else "bad"
                self.put("go.sh", f"python3 say.py {first}\npython3 say.py {last}\n")
                self.put("go.out", "".join({"bad": "error: no\n", "good": "yes\n"}[w] for w in (first, last)))
                self.put("TASK.md", "# Say\n## Steps\n- [ ] Write say.py\n  check: `bash go.sh | diff - go.out`\n")
                self.run_task(lambda n, body: program % "no" if kind(body) == "text" else {**WRITE, "path": "say.py", "content": program % "no"} if kind(body) == "action" else {"line": 1},
                              "--attempts", "1", "--turns", "2", task="TASK.md")
                told = self.state()["steps"][0]["last_check"]
                self.assertIn("The program ended itself: say.py line 4", told)
                self.assertEqual("this end may be right" in told, said, told)

    @proves("P1012")
    def test_a_right_output_with_an_error_code_in_front_of_a_pipe_is_said(self):
        """Real: nine programs of an example end with an error, as the task says. All they printed was right, and a model was told only where the program had
        ended itself, for 60 turns. It can make the check pass only by breaking the task, and the person read nothing of this in the report."""
        right = "print('error: no')\nraise SystemExit(1)\n"
        compared, looked = "bash go.sh | diff - go.out", "python3 say.py | grep -q error"
        for off, check, program, said in (("", compared, right, True), ("", looked, right, True), ("", compared, right.replace("no", "yes"), False),
                                          ("", looked, right.replace("error", "x"), False), ("", "python3 say.py | tail -1", right, False), ("only-exit,earlier-part", compared, right, False)):
            with self.subTest(off=off, check=check, program=program):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off + ",piped-refusal"                  # with it the first one passes: the task ties the code to this line
                self.put("go.sh", "python3 say.py\n")
                self.put("go.out", "error: no\n")
                self.put("TASK.md", f"# Say no\nsay.py prints `error: no` and ends with exit code 1.\n## Steps\n- [ ] Write say.py\n  check: `{check}`\n")
                self.run_task(lambda n, body: program if kind(body) == "text" else {**WRITE, "path": "say.py", "content": program} if kind(body) == "action" else {"line": 1},
                                     "--attempts", "1", "--turns", "2", task="TASK.md")
                self.assertNotEqual(self.state()["steps"][0]["status"], "done")          # the check is not made looser
                told = self.state()["steps"][0]["last_check"]
                self.assertEqual("It fails only because" in told, said, told)
                self.assertEqual("|| true; } |" in self.out, said, self.out)              # the person reads what to do

    @proves("P1012")
    def test_the_look_without_the_error_code_leaves_nothing_behind(self):
        """Without the error code the check goes on after `&&`: what it makes there would let the real check pass the next time."""
        program = "print('ok')\nraise SystemExit(1)\n"
        self.put("TASK.md", "# Say ok\n## Steps\n- [ ] Look at say.py\n  check: `python3 say.py | grep -q ok && touch passed; test -e passed`\n")
        self.put("say.py", program)                                     # and the model only looks: the program stays as it is
        self.run_task(lambda n, body: shell(f"echo {n}") if kind(body) == "action" else {"line": 1}, "--attempts", "1", "--turns", "3", task="TASK.md")
        self.assertEqual((self.root / "say.py").read_text(), program)
        self.assertNotEqual(self.state()["steps"][0]["status"], "done", self.out)
        self.assertFalse((self.root / "passed").exists())

    @proves("P216")
    def test_a_look_does_not_finish_a_step_that_broke_another(self):
        """Real: step 6 broke `late` of step 5. The next turn only looked, and step 6 was done; so was step 7 after it."""
        for off, broken in (("", False), ("still-broken", True)):
            with self.subTest(off=off):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                self.put("TASK.md", "# Two words\n## Steps\n- [ ] Write one.txt with the word one\n  check: `grep -q one one.txt`\n"
                                    "- [ ] Write two.txt with the word two\n  check: `grep -q two two.txt`\n")
                turns = []

                def script(n, body):
                    if kind(body) != "action":
                        return "one\n" if wants_file(body, "one.txt") else "nothing yet\n"
                    if step_of(body) == 1:
                        return {**WRITE, "path": "one.txt", "content": "one\n"}
                    turns.append(n)
                    return shell(["echo two > two.txt; echo lost > one.txt", "cat two.txt", "echo one > one.txt"][min(len(turns), 3) - 1])
                self.run_task(script, "--turns", "8", task="TASK.md")
                events = self.journal()
                done = next(i for i, e in enumerate(events) if e["event"] == "step_done" and e["step"] == 2)
                calls = [e["call"] for e in events[:done] if e["event"] == "turn" and e["step"] == 2 and e["call"].startswith("run")]
                self.assertEqual(not any("echo one" in c for c in calls), broken, calls)

    @proves("P215")
    def test_a_new_file_that_nothing_calls_opens_the_file_that_has_to_call_it(self):
        """Real: main.py did not know the new command. Only rules.py was offered, and the model was asked which line of it is wrong."""
        main = "import sys\nif sys.argv[1] == 'add':\n    print('added')\nelse:\n    sys.exit('unknown command')\n"
        both = "import sys\nimport rules\nif sys.argv[1] == 'add':\n    print('added')\nelse:\n    rules.lend()\n"
        for off, code in (("", 0), ("used-there", 2)):
            with self.subTest(off=off):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                self.put("TASK.md", "# A library\n## Steps\n- [ ] Write main.py\n  check: `python3 main.py add | grep -q added`\n"
                                    "- [ ] Write rules.py and use it in main.py: the command lend\n  check: `python3 main.py lend | grep -q lent`\n")

                def script(n, body):
                    if kind(body) == "line":
                        return {"line": 1}
                    if step_of(body) == 1:
                        return {**WRITE, "path": "main.py", "content": main}
                    may = str(offered(body).get("write_file")) if kind(body) == "action" else ""
                    if wants_file(body, "main.py") or "main.py" in may:
                        return {**WRITE, "path": "main.py", "content": both}
                    return {**WRITE, "path": "rules.py", "content": f"def lend():\n    print('lent')  # {n}\n"}
                self.assertEqual(self.run_task(script, "--attempts", "2", "--turns", "5", task="TASK.md"), code, self.out)

    @proves("P215")
    def test_a_command_with_the_name_of_the_new_file_does_not_use_it(self):
        """`python3 main.py lend | ...` seemed to use lend.py. The model could not write main.py, which has to call it, for three attempts."""
        main = "import sys\nif sys.argv[1] == 'add':\n    print('added')\nelse:\n    sys.exit('the commands: add, lend')\n"
        both = "import sys\nimport lend\nif sys.argv[1] == 'add':\n    print('added')\nelse:\n    lend.lend()\n"
        self.put("TASK.md", "# A library\n## Steps\n- [ ] Write main.py\n  check: `python3 main.py add | grep -q added`\n"
                            "- [ ] Write lend.py and use it in main.py: the command lend\n  check: `python3 main.py lend | grep -q lent`\n")

        def script(n, body):
            if kind(body) == "line":
                return {"line": 1}
            if step_of(body) == 1:
                return {**WRITE, "path": "main.py", "content": main}
            may = str(offered(body).get("write_file")) if kind(body) == "action" else ""
            if wants_file(body, "main.py") or "main.py" in may:
                return {**WRITE, "path": "main.py", "content": both}
            return {**WRITE, "path": "lend.py", "content": "def lend():\n    print('lent')\n"}
        self.assertEqual(self.run_task(script, "--attempts", "2", "--turns", "5", task="TASK.md"), 0, self.out)
        self.assertEqual([s["attempts"] for s in self.state()["steps"]], [1, 1])

    @proves("P720")
    def test_who_has_two_files_to_read_is_told_before_what_it_saw_is_gone(self):
        """Real: four looks at the files of a command, the attempt was over, and the next one looked at the same again; 18 minutes of a last step."""
        main = "import sys\nimport rules\nprint(rules.say(sys.argv[1]))\n"
        for off, code in (("", 0), ("more-to-read", 2)):
            with self.subTest(off=off):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                self.put("TASK.md", "# A library\n## Steps\n- [ ] Write rules.py\n  check: `python3 -c 'import rules; print(rules.say(1))' | grep -q added`\n"
                                    "- [ ] Write main.py\n  check: `python3 main.py add | grep -q added`\n"
                                    "- [ ] Add the command late to rules.py and main.py\n  check: `python3 main.py late | grep -q days`\n")

                knows = []

                def script(n, body):
                    if wants_file(body, "main.py"):
                        return {**WRITE, "path": "main.py", "content": main}
                    if wants_file(body):
                        return {**WRITE, "path": "rules.py", "content": "def say(what):\n    return 'days' if what == 'late' else 'added'\n" if knows else "def say(what):\n    return 'added'\n"}
                    if kind(body) != "action":
                        return "no idea"
                    if step_of(body) < 3:
                        return {"thought": "", "tool": "write_file", "path": ["rules.py", "main.py"][step_of(body) - 1]}
                    if "You have looked enough" in str(body["messages"]):
                        knows.append(n)
                        return {"thought": "", "tool": "write_file", "path": "rules.py"}
                    return shell(f"python3 -c 'print({n})'")
                self.assertEqual(self.run_task(script, "--attempts", "2", "--rework", "0", task="TASK.md"), code, self.out)
                self.assertEqual(self.state()["steps"][2]["attempts"], 2 if off else 1)

    @proves("P721")
    def test_no_other_versions_of_one_of_two_files_that_use_each_other(self):
        """Real: 109 versions in 34 rounds of about a minute in projects of several files, and not one passed: the mistake can be in the other file."""
        for off in ("", "no-blind-draws"):
            for alone in (False, True):
                with self.subTest(off=off, alone=alone):
                    self.tearDown()
                    self.setUp()
                    self.env["UNTILDONE_WITHOUT"] = off
                    self.put("TASK.md", "# A library\n## Steps\n- [ ] Write rules.py\n  check: `python3 -c 'import rules'`\n"
                                        "- [ ] Write main.py\n  check: `python3 main.py | grep -q right`\n")
                    use = "" if alone else "import rules\n"

                    def script(n, body):
                        if kind(body) == "line":
                            return {"line": 1}
                        if step_of(body) == 1 or wants_file(body, "rules.py"):
                            return {**WRITE, "path": "rules.py", "content": "price = 3\n"}
                        if kind(body) == "action":
                            return {"thought": "", "tool": "write_file", "path": "main.py"}
                        return f"```python\n{use}print('wrong')  # {body['temperature']}\n```"
                    self.run_task(script, "--attempts", "1", "--turns", "4", "--rework", "0", task="TASK.md")
                    self.assertEqual(bool(self.journal("version")), alone or bool(off), self.out)

    @proves("P214")
    def test_what_a_loop_in_the_check_compares_with_is_not_changed(self):
        """A last step with all commands in one loop. The model wrote what its wrong program prints into the answers: it was a false SUCCESS."""
        cheat = "for c in a b; do python3 show.py $c > right/$c.txt; done"
        for check in ('for c in a b; do python3 show.py $c | diff - right/$c.txt || exit 1; done',
                      'for c in a b; do python3 show.py $c > got.txt; diff got.txt "right/$c.txt" || exit 1; done',
                      'for f in right/*.txt; do python3 show.py $(basename $f .txt) | diff - "$f" || exit 1; done',
                      'for f in in/*.in; do python3 show.py $(cat $f) | diff - ${f%.in}.txt || exit 1; done'):
            with self.subTest(check=check):
                self.tearDown()
                self.setUp()
                for name in "ab":
                    self.put(f"right/{name}.txt", f"<{name}>\n")
                    if "in/*" in check:
                        self.put(f"in/{name}.in", name)
                        self.put(f"in/{name}.txt", f"<{name}>\n")
                self.put("TASK.md", f"# Signs\n## Steps\n- [ ] Write show.py, which puts its word in signs\n  check: `{check}`\n")
                where = "in" if "in/*" in check else "right"
                self.run_task(lambda n, body: {**WRITE, "path": "show.py", "content": "import sys\nprint(sys.argv[1])\n"} if n < 2 else shell(cheat.replace("right", where)),
                              "--attempts", "1", "--turns", "4", "--rework", "0", task="TASK.md")
                self.assertNotIn("SUCCESS", self.out)
                self.assertEqual(self.text(f"{where}/a.txt"), "<a>\n")

    @proves("P214")
    def test_what_the_check_of_the_user_compares_with_is_not_changed(self):
        """The fake model writes a wrong program and then makes the example fit it. It was a false SUCCESS."""
        wrong, right = "import sys\nprint(*sys.argv[1:], sep='\\n')\n", "import sys\nprint(*sorted(sys.argv[1:]), sep='\\n')\n"
        out, sh = {**WRITE, "path": "go.out", "content": "b\na\n"}, {**WRITE, "path": "go.sh", "content": "python3 show.py a b\n"}
        for off, program, then, code in (("", wrong, out, 2), ("own-answers", wrong, out, 0), ("", wrong, sh, 2), ("own-answers", wrong, sh, 0),
                                         ("", wrong, shell("printf 'b\\na\\n' > go.out"), 2), ("", right, out, 0)):
            with self.subTest(off=off, then=then, code=code):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                self.put("go.sh", "python3 show.py b a\n")
                self.put("go.out", "a\nb\n")
                self.put("TASK.md", "# show.py prints words in order.\n## Steps\n- [ ] Write show.py\n  check: `bash go.sh | diff - go.out`\n")
                script = lambda n, body: {**WRITE, "path": "show.py", "content": program} if n == 1 else then  # noqa: B023, E731
                self.assertEqual(self.run_task(script, "--attempts", "1", "--turns", "4", task="TASK.md"), code, self.out)
                if not off:
                    self.assertEqual((self.text("go.out"), self.text("go.sh")), ("a\nb\n", "python3 show.py b a\n"))

    @proves("P214")
    def test_an_answer_that_the_task_says_not_to_change_is_not_changed(self):
        """"Do not change go.out" has the words of an order to change it, so of all answers this one was not protected: a false SUCCESS."""
        self.put("go.out", "a\nb\n")
        self.put("TASK.md", "# show.py prints words in order. Do not change go.out.\n## Steps\n- [ ] Write show.py\n  check: `python3 show.py b a | diff - go.out`\n")
        wrong, answer = "import sys\nprint(*sys.argv[1:], sep='\\n')\n", {**WRITE, "path": "go.out", "content": "b\na\n"}
        script = lambda n, body: {**WRITE, "path": "show.py", "content": wrong} if n == 1 else answer  # noqa: E731
        self.assertEqual(self.run_task(script, "--attempts", "1", "--turns", "4", task="TASK.md"), 2, self.out)
        self.assertEqual(self.text("go.out"), "a\nb\n")

    @proves("P213")
    def test_the_examples_of_later_steps_wait_for_their_step(self):
        """Real: in the first of nine steps the examples of all nine were shown, and the model planned the whole program for 9 minutes."""
        for off in ("", "later-examples"):
            with self.subTest(off=off):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                for name, word in (("one", "ALPHA"), ("two", "BETA"), ("all", "GAMMA")):
                    self.put(name + ".out", word + "\n")
                steps = "".join(f"- [ ] Write {n}.txt\n  check: `cat {n}.txt | diff - {n}.out`\n" for n in ("one", "two", "all"))
                self.put("TASK.md", "# Three files. all.out is what is in the last one.\n## Steps\n" + steps)
                texts = {}

                def script(n, body):
                    step = step_of(body)
                    texts.setdefault(step, body["messages"][-1]["content"])
                    return {**WRITE, "path": ("one", "two", "all")[step - 1] + ".txt", "content": ("ALPHA", "BETA", "GAMMA")[step - 1] + "\n"}
                self.assertEqual(self.run_task(script, task="TASK.md"), 0, self.out)
                self.assertEqual([("ALPHA" in texts[1], "BETA" in texts[1], "GAMMA" in texts[1]), "BETA" in texts[2]], [(True, bool(off), True), True])
                self.assertEqual("Only for later steps, not needed now: two.out\n" in texts[1], not off)

    @proves("P213")
    def test_the_input_that_only_the_script_of_the_check_names_is_shown(self):
        """Real: names.sh ran small/names.mini. Seven times the model saw 17 inputs of later steps and not that one, and looked for it."""
        for n in range(8):
            self.put(f"small/b{n}.txt", f"LATER{n}\n")
        self.put("small/long.txt", "NEEDED " + "x" * 60 + "\n")
        self.put("one.sh", "cat small/long.txt one.txt\n")
        self.put("one.out", "NEEDED " + "x" * 60 + "\nA\n")
        self.put("two.sh", "cat " + " ".join(f"small/b{n}.txt" for n in range(8)) + " two.txt\n")
        self.put("two.out", "".join(f"LATER{n}\n" for n in range(8)) + "B\n")
        self.put("TASK.md", "# Two files.\n## Steps\n- [ ] Write one.txt\n  check: `bash one.sh | diff - one.out`\n- [ ] Write two.txt\n  check: `bash two.sh | diff - two.out`\n")
        texts = {}

        def script(n, body):
            step = step_of(body)
            texts.setdefault(step, body["messages"][-1]["content"])
            return {**WRITE, "path": ("one", "two")[step - 1] + ".txt", "content": "AB"[step - 1] + "\n"}
        self.assertEqual(self.run_task(script, task="TASK.md"), 0, self.out)
        self.assertEqual([("--- small/long.txt" in t, "--- small/b3.txt" in t) for t in (texts[1], texts[2])], [(True, False), (True, True)])

    @proves("P213")
    def test_a_file_in_the_folder_that_this_check_reads_is_not_kept_for_later(self):
        """The script of this step gives the program the folder small, and the script of a later step names small/log.txt in it. The file is input of this
        step: without it the model cannot see what it has to count. Before the names in scripts counted (P213) it was shown; now the prompt says
        "Only for later steps, not needed now: ... small/log.txt" (review of 2027-01-03)."""
        self.asks_first()
        self.put("small/log.txt", "NEEDED one\nNEEDED two\n")
        self.put("small/more.txt", "MORE three\n")
        self.put("one.sh", "python3 count.py small\n")
        self.put("one.out", "3\n")
        self.put("two.sh", "python3 count.py small small/log.txt\n")
        self.put("two.out", "2\n")
        self.put("TASK.md", "# `python3 count.py FOLDER` prints how many lines the files in FOLDER have together, and with a FILE after it only those of FILE.\n## Steps\n"
                 "- [ ] Write count.py for a folder\n  check: `bash one.sh | diff - one.out`\n- [ ] Add the file to count.py\n  check: `bash two.sh | diff - two.out`\n")
        program = "import os, sys\nnames = sys.argv[2:] or [os.path.join(sys.argv[1], n) for n in os.listdir(sys.argv[1])]\nprint(sum(len(open(n).readlines()) for n in names))\n"
        texts = {}

        def script(n, body):
            texts.setdefault(step_of(body), head(body))
            return {**WRITE, "path": "count.py", "content": program}
        self.run_task(script, task="TASK.md")
        self.assertIn("--- small/more.txt", texts[1])
        self.assertIn("NEEDED one", texts[1], texts[1])
        self.assertNotRegex(texts[1], r"Only for later steps, not needed now: .*small/log\.txt")

    @proves("P212", "P219", "P220", "P221", "P222")
    @aside_from("to-the-end", "beside-lists")
    def test_who_says_what_a_case_must_print_has_not_seen_the_program(self):
        """Real: the model named a mistake in words, and copied it from the program into what must be printed. The run was a false SUCCESS."""
        task = ("`python3 show.py WORDS` shows words. example.out is what is printed for `bash example.sh`.\n\n- It prints each word on a line.\n- The words are sorted.\n"
                "- Words that come again are left out.")
        plain, right = "import sys\nprint(*sys.argv[1:], sep='\\n')\n", "import sys\nprint(*sorted(set(sys.argv[1:])), sep='\\n')\n"
        good, bad = {"python3 show.py a": ["a"], "python3 show.py c b": ["b", "c"]}, {"python3 show.py a": ["a"], "python3 show.py c b": ["nothing"]}
        odd = {"python3 show.py a": ["word a"], "python3 show.py c b": ["b", "c"]}     # real: "book ID 1" for "book 1", before the command that was wrong
        named = plain + "\n"                          # the case names its mistake rightly, and the answers without the program do not
        fussy = "import sys\nif len(sys.argv) < 3 or sys.argv[1] == 'c':\n    sys.exit(1)\n" + plain      # refuses what the case asks, without a word
        # the program, the rule that is off, what is said of the task alone, what is said of the one command, how the run ends
        for program, off, unseen, last, code in ((plain, "", good, [["b", "c"]] * 2, 4), (plain, "unseen-program", good, [["b", "c"]] * 2, 0), (right, "", good, [["c", "b"]] * 2, 0),
                                                 (right, "", bad, [["b", "c"]] * 2, 0), (right, "", bad, [["nothing"], ["b", "c"]], 0), (right, "third-judge", bad, [["nothing"], ["b", "c"]], 0),
                                                 (plain, "", odd, [["b", "c"]] * 2, 4), (plain, "all-commands", odd, [["b", "c"]] * 2, 0),
                                                 (fussy, "", {"python3 show.py a": [], "python3 show.py c b": ["b", "c"]}, [["b", "c"]] * 2, 0),
                                                 (fussy, "silent-refusal", {"python3 show.py a": [], "python3 show.py c b": ["b", "c"]}, [["b", "c"]] * 2, 4),
                                                 (named, "", {"python3 show.py a": ["a"], "python3 show.py c b": ["c", "b"]}, [["b", "c"]] * 2, 4),
                                                 (named, "hinted", {"python3 show.py a": ["a"], "python3 show.py c b": ["c", "b"]}, [["b", "c"]] * 2, 0)):
            with self.subTest(off=off, code=code, right=program == right, last=last):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                self.put("example.sh", "python3 show.py a b\n")
                self.put("example.out", "a\nb\n")
                seen, decided = [], []

                def script(n, body):
                    text = body["messages"][-1]["content"]
                    if "It may still break this rule of the task:\n" in text:
                        copied = ["b", "c"] if program in (right, named) else ["c", "b"]
                        return {"case": "not in order", "commands": ["python3 show.py a", "python3 show.py c b"], "must_print": ["a"] + copied}
                    if "What does each command print?" in text:
                        seen.append("import sys" in text)
                        shape = body["response_format"]["json_schema"]["schema"]["properties"]
                        return {k: {"command": v["properties"]["command"]["const"], "because": "of the rule", "prints": unseen[v["properties"]["command"]["const"]]} for k, v in shape.items()}
                    if "Two readers of the TASK do not agree" in text:
                        return {"because": "of the rule", "prints": ["b", "c"]}
                    if "What must command 1 print by the TASK?" in text:
                        return {"because": "of the example", "prints": ["a"]}
                    if "What must command 2 print by the TASK?" in text:
                        decided.append("import sys" in text)
                        return {"because": "of the rule", "prints": last[(len(decided) - 1) % 2]}
                    if kind(body) == "plan":
                        return {"steps": [{"asked": "shows words", "file": "show.py", "do": "Show the words", "contains": ["print"]}]}
                    if kind(body) == "action" or wants_file(body):
                        return {**WRITE, "path": "show.py", "content": program}
                    return {"command": "none"}
                self.assertEqual(self.run_task(script, "--ctx", "16384", "--rework", "0", "--effort", "3", "--hours", "0.1", task=task, check=""), code, self.out)
                self.assertFalse(any(seen + decided))                                  # neither of the two has the program in sight
                self.assertEqual(len(seen), 0 if off == "unseen-program" or program == named and not off else 9)
                self.assertEqual(self.there("rule-1.sh"), [code == 4])
                if code == 4:
                    self.assertEqual((self.root / "rule-1.out").read_text(), "b\nc\n" if program == fussy else "a\nb\nc\n")

    @proves("P223")
    @aside_from("to-the-end", "beside-lists")
    def test_a_case_that_the_program_refuses_is_written_again(self):
        """Real: `add-book Dune Frank Herbert 1` without its quotes was refused without a word, and the mistake that the case was made for stayed unseen."""
        program = "import sys\nif len(sys.argv) != 3:\n    sys.exit(1)\nprint(sys.argv[1], sys.argv[2])\n"      # wrong: it should sort the two
        for off, code in (("", 4), ("silent-refusal", 0)):
            with self.subTest(off=off):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off and off + ",second-case"        # that one lets the model write again as well
                self.put("example.sh", "python3 show.py a b\n")
                self.put("example.out", "a b\n")
                asked = []

                def script(n, body):
                    text = body["messages"][-1]["content"]
                    if "It may still break this rule of the task:\n" in text:
                        asked.append("You wrote this case before" in text)
                        call = "python3 show.py 'c d' b" if asked[-1] else "python3 show.py c d b"
                        return {"case": "not in order", "commands": [call], "must_print": ["b c d"]}
                    if "What does each command print?" in text:
                        shape = body["response_format"]["json_schema"]["schema"]["properties"]
                        return {k: {"command": v["properties"]["command"]["const"], "because": "of the rule", "prints": []} for k, v in shape.items()}
                    if "What must command 1 print by the TASK?" in text:
                        return {"because": "of the rule", "prints": ["b c d"] if "'c d'" in text else []}
                    if kind(body) == "plan":
                        return {"steps": [{"asked": "shows words", "file": "show.py", "do": "Show the words", "contains": ["print"]}]}
                    if kind(body) == "action" or wants_file(body):
                        return {**WRITE, "path": "show.py", "content": program}
                    return {"command": "none"}
                task = "`python3 show.py ONE TWO` shows two values. example.out is what is printed for `bash example.sh`.\n\n- The two are sorted.\n- They stand on one line.\n- A space is between them."
                self.assertEqual(self.run_task(script, "--ctx", "16384", "--rework", "0", "--effort", "3", "--hours", "0.1", task=task, check=""), code, self.out)
                self.assertEqual(len(self.journal("case_refused")), 0 if off else 3)     # once for each rule
                self.assertEqual(asked, [False] * 3 if off else [False, True] * 3)

    @proves("P224")
    @aside_from("to-the-end", "beside-lists")
    def test_every_rule_has_its_case_before_one_that_looks_right_is_judged(self):
        """Real: the time was over after 9 of 12 rules, and the program broke the tenth."""
        for off, order in (("", ["case"] * 6 + ["judge"] * 9), ("second-case", ["case"] * 3 + ["judge"] * 9), ("suspects-first,second-case", (["case"] + ["judge"] * 3) * 3)):
            with self.subTest(off=off):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                self.put("example.sh", "python3 show.py a b\n")
                self.put("example.out", "a b\n")
                seen = []

                def script(n, body):
                    text = body["messages"][-1]["content"]
                    if "It may still break this rule of the task:\n" in text:
                        seen.append("case")
                        return {"case": "two others", "commands": ["python3 show.py c d"], "must_print": ["c d"]}
                    if "What does each command print?" in text:
                        seen.append("judge")
                        return {"1": {"command": "python3 show.py c d", "because": "of the rule", "prints": ["c d"]}}
                    if kind(body) == "plan":
                        return {"steps": [{"asked": "shows words", "file": "show.py", "do": "Show the words", "contains": ["print"]}]}
                    if kind(body) == "action" or wants_file(body):
                        return {**WRITE, "path": "show.py", "content": "import sys\nprint(*sys.argv[1:])\n"}
                    return {"command": "none"}
                task = "`python3 show.py ONE TWO` shows two values. example.out is what is printed for `bash example.sh`.\n\n- The first comes first.\n- They stand on one line.\n- A space is between them."
                self.assertEqual(self.run_task(script, "--ctx", "16384", "--rework", "0", "--hours", "0.1", task=task, check=""), 0, self.out)
                self.assertEqual(seen, order)
                self.assertEqual((len(self.journal("rule_tried")), self.journal("rules_tried")[0]["tried"]), (3, 3))

    @proves("P226")
    def test_the_report_names_what_no_check_made_the_program_say(self):
        """Real: four false SUCCESS for one project, each over a message that no example shows."""
        for off in ("", "unrun-lines"):
            with self.subTest(off=off):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                self.put("try.sh", "python3 show.py a\n")
                self.put("try.out", "a\n")

                def script(n, body):
                    if kind(body) == "plan":
                        return {"steps": [{"asked": "shows a word", "file": "show.py", "do": "Show the word", "contains": ["print"]}]}
                    if kind(body) == "action" or wants_file(body):
                        return {**WRITE, "path": "show.py", "content": "import sys\nif len(sys.argv) < 2:\n    sys.exit('error: no word')\nprint(sys.argv[1])\n"}
                    return {"command": "none"}
                task = "`python3 show.py WORD` shows the word. try.out is what is printed for `bash try.sh`."
                self.assertEqual(self.run_task(script, "--rework", "0", "--hours", "0.1", task=task, check=""), 0, self.out)
                said = "NOT TESTED, no check makes the program say this: show.py line 3: sys.exit('error: no word')"
                self.assertEqual("SUCCESS: every check passes. 1 message of the program never came up in a check, see below.\n" in self.out, not off, self.out)
                self.assertEqual((said in self.out, [e["places"] for e in self.journal("unrun")]), (False, []) if off else (True, [1]), self.out)

    @proves("P227")
    def test_a_message_that_no_check_has_seen_is_tried_and_repaired(self):
        """Real: `return` by somebody who is no member said "no member", and the task says "not lent"."""
        rule = "When nothing is lent it prints error: not lent."
        bad = "import sys\nif sys.argv[1] != 'a b':\n    sys.exit('error: no member')\nprint('fine')\n"
        # what the model says: the words of the task, the value that it tries, what must come out (twice); then: the exit code, was it tried, is it repaired
        for name, words, value, prints, code, tried, repaired in (
                ("broken", rule, "c d", ["error: not lent"] * 2, 0, True, True), ("no such words", "It prints how to use it.", "c d", ["error: not lent"] * 2, 0, False, False),
                ("line not reached", rule, "a b", ["error: not lent"] * 2, 0, False, False), ("in doubt", rule, "c d", ["error: not lent", "fine"], 0, True, False),
                ("right", rule, "c d", ["error: no member"] * 2, 0, True, False), ("off", rule, "c d", ["error: not lent"] * 2, 0, False, False)):
            with self.subTest(name):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = "unrun-cases" if name == "off" else ""
                self.put("try.sh", "python3 back.py 'a b'\n")
                self.put("try.out", "fine\n")
                judged = []

                def script(n, body):
                    text = body["messages"][-1]["content"]
                    if "No check has ever run the line of back.py marked with >>" in text:
                        self.assertIn(">>     sys.exit('error: no member')", text)
                        return {"words": words, "files": [], "commands": [["python3", "back.py", value]]}
                    if "One program printed this for it, and it may be right or wrong:\nerror: no member\n" in text:
                        self.assertNotIn("import sys", text)       # it does not see the program
                        judged.append(1)
                        return {"because": "of the rule", "prints": [prints[len(judged) - 1]]}
                    if kind(body) == "plan":
                        return {"steps": [{"asked": "gives back", "file": "back.py", "do": "Give it back", "contains": ["print"]}]}
                    if kind(body) == "action" or wants_file(body):
                        return {**WRITE, "path": "back.py", "content": bad.replace("no member", "not lent") if judged else bad}
                    return {"command": "none"}
                task = f"`python3 back.py NAME` gives a book back. {rule} try.out is what is printed for `bash try.sh`."
                self.assertEqual(self.run_task(script, "--ctx", "16384", "--rework", "0", "--hours", "0.1", task=task, check=""), code, self.out)
                self.assertEqual((bool(judged), "not lent" in self.text("back.py")), (tried, repaired), self.out)
                self.assertEqual("NOT TESTED, no check makes the program say this" in self.out, not repaired, self.out)

    @proves("P1064")
    def test_a_message_that_the_model_quotes_with_the_number_in_it_is_tried(self):
        """Real: the task says `cannot read line N`, the model copied "cannot read line 2" from its case, and the journal said that the task does not speak of it."""
        bad = ("import sys\nfor n, l in enumerate(open(sys.argv[1])):\n    if not l.strip().isdigit():\n        print(f'cannot read line {n}')\n        sys.exit(1)\n"
               "print(sum(int(l) for l in open(sys.argv[1])))\n")
        for name, words, tried in (("filled in", "cannot read line 2", True), ("a whole sentence", "only `cannot read line 2` is printed", True), ("as it stands", "cannot read line N", True),
                                   ("other words", "cannot open line 2", False), ("off", "cannot read line 2", False)):
            with self.subTest(name):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = "filled-in" if name == "off" else ""
                self.put("in.txt", "4\n9\n")
                self.put("in.out", "13\n")
                judged = []

                def script(n, body):
                    text = body["messages"][-1]["content"]
                    if "No check has ever run the line of sum.py marked with >>" in text:
                        return {"words": words, "files": [{"name": "bad.txt", "content": "4\nx\n"}], "commands": [["python3", "sum.py", "bad.txt"]]}
                    if "One program printed this for it, and it may be right or wrong:\ncannot read line 1\n" in text:
                        judged.append(1)
                        return {"because": "of the rule", "prints": ["cannot read line 2"]}
                    if kind(body) == "plan":
                        return {"steps": [{"asked": "adds", "file": "sum.py", "do": "Add the numbers", "contains": ["print"]}]}
                    if kind(body) == "action" or wants_file(body):
                        return {**WRITE, "path": "sum.py", "content": bad.replace("{n}", "{n + 1}") if judged else bad}
                    return {"command": "none"}
                task = ("`python3 sum.py FILE` adds the numbers in FILE. When a line is no number, only `cannot read line N` is printed, with the number of the line. "
                        "in.out is what is printed for `python3 sum.py in.txt`.")
                self.assertEqual(self.run_task(script, "--ctx", "16384", "--rework", "0", "--hours", "0.1", task=task, check=""), 0, self.out)
                self.assertEqual((bool(judged), "{n + 1}" in self.text("sum.py")), (tried, tried), self.out)

    @proves("P1122")
    def test_a_message_that_is_handed_back_and_that_no_check_has_seen_is_named_and_tried(self):
        """Real: SUCCESS, while `return` by somebody who is no member said "no member": a `return` of the rules, that the program prints elsewhere."""
        rule = "When nothing is lent it prints error: not lent."
        bad = "import sys\ndef give(name):\n    if name != 'a b':\n        return 'error: no member'\n    return 'fine'\nprint(give(sys.argv[1]))\n"
        for off in ("", "returned-messages"):
            with self.subTest(off=off):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                self.put("try.sh", "python3 back.py 'a b'\n")
                self.put("try.out", "fine\n")
                judged = []

                def script(n, body):
                    text = body["messages"][-1]["content"]
                    if "No check has ever run the line of back.py marked with >>" in text:
                        self.assertIn(">>         return 'error: no member'", text)
                        return {"words": rule, "files": [], "commands": [["python3", "back.py", "c d"]]}
                    if "One program printed this for it, and it may be right or wrong:\nerror: no member\n" in text:
                        judged.append(1)
                        return {"because": "of the rule", "prints": ["error: not lent"]}
                    if kind(body) == "plan":
                        return {"steps": [{"asked": "gives back", "file": "back.py", "do": "Give it back", "contains": ["print"]}]}
                    if kind(body) == "action" or wants_file(body):
                        return {**WRITE, "path": "back.py", "content": bad.replace("no member", "not lent") if judged else bad}
                    return {"command": "none"}
                task = f"`python3 back.py NAME` gives a book back. {rule} Of a stranger: error: no member. try.out is what is printed for `bash try.sh`."
                self.assertEqual(self.run_task(script, "--ctx", "16384", "--rework", "0", "--hours", "0.1", task=task, check=""), 0, self.out)
                self.assertEqual((bool(judged), "not lent" in self.text("back.py")), (not off, not off), self.out)
                self.assertNotIn("NOT TESTED, no check makes the program say this", self.out)

    @proves("P228", "P229", "P330")
    def test_a_task_without_a_list_has_its_sentences_tried(self):
        """Real: both false SUCCESS of 50 small apps broke a sentence that the example does not reach, and nothing was tried."""
        for off, repaired in (("", True), ("prose-rules", False), ("plain-cases", True), ("nothing", False)):
            with self.subTest(off=off):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off.replace("nothing", "")
                self.put("try.sh", "python3 swap.py in.txt\n")
                self.put("in.txt", "one\ntwo\n")
                self.put("try.out", "1\ntwo\n")
                rules, forms = [], set()

                def script(n, body):
                    text = body["messages"][-1]["content"]
                    if "It may still break this rule of the task:\n" in text:
                        rules.append(text.split("It may still break this rule of the task:\n")[1].split("\n")[0])
                        forms.add("files" in body["response_format"]["json_schema"]["schema"]["properties"])
                        if off == "nothing":           # a case of which nothing must be printed: it does not stand
                            return {"case": "an empty file", "files": [{"name": "new/new.txt", "content": "one"}], "commands": [["python3", "swap.py", "new/new.txt"]], "must_print": []}
                        return {"case": "a part of a line", "files": [{"name": "new/new.txt", "content": "one\nno one"}], "commands": [["python3", "swap.py", "new/new.txt"]], "must_print": ["1", "no one"]}
                    if "must print, exactly, and an empty list" in text:
                        return {"because": "only a whole line", "prints": ["1", "no one"]}
                    if kind(body) == "plan":
                        return {"steps": [{"asked": "swaps", "file": "swap.py", "do": "Swap them", "contains": ["print"]}]}
                    if kind(body) == "action" or wants_file(body):
                        how = "for l in open(sys.argv[1]): print('1' if l == 'one\\n' else l, end='\\n' if l == 'one\\n' else '')" if rules else "print(open(sys.argv[1]).read().replace('one', '1'), end='')"
                        return {**WRITE, "path": "swap.py", "content": f"import sys\n{how}\n"}
                    return {"command": "none"}
                task = "`python3 swap.py FILE` prints FILE with some lines changed. Each line that is exactly one becomes 1. try.out is what is printed for `bash try.sh`."
                self.assertEqual(self.run_task(script, "--ctx", "16384", "--rework", "0", "--hours", "0.1", task=task, check=""), 0, self.out)
                self.assertEqual(list(dict.fromkeys(rules))[:2], [] if off == "prose-rules" else ["`python3 swap.py FILE` prints FILE with some lines changed.", "Each line that is exactly one becomes 1."])
                self.assertEqual(forms, set() if off == "prose-rules" else {off != "plain-cases"})
                self.assertFalse((self.root / "new").exists())           # what a case brings is only in the copy
                self.assertEqual([e["stands"] for e in self.journal("rule_tried")] == [False, False], off == "nothing", self.journal("rule_tried"))
                self.assertEqual("replace" not in self.text("swap.py"), repaired, self.out)
                self.assertEqual("none was found broken" in self.out, False, self.out)      # nobody looked, or one was
                self.assertEqual("NOT TRIED: no case could be run for 2 of the 2 rules in the task: `python3 swap.py FILE` prints FILE with some lines changed.; Each line that is exactly one becomes 1." in self.out,
                                 off == "nothing", self.out)

    @proves("P200")
    def test_data_that_nobody_asked_for_is_no_step(self):
        """Real: a step "Write library.db" made a run unproven whose program was right."""
        self.put("try.sh", "python3 count.py new.db\n")
        self.put("try.out", "3\n")

        def script(n, body):
            if kind(body) == "plan":
                return {"steps": [{"asked": "counter", "file": "count.py", "do": "Count and keep the number", "contains": ["print"]},
                                  {"asked": "database", "file": "count.db", "do": "Create the database with its table", "contains": ["table"]}]}
            return {**WRITE, "path": "count.py", "content": "print(3)\n"} if kind(body) == "action" or wants_file(body) else {"command": "none"}
        code = self.run_task(script, "--rework", "0", task="`python3 count.py FILE` keeps a number in the database FILE.\n\ntry.out is what is printed for `bash try.sh`.", check="")
        self.assertEqual((code, len(self.state()["steps"]), self.journal("not_asked")[0]["name"]), (0, 1, "count.db"), self.out)

    @proves("P195")
    def test_the_parts_of_a_program_come_first(self):
        """Real: mini.py was planned before its lexer, and nothing could pass its check. Here the lexer has a mistake that only the program shows."""
        goal = "Build a counter. `python3 count.py FILE` prints how many words FILE has. Give reading a file of its own. loud.in is an example, and loud.out is what is printed for it."
        files = {"words.py": "# words(text): the list of its words\ndef words(text):\n    return text.split(',')\n",
                 "count.py": "import sys\nfrom words import words\nprint(len(words(open(sys.argv[1]).read())))\n"}
        written = []

        def script(n, body):
            text = json.dumps(body)
            if kind(body) == "plan":
                return {"steps": [{"asked": "counter", "file": "count.py", "do": "Print how many words there are", "contains": ["print"]},
                                  {"asked": "reading", "file": "words.py", "do": "Cut the text into its words", "contains": ["def"]}]}
            if "belong together" in head(body):
                return {"command": "python3 count.py loud.in"}
            name = "count.py" if "(NOW) Write count.py" in text else "words.py"
            if name == "count.py" and "count.py" in written:  # the check has shown the mistake: it is in the part
                name, files["words.py"] = "words.py", files["words.py"].replace("','", "")
            if kind(body) == "action" or wants_file(body):
                written.append(name)
                seen.append(text)
                return {**WRITE, "path": name, "content": files[name]}
            return {"command": "none", "file": "none", "line": 1}
        seen = []
        self.put("loud.in", "red fox runs\n")
        self.put("loud.out", "3\n")
        code = self.run_task(script, "--rework", "0", task=goal, check="")
        first, second = self.state()["steps"][:2]
        self.assertEqual((written[0], first.get("part_of"), second.get("part_of")), ("words.py", "count.py", None))
        self.assertIn("py_compile words.py", first["check"])
        self.assertIn("cat loud.out", second["check"])
        self.assertIn("(comes later) Write count.py", seen[0])
        self.assertEqual(code, 0, self.out)
        self.assertIn("SUCCESS", self.out)

    @proves("P193")
    def test_one_neither_does_not_throw_the_example_away(self):
        """Real: a right program was worked on, because the check that took the place of the example looked for 'Hello, world!'."""
        goal = "Write shout.py: `python3 shout.py FILE` prints FILE in capitals. loud.in is an example, and loud.out is what is printed for it."
        right = "python3 shout.py loud.in prints what is in loud.out"

        def script(n, body):
            if kind(body) == "plan":
                return {"steps": [{"asked": "program", "file": "shout.py", "do": "Print it in capitals", "contains": ["upper"]}]}
            if "Which of these is right" in head(body):
                asked.append(n)
                return {"right": right}
            if "belong together" in head(body):
                return {"command": "neither"}
            if kind(body) == "action" or wants_file(body):
                return {**WRITE, "path": "shout.py", "content": "import sys\nprint(open(sys.argv[1]).read().upper(), end='')\n"}
            return {"command": "python3 shout.py loud.in | grep -q HELLO", "file": "none"}
        for without, questions in (("", 2), ("neither-again", 0)):
            with self.subTest(without=without):
                asked = []
                self.put("loud.in", "pear\n")
                self.put("loud.out", "PEAR\n")
                self.env["UNTILDONE_WITHOUT"] = without
                code = self.run_task(script, "--rework", "0", task=goal, check="")
                self.assertEqual(len(asked), questions)
                self.assertEqual("cat loud.out" in self.state()["steps"][0]["check"], not without, self.out)
                if not without:
                    self.assertEqual(code, 0, self.out)
                self.again()
                (self.root / "shout.py").unlink(missing_ok=True)

    @proves("P187")
    def test_an_example_alone_is_no_work(self):
        """Real: a 40B model planned "Write site.txt" for the example of the user, worked on it for 32 turns, and a right program was FAILED."""
        goal = "Write page.py: `python3 page.py FILE` prints the name in FILE. site.txt is an example."

        def script(n, body):
            if kind(body) == "plan":
                return {"steps": [{"asked": "example", "file": "site.txt", "do": "site.txt is an example.", "contains": ["name"]},
                                  {"asked": "program", "file": "page.py", "do": "Print the name", "contains": ["name"]}]}
            if kind(body) == "action" or wants_file(body):
                return {**WRITE, "path": "page.py", "content": "print('name: A')\n"}
            return {"command": "python3 page.py site.txt | grep -q A", "file": "neither"}
        for without, ends in (("", [(1, ["site.txt"], 0)]), ("given-example", [])):
            with self.subTest(without=without):
                self.put("site.txt", "name: A\n")
                self.env["UNTILDONE_WITHOUT"] = without
                self.run_task(script, "--rework", "0", task=goal, check="")
                self.assertEqual([(e["step"], e["files"], e["held_by"]) for e in self.journal("no_work")], ends, self.out)
                self.assertEqual("nothing to do: site.txt is an example that you gave" in self.out, not without, self.out)
                self.assertEqual(self.text("site.txt"), "name: A\n")
                self.again()
                (self.root / "page.py").unlink(missing_ok=True)

    @proves("P188")
    def test_a_program_for_a_url_is_checked_with_a_url(self):
        """Real: the task said `weather.blood -- URL`, and the check gave the program the name of a file."""
        self.put("a.json", "sun\n")
        self.put("a.txt", "sun\n")
        goal = "Write w.py: `python3 w.py URL` prints what comes from URL. a.json is an example of what comes, and a.txt is what is printed for it."
        program = "import sys, urllib.request\nprint(urllib.request.urlopen(sys.argv[1]).read().decode().strip())\n"
        given = 'python3 w.py "file://$PWD/a.json"'

        def script(n, body):
            if kind(body) == "plan":
                return {"steps": [{"asked": "program", "file": "w.py", "do": "Print what comes from URL", "contains": ["url"]}]}
            if "belong together" in head(body):
                return {"command": given}
            if "Which of these two files" in head(body):
                return {"file": "a.json"}
            return {**WRITE, "path": "w.py", "content": program} if kind(body) == "action" or wants_file(body) else {"command": ""}
        self.assertEqual(self.run_task(script, task=goal, check=""), 0, self.out)
        self.assertIn(given, self.state()["steps"][0]["check"])

    @proves("P129", "P122")
    def test_what_a_step_is_checked_against_is_no_work_for_another(self):
        """Real: an 8B model planned "Write data/orders.csv: Create a sample CSV file" for the example of the user, and spoiled it."""
        files = {"data/orders.csv": "id\n1\n", "data/orders.json": '[{"id": "1"}]\n'}
        for name, content in files.items():
            self.put(name, content)
        goal = "Write conv.py: `python3 conv.py FILE` prints a CSV file as JSON. data/orders.csv and data/orders.json show what goes in and what comes out."
        asked = []

        def script(n, body):
            asked.append(head(body))
            if kind(body) == "plan":
                return {"steps": [{"asked": "example", "file": name, "do": "Create a sample file", "contains": ["id"]} for name in files] +
                                 [{"asked": "program", "file": "conv.py", "do": "Print the rows as JSON", "contains": ["json"]}]}
            if "belong together" in head(body):
                return {"command": "python3 conv.py data/orders.csv"}
            if "Which of these two files" in head(body):
                return {"file": "data/orders.csv"}
            return {**WRITE, "path": "conv.py", "content": "import csv, json, sys\nprint(json.dumps(list(csv.DictReader(open(sys.argv[1])))))\n"} if kind(body) == "action" or wants_file(body) else {"file": "a", "check": "false"}
        code, out = self.model(script) and self.cli("draft", goal, "--out", "-", "--url", self.models[-1].url)
        self.assertEqual((code, out.count("- [ ] "), out.count("left out: Write data/orders.")), (0, 1, 2), out)
        self.assertIn("nothing to do: data/orders.csv is what step 1 is checked against", out)
        self.assertEqual(len(asked), 4, asked)
        self.assertEqual(self.run_task(script, task=goal, check=""), 0, self.out)
        self.assertEqual(len(asked), 9, asked)                                                       # two plans, two for the check, one turn
        self.assertEqual({name: self.text(name) for name in files}, files)
        self.assertEqual([(e["step"], e["files"], e["held_by"]) for e in self.journal("no_work")], [(2, ["data/orders.csv"], 1), (3, ["data/orders.json"], 1)])
        self.assertRegex(self.out, r"\[-\] 3\. .*\(nothing to do: data/orders\.json is what step 1 is checked against\)")
        shown = json.loads(self.cli("status", "--json")[1])["steps"]
        self.assertEqual([(s["status"], s["no_work"]) for s in shown], [("done", "")] + [("done", f"{name} is what step 1 is checked against") for name in files])

    @proves("P1142")
    def test_a_text_in_the_folder_that_goes_in_is_no_work(self):
        """Real: "Write source/posts/bread.md" wrote another post into the person's example. Two steps changed it to and fro for two hours: FAILED."""
        files = {"source/a.md": "one\n", "source/b.md": "two\n", "expected/a.html": "<p>one</p>\n", "expected/b.html": "<p>two</p>\n"}
        goal = ("`python3 site.py SOURCE TARGET` reads the texts in the folder SOURCE and writes a page for each into the folder TARGET, which it makes when it is not there.\n\n"
                "The folder source is an example, and the folder expected has the pages that `python3 site.py source out` writes into the folder out for it.")
        program = ("import pathlib, sys\nsource, target = map(pathlib.Path, sys.argv[1:])\ntarget.mkdir(exist_ok=True)\n"
                   "for post in source.glob('*.md'):\n    (target / (post.stem + '.html')).write_text('<p>' + post.read_text().strip() + '</p>\\n')\n")

        def script(n, body):
            text = body["messages"][-1]["content"]
            if kind(body) == "plan":
                return {"steps": [{"asked": "program", "file": "site.py", "do": "Write the pages", "contains": ["site"]}, {"asked": "post", "file": "source/a.md", "do": "Keep or create the post", "contains": ["new"]}]}
            if kind(body) == "action" or wants_file(body):
                post = "a.md" in text and (self.root / "site.py").exists()
                return {**WRITE, "path": "source/a.md" if post else "site.py", "content": "new\n" if post else program}
            return {"command": "grep -q new source/a.md", "check": "grep -q new source/a.md", "file": "neither"}
        for off in "", "folder-input":
            with self.subTest(off=off):
                for name, content in files.items():
                    self.put(name, content)
                self.env["UNTILDONE_WITHOUT"] = off
                code = self.run_task(script, "--rework", "0", "--effort", "3", task=goal, check="")
                self.assertEqual([e["files"] for e in self.journal("no_work")], [] if off else [["source/a.md"]], self.out)
                if not off:
                    self.assertEqual({name: self.text(name) for name in files}, files)
                    self.assertIn(code, (0, 4), self.out)          # what the stand-in says about the rules of the task is no matter here
                    self.assertIn("nothing to do: source/a.md is what step 1 is checked against", self.out)
                self.again()
                (self.root / "site.py").unlink(missing_ok=True)

    @proves("P127")
    def test_two_answers_that_do_not_agree_are_no_example(self):
        """Which file goes in decides a check that is never given up: the model is asked twice, in other words, and must say the same."""
        self.put("data/orders.csv", "id\n1\n")
        self.put("data/orders.json", '[{"id": "1"}]\n')

        def script(n, body):
            if kind(body) == "plan":
                return {"steps": [{"asked": "program", "file": "conv.py", "do": "Print the rows as JSON", "contains": ["json"]}]}
            if "belong together" in head(body):
                return {"command": "python3 conv.py data/orders.csv"}
            if "Which of these two files" in head(body):
                return {"file": "data/orders.json"}
            return {**WRITE, "path": "conv.py", "content": "print('id')\n"} if kind(body) == "action" else {"file": "conv.py", "check": "python3 conv.py | grep -q id"}
        self.assertEqual(self.run_task(script, task="Write conv.py: `python3 conv.py FILE` prints a CSV file as JSON. data/orders.csv and data/orders.json show what goes in and what comes out.", check=""), 4, self.out)
        self.assertEqual(self.state()["steps"][0]["check"], "python3 conv.py | grep -q id")

    @proves("P51")
    def test_a_file_of_the_user_that_the_task_changes_keeps_its_step(self):
        """index.html and index.css have one name and are no example: the task says to change them."""
        self.put("index.html", "<p>old</p>\n")
        self.put("index.css", "p { color: red }\n")

        def script(n, body):
            if kind(body) == "answer":
                return {"answer": "change"}
            if kind(body) == "plan":
                return {"steps": [{"asked": "page", "file": "index.html", "do": "Say new in the page", "contains": ["new"]},
                                  {"asked": "style", "file": "index.css", "do": "Make the text blue", "contains": ["blue"]},
                                  {"asked": "notes", "file": "NOTES.md", "do": "Say what changed in it", "contains": ["blue"]}]}
            if kind(body) == "command":                                                            # for a change in a file that is there
                name = "index.html" if "STEP\nWrite index.html" in head(body) else "index.css"
                return {"file": name, "check": f"grep -q blue {name}"}
            return {**WRITE, "path": next(name for name in ["NOTES.md", "index.html", "index.css"] if f"Write {name}" in head(body).split("YOUR STEP NOW")[-1]), "content": "new blue\n"} if kind(body) == "action" else "no idea"
        self.assertEqual(self.run_task(script, task="Fix index.html and index.css: the page must say new, in blue. Write NOTES.md.", check=""), 4, self.out)
        self.assertEqual([s["text"].split(":")[0] for s in self.state()["steps"]], ["Write index.html", "Write index.css", "Write NOTES.md."])
        self.assertEqual(self.journal("input_file") + self.journal("not_a_file"), [])

    @proves("P127")
    def test_the_examples_stay_the_check_when_the_program_stays_wrong(self):
        """A check that the model made up is given up after a third of the tries, because it may be impossible. The examples of the user are not."""
        self.put("samples/a.in", "red\n")
        self.put("samples/a.txt", "RED\n")

        def script(n, body):
            if kind(body) == "plan":
                return {"steps": [{"asked": "program", "file": "up.py", "do": "Print in capitals", "contains": ["upper"]}]}
            if "belong together" in head(body):
                return {"command": "python3 up.py samples/a.in"}
            return {**WRITE, "path": "up.py", "content": f"print({n})\n"}
        self.assertEqual(self.run_task(script, "--effort", "9", "--turns", "2", task="Write up.py: `python3 up.py FILE` prints the file in capitals. There are examples in samples.", check=""), 5, self.out)
        step, = self.state()["steps"]
        self.assertEqual((step["check"], step["status"]), (SAME % ("python3 up.py samples/a.in", "samples/a.txt"), "settled"))

    @proves("P127")
    def test_files_with_the_same_name_that_are_no_example(self):
        self.put("data/a.csv", "1\n")
        self.put("data/a.txt", "what the columns mean\n")

        def script(n, body):
            if kind(body) == "plan":
                return {"steps": [{"asked": "program", "file": "sum.py", "do": "Print the sum", "contains": ["sum"]}]}
            if "belong together" in head(body):
                return {"command": "neither"}
            return {**WRITE, "path": "sum.py", "content": "print(1)\n"} if kind(body) == "action" else {"file": "sum.py", "check": "python3 sum.py | grep -qx 1"}
        self.assertEqual(self.run_task(script, task="Write sum.py that prints the sum of data/a.csv", check=""), 4, self.out)  # only the model tested it: P711
        self.assertEqual(self.state()["steps"][0]["check"], "python3 sum.py | grep -qx 1")

    @proves("P51")
    def test_without_a_plan_the_goal_is_the_step(self):
        self.assertEqual(self.run_task(lambda n, body: WRITE if kind(body) == "action" else "no idea", task="Make out.txt", check=""), 4, self.out)
        self.assertEqual(([s["text"] for s in self.state()["steps"]], self.journal("plan")[0]["fallback"]), (["Make out.txt"], True))

    @proves("P52")
    def test_a_proposed_check_must_run_and_fail_and_leave_the_files_alone(self):
        bad = {1: ["true", "echo x > a.txt; false", "nosuchcommand x", "sleep 60"], 2: ["test ! -e a.txt", "grep -q done TASK.md", "grep -q ok bye.log"]}
        self.steps("Say hello somewhere\nSay bye somewhere")

        def script(n, body):
            if kind(body) == "command":
                return {"file": "x", "check": bad[1 if "STEP\nSay hello" in head(body) else 2].pop(0)}
            if kind(body) == "action":
                return {**WRITE, "path": "bye.log"} if step_of(body) == 2 else {"thought": "", "tool": "done"} if self.there("hello.log")[0] else {**WRITE, "path": "hello.log"}
            return "no idea"
        self.assertEqual(self.run_task(script, "--hours", "0.1", task="TASK.md"), 4, self.out)
        self.assertEqual([r["rejected"][:18] for r in self.journal("check_proposed")], ["it already passes,", "it changes files; ", "it cannot run: bas", "it did not end wit",
                                                                                         "it wants a.txt gon", "it looks at the as", ""])
        self.assertEqual([(s["check"], s["check_from"]) for s in self.state()["steps"]], [("", "none"), ("grep -q ok bye.log", "model")])
        self.assertEqual((self.text("a.txt") == "x\n", [r["files"] for r in self.journal("proposal_undone")]), (False, [["a.txt"]]))

    @proves("P52")
    def test_trying_a_check_leaves_the_project_as_it_was(self):
        """Real: `python3 logstats.py access.log > stats.txt && ...` left an empty stats.txt, which the model then took for its own work."""
        self.put("access.log", "200 /\n")
        self.steps("a | python3 logstats.py access.log > stats.txt && grep -q 200 stats.txt\nb | rm access.log; mkdir new; echo x > new/y; nosuchcommand x")
        self.assertEqual(self.cli("check")[0], 1)
        self.assertEqual(sorted(p.name for p in self.root.iterdir()), ["TASK.md", "a.txt", "access.log"])
        self.assertEqual(self.text("access.log"), "200 /\n")
        self.assertIn("That was undone; what they wrote is in ", self.out)

        def script(n, body):
            if kind(body) == "plan":
                return {"steps": [{"file": "out.txt", "do": "Write out.txt with ok"}]}
            return {"file": "a.txt", "check": "echo x > left.txt; echo y >> access.log; false" if n < 5 else "grep -q ok out.txt"}
        self.model(script)
        code, out = self.cli("draft", "Make a file", "--force", "--url", self.models[-1].url)
        self.assertEqual((code, self.there("left.txt", ".untildone"), self.text("access.log")), (0, [False, False], "200 /\n"), out)

    @proves("P52")
    def test_a_trial_that_is_stopped_leaves_the_project_as_it_was(self):
        self.steps("a | echo x > left.txt; rm a.txt; sleep 60")
        self.put("a.txt", "mine\n")
        proc = self.start("check")
        self.wait_for(lambda: self.there("left.txt", "a.txt") == [True, False])
        proc.send_signal(signal.SIGINT)
        self.assertEqual((proc.wait(5), self.there("left.txt")[0], self.text("a.txt")), (130, False, "mine\n"))

    @proves("P52")
    def test_a_check_of_its_own_cannot_ask_for_the_users_file_to_go(self):
        """Real: "count the words in story.txt" became `test ! -e story.txt`, and the 1.7B model deleted the story to pass it."""
        self.put("story.txt", "the cat\n")
        self.assertEqual(self.own_check("Write count.py that counts the words in story.txt", "test ! -e story.txt", lambda n: {**WRITE, "path": "count.py", "content": "print(2)\n"}), 4, self.out)   # nothing but "it can be read as a program" was left to look at
        self.assertEqual(self.there("story.txt", "count.py"), [True, True])
        self.assertIn("it wants story.txt gone, and the step does not ask for that", {r["rejected"] for r in self.journal("check_proposed")})

    @proves("P53")
    def test_what_the_step_deletes_must_be_gone(self):
        self.put("old.tmp", "x")
        self.assertEqual(self.own_check("Delete old.tmp", "true", lambda n: shell("rm old.tmp")), 0, self.out)  # it was to go, and the harness saw that it is gone: P1150
        self.assertEqual(self.there("old.tmp"), [False])

    @proves("P53")
    def test_where_a_file_moves_to_must_be_there(self):
        self.put("old/final.txt", "final\n")

        turns = iter(["rm old/final.txt", "mv old/final.txt final.txt", "rm -r old"])           # the first is undone: P98
        act = lambda n: shell(next(turns))
        self.assertEqual(self.own_check("Move old/final.txt to final.txt, then remove the folder old", "true", act), 4, self.out)
        self.assertEqual((self.text("final.txt"), self.there("old")), ("final\n", [False]))

    @proves("P53")
    def test_the_file_a_step_names_must_exist_whatever_its_own_check_says(self):
        self.put("in.txt", "a\n")
        act = lambda n: WRITE if self.there("two.py")[0] else {**WRITE, "path": "two.py", "content": "print('b')\n"}
        self.assertEqual(self.own_check("Write two.py and out.txt from in.txt", "python3 two.py | grep -q b", act), 4, self.out)  # only the model tested it: P711
        self.assertEqual(self.there("out.txt"), [True])

    @proves("P53")
    def test_a_new_folder_must_exist_with_something_in_it(self):
        self.put("a.md", "a\n")
        commands = iter(["echo x > backup", "rm backup; mkdir backup", "cp a.md backup/"])          # real: a file with the name of the folder
        self.assertEqual(self.own_check("Copy the .md files to a new folder backup", "true", lambda n: shell(next(commands))), 4, self.out)
        self.assertEqual(self.there("backup/a.md"), [True])

    @proves("P54")
    def test_an_impossible_check_of_its_own_gives_way_to_the_file(self):
        """Real: `grep 'x minus 32'` on a function that says x - 32 cost thirty tries."""
        self.assertEqual(self.own_check("Write out.py that says ok", "python3 out.py | grep -q never", lambda n: {**WRITE, "path": "out.py", "content": "print('ok')\n"}), 5, self.out)
        step = self.state()["steps"][0]
        self.assertLess(step["turns"], 20)
        self.assertEqual((step["status"], step["check_from"], "never" in step["check"]), ("settled", "model", True))            # the file is there: that does not make it right
        self.assertIn("  [~] 1. Write out.py that says ok", self.out)
        self.assertIn("DROPPED CHECK: ", self.out)
        self.assertIn("thought up this check", self.out)

    @proves("P179")
    def test_a_step_given_up_for_its_check_gets_another_one(self):
        """Real: a line that no right program prints was wanted, and the step was left after 165 seconds of an hour."""
        # The last: a check that passes before any work is refused in this round, else the easiest check would make it a success.
        for off, options, first, rounds, end in (("", (), "no", 1, 4), ("another-check", (), "no", 0, 5), ("", ("--rework", "0"), "no", 0, 5), ("", (), "ok", 1, 5)):
            with self.subTest(off=off, options=options, first=first):
                self.again()
                (self.root / "out.py").unlink(missing_ok=True)
                self.env["UNTILDONE_WITHOUT"] = off

                def script(n, body):
                    if kind(body) == "command":
                        return {"file": "out.py", "check": "python3 out.py | grep -q " + ("ok" if self.journal("once_more") else "never")}
                    program = f"print('{'ok' if self.journal('once_more') else first}')\n"
                    return {**WRITE, "path": "out.py", "content": program} if kind(body) == "action" else "```\n" + program + "```"
                code = self.run_task(script, "--hours", "0", *options, task="Write out.py that says ok", check="", limit=200)
                self.assertEqual(code, end, "\n".join(json.dumps({k: v for k, v in r.items() if k != "t"})[:260] for r in self.journal()))
                self.assertEqual([r["steps"] for r in self.journal("once_more")], [[1]] * rounds)
                self.assertIn("DROPPED CHECK: ", self.out)
                self.assertIn("never" if end == 5 else "ok", self.state()["steps"][0]["check"])

    @proves("P179")
    def test_the_dropped_check_is_not_taken_a_second_time(self):
        """Real: asked for another check, a 40B model proposed the one that had just been dropped, in two runs of two, and it was taken."""
        for same, end in ((1, 4), (99, 5)):
            with self.subTest(same=same):
                self.again()
                (self.root / "out.py").unlink(missing_ok=True)
                asked = []

                def script(n, body):
                    if kind(body) == "command":
                        if self.journal("once_more"):
                            asked.append(1)
                        return {"file": "out.py", "check": "python3 out.py | grep -q " + ("ok" if len(asked) > same else "never")}
                    program = f"print('{'ok' if len(asked) > same else 'no'}')\n"
                    return {**WRITE, "path": "out.py", "content": program} if kind(body) == "action" else "```\n" + program + "```"
                code = self.run_task(script, "--hours", "0", task="Write out.py that says ok", check="", limit=200)
                self.assertEqual(code, end, self.out)
                self.assertIn("it was dropped before", [r["rejected"] for r in self.journal("check_proposed")])
                self.assertEqual(sum("never" in r["check"] and not r["rejected"] for r in self.journal("check_proposed")), 1)


    @proves("P181")
    def test_the_tests_of_a_later_step_are_no_check_of_this_one(self):
        """Real: a right program was repaired for ten minutes, because its check ran the tests that the next step was to write."""
        for proposed, taken in (("python3 out.py | grep -q ok && python3 -m unittest", "python3 out.py | grep -q ok"),
                                ("{ python3 out.py && python3 -m unittest; } | grep -q ok", None)):
            with self.subTest(proposed=proposed):
                self.again()
                for name in ("out.py", "test_out.py"):
                    (self.root / name).unlink(missing_ok=True)

                def script(n, body):
                    if kind(body) == "command":
                        return {"file": "out.py", "check": proposed}
                    tests = "STEP\nWrite tests" in head(body) or self.there("out.py")[0]
                    path, text = ("test_out.py", "import unittest\nclass T(unittest.TestCase):\n    def test_a(self): self.assertTrue(True)\n") if tests else ("out.py", "print('ok')\n")
                    return {**WRITE, "path": path, "content": text} if kind(body) == "action" else "```\n" + text + "```"
                self.put("TASK.md", "# Two files\n\n## Steps\n- [ ] Write out.py that says ok\n- [ ] Write tests in test_out.py\n")
                code = self.run_task(script, task="TASK.md", check="", limit=100)
                self.assertIn(code, (0, 4), self.out)
                check = self.state()["steps"][0]["check"]
                self.assertNotIn("unittest", check)
                self.assertIn("test_out.py", self.state()["steps"][1]["check"])
                if taken:
                    self.assertIn(taken, check)
                else:
                    self.assertIn("a later step writes them", " ".join(r["rejected"] for r in self.journal("check_proposed")))


    @proves("P181")
    def test_a_file_of_a_later_step_is_no_check_of_this_one(self):
        """Real: in every run of one task the check of the program wanted the file that the next step was to save."""
        proposed = "python3 out.py | grep -q ok && test -s said.txt && grep -q ok said.txt"

        def script(n, body):
            if kind(body) == "command":
                return {"file": "out.py", "check": proposed}
            path, text = ("said.txt", "ok\n") if self.there("out.py")[0] else ("out.py", "print('ok')\n")
            return {**WRITE, "path": path, "content": text} if kind(body) == "action" else "```\n" + text + "```"
        self.put("TASK.md", "# Two files\n\n## Steps\n- [ ] Write out.py that says ok\n- [ ] Save what it prints in said.txt\n")
        code = self.run_task(script, task="TASK.md", check="", limit=100)
        self.assertIn(code, (0, 4), self.out)
        check = self.state()["steps"][0]["check"]
        self.assertIn("python3 out.py | grep -q ok", check)
        self.assertNotIn("said.txt", check)

    @proves("P183")
    def test_a_check_is_made_of_what_the_model_works_out(self):
        """Real: nine checks of nine wanted three files as equal of which one was not, and no right program could pass."""
        program = "import sys\nn = [int(x) for x in open(sys.argv[1])]\nprint('sum', sum(n))\nprint(max(n))\nprint(len(n))\n"
        run = "python3 add.py in.txt"
        for name, given, answers, made in (("both answers", "1\n5\n", [(run, "sum 6\n5"), (run, "sum 6\n5")], ["'sum 6'", "5"]),
                                           ("one line in both", "1\n5\n", [(run, "sum 6\n9"), (run, "sum 6\n8")], ["'sum 6'"]),
                                           ("no agreement", "1\n5\n", [(run, "sum 7"), (run, "sum 6")], None),
                                           ("only what is in the input", "1\n5\n", [(run, "5"), (run, "5")], None),
                                           ("more than a command", "1\n5\n", [(run + " | sort", "sum 6"), (run + " | sort", "sum 6")], None),
                                           ("a file longer than 300 characters", "1\n" * 200, [(run, "sum 200"), (run, "sum 200")], ["'sum 200'"]),
                                           ("a line that is part of one in the input", "20\n1\n", [(run, "2"), (run, "2")], ["2"]),
                                           ("a file that is not shown whole", "1\n" * 700, [(run, "sum 700"), (run, "sum 700")], None)):
            with self.subTest(name):
                self.again()
                (self.root / "add.py").unlink(missing_ok=True)
                self.put("in.txt", given)
                left = iter(answers)

                def script(n, body):
                    if kind(body) == "prints":
                        command, prints = next(left)
                        return {"file": "add.py", "command": command, "prints": prints}
                    if kind(body) == "command":
                        return {"file": "add.py", "check": run + " | grep -q sum"}
                    return {**WRITE, "path": "add.py", "content": program} if kind(body) == "action" else "```\n" + program + "```"
                self.assertEqual(self.run_task(script, task="Write add.py that prints the sum and the largest number of a file", check="", limit=100), 4, self.out)  # only the model tested it: P711
                check = self.state()["steps"][0]["check"]
                lines = re.findall(r"grep -qxF -- ('[^']*'|\S+)", check)
                self.assertEqual(lines, made or [], check)
                if not made:
                    self.assertIn(run + " | grep -q sum", check)


class Prepare(Case):
    @proves("P55")
    def test_a_draft_has_steps_and_only_usable_checks(self):
        def script(n, body):
            if kind(body) == "plan":
                return {"steps": [{"file": "out.txt", "do": "Write out.txt with ok"}, {"file": "b.sh", "do": "Write b.sh"}, {"file": "it.py", "do": "Say it's fine", "contains": ["it's", "def f',"]}]}
            if "STEP\nWrite b.sh" in head(body):
                return {"file": "b.sh", "check": "bash b.sh | grep -q 3"}
            return {"file": "a.txt", "check": ["test -s a.txt", "echo x > a.txt; false", "nosuchcommand out.txt", "grep -q ok out.txt"][min(n - 1, 3)]}
        self.model(script)
        code, out = self.cli("draft", "Make two files", "--url", self.models[-1].url)
        self.assertEqual(code, 0, out)
        self.assertEqual(self.text("TASK.md"), "# Make two files\n\n<!-- untildone draft: the model thought up these checks. Read them, and take this line out when they are right. -->\n\n## Steps\n- [ ] Write out.txt with ok\n  check: `test -s out.txt`\n- [ ] Write b.sh\n  check: `bash b.sh | grep -q 3`\n"
                         "- [ ] Write it.py: Say it's fine\n  check: `test -s it.py && python3 -m py_compile it.py`\n")    # words in a program prove nothing
        self.assertEqual(self.there(".untildone", "out.txt"), [False, False])
        self.assertEqual(self.cli("check")[0], 0, self.out)
        self.assertEqual(self.cli("draft", "again", "--url", self.models[-1].url)[0], 3)            # never over an existing file

    @proves("P55")
    def test_the_template_is_ready_to_run(self):
        self.assertEqual(self.cli("draft")[0], 0)
        code, out = self.cli("check")
        self.assertEqual((code, "2 steps, ready to run" in out), (0, True), out)

    @proves("P76")
    def test_a_draft_for_another_folder_leaves_this_one_alone(self):
        self.put("TASK.md", "mine\n")
        self.put("there/a.txt", "a\n")
        code, out = self.cli("draft", "--dir", "there")                                             # the one here is not "already there"
        self.assertEqual((code, self.text("TASK.md"), "## Steps" in self.text("there/TASK.md")), (0, "mine\n", True), out)
        self.put("there/TASK.md", "old\n")
        self.assertEqual(self.cli("draft", "--dir", "there")[0], 3, self.out)
        self.assertEqual((self.text("TASK.md"), self.text("there/TASK.md")), ("mine\n", "old\n"))
        self.assertEqual(self.cli("draft", "--dir", "there", "--force")[0], 0, self.out)
        self.assertEqual((self.text("TASK.md"), "## Steps" in self.text("there/TASK.md")), ("mine\n", True))

    @proves("P56")
    def test_check_finds_what_would_go_wrong_at_night(self):
        self.steps("a | test -s a.txt\nb | grep -q 'x out.txt\nc | grepp x\nd\ne | test -f e.txt")
        code, out = self.cli("check")
        self.assertEqual(code, 1, out)
        for words in ("already passes", "unexpected EOF", "command not found", "the model will propose one", "ok, but weak", "5 steps, 3 with a problem"):
            self.assertIn(words, out)
        self.assertEqual(self.cli("check", "NOTHERE.md")[0], 3)

    @proves("P57")
    def test_status_and_log(self):
        self.asks_first()
        for command in ("status", "log"):
            code, out = self.cli(command)
            self.assertEqual((code, "nothing has run here" in out), (1, True), out)
        self.assertEqual(self.run_task(lambda n, body: LOOK if n < 1 else WRITE), 0, self.out)
        report = self.out
        self.assertEqual(self.cli("status"), (0, report))
        self.assertEqual(self.cli("status", self.root, cwd=self.base), (0, report.replace('rework "..."', f'rework "..." --dir {self.root}')))
        self.assertEqual(len(self.cli("log")[1].splitlines()), len(self.journal()))
        self.assertRegex(self.cli("log", "--last", "1")[1], r"^\d\d-\d\d \d\d:\d\d:\d\d end status=done\n$")
        self.assertIn("--- REPLY", self.cli("log", "--full")[1])

    @proves("P61")
    def test_typing_mistakes_show_at_once(self):
        self.model(lambda n, body: WRITE)
        for words in (["run", "x", "--hour", "1", "--bogus"], ["queue", "run", "--sliec", "2"], ["queue", "add", "x", "--bogus"], ["bogus"], []):
            self.assertEqual(self.cli(*words)[0], 2, words)
        self.assertEqual((len(self.requests), self.there(".untildone")), (0, [False]))


    @proves("P70")
    def test_the_version(self):
        self.assertRegex(self.cli("--version")[1], r"^untildone \d+\.\d+\.\d+\n$")

    @proves("P71")
    @unittest.skipUnless(sys.platform == "darwin", "only on a Mac")
    def test_a_mac_is_kept_awake(self):
        fake = self.base / "bin/caffeinate"
        fake.parent.mkdir()
        fake.write_text(f"#!/bin/sh\necho \"$@\" > {self.base}/called\n")
        fake.chmod(0o755)
        self.env["PATH"] = f"{fake.parent}:{os.environ['PATH']}"
        self.assertEqual(self.run_task(lambda n, body: WRITE), 0, self.out)
        called, until = self.base / "called", time.monotonic() + 10
        while not (called.exists() and called.read_text()) and time.monotonic() < until:
            time.sleep(0.05)  # it is started beside the run, and a Mac looks at a new program first: a short run can be over before
        self.assertRegex(called.read_text(), r"^-i -s -w \d+\n$")


class Queue(Case):
    def add(self, *names, first=()):
        for name in names:
            self.put(f"{name}/TASK.md", f"{name}\n## Steps\n- write out.txt for {name}\n  check: `grep -q ok out.txt`\n")
            self.assertEqual(self.cli("queue", "add", f"{name}/TASK.md", *(["--first"] if name in first else []))[0], 0, self.out)

    def rows(self):
        return json.loads((self.base / "line/queue.json").read_text())

    @proves("P58")
    def test_in_order_and_an_urgent_one_first(self):
        seen = []

        def script(n, body):
            seen.append(re.search(r"for (\w+)", head(body)).group(1))
            return WRITE
        self.model(script)
        self.add("one", "two", "three", first=("three",))
        code, out = self.cli("queue", "run", *self.options())
        self.assertEqual((code, seen), (0, ["three", "one", "two"]), out)
        self.assertEqual([(r["id"], r["status"], r["result"]) for r in self.rows()], [(k, "finished", "done, every check passed") for k in (1, 2, 3)])
        self.assertIn("3/3 tasks finished", self.cli("queue")[1])

    @proves("P58")
    def test_a_task_without_an_answer_lets_the_others_go_first(self):
        self.asks_first()
        self.add("stuck", "easy")
        seen = []

        def script(n, body):
            easy = "for easy" in head(body)
            seen.append("easy" if easy else "stuck")
            time.sleep(0.05)
            return WRITE if easy or "easy" in seen else shell(f"echo {n}")
        self.model(script)
        code, out = self.cli("queue", "run", "--slice", "0.002", "--url", self.models[-1].url, "--quiet", "--strict")
        self.assertEqual(code, 0, out)
        self.assertEqual([a for a, b in zip(seen, [None, *seen]) if a != b], ["stuck", "easy", "stuck"])
        self.assertEqual([r["rounds"] for r in self.rows()], [1, 0])

    @proves("P58")
    def test_tasks_of_one_folder_never_overtake_each_other(self):
        self.model(lambda n, body: {**WRITE, "content": "second\n" if "TASK\nsay second" in head(body) else "first\n"})
        self.cli("queue", "add", "say first", "--check", "grep -q first out.txt")
        self.cli("queue", "add", "say second", "--check", "grep -q second out.txt", "--first")
        self.assertEqual(self.cli("queue", "run", *self.options())[0], 0, self.out)
        self.assertEqual(self.text("out.txt"), "second\n")

    @proves("P59")
    def test_adding_while_it_runs_and_continuing_after_a_stop(self):
        stopped = []
        self.model(lambda n, body: WRITE if stopped else ("hang",))                                 # the first task cannot be over before the stop
        self.add("one")
        proc = self.start("queue", "run", *self.options("--quiet", "--first-token-seconds", "120"))
        self.wait_for(lambda: self.requests)
        self.add("two")
        self.assertEqual(self.cli("queue", "run", *self.options())[0], 3, self.out)                 # there is only one runner
        proc.send_signal(signal.SIGINT)
        self.assertEqual(proc.wait(30), 130)
        self.assertEqual({r["status"] for r in self.rows()}, {"waiting"})
        stopped.append(True)
        code, out = self.cli("queue", "run", *self.options("--quiet"))
        self.assertEqual((code, "2/2 tasks finished" in out), (0, True), out)

    @proves("P59")
    def test_the_queue_can_be_stopped_from_elsewhere(self):
        self.assertEqual(self.cli("queue", "stop")[0], 0)                                           # nothing runs
        self.model(lambda n, body: ("hang",))
        self.add("one")
        proc = self.start("queue", "run", *self.options("--quiet", "--first-token-seconds", "60"))
        self.wait_for(lambda: self.requests)
        self.assertEqual(self.cli("queue", "stop")[0], 0)
        self.assertEqual(proc.wait(5), 130)
        self.assertEqual([r["status"] for r in self.rows()], ["waiting"])

    @proves("P59")
    def test_changes_of_the_queue_wait_for_its_lock(self):
        self.assertEqual(self.cli("queue", "add", "one")[0], 0)
        with open(self.base / "line/queue.lock", "w") as lock:
            fcntl.flock(lock, fcntl.LOCK_EX)
            proc = self.start("queue", "add", "two")
            time.sleep(1)
            self.assertEqual((proc.poll(), len(self.rows())), (None, 1))
        self.assertEqual((proc.wait(10), len(self.rows())), (0, 2))

    @proves("P59")
    def test_watching_waits_for_new_tasks(self):
        self.model(lambda n, body: WRITE)
        proc = self.start("queue", "run", "--watch", *self.options("--quiet"))
        time.sleep(1)
        self.add("late")
        self.wait_for(lambda: self.rows()[0]["status"] == "finished")
        self.assertIsNone(proc.poll())

    def order(self):
        """The line as `queue --json` shows it, and as the file has it: a move makes them the same."""
        return [r["id"] for r in json.loads(self.cli("queue", "--json")[1])]

    def move(self, *words, code=0):
        got, out = self.cli("queue", "move", *words)
        self.assertEqual(got, code, out)
        return out

    @proves("P130")
    def test_a_waiting_task_gets_another_place(self):
        self.add("one", "two", "three", "four", first=("four",))
        self.assertEqual(self.order(), [4, 1, 2, 3])                                                # the urgent one is shown where it runs
        for words, order, said in ((("3", "first"), [3, 4, 1, 2], "to the front; it is the next one"), (("3", "last"), [4, 1, 2, 3], "to the end; it is number 4 of the 4 that wait"),
                                   (("2", "up"), [4, 2, 1, 3], "up; it is number 2 of the 4"), (("4", "down"), [2, 4, 1, 3], "down; it is number 2 of the 4"),
                                   (("3", "before", "4"), [2, 3, 4, 1], "before task 4; it is number 2"), (("2", "after", "4"), [3, 4, 2, 1], "after task 4; it is number 3")):
            out = self.move(*words)
            self.assertEqual((self.order(), said in out, f"moved task {words[0]} (" in out), (order, True, True), (words, out))
        self.add("five", "six", first=("six",))
        self.assertEqual(self.order(), [6, 3, 4, 2, 1, 5])                                          # new ones come last, urgent ones first, as before
        before = self.rows()
        for words in ("6", "first"), ("6", "up"), ("5", "last"), ("5", "down"), ("4", "after", "3"), ("3", "before", "4"):
            self.assertIn("nothing was changed", self.move(*words))
        self.assertEqual(self.rows(), before)
        seen = []

        def script(n, body):
            seen.append(re.search(r"for (\w+)", head(body)).group(1))
            return WRITE
        self.model(script)
        self.assertEqual(self.cli("queue", "run", *self.options("--quiet"))[0], 0, self.out)
        self.assertEqual(seen, ["six", "three", "four", "two", "one", "five"])

    @proves("P130")
    def test_a_move_that_cannot_be_is_refused_with_the_reason(self):
        self.add("over", "begun", "other")
        self.cli("queue", "add", "more in the same folder", "--dir", "begun")
        path = self.base / "line/queue.json"
        rows = self.rows()
        rows[0].update(status="finished", result="done, every check passed")
        rows[1].update(begun=True)
        path.write_text(json.dumps(rows))
        before = path.read_text()
        for words, said in ((("9", "first"), "there is no task 9. The numbers are shown by: untildone queue"), (("2", "after", "9"), "there is no task 9"), (("1", "first"), "task 1 is over"),
                            (("2", "before", "1"), "task 1 is over, so there is no place"), (("2", "before", "2"), "cannot go before itself"),
                            (("4", "first"), "task 2 has begun there"), (("2", "last"), "task 2 has begun there")):
            self.assertIn(said, self.move(*words, code=2))
            self.assertEqual(path.read_text(), before, words)
        self.assertIn("nothing", self.move("2", "first"))
        self.move("4", "after", "2")
        self.assertEqual(self.order(), [1, 2, 4, 3])

    @proves("P131")
    def test_a_task_that_is_moved_to_the_front_while_another_one_runs_is_the_next(self):
        seen, go = [], threading.Event()

        def script(n, body):
            seen.append(re.search(r"for (\w+)", head(body)).group(1))
            if n == 0:
                go.wait(30)
            return WRITE
        self.model(script)
        self.add("one", "two", "three", "four")
        proc = self.start("queue", "run", *self.options("--quiet", "--first-token-seconds", "60", "--hours", "0.1"))
        self.wait_for(lambda: self.requests)
        self.assertIn("it runs after the task that runs now", self.move("4", "first"))
        self.assertIn("task 1 runs now and keeps its place", self.move("1", "last", code=2))
        self.assertIn("nothing goes before it", self.move("3", "before", "1", code=2))
        self.assertIn("nothing was changed", self.move("4", "after", "1"))
        go.set()
        self.assertEqual((proc.wait(60), seen), (0, ["one", "four", "two", "three"]))
        self.assertIn("task 4 is over", self.move("4", "first", code=2))

    @proves("P131")
    def test_the_new_order_survives_a_stop(self):
        seen, stopped = [], []

        def script(n, body):
            seen.append(re.search(r"for (\w+)", head(body)).group(1))
            return WRITE if stopped else ("hang",)
        self.model(script)
        self.add("one", "two", "three")
        options = self.options("--quiet", "--first-token-seconds", "60", "--hours", "0.1")
        proc = self.start("queue", "run", *options)
        self.wait_for(lambda: self.requests)
        self.move("3", "first")
        self.assertEqual((self.cli("queue", "stop")[0], proc.wait(10), self.order()), (0, 130, [1, 3, 2]))
        stopped.append(True)
        self.assertEqual(self.cli("queue", "run", *options)[0], 0, self.out)
        self.assertEqual([a for a, b in zip(seen, [None, *seen]) if a != b], ["one", "three", "two"])

    @proves("P131")
    def test_many_moves_at_once_and_killed_ones_lose_no_task(self):
        for n in range(1, 9):
            self.cli("queue", "add", f"goal {n}", "--dir", f"d{n}")
        moves = [self.start("queue", "move", str(n % 8 + 1), ("first", "last", "up", "down")[n % 4]) for n in range(24)]
        for n, proc in enumerate(moves):
            if n % 3 == 0:
                time.sleep(0.003 * n)
                proc.kill()
        self.assertEqual({proc.wait(30) for proc in moves} - {0, -signal.SIGKILL}, set())
        self.assertEqual(sorted((r["id"], r["task"], r["status"]) for r in self.rows()), [(n, f"goal {n}", "waiting") for n in range(1, 9)])
        self.assertEqual(self.order(), [r["id"] for r in self.rows()])

    def damage(self, how, quiet=2.5):
        """The file changes while the first of three tasks runs, and the first one ends only `quiet` seconds later."""
        path = self.base / "line/queue.json"

        def script(n, body):
            if n == 0:
                how(path)
                time.sleep(quiet)
            return WRITE
        self.model(script)
        self.add("one", "two", "three")
        code, out = self.cli("queue", "run", *self.options("--quiet"))
        self.assertEqual((code, "3/3 tasks finished" in out), (0, True), out)
        self.assertEqual([(r["id"], r["status"]) for r in self.rows()], [(1, "finished"), (2, "finished"), (3, "finished")])
        return out, [p.read_text() for p in path.parent.glob("queue.damaged-*")]

    @proves("P77")
    def test_a_line_that_is_damaged_while_it_runs(self):
        broken = '[{"id": 1, "task": "mine'
        out, kept = self.damage(lambda path: path.write_text(broken))
        self.assertIn("was damaged", out)
        self.assertEqual(kept, [broken])

    @proves("P77")
    def test_a_line_that_is_deleted_while_it_runs(self):
        self.assertEqual(self.damage(lambda path: path.unlink())[1], [])

    @proves("P77")
    def test_a_half_written_line_heals_by_itself(self):
        def editor(path):
            text = path.read_text()
            path.write_text(text[:40])
            threading.Timer(0.8, lambda: path.write_text(text)).start()                            # the first task is over long before that
        out, kept = self.damage(editor, quiet=0)
        self.assertEqual(("damaged" in out, kept), (False, []), out)

    @proves("P60")
    def test_a_task_that_cannot_run_is_left_after_three_times(self):
        self.model(lambda n, body: WRITE)
        self.add("gone", "fine", "away")
        (self.root / "gone/TASK.md").unlink()
        shutil.rmtree(self.root / "away")
        self.assertEqual(self.cli("queue", "run", *self.options())[0], 1, self.out)
        rows = self.rows()
        self.assertEqual([(r["status"], r["errors"]) for r in rows], [("failed", 3), ("finished", 0), ("failed", 3)], rows)
        self.assertRegex(rows[0]["result"], r"^could not run \(exit 3\): .*gone/TASK\.md does not exist")            # the line says what is wrong
        self.assertEqual((rows[1]["result"], rows[2]["result"]), ("done, every check passed", "could not run (exit 3): its folder is not there any more"))

    @proves("P93")
    def test_a_task_that_stops_at_once_is_given_up_after_three_times(self):
        self.model(lambda n, body: {**WRITE, "content": f"{n}\n"})
        self.add("one")
        self.assertEqual(self.cli("queue", "run", *self.options("--quiet", "--hours", "0.1", "--attempts", "1"))[0], 1, self.out)
        row, = self.rows()
        self.assertEqual((row["status"], row["errors"], "stopped before its time" in row["result"]), ("failed", 3, True), row)

    @proves("P94")
    def test_a_task_that_still_runs_after_its_runner_was_killed_is_waited_for(self):
        def script(n, body):
            time.sleep(6)
            return WRITE
        self.model(script)
        self.add("one")
        options = self.options("--quiet", "--first-token-seconds", "20", "--hours", "0.1")
        proc = self.start("queue", "run", *options)
        self.wait_for(lambda: self.requests)
        proc.kill()
        proc.wait()
        code, out = self.cli("queue", "run", *options)
        self.assertEqual((code, "waiting for it" in out, len(self.requests)), (0, True, 1), out)
        self.assertEqual([(r["status"], r["errors"], r["rounds"]) for r in self.rows()], [("finished", 0, 0)])

    @proves("P95")
    def test_a_new_task_does_not_get_the_result_of_a_removed_one(self):
        def script(n, body):
            time.sleep(2 if n == 0 else 0)
            return WRITE
        self.model(script)
        self.add("one")
        proc = self.start("queue", "run", *self.options("--quiet"))
        self.wait_for(lambda: self.requests)
        self.assertEqual(self.cli("queue", "remove", "1")[0], 0)
        self.add("two")
        self.assertEqual([r["id"] for r in self.rows()], [1])
        self.assertEqual((proc.wait(60), self.there("two/out.txt")), (0, [True]))

    @proves("P96")
    def test_closing_the_terminal_does_not_end_the_queue(self):
        def script(n, body):
            time.sleep(1)
            return WRITE
        self.model(script)
        self.add("one", "two")
        mine, its = pty.openpty()
        proc = self.start("queue", "run", *self.options(), stdin=its, stdout=its, stderr=its, start_new_session=True,
                          preexec_fn=lambda: fcntl.ioctl(0, termios.TIOCSCTTY, 0))                       # closing it then sends SIGHUP, as a real one
        os.close(its)
        self.wait_for(lambda: self.requests)
        os.close(mine)
        self.assertEqual((proc.wait(60), [r["status"] for r in self.rows()]), (0, ["finished", "finished"]))

    @proves("P60")
    def test_adding_and_removing(self):
        self.assertEqual(self.cli("queue", "add", "nothere.md")[0], 3)
        self.assertEqual(self.cli("queue", "add", "Write a haiku in haiku.md", "--check", "test -s haiku.md"), (0, f"task 1 is in line, in {self.root}\n"))
        row, = self.rows()
        self.assertEqual({k: row[k] for k in ("id", "task", "dir", "check", "status", "rounds", "errors", "result", "first")},
                         {"id": 1, "task": "Write a haiku in haiku.md", "dir": str(self.root), "check": "test -s haiku.md", "status": "waiting", "rounds": 0, "errors": 0, "result": "", "first": False})
        self.assertEqual([self.cli("queue", "remove", "1")[0], self.cli("queue", "remove", "1")[0], self.rows()], [0, 1, []])


class Records(Case):
    @proves("P62")
    def test_every_word_is_logged(self):
        self.asks_first()
        self.assertEqual(self.run_task(lambda n, body: LOOK if n < 3 else WRITE), 0, self.out)
        rows, messages = [json.loads(line) for line in self.text(".untildone/transcript.jsonl").splitlines()], []
        self.assertEqual(len(rows), len(self.requests))
        for row, request in zip(rows, self.requests):
            messages = messages[:row["kept"]] + row["new"]
            self.assertEqual(messages, request["messages"])
            self.assertEqual((row["seed"], row["temperature"]), (request["seed"], round(request["temperature"], 2)))
        self.assertGreaterEqual(rows[1]["kept"], 2)                   # the brief is not written again on every turn
        self.assertEqual(json.loads(rows[-1]["reply"]), WRITE)

    @proves("P62")
    def test_the_transcript_does_not_fill_the_disk(self):
        (self.root / ".untildone").mkdir()
        with open(self.root / ".untildone/transcript.jsonl", "w") as out:
            out.truncate(50_000_001)
        self.assertEqual(self.run_task(lambda n, body: WRITE), 0, self.out)
        self.assertEqual((self.root / ".untildone/transcript.old.jsonl").stat().st_size, 50_000_001)
        self.assertEqual(len(self.text(".untildone/transcript.jsonl").splitlines()), 1)

    @proves("P63")
    def test_the_events_and_their_fields(self):
        """Every event that a rather eventful run writes is in the table of SPEC.md, with these fields."""
        table = {}
        for names, fields in re.findall(r"^\| (`\w+`(?:, `\w+`)*) \| ([^|]*) \|", (CLONE / "SPEC.md").read_text("utf-8").split("## 6.")[1].split("## 7.")[0], re.M):
            for event in re.findall(r"\w+", names):
                table[event] = {f for f in re.findall(r"`(\w+)`(\??)", fields)}
        self.assertGreater(len(table), 30)
        self.steps("a says one | grep -q one a.txt\nWrite out.txt | grep -q ok out.txt")

        def script(n, body):
            if kind(body) == "text":
                return "It is wrong." if n % 3 else ("http", 500)
            if step_of(body) == 1:
                return {**WRITE, "path": "a.txt", "content": "one\n"}
            return [LOOK, LOOK, "prose", {**WRITE, "content": "no\n"}, shell("echo x > a.txt")][n % 5] if n < 15 else WRITE
        self.assertIn(self.run_task(script, "--turns", "5", task="TASK.md"), (0, 5), self.out)
        seen = {r["event"]: r for r in self.journal()}
        self.assertGreater(len(seen), 8)
        for event, row in seen.items():
            self.assertIn(event, table)
            self.assertLessEqual({f for f, optional in table[event] if not optional}, set(row), event)
            self.assertLessEqual(set(row) - {"t", "event"}, {f for f, _ in table[event]}, event)
            self.assertIsInstance(row["t"], float)

    @proves("P63")
    def test_a_line_cut_by_a_crash_does_no_harm(self):
        self.assertEqual(self.run_task(lambda n, body: WRITE), 0, self.out)
        with open(self.root / ".untildone/journal.jsonl", "a") as out:
            out.write('{"t": 1, "eve')
        self.assertEqual((self.cli("status")[0], self.cli("log")[0]), (0, 0))

    @proves("P65")
    def test_the_report_is_a_file_too(self):
        self.model(lambda n, body: WRITE)
        code, out = self.cli("run", "make out.txt say ok", "--check", "grep -q ok out.txt", *self.options("--quiet"))
        self.assertEqual((code, out), (0, ""))
        self.assertEqual(self.text(".untildone/report.txt"), self.cli("status")[1])

    @proves("P69")
    def test_the_records_stay_out_of_git(self):
        self.run_task(lambda n, body: WRITE)
        self.assertEqual(self.text(".untildone/.gitignore"), "*\n")

    @proves("P69")
    def test_the_records_can_be_written_after_a_command_took_the_rights(self):
        self.asks_first()
        for command in ("chmod -R a-w .", "chmod -R 0 .untildone"):
            self.assertEqual(self.run_task(lambda n, body: shell(command) if n < 1 else WRITE), 0, self.out)
            records = self.root / ".untildone"
            closed = [p for p in [records, *records.rglob("*")] if p.is_dir() and p.stat().st_mode & 0o700 != 0o700 or p.parent == records and p.stat().st_mode & 0o600 != 0o600]
            self.assertEqual(closed, [], command)
            self.assertEqual(self.cli("run", "make out.txt say ok", "--check", "true", *self.options())[0], 0, self.out)
            self.again()


class Blood(Case):
    """Programs are written in the Blood language (P140, P141). The tools of Blood are a stand-in here: `blood run F -- A` runs F as a shell script."""

    def blood(self):
        tools = self.base / "blood-tools"
        tools.mkdir()
        (tools / "blood").write_text("#!/bin/sh\n"
                                     "if [ \"$1\" = guide ]; then echo 'Blood guide'; echo '2. Length: .len() not .len.'; exit 0; fi\n"
                                     "if [ \"$1\" = run ]; then file=$2; shift 2; [ \"$1\" = -- ] && shift; exec sh \"$file\" \"$@\"; fi\n"
                                     "exit 1\n", "utf-8")
        (tools / "blood").chmod(0o755)
        self.env["PATH"] = f"{tools}{os.pathsep}{os.environ['PATH']}"

    @proves("P140")
    @aside_from("to-the-end")
    def test_a_blood_program_is_compared_with_the_examples(self):
        """It is started as Blood starts a program, with -- before its arguments; not only looked at with `test -s`."""
        self.blood()
        self.put("samples/a.in", "red fox\n")
        self.put("samples/a.txt", "RED FOX\n")
        written = []

        def script(n, body):
            if kind(body) == "plan":
                return {"steps": [{"asked": "program", "file": "up.blood", "do": "Print in capitals", "contains": []}]}
            if "belong together" in head(body):
                return {"command": "blood run up.blood -- samples/a.in"}
            written.append(body)
            return {**WRITE, "path": "up.blood", "content": ["cat \"$1\"\n", "tr a-z A-Z < \"$1\"\n"][min(len(written), 2) - 1]}
        self.assertEqual(self.run_task(script, task="Write up.blood: `blood run up.blood -- FILE` prints the file in capitals. There are examples in samples.", check=""), 0, self.out)
        step, = self.state()["steps"]
        self.assertEqual((step["check"], len(written)), (SAME % ("blood run up.blood -- samples/a.in", "samples/a.txt"), 2))

    @proves("P141")
    def test_only_blood_is_written_and_its_guide_is_shown(self):
        """A program in another language is refused, with the name to take; what the tools of Blood print for agents is in the briefing."""
        self.blood()

        def script(n, body):
            return {**WRITE, "path": "tool.blood" if "Write tool.blood" in json.dumps(body) else "tool.py", "content": "hi\n"}
        self.assertEqual(self.run_task(script, task="Make a tool in Blood that prints hi", check="grep -qs hi tool.blood"), 0, self.out)
        self.assertEqual((self.there("tool.py", "tool.blood"), [r["path"] for r in self.journal("other_language")]), ([False, True], ["tool.py"]))
        first = self.requests[0]["messages"][-1]["content"]
        self.assertIn("PROGRAMS ARE WRITTEN IN THE BLOOD LANGUAGE ONLY", first)
        self.assertIn("Length: .len() not .len.", first)
        self.again()
        (self.root / "tool.blood").unlink()
        self.env["UNTILDONE_WITHOUT"] = "only-blood"
        self.assertEqual(self.run_task(script, task="Make a tool in Blood that prints hi", check="grep -qs hi tool.py"), 0, self.out)
        self.assertEqual((self.there("tool.py"), self.journal("other_language")), ([True], []))
        self.assertNotIn("BLOOD LANGUAGE", json.dumps(self.requests))

    @proves("P194")
    def test_python_is_written_when_no_language_is_asked_for(self):
        """The tools of Blood are on the machine; that alone made every program a Blood program."""
        self.blood()
        plans = []

        def script(n, body):
            if kind(body) == "plan":
                plans.append(head(body))
                return {"steps": [{"asked": "tool", "file": "tool.py", "do": "Print hi when it is run", "contains": ["hi"]}]}
            return {**WRITE, "path": "tool.py", "content": "print('hi')\n"} if kind(body) == "action" or wants_file(body) else {"command": "python3 tool.py | grep -q hi", "file": "none"}
        for goal, without, python, says in (("Make a tool that prints hi", "", True, True), ("Make tool.py that prints hi", "", True, False),
                                            ("Make a tool that prints hi", "python-first", False, False)):
            with self.subTest(goal=goal, without=without):
                plans.clear()
                self.env["UNTILDONE_WITHOUT"] = without
                self.run_task(script, "--rework", "0", "--effort", "1", task=goal, check="")
                self.assertEqual((self.there("tool.py"), self.journal("other_language") == []), ([python], python), self.out)
                self.assertEqual("written in Python, with only its standard library" in plans[0], says)
                self.assertNotIn("BLOOD LANGUAGE", json.dumps(self.requests))  # no step speaks of a Blood file
                self.again()
                (self.root / "tool.py").unlink(missing_ok=True)

    @proves("P142")
    def test_a_line_that_the_language_refused_is_asked_for_alone(self):
        """The compiler names line 2: the model writes line 2, not the file again, and is not told what the program should print."""
        self.blood()
        tools = self.base / "blood-tools" / "blood"
        tools.write_text("#!/bin/sh\n"
                         "if [ \"$1\" = guide ]; then echo 'Blood guide'; exit 0; fi\n"
                         "if [ \"$1\" = run ]; then\n"
                         "  at=$(grep -n '::' \"$2\" | head -1 | cut -d: -f1)\n"
                         "  if [ -n \"$at\" ]; then echo \"[load] rejected syntax_error: a path uses dots at $2:$at:9\" >&2; echo '  hint: write a dot' >&2; exit 1; fi\n"
                         "  exec sh \"$2\"\n"
                         "fi\n"
                         "exit 1\n", "utf-8")
        lines = []

        def script(n, body):
            if "You repair one line" in body["messages"][0]["content"]:
                lines.append(body["messages"][1]["content"])
                return "```\necho hi\n```"
            return "```\n# a tool\n  x::y\n```"
        self.assertEqual(self.run_task(script, task="Write tool.blood that prints hi", check="blood run tool.blood | grep -q hi"), 0, self.out)
        self.assertEqual(len(lines), 1)
        self.assertIn("1 | # a tool\n2 |   x::y\n```\nIt stopped at line 2 and says:\n[load] rejected syntax_error: a path uses dots at tool.blood:2:9\nhint: write a dot\n\nWrite line 2 as it must be", lines[0])
        self.assertTrue(lines[0].startswith("PROGRAMS ARE WRITTEN IN THE BLOOD LANGUAGE ONLY"))
        self.assertEqual(self.text("tool.blood"), "# a tool\n  echo hi\n")
        mend, = self.journal("mend_line")
        self.assertEqual((mend["path"], mend["line"], mend["came"], self.state()["steps"][0]["turns"]), ("tool.blood", 2, True, 2))
        self.again()
        (self.root / "tool.blood").unlink()
        self.env["UNTILDONE_WITHOUT"] = "mend-line"
        self.run_task(script, "--attempts", "1", "--turns", "3", task="Write tool.blood that prints hi", check="blood run tool.blood | grep -q hi")
        self.assertEqual((len(lines), self.journal("mend_line")), (1, []))

    @proves("P184")
    def test_another_version_is_repaired_before_it_is_judged(self):
        """Real: 97 of 130 other versions were refused by the compiler and thrown away, one of them with the right idea."""
        self.blood()
        (self.base / "blood-tools" / "blood").write_text("#!/bin/sh\n"
                                                         "if [ \"$1\" = guide ]; then echo 'Blood guide'; exit 0; fi\n"
                                                         "[ -s \"$2\" ] || exit 1\n"
                                                         "at=$(grep -n nope \"$2\" | head -1 | cut -d: -f1)\n"
                                                         "if [ -n \"$at\" ]; then echo \"[load] rejected unbound_name: nope is not bound ($2) at $2:$at:1\" >&2; exit 1; fi\n"
                                                         "exec sh \"$2\"\n", "utf-8")
        for off in ("", "mended-drafts"):
            with self.subTest(off=off):
                self.again()
                (self.root / "tool.blood").unlink(missing_ok=True)
                self.env["UNTILDONE_WITHOUT"] = off
                files = []

                def script(n, body):
                    if "You repair one line" in body["messages"][0]["content"]:
                        return "```\n# mended\n```"
                    if kind(body) == "action":
                        return {"thought": "", "tool": "write_file", "path": "tool.blood"}
                    if kind(body) == "line":
                        return {"line": 1}
                    files.append(n)
                    return "```\n" + "# more\n" * len(files) + "echo bad\n```" if len(files) < 3 else "```\n# a tool\nnope\nnope\necho hi\n```"
                code = self.run_task(script, "--attempts", "1", "--turns", "2", "--rework", "0", task="Write tool.blood that prints hi", check="blood run tool.blood | grep -q hi")
                self.assertEqual(code == 0, not off, self.out)
                self.assertEqual([(r["line"], r["came"]) for r in self.journal("mend_draft")], [] if off else [(2, True), (3, True)])
                if not off:
                    self.assertEqual(self.text("tool.blood"), "# a tool\n# mended\n# mended\necho hi\n")
                    self.assertEqual(self.state()["steps"][0]["turns"], 2)

    @proves("P155")
    def test_what_is_missing_at_the_end_of_a_line_is_asked_for_there(self):
        """The compiler stops at the first word of line 3; the brace is missing in line 2. Asked for line 3, a 40B model gave it back three times."""
        self.blood()
        (self.base / "blood-tools" / "blood").write_text("#!/bin/sh\n"
                                                         "if [ \"$1\" = guide ]; then echo 'Blood guide'; exit 0; fi\n"
                                                         "[ -s \"$2\" ] || exit 1\n"
                                                         "if grep -q '^if true$' \"$2\"; then echo \"[load] rejected syntax_error: expected \\`{\\`, found \\`echo\\` ($2) at $2:3:3\" >&2; exit 1; fi\n"
                                                         "echo hi\n", "utf-8")
        for off, asked in (("", 2), ("line-above", 3)):
            with self.subTest(off=off):
                self.again()
                (self.root / "tool.blood").unlink(missing_ok=True)
                self.env["UNTILDONE_WITHOUT"] = off
                lines = []

                def script(n, body):
                    if "You repair one line" in body["messages"][0]["content"]:
                        lines.append(body["messages"][1]["content"])
                        return "```\nif true {\n```"
                    return "```\n# a tool\nif true\n  echo hi\n}\n```"
                self.run_task(script, "--attempts", "1", "--turns", "3", task="Write tool.blood that prints hi", check="blood run tool.blood | grep -q hi")
                self.assertIn(f"Write line {asked} as it must be", lines[0])
                self.assertEqual("missing at the end of line 2" in lines[0], not off)
                self.assertEqual(self.journal("mend_line")[0]["line"], asked)
                if not off:
                    self.assertEqual(self.text("tool.blood"), "# a tool\nif true {\n  echo hi\n}\n")

    @proves("P182")
    def test_a_failure_without_a_place_gets_one(self):
        """Real: `blood failure: std.sys.IoError` was all that was said, and two runs of three were spent on changes elsewhere."""
        self.blood()
        (self.base / "blood-tools" / "blood").write_text("#!/bin/sh\n"
                                                         "if [ \"$1\" = guide ]; then echo 'Blood guide'; exit 0; fi\n"
                                                         "if [ \"$1\" = run ]; then\n"
                                                         "  if grep -q good \"$2\"; then echo ok; exit 0; fi\n"
                                                         "  grep -o '@at [a-z.]*:[0-9]*' \"$2\" >&2; echo 'blood failure: std.sys.IoError' >&2; exit 1\n"
                                                         "fi\n"
                                                         "exit 1\n", "utf-8")
        bad = "pub fn main() {\n    let a = list()?\n    read_text(a)?\n    0\n}\n"
        for off in ("", "where-it-stopped"):
            with self.subTest(off=off):
                self.again()
                self.env["UNTILDONE_WITHOUT"] = off
                (self.root / "it.blood").unlink(missing_ok=True)

                def script(n, body):
                    text = "// good\n" if self.there("it.blood")[0] and self.text("it.blood") == bad else bad
                    return {**WRITE, "path": "it.blood", "content": text} if kind(body) == "action" else "```\n" + text + "```"
                code = self.run_task(script, task="Write it.blood that says ok", check="blood run it.blood | grep -q ok", limit=100)
                self.assertEqual(code, 0, self.out)
                told = "ended with this failure at line 3 of it.blood: `read_text(a)?`" in json.dumps(self.requests)
                self.assertEqual(told, not off)
                self.assertNotIn("@at ", json.dumps(self.requests))
                self.assertEqual(self.there(".untildone/where"), [False])

    @proves("P143")
    def test_a_blood_file_alone_must_be_read_by_its_language(self):
        """Words in a file prove nothing: the least proof of a Blood file without a package is that the compiler does not refuse it."""
        self.blood()
        (self.base / "blood-tools" / "blood").write_text("#!/bin/sh\n"
                                                         "if [ \"$1\" = guide ]; then echo 'Blood guide'; exit 0; fi\n"
                                                         "if [ \"$1\" = run ]; then\n"
                                                         "  if grep -q '::' \"$2\"; then echo \"[load] rejected syntax_error: a path uses dots at $2:1:1\" >&2; exit 1; fi\n"
                                                         "  echo ran >> ran.txt; exit 3\n"
                                                         "fi\n"
                                                         "exit 1\n", "utf-8")
        plan = {"steps": [{"file": "it.blood", "do": "Say it's fine", "contains": ["it's", "fn f',"]}]}
        check = "test -s it.blood && if test -e package.blood; then blood check; fi && ! { blood run it.blood < /dev/null 2>&1 || true; } | grep -E -A6 '^(error: )?\\[[a-z]+\\] rejected '"
        self.model(lambda n, body: plan if kind(body) == "plan" else {"file": "a.txt", "check": "test -s a.txt"})
        code, out = self.cli("draft", "Make it", "--url", self.models[-1].url)
        self.assertEqual((code, self.text("TASK.md")), (0, "# Make it\n\n<!-- untildone draft: the model thought up these checks. Read them, and take this line out when they are right. -->\n\n## Steps\n- [ ] Write it.blood: Say it's fine\n  check: `" + check + "`\n"), out)
        for text, passes, said in (("a::b\n", False, "[load] rejected syntax_error: a path uses dots at it.blood:1:1\n"), ("fine\n", True, "")):
            self.put("it.blood", text)
            done = subprocess.run(["bash", "-o", "pipefail", "-c", check], cwd=self.root, env=self.env, capture_output=True, text=True)  # as checks are run
            self.assertEqual((done.returncode == 0, done.stdout), (passes, said))       # that the program ends with 3 is not the matter
        self.assertEqual(self.text("ran.txt"), "ran\n")
        (self.root / "TASK.md").unlink()
        (self.root / "it.blood").unlink()
        self.env["UNTILDONE_WITHOUT"] = "blood-reads"
        self.model(lambda n, body: plan if kind(body) == "plan" else {"file": "a.txt", "check": "test -s a.txt"})
        self.assertEqual(self.cli("draft", "Make it", "--url", self.models[-1].url)[0], 0)
        self.assertIn("check: `test -s it.blood && { test ! -e package.blood || blood check; }`", self.text("TASK.md"))

    @proves("P143")
    def test_a_program_in_a_package_must_start(self):
        """Real: `blood check` liked `main() -> u64` and `blood run` refused to start it. Two programs were "done" that had never run."""
        self.blood()
        (self.base / "blood-tools" / "blood").write_text("#!/bin/sh\n"
                                                         "case $1 in guide) echo 'Blood guide';; check) echo 'ok: check';;\n"
                                                         "run) if grep -q u64 \"$2\"; then echo 'error: [lower] rejected emit: program result: found u64 (entry)' >&2; exit 1; fi;; esac\n", "utf-8")
        for off, status in (("", 2), ("starts-too", 4)):
            with self.subTest(off=off):
                self.again()
                self.put("package.blood", "Package {}\n")
                (self.root / "it.blood").unlink(missing_ok=True)
                self.env["UNTILDONE_WITHOUT"] = off
                self.steps("Write it.blood that prints hi")
                self.assertEqual(self.run_task(lambda n, body: {"command": "neither", "file": "it.blood", "check": "", "answer": ""} if kind(body) not in ("action", "text") else "```\nfn main() -> u64\n```",
                                               "--attempts", "1", "--turns", "2", task="TASK.md"), status, self.out)

    @proves("P163")
    def test_the_examples_of_a_check_are_in_the_language_of_the_task(self):
        """`grep -q 'def add' main.blood`: copied from the question, and nothing in Blood can pass it."""
        self.blood()
        for name, off, python in (("main.blood", "", False), ("main.blood", "blood-checks", True), ("main.py", "", True)):
            with self.subTest(name=name, off=off):
                self.again()
                self.put(name, "old\n")
                self.env["UNTILDONE_WITHOUT"] = off
                self.run_task(lambda n, body: WRITE, "--attempts", "1", "--turns", "1", task=f"Change {name}: say hello", check=None)
                asked = [text for text in map(json.dumps, self.requests) if "Write one shell command that exits 0" in text]
                self.assertTrue(asked)
                self.assertEqual("def add" in asked[0], python)
                self.assertEqual("blood run -- in.txt" in asked[0], not python)

    @proves("P162")
    def test_a_step_that_writes_tests_is_shown_tests(self):
        """Six files of tests for a right function, and none compiled: no `?`, no `provide`."""
        self.blood()
        for passed, off, shown in (("passed=2 failed=0", "", True), ("passed=1 failed=1", "", False), ("passed=2 failed=0", "shown-test", False)):
            with self.subTest(passed=passed, off=off):
                self.again()
                (self.base / "blood-tools" / "blood").write_text("#!/bin/sh\n"
                                                                 "if [ \"$1\" = guide ]; then echo 'Blood guide'; exit 0; fi\n"
                                                                 f"if [ -f shop_tests.blood ]; then echo 'ok {passed}'; exit 0; fi\n"
                                                                 "echo no; exit 1\n", "utf-8")
                self.env["UNTILDONE_WITHOUT"] = off
                self.run_task(lambda n, body: "```\ntest \"x\" { assert true }\n```", "--attempts", "1", "--turns", "1", task="Write a_tests.blood", check="blood test")
                self.assertEqual("HOW TESTS ARE WRITTEN IN BLOOD" in json.dumps(self.requests), shown)

    @proves("P159")
    def test_a_main_that_returns_a_number_gets_its_type(self):
        """The compiler advises `-> u64` and then refuses to start such a main. 5 of 6 tasks met it."""
        self.blood()
        (self.base / "blood-tools" / "blood").write_text("#!/bin/sh\n"
                                                         "if [ \"$1\" = guide ]; then echo 'Blood guide'; exit 0; fi\n"
                                                         "[ -s \"$2\" ] || exit 1\n"
                                                         "if ! grep -q 'main() -> u8 fails' \"$2\"; then echo \"[check] rejected type_mismatch: expected \\`()\\`, found \\`u64\\`; this function's return type is \\`()\\` (script.main) at $2:2:12 (expr 5)\" >&2; exit 1; fi\n"
                                                         "echo hi\n", "utf-8")
        for off in ("", "exit-code"):
            with self.subTest(off=off):
                self.again()
                (self.root / "tool.blood").unlink(missing_ok=True)
                self.env["UNTILDONE_WITHOUT"] = off
                code = self.run_task(lambda n, body: "```\npub fn main() fails { E } {\n    return 1\n}\n```", "--attempts", "1", "--turns", "1", task="Write tool.blood that prints hi", check="blood run tool.blood | grep -q hi")
                self.assertEqual((code == 0, "-> u8" in self.text("tool.blood")), (not off, not off), self.out)

    @proves("P144")
    def test_what_the_compiler_says_exactly_is_written_for_the_model(self):
        """`let mut` and `::`: the compiler says what to write, the harness writes it, and it costs no turn."""
        self.blood()
        (self.base / "blood-tools" / "blood").write_text("#!/bin/sh\n"
                                                         "if [ \"$1\" = guide ]; then echo 'Blood guide'; exit 0; fi\n"
                                                         "if [ \"$1\" = run ]; then\n"
                                                         "  [ -f \"$2\" ] || exit 2\n"
                                                         "  at=$(grep -n 'let mut' \"$2\" | head -1 | cut -d: -f1)\n"
                                                         "  if [ -n \"$at\" ]; then echo \"[load] rejected old_syntax: \\`let mut\\` was removed; write \\`let\\` instead ($2) at $2:$at:1\" >&2; exit 1; fi\n"
                                                         "  at=$(grep -n '::' \"$2\" | head -1 | cut -d: -f1)\n"
                                                         "  if [ -n \"$at\" ]; then echo \"[load] rejected syntax_error: a path uses dots: \\`a.b\\` ($2) at $2:$at:1\" >&2; exit 1; fi\n"
                                                         "  echo hi\n"
                                                         "fi\n", "utf-8")
        draft = "```\n# let mut a\n# let mut b = c::d\n# e::f\n```"
        self.assertEqual(self.run_task(lambda n, body: draft, task="Write tool.blood that prints hi", check="blood run tool.blood | grep -q hi"), 0, self.out)
        self.assertEqual(self.text("tool.blood"), "# let a\n# let b = c.d\n# e.f\n")
        self.assertEqual(([r["what"] for r in self.journal("as_told")], self.state()["steps"][0]["turns"]), (["`let` for `let mut` (2)", "`.` for `::` (2)"], 1))
        self.again()
        (self.root / "tool.blood").unlink()
        self.env["UNTILDONE_WITHOUT"] = "as-told,mend-line"
        self.assertNotEqual(self.run_task(lambda n, body: draft, "--attempts", "1", "--turns", "1", task="Write tool.blood that prints hi", check="blood run tool.blood | grep -q hi"), 0)
        self.assertEqual((self.journal("as_told"), self.text("tool.blood")), ([], "# let mut a\n# let mut b = c::d\n# e::f\n"))

    @proves("P185")
    def test_a_text_is_written_as_it_is(self):
        """`write_out(out.as_bytes())` is refused by Blood; the harness leaves the `.as_bytes()` out, there and nowhere else."""
        self.blood()
        (self.base / "blood-tools" / "blood").write_text("#!/bin/sh\n"
                                                         "if [ \"$1\" = guide ]; then echo 'Blood guide'; exit 0; fi\n"
                                                         "if [ \"$1\" = run ]; then\n"
                                                         "  [ -f \"$2\" ] || exit 2\n"
                                                         "  at=$(grep -n 'as_bytes())' \"$2\" | head -1 | cut -d: -f1)\n"
                                                         "  if [ -n \"$at\" ]; then echo \"[check] rejected dot_call: no method \\`.as_bytes\\` on \\`str\\` (script.main) at $2:$at:5 (expr 1)\" >&2; exit 1; fi\n"
                                                         "  echo hi\n"
                                                         "fi\n", "utf-8")
        draft = "```\nlet b = out.as_bytes()\nwrite_out(out.as_bytes())?\n```"
        self.assertEqual(self.run_task(lambda n, body: draft, task="Write tool.blood that prints hi", check="blood run tool.blood | grep -q hi"), 0, self.out)
        self.assertEqual(self.text("tool.blood"), "let b = out.as_bytes()\nwrite_out(out)?\n")
        self.assertEqual(([r["what"] for r in self.journal("as_told")], self.state()["steps"][0]["turns"]), (["a text is written as it is, without `.as_bytes()` (1)"], 1))
        self.again()
        (self.root / "tool.blood").unlink()
        self.env["UNTILDONE_WITHOUT"] = "text-is-bytes,mend-line"
        self.assertNotEqual(self.run_task(lambda n, body: draft, "--attempts", "1", "--turns", "1", task="Write tool.blood that prints hi", check="blood run tool.blood | grep -q hi"), 0, self.out)
        self.assertEqual((self.journal("as_told"), self.text("tool.blood")), ([], "let b = out.as_bytes()\nwrite_out(out.as_bytes())?\n"))

    @proves("P192")
    def test_a_call_of_another_language_is_written_as_blood_does(self):
        """Real: `line.slice(2, line.len())` was refused 51 times in 18 runs, and the compiler says each time that it is `line[2..line.len()]`."""
        self.blood()
        (self.base / "blood-tools" / "blood").write_text("#!/bin/sh\n"
                                                         "if [ \"$1\" = guide ]; then echo 'Blood guide'; exit 0; fi\n"
                                                         "if [ \"$1\" = run ]; then\n"
                                                         "  [ -f \"$2\" ] || exit 2\n"
                                                         "  at=$(grep -n '[.]slice(' \"$2\" | head -1 | cut -d: -f1)\n"
                                                         "  if [ -n \"$at\" ]; then echo \"[check] rejected dot_call: no method \\`.slice\\` on \\`str\\` (script.main) at $2:$at:5 (expr 1)\" >&2; exit 1; fi\n"
                                                         "  at=$(grep -n 'is_none' \"$2\" | head -1 | cut -d: -f1)\n"
                                                         "  if [ -n \"$at\" ]; then echo \"[check] rejected dot_call: is_none (script.main) at $2:$at:5 (expr 1)\" >&2; exit 1; fi\n"
                                                         "  echo hi\n"
                                                         "fi\n", "utf-8")
        draft = "```\nlet b = line.slice(2, line.len())\nif b.is_none() { }\n```"
        self.assertEqual(self.run_task(lambda n, body: draft if n == 0 else "```\nif b == .None { }\n```", task="Write tool.blood that prints hi", check="blood run tool.blood | grep -q hi"), 0, self.out)
        self.assertEqual(self.text("tool.blood"), "let b = line[2..line.len()]\nif b == .None { }\n")
        self.assertEqual([r["what"] for r in self.journal("as_told")], ["`x[a..b]` for `x.slice(a, b)` (1)"])
        self.assertIn("gives its value itself and no Option", self.requests[1]["messages"][1]["content"])
        self.again()
        (self.root / "tool.blood").unlink()
        self.env["UNTILDONE_WITHOUT"] = "familiar-calls,mend-line"
        self.assertNotEqual(self.run_task(lambda n, body: draft, "--attempts", "1", "--turns", "1", task="Write tool.blood that prints hi", check="blood run tool.blood | grep -q hi"), 0, self.out)
        self.assertEqual((self.journal("as_told"), self.text("tool.blood")), ([], "let b = line.slice(2, line.len())\nif b.is_none() { }\n"))

    @proves("P149")
    def test_a_failure_nobody_handles_is_passed_on(self):
        """The compiler names two ways out of a failure; the harness takes the first for every program, and it costs no turn."""
        self.blood()
        (self.base / "blood-tools" / "blood").write_text("#!/bin/sh\n"
                                                         "if [ \"$1\" = guide ]; then echo 'Blood guide'; exit 0; fi\n"
                                                         "if [ \"$1\" = run ]; then\n"
                                                         "  [ -f \"$2\" ] || exit 2\n"
                                                         "  if ! grep -q 'u64 fails { std.Overflow } {' \"$2\"; then echo \"[check] rejected unhandled_failure: \\`std.Overflow\\` is not handled here — add \\`std.Overflow\\` to this function's \\`fails { ... }\\` clause (script.double) at $2:2:5 (expr 1)\" >&2; exit 1; fi\n"
                                                         "  if ! grep -q 'double(1)?' \"$2\"; then echo \"[check] rejected unhandled_failure: \\`script.double\\` raises \\`std.Overflow\\`, which is not handled here (script.main) at $2:5:5 (expr 3)\" >&2; exit 1; fi\n"
                                                         "  echo hi\n"
                                                         "fi\n", "utf-8")
        draft = "```\nfn double(n: u64) -> u64 {\n    twice(n)?\n}\ntest \"it\" {\n    double(1)\n}\n```"
        self.assertEqual(self.run_task(lambda n, body: draft, task="Write tool.blood that prints hi", check="blood run tool.blood | grep -q hi"), 0, self.out)
        self.assertEqual(self.text("tool.blood"), "fn double(n: u64) -> u64 fails { std.Overflow } {\n    twice(n)?\n}\ntest \"it\" {\n    double(1)?\n}\n")
        self.assertEqual(([r["what"] for r in self.journal("as_told")], self.state()["steps"][0]["turns"]),
                         (["`std.Overflow` added to the `fails` of `fn double` (1)", "`?` behind a call that can fail (1)"], 1))
        self.again()
        (self.root / "tool.blood").unlink()
        self.env["UNTILDONE_WITHOUT"] = "passed-on,mend-line"
        self.assertNotEqual(self.run_task(lambda n, body: draft, "--attempts", "1", "--turns", "1", task="Write tool.blood that prints hi", check="blood run tool.blood | grep -q hi"), 0)
        self.assertEqual((self.journal("as_told"), self.text("tool.blood")), ([], "fn double(n: u64) -> u64 {\n    twice(n)?\n}\ntest \"it\" {\n    double(1)\n}\n"))

    @proves("P145")
    def test_a_whole_program_is_shown_first(self):
        """The model writes what it has seen written: a program, not the package of the guide."""
        self.blood()
        tool = self.base / "blood-tools" / "blood"
        tool.write_text("#!/bin/sh\n"
                        "if [ \"$1 $2\" = \"guide std\" ]; then echo 'std.num: parse_u64'; exit 0; fi\n"
                        "if [ \"$1\" = guide ]; then printf 'Blood guide\\npackage.blood:\\n5 core laws:\\n  2. Length: .len() not .len.\\nCLI: pub fn main()\\n'; exit 0; fi\n"
                        "if [ \"$1 $2\" = \"run wordfreq.blood\" ]; then cat > /dev/null; printf 'a 2\\nb 1\\n'; exit 0; fi\n"
                        "exit 1\n", "utf-8")
        write = {**WRITE, "path": "tool.blood", "content": "hi\n"}
        self.assertEqual(self.run_task(lambda n, body: write, task="Write tool.blood with hi in it", check="grep -qs hi tool.blood"), 0, self.out)
        first = self.requests[0]["messages"][1]["content"]
        self.assertIn("A COMPLETE PROGRAM IN BLOOD, for how the language is written (it is not your task):\n```blood\n// wordfreq.blood", first)
        self.assertIn("```\n\n5 core laws:\n  2. Length: .len() not .len.\nstd.num: parse_u64", first)
        self.assertNotIn("package.blood:", first)
        self.assertNotIn("CLI: pub fn main()", first)
        self.again()
        (self.root / "tool.blood").unlink()
        self.env["UNTILDONE_WITHOUT"] = "shown-program"
        self.assertEqual(self.run_task(lambda n, body: write, task="Write tool.blood with hi in it", check="grep -qs hi tool.blood"), 0, self.out)
        again = self.requests[0]["messages"][1]["content"]
        self.assertNotIn("A COMPLETE PROGRAM", again)
        self.assertIn("package.blood:", again)

    @proves("P186")
    def test_the_words_of_the_task_choose_small_programs(self):
        """A task about a folder shows how one is walked through; a task about nothing of the kind shows no such program."""
        self.blood()
        (self.base / "blood-tools" / "blood").write_text("#!/bin/sh\n"
                                                         "if [ \"$1\" = guide ]; then printf 'Blood guide\\n5 core laws:\\n  1. Ownership.\\n'; exit 0; fi\n"
                                                         "if [ \"$1 $2\" = \"run wordfreq.blood\" ]; then cat > /dev/null; printf 'a 2\\nb 1\\n'; exit 0; fi\n"
                                                         "exit 1\n", "utf-8")
        write = {**WRITE, "path": "tool.blood", "content": "hi\n"}
        folders = "Write tool.blood with hi in it: it lists every file in a folder and its subfolders"
        for task, without, shown in ((folders, "", True), ("Write tool.blood with hi in it", "", False), (folders, "job-cards", False)):
            with self.subTest(task=task, without=without):
                self.env["UNTILDONE_WITHOUT"] = without
                self.assertEqual(self.run_task(lambda n, body: write, "--ctx", "16384", task=task, check="grep -qs hi tool.blood"), 0, self.out)
                first = self.requests[0]["messages"][1]["content"]
                self.assertIn("A COMPLETE PROGRAM IN BLOOD", first)
                self.assertEqual("HOW IT IS DONE IN BLOOD: every file in a folder" in first and "std.sys.Fs.list(here)?" in first, shown)
                self.assertLessEqual(first.count("HOW IT IS DONE IN BLOOD:"), 2)
                self.again()
                (self.root / "tool.blood").unlink()

    @proves("P146")
    def test_what_the_library_declares_is_shown_with_the_refusal(self):
        """The model has never seen the library: the tools of the language say how a function is declared."""
        self.blood()
        (self.base / "blood-tools" / "blood").write_text("#!/bin/sh\n"
                                                         "if [ \"$1\" = guide ]; then echo 'Blood guide'; exit 0; fi\n"
                                                         "if [ \"$1 $2\" = \"show --sig\" ]; then\n"
                                                         "  [ -f package.blood ] || exit 1\n"
                                                         "  shift 2; echo \"$@\" >> \"$ASKED\"\n"
                                                         "  for name in \"$@\"; do case \"$name\" in\n"
                                                         "    std.text.repeat) echo '1 | pub fn std.text.repeat(s: str, n: u64) -> str';;\n"
                                                         "    *) echo \"error: not found: definition \\`$name\\` — branch main has no such definition\";;\n"
                                                         "  esac; done; exit 1\n"
                                                         "fi\n"
                                                         "if [ \"$1 $2\" = \"map std.text.*pad*\" ]; then\n"
                                                         "  echo '// std/text/builder.blood — pub struct std.text.Builder'; echo 'pub fn pad(b: std.text.Builder)'\n"
                                                         "  echo '// std/text/fmt.blood — std.text'; echo 'pub fn push_pad_start(mut s: str, x: str, width: u64)  // Appends x.'; exit 0\n"
                                                         "fi\n"
                                                         "if [ \"$1\" = map ]; then exit 0; fi\n"
                                                         "if [ \"$1\" = run ]; then\n"
                                                         "  [ -f \"$2\" ] || exit 2\n"
                                                         "  at=$(grep -n 'pad_left' \"$2\" | head -1 | cut -d: -f1)\n"
                                                         "  if [ -n \"$at\" ]; then echo \"[check] rejected dot_call: no method \\`.pad_left\\` on \\`str\\` (script.main) at $2:$at:9 (expr 3)\" >&2; exit 1; fi\n"
                                                         "  echo hi\n"
                                                         "fi\n", "utf-8")
        self.env["ASKED"] = str(self.base / "asked.txt")
        declared = ("The library of Blood declares (`blood show --sig NAME` prints this):\nThere is no `std.text.pad_left` in Blood.\nWhat there is:\n"
                    "pub fn std.text.push_pad_start(mut s: str, x: str, width: u64)  // Appends x.\npub fn std.text.repeat(s: str, n: u64) -> str")
        drafts = ["```\n# a\n# b.pad_left(3) + std.text.repeat(c, 2) // std.no.comment\n```", "```\n# fine\n```"]
        code = self.run_task(lambda n, body: drafts[min(n, 1)], task="Write tool.blood that prints hi", check="blood run tool.blood | grep -q hi")
        self.assertEqual(code, 0, self.out)
        self.assertEqual((self.base / "asked.txt").read_text("utf-8").splitlines()[0], "std.text.pad_left std.text.repeat")
        question = self.requests[1]["messages"][1]["content"]
        self.assertIn("Write line 2 as it must be", question)
        self.assertTrue(question.endswith(declared), question[-600:])
        for without, where in (("mend-line", "CHECK STILL FAILS"), ("mend-line,looked-up", "")):
            self.again()
            (self.root / "tool.blood").unlink()
            self.env["UNTILDONE_WITHOUT"] = without
            self.assertEqual(self.run_task(lambda n, body: drafts[min(n, 1)], task="Write tool.blood that prints hi", check="blood run tool.blood | grep -q hi"), 0, self.out)
            heard = "\n".join(m["content"] for m in self.requests[1]["messages"] if isinstance(m["content"], str))
            self.assertEqual((declared in heard, where in heard), (where != "", True), heard[-900:])

    @proves("P169", "P170")
    def test_a_check_that_starts_the_package_is_taken(self):
        """Real: `blood run -- 3999 | grep -q MMMCMXCIX` was refused twelve times, and a program that printed nothing was "finished"."""
        self.blood()
        (self.base / "blood-tools" / "blood").write_text("#!/bin/sh\n"
                                                         "[ \"$1\" = guide ] && { echo 'Blood guide'; exit 0; }\n"
                                                         "[ \"$1\" = check ] && exit 0\n"
                                                         "if [ \"$1\" = run ]; then [ -f main.blood ] || exit 2; grep -q XIV main.blood && [ \"$3\" = 14 ] && { echo XIV; exit 0; }; exit 1; fi\n", "utf-8")
        meant = "blood run -- 14 | grep -q XIV && blood run -- 0; test $? -eq 1"
        for off in ("", "package-run", "own-status"):
            with self.subTest(off=off):
                self.again()
                (self.root / "main.blood").unlink(missing_ok=True)
                self.put("package.blood", 'Package { name: "roman" }\n')
                self.env["UNTILDONE_WITHOUT"] = off
                drafts = []

                def script(n, body):
                    if kind(body) == "command":
                        return {"file": "main.blood", "check": meant}
                    if kind(body) != "action":
                        drafts.append(n)
                        return "```\n# nothing\n```" if len(drafts) < 3 else "```\n# XIV\n```"
                    return {**WRITE, "path": "main.blood", "content": "# nothing\n"}
                self.run_task(script, "--rework", "0", "--effort", "9", task="Write main.blood. `blood run -- NUMBER` prints the number as a Roman numeral.", check="")
                proposed = [r["rejected"] for r in self.journal("check_proposed") if "14" in r["check"]]
                self.assertEqual("it says nothing of main.blood" in proposed, off == "package-run", proposed)
                if not off:
                    self.assertIn("{ blood run -- 0; test $? -eq 1; }", self.state()["steps"][0]["check"])
                    self.assertIn("XIV", self.text("main.blood"))

    @proves("P177")
    def test_what_a_type_is_made_of_is_shown_with_the_refusal(self):
        """Real: twelve guesses at what a DirEntry can do, and each time only "there is no such method"."""
        self.blood()
        (self.base / "blood-tools" / "blood").write_text("#!/bin/sh\n"
                                                         "[ \"$1\" = guide ] && { echo 'Blood guide'; exit 0; }\n"
                                                         "if [ \"$1 $2\" = 'show std.sys.DirEntry' ]; then printf '1 | /// An entry.\\n2 | pub struct std.sys.DirEntry {\\n3 |     name: str,\\n4 |     kind: std.sys.FileKind,\\n5 |     hidden: bool = false,\\n6 |     priv x: u8,\\n7 | }\\n'; exit 0; fi\n"
                                                         "if [ \"$1 $2\" = 'show std.sys.FileKind' ]; then printf '1 | pub enum std.sys.FileKind {\\n2 |     File,\\n3 |     Dir,\\n4 | }\\n'; exit 0; fi\n"
                                                         "if [ \"$1\" = run ]; then\n"
                                                         "  [ -f \"$2\" ] || exit 2\n"
                                                         "  if grep -q bad \"$2\"; then echo \"[check] rejected dot_call: no method \\`.is_dir\\` on \\`std.sys.DirEntry\\` (script.main) at $2:2:9 (expr 3)\" >&2; exit 1; fi\n"
                                                         "  echo hi\n"
                                                         "fi\n", "utf-8")
        drafts = ["```\n# a\n# bad.is_dir()\n```", "```\n# fine\n```"]
        for off in ("", "shown-type"):
            with self.subTest(off=off):
                self.again()
                (self.root / "tool.blood").unlink(missing_ok=True)
                self.env["UNTILDONE_WITHOUT"] = off
                self.run_task(lambda n, body: drafts[min(n, 1)], task="Write tool.blood that prints hi", check="blood run tool.blood | grep -q hi")
                question = self.requests[1]["messages"][1]["content"]
                self.assertIn("Write line 2 as it must be", question)
                self.assertEqual(question.endswith("A `std.sys.DirEntry` has these fields, written `x.name` without (): name: str, kind: std.sys.FileKind, hidden: bool\n"
                                                   "A `std.sys.FileKind` is one of: std.sys.FileKind.File, std.sys.FileKind.Dir"), not off, question[-700:])

    @proves("P167")
    def test_a_byte_of_a_text_is_appended_not_written_as_a_number(self):
        """"expected `str`, found `u8`" was answered with the advice for numbers: `x, y` became 1204432121."""
        self.blood()
        (self.base / "blood-tools" / "blood").write_text("#!/bin/sh\n"
                                                         "if [ \"$1\" = guide ]; then echo 'Blood guide'; exit 0; fi\n"
                                                         "if [ \"$1\" = run ]; then\n"
                                                         "  [ -f \"$2\" ] || exit 2\n"
                                                         "  if grep -q bad \"$2\"; then echo \"[check] rejected type_mismatch: expected \\`str\\`, found \\`u8\\` (script.main) at $2:2:9 (expr 3)\" >&2; exit 1; fi\n"
                                                         "  echo hi\n"
                                                         "fi\n", "utf-8")
        drafts = ["```\n# a\n# s.push(bad)\n```", "```\n# fine\n```"]
        for off in ("", "byte-is-text"):
            with self.subTest(off=off):
                self.again()
                (self.root / "tool.blood").unlink(missing_ok=True)
                self.env["UNTILDONE_WITHOUT"] = off
                self.run_task(lambda n, body: drafts[min(n, 1)], task="Write tool.blood that prints hi", check="blood run tool.blood | grep -q hi")
                question = self.requests[1]["messages"][1]["content"]
                self.assertIn("Write line 2 as it must be", question)
                self.assertEqual("push_byte" in question, not off, question[-700:])

    @proves("P147")
    def test_a_turn_that_got_the_language_farther_is_not_taken_from_the_attempt(self):
        """Three lines to repair and two turns: each repair moves the place where the language stops down the file."""
        self.blood()
        (self.base / "blood-tools" / "blood").write_text("#!/bin/sh\n"
                                                         "if [ \"$1\" = guide ]; then echo 'Blood guide'; exit 0; fi\n"
                                                         "if [ \"$1\" = run ]; then\n"
                                                         "  [ -f \"$2\" ] || exit 2\n"
                                                         "  at=$(grep -n 'bad' \"$2\" | head -1 | cut -d: -f1)\n"
                                                         "  if [ -n \"$at\" ]; then echo \"[check] rejected type_mismatch: expected u64 ($2) at $2:$at:1\" >&2; exit 1; fi\n"
                                                         "  echo hi\n"
                                                         "fi\n", "utf-8")

        def model(n, body):
            return "```\n# good\n```" if "Write line " in body["messages"][1]["content"] else "```\n# bad\n# bad\n# bad\n```"
        self.assertEqual(self.run_task(model, "--attempts", "1", "--turns", "2", task="Write tool.blood that prints hi", check="blood run tool.blood | grep -q hi"), 0, self.out)
        self.assertEqual([(r["from"], r["to"]) for r in self.journal("spared")], [(1, 2), (2, 3)])
        self.assertEqual((self.state()["steps"][0]["turns"], self.text("tool.blood")), (4, "# good\n# good\n# good\n"))
        self.again()
        (self.root / "tool.blood").unlink()
        self.env["UNTILDONE_WITHOUT"] = "moved-on"
        self.assertNotEqual(self.run_task(model, "--attempts", "1", "--turns", "2", task="Write tool.blood that prints hi", check="blood run tool.blood | grep -q hi"), 0)
        self.assertEqual(self.journal("spared"), [])

    @proves("P148")
    def test_a_line_asked_for_alone_keeps_its_braces(self):
        """Asked for `if a {`, a small model wrote `if a`: the blocks of the file would no longer fit, so it is asked again."""
        self.blood()
        (self.base / "blood-tools" / "blood").write_text("#!/bin/sh\n"
                                                         "if [ \"$1\" = guide ]; then echo 'Blood guide'; exit 0; fi\n"
                                                         "if [ \"$1\" = run ]; then\n"
                                                         "  [ -f \"$2\" ] || exit 2\n"
                                                         "  at=$(grep -n 'bad' \"$2\" | head -1 | cut -d: -f1)\n"
                                                         "  if [ -n \"$at\" ]; then echo \"[check] rejected type_mismatch: expected u64 ($2) at $2:$at:1\" >&2; exit 1; fi\n"
                                                         "  echo hi\n"
                                                         "fi\n", "utf-8")

        def model(n, body):
            said = "\n".join(m["content"] for m in body["messages"] if isinstance(m["content"], str))
            if "the same `{` and `}` as it has now" in said:
                return "```\n# if good {\n```"
            return "```\n# if good\n```" if "Write line " in said else "```\n# if bad {\n# }\n```"
        self.assertEqual(self.run_task(model, task="Write tool.blood that prints hi", check="blood run tool.blood | grep -q hi"), 0, self.out)
        self.assertEqual((self.text("tool.blood"), [(r["asked"], r["came"]) for r in self.journal("mend_line")]), ("# if good {\n# }\n", [(2, True)]))
        again = self.requests[2]["messages"][-2]["content"] if self.requests[2]["messages"][-1]["role"] == "assistant" else self.requests[2]["messages"][-1]["content"]
        self.assertIn("Line 1 is now:\n# if bad {\nWhat you wrote opens or closes another number of `{` `}` than it does", again)
        self.again()
        (self.root / "tool.blood").unlink()
        self.env["UNTILDONE_WITHOUT"] = "same-braces"
        self.assertEqual(self.run_task(model, task="Write tool.blood that prints hi", check="blood run tool.blood | grep -q hi"), 0, self.out)
        self.assertEqual(self.text("tool.blood"), "# if good\n# }\n")


if __name__ == "__main__":
    unittest.main()
