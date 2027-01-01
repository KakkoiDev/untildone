"""The report at the end of a run, and everything else that tells how it ended, say the same and say what is true.

One table of endings (ENDINGS): each is run once, and then the report, its first line, the exit code, report.txt, `status`, `status --json`
and `log` are held against each other. The other tests hold the names of files, the reasons, the commands and the texts against what is there.
"""
import json
import re
import shlex
import signal
import subprocess
import sys
import unittest

import test_people
from harness import WRITE, Case, aside_from, kind, proves, shell, wants_file

GOAL, CHECK = "make out.txt say ok", "grep -q ok out.txt"
NO_SERVER = "http://127.0.0.1:9/v1"
right = lambda n, body: WRITE
idle = lambda n, body: shell("ls")
wrong = lambda n, body: {**WRITE, "content": f"no {n}\n"}

# name: (exit code, word, status, what the first line says, how it is made)
ENDINGS = {
    "success": (0, "SUCCESS", "done", "every check passes", dict(script=right)),
    "a_ticked_step": (4, "UNPROVEN", "done", "nothing tested what step 1 made", dict(script=right, steps="- [x] mine\n- [ ] make out.txt\n  check: `grep -q ok out.txt`\n")),
    "a_check_that_does_not_pass": (5, "FAILED", "finished", "step 1 does not pass its check", dict(script=wrong)),
    "nothing_made": (5, "FAILED", "finished", "step 1 does not pass its check", dict(script=idle)),
    "one_of_two_steps": (5, "FAILED", "finished", "step 2 does not pass its check",
                         dict(script=right, steps="- [ ] make out.txt\n  check: `grep -q ok out.txt`\n- [ ] make out.txt better\n  check: `grep -q better out.txt`\n")),
    "a_program_that_is_not_installed": (5, "FAILED", "finished", "step 1 does not pass its check", dict(script=right, check="no-such-program-xyz out.txt")),
    "out_of_tries": (2, "FAILED", "incomplete", "(--attempts 1) were used", dict(script=idle, extra=("--attempts", "1", "--turns", "3", "--effort", "30"))),
    "out_of_time": (2, "FAILED", "incomplete", "(--hours) ran out before step 1", dict(script=lambda n, body: ("hang",), extra=("--hours", "0.0008"))),
    "no_server": (2, "FAILED", "incomplete", "the model server was not working", dict(script=None, extra=("--url", NO_SERVER, "--hours", "0.0005"))),
    "interrupted": (130, "", "running", "stopped: 0/1 steps", dict(script=lambda n, body: ("hang",), interrupt=True)),
    "could_not_start": (3, "", "not started", "not started: 0/1 steps", dict(script=right, server=dict(key="secret"))),
}

# names of fields and of rules, which nobody who reads a report knows
INNER = r"check_from|last_check|no_work|not_compared|same_always|look_skipped|turn-time|first-token|\bno_action\b|\bsettled\b"


class Same(Case):
    def end(self, script, steps="", check=CHECK, extra=(), interrupt=False, server=None):
        """One run. Returns (exit code, what it printed)."""
        if steps:
            self.put("TASK.md", f"# {GOAL}\n\n## Steps\n{steps}")
        task = ["TASK.md"] if steps else [GOAL, "--check", check]
        model = self.model(script or right, **(server or {}))
        words = ["run", *task, *self.options("--effort", "2", "--rework", "0", *extra)]
        if not interrupt:
            return self.cli(*words, limit=120)
        proc = self.start(*words, "--first-token-seconds", "60", "--turn-seconds", "90")
        self.wait_for(lambda: model.requests, why="the model was not asked")
        proc.send_signal(signal.SIGINT)
        return proc.wait(60), proc.communicate()[0].decode()

    def told(self, name):
        code, word, status, says, how = ENDINGS[name]
        got, out = self.end(**how)
        self.assertEqual(got, code, out)
        report = self.two("status")
        first = report.splitlines()[0]
        self.assertTrue(first.startswith(word + ":") if word else not re.match("SUCCESS|UNPROVEN|FAILED", first), report)
        self.assertIn(says, report)
        machine = json.loads(self.two("status", "--json"))
        self.assertEqual((machine["verdict"], machine["status"], machine["active"]), (word, status, False), report)
        shown = "stopped" if status == "running" else status                                   # nobody works on it any more
        self.assertRegex(report, rf"(?m)^{shown}(, not proven)?: \d+/\d+ steps, \d+ turns?\b")
        self.assertEqual("not proven:" in report, word == "UNPROVEN")
        self.assertEqual("WHAT WENT WRONG" in report, word == "FAILED")
        self.assertNotRegex(report, INNER)
        if code not in (3, 130):                                                                   # the run ended, and left its report
            self.assertIn(report, out)
            self.assertEqual((self.root / ".untildone/report.txt").read_text("utf-8"), report)
            self.assertEqual(json.loads(self.two("log", "--json", "--last", "1"))["status"], status)
        elif code == 130:
            self.assertIn(report, out)
            self.assertIn("interrupted", self.two("log", "--last", "1"))

    def two(self, *args):
        """What a command prints, without its hints; it must succeed."""
        done = subprocess.run([*self.bin, *args], cwd=self.root, env=self.env, stdin=subprocess.DEVNULL, capture_output=True, text=True, timeout=60)
        self.assertEqual(done.returncode, 0, (args, done.stdout, done.stderr))
        return done.stdout


