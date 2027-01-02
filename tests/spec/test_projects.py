"""Bigger projects: a TASK.md of several steps and several Python files that import each other, each step with a check of its own, and a
last step that runs the whole. Every test has the right thing and a wrong one: the wrong one never ends as SUCCESS.
"""
import shlex

from harness import WRITE, Case, aside_from, head, kind, offered, proves, shell, step_of, wants_file

LOOK_AGAIN = {"thought": "", "tool": "read_file", "path": "a.txt"}

MONEY = "def show(cents):\n    return f'{cents // 100}.{cents % 100:02d}'\n"
STOCK = "from shop.money import show\n\ndef line(name, cents):\n    return name + ' ' + show(cents)\n"
MAIN = "from shop.stock import line\nprint(line('tea', 250))\n"

# what the person confirmed: the file of the step, and what proves it
PACKAGE = [("shop/money.py", "python3 -c 'from shop.money import show; print(show(250))' | grep -qx 2.50"),
           ("shop/stock.py", "python3 -c 'from shop.stock import line; print(line(\"a\", 5))' | grep -qx 'a 0.05'"),
           ("main.py", "python3 main.py | grep -qx 'tea 2.50'")]
RIGHT = {"shop/money.py": MONEY, "shop/stock.py": STOCK, "main.py": MAIN}


