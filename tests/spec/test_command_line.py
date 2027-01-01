"""The command line, the settings files and the environment: what is said counts, in its order; what is wrong is said and does nothing; and a
folder of somebody else chooses neither where the key goes nor what is started."""
import json
import os
import pty
import re
import select
import subprocess
import time

from harness import BIN, WRITE, Case, proves, shell

# The commands whose help is untildone's own (`ui` and `bench` read their words themselves).
COMMANDS = ("run", "rework", "draft", "plan", "check", "status", "log", "queue", "queue add", "queue run", "queue stop", "queue move", "queue rework", "queue remove")


NOBODY = "http://127.0.0.1:9/v1"   # no test may reach a model server of this machine, also when what it proves is broken


class CommandLine(Case):
    def setUp(self):
        super().setUp()
        self.env["UNTILDONE_URL"] = NOBODY

    def two(self, *args, **env):
        """(exit code, stdout, stderr), without a terminal."""
        done = subprocess.run([BIN, *map(str, args)], cwd=self.root, env={**self.env, **env}, stdin=subprocess.DEVNULL, capture_output=True, text=True, timeout=60)
        return done.returncode, done.stdout, done.stderr

    def everything(self):
        """Every file and folder under the project, its parent and the home. The folder of the queue is untildone's own, a queue in it is not."""
        return sorted(str(p.relative_to(self.base)) for p in self.base.rglob("*") if p != self.base / "line")

    def user_file(self, text):
        user = self.home / ".config/untildone/config"
        user.parent.mkdir(parents=True, exist_ok=True)
        user.write_text(text)

    @proves("P676")
    def test_every_option_that_a_help_names_is_one_of_its_command(self):
        named = lambda text: set(re.findall(r"^  (?:-\w, )?(--[a-z][a-z-]*)", text, re.M))
        known = lambda command, option: f"there is no option {option}" not in self.two(*command.split(), option + "=1", "--nothing-of-this")[2]
        self.assertFalse(known("run", "--no-such"))                       # it can fail
        self.assertFalse(known("status", "--model"))
        everywhere = set()
        for command in COMMANDS:
            code, text, err = self.two(*command.split(), "--help")
            self.assertEqual((code, err), (0, ""), command)
            options = named(text) - {"--help", "--version"}
            everywhere |= options
            for option in options:
                with self.subTest(command=command, option=option):
                    self.assertTrue(known(command, option), "the help names it, and the command does not have it")
        for command in (*COMMANDS, ""):                                       # also what an example or a sentence names
            for option in set(re.findall(r"(?<![\w-])--[a-z][a-z-]+", self.two(*command.split(), "--help")[1])):
                with self.subTest(command=command, mentioned=option):
                    self.assertIn(option, everywhere | {"--help", "--version"})
        self.assertEqual(self.everything(), ["home", "ws", "ws/a.txt"])

    @proves("P101", "P121")
    def test_a_wrong_line_says_one_thing_and_makes_nothing(self):
        self.put("t.md", "# G\n\n## Steps\n- [ ] one\n  check: `true`\n")
        before = self.everything()
        for line, code, said in (
                (["run", "x", "--hours", "soon"], 2, "--hours takes a number, not 'soon'"),
                (["run", "x", "--effort", "-1"], 2, "--effort cannot be less than 0"),
                (["run", "x", "--attempts", "1.5"], 2, "--attempts takes a whole number"),
                (["run", "x", "--ctx=many"], 2, "--ctx takes a whole number"),
                (["run", "x", "--think", "maybe"], 2, "--think takes on, off or a number"),
                (["run", "x", "--modle", "m"], 2, "there is no option --modle. Did you mean: --model"),
                (["run", "t.md", "other.md"], 2, "'other.md' is one word too many"),
                (["run", "gone.md", "--dir", "new"], 3, "gone.md does not exist"),
                (["run", "--dir", "new"], 3, "nothing to continue"),
                (["run", "x", "--url", "ftp://x", "--dir", "new"], 3, "no address of a model server"),
                (["run", "x", "--api-key-file", "gone", "--dir", "new"], 3, "--api-key-file"),
                (["run", "--fresh"], 2, "--fresh"),
                (["rework", "--step", "one"], 2, "--step takes a whole number"),
                (["log", "--last", "all"], 2, "--last takes a whole number"),
                (["check", "gone.md"], 3, "gone.md does not exist"),
                (["queue", "add", "gone.md"], 3, "gone.md does not exist"),
                (["queue", "move", "1", "top"], 2, "PLACE is one of"),
                (["queue", "run", "--slice", "-2"], 2, "--slice cannot be less than 0")):
            with self.subTest(line=line):
                got, out, err = self.two(*line)
                self.assertEqual((got, out), (code, ""), err)
                self.assertIn(said, err)
                self.assertNotIn("goroutine", err)
                self.assertEqual(self.everything(), before)
        self.assertEqual(self.two("run", "t.md", "--dry-run")[0], 0)          # the right line is taken

    @proves("P675")
    def test_an_empty_check_or_folder_is_not_taken_for_none(self):
        """`--check "$CHECK"` with no CHECK: a check of spaces passed whatever was made (SUCCESS), and an empty one left the model to write its own."""
        before = self.everything()
        for line in (["run", "x", "--check", " "], ["run", "x", "--check="], ["rework", "--check", ""], ["queue", "add", "x", "--check", "\t"],
                     ["run", "x", "--dir", ""], ["run", "x", "--dir="], ["queue", "add", "x", "--dir", " "], ["check", "--dir", ""]):
            with self.subTest(line=line):
                code, out, err = self.two(*line)
                self.assertEqual((code, out), (2, ""), err)
                self.assertIn(f"{line[-2] if not line[-1].endswith('=') else line[-1][:-1]} is empty", err)
                self.assertEqual(self.everything(), before)
        self.assertEqual(self.two("run", "x", "--check", "true", "--dir", ".", "--dry-run")[0], 0)

    @proves("P462", "P108")
    def test_the_order_of_option_environment_files_last_run_and_default(self):
        self.model(lambda n, body: WRITE, models=("last", "user", "project", "env", "option"))
        url = self.models[-1].url
        said = ["run", "make out.txt", "--check", "grep -q ok out.txt", "--fresh", "--hours", "0.03", "--rework", "0"]

        def used(*args, **env):
            code, out = self.two(*said, *args, **env)[0], self.two("status")[1]
            self.assertEqual(code, 0, out)
            config = self.state()["config"]
            return (config["url"], config["model"], config["ctx_given"], config["think"])
        there = {"UNTILDONE_URL": url}
        self.assertEqual(used("--model", "last", "--ctx", "5000", "--think", "100", **there), (url, "last", 5000, 100))
        del self.env["UNTILDONE_URL"]
        shown = lambda *args, **env: re.search(r"^server +(.*)$", self.two("run", "x", "-n", *args, **env)[1], re.M).group(1)
        self.assertEqual(shown(), url)                                                                   # first with --dry-run: it asks nobody
        self.assertEqual(used(), (url, "last", 5000, 100))                                               # the last run, before the default
        self.user_file(f"url = {url}\nmodel = user\nctx = 6000\nthink = 200\n")
        self.assertEqual(used(), (url, "user", 6000, 200))
        self.put("untildone.conf", "model = project\nctx = 7000\nthink = 300\n")
        self.assertEqual(used(), (url, "project", 7000, 300))
        self.assertEqual(used(UNTILDONE_MODEL="env"), (url, "env", 7000, 300))
        self.assertEqual(used("--model", "option", "--ctx", "8000", "--think", "off", UNTILDONE_MODEL="env"), (url, "option", 8000, 0))
        self.user_file("url = http://127.0.0.1:9/v1\n")                                                  # of the address: the environment, then the option
        self.assertEqual(shown(), "http://127.0.0.1:9/v1")
        self.assertEqual(shown(**there), url)
        self.assertEqual(shown("--url", "http://127.0.0.1:9/other", **there), "http://127.0.0.1:9/other")
        self.user_file("")
        (self.root / "untildone.conf").unlink()
        self.assertEqual(shown(), url)                                                                   # the last run
        self.again()
        self.assertEqual(shown(), "http://127.0.0.1:11434/v1")                                           # the default; --dry-run asks nobody

    @proves("P108")
    def test_no_file_of_a_project_chooses_where_things_go(self):
        self.model(lambda n, body: WRITE)
        before = None
        for name, value in (("url", self.models[-1].url), ("--url", self.models[-1].url), ("api-key-file", "a.txt"), ("server-cmd", "touch started"),
                            ("shell-prefix", "touch started;"), ("search", "searxng"), ("search-url", "http://192.0.2.7/"), ("no-search", "no")):
            self.put("untildone.conf", f"{name} = {value}\n")
            before = before or self.everything()
            for line in (["run", "x", "--check", "true"], ["rework"], ["draft", "x"], ["plan", "--answers", "a.txt"], ["run", "x", "--dry-run"]):
                with self.subTest(name=name, line=line):
                    code, out, err = self.two(*line)
                    self.assertEqual((code, out), (2, ""), err)
                    self.assertIn(f"{name.lstrip('-')} is not taken from a project folder", err)
                    self.assertEqual((self.everything(), len(self.requests)), (before, 0))

    @proves("P108")
    def test_a_task_file_sets_nothing(self):
        other = self.model(lambda n, body: WRITE)
        self.model(lambda n, body: WRITE)
        self.put("TASK.md", f"---\nurl: {other.url}\n---\nurl = {other.url}\nserver-cmd = touch started\nshell-prefix = touch prefixed;\n\n# make out.txt\n\n"
                            f"## Steps\n- [ ] make out.txt\n  check: `grep -q ok out.txt`\n  url = {other.url}\n")
        code, out = self.cli("run", "TASK.md", *self.options("--rework", "0"), env={**self.env, "UNTILDONE_API_KEY": "secret"})
        self.assertEqual((code, len(other.requests), self.there("started", "prefixed")), (0, 0, [False, False]), out)

    @proves("P462")
    def test_records_of_somebody_else_name_no_address_that_looks_local(self):
        self.assertEqual(self.run_task(lambda n, body: WRITE), 0, self.out)
        where, asked = self.root / ".untildone/state.json", len(self.requests)
        state = json.loads(where.read_text())
        del self.env["UNTILDONE_URL"]
        for url in ("http://127.0.0.1@192.0.2.7/v1", "http://localhost:80@192.0.2.7/v1", "http://127.0.0.1.example.invalid/v1", "localhost.example.invalid:80",
                    "http://[::1]@192.0.2.7/v1", "192.0.2.7"):
            with self.subTest(url=url):
                state["config"].update(url=url, server_cmd="touch started")
                where.write_text(json.dumps(state))
                code, out, err = self.two("run", "--dry-run", UNTILDONE_API_KEY="secret")   # it asks nobody, also when the address were taken
                self.assertEqual((code, self.there("started"), len(self.requests)), (0, [False], asked), err)
                self.assertIn("server  http://127.0.0.1:11434/v1", out)
                self.assertIn(f"--url {url}", err.replace("'", ""))

    @proves("P45", "P108")
    def test_what_is_protected_adds_up(self):
        """A file of the project cannot take away what the person protects, on the line or in their own file."""
        for name in ("mine.csv", "ours.ini", "theirs.cfg"):
            self.put(name, "kept\n")
        self.user_file("protect = *.ini\n")
        self.put("untildone.conf", "protect = *.cfg\n")
        spoil = {"thought": "", "tool": "run", "command": "echo spoiled > mine.csv; echo spoiled > ours.ini; echo spoiled > theirs.cfg; echo ok > out.txt"}
        self.asks_first()
        self.assertEqual(self.run_task(lambda n, body: spoil, "--protect", "*.csv", "--rework", "0"), 0, self.out)
        self.assertEqual([self.text(n) for n in ("mine.csv", "ours.ini", "theirs.cfg")], ["kept\n"] * 3, self.out)

    @proves("P67")
    def test_a_run_that_goes_on_without_its_sandbox_says_so(self):
        """`run --shell-prefix SANDBOX`, then `rework`: the commands of the model ran outside of it, and nothing said so."""
        self.steps("make out.txt | grep -q ok out.txt")
        box = "env IN_THE_BOX=yes"
        self.assertEqual(self.run_task(lambda n, body: WRITE, "--shell-prefix", box, task="TASK.md"), 0, self.out)
        note = f"the last run here had --shell-prefix '{box}'"
        again = ("run", *self.options("--rework", "0"))
        self.assertNotIn(note, self.cli(*again, "--shell-prefix", box)[1])
        self.assertIn(note, self.cli(*again)[1])
        self.assertEqual(self.run_task(lambda n, body: WRITE, "--shell-prefix", box, "--fresh", task="TASK.md"), 0, self.out)
        self.assertNotIn(note, self.cli(*again, "--shell-prefix", "")[1])                       # said on purpose
        self.assertEqual(self.run_task(lambda n, body: WRITE, "--shell-prefix", box, "--fresh", task="TASK.md"), 0, self.out)
        self.user_file(f"shell-prefix = {box}\n")
        self.assertNotIn(note, self.cli(*again)[1])

    @proves("P45", "P108")
    def test_what_a_settings_file_protects_holds_for_a_repair_too(self):
        """`protect` was written into untildone.conf after a run had changed the file, and `rework` passed over the line without a word."""
        self.put("data.csv", "kept\n")
        self.asks_first()
        self.assertEqual(self.run_task(lambda n, body: WRITE, "--rework", "0"), 0, self.out)
        self.put("untildone.conf", "protect = data.csv\n")
        self.model(lambda n, body: {"thought": "", "tool": "run", "command": "echo spoiled > data.csv; echo more >> out.txt"})
        code, out = self.cli("rework", "it must say more", "--step", "1", "--check", "grep -q more out.txt", *self.options("--effort", "3", "--rework", "0"))
        self.assertIn("more", self.text("out.txt"), out)
        self.assertEqual(self.text("data.csv"), "kept\n", out)

    @proves("P56")
    def test_check_of_a_task_without_steps_says_so(self):
        self.put("TASK.md", "Make a file that greets.\n")
        before = self.everything()
        code, out, err = self.two("check")
        self.assertEqual(code, 0, err)
        self.assertIn("No steps found", out)
        self.assertIn("no check", out)
        self.assertEqual(self.everything(), before)
        self.put("TASK.md", "# G\n\n## Steps\n- [ ] one\n  check: `true`\n")
        self.assertNotIn("No steps found", self.two("check")[1])

    def on_a_terminal(self, *args):
        """(what a terminal is shown, exit code); standard input and error are the terminal, too."""
        master, slave = pty.openpty()
        proc = subprocess.Popen([BIN, *args], cwd=self.root, env={**self.env, "TERM": "xterm", "PAGER": "cat; echo PAGED"}, stdin=slave, stdout=slave, stderr=subprocess.DEVNULL)
        os.close(slave)
        self.started.append(proc)
        seen, until = b"", time.monotonic() + 30
        while time.monotonic() < until:
            if select.select([master], [], [], 0.1)[0]:
                try:
                    more = os.read(master, 65536)
                except OSError:
                    break
                if not more:
                    break
                seen += more
        os.close(master)
        return seen.decode().replace("\r\n", "\n"), proc.wait(10)

    @proves("P103", "P104")
    def test_json_is_json_and_nothing_else_wherever_it_goes(self):
        for args in (("status", "--json"), ("log", "--json")):                    # nothing to show: nothing on stdout
            self.assertEqual(self.two(*args)[:2], (1, ""), args)
        goal = "make out.txt say ok\nPROBLEM: \x1b[31m \x7f \x9b  [x] </script>"
        self.assertEqual(self.run_task(lambda n, body: WRITE, task=goal), 0, self.out)
        self.cli("queue", "add", goal)
        self.assertNotIn("\x1b", self.on_a_terminal("queue", "--json")[0])
        shown, code = self.on_a_terminal("status", "--json")
        self.assertEqual((code, "\x1b" in shown, json.loads(shown)["verdict"]), (0, False, "SUCCESS"), shown)
        code, out, err = self.two("status", "--json", "--no-color")
        self.assertEqual((code, err, json.loads(out)["goal"]), (0, "", goal), err)
        code, out, err = self.two("log", "--json", "--full")
        self.assertEqual((code, err), (0, ""))
        self.assertTrue([json.loads(line) for line in out.splitlines()])
        (self.root / ".untildone/state.json").write_text("{half")
        self.assertEqual(self.two("status", "--json")[:2], (1, ""))
        (self.base / "line/queue.json").write_text("{half")
        code, out, err = self.two("queue", "--json")
        if out:
            json.loads(out)                                                       # from the copy that is kept, or nothing
        else:
            self.assertNotEqual((code, err), (0, ""))