for name in ENDINGS:
    def test(self, name=name):
        self.told(name)
    test.__name__ = test.__qualname__ = "test_all_say_the_same_of_" + name
    setattr(Same, test.__name__, proves("P671", "P160", "P57", "P103")(test))


class Line(Case):
    terminal = test_people.People.terminal

    def line(self, *folders):
        """`queue add` for each (folder, script, task arguments), one run of the line. Returns {folder: the row of `queue --json`}."""
        rows = {}
        for folder, script, task in folders:
            (self.base / folder).mkdir()
            (self.base / folder / "TASK.md").write_text(f"# {GOAL}\n\n## Steps\n{task}", "utf-8")
            model = self.model(script)
            self.cli("queue", "add", self.base / folder / "TASK.md")
            self.cli("queue", "run", "--url", model.url, "--hours", "0.03", "--effort", "2", "--rework", "0", "--first-token-seconds", "5", limit=90)
            rows[folder] = json.loads(self.cli("queue", "--json")[1])[-1]
            report = (self.base / folder / ".untildone/report.txt").read_text("utf-8")
            rows[folder]["word"] = report.split(":")[0]
        return rows

    @proves("P672", "P58")
    def test_the_line_says_what_the_report_says(self):
        step = "- [ ] make out.txt\n  check: `{}`\n"

        def only_there(n, body):                                        # the model writes a check that only looks whether the file is there
            if "command" in json.dumps(body.get("response_format", {})) and "check" in body["response_format"]["json_schema"]["schema"].get("required", []):
                return {"check": "test -f out.txt"}
            return WRITE
        rows = self.line(("good", right, step.format("grep -q ok out.txt")), ("bad", wrong, step.format("grep -q ok out.txt")),
                         ("weak", only_there, "- [ ] make out.txt\n"))
        said = {folder: (row["word"], row["result"]) for folder, row in rows.items()}
        self.assertEqual(said["good"], ("SUCCESS", "done, every check passed"))
        self.assertEqual(said["bad"], ("FAILED", "finished, some checks do not pass"))
        self.assertEqual(said["weak"][0], "UNPROVEN", said)
        self.assertNotIn("without a check", said["weak"][1])            # it has one, which tests nothing: the report says so
        self.assertIn("not tested", said["weak"][1])

    @proves("P670")
    def test_no_command_in_a_hint_is_one_that_must_not_be_typed_as_it_stands(self):
        """`untildone run TASK --fresh` was named. Typed so, it put the records of the task away and began one with the goal "TASK"."""
        self.model(wrong)
        seen = self.terminal("run", GOAL, "--check", CHECK, *self.options("--effort", "2", "--rework", "0"), code=5, limit=60)
        seen += self.terminal("status")
        self.assertIn("--fresh", seen)
        self.assertNotRegex(seen, r"untildone run TASK(?!\.md)")


class Typed(Case):
    def commands(self, report):
        """The commands of a report, as a person types them: the words in capitals filled in."""
        for line in report.splitlines():
            found = re.search(r"(?:^|  )(untildone (?:run|rework|status|log)\b.*)$", line)
            if found:
                yield shlex.split(found[1].replace("--step N", "--step 1").replace('"COMMAND"', shlex.quote(CHECK))
                                  .replace('"what should be different"', '"it must say ok"'))[1:]

    @proves("P670")
    def test_every_command_of_a_failed_report_works_from_outside_the_folder(self):
        model_is_right = []
        self.model(lambda n, body: WRITE if model_is_right else {**WRITE, "content": f"no {n}\n"})
        code, _ = self.cli("run", GOAL, "--check", CHECK, "--dir", self.root, *self.options("--effort", "2", "--rework", "0"), cwd=self.base)
        self.assertEqual(code, 5, self.out)
        _, report = self.cli("status", "--dir", self.root, cwd=self.base)
        named = list(self.commands(report))
        self.assertGreaterEqual(len(named), 3, report)
        model_is_right.append(True)
        records = self.base / "records"
        (self.root / ".untildone").rename(records)
        for words in named:
            with self.subTest(words=words):
                self.assertIn("--dir", words)
                subprocess.run(["rm", "-rf", self.root / ".untildone"])
                subprocess.run(["cp", "-R", records, self.root / ".untildone"])
                self.put("out.txt", "no\n")
                code, out = self.cli(*words, "--hours", "0.02", cwd=self.base)
                self.assertEqual(code, 0, out)


