"""The first ten minutes with the program: what goes wrong then, what is said about it, and that nothing is left behind. Only the version in Go does this."""
import json
import os
import re
import unittest

from harness import WRITE, Case, proves
from test_people import People as _People


@unittest.skipUnless(os.environ.get("UNTILDONE_BIN"), "the Python version is not changed any more")
class First(Case):
    two, terminal = _People.two, _People.terminal

    def setUp(self):
        super().setUp()
        for name in ("NO_COLOR", "FORCE_COLOR", "PAGER", "LESS", "XDG_CONFIG_HOME"):
            self.env.pop(name, None)
        self.env["TERM"] = "xterm"

    def left(self):
        return sorted(p.name for p in self.root.iterdir())

    # ---- the model server ------------------------------------------------------------------------------------------
    @proves("P120")
    def test_an_ollama_without_a_model(self):
        url = self.model(lambda n, body: WRITE, models=(), unknown=("qwen3:1.7b", None), props=False).url
        for command in ("run", "draft"):
            for model, name in (((), "qwen3:1.7b"), (("--model", "qwen3:1.7b"), "qwen3:1.7b")):
                said = self.two(command, "make out.txt", "--url", url, *model, code=3)[1]
                self.assertIn(f"has no model yet. With Ollama: ollama pull {name}\n", said)
        self.assertEqual(self.requests, [])

    @proves("P120")
    def test_a_model_that_is_not_there(self):
        url = self.model(lambda n, body: WRITE, models=("a:1b", "b:2b"), unknown=("c:3b",)).url
        for command in ("run", "draft"):
            said = self.two(command, "make out.txt", "--url", url, "--model", "c:3b", code=3)[1]
            for words in ("a:1b, b:2b", "--model", "ollama pull c:3b"):
                self.assertIn(words, said)

    @proves("P120")
    def test_the_end_of_the_address_is_missing(self):
        url = self.model(lambda n, body: WRITE, props=False).url
        for command in (["run", "x"], ["draft", "x"], ["run", "x", "--model", "bad"]):
            self.assertIn(f"but {url} does.", self.two(*command, "--url", url.removesuffix("/v1"), code=3)[1])
        self.two("bench", "init")
        self.assertIn(f"but {url} does.", self.two("bench", "run", "bench", "--url", url.removesuffix("/v1"), code=3)[1])

    @proves("P120")
    def test_what_is_no_address(self):
        for url, words in (("", "is empty"), ("ftp://x", "no address"), ("http://", "no address"), ("http://a b", "no address")):
            for command in (["run", "x"], ["draft", "x"], ["run", "x", "--dry-run"]):
                said = self.two(*command, "--url", url, code=3)[1]
                self.assertEqual((words in said, "http://127.0.0.1:11434/v1" in said), (True, True), (url, said))
        self.assertEqual(self.left(), ["a.txt"])
        self.assertIn("server  http://127.0.0.1:11434/v1", self.two("run", "x", "--dry-run", UNTILDONE_URL="")[0])      # a variable that is empty is not set

    @proves("P125")
    def test_a_draft_does_not_wait_for_a_server_that_only_fails(self):
        url = self.model(lambda n, body: ("http", 500, "out of memory")).url
        out, said = self.two("draft", "make out.txt", "--url", url, code=3)
        self.assertEqual((out, "keeps failing" in said, "out of memory" in said, self.left()), ("", True, True, ["a.txt"]), said)

    @proves("P125")
    def test_a_run_shows_what_the_server_says(self):
        url = self.model(lambda n, body: ("http", 500, "out of memory")).url
        seen = self.terminal("run", "make out.txt", "--check", "false", "--url", url, answer="\x03", keys_after=9, code=130)
        self.assertRegex(seen, r"the model server[^\r\n]*: HTTP 500: [^\r\n]*out of memory")
        self.assertNotIn("starting: ", seen)

    # ---- the task and the folder -----------------------------------------------------------------------------------
    @proves("P121")
    def test_a_mistake_leaves_nothing_behind(self):
        (self.root / "sub").mkdir()
        self.put("empty.md", "\n")
        for words, code, said in ((["run"], 3, "untildone draft"), (["run", "--dir", "new"], 3, "nothing to continue"), (["run", "TASK.md"], 3, "TASK.md does not exist. Write one with: untildone draft"),
                                  (["run", "todo.txt"], 3, "--out todo.txt"), (["run", "empty.md"], 3, "empty.md is empty"), (["run", "sub"], 3, "untildone run --dir sub"),
                                  (["run", "x", "--dir", "a.txt"], 3, "a.txt is a file"), (["draft", "--dir", "new"], 3, "mkdir -p "), (["draft", "--out", "sub"], 3, "sub is a folder"),
                                  (["check", "--dir", "new"], 3, "there is no folder"), (["check", "sub"], 3, "untildone check --dir sub"), (["run", " "], 2, "the task is empty"), (["run", ""], 2, "the task is empty"),
                                  (["queue", "add", ""], 2, "the task is empty"), (["run", "x", "--hours", "-1"], 2, "--hours cannot be less than 0"), (["run", "x", "--think=-1"], 2, "cannot be less than 0"), (["run", "x", "--think", "maybe"], 2, "on, off or a number"), (["queue", "run", "--effort=-1"], 2, "--effort cannot be less than 0"),
                                  (["run", "x", "--dir", self.home], 3, "mkdir my-project"), (["run", "--fresh"], 2, "untildone run TASK.md --fresh"), (["queue", "run", "--fresh"], 2, "no --fresh")):
            out, err = self.two(*words, code=code)
            self.assertEqual((out, said in err, "Errno" in err), ("", True, False), (words, err))
            self.assertEqual(self.left(), ["a.txt", "empty.md", "sub"], words)

    @proves("P121")
    def test_a_task_that_lies_in_the_project_folder_is_named(self):
        (self.root / "new").mkdir()
        self.two("draft", "--dir", "new")
        for words in (["run"], ["queue", "add"]):
            err = self.two(*words, "TASK.md", "--dir", "new", code=3)[1]
            self.assertIn("there is one in new. Name it with its folder: new/TASK.md", err)

    @proves("P121")
    def test_the_commands_that_draft_names_work(self):
        said = self.two("draft")[1]
        self.assertIn("wrote TASK.md. ", said)
        self.assertIn("\n  untildone check\n  untildone run TASK.md\n", said)
        self.two("draft", "--out", "my task.md")
        self.assertIn("2 steps, ready to run", self.two("check", "my task.md")[0])
        said = self.two("draft", "--dir", self.home)[1]
        words = re.search(r"\n  untildone (run .*) --dir my-project\n", said).group(1).split()                  # the home folder itself is refused
        self.assertIn("begins a new task", self.two(*words, "--dir", "my-project", "--dry-run")[0])

    @proves("P121")
    def test_draft_names_the_model_that_was_given_to_it(self):
        url = self.model(lambda n, body: "nothing", models=("a:1b", "b:2b"), unknown=()).url
        said = self.two("draft", "write out.txt", "--url", url, "--model", "b:2b")[1]
        self.assertIn(f"\n  untildone run TASK.md --model b:2b --url {url}\n", said)                             # else the first model of the server would work on it
        self.assertIn("\n  untildone run TASK.md\n", self.two("draft", "write out.txt", "--force", UNTILDONE_URL=url, UNTILDONE_MODEL="b:2b")[1])

    # ---- what came of it -------------------------------------------------------------------------------------------
    @proves("P122")
    def test_the_report_names_what_is_new_and_what_was_there(self):
        self.steps("write a.txt | grep -q a a.txt\nwrite out.txt | grep -q ok out.txt")
        self.run_task(lambda n, body: WRITE, task="TASK.md")
        self.assertIn("  new files: out.txt\n", self.out)
        self.assertRegex(self.out, r"\[x\] 1\. .*passed without any work")
        self.assertNotRegex(self.out, r"\[x\] 2\. .*passed without any work")

    @proves("P122")
    def test_the_status_of_a_run_that_was_stopped_or_could_not_start(self):
        self.model(lambda n, body: ("hang",))
        self.terminal("run", "x", "--check", "false", *self.options("--first-token-seconds", "60"), answer="\x03", keys_after=3, code=130)
        seen = self.terminal("status")
        self.assertEqual((seen.startswith("stopped: 0/1 steps"), "untildone run" in seen), (True, True), seen)
        self.assertEqual(json.loads(self.two("status", "--json")[0])["status"], "running")                      # for programs as ever
        self.model(lambda n, body: WRITE, models=("a:1b",), unknown=("c:3b",))
        self.two("run", *self.options("--model", "c:3b"), code=3)
        self.assertRegex(self.two("status")[0], r"^not started: .*\n[^\0]*ollama pull c:3b")
        self.two("run", *self.options("--model", "a:1b", "--attempts", "1"), code=2)
        self.assertNotIn("ollama pull", self.two("status")[0])

    @proves("P123")
    def test_the_same_task_again_from_the_beginning(self):
        same = ("make out.txt", "--check", "grep -q ok out.txt")
        self.assertEqual(self.run_task(lambda n, body: {**WRITE, "content": "no\n"}, "--effort", "2"), 5, self.out)
        self.assertEqual(self.run_task(lambda n, body: WRITE), 5, self.out)                                     # what was given up stays given up
        self.assertIn("--fresh", self.terminal("status"))
        self.assertIn("begins a new task", self.two("run", *same, "--fresh", "--dry-run")[0])
        self.assertEqual(self.run_task(lambda n, body: WRITE, "--fresh"), 0, self.out)
        self.assertEqual(len(list((self.root / ".untildone").glob("previous-*/state.json"))), 1)
        self.put("untildone.conf", "fresh = yes\n")
        self.assertIn("only as the option", self.two("run", *same, code=2)[1])

    @proves("P124")
    def test_the_line_says_why_a_task_could_not_run(self):
        for name in "one", "two":
            (self.base / name).mkdir()
            self.two("queue", "add", "make out.txt", "--check", "grep -q ok out.txt", "--dir", self.base / name)
        self.assertIn("in line already, as task 1", self.two("queue", "add", "make out.txt", "--check", "grep -q ok out.txt", "--dir", self.base / "one")[1])
        self.two("queue", "remove", "3")
        (self.base / "two/untildone.conf").write_text("hours = lots\n")
        url = self.model(lambda n, body: WRITE, models=("a:1b",), unknown=("c:3b",)).url
        out = self.two("queue", "run", "--url", url, "--model", "c:3b", code=1)[0]
        self.assertRegex(out, r"\[!\] 1\. .*could not run \(exit 3\): .*ollama pull c:3b")
        self.assertRegex(out, r"\[!\] 2\. .*could not run \(exit 2\): .*untildone.conf, line 1: hours takes a number")

    @proves("P124")
    def test_a_task_whose_check_does_not_pass_has_no_tick_in_the_line(self):
        self.two("queue", "add", "make out.txt", "--check", "false")
        self.model(lambda n, body: WRITE)
        seen = self.terminal("queue", "run", *self.options("--effort", "2"), code=1, limit=60)
        self.assertRegex(self.two("queue")[0], r"\[~\] 1\. .*some checks do not pass")
        self.assertNotIn("untildone log", seen)                                                                 # one voice says what to do next: the queue

    @proves("P712")
    def test_the_line_ends_with_1_when_a_project_failed(self):
        self.model(lambda n, body: WRITE)
        run = ("queue", "run", *self.options("--effort", "2", "--rework", "0"))
        self.two("queue", "add", "make out.txt", "--dir", "unproven")
        self.two(*run, code=0)                                                                                  # not proven is not failed
        self.two("queue", "add", "make out.txt", "--check", "test -e fine", "--dir", "bad")
        self.two("queue", "add", "make out.txt", "--check", "grep -q ok out.txt", "--dir", "good")
        self.two(*run, code=1)
        self.assertRegex(self.two("queue")[0], r"\[x\] 3\. ")                                                   # the one behind it was worked on
        self.two(*run, code=1)                                                                                  # it has failed still
        (self.root / "bad" / "fine").touch()
        self.two("rework", "--dir", "bad", *self.options("--effort", "2"), code=0)
        self.two(*run, code=0)

    @proves("P502")
    def test_the_line_says_where_to_see_what_a_finished_task_still_needs(self):
        self.model(lambda n, body: WRITE)
        self.two("queue", "add", "make out.txt", "--check", "grep -q ok out.txt", "--dir", "good")
        self.two("queue", "add", "make out.txt", "--check", "false", "--dir", "bad")
        self.two("queue", "run", *self.options("--effort", "2", "--rework", "0"), code=1)
        seen = self.terminal("queue")
        self.assertRegex(seen, r"untildone status \S*bad")
        self.assertNotRegex(seen, r"untildone status \S*good")


if __name__ == "__main__":
    unittest.main()