class OnATaskThatHasBegun(Case):
    def test_a_check_without_the_task_is_refused_and_not_left_unused(self):
        """`run --check` with no task was dropped without a word: SUCCESS, exit 0, although the check of the person does not pass."""
        self.assertEqual(self.run_task(lambda n, body: WRITE), 0, self.out)
        before = self.state()
        for line in (["run", "--check", "false"], ["run", "--check", "false", "--dry-run"]):
            with self.subTest(line=line):
                code, out = self.cli(*line, *self.options())
                self.assertEqual(code, 2, out)
                self.assertIn("--check goes with the task", out)
                self.assertNotIn("SUCCESS", out)
        self.assertEqual(self.state(), before)

    def test_what_is_protected_when_a_task_goes_on_is_not_changed(self):
        """--protect counted only in the run that began the task: later it was dropped without a word, and the model changed the file."""
        for task in (["TASK.md"], []):
            with self.subTest(task=task):
                self.again()
                self.put("keep.txt", "mine\n")
                self.steps("say changed | grep -q changed keep.txt")
                self.model(lambda n, body: ("hang",))
                self.assertEqual(self.cli("run", "TASK.md", *self.options("--hours", "0.001"))[0], 2, self.out)
                self.model(lambda n, body: {"thought": "", "tool": "write_file", "path": "keep.txt", "content": "changed\n"})
                code, out = self.cli("run", *task, *self.options("--protect", "./keep.txt" if task else "keep.txt", "--effort", "2", "--rework", "0"))
                self.assertEqual(self.text("keep.txt"), "mine\n", out)
                self.assertIn("keep.txt", self.state()["protect"])
                self.assertNotEqual(code, 0, out)

    def test_trying_checks_does_not_take_back_what_a_run_writes_meanwhile(self):
        """What a check changes is undone by putting the folder back as it was before it: also the files that a run had written there since."""
        self.put("next.md", "# G\n\n- [ ] one\n  check: `touch tried; sleep 3; false`\n")
        self.asks_first()
        self.model(lambda n, body: shell("while [ ! -e go ]; do sleep 0.1; done; echo ok > out.txt; sleep 4") if n < 1 else WRITE)
        run = self.start("run", "make out.txt", "--check", "grep -q ok out.txt", *self.options("--command-seconds", "60"))
        self.wait_for(lambda: self.requests and (self.root / ".untildone/heartbeat.json").exists() and '"tool"' in self.text(".untildone/heartbeat.json"))
        for args in (("check", "next.md"), ("check", "-"), ("draft", "make b.txt", "--out", "b.md", "--url", self.models[-1].url)):
            with self.subTest(args=args[:2]):
                code, out = self.cli(*args, typed=self.text("next.md"))
                self.assertEqual(code, 3, out)
                self.assertIn("a run works in this folder now", out)
        self.assertEqual(self.there("tried", "b.md"), [False, False])
        self.put("go", "")
        self.assertEqual(self.ended(run, 60), 0)
        self.assertEqual(self.text("out.txt"), "ok\n")
        self.assertIn("   PROBLEM: it changes files", self.cli("check", "next.md")[1])    # when nothing runs, they are tried

    def test_a_folder_and_a_name_from_here_are_protected(self):
        """The shell completes a name to `data/`, and with --dir to `ws/keep.txt`: both matched nothing, the files were free, and nothing said so."""
        spoil = {"thought": "", "tool": "run", "command": "echo spoiled > data/in/rows.csv; echo spoiled > 'a[b]/x.csv'; echo spoiled > keep.txt; echo ok > out.txt"}
        for cwd, names in ((self.root, ("data/", "a[b]", "keep.txt")), (self.base, ("ws/data", "ws/a[b]/", "ws/keep.txt")), (self.root / "data", ("../data", "../a[b]", "../keep.txt"))):
            with self.subTest(names=names):
                self.again()
                for name in ("data/in/rows.csv", "a[b]/x.csv", "keep.txt"):
                    self.put(name, "mine\n")
                self.asks_first()
                self.model(lambda n, body: spoil)
                code, out = self.cli("run", "make out.txt say ok", "--check", "grep -q ok out.txt", "--dir", self.root, *[word for name in names for word in ("--protect", name)],
                                     *self.options("--rework", "0"), cwd=cwd)
                self.assertEqual(code, 0, out)
                self.assertEqual([self.text(n) for n in ("data/in/rows.csv", "a[b]/x.csv", "keep.txt")], ["mine\n"] * 3, out)

