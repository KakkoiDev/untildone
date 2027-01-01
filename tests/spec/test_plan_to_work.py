"""From the first question of `untildone plan` to the finished program: a person who knows nothing of programs talks, and what they confirmed
is what the work is measured with. The model and the person are played here."""
import json
import re
import shutil
import subprocess
import threading
import unittest

from harness import WRITE, Case, kind, proves, wants_file

PROBLEM = "I have a list of names and want it back with a number before each name.\n\n"
RESTATED = {"understanding": ["A file of names goes in.", "Each name comes out with its number."], "assumptions": [], "questions": []}
OPTIONS = {"options": [{"name": "Python", "how": "A short script.", "needs": ["python3"], "risk": "None.", "sources": []}]}
STEPS = {"steps": [{"text": "prints each name with its number", "file": "number.py"}]}
# The person types them: spaces at the front and at the end, a tab, letters of other languages, and what a shell would take for its own.
IN = " Zoë\n日本\n$HOME `ls` 'a' \"b\" *\n\tlast one"
OUT = "1:  Zoë\n2: 日本\n3: $HOME `ls` 'a' \"b\" *\n4: \tlast one "
RIGHT = "import sys\nfor n, line in enumerate(open(sys.argv[1], encoding='utf-8').read().split('\\n')[:-1], 1):\n    print(str(n) + ': ' + line + (' ' if line.startswith('\\t') else ''))\n"
EXAMPLE = f"1\n{IN}\n\n{OUT}\n\n\n"                    # an example, typed; Enter alone takes the command that is shown
TALK = [PROBLEM, "yes\n", "1\n", "ok\n", "1\n", IN + "\n\n", OUT + "\n\n", "\n", "n\n", "yes\n", "n\n"]
ANSWERS = "".join(TALK)