class Project(Case):
    def project(self, rows=PACKAGE):
        self.put("TASK.md", "A shop.\n\n## Steps\n" + "".join(f"- [ ] Write {name}\n  check: `{check}`\n" for name, check in rows))

    def writes(self, files, rows=PACKAGE):
        """A model that writes, in step k, what `files` says of the file of that step. files: {name: text}, or a function (step, body) -> the
        same. A file of another step that `files` names beside it is written too, as soon as the harness lets it."""
        def script(n, body):
            if kind(body) != "action" and not wants_file(body):
                return {"command": "none", "file": "none", "line": 1}
            now = files(step_of(body), body) if callable(files) else files
            tools = offered(body) if kind(body) == "action" else {}
            if tools and "write_file" not in tools:
                return LOOK_AGAIN
            may = tools["write_file"]["path"].get("enum", list(now)) if tools else [name for name in now if wants_file(body, name)]
            todo = [name for name in may if name in now and (not (self.root / name).exists() or self.text(name) != now[name])]
            path = (todo or [name for name in may if name in now] or [rows[max(0, step_of(body) - 1)][0]])[0]
            return {**WRITE, "path": path, "content": now.get(path, "")}
        return script

    def statuses(self):
        return [s["status"] for s in self.state()["steps"]]

    def work(self, files, *extra, rows=PACKAGE, limit=150):
        return self.run_task(self.writes(files, rows), "--rework", "0", "--effort", "4", "--turns", "4", "--hours", "0.02", *extra, task="TASK.md", limit=limit)

    @proves("P1")
    def test_a_package_in_steps_ends_as_success(self):
        self.project()
        self.assertEqual(self.work(RIGHT), 0, self.out)
        self.assertEqual(self.statuses(), ["done"] * 3)
        self.assertIn("SUCCESS", self.out)

    @proves("P3", "P5")
    def test_a_later_step_that_breaks_an_earlier_one_is_no_success(self):
        """The third step changes what the first one made, so that its own check passes and the first one's does not."""
        self.project()
        self.asks_first()
        right = self.writes(RIGHT)
        main = "from shop.money import show\nprint('tea 2.50' if show(1) == '1' else 'no')\n"
        both = shell(f"echo 'def show(c): return str(c)' > shop/money.py; printf '%s' {shlex.quote(main)} > main.py")

        def script(n, body):
            if wants_file(body, "main.py") or step_of(body) == 3 and kind(body) == "action":
                return both if kind(body) == "action" else "```\nprint('no')\n```"
            return right(n, body)
        code = self.run_task(script, "--rework", "0", "--effort", "4", "--turns", "4", task="TASK.md")
        self.assertEqual(code, 5, self.out + str(self.state()["steps"]))
        self.assertNotIn("SUCCESS", self.out)
        self.assertEqual(self.statuses(), ["done", "done", "settled"], self.out)
        self.assertEqual(self.text("shop/money.py"), MONEY, self.out)       # the finished work is there again

    @proves("P5")
    def test_a_step_given_up_does_not_stop_the_others_and_the_one_that_needs_it_says_why(self):
        rows = [*PACKAGE, ("help.py", "python3 help.py | grep -qx help")]
        self.project(rows)
        code = self.work({**RIGHT, "shop/stock.py": "def line(:\n", "help.py": "print('help')\n"}, rows=rows)
        self.assertEqual(code, 5, self.out)
        self.assertEqual(self.statuses(), ["done", "settled", "settled", "done"], self.out)
        self.assertIn("FAILED", self.out)
        self.assertIn("shop/stock.py", self.out.split("Step 3: Write main.py")[1])       # it says what it stumbled over

    @proves("P161")
    def test_rework_takes_up_the_failed_steps_only(self):
        self.project()
        self.assertEqual(self.work({**RIGHT, "shop/stock.py": "def line(:\n"}), 5, self.out)
        before = len(self.journal("turn"))
        self.model(self.writes(RIGHT))
        code, out = self.cli("rework", "--rework", "0", *self.options())
        self.assertEqual((code, self.statuses()), (0, ["done"] * 3), out)
        self.assertNotIn(1, [r["step"] for r in self.journal("turn")[before:]], out)

    @proves("P3")
    def test_what_was_broken_by_hand_after_a_success_is_found(self):
        """The same `run` again: a model that can repair it does, one that cannot gets no second SUCCESS."""
        broken = "def show(cents):\n    return cents\n"
        for name, model, code in (("repairs", MONEY, 0), ("cannot", broken, 5)):
            with self.subTest(name):
                self.again()
                for file in RIGHT:
                    (self.root / file).unlink(missing_ok=True)
                self.project()
                self.assertEqual(self.work(RIGHT), 0, self.out)
                self.put("shop/money.py", broken)
                self.model(self.writes({**RIGHT, "shop/money.py": model}))
                got, out = self.cli("run", "--rework", "0", "--effort", "4", "--turns", "4", *self.options())
                self.assertEqual(got, code, out)
                self.assertEqual("SUCCESS" in out, code == 0, out)

    @proves("P161", "P300")
    def test_a_mistake_in_an_early_file_that_the_last_step_shows_is_repaired_by_rework(self):
        """The first step's check says nothing of amounts below zero; the third one does, and the mistake is in the first one's file."""
        rows = [PACKAGE[0], PACKAGE[1], ("main.py", "python3 main.py | grep -qx 'tea -2.50'")]
        signs = "def show(cents):\n    return ('-' if cents < 0 else '') + f'{abs(cents) // 100}.{abs(cents) % 100:02d}'\n"
        files = {**RIGHT, "main.py": "from shop.stock import line\nprint(line('tea', -250))\n"}
        self.project(rows)
        self.assertEqual(self.work(files, rows=rows), 5, self.out)
        self.assertEqual(self.statuses(), ["done", "done", "settled"], self.out)
        self.model(self.writes({**files, "shop/money.py": signs}, rows))
        code, out = self.cli("rework", "--rework", "0", "--effort", "8", *self.options())
        self.assertEqual((code, self.text("shop/money.py")), (0, signs), out)

    @proves("P195", "P630")
    @aside_from("to-the-end")
    def test_a_planned_package_may_have_an_empty_init_and_a_broken_one_is_no_success(self):
        goal = "Build a shop as a package. `python3 main.py` prints the price of tea. want.out is what is printed for `bash try.sh`."
        plan = [("main.py", "Print the price of tea"), ("shop/__init__.py", "Make the folder shop a package"), ("shop/money.py", "Write show"), ("shop/stock.py", "Write line")]
        for name, init, right in (("empty", "", True), ("broken", "def (:\n", False)):
            with self.subTest(name):
                self.again()
                self.put("try.sh", "python3 main.py\n")
                self.put("want.out", "tea 2.50\n")
                files = {"shop/__init__.py": init, "shop/money.py": MONEY, "shop/stock.py": STOCK, "main.py": MAIN}
                for file in files:
                    (self.root / file).unlink(missing_ok=True)
                writes = self.writes(files, [(n, "") for n in files])

                def script(n, body):
                    if kind(body) == "plan":
                        return {"steps": [{"asked": "shop", "file": file, "do": do, "contains": ["def"]} for file, do in plan]}
                    if not right and not (self.root / "shop/money.py").exists():       # in step 1 this model can do no better, not even by a line
                        return {**WRITE, "path": "shop/__init__.py", "content": init} if kind(body) == "action" else f"```\n{init}```"
                    return writes(n, body)
                code = self.run_task(script, "--rework", "0", "--effort", "3", task=goal, check="")
                self.assertEqual((code == 0, "SUCCESS" in self.out), (right, right), self.out)