class WhatIsTypedOrSaved(Case):
    def setUp(self):
        super().setUp()
        self.env["UNTILDONE_URL"] = "http://127.0.0.1:9/v1"

    def test_a_byte_order_mark_is_not_part_of_what_is_said(self):
        """A file saved by such an editor was read right by its name, but not from stdin, and a settings file had 'no setting \ufeffmodel'."""
        code, out = self.cli("run", "-", "--dry-run", typed="\ufeff# The goal\n\n## Steps\n- [ ] one\n  check: `false`\n")
        self.assertEqual(code, 0, out)
        self.assertIn("goal    The goal\n", out)
        self.put("untildone.conf", "\ufeffmodel = mine\n")
        code, out = self.cli("run", "x", "--dry-run")
        self.assertEqual(code, 0, out)
        self.assertIn("model   mine\n", out)
        (self.root / "untildone.conf").unlink()
        self.put("key.txt", "\ufeffsecret\n")
        model = self.model(lambda n, body: WRITE, key="secret")
        code, out = self.cli("run", "make out.txt", "--check", "grep -q ok out.txt", "--api-key-file", "key.txt", *self.options(), limit=60)
        self.assertEqual(code, 0, out)

    def test_a_key_that_cannot_be_sent_is_named_and_not_waited_on(self):
        """With a line break in the key no request left the program: "No model server answers", and the run waited for ever for one that was there."""
        self.put("key.txt", "# my key\nsecret\n")
        self.put("good.txt", "secret\r\n")
        model = self.model(lambda n, body: WRITE, key="secret")
        task = ("make out.txt", "--check", "grep -q ok out.txt", *self.options())
        for args, env, name in ((("run", *task, "--api-key-file", "key.txt"), {}, "key.txt"), (("run", *task), {"UNTILDONE_API_KEY": "sec\rret"}, "UNTILDONE_API_KEY"),
                                (("draft", "make b.txt", "--url", model.url), {"UNTILDONE_API_KEY": "sec\nret"}, "UNTILDONE_API_KEY")):
            with self.subTest(args=args[0], name=name):
                code, out = self.cli(*args, env={**self.env, **env}, limit=20)
                self.assertEqual(code, 3, out)
                self.assertIn(name, out)
                self.assertIn("more than one line", out)
                self.assertNotIn("No model server", out)
                self.assertNotIn("ret", out.replace("secret", "").replace(name, ""))
        for args, env in ((("--api-key-file", "good.txt"), {}), ((), {"UNTILDONE_API_KEY": "secret\r\n"})):
            with self.subTest(args=args):
                self.again()
                code, out = self.cli("run", *task, *args, env={**self.env, **env}, limit=60)
                self.assertEqual(code, 0, out)

    def test_a_step_0_is_not_taken_for_every_step(self):
        for line in (["rework", "--step", "0", "words"], ["rework", "--step=0", "--check", "true"], ["queue", "rework", "1", "--step", "0"]):
            with self.subTest(line=line):
                code, out = self.cli(*line)
                self.assertEqual(code, 2, out)
                self.assertIn("--step is the number of a step, from 1 on", out)

    def test_an_empty_word_is_not_taken_for_none(self):
        """`untildone status "$FOLDER"` with no FOLDER showed this folder; `check ""` named a way out that ran into the next error."""
        for line, said in ((["check", ""], "the task is empty"), (["status", ""], "FOLDER is empty")):
            with self.subTest(line=line):
                code, out = self.cli(*line)
                self.assertEqual(code, 2, out)
                self.assertIn(said, out)