class Files(Case):
    @proves("P671", "P122", "P46")
    def test_the_new_and_the_changed_files_are_exactly_those(self):
        for name in ("keep.txt", "same.txt", "gone.txt", "sub/deep.txt"):
            self.put(name, "as before\n")
        does = "mkdir -p new && echo 1 > new/one.txt && echo 2 > two.txt && echo x >> keep.txt && echo 'as before' > same.txt && rm gone.txt && echo x >> sub/deep.txt && echo t > tmp.x && rm tmp.x"
        self.asks_first()
        self.assertEqual(self.run_task(lambda n, body: shell(does) if n == 0 else WRITE), 0, self.out)
        new = re.search(r"(?m)^  new files: (.*)$", self.out)[1].split(", ")
        changed = re.search(r"(?m)^  existing files changed: (.*) \(as they were", self.out)[1].split(", ")
        self.assertEqual((sorted(new), sorted(changed)), (["new/one.txt", "out.txt", "two.txt"], ["gone.txt", "keep.txt", "sub/deep.txt"]), self.out)
        self.assertEqual(sorted(json.loads(self.cli("status", "--json")[1])["changed"]), sorted(changed))

    @proves("P671", "P253")
    def test_what_an_earlier_run_put_back_is_not_said_of_this_one(self):
        """The person changed the test again, as the report had told them to, and the next report told them so once more: "this run did not see it"."""
        self.steps("write out.txt | bash tests/check.sh")
        self.put("tests/check.sh", "grep -q ok out.txt\n")
        other, done = "grep -q ok out.txt && test -f a.txt\n", []

        def script(n, body):
            if not done:
                done.append(self.put("tests/check.sh", other))
            return WRITE
        self.model(script)
        self.assertEqual(self.cli("run", "TASK.md", *self.options())[0], 0, self.out)
        self.assertIn("changed during the run and put back: tests/check.sh", self.out)
        self.put("tests/check.sh", other)
        self.assertEqual(self.cli("run", *self.options())[0], 0, self.out)
        self.assertEqual(self.text("tests/check.sh"), other)
        self.assertNotIn("put back", self.out)


class Words(Case):
    @proves("P673", "P22")
    def test_a_reply_that_was_cut_is_told_in_words(self):
        self.asks_first()
        self.assertEqual(self.run_task(lambda n, body: ("ponder",) if n < 1 else WRITE, "--think", "on", "--turn-seconds", "3"), 0, self.out)
        self.assertEqual([r["cut"] for r in self.journal("no_action")], ["turn-time"], self.out)
        self.assertIn("1 reply cut (took too long)", self.out)
        self.assertNotIn("turn-time", self.out)

    @proves("P673", "P160")
    def test_a_weak_check_alone_is_not_called_these(self):
        self.assertEqual(self.run_task(right, check="test -f out.txt"), 0, self.out)
        self.assertIn("(1). Look", self.out)
        self.assertNotIn("Look at these", self.out)

    @proves("P673", "P226")
    @unittest.skipIf(sys.version_info < (3, 12), "the lines that a check runs are noted with Python 3.12 or later")
    @aside_from("to-the-end")
    def test_one_message_more_than_are_shown_is_not_called_messages(self):
        self.put("try.sh", "python3 show.py a\n")
        self.put("try.out", "a\n")
        program = "import sys\n" + "".join(f"if len(sys.argv) > {n + 1}:\n    sys.exit('error: number {n}')\n" for n in range(1, 8)) + "print(sys.argv[1])\n"

        def script(n, body):
            if kind(body) == "plan":
                return {"steps": [{"asked": "shows a word", "file": "show.py", "do": "Show the word", "contains": ["print"]}]}
            if kind(body) == "action" or wants_file(body):
                return {**WRITE, "path": "show.py", "content": program}
            return {"command": "none"}
        task = "`python3 show.py WORD` shows the word. try.out is what is printed for `bash try.sh`."
        self.assertEqual(self.run_task(script, "--rework", "0", "--hours", "0.1", task=task, check=""), 0, self.out)
        self.assertEqual(self.out.count("no check makes the program say this"), 6, self.out)
        self.assertNotRegex(self.out, r"\b1 more such messages")
        self.assertRegex(self.out, r"NOT TESTED, more such messages: 1\b")


class Tries(Case):
    @proves("P673", "P160")
    def test_a_rework_names_the_attempts_that_were_typed_not_their_sum_with_those_of_before(self):
        idle, extra = lambda n, body: shell("ls"), ("--turns", "3", "--effort", "30", "--rework", "0")
        self.assertEqual(self.run_task(idle, "--attempts", "2", *extra), 2, self.out)
        self.assertIn("(--attempts 2) were used", self.out)
        code, out = self.cli("rework", "try again", *self.options("--attempts", "1", *extra))
        self.assertEqual(code, 2, out)
        self.assertIn("(--attempts 1) were used", out)
        self.assertIn("(--attempts 1) were used", self.cli("status")[1])


if __name__ == "__main__":
    unittest.main()