class Apart(Case):
    """Two programs in one task, and the task shows a command for one of them only."""
    COUNT = "import sys\nprint(len(open(sys.argv[1]).read().strip()))\n"

    def work(self, files):
        self.put("case.in", "abc\n")
        self.put("case.out", "3\n")

        def script(n, body):
            if kind(body) == "plan":
                return {"steps": [{"asked": file, "file": file, "do": "Write " + file, "contains": ["print"]} for file in files]}
            for file in files:
                if wants_file(body, file):
                    return f"```\n{files[file]}```"
            if kind(body) != "action":
                return {"command": "none", "check": "none"}
            may = offered(body).get("write_file", {}).get("path", {}).get("enum", [])
            path = ([p for p in may if p in files and not (self.root / p).exists()] or list(files))[0]
            return {**WRITE, "path": path, "content": files[path]}
        return self.run_task(script, "--rework", "0", "--effort", "2", "--turns", "4", "--hours", "0.5", check="",
                             task="Write two programs in Python. encode.py prints its first argument backwards. count.py prints how many letters are in a file. "
                                  "`python3 count.py case.in` prints what is in case.out.")

    @proves("P922")
    @aside_from("to-the-end")
    def test_a_program_that_the_other_one_does_not_use_is_not_proven_by_it(self):
        self.assertEqual(self.work({"encode.py": "import sys\nprint(sys.argv[1])\n", "count.py": self.COUNT}), 4, self.out)
        self.assertNotIn("SUCCESS", self.out)
        self.assertIn("nothing tested what step 1 made", self.out)

    @proves("P922", "P195")
    @aside_from("to-the-end")
    def test_a_part_that_is_used_through_another_one_is_proven(self):
        files = {"encode.py": "def size(text):\n    return len(text)\n", "between.py": "from encode import size\n",
                 "count.py": "import sys\nfrom between import (\n    size,\n)\nprint(size(open(sys.argv[1]).read().strip()))\n"}
        self.assertEqual(self.work(files), 0, self.out)


class OrderedAway(Case):
    """The task says to delete a file that is there; the plan of the model leaves that out, or has a step for the file."""

    def work(self, files, deletes):
        self.put("case.in", "abc\n")
        self.put("case.out", "3\n")
        self.put("old.py", "x = 1\n")

        def script(n, body):
            if kind(body) == "plan":
                return {"steps": [{"asked": file, "file": file, "do": "Change the file " + file, "contains": ["print"]} for file in files]}
            if wants_file(body, "old.py"):
                return "```\nx = 2\n```"
            if kind(body) not in ("action", "text"):
                return {"command": "none", "check": "none"}
            if kind(body) == "action" and "old.py" in head(body).split("YOUR STEP NOW")[1].split("\n\n")[0]:
                return shell("rm old.py") if deletes else LOOK_AGAIN
            return {**WRITE, "path": "count.py", "content": Apart.COUNT} if kind(body) == "action" else f"```\n{Apart.COUNT}```"
        return self.run_task(script, "--rework", "0", "--effort", "2", "--turns", "4", "--hours", "0.5", check="",
                             task="Write count.py, which prints how many letters are in a file. `python3 count.py case.in` prints what is in case.out. Delete old.py.")

    @proves("P923")
    @aside_from("to-the-end")
    def test_a_file_that_is_to_go_is_deleted_and_not_written(self):
        for files in (["count.py"], ["count.py", "old.py"]):
            with self.subTest(files):
                self.again()
                (self.root / "count.py").unlink(missing_ok=True)
                self.assertEqual(self.work(files, deletes=True), 0, self.out)
                self.assertEqual(self.there("old.py", "count.py"), [False, True], self.out)

    @proves("P923")
    @aside_from("to-the-end")
    def test_a_run_that_leaves_the_file_there_is_no_success(self):
        self.assertEqual(self.work(["count.py"], deletes=False), 5, self.out)
        self.assertEqual(self.text("old.py"), "x = 1\n")
        self.assertNotIn("SUCCESS", self.out)