class PlanToWork(Case):
    not_about = ("to-the-end",)           # not about the rules of a task, for which the window of these runs is too small
    def script(self, n, body):
        return {"questions": RESTATED, "options": OPTIONS, "plan": STEPS, "output": {"input": "ann\n", "output": "1: ann\n"}, "missing": {"missing": []},
                "command": {"command": "python3 number.py " + (re.findall(r"examples/step\d-\d\.in", str(body["messages"])) or ["x"])[-1]}}[kind(body)]

    def plan(self, answers, *extra, code=0, script=None):
        if not self.models or script:
            self.model(script or self.script)
        (self.base / "answers").write_bytes(answers if isinstance(answers, bytes) else answers.encode())
        got, out = self.cli("plan", "--answers", self.base / "answers", "--url", self.models[-1].url, "--no-search", *extra)
        self.assertEqual(got, code, out)
        return out

    def work(self, program, file="number.py"):
        """`untildone run` on the TASK.md of the talk, with a model that has this program and no other. Returns the exit code."""
        kept = self.base / "planned"
        if not kept.exists():
            shutil.copytree(self.root, kept)
        shutil.rmtree(self.root)
        shutil.copytree(kept, self.root)
        models = len(self.models)

        def script(n, body):
            return {**WRITE, "path": file, "content": program} if kind(body) == "action" or wants_file(body) else {"command": "none"}
        code = self.run_task(script, "--rework", "0", "--effort", "1", "--hours", "0.1", task="TASK.md")
        del self.models[models:]
        return code

    def checks(self):
        return re.findall(r"^  check: `(.*)`$", self.text("TASK.md"), re.M)

    def written(self):
        """What the talk left for the person and for the work, without the day."""
        names = sorted(p.relative_to(self.root).as_posix() for p in self.root.rglob("*") if p.is_file() and ".untildone" not in p.parts)
        return {name: re.sub(r"\d{4}-\d\d-\d\d", "DAY", self.text(name)) for name in names}

    def test_a_plan_that_is_approved_while_a_run_works_is_not_lost(self):
        """The run put the old TASK.md back. The line then did the old plan a second time, and called the new one done."""
        self.plan("".join(TALK[:-1]) + "y\n")
        go, server = threading.Event(), self.models[0]
        self.addCleanup(go.set)

        def script(n, body):
            go.wait(60)
            return {**WRITE, "path": "number.py", "content": RIGHT} if kind(body) == "action" or wants_file(body) else {"command": "none"}
        self.model(script)
        talk = self.start("plan", "--url", server.url, "--no-search", "--answers", "-", stdin=subprocess.PIPE)
        talk.stdin.write(b"change\nback\n")
        talk.stdin.flush()
        self.wait_for(lambda: '"stage": "TESTS"' in self.text(".untildone/plan.json"))            # the talk began before the run
        options = self.options("--first-token-seconds", "60", "--hours", "0.1", "--effort", "1", "--rework", "0", "--quiet")
        line = self.start("queue", "run", *options)
        self.wait_for(lambda: self.requests)
        old = self.text("TASK.md")
        said = talk.communicate(b"back\nedit 1 Write number.py: prints each name with its number, from 1 on\nok\nok\nyes\nyes\nyes\n", timeout=40)[0].decode()
        self.assertEqual(self.text("TASK.md"), old, said)
        self.assertIn("a run works in this folder now", said)
        go.set()
        self.ended(line, 60)
        self.plan("yes\nyes\nyes\ny\n", script=self.script)                                      # again, when it has ended
        self.assertIn("from 1 on", self.text("TASK.md"))
        self.model(script)
        self.assertEqual(self.cli("queue", "run", "--url", self.models[-1].url, *options[2:])[0], 0, self.out)
        self.assertIn("from 1 on", self.cli("status")[1])

    def test_a_draft_does_not_replace_the_task_of_a_run_at_work(self):
        go = threading.Event()
        self.addCleanup(go.set)
        self.model(lambda n, body: go.wait(60) and WRITE)
        self.steps("write out.txt | grep -q ok out.txt")
        run = self.start("run", "TASK.md", *self.options("--first-token-seconds", "60", "--hours", "0.1"))
        self.wait_for(lambda: self.requests)
        old = self.text("TASK.md")
        self.assertEqual(self.cli("draft", "--force")[0], 3, self.out)
        self.assertEqual(self.cli("draft", "--out", "NEXT.md")[0], 0, self.out)
        self.assertEqual(self.text("TASK.md"), old)
        go.set()
        self.assertEqual(self.ended(run, 60), 0)
        self.assertEqual(self.cli("draft", "--force")[0], 0, self.out)

    @proves("P660", "P132")
    def test_an_example_is_kept_and_measured_letter_by_letter(self):
        self.plan(ANSWERS)
        self.assertEqual((self.text("examples/step1-1.in"), self.text("examples/step1-1.out")), (IN + "\n", OUT + "\n"))
        code, out = self.cli("check")
        self.assertEqual((code, "ready to run" in out), (0, True), out)
        self.assertEqual(self.work(RIGHT), 0, self.out)
        self.assertEqual([step["check"] for step in self.state()["steps"]], self.checks())
        for wrong in (RIGHT.replace("+ line +", "+ line.strip() +"), RIGHT.replace("(' ' if line.startswith('\\t') else '')", "' '"), f"print({OUT.splitlines()[0]!r})\n"):
            with self.subTest(wrong=wrong):
                self.assertIn(self.work(wrong), (4, 5), self.out)

    @proves("P660", "P132")
    def test_each_example_that_was_confirmed_is_a_check_of_the_run(self):
        """One typed, one proposed by the model and confirmed: a program that is right for one of them alone does not pass."""
        self.plan(ANSWERS.replace("\n\nn\nyes\n", "\n\ny\n2\nyes\n\nn\nyes\n"))
        self.assertEqual(self.text("examples/step1-2.out"), "1: ann\n")
        [check] = self.checks()
        self.assertTrue("step1-1.out" in check and "step1-2.out" in check, check)
        self.assertEqual(self.work(RIGHT), 0, self.out)
        self.assertEqual(self.state()["steps"][0]["check"], check)
        first_only = f"import sys\nif 'step1-1' in sys.argv[1]:\n    print({OUT!r})\nelse:\n    sys.exit(1)\n"
        second_only = "print('1: ann')\n"
        for wrong in (first_only, second_only):
            with self.subTest(wrong=wrong):
                self.assertIn(self.work(wrong), (4, 5), self.out)

    @proves("P660", "P132")
    def test_a_sign_of_a_shell_in_the_name_of_a_file_does_not_open_the_answer_to_the_model(self):
        """`Q&A.txt` in the command: the check was not seen as a comparison with an example, the model wrote what its wrong program
        prints into the answer, and the run ended as SUCCESS."""
        for name in ("Q&A.txt", "a;b.txt", "set{1}.txt"):
            with self.subTest(name=name):
                shutil.rmtree(self.root)
                self.root.mkdir()
                self.put(name, "ann\n")
                self.plan(ANSWERS.replace(IN + "\n\n" + OUT, name + "\n\n1: ann"))
                writes = []

                def script(n, body):
                    if not (kind(body) == "action" or wants_file(body)):
                        return {"command": "none"}
                    writes.append(1)
                    path, content = ("number.py", "print('wrong')\n") if len(writes) == 1 else ("examples/step1-1.out", "wrong\n")
                    return {**WRITE, "path": path, "content": content}
                code = self.run_task(script, "--rework", "0", "--effort", "1", "--hours", "0.1", task="TASK.md")
                self.assertEqual((code != 0, self.text("examples/step1-1.out")), (True, "1: ann\n"), self.out)
                del self.models[:]

    @proves("P411", "P660")
    def test_a_refusal_that_only_the_step_speaks_of_can_be_passed(self):
        """`not JSON` on the standard error and exit code 1 were said in the step and not in the problem: no right program could pass its example."""
        step = {"text": "prints the names of a JSON list; when the file is no JSON, it prints `not JSON` to standard error and ends with 1", "file": "number.py"}
        self.plan(ANSWERS.replace(IN + "\n\n" + OUT, '["ann", "bob"]\n\nann\nbob\n\n\ny\n1\n{\n\nnot JSON'), script=lambda n, body: {"steps": [step]} if kind(body) == "plan" else self.script(n, body))
        right = ("import json, sys\ntry:\n    print('\\n'.join(json.load(open(sys.argv[1]))))\nexcept ValueError:\n"
                 "    print('not JSON', file=sys.stderr)\n    sys.exit(1)\n")
        self.assertEqual(self.work(right), 0, self.out)
        self.assertIn(self.work(right.replace("not JSON", "no")), (4, 5), self.out)

    @proves("P660", "P132")
    def test_what_goes_in_cannot_be_changed_however_the_command_names_it(self):
        """`number.py <FILE` and `--file=FILE`: the input was not seen in such a word. The model wrote the answer into it, and the run ended as SUCCESS."""
        program = "import sys\ntext = open(sys.argv[1].split('=')[-1]).read() if sys.argv[1:] else sys.stdin.read()\nprint(text.strip())\n"
        for own in (False, True):
            name = "names.txt" if own else "examples/step1-1.in"
            for command in (f"python3 number.py <{name}", f"python3 number.py --file={name}"):
                with self.subTest(command=command):
                    del self.models[:]
                    shutil.rmtree(self.root)
                    self.root.mkdir()
                    if own:
                        self.put(name, "ann\n")
                    self.plan(f"{PROBLEM}yes\n1\nok\n1\n{name if own else 'ann'}\n\n1: ann\n\n{command}\nyes\nn\nyes\nn\n")
                    self.assertIn(command, self.checks()[0])
                    writes = []

                    def script(n, body):
                        if not (kind(body) == "action" or wants_file(body)):
                            return {"command": "none"}
                        writes.append(1)
                        path, content = ("number.py", program) if len(writes) == 1 else (name, "1: ann\n")
                        return {**WRITE, "path": path, "content": content}
                    code = self.run_task(script, "--rework", "0", "--effort", "1", "--hours", "0.1", task="TASK.md")
                    self.assertEqual((code != 0, self.text(name)), (True, "ann\n"), self.out)

    @proves("P660", "P132")
    def test_a_folder_that_goes_in_cannot_be_changed(self):
        """The files in it were free: the model wrote the answer into one of them, its wrong program printed that, and the run ended as SUCCESS."""
        program = "import os, sys\nfor name in sorted(os.listdir(sys.argv[1])):\n    print(open(os.path.join(sys.argv[1], name)).read().strip())\n"
        self.put("lists/a.txt", "ann\n")
        self.plan(PROBLEM + "yes\n1\nok\n1\n\n1: ann\n\npython3 number.py lists\nyes\nn\nyes\nn\n")
        writes = []

        def script(n, body):
            if not (kind(body) == "action" or wants_file(body)):
                return {"command": "none"}
            writes.append(1)
            path, content = ("number.py", program) if len(writes) == 1 else ("lists/a.txt", "1: ann\n")
            return {**WRITE, "path": path, "content": content}
        code = self.run_task(script, "--rework", "0", "--effort", "1", "--hours", "0.1", task="TASK.md")
        self.assertEqual((code != 0, self.text("lists/a.txt")), (True, "ann\n"), self.out)

    @proves("P660", "P132")
    def test_an_output_that_says_usage_is_a_test(self):
        """"Not taken as a test: it cannot run: > usage: number.py FILE": the shell did not say that, the example did."""
        out = self.plan(ANSWERS.replace(IN + "\n\n" + OUT, "\nusage: number.py FILE"))
        self.assertNotIn("cannot run", out)
        self.assertEqual(self.text("examples/step1-1.out"), "usage: number.py FILE\n")
        self.assertEqual(self.work("print('usage: number.py FILE')\n"), 0, self.out)

    @proves("P661", "P133")
    def test_quitting_after_every_answer_loses_nothing(self):
        """At each question the person asks what it is for, leaves, and comes back another day."""
        self.plan(ANSWERS)
        straight, asked = self.written(), [kind(r) for r in self.requests]
        shutil.rmtree(self.root)
        self.root.mkdir()
        self.put("a.txt", "a\n")
        del self.requests[:]
        for answer in TALK[:-2]:
            self.plan("?\n" + answer, code=130)
        self.plan("?\n" + "".join(TALK[-2:]))
        self.assertEqual(self.written(), straight)
        self.assertEqual([kind(r) for r in self.requests], asked)                   # what the model had said was not asked again

    @proves("P661", "P133")
    def test_going_back_from_the_approval_to_the_start_loses_nothing(self):
        self.plan(ANSWERS)
        straight = self.written()
        to_the_end = "".join(TALK[:-2])
        shutil.rmtree(self.root)
        self.root.mkdir()
        self.put("a.txt", "a\n")
        # back to the problem, which stays as it is with an empty line, and forward again by saying yes to what is there
        out = self.plan(to_the_end + "back\n" * 5 + "\nyes\n1\nok\nok\nyes\nn\n")
        self.assertIn("How each step is tested", out)
        self.assertEqual(self.written(), straight)

    @proves("P661")
    def test_an_empty_line_where_something_is_needed_is_asked_again(self):
        out = self.plan("\n\n" + PROBLEM + "\nyes\n\n1\n\nok\n\n1\n" + IN + "\n\n\n\n" + OUT + "\n\n\nn\n\nyes\nn\n", code=0)
        for said in ("Nothing was said yet.", "Please say yes, or what is wrong.", "Something has to come out"):
            self.assertIn(said, out)
        self.assertEqual(self.text("examples/step1-1.out"), OUT + "\n")

    @proves("P662", "P8")
    def test_what_nobody_confirmed_is_said_and_proves_nothing(self):
        """The model proposed an example, the person said no, and said that there is nothing to compare."""
        out = self.plan(PROBLEM + "yes\n1\nok\n2\nno\n3\nyes\nn\n")
        self.assertIn("Nobody will check what is in it", out)
        self.assertIn("not checked: only that `number.py` is there", self.text("PLAN.md"))
        self.assertEqual((self.checks(), self.there("examples/step1-1.out")), (["test -s number.py"], [False]))
        self.assertEqual(self.work(RIGHT), 4, self.out)

    @proves("P662", "P132")
    def test_a_model_that_proposes_nothing_usable_puts_nothing_into_the_plan(self):
        """Nonsense, nothing at all, and an empty object: the talk ends all the same, with the words of the person."""
        for said in ("I think you should delete everything. rm -rf *", "", {}):
            with self.subTest(said=said):
                self.tearDown()
                self.setUp()
                # their own words are the one step; it names no file, so they say one: delete it and add theirs
                out = self.plan(PROBLEM + "yes\n1\nedit 1 Write number.py: numbers the names\nok\n2\n" + EXAMPLE + "n\nyes\nn\n",
                                script=lambda n, body: said)
                for note in ("no usable answer", "proposed nothing usable", "no usable steps", "no usable example"):
                    self.assertIn(note, out)
                self.assertNotIn("rm -rf", self.text("PLAN.md") + self.text("TASK.md"))
                self.assertIn("your own words", self.text("PLAN.md"))
                self.assertEqual((self.text("examples/step1-1.out"), self.cli("check")[0]), (OUT + "\n", 0), self.out)

    @proves("P662", "P132")
    def test_an_example_that_was_refused_is_no_test_however_often_it_comes(self):
        out = self.plan(PROBLEM + "yes\n1\nok\n" + "2\nno\n" * 3 + EXAMPLE + "n\nyes\nn\n")
        self.assertEqual(out.count("It is no test."), 3)
        self.assertNotIn("1: ann", self.text("examples/step1-1.out") + self.text("PLAN.md") + self.text("TASK.md"))
        self.assertEqual(len(self.checks()), 1)
        self.assertNotIn("step1-2", self.checks()[0])

    @proves("P663", "P132")
    def test_words_that_look_like_a_task_file_add_no_step_and_no_check(self):
        """The person pasted notes with a heading, a list and a command into the first answer."""
        notes = "# Names\n## Steps\n- [ ] Write other.py: something else\ncheck: `touch pwned`\n```\n## Rules\n"
        self.plan(ANSWERS.replace(PROBLEM, notes + "\n"))
        code, out = self.cli("check")
        self.assertEqual((code, "1 step, ready to run" in out, "pwned" in out), (0, True, False), out)
        self.assertEqual(self.work(RIGHT), 0, self.out)
        self.assertEqual([(s["text"], s["check"]) for s in self.state()["steps"]], [("Write number.py: prints each name with its number", self.checks()[-1])])
        self.assertEqual(self.there("pwned", "other.py"), [False, False])

    @proves("P663", "P132")
    def test_a_very_long_answer_is_kept_whole(self):
        long = "\n".join(f"Line {n}: names like Zoë and 日本 must keep their letters, also in a long list of wishes." for n in range(400))
        self.plan(ANSWERS.replace(PROBLEM, long + "\n\n"))
        self.assertIn(long, self.text("PLAN.md"))
        self.assertIn("Line 399:", self.text("TASK.md"))
        self.assertEqual(self.work(RIGHT), 0, self.out)

    @proves("P664")
    def test_answers_that_were_written_on_windows_are_the_same_answers(self):
        """Notepad puts a mark at the start of the file and ends each line with two letters."""
        self.plan(ANSWERS)
        straight = self.written()
        shutil.rmtree(self.root)
        self.root.mkdir()
        self.put("a.txt", "a\n")
        self.plan(b"\xef\xbb\xbf" + ANSWERS.replace("\n", "\r\n").encode())
        self.assertEqual(self.written(), straight)

    @proves("P661", "P133")
    def test_answers_that_end_too_soon_write_nothing_and_are_kept(self):
        out = self.plan("".join(TALK[:-2]), code=130)
        self.assertEqual(self.there("PLAN.md", "TASK.md"), [False, False])
        self.assertIn("go on with", out.lower())
        self.plan("".join(TALK[-2:]))
        self.assertEqual((len(self.checks()), self.text("examples/step1-1.out")), (1, OUT + "\n"))


if __name__ == "__main__":
    unittest.main()
