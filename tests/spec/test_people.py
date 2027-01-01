"""How the program talks: to a person at a terminal, and to other programs (clig.dev; docs/CLIG.md). Only the version in Go does this."""
import fcntl
import json
import os
import pty
import re
import select
import shutil
import signal
import socket
import struct
import subprocess
import termios
import threading
import time
import unicodedata
import unittest
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

from harness import BIN, WRITE, Case, alive, proves

COMMANDS = ("run", "draft", "plan", "check", "status", "log", "queue", "queue add", "queue run", "queue stop", "queue remove", "queue rework", "queue move", "bench", "bench init", "bench check", "bench run",
            "bench show", "bench compare", "ui")


class People(Case):
    def setUp(self):
        super().setUp()
        for name in ("NO_COLOR", "FORCE_COLOR", "PAGER", "LESS", "XDG_CONFIG_HOME"):
            self.env.pop(name, None)
        self.env["TERM"] = "xterm"

    def two(self, *args, stdin=None, code=0, **env):
        """(stdout, stderr) of a command without a terminal."""
        done = subprocess.run([BIN, *map(str, args)], cwd=self.root, env={**self.env, **env}, input=stdin, stdin=subprocess.DEVNULL if stdin is None else None,
                              capture_output=True, text=True, timeout=60)
        self.assertEqual(done.returncode, code, (args, done.stdout, done.stderr))
        return done.stdout, done.stderr

    def terminal(self, *args, answer="", keys_after=None, code=0, limit=30, rows=24, cols=100, **env):
        """What a person sees. `answer` is typed as soon as there is something to see, or `keys_after` seconds after the start."""
        master, slave = pty.openpty()
        fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack("HHHH", rows, cols, 0, 0))
        start, seen, self.first, typed = time.monotonic(), b"", None, None

        def own():
            os.setsid()
            fcntl.ioctl(0, termios.TIOCSCTTY, 0)
        proc = subprocess.Popen([BIN, *map(str, args)], cwd=self.root, env={**self.env, **env}, stdin=slave, stdout=slave, stderr=slave, preexec_fn=own)
        self.started.append(proc)
        os.close(slave)
        while time.monotonic() - start < limit:
            if select.select([master], [], [], 0.02)[0]:
                try:
                    part = os.read(master, 65536)
                except OSError:                                                                     # Linux: the other end is closed
                    break
                if not part:
                    break
                self.first = self.first or time.monotonic() - start
                seen += part
            elif proc.poll() is not None:
                break
            if answer and typed is None and (time.monotonic() - start > keys_after if keys_after is not None else self.first):
                typed = time.monotonic()
                os.write(master, answer.encode())
        self.assertEqual(proc.wait(limit), code, seen)
        self.took = time.monotonic() - (typed or start)
        os.close(master)
        return seen.decode("utf-8", "replace").replace("\r\n", "\n")

    def deaf(self):
        """A server that accepts and never answers."""
        server = socket.create_server(("127.0.0.1", 0))
        self.addCleanup(server.close)
        return f"http://127.0.0.1:{server.getsockname()[1]}/v1"

    # ---- help and mistakes -----------------------------------------------------------------------------------------
    @proves("P100")
    def test_every_command_explains_itself_with_an_example_first(self):
        for command in ("", *COMMANDS):
            words = command.split()
            out, err = self.two(*words, "--help")
            self.assertEqual((err, "EXAMPLES" in out.split("\n")[:4], f"\n  untildone {command}" in out), ("", True, True), command)
            for same in ([*words, "-h"], ["help", *words], [*words, "--dir", ".", "--hours", "x", "-h"] if command == "run" else [*words, "-h"]):
                self.assertEqual(self.two(*same), (out, ""), same)

    @proves("P100")
    def test_the_help_names_every_command_of_the_queue_and_every_mark_of_a_step(self):
        line = next(line for line in self.two("--help")[0].splitlines() if line.startswith("  queue "))
        for command in (c.split()[1] for c in COMMANDS if c.startswith("queue ")):
            self.assertIn(command, line)
        shown = self.two("status", "--help")[0]
        for mark in ("[x]", "[~]", "[!]", "[-]", "[ ]"):
            self.assertIn(mark, shown)

    @proves("P100")
    def test_alone_it_says_briefly_what_to_do(self):
        out, err = self.two(code=2)
        self.assertEqual((out, "untildone draft" in err, "untildone --help" in err, len(err.splitlines()) < 15), ("", True, True, True), err)

    @proves("P101")
    def test_a_mistake_names_what_was_meant_and_does_nothing(self):
        for words, said in ((["statsu"], "Did you mean: untildone status\n"), (["list"], "Did you mean: untildone queue\n"), (["queue", "rm", "1"], "Did you mean: untildone queue remove\n"),
                            (["TASK.md"], "To work on a task: untildone run TASK.md\n"), (["make a page"], "untildone run 'make a page'\n"), (["darft", "x"], "Did you mean: untildone draft\n"),
                            (["run", "x", "--hors", "1"], "Did you mean: --hours\n"), (["queue", "run", "--sliec", "2"], "Did you mean: --slice\n"),
                            (["queue", "run", "--modle", "x"], "Did you mean: --model\n"), (["run", "make", "x"], "needs quotes"), (["run", "x", "--hours", "soon"], "--hours takes a number, not 'soon'"),
                            (["run", "x", "--check"], "--check needs a value"), (["queue", "add"], "EXAMPLES\n"), (["queue", "mv", "1", "up"], "Did you mean: untildone queue move\n"), (["queue", "retry", "1"], "Did you mean: untildone queue rework\n"), (["queue", "rework", "1", "too", "blue"], "What is wrong needs quotes"),
                            (["queue", "move", "1", "frist"], "Did you mean: first\n"), (["queue", "move", "1"], "PLACE is missing"), (["queue", "move", "1", "before"], "OTHER ID is missing"),
                            (["queue", "move", "1", "up", "2"], "OTHER ID goes only with before and after"), (["zzz"], "There are: run, rework, draft, plan, check, queue, log, status, bench, ui\n"), (["benhc"], "Did you mean: untildone bench\n"),
                            (["queue", "pause"], "Did you mean: untildone queue stop\n"), (["queue", "resume"], "Did you mean: untildone queue run\n"), (["tui"], "Did you mean: untildone ui\n"), (["bench", "rnu"], "did you mean: untildone bench run\n"), (["ui", "--foo"], "--foo")):
            out, err = self.two(*words, code=2)
            self.assertEqual((out, said in err, "--help" in err, "Traceback" in err), ("", True, True, False), (words, err))
        self.assertEqual(sorted(p.name for p in self.root.iterdir()), ["a.txt"])

    @proves("P104")
    def test_colours_in_a_pipe_only_when_they_are_asked_for(self):
        for env, colours in (({}, False), ({"FORCE_COLOR": "1"}, True), ({"FORCE_COLOR": "0"}, False), ({"FORCE_COLOR": "1", "NO_COLOR": "1"}, False)):
            self.env.update({"FORCE_COLOR": "", "NO_COLOR": "", **env})
            self.assertEqual("\x1b[" in self.two("help", "queue")[0], colours, env)

    @proves("P101")
    def test_options_may_stand_before_the_command(self):
        self.two("queue", "add", "x")
        self.assertEqual(self.two("--json", "queue"), self.two("queue", "--json"))
        self.assertIn("nothing has run here", self.two("--dir", self.root, "status", code=1)[1])

    @proves("P102")
    def test_why_it_could_not_run_is_said_on_stderr_with_the_next_step(self):
        self.put("TASK.md", "x")
        for words, code, said in ((["run"], 3, "untildone run \"make hello.txt\""), (["check", "NO.md"], 3, "untildone draft"), (["status"], 1, "nothing has run here"), (["log"], 1, "nothing has run here"),
                                  (["draft"], 3, "--force"), (["draft", "x", "--out", "b.md", "--url", "http://127.0.0.1:9/v1"], 3, "ollama serve"),
                                  (["queue", "remove", "7"], 1, "there is no task 7. The numbers are shown by: untildone queue")):
            out, err = self.two(*words, code=code)
            self.assertEqual((out, said in err, "Errno" in err), ("", True, False), (words, err))

    @proves("P102")
    def test_only_the_result_is_on_stdout(self):
        self.assertEqual(self.two("draft")[0], "")
        self.model(lambda n, body: WRITE)
        out, err = self.two("run", "make out.txt", "--check", "grep -q ok out.txt", *self.options())
        self.assertEqual((out, err), (self.text(".untildone/report.txt"), ""))
        out, err = self.two("run", "make out.txt again", "--check", "grep -q ok out.txt", *self.options())
        self.assertEqual((out, ".untildone/previous-" in err), (self.text(".untildone/report.txt"), True))
        self.assertIn("No model server answers", self.two("run", "x", "--hours", "0.0002", "--url", "http://127.0.0.1:9/v1", code=2)[1])

    # ---- plan at a terminal -----------------------------------------------------------------------------------------
    @proves("P133")
    def test_a_person_plans_at_a_terminal(self):
        self.model(lambda n, body: {"understanding": ["You want \x1b[2J a sum."], "assumptions": [], "questions": []})
        out = self.terminal("plan", "--no-search", "--url", self.models[-1].url, answer="add up\nmy numbers\n\nquit\n", code=130)
        for said in ("What do you want to solve?", "\x1b[1mUNDERSTANDING\x1b[0m", "Did I understand correctly?", "You want �[2J a sum.", "Go on with:\n  untildone plan --url"):
            self.assertIn(said, out)
        out = self.terminal("plan", "--no-search", "--url", self.models[-1].url, answer="\x03", keys_after=2, code=130)
        self.assertEqual(("Did I understand correctly?" in out, "Your answers are kept" in out, len(self.requests)), (True, True, 1), out)

    @proves("P420")
    def test_a_pasted_text_is_one_answer(self):
        self.model(lambda n, body: {"understanding": ["You want a sum."], "assumptions": [], "questions": []})
        text = "I have files.\n\nyes\nyes\n" + "合計 " * 1000 + "\n\nyes"
        out = self.terminal("plan", "--no-search", "--url", self.models[-1].url, answer=f"\x1b[200~{text}\x1b[201~\r\r\x1b[200~yes\nyes\n\x1b[201~\x15quit\r", code=130)
        plan = json.loads((self.root / ".untildone/plan.json").read_text("utf-8"))
        self.assertEqual((plan["problem"], [a["text"] for a in plan["answers"]]), (text, [text, "quit"]), out)

    @proves("P105")
    def test_ctrl_c_ends_a_plan_while_the_server_is_silent(self):
        self.model(lambda n, body: ("http", 500))
        code, out = self.cli("plan", "--no-search", "--answers", "-", "--url", self.models[-1].url, typed="add up\n\n")
        self.assertEqual((code, "Compute error" in out, "Your answers are kept" in out), (3, True, True), out)
        self.model(lambda n, body: ("hang",))
        out = self.terminal("plan", "--no-search", "--url", self.models[-1].url, answer="\x03", keys_after=2, code=130, limit=15)
        self.assertEqual(("the model thinks" in out, "Your answers are kept" in out, self.took < 2), (True, True, True), out)
        self.assertEqual(json.loads((self.root / ".untildone/plan.json").read_text("utf-8"))["problem"], "add up")

    # ---- for programs ----------------------------------------------------------------------------------------------
    @proves("P103")
    def test_json_for_other_programs(self):
        self.model(lambda n, body: {**WRITE, "path": "a.txt"})
        self.assertEqual(self.cli("run", "make a.txt say <ok>", "--check", "grep -q ok a.txt", *self.options())[0], 0, self.out)
        now = json.loads(self.two("status", "--json")[0])
        step, state = now.pop("steps")[0], self.state()
        self.assertEqual(now, {"status": "done", "active": False, "folder": str(self.root), "goal": "make a.txt say <ok>", "model": "bad", "turns": 1, "created": state["created"],
                               "ended": state["ended"], "why": "", "trouble": "", "changed": ["a.txt"], "no_copy": [], "lost": [], "verdict": "SUCCESS", "read": []})
        self.assertEqual(step, {"id": 1, "text": "make a.txt say <ok>", "check": "grep -q ok a.txt", "check_from": "user", "status": "done", "empty": False, "ticked": False, "attempts": 1, "turns": 1,
                                "last_check": state["steps"][0]["last_check"], "weak": [], "no_work": ""})
        rows = [json.loads(line) for line in self.two("log", "--json")[0].splitlines()]
        self.assertEqual(rows, self.journal())
        self.assertEqual([json.loads(line) for line in self.two("log", "--json", "--last", "1")[0].splitlines()], rows[-1:])
        self.assertEqual(json.loads(self.two("log", "--json", "--full")[0])["reply"], json.dumps({**WRITE, "path": "a.txt"}))
        self.assertEqual(json.loads(self.two("queue", "--json")[0]), [])
        self.two("queue", "add", "x", "--check", "a && b")
        rows = json.loads(self.two("queue", "--json")[0])
        self.assertAlmostEqual(rows[0].pop("added"), time.time(), delta=60)
        self.assertEqual(rows, [{"id": 1, "task": "x", "dir": str(self.root), "check": "a && b", "status": "waiting", "rounds": 0, "errors": 0,
                                 "result": "", "first": False, "place": 0, "begun": False, "record": 0}])

    @proves("P103")
    def test_json_has_the_ticks_and_what_the_run_waits_for(self):
        self.put("TASK.md", "x\n- [x] thought about it\n- [ ] write out.txt\n  check: `grep -q ok out.txt`\n")
        self.assertIn("ticked by you, it counts as done", self.two("run", "TASK.md", "--dry-run")[0])
        self.model(lambda n, body: WRITE)
        self.two("run", "TASK.md", *self.options(), code=4)
        self.assertEqual([s["ticked"] for s in json.loads(self.two("status", "--json")[0])["steps"]], [True, False])
        self.put("TASK.md", self.text("TASK.md").replace("[x]", "[ ]"))
        out, err = self.two("run", "TASK.md", *self.options(), code=4)
        self.assertEqual(("does not count" in out, "does not count" in err), (False, True))          # a message, not the report
        state = self.state()
        self.put(".untildone/state.json", json.dumps({**state, "trouble": "HTTP 500 for every request"}))
        self.assertEqual(json.loads(self.two("status", "--json")[0])["trouble"], "HTTP 500 for every request")

    @proves("P102")
    def test_the_folder_of_a_task_and_the_next_step_after_draft(self):
        self.put("sub/T.md", "x\n- [ ] y\n")
        folder = lambda *args: re.search(r"^folder +(.*)$", self.two("run", "sub/T.md", "--dry-run", *args)[0], re.M).group(1)
        self.assertEqual((folder(), folder("--dir", "sub")), (str(self.root), str(self.root / "sub")))
        self.two("queue", "add", "sub/T.md")
        self.two("queue", "add", "a goal")
        self.assertEqual([r["dir"] for r in json.loads(self.two("queue", "--json")[0])], [str(self.root / "sub"), str(self.root)])
        self.assertIn("untildone run sub/TASK.md --dir sub\n", self.two("draft", "--dir", "sub")[1])

    @proves("P102")
    def test_a_server_that_wants_a_key(self):
        class Locked(BaseHTTPRequestHandler):
            def do_GET(self):
                self.send_error(401)
            do_POST, log_message = do_GET, lambda *_: None
        server = ThreadingHTTPServer(("127.0.0.1", 0), Locked)
        threading.Thread(target=server.serve_forever, daemon=True).start()
        self.addCleanup(server.server_close)
        self.addCleanup(server.shutdown)
        out, err = self.two("run", "x", "--check", "false", "--url", f"http://127.0.0.1:{server.server_port}/v1", code=3)
        self.assertEqual((out, "--api-key-file" in err, "UNTILDONE_API_KEY" in err), ("", True, True), err)

    @proves("P103")
    def test_the_status_says_whether_somebody_works(self):
        self.model(lambda n, body: ("hang",))
        self.start("run", "x", "--check", "false", *self.options("--first-token-seconds", "60"))
        self.wait_for(lambda: self.requests)
        self.assertTrue(json.loads(self.two("status", "--json")[0])["active"])

    # ---- at a terminal ---------------------------------------------------------------------------------------------
    @proves("P104")
    def test_colours_only_at_a_terminal_that_wants_them(self):
        self.model(lambda n, body: WRITE)
        self.cli("run", "make out.txt", "--check", "grep -q ok out.txt", *self.options())
        self.assertIn("\x1b[32m[x]\x1b[0m", self.terminal("status"))
        self.assertIn("\x1b[1mEXAMPLES\x1b[0m", self.terminal("status", "-h"))
        for args, env in ((["--no-color"], {}), ([], {"NO_COLOR": "1"}), ([], {"TERM": "dumb"})):
            self.assertNotIn("\x1b", self.terminal("status", *args, **env))
        self.assertNotIn("\x1b", self.two("status")[0])
        self.assertIn("\x1b[32m", self.terminal("status", NO_COLOR=""))

    @proves("P104")
    def test_what_a_model_wrote_does_not_steer_the_terminal(self):
        self.put(".untildone/journal.jsonl", json.dumps({"t": 1, "event": "x", "why": "\x1b]0;title\x07\x9b31m"}) + "\n")
        self.assertNotRegex(self.terminal("log"), "[\x1b\x07\x9b]")
        self.assertIn("\x1b]0;title\x07", self.two("log")[0])                                       # another program gets it as it is

    @proves("P104")
    def test_a_pager_only_for_long_text_at_a_terminal(self):
        self.env["PAGER"] = "sed 's/^/paged /'"
        self.put(".untildone/journal.jsonl", '{"t": 1, "event": "x"}\n' * 40)
        self.assertIn("paged", self.terminal("log"))
        self.assertNotIn("paged", self.terminal("log", rows=60) + self.terminal("log", "--last", "3") + self.terminal("log", "--no-input") + self.two("log")[0])
        self.assertEqual(self.terminal("log", PAGER="nosuchpager").count("x \n"), 40)
        self.put("bench-results.jsonl", json.dumps({"format": 1, "case": "a", "case_hash": "x", "model": "m", "try": 1, "finished": True, "hidden_failed": []}) + "\n")
        self.assertIn("paged", self.terminal("bench", "show", rows=10))
        self.assertNotIn("paged", self.terminal("bench", "show", rows=60) + self.terminal("bench", "show", "--no-input", rows=10) + self.terminal("bench", "show", "--json", rows=10)
                         + self.two("bench", "show")[0])

    @proves("P104", "P105")
    def test_a_run_shows_life_at_a_terminal_and_only_there(self):
        self.model(lambda n, body: time.sleep(1.5) or WRITE)
        seen = self.terminal("run", "make out.txt", "--check", "grep -q ok out.txt", *self.options())
        self.assertRegex(seen, r"step 1 of 1, turn 1: waiting for the model's answer .* 1s\r")
        self.assertRegex(seen, r"\r\x1b\[KSUCCESS: every check passes\.\ndone: 1/1 steps")
        self.assertNotIn("\x1b", self.text(".untildone/report.txt"))
        self.assertEqual(self.terminal("run", "--quiet", *self.options()), "")

    @proves("P511")
    def test_the_moving_line_says_what_goes_on(self):
        """While no word had come it said "the model writes", and before and after the steps "checking"."""
        self.model(lambda n, body: time.sleep(1.5) or WRITE)
        seen = self.terminal("run", "make out.txt", "--check", "sleep 1.5; grep -q ok out.txt", *self.options())
        for words in ("step 1 of 1: a command runs | make out.txt", "step 1 of 1, turn 1: waiting for the model's answer", "last checks: a command runs"):
            self.assertIn(words, seen)
        self.assertNotIn("the model writes", seen)

    @proves("P512")
    def test_the_moving_line_does_not_wrap(self):
        """Cut by letters, a Japanese line took twice the columns, wrapped, and stayed behind again every second."""
        self.model(lambda n, body: time.sleep(1.5) or WRITE)
        seen = self.terminal("run", "こんにちはと書いたファイル" * 8, "--check", "grep -q ok out.txt", *self.options(), cols=80)
        lines = [part.split("\n")[0] for part in seen.split("\r\x1b[K") if part.startswith("step ")]
        self.assertTrue(lines, seen)
        for line in lines:
            self.assertLess(sum(2 if unicodedata.east_asian_width(c) in "WF" else 1 for c in line.rstrip("\r")), 80, line)

    @proves("P514")
    def test_the_report_names_the_command_of_a_check_that_said_nothing(self):
        self.model(lambda n, body: WRITE if n == 0 else ("hang",))
        long = "true " + "x" * 150
        seen = self.terminal("run", "make out.txt", "--check", f"{long}; grep -q no out.txt", *self.options("--first-token-seconds", "30"),
                             answer="\x03", keys_after=3, code=130)
        self.assertIn("nothing printed; the command that failed: grep -q no out.txt", seen)

    @proves("P1048", "P1012", "P702")
    def test_a_check_whose_last_command_found_nothing_wrong(self):
        """`bash show.sh | diff - want.txt`, and the program ends with 1 as it has to: "the command that failed: diff - want.txt" was not true."""
        for off in ("", "earlier-part,only-exit"):
            with self.subTest(off=off):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                self.put("want.txt", "cannot read line 2\n")
                right = {**WRITE, "path": "show.sh", "content": "echo cannot read line 2\nexit 1\n"}
                code = self.run_task(lambda n, body: right, "--effort", "1", "--rework", "0", task="Write show.sh", check="bash show.sh | diff - want.txt")
                self.assertEqual(code, 5, self.out)
                told = self.state()["steps"][0]["last_check"]
                self.assertEqual("the last command below is the one that failed" in told, bool(off), told)
                self.assertEqual("`diff - want.txt` found nothing wrong" in told and "`bash show.sh` ended with exit code 1" in told, not off, told)
                self.assertEqual("|| true" in self.out, not off, self.out)
                if not off:  # what it says helps
                    self.assertEqual(self.cli("rework", "--step", "1", "--check", "(bash show.sh || true) | diff - want.txt", *self.options())[0], 0, self.out)

    @proves("P513")
    def test_a_command_to_go_on_without_the_time_limit_says_so(self):
        """`--hours 8` was not in "Go on with: untildone run", which then ran on without any limit."""
        self.model(lambda n, body: ("hang",))
        for words, want in ((["--hours", "1"], True), ([], False)):
            seen = self.terminal("run", "x", "--check", "false", "--url", self.models[-1].url, "--fresh", *words, answer="\x03", keys_after=1, code=130)
            self.assertEqual("has no time limit" in seen, want, seen)

    @proves("P515")
    def test_a_run_says_where_the_files_of_the_person_are_copied(self):
        self.model(lambda n, body: WRITE)
        words = "copied to .untildone/original/files"
        run = lambda: self.terminal("run", "make out.txt", "--check", "grep -q ok out.txt", *self.options())
        self.assertIn(words, run())                                                                # a.txt is there
        self.assertNotIn(words, run())                                                             # said once: that copy stays
        shutil.rmtree(self.root / ".untildone")
        for name in os.listdir(self.root):
            os.remove(self.root / name)
        self.assertNotIn(words, run())

    @proves("P105")
    def test_something_is_shown_at_once(self):
        url = self.deaf()
        for words in (["run", "x", "--check", "false", "--url", url], ["draft", "x", "--url", url], ["run", "x", "--check", "false", "--url", url, "--server-cmd", "sleep 60"]):
            self.terminal(*words, answer="\x03", keys_after=0.6, code=130)
            self.assertLess(self.first, 0.3, words)                                                 # 0.1 on a machine with nothing else to do
            self.assertLess(self.took, 1.5, words)

    @proves("P105")
    def test_ctrl_c_also_ends_what_was_started(self):
        self.steps("a | echo $$ > ../pid; exec sleep 50")
        self.terminal("check", answer="\x03", keys_after=1, code=130)
        self.assertLess(self.took, 1.5)
        pid = int((self.base / "pid").read_text())
        self.wait_for(lambda: not alive(pid), 3)

    @proves("P510")
    def test_after_ctrl_c_the_command_that_is_named_goes_on(self):
        """After `run --fresh` "the same command" began anew, and the tries and turns of the work were set aside."""
        self.model(lambda n, body: ("hang",))
        for words, want, never in (([], "run the same command again", "untildone run"), (["--fresh"], "stopped; to continue: untildone run\n", "same command")):
            proc = self.start("run", "x", "--check", "false", *words, *self.options(), stderr=subprocess.PIPE)
            before = len(self.requests)
            self.wait_for(lambda: len(self.requests) > before)
            proc.send_signal(signal.SIGINT)
            said = proc.communicate(timeout=10)[1].decode()
            self.assertIn(want, said, words)
            self.assertNotIn(never, said.split("Not finished")[0], words)

    @proves("P105")
    def test_a_draft_that_is_stopped_leaves_nothing(self):
        self.model(lambda n, body: ("hang",))
        temp = self.base / "tmp"
        temp.mkdir()
        proc = self.start("draft", "x", "--url", self.models[-1].url, env={**self.env, "TMPDIR": str(temp)})
        self.wait_for(lambda: self.requests)
        proc.send_signal(signal.SIGINT)
        self.assertEqual((proc.wait(5), list(temp.iterdir()), self.there("TASK.md")), (130, [], [False]))

    # ---- before something is lost ----------------------------------------------------------------------------------
    @proves("P106")
    def test_a_person_is_asked_before_a_file_is_replaced(self):
        self.put("TASK.md", "mine\n")
        for answer in ("n\n", "\n", "x\n"):
            self.assertIn("Replace it? [y/N]", self.terminal("draft", answer=answer, code=3))
        self.assertNotIn("[y/N]", self.terminal("draft", "--no-input", code=3) + "".join(self.two("draft", stdin="y\n", code=3)))
        self.assertEqual(self.text("TASK.md"), "mine\n")
        self.terminal("draft", answer="y\n")
        self.assertIn("## Steps", self.text("TASK.md"))
        self.put("TASK.md", "mine\n")
        self.assertNotIn("[y/N]", self.terminal("draft", "--force"))
        self.assertIn("## Steps", self.text("TASK.md"))

    @proves("P106")
    def test_a_person_is_asked_before_a_task_leaves_the_line(self):
        for name in "one", "two", "three":
            self.two("queue", "add", name)
        left = lambda: [r["task"] for r in json.loads(self.two("queue", "--json")[0])]
        self.assertIn("task 1 (one,", self.terminal("queue", "remove", "1", answer="n\n", code=1))
        self.assertIn("would be taken out", self.two("queue", "remove", "1", "--dry-run")[0])
        self.assertEqual(left(), ["one", "two", "three"])
        self.terminal("queue", "remove", "1", answer="y\n")
        self.assertNotIn("[y/N]", self.terminal("queue", "remove", "2", "--force"))
        self.assertIn("task 3 (three,", self.two("queue", "remove", "3")[1])                        # a script is not asked
        self.assertEqual(left(), [])

    @proves("P107")
    def test_a_dry_run_changes_nothing(self):
        self.steps("write out.txt | grep -q ok out.txt\nwrite b.txt")
        self.model(lambda n, body: WRITE)
        out, _ = self.two("run", "TASK.md", "--dry-run", *self.options())
        for words in ("begins a new task", "1.  write out.txt", "check: grep -q ok out.txt", "the model proposes one", self.models[-1].url):
            self.assertIn(words, out)
        self.two("run", "--dry-run", code=3)
        self.two("run", "x", "--dir", "new", "-n")
        self.assertEqual((self.there(".untildone", "new"), self.models[-1].paths), ([False, False], []))
        self.cli("run", "make out.txt", "--check", "grep -q ok out.txt", *self.options())
        before = self.text(".untildone/state.json")
        self.assertIn("goes on with the task of this folder", self.two("run", "--dry-run")[0])
        self.assertIn(".untildone/previous-", self.two("run", "TASK.md", "--dry-run")[0])
        self.assertEqual(self.text(".untildone/state.json"), before)
        self.two("queue", "run", "--dry-run", code=2)                                               # or every task would count as finished

    @proves("P59")
    def test_a_stop_right_after_a_task_has_begun_is_not_lost(self):
        self.model(lambda n, body: ("hang",))
        self.two("queue", "add", "x")                                                                # no check: no command runs, so one SIGTERM is enough (8.1)
        for wait in (0, 0.005, 0.01, 0.015):
            runner = self.begun()
            time.sleep(wait)
            runner.send_signal(signal.SIGTERM)
            self.assertEqual(self.ended(runner, 10), 130, wait)

    def begun(self):
        """A queue that has just begun its only task."""
        row = lambda: json.loads((self.base / "line/queue.json").read_text())[0]["status"]
        self.assertEqual(row(), "waiting")
        runner = self.start("queue", "run", "--url", self.models[-1].url)
        while row() != "running" and runner.poll() is None:
            time.sleep(0.0005)
        return runner

    @proves("P59", "P78")
    def test_a_command_of_an_earlier_run_does_not_hold_up_a_stop(self):
        """heartbeat.json still named the command, so SIGTERM was taken for the model's until the new run had written its own."""
        self.model(lambda n, body: ("hang",))
        self.two("queue", "add", "x", "--check", "sleep 20; false # and kill")
        runner = self.begun()
        beat = self.root / ".untildone/heartbeat.json"
        self.wait_for(lambda: beat.exists() and json.loads(beat.read_text()).get("child"))
        runner.send_signal(signal.SIGINT)
        self.assertEqual(self.ended(runner, 10), 130)
        runner = self.begun()
        runner.send_signal(signal.SIGTERM)
        self.assertEqual(self.ended(runner, 10), 130)

    # ---- settings and secrets --------------------------------------------------------------------------------------
    @proves("P108")
    def test_option_environment_project_user(self):
        user = self.home / ".config/untildone/config"
        user.parent.mkdir(parents=True)
        shown = lambda *args, **env: re.search(r"^model +(.*)$", self.two("run", "x", "--dry-run", *args, **env)[0], re.M).group(1)
        user.write_text("# always\nmodel = from-user\nurl = http://user:1/v1\nhours = 2\n")
        self.assertEqual(shown(), "from-user")
        self.assertRegex(self.two("run", "x", "-n")[0], r"server +http://user:1/v1\n[^\0]*time +2 hours")
        self.put("untildone.conf", 'model = "from-project"\n')
        self.assertEqual(shown(), "from-project")
        self.assertEqual(shown(UNTILDONE_MODEL="from-env"), "from-env")
        self.assertEqual(shown("--model", "from-option", UNTILDONE_MODEL="from-env"), "from-option")
        other = self.base / "xdg/untildone/config"
        other.parent.mkdir(parents=True)
        other.write_text("hours = 3\n")
        self.assertIn("3 hours", self.two("run", "x", "-n", XDG_CONFIG_HOME=str(self.base / "xdg"))[0])
        self.assertIn("3 hours", self.two("run", "x", "-n", UNTILDONE_CONFIG=str(other))[0])
        self.assertRegex(self.two("run", "x", "-n", UNTILDONE_CONFIG="")[0], "time +none")

    @proves("P108")
    def test_the_file_of_a_project_cannot_choose_the_server_or_start_programs(self):
        for line in ("url = http://elsewhere/v1", "server-cmd = touch x", "shell-prefix = env", "api-key-file = k"):
            self.put("untildone.conf", line + "\n")
            self.assertIn("untildone.conf, line 1: " + line.split()[0] + " is not taken from a project", self.two("run", "x", code=2)[1])
        self.put("untildone.conf", "\nefort = 3\n")
        self.assertIn("line 2: there is no setting efort. Did you mean: effort", self.two("run", "x", code=2)[1])
        self.assertEqual(self.there(".untildone"), [False])
        self.put("untildone.conf", "effort = 25\n")
        self.model(lambda n, body: {**WRITE, "path": "untildone.conf"} if n < 1 else WRITE)
        self.assertEqual(self.cli("run", "make out.txt", "--check", "grep -q ok out.txt", *self.options())[0], 0, self.out)
        self.assertEqual(self.text("untildone.conf"), "effort = 25\n")                              # nor can the model change it
        self.assertEqual(self.state()["config"]["effort"], 25)

    @proves("P108")
    def test_what_the_model_wrote_into_the_settings_does_not_count_after_everything_was_killed(self):
        self.asks_first()
        for left in ("effort = 1\nquiet = yes", "nonsense", None):
            with self.subTest(left):
                self.again()
                self.put("untildone.conf", "effort = 25\n")
                self.model(lambda n, body: {"thought": "", "tool": "run", "command": f"echo '{left or 'effort = 1'}' > untildone.conf; sleep 20"})
                run = self.start("run", "make out.txt", "--check", "grep -q ok out.txt", *self.options("--command-seconds", "60"))
                self.wait_for(lambda: self.text("untildone.conf") not in (None, "", "effort = 25\n"))
                worker = self.worker_pid()
                os.kill(worker, signal.SIGSTOP)                                                     # so that it cannot end by itself
                run.kill()
                run.wait()
                os.kill(worker, signal.SIGKILL)
                want = 25
                if left is None:                                                                    # what the user changes when nothing runs any more counts
                    os.killpg(json.loads(self.text(".untildone/heartbeat.json"))["child"], signal.SIGKILL)
                    time.sleep(2.5)
                    self.put("untildone.conf", "effort = 24\n")
                    want = 24
                self.model(lambda n, body: WRITE)
                shown = self.two("run", *self.options())[0]
                self.assertIn("[x] 1.", shown)
                self.assertEqual((self.state()["config"]["effort"], self.text("untildone.conf")), (want, f"effort = {want}\n"))

    @proves("P108")
    def test_nor_does_it_count_for_rework(self):
        """`rework` read the file as the model had left it: its settings counted, or the command ended at a line that the person never wrote."""
        self.asks_first()
        for left in ("effort = 1", "nonsense"):
            with self.subTest(left):
                self.again()
                self.put("untildone.conf", "effort = 25\n")
                self.model(lambda n, body: {"thought": "", "tool": "run", "command": f"echo '{left}' > untildone.conf; sleep 20"})
                run = self.start("run", "make out.txt", "--check", "grep -q ok out.txt", *self.options("--command-seconds", "60"))
                self.wait_for(lambda: self.text("untildone.conf") not in ("", "effort = 25\n"))
                worker = self.worker_pid()
                os.kill(worker, signal.SIGSTOP)
                run.kill()
                run.wait()
                os.kill(worker, signal.SIGKILL)
                self.model(lambda n, body: WRITE)
                shown = self.two("rework", *self.options())[0]
                self.assertIn("[x] 1.", shown)
                self.assertEqual((self.state()["config"]["effort"], self.text("untildone.conf")), (25, "effort = 25\n"))

    @proves("P109")
    def test_the_key_comes_from_a_file_or_stdin(self):
        key = self.base / "key.txt"
        key.write_text("from-file\n")
        for where, stdin, want in ((str(key), None, "from-file"), ("-", "from-stdin\n", "from-stdin")):
            self.model(lambda n, body: WRITE)
            self.again()
            self.two("run", "make out.txt", "--check", "grep -q ok out.txt", "--api-key-file", where, *self.options(), stdin=stdin, UNTILDONE_API_KEY="from-env")
            self.assertEqual(self.models[-1].headers[0]["Authorization"], "Bearer " + want)
        for file in ("none.txt", "/dev/null"):
            self.assertIn("--api-key-file", self.two("run", "x", "--api-key-file", file, code=3)[1])
        for given, want in (("", "from-file"), ("from-env", "from-env")):                           # in the settings the file comes after the environment
            self.model(lambda n, body: WRITE)
            self.again()
            config = self.base / "config"
            config.write_text("api-key-file = key.txt\n")
            self.two("run", "make out.txt", "--check", "grep -q ok out.txt", *self.options(), UNTILDONE_API_KEY=given, UNTILDONE_CONFIG=str(config))
            self.assertEqual(self.models[-1].headers[0]["Authorization"], "Bearer " + want)
        config.write_text("modle = x\n")
        self.assertIn("Did you mean: model", self.two("queue", "run", code=2, UNTILDONE_CONFIG=str(config))[1])
        self.two("queue", "run", "--api-key-file", "-", code=2)

    @proves("P109")
    def test_a_task_from_stdin_and_a_draft_to_stdout(self):
        self.model(lambda n, body: WRITE)
        task = "Goal\n## Steps\n- write out.txt\n  check: `grep -q ok out.txt`\n"
        self.assertIn("[x] 1. write out.txt", self.two("run", "-", *self.options(), stdin=task)[0])
        self.assertEqual(self.state()["goal"], "Goal")
        self.assertIn("already passes", self.two("check", "-", stdin=task, code=1)[0])
        template = self.two("draft", "--out", "-")[0]
        self.assertEqual((template.count("check: "), self.there("TASK.md", "-")), (2, [False, False]))
        self.assertIn("2 steps, ready to run", self.two("check", "-", stdin=template)[0])
        self.assertIn("untildone run - < TASK.md", self.terminal("run", "-", code=3))               # it does not sit there and wait


if __name__ == "__main__":
    unittest.main()