class NameOfTheTask(Case):
    """The task names the program with its folder, the plan of the model without it."""

    @proves("P924")
    @aside_from("to-the-end")
    def test_the_program_is_made_once_and_where_the_task_wants_it(self):
        self.put("case.in", "abc\n")
        self.put("case.out", "3\n")

        def script(n, body):
            if kind(body) == "plan":
                return {"steps": [{"asked": "the program", "file": "count.py", "do": "Print how many letters there are", "contains": ["print"]}]}
            if kind(body) not in ("action", "text"):
                return {"command": "none", "check": "none"}
            may = offered(body).get("write_file", {}).get("path", {}).get("enum", []) if kind(body) == "action" else []
            return {**WRITE, "path": (may or ["src/count.py"])[0], "content": Apart.COUNT} if kind(body) == "action" else f"```\n{Apart.COUNT}```"
        code = self.run_task(script, "--rework", "0", "--effort", "2", "--turns", "4", "--hours", "0.5", check="",
                             task="Write src/count.py, which prints how many letters are in a file. `python3 src/count.py case.in` prints what is in case.out.")
        self.assertEqual((code, self.there("src/count.py", "count.py")), (0, [True, False]), self.out)
        self.assertEqual(len(self.state()["steps"]), 1, self.out)


class Unplanned(Case):
    """A plan of the model that leaves out the program the task shows a command for."""

    def work(self, python="python3"):
        def script(n, body):
            if kind(body) == "plan":
                return {"steps": [{"asked": "the words", "file": "lexer.py", "do": "splits a sum into its words", "contains": ["split"]}]}
            if wants_file(body):
                return "```\nprint(5)\n```"
            if kind(body) != "action":
                return {"command": "none", "check": "none"}
            may = offered(body).get("write_file", {}).get("path", {}).get("enum", [])
            return {**WRITE, "path": ([p for p in may if not (self.root / p).exists()] or may or ["lexer.py"])[0], "content": "print(5)\n"}
        return self.run_task(script, "--rework", "0", "--effort", "2", "--turns", "4", check="",
                             task="Make a calculator in files of their own. `%s calc.py 2+3` prints 5." % python)

    @proves("P772")
    def test_the_program_that_the_task_starts_has_a_step(self):
        for python in ("python3", "python"):
            with self.subTest(python):
                self.again()
                for name in ("calc.py", "lexer.py"):
                    (self.root / name).unlink(missing_ok=True)
                self.work(python)
                self.assertEqual(self.there("calc.py", "lexer.py"), [True, True], self.out)
                self.assertEqual([r["name"] for r in self.journal("unplanned")], ["calc.py"])

    @proves("P772")
    def test_without_the_rule_the_plan_of_the_model_is_all(self):
        self.env["UNTILDONE_WITHOUT"] = "started-program"
        self.work()
        self.assertEqual(self.there("calc.py", "lexer.py"), [False, True], self.out)


class StandsForOthers(Case):
    """The task shows how the program is started, `site.py SOURCE TARGET`, and the plan of the model takes TARGET for a folder."""

    SITE = "import os, sys\nos.makedirs(sys.argv[2], exist_ok=True)\nopen(sys.argv[2] + '/index.html', 'w').write(open(sys.argv[1] + '/a.md').read())\n"

    def work(self, *planned, task="Write site.py. `python3 site.py SOURCE TARGET` reads the folder SOURCE and writes the page index.html into the folder TARGET. "
                                  "The folder source is an example, and the folder expected has what `python3 site.py source out` writes into the folder out for it."):
        self.put("source/a.md", "hello\n")
        self.put("expected/index.html", "hello\n")

        def script(n, body):
            if kind(body) == "plan":
                return {"steps": [{"asked": name, "file": name, "do": "It holds what the task says", "contains": ["hello"]} for name in ("site.py", *planned)]}
            may = offered(body).get("write_file", {}).get("path", {}).get("enum", []) if kind(body) == "action" else []
            path = next((p for p in may if not (self.root / p).exists()), "site.py")
            if kind(body) == "action":
                return {**WRITE, "path": path, "content": self.SITE if path.endswith(".py") else "hello\n"}
            return f"```\n{self.SITE if wants_file(body, 'site.py') else 'hello'}\n```" if wants_file(body) else {"command": "none", "check": "none"}
        return self.run_task(script, "--rework", "0", "--effort", "2", "--turns", "4", check="", task=task)

    @proves("P1060")
    @aside_from("to-the-end")
    def test_a_place_in_the_command_of_the_task_is_no_folder_to_write(self):
        """Real: TARGET/NAME.html and TARGET/index.html were written, lay in the finished project, and a right program was UNPROVEN for them."""
        self.assertEqual(self.work("TARGET/NAME.html", "TARGET/index.html"), 0, self.out)
        self.assertEqual((len(self.state()["steps"]), self.there("TARGET", "out/index.html")), (1, [False, True]), self.out)
        self.assertEqual([r["name"] for r in self.journal("not_a_file")], ["TARGET/NAME.html", "TARGET/index.html"])

    @proves("P1060")
    @aside_from("to-the-end", "plan-places")
    def test_without_the_rule_the_places_are_written(self):
        self.assertEqual(self.work("TARGET/index.html"), 4, self.out)
        self.assertEqual(self.there("TARGET/index.html"), [True])

    @proves("P1060")
    @aside_from("to-the-end")
    def test_what_is_there_or_ordered_or_no_place_stays_in_the_plan(self):
        """A folder of the person with that name, a file that the task orders, and a name in capitals that no command has."""
        self.put("TARGET/old.html", "old\n")
        self.work("TARGET/index.html")
        self.assertEqual(self.there("TARGET/index.html"), [True], self.out)
        self.again()
        self.work("README.md", "NOTES.md", task="Write site.py and README.md. `python3 site.py README FOLDER` writes a page into the folder FOLDER. Say in NOTES.md what it does.")
        self.assertEqual([s["text"].split()[1].rstrip(".:") for s in self.state()["steps"]], ["site.py", "README.md", "NOTES.md"], self.out)


class TakenAway(Case):
    """A file that one step made, and that the person wants gone, or under another name, afterwards."""

    def does(self, command):
        """Each file is written as its step says; the step that takes b.txt away runs the command, once, and looks after that."""
        def script(n, body):
            if wants_file(body):
                return "```\nx\n```"
            if kind(body) != "action":
                return "no test" if kind(body) == "text" else {"command": "none", "check": "none"}
            may = [p for p in offered(body).get("write_file", {}).get("path", {}).get("enum", []) if p in ("b.txt", "c.txt") and not (self.root / p).exists()]
            if step_of(body) < 3 and may:
                return {**WRITE, "path": may[0], "content": "x\n"}
            return shell(command) if (self.root / "b.txt").exists() else LOOK_AGAIN
        return script

    @proves("P161", "P1061")
    def test_what_the_person_wants_gone_stays_gone(self):
        """Real: two files that nobody wanted. They were deleted as told, that "broke" the steps that had made them, they came back, FAILED."""
        self.steps("make c.txt\nmake b.txt")
        self.assertEqual(self.run_task(self.does("true"), "--rework", "0", task="TASK.md"), 4, self.out)
        self.model(self.does("rm b.txt"))
        self.assertEqual(self.cli("rework", "Delete b.txt.", *self.options("--effort", "2", "--rework", "0"))[0], 4, self.out)
        self.assertEqual((self.there("b.txt", "c.txt"), self.journal("broke")), ([False, True], []), self.out)
        self.assertEqual([s["status"] for s in self.state()["steps"]], ["done"] * 3, self.out)

    @proves("P1061")
    def test_a_later_step_may_take_away_what_an_earlier_one_made(self):
        for last, command, there in (("Delete b.txt", "rm b.txt", [False, False]), ("Rename b.txt to d.txt", "mv b.txt d.txt", [False, True])):
            with self.subTest(last):
                self.again()
                for name in ("b.txt", "c.txt", "d.txt"):
                    (self.root / name).unlink(missing_ok=True)
                self.steps(f"make c.txt\nmake b.txt\n{last}")
                self.assertEqual(self.run_task(self.does(command), "--rework", "0", "--effort", "2", task="TASK.md"), 4, self.out)
                self.assertEqual((self.there("b.txt", "d.txt"), self.journal("broke") + self.journal("regressed")), (there, []), self.out)

    @proves("P1061")
    def test_a_file_that_nobody_wanted_gone_comes_back(self):
        self.steps("make c.txt\nmake b.txt")
        self.assertEqual(self.run_task(self.does("true"), "--rework", "0", task="TASK.md"), 4, self.out)
        self.model(self.does("rm b.txt c.txt"))
        self.cli("rework", "Delete b.txt.", *self.options("--effort", "2", "--rework", "0"))
        self.assertEqual(self.there("c.txt"), [True], self.out)
        self.assertTrue(self.journal("broke"), self.out)

    @proves("P1061")
    @aside_from("taken-away")
    def test_without_the_rule_it_is_put_back(self):
        self.steps("make c.txt\nmake b.txt\nDelete b.txt")
        self.assertEqual(self.run_task(self.does("rm b.txt"), "--rework", "0", "--effort", "2", task="TASK.md"), 5, self.out)
