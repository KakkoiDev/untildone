"""One turn: what is sent, what may be answered, and what stops a model that does not get anywhere."""
import json
import os
import shutil
import subprocess
import time
import unittest

from harness import LOOK, WRITE, Case, head, kind, offered, proves, shell, step_of, wants_file


def name(path, tool="write_file"):
    """Only the name of the file, as the schema asks; its content is a reply of its own."""
    return {"thought": "", "tool": tool, "path": path}


class LooksAfterChecks(Case):
    @proves("P30")
    def test_what_the_checks_of_finished_work_write_is_not_taken_for_the_model_changing_something(self):
        """Real: after a check of a finished step had written its database again, a `read_file` counted as a change. With a check that
        writes something new every time, every look counted, and a model that only looked was never stopped for it."""
        self.steps("""
            write a.txt | date +%N > log.txt; grep -q a a.txt
            write b.txt | grep -q good b.txt
        """)

        def script(n, body):
            text = body["messages"][-1]["content"]
            if wants_file(body) or kind(body) == "action":
                if step_of(body) == 2:
                    return {**WRITE, "path": "b.txt", "content": "bad\n"} if n < 2 else {"thought": "", "tool": "read_file", "path": "a.txt"}
                return {**WRITE, "path": "a.txt", "content": "a\n"}
            return {"command": "none"}
        self.run_task(script, "--rework", "0", "--attempts", "1", "--hours", "0.1", task="TASK.md", check="")
        looks = [t for t in self.journal("turn") if t["tool"] == "read_file"]
        self.assertTrue(looks, self.out)
        self.assertEqual([t["changed"] for t in looks], [False] * len(looks), self.out)
        self.assertIn("read_file is not available", self.journal("attempt_over")[0]["why"], self.out)   # only looked: it is no longer offered


class EachFile(Case):
    @proves("P1143")
    def test_each_program_that_is_missing_is_asked_for(self):
        """Real: a 40B model wrote the first of four files, and read the task for 77 turns. It writes what it is asked for, and looks when it is asked what to do."""
        texts = {"lexer.py": "def words(text):\n    return text.split()\n", "mini.py": "import sys\nfrom lexer import words\n\nprint(words(sys.argv[1])[1])\n"}

        def script(n, body):
            if wants_file(body):
                return "```\n" + texts[next(f for f in texts if wants_file(body, f))] + "```"
            return {"thought": "", "tool": "run", "command": f"echo look {n}"} if kind(body) == "action" else {"command": "none"}
        for off in "", "each-file":
            with self.subTest(off=off):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                self.steps("Write lexer.py, which cuts the text into words, and mini.py, which prints the number. | python3 mini.py 'print 1' > out.txt; grep -qx 1 out.txt")
                self.assertEqual(self.run_task(script, "--rework", "0", "--effort", "1", task="TASK.md", check=""), 5 if off else 0, self.out)
                self.assertEqual([e["path"] for e in self.journal("straight_to_file")][:2], ["lexer.py", "mini.py"][:1 if off else 2], self.journal("straight_to_file"))


class CutCommand(Case):
    @proves("P1147")
    def test_a_command_that_was_cut_at_a_quote_is_not_run(self):
        """Real: `grep -n "def f" x.py` arrived as `grep -n `, and the model read three times how grep is used."""
        self.steps("write a.txt | grep -q good a.txt")

        def script(n, body):
            return {"thought": "", "tool": "run", "command": "touch b.txt; grep -n " if n == 0 else "echo good > a.txt"}
        self.assertEqual(self.run_task(script, task="TASK.md", check=""), 0, self.out)
        self.assertFalse((self.root / "b.txt").exists())
        self.assertEqual([e["command"] for e in self.journal("command_cut")], ["touch b.txt; grep -n "])
        self.assertIn("ended at a double quote", json.dumps(self.requests))


class Requests(Case):
    @proves("P27")
    def test_the_shape_of_a_request(self):
        self.asks_first()
        self.assertEqual(self.run_task(lambda n, body: WRITE), 0, self.out)
        body = self.requests[0]
        self.assertEqual({k: body[k] for k in ("model", "stream", "temperature", "max_tokens", "stream_options", "reasoning_budget_tokens", "chat_template_kwargs", "reasoning_effort")},
                         {"model": "bad", "stream": True, "temperature": 0.2, "max_tokens": 2048, "stream_options": {"include_usage": True}, "reasoning_budget_tokens": 0,
                          "chat_template_kwargs": {"enable_thinking": False}, "reasoning_effort": "none"})
        self.assertEqual([m["role"] for m in body["messages"]], ["system", "user"])
        form = body["response_format"]
        self.assertEqual((form["type"], form["json_schema"]["strict"]), ("json_schema", True))
        for tool, properties in offered(body).items():
            self.assertEqual(list(properties)[:2], ["thought", "tool"], tool)

    @proves("P27")
    def test_without_a_schema_and_with_thinking(self):
        # when a thought is asked for is P1240; this test is about the thought itself, so every choice asks for one
        self.env["UNTILDONE_WITHOUT"] = "thinks-when-stuck"
        self.assertEqual(self.run_task(lambda n, body: WRITE, "--no-constrain", "--think", "1000"), 0, self.out)
        body = self.requests[0]
        self.assertFalse({"response_format", "chat_template_kwargs", "reasoning_effort"} & set(body))
        self.assertEqual((body["reasoning_budget_tokens"], body["reasoning_budget_message"]), (200, self.ENOUGH))

    @proves("P1152")
    def test_a_model_that_thinks_is_shown_short_thoughts(self):
        for off in ("", "shown-thoughts"):
            for given in (("--think", "on", "--ctx", "32768"), ("--think", "on", "--ctx", "8192"), ("--ctx", "32768")):
                with self.subTest(off=off, given=given):
                    self.again()
                    self.env["UNTILDONE_WITHOUT"] = off
                    self.assertEqual(self.run_task(lambda n, body: WRITE, *given), 0, self.out)
                    system, *shown, work = self.requests[0]["messages"]
                    self.assertEqual((system["role"], work["role"]), ("system", "user"))
                    if off or "--think" not in given or "8192" in given:
                        self.assertEqual(shown, [])
                        continue
                    self.assertEqual([m["role"] for m in shown], ["user", "assistant"] * 4)
                    for m in shown[1::2]:
                        self.assertLess(len(m["reasoning_content"]), 500)
                        self.assertIn("tool", json.loads(m["content"]))
                    self.assertNotIn("reasoning_content", work)

    @proves("P1240")
    def test_a_model_that_thinks_is_asked_for_a_thought_only_when_the_work_does_not_get_on(self):
        """In six runs of a project a 40B model thought 35,664 tokens before choosing its actions, one line each. Asked for a thought only after a
        turn that brought nothing new, it built the same project in 3.2 to 3.6 minutes (4.2 to 11.9 before), right in 3 runs of 3."""
        self.put("a.txt", "one\n")
        for off in ("", "thinks-when-stuck"):
            with self.subTest(off=off):
                self.again()
                self.put("a.txt", "one\n")
                self.env["UNTILDONE_WITHOUT"] = off
                self.assertEqual(self.run_task(lambda n, body: LOOK if n < 3 else WRITE, "--think", "on"), 0, self.out)
                asked = [body["reasoning_budget_tokens"] for body in self.requests if kind(body) == "action"]
                if off:
                    self.assertEqual(asked[:3], [1000] * 3, asked)
                    continue
                self.assertEqual(asked[0], 0, asked)               # the first choice of an attempt: nothing has failed yet
                self.assertIn(1000, asked[1:3], asked)             # the same look again brought nothing new

    @proves("P1242")
    def test_after_a_change_that_left_the_check_failing_a_model_that_thinks_thinks_again(self):
        """Without a thought a 40B model wrote the files of a hard step five times in a row, each with another failure, which counted as getting on:
        3 runs of 3 lost that attempt. With a thought after every miss the step took 2.9 minutes of a project and not 5.7."""
        for off in ("", "thinks-after-a-miss"):
            with self.subTest(off=off):
                self.again()
                self.env["UNTILDONE_WITHOUT"] = off
                written = []

                def script(n, body):
                    if kind(body) == "action":
                        return {k: v for k, v in WRITE.items() if k != "content"}
                    written.append(n)
                    return {**WRITE, "content": "ok\n" if len(written) > 2 else "no %d\n" % len(written)}   # two misses, each with another content
                self.assertEqual(self.run_task(script, "--think", "on"), 0, self.out)
                asked = [body["reasoning_budget_tokens"] for body in self.requests if kind(body) == "action"]
                self.assertEqual(asked[0], 0, asked)                               # the first try is free
                self.assertEqual(asked[1:3], [0, 0] if off else [1000, 1000], asked)  # a new failure each time: without the rule that is getting on

    ENOUGH = "\n\nI have thought enough; time to act.\n"

    THINKING = {"reasoning_budget_tokens", "chat_template_kwargs", "reasoning_effort"}

    @proves("P27", "P24")
    def test_a_model_may_think_up_to_a_limit(self):
        """Some models work better when they think. With 1,000 tokens Flint was right three times of three in 6 to 10 minutes. A server without limits is cut off."""
        self.asks_first()
        # when a thought is asked for is P1240; this test is about the thought itself, so every choice asks for one
        self.env["UNTILDONE_WITHOUT"] = "act-now,thinks-when-stuck"
        self.assertEqual(self.run_task(lambda n, body: ("think", 200_000) if n < 2 else ("thinks", 17_000, WRITE, False), "--think", "on"), 0, self.out)
        for body in self.requests:
            self.assertEqual({k: body.get(k) for k in self.THINKING}, {"reasoning_budget_tokens": 1000, "chat_template_kwargs": None, "reasoning_effort": None})
            self.assertEqual(body["reasoning_budget_message"], self.ENOUGH)
        self.assertEqual([(r["cut"], 24000 < r["thinking"] <= 24100) for r in self.journal("no_action")], [("thinking", True)] * 2)   # a server that ends the thought at 4,000 tokens (17,000 here) comes first

    @proves("P151")
    def test_after_a_thought_without_an_action_it_acts_without_thinking(self):
        """A 40B model thought for minutes, turn after turn, and did nothing."""
        self.asks_first()
        # when a thought is asked for is P1240; this test is about the thought itself, so every choice asks for one
        self.env["UNTILDONE_WITHOUT"] = "thinks-when-stuck"
        self.assertEqual(self.run_task(lambda n, body: ("think", 200_000) if n < 1 else WRITE, "--think", "on"), 0, self.out)
        self.assertEqual([(b["reasoning_budget_tokens"], b.get("reasoning_effort")) for b in self.requests[:2]], [(1000, None), (0, "none")])

    @proves("P150")
    def test_a_form_is_filled_in_without_thinking(self):
        """The same model spent a third of a run on what the questions of the plan might mean."""
        def script(n, body):
            return {"steps": [{"asked": "a file", "file": "out.txt", "do": "Hold ok", "contains": ["ok"]}]} if kind(body) != "action" else WRITE
        for off in ("", "think-to-act"):
            with self.subTest(off=off):
                self.again()
                self.asks_first()
                self.env["UNTILDONE_WITHOUT"] = ",".join(filter(None, (off, "thinks-when-stuck")))   # when a thought is asked for is P1240
                self.run_task(script, "--think", "on", task="Write out.txt with ok in it. Then write a note.", check="")
                asked = [b["reasoning_budget_tokens"] < 1000 for b in self.requests if kind(b) != "action"]
                acted = [b["reasoning_budget_tokens"] < 1000 for b in self.requests if kind(b) == "action"]
                self.assertEqual((set(asked), set(acted)), ({not off}, {False}), [kind(b) for b in self.requests])

    @proves("P168")
    def test_an_answer_without_a_thought_gets_no_room_for_one(self):
        """80 tokens were asked for one line and 8,080 were sent: the line came, and 30,000 characters after it."""
        self.asks_first()
        choose = {k: v for k, v in WRITE.items() if k != "content"}
        # when a thought is asked for is P1240; this test is about the thought itself, so every choice asks for one
        self.env["UNTILDONE_WITHOUT"] = ",".join(filter(None, (self.env.get("UNTILDONE_WITHOUT", ""), "thinks-when-stuck")))
        self.assertEqual(self.run_task(lambda n, body: choose if kind(body) == "action" else WRITE, "--think", "on"), 0, self.out)
        room = {"reasoning_effort" in b: b["max_tokens"] for b in self.requests}
        self.assertLessEqual(room[True], 2048, room)
        self.assertGreater(room[False], 2048, room)

    @proves("P153")
    def test_a_file_is_written_out_without_thinking(self):
        """Asked for a whole file with thinking on, a 40B model wrote "<tool_call>" for ever, 4 times of 4; its thought had ended in the right decision."""
        for off in ("", "write-quietly"):
            with self.subTest(off=off):
                self.again()
                self.asks_first()
                self.env["UNTILDONE_WITHOUT"] += "," + off
                choose = {k: v for k, v in WRITE.items() if k != "content"}
                # when a thought is asked for is P1240; this test is about the thought itself, so every choice asks for one
                self.env["UNTILDONE_WITHOUT"] = ",".join(filter(None, (self.env.get("UNTILDONE_WITHOUT", ""), "thinks-when-stuck")))
                self.assertEqual(self.run_task(lambda n, body: choose if kind(body) == "action" else WRITE, "--think", "on"), 0, self.out)
                acted = [b for b in self.requests if kind(b) == "action"]
                wrote = [b for b in self.requests if wants_file(b)]
                self.assertTrue(acted and wrote)
                self.assertEqual({b["reasoning_budget_tokens"] for b in acted}, {1000})
                self.assertEqual({(b["reasoning_budget_tokens"] == 0, b["messages"][-1]["role"] == "assistant") for b in wrote}, {(not off, not off)})

    @proves("P154")
    def test_the_whole_disk_is_not_searched(self):
        """Two searches for examples in / were half of a run."""
        for off in ("", "search-here"):
            with self.subTest(off=off):
                self.again()
                self.asks_first()
                self.env["UNTILDONE_WITHOUT"] += "," + off
                # `find` of our own, so that nothing is really searched
                tools = self.home / "tools"
                tools.mkdir(exist_ok=True)
                (tools / "find").write_text(f"#!/bin/sh\necho \"$@\" >> {self.home}/searched\n")
                (tools / "find").chmod(0o755)
                self.env["PATH"] = f"{tools}:{self.env['PATH']}"
                (self.home / "searched").unlink(missing_ok=True)
                replies = [shell("find / -name '*.x' | head"), shell("find . -name '*.x'")]
                self.assertEqual(self.run_task(lambda n, body: replies.pop(0) if replies and kind(body) == "action" else WRITE), 0, self.out)
                searched = (self.home / "searched").read_text().split("\n")
                self.assertEqual((any(s.startswith("/ ") for s in searched), any(s.startswith(". ") for s in searched)), (bool(off), True), searched)
                self.assertEqual(len(self.journal("search_refused")), 0 if off else 1)

    @proves("P158")
    def test_a_file_ends_where_its_code_block_is_closed(self):
        """Real: "Wait, I need the complete program", and 27,000 characters after a file that was finished."""
        late = "".join(f"I could also say it in way {n}.\n" for n in range(600))
        for off, text, whole in (("", "ok\n```\n\n" + late, True), ("file-ends", "ok\n```\n\n" + late, False), ("", "ok\nRun it:\n```sh\nls\n```\n\nmore\n```\n", None)):
            with self.subTest(off=off, whole=whole):
                self.again()
                (self.root / "out.txt").unlink(missing_ok=True)
                self.env["UNTILDONE_WITHOUT"] = off
                self.run_task(lambda n, body: text if wants_file(body) else {k: v for k, v in WRITE.items() if k != "content"})
                said = [r["reply"] for r in map(json.loads, self.text(".untildone/transcript.jsonl").splitlines()) if r["reply"].startswith("ok")][0]
                if whole is None:
                    self.assertEqual(self.text("out.txt"), "ok\nRun it:\n```sh\nls\n```\n\nmore\n")      # a block inside the file does not end it
                else:
                    self.assertEqual(len(said) < 100, whole)
                    if whole:
                        self.assertEqual(self.text("out.txt"), "ok\n")

    @proves("P27")
    def test_thinking_switched_off_in_words(self):
        self.assertEqual(self.run_task(lambda n, body: WRITE, "--think", "off"), 0, self.out)
        self.assertEqual((self.requests[0]["reasoning_budget_tokens"], self.requests[0]["reasoning_effort"]), (0, "none"))

    @proves("P27")
    def test_two_runs_draw_differently(self):
        seeds = []
        for _ in range(2):
            self.again()
            self.run_task(lambda n, body: WRITE)
            seeds.append(self.requests[0]["seed"])
        self.assertNotEqual(*seeds)

    @proves("P114")
    def test_a_key_in_a_reply_of_the_model_is_in_no_record(self):
        key = "sk-SECRET123456"
        self.env["UNTILDONE_API_KEY"] = key
        self.model(lambda n, body: {"thought": "the key is " + key, "tool": "run", "command": "true " + key} if n < 2 else WRITE)
        code, out = self.cli("run", "make out.txt say ok", "--check", "grep -q ok out.txt", *self.options("--hours", "0.1"))
        self.assertEqual(code, 0, out)
        self.assertEqual([str(p) for p in self.root.rglob("*") if p.is_file() and key.encode() in p.read_bytes()], [])

    @proves("P114")
    def test_a_password_in_the_address_of_the_server_is_in_no_record(self):
        self.model(lambda n, body: WRITE)
        address = self.models[-1].url.replace("://", "://me:my-PASSWORD-1@") + "?key=my-PASSWORD-1"
        for how in ("option", "environment"):
            with self.subTest(how):
                self.again()
                given = ["--url", address] if how == "option" else []
                self.env.update({} if given else {"UNTILDONE_URL": address})
                code, out = self.cli("run", "make out.txt say ok", "--check", "grep -q ok out.txt", "--hours", "0.03", *given)
                self.assertEqual(code, 0, out)
                self.assertNotIn("my-PASSWORD-1", out + self.cli("status", "--json")[1] + self.cli("run", "--dry-run", *given)[1])
                self.assertEqual([str(p) for p in self.root.rglob("*") if p.is_file() and b"my-PASSWORD-1" in p.read_bytes()], [])

    @proves("P36")
    def test_key_model_and_window(self):
        self.env["UNTILDONE_API_KEY"] = "secret"
        for server, extra, ctx in (({"n_ctx": 100_000}, (), 16384), ({"n_ctx": 5000}, (), 5000), ({"props": False}, (), 8192), ({"n_ctx": 9000}, ("--ctx", "4000"), 4000),
                                   ({"props": False, "loaded": [{"name": "one", "context_length": 6000}]}, (), 6000)):
            with self.subTest(server=server, extra=extra):
                self.again()
                self.assertEqual(self.run_task(lambda n, body: WRITE, *extra, server={"models": ("one", "two"), **server}), 0, self.out)
                started = self.journal("worker_start")[0]
                self.assertEqual((started["ctx"], started["model"], self.requests[0]["model"], self.requests[0]["max_tokens"]), (ctx, "one", "one", min(8192, ctx // 4)))
                self.assertEqual(self.models[-1].headers[0].get("Authorization"), "Bearer secret")

    @proves("P114")
    def test_the_key_goes_to_the_server_and_nowhere_else(self):
        key = "sk-SECRET123456"

        def script(n, body):
            if n < 2:
                return "http", 401, "Incorrect API key provided: " + key
            if kind(body) != "action":
                return "x"
            return shell(("env", "grep -rn . .untildone", "printf 'sk-%s\\n' SECRET123456; false")[n - 2]) if n < 5 else WRITE
        self.env["UNTILDONE_API_KEY"] = key
        self.model(script)
        proc = self.start("run", "make out.txt say ok", "--check", "grep -q ok out.txt", *self.options("--hours", "0.1"))
        args = set()
        while proc.poll() is None:
            args.add(subprocess.run(["ps", "-A", "-o", "args="], capture_output=True, text=True).stdout)
            time.sleep(0.1)
        out = proc.communicate()[0].decode()
        self.assertEqual(proc.returncode, 0, out)
        self.assertTrue(all(h.get("Authorization") == "Bearer " + key for h in self.models[-1].headers))
        self.assertNotIn(key, out + self.cli("status", "--json")[1] + self.cli("log")[1])
        self.assertFalse([text for text in args if key in text])
        self.assertEqual([str(p) for p in self.root.rglob("*") if p.is_file() and key.encode() in p.read_bytes()], [])
        said = [json.dumps(r["messages"]) for r in self.requests]
        self.assertFalse([text for text in said if "UNTILDONE_API_KEY=" in text])
        self.assertIn("provided: ***", self.text(".untildone/journal.jsonl"))

    @proves("P36")
    def test_a_key_with_the_end_of_its_line_still_works(self):
        """An env file with the line ends of Windows gives "sk-...\\r". No request could be made with it, and the run waited for a server that was there."""
        for end in ("\r", "\n", " "):
            with self.subTest(repr(end)):
                self.again()
                self.env["UNTILDONE_API_KEY"] = "sk-SECRET123456" + end
                self.assertEqual(self.run_task(lambda n, body: WRITE, "--hours", "0.003"), 0, self.out)
                self.assertEqual({h.get("Authorization") for h in self.models[-1].headers}, {"Bearer sk-SECRET123456"})

    @proves("P114")
    def test_the_key_is_in_no_record_when_the_model_writes_it(self):
        key, found = "sk-SECRET123456", set()
        self.asks_first()

        def script(n, body):
            found.update(p.name for p in (self.root / ".untildone").rglob("*.json") if key in p.read_text("utf-8"))
            return shell(f"echo {key} {n}; false") if n < 4 else WRITE
        self.env["UNTILDONE_API_KEY"] = key
        self.assertEqual(self.run_task(script), 0, self.out)
        found.update(str(p) for p in (self.root / ".untildone").rglob("*") if p.is_file() and key.encode() in p.read_bytes())
        self.assertEqual(found, set())
    def test_plan_and_draft_do_not_show_the_key_that_the_server_repeats(self):
        """`plan` shows what the server says, and nothing else takes the key out of that: there is no journal or state between them."""
        key = "sk-SECRET123456"
        self.model(lambda n, body: ("http", 401, "Incorrect API key provided: " + key))
        self.env["UNTILDONE_API_KEY"] = key
        self.put("answers.txt", "make it\n\n")
        for args in (("plan", "make x", "--answers", "answers.txt"), ("draft", "make x")):
            with self.subTest(command=args[0]):
                _, out = self.cli(*args, "--url", self.models[-1].url, "--model", "bad")
                self.assertIn("provided: ***", out)
                self.assertNotIn(key, out)
                self.assertEqual([str(p) for p in self.root.rglob("*") if p.is_file() and key.encode() in p.read_bytes()], [])

    @proves("P36")
    def test_address_and_model_from_the_environment(self):
        self.model(lambda n, body: WRITE)
        self.env.update(UNTILDONE_URL=self.models[-1].url, UNTILDONE_MODEL="mine")
        code, out = self.cli("run", "make out.txt", "--check", "grep -q ok out.txt")
        self.assertEqual((code, self.requests[0]["model"]), (0, "mine"), out)


class Tools(Case):
    @proves("P28")
    def test_done_and_note_and_delete_and_edit_lines_have_their_time(self):
        self.asks_first()
        self.assertEqual(self.run_task(lambda n, body: shell("echo x > b.txt") if n < 1 else WRITE), 0, self.out)
        first, second = map(offered, self.requests)
        self.assertEqual(set(first), {"run", "read_file", "write_file", "append_file"})
        self.assertEqual(set(second), {"run", "read_file", "write_file", "append_file", "note"})             # something new happened

    @proves("P28")
    def test_without_a_check_done_is_offered_after_some_action(self):
        def script(n, body):
            if kind(body) != "action":
                return "no idea"
            return {"thought": "", "tool": "done"} if "done" in offered(body) else {**WRITE, "path": "summary.txt"}
        self.assertEqual(self.run_task(script, task="Say hello somewhere", check=""), 4, self.out)
        first, second = [offered(r) for r in self.requests if kind(r) == "action"]
        self.assertEqual(("done" in first, "done" in second), (False, True))

    @proves("P28", "P47")
    def test_a_file_that_must_go_can_only_be_removed(self):
        def script(n, body):
            return [{**WRITE, "path": "a.txt"}, shell("echo x >> a.txt"), {"thought": "", "tool": "delete", "path": "a.txt"}][n]
        self.assertEqual(self.run_task(script, task="Delete a.txt", check="test ! -e a.txt"), 0, self.out)
        self.assertEqual([list(offered(r)) for r in self.requests], [["run", "delete"], ["delete"], ["delete"]])
        self.assertEqual([r["tool"] for r in self.journal("turn")], ["delete"])
        self.assertEqual([p.read_text() for p in (self.root / ".untildone/set-aside").glob("*/a.txt")], ["a\n"])          # moved, not lost

    @proves("P28")
    def test_a_long_file_is_read_in_pages_and_edited_by_line(self):
        self.put("big.txt", "".join(f"line number {n} of the file\n" for n in range(1, 501)))

        def script(n, body):
            if kind(body) == "text":
                return "```\nok here\n```"
            return {**name("big.txt", "read_file"), "from_line": 390} if n < 1 else {**name("big.txt", "edit_lines"), "first": 400, "last": 401}
        self.assertEqual(self.run_task(script, task="put a line `ok here` into big.txt", check="grep -qx 'ok here' big.txt && test $(wc -l < big.txt) -eq 499"), 0, self.out)
        self.assertIn("edit_lines", offered(self.requests[0]))
        self.assertIn("400| line number 400", self.requests[1]["messages"][-1]["content"])

    @proves("P29")
    def test_the_same_action_is_refused_and_a_fresh_conversation_gets_out(self):
        self.asks_first()
        self.assertEqual(self.run_task(lambda n, body: WRITE if "EARLIER ATTEMPTS" in head(body) else LOOK), 0, self.out)
        self.assertTrue(self.journal("repeat_refused"))
        self.assertEqual(len(self.journal("attempt_over")), 1)
        self.assertIn("1 repeat refused", self.out)

    @proves("P29")
    def test_a_refused_tool_is_not_offered_next_time(self):
        self.asks_first()
        self.run_task(lambda n, body: LOOK if n < 2 else WRITE)
        self.assertNotIn("read_file", offered(self.requests[2]))
        self.assertIn("write_file", offered(self.requests[2]))

    @proves("P29")
    def test_run_is_taken_away_at_the_second_refusal(self):
        self.asks_first()
        self.run_task(lambda n, body: shell("true") if n < 3 else WRITE)
        self.assertEqual([r["strikes"] for r in self.journal("repeat_refused")], [1, 2])
        self.assertEqual(["run" in offered(r) for r in self.requests], [True, True, True, False])

    @proves("P28")
    def test_looking_around_comes_to_an_end(self):
        self.asks_first()
        for name_ in "bcd":
            self.put(f"{name_}.txt", f"{name_}\n")
        self.run_task(lambda n, body: name("abcd"[n] + ".txt", "read_file") if n < 3 else WRITE)
        self.assertEqual([set(offered(r)) for r in self.requests[2:4]], [{"run", "read_file", "write_file", "append_file"}, {"write_file", "append_file"}])       # 3 turns that only looked: the step is to write a file
        self.again()
        # the check says something new each time, so no turn is idle; but nothing was changed
        check = f"echo x >> {self.base}/log; sed s/x/xx/ {self.base}/log; grep -q ok out.txt"
        self.assertEqual(self.run_task(lambda n, body: shell(f"echo {n}") if n < 4 else WRITE, check=check), 0, self.out)
        self.assertEqual([set(offered(r)) & {"run", "read_file"} for r in self.requests[2:4]], [{"run", "read_file"}, set()])      # after 3 looks: only writing

    @proves("P32")
    def test_file_content_is_asked_for_as_plain_text(self):
        self.asks_first()
        code = 'def f():\n    return "a" + \'b\' + "\\n"\n'
        self.assertEqual(self.run_task(lambda n, body: f"Here it is:\n```python\n{code}```\n" if kind(body) == "text" else name("out.py"),
                                       task="make out.py", check="python3 -c 'import out; assert out.f() == \"ab\\n\"'"), 0, self.out)
        self.assertEqual(self.text("out.py"), code)
        self.assertFalse([tool for tool, properties in offered(self.requests[0]).items() if "content" in properties])
        self.assertEqual(self.requests[1]["messages"][-1], {"role": "assistant", "content": "```python\n"})             # the reply is begun for it

    @proves("P32")
    def test_adding_to_a_file(self):
        self.assertEqual(self.run_task(lambda n, body: "```\nok\n```" if kind(body) == "text" else name("a.txt", "append_file"), task="make a.txt say ok", check="grep -q ok a.txt"), 0, self.out)
        self.assertEqual(self.text("a.txt"), "a\nok\n")


class Straight(Case):
    """The rule straight-to-file (8.3)."""

    def asked(self):
        return ["file" if wants_file(r) else kind(r) for r in self.requests]

    @proves("P136")
    def test_a_step_that_makes_one_file_begins_with_the_request_for_it(self):
        self.assertEqual(self.run_task(lambda n, body: "```\nok\n```", task="Write out.md with ok", check="grep -q ok out.md"), 0, self.out)
        self.assertEqual((self.asked(), self.text("out.md")), (["file"], "ok\n"))
        self.assertNotIn("response_format", self.requests[0])
        self.assertIn("content of out.md", head(self.requests[0]))
        self.assertEqual([(r["step"], r["attempt"], r["turn"], r["path"]) for r in self.journal("straight_to_file")], [(1, 1, 1, "out.md")])      # who chose it
        self.assertEqual([(r["turn"], r["tool"], r["check"]) for r in self.journal("turn")], [(1, "write_file", True)])
        self.assertEqual(self.state()["turns"], 1)

    @proves("P136")
    def test_only_the_first_turn_does(self):
        self.assertEqual(self.run_task(lambda n, body: name("out.md") if kind(body) == "action" else "```\nno\n```" if n < 1 else "```\nok\n```", task="Write out.md with ok", check="grep -q ok out.md"), 0, self.out)
        self.assertEqual(self.asked(), ["file", "action", "file"])
        self.assertEqual(len(self.journal("straight_to_file")), 1)

    @proves("P136")
    def test_with_something_to_choose_the_model_is_asked(self):
        self.put("tool.sh", "echo hi\n")
        for task, check, action in (("Write b.txt and c.txt", "test -s b.txt && test -s c.txt", "echo 1 | tee b.txt c.txt"), ("Make tool.sh executable", "test -x tool.sh", "chmod +x tool.sh")):
            with self.subTest(task):
                self.again()
                self.assertEqual(self.run_task(lambda n, body: shell(action), task=task, check=check), 0, self.out)
                self.assertEqual((self.asked(), self.journal("straight_to_file")), (["action"], []))
        self.assertEqual(self.text("tool.sh"), "echo hi\n")

    @proves("P136")
    def test_switched_off_the_model_is_asked_first(self):
        self.asks_first()
        self.assertEqual(self.run_task(lambda n, body: name("out.md") if kind(body) == "action" else "```\nok\n```", task="Write out.md with ok", check="grep -q ok out.md"), 0, self.out)
        self.assertEqual((self.asked(), self.journal("straight_to_file"), self.journal("worker_start")[0]["without"]), (["action", "file"], [], ["straight-to-file"]))

    @proves("P139")
    def test_a_file_that_a_program_can_print_is_not_typed_unasked(self):
        """"Save what it prints in stats.txt": the model is asked what to do, and it can run the program."""
        self.put("count.sh", "echo 200 5\n")
        save = shell("bash count.sh > stats.txt")
        self.assertEqual(self.run_task(lambda n, body: save if kind(body) == "action" else "```\n200 7\n```", task="Save what count.sh prints in stats.txt", check="grep -qx '200 5' stats.txt"), 0, self.out)
        self.assertEqual((self.asked(), self.journal("straight_to_file"), self.text("stats.txt")), (["action"], [], "200 5\n"))
        self.again()
        (self.root / "stats.txt").unlink()
        self.env["UNTILDONE_WITHOUT"] = "typed-only"
        self.run_task(lambda n, body: save if kind(body) == "action" else "```\n200 7\n```", "--attempts", "1", "--turns", "1", task="Save what count.sh prints in stats.txt", check="grep -qx '200 5' stats.txt")
        self.assertEqual((self.asked()[0], [r["path"] for r in self.journal("straight_to_file")]), ("file", ["stats.txt"]))


class Short(Case):
    """The rule short-action (P137): a model that talks on inside a command is ended, and nothing of the talk runs."""

    TALK = " ".join(f"But wait, {i * i} is not {i + 3} of them." for i in range(400))

    @proves("P137")
    def test_an_action_that_goes_on_and_on_is_ended(self):
        endless = '{"thought":"I should","tool":"run","command":"touch bad\\"} to create it. Wait, ' + self.TALK
        self.assertEqual(self.run_task(lambda n, body: endless if n < 1 else shell("touch ok"), task="Do what is needed", check="test -f ok"), 0, self.out)
        self.assertEqual([(r["cut"], r["problem"]) for r in self.journal("no_action")], [("long", "the action was longer than an action can be")])
        self.assertEqual(self.there("bad", "ok"), [False, True])
        self.assertIn("Your action was longer than an action can be, so nothing ran.", self.requests[1]["messages"][-1]["content"])
        self.assertNotIn("But wait", json.dumps(self.requests[1]))

    @proves("P137")
    def test_a_command_that_fills_its_room_is_not_run(self):
        full = ("touch bad; echo " + self.TALK)[:1000]
        self.assertEqual(self.run_task(lambda n, body: shell(full) if n < 1 else shell("touch ok"), task="Do what is needed", check="test -f ok"), 0, self.out)
        self.assertEqual(([r["cut"] for r in self.journal("no_action")], self.there("bad", "ok")), (["long"], [False, True]))
        limits = {o["properties"]["tool"]["const"]: o["properties"] for o in self.requests[0]["response_format"]["json_schema"]["schema"]["anyOf"]}
        self.assertEqual(limits["run"]["command"], {"type": "string", "maxLength": 1000})

    @proves("P137")
    def test_one_character_less_is_a_command(self):
        nearly = ("touch near; echo " + self.TALK.replace(",", ""))[:999]
        self.assertEqual(self.run_task(lambda n, body: shell(nearly) if n < 1 else shell("touch ok"), task="Do what is needed", check="test -f ok"), 0, self.out)
        self.assertEqual((self.journal("no_action"), self.there("near", "ok")), ([], [True, True]))

    @proves("P210")
    def test_a_repair_script_runs_with_a_big_window(self):
        """Real: 39 of 320 commands of a model with 32768 tokens were repair scripts, thrown away unrun at 1000 characters."""
        script = "touch long; : " + "".join(f"word{i} " for i in range(300))[:1900].strip()
        for ctx, off, ran in (("16384", "", True), ("16384", "room-to-run", False), ("8192", "", False)):
            with self.subTest(ctx=ctx, off=off):
                self.tearDown()
                self.setUp()
                self.env["UNTILDONE_WITHOUT"] = off
                self.assertEqual(self.run_task(lambda n, body: shell(script) if n < 1 else shell("touch ok"), "--ctx", ctx, task="Do what is needed", check="test -f ok"), 0, self.out)
                self.assertEqual((self.there("long", "ok"), len(self.journal("no_action"))), ([ran, True], 0 if ran else 1))
                limits = {o["properties"]["tool"]["const"]: o["properties"] for o in self.requests[0]["response_format"]["json_schema"]["schema"]["anyOf"]}
                self.assertEqual(limits["run"]["command"]["maxLength"], 4000 if ran else 1000)

    @proves("P137")
    def test_switched_off_an_action_has_no_largest_size(self):
        self.env["UNTILDONE_WITHOUT"] = "short-action"
        full = ("touch bad; echo " + self.TALK.replace(",", ""))[:1200]
        self.assertEqual(self.run_task(lambda n, body: shell(full) if n < 1 else shell("touch ok"), task="Do what is needed", check="test -f ok"), 0, self.out)
        self.assertEqual((self.journal("no_action"), self.there("bad", "ok"), self.journal("worker_start")[0]["without"]), ([], [True, True], ["short-action"]))
        self.assertNotIn("maxLength", self.requests[0]["response_format"]["json_schema"]["schema"]["anyOf"][0]["properties"]["command"])


class Conversations(Case):
    @proves("P30")
    def test_flip_flopping_between_two_versions_is_not_progress(self):
        def script(n, body):
            return WRITE if "EARLIER ATTEMPTS" in head(body) else {**WRITE, "content": "one\n" if n % 2 else "two\n"}
        self.assertEqual(self.run_task(script), 0, self.out)
        self.assertEqual(self.journal("attempt_over")[0]["why"], "4 turns without any new result")

    @proves("P30")
    def test_a_conversation_has_eight_turns(self):
        self.asks_first()
        self.assertEqual(self.run_task(lambda n, body: WRITE if "EARLIER ATTEMPTS" in head(body) else shell(f"echo {n} > b.txt")), 0, self.out)
        self.assertEqual((self.journal("attempt_over")[0]["why"], len([r for r in self.journal("turn") if r["attempt"] == 1])), ("8 turns were not enough", 8))
        self.assertIn("1 fresh conversation", self.out)

    @proves("P31")
    def test_replies_that_are_no_action(self):
        self.asks_first()
        replies = ["I will now create the file for you!", "", '{"tool": "write_file", "path"', WRITE]
        self.assertEqual(self.run_task(lambda n, body: replies[min(n, 3)]), 0, self.out)
        self.assertEqual((len(self.journal("no_action")), self.journal("attempt_over")), (3, []))
        self.again()
        self.assertEqual(self.run_task(lambda n, body: "Hm." if "EARLIER ATTEMPTS" not in head(body) else WRITE), 0, self.out)
        self.assertIn("no usable action 4 times in a row", self.journal("attempt_over")[0]["why"])
        self.assertNotIn("Hm.", json.dumps(self.requests[3]["messages"]))         # the bad reply is not shown to the model again

    @proves("P33")
    def test_a_retry_changes_the_way(self):
        self.asks_first()
        self.steps("Write out.txt using a.txt | grep -q ok out.txt")
        self.run_task(lambda n, body: LOOK, "--turns", "1", "--attempts", "4", task="TASK.md")
        first = [offered(r) for r in self.requests if kind(r) == "action"]
        self.assertEqual([first[k]["write_file"]["path"].get("enum") for k in (0, 1)], [["out.txt"]] * 2)
        self.assertEqual(list(first[2]), ["run"])
        self.assertIsNone(first[3]["write_file"]["path"].get("enum"))

    @proves("P33")
    def test_after_writing_the_same_again_the_other_named_file_is_next(self):
        self.put("b.txt", "b\n")
        self.run_task(lambda n, body: {**WRITE, "path": "a.txt", "content": "a\n"} if n < 1 else {**WRITE, "path": "b.txt"}, task="fix a.txt and b.txt", check='test "$(cat b.txt)" = ok')
        turns = [offered(r)["write_file"]["path"]["enum"] for r in self.requests if kind(r) == "action"]
        self.assertEqual(turns, [["a.txt", "b.txt"], ["b.txt"]])

    @proves("P34")
    def test_what_a_fresh_conversation_is_told(self):
        self.asks_first()
        self.steps("Write out.txt using a.txt | grep -q ok out.txt\nWrite later.txt | test -s later.txt", goal="THE GOAL")
        self.run_task(lambda n, body: LOOK, "--turns", "2", "--attempts", "2", task="TASK.md")
        told = [head(r) for r in self.requests if kind(r) == "action" and step_of(r) == 1]
        for part in ("TASK\nTHE GOAL", "YOUR STEP NOW (1)\nWrite out.txt using a.txt\nCHECK: grep -q ok out.txt", "CHECK OUTPUT NOW\nexit 2", "STILL MISSING: out.txt",
                     "FILES\n", "CURRENT CONTENT OF THE FILES\n", "--- a.txt\na\n"):
            self.assertIn(part, told[0])
        self.assertIn("EARLIER ATTEMPTS THAT DID NOT WORK\n", told[2])
        self.assertNotIn("later.txt", json.dumps([r["messages"] for r in self.requests if step_of(r) == 1]))

    @proves("P400")
    def test_a_file_that_the_step_changes_is_not_to_be_left_as_it_is(self):
        self.steps("Write a.txt with one | grep -q one a.txt\nWrite b.txt with ok | grep -q ok b.txt\nAdd the word two to a.txt | grep -q two a.txt")

        says = iter(["one", "ok", "one\ntwo"])

        def script(n, body):
            if kind(body) == "action":
                return name("b.txt" if step_of(body) == 2 else "a.txt")
            return "```\n" + next(says) + "\n```"
        self.assertEqual(self.run_task(script, task="TASK.md"), 0, self.out)
        said = {step_of(r): head(r) for r in self.requests if step_of(r)}
        self.assertIn("ALREADY FINISHED (leave it as it is)", said[2])
        self.assertIn("ALREADY FINISHED (it has to stay right: change it only as far as YOUR STEP says)", said[3])

    @proves("P34")
    def test_results_and_wishes_of_the_other_steps_are_known(self):
        self.asks_first()
        self.steps("Write p.py that prints 9 | python3 p.py | grep -q 9\nWrite r.md with that number | grep -q 9 r.md\nAdd the word tea to r.md | grep -q tea r.md")

        def script(n, body):
            if kind(body) == "action":
                return name("p.py" if step_of(body) == 1 else "r.md")
            return "```python\nprint('it is', 9)\n```" if n < 2 else "```md\n9 tea\n```"
        self.assertEqual(self.run_task(script, task="TASK.md"), 0, self.out)
        self.assertIn("ALREADY FINISHED", head(self.requests[2]))
        self.assertIn("`python3 p.py` prints: it is 9", head(self.requests[3]))
        self.assertIn("OTHER WISHES FOR r.md\n- also: Add the word tea to r.md", head(self.requests[3]))
        self.assertEqual(len(self.requests), 4)                       # the third step was done along with the second

    @proves("P35", "P68")
    def test_long_work_stays_inside_a_small_window_and_keeps_what_matters(self):
        """200 KB of output through a 4096-token window; the goal, the notes and the check survive every compaction."""
        self.asks_first()
        def script(n, body):
            if n == 1:
                return {"thought": "", "tool": "note", "text": "the port is 4711"}
            return shell(f"seq {n}000 {n}999; echo {n} >> log.txt") if n < 40 else WRITE
        self.assertEqual(self.run_task(script, "--turns", "100", "--effort", "0", task="GOAL-MARKER make out.txt say ok", server={"n_ctx": 4096}), 0, self.out)
        self.assertGreaterEqual(len(self.journal("compact")), 3)
        grown = 0
        for before, request in zip(self.requests, self.requests[1:]):
            text = json.dumps(request["messages"])
            for part in ("GOAL-MARKER", "grep -q ok out.txt", "4711")[:3 if request is not self.requests[1] else 2]:
                self.assertIn(part, text)
            self.assertLess(len(text) / 4, 4096)
            grown += request["messages"][:len(before["messages"])] == before["messages"]
        self.assertEqual(grown, len(self.requests) - 1 - len(self.journal("compact")))        # else the start of the prompt stays the same
        self.assertEqual(self.journal("overflow"), [])

    @proves("P35")
    def test_a_prompt_the_server_refuses_is_made_smaller(self):
        self.put("notes.txt", "some words here\n" * 280)
        self.assertEqual(self.run_task(lambda n, body: WRITE, "--ctx", "8192", server={"n_ctx": 1200}), 0, self.out)
        self.assertTrue(self.journal("overflow"))
        self.assertEqual(self.journal("server_error"), [])

    @proves("P35", "P1152")
    def test_a_prompt_with_shown_turns_that_the_server_refuses_is_made_smaller_too(self):
        """The window is far smaller than --ctx says. Without the shown turns (P1152) the third prompt fits, in the same attempt. With them the attempt keeps
        them after the window has turned out to be under 16,384: four prompts in a row have the same size, each refusal takes 30% off the window that
        is believed, and the attempt ends with "the prompt did not fit" (review of 2027-01-03)."""
        ends = {}
        for given in ((), ("--think", "on")):
            self.again()
            self.put("notes.txt", "some words here\n" * 280)
            self.assertEqual(self.run_task(lambda n, body: WRITE, *given, "--ctx", "32768", server={"n_ctx": 1000}), 0, self.out)
            ends[given] = (self.state()["steps"][0]["attempts"], [e["why"] for e in self.journal("attempt_over")], self.state()["config"]["ctx"])
        self.assertEqual(ends[()][:2], (1, []))
        self.assertEqual(ends["--think", "on"], ends[()])


class Repairs(Case):
    @proves("P37")
    def test_other_versions_of_a_file_are_drawn_and_the_check_chooses(self):
        self.assertEqual(self.run_task(lambda n, body: name("out.txt") if kind(body) == "action" else "```\n" + ("ok" if body["temperature"] > 0.7 else "no") + "\n```"), 0, self.out)
        self.assertEqual([r["check"] for r in self.journal("version")][-1], True)
        self.assertRegex(self.out, "other versions? of a file tried")

    @proves("P37")
    @unittest.skipUnless(os.environ.get("UNTILDONE_BIN"), "the Python version is not changed any more")
    def test_no_other_versions_of_a_file_that_the_check_does_not_read(self):
        def script(n, body):
            if kind(body) != "action":
                return f"```\nok {n}\n```"
            return name("prices.in" if "The check does not read columns.py" in body["messages"][-1]["content"] else "columns.py")
        self.assertEqual(self.run_task(script, task="Line up the columns", check="grep -q ok prices.in"), 0, self.out)
        self.assertEqual(self.journal("version"), [])
        self.assertEqual([(r["path"], r["missing"]) for r in self.journal("beside_the_check")], [("columns.py", ["prices.in"])])

    @proves("P38")
    def test_the_file_the_check_names_is_the_one_to_write(self):
        self.put("index.html", "<p>\n")
        self.put("style.css", "body {}\n")
        self.assertEqual(self.run_task(lambda n, body: name("index.html") if kind(body) == "action" else "```html\n<link href=style.css>\n```", task="Link style.css",
                                       check="grep -q body style.css && grep -q style.css index.html"), 0, self.out)
        self.assertEqual(offered(self.requests[0])["write_file"]["path"]["enum"], ["index.html"])
        self.assertIn("The text style.css is missing in it", head(self.requests[1]))

    @proves("P38")
    def test_a_missing_line_is_added_without_writing_the_file_again(self):
        page = "<html>\n<head>\n</head>\n<p>\n</html>\n"
        self.put("i.html", page)

        def script(n, body):
            if kind(body) == "after":
                return {"after": 2}
            if "Write that one line" in head(body):
                return "```html\n<link href=s.css>\n```"
            return name("i.html") if kind(body) == "action" else f"```html\n{page}```"
        self.assertEqual(self.run_task(script, task="Link s.css in i.html", check="grep -q s.css i.html"), 0, self.out)
        self.assertEqual(self.text("i.html").splitlines()[2], "<link href=s.css>")

    @proves("P39", "P40")
    def test_one_line_is_changed_and_lines_of_the_test_are_left_out(self):
        self.put("m.py", "def one():\n    return 2\n")
        self.put("test_m.py", "from m import one\nassert one() == 1, 'one() should be 1'\n")

        def script(n, body):
            if kind(body) == "line":
                return {"line": 2}
            if "Reply with that one line only" in head(body):
                return "```python\n    return 1\n```" if "Line 2 is wrong" in head(body) else "pass"
            return name("m.py") if kind(body) == "action" else "```python\ndef one():\n    return 2\n\nassert one() == 1, 'one() should be 1'\n```"
        self.assertEqual(self.run_task(script, task="Fix m.py", check="python3 test_m.py"), 0, self.out)
        self.assertEqual(self.text("m.py").rstrip(), "def one():\n    return 1")
        self.assertTrue([r for r in self.journal("version") if r["n"] == "line" and r["check"]])

    @proves("P40")
    def test_a_reply_ends_where_the_model_copies_its_prompt(self):
        def script(n, body):
            if kind(body) == "action":
                return name("out.txt")
            return "```text\nyes\n\nIt is right when this command succeeds: x\n" * 40 if n < 2 else "```text\nok\n\n--- a.txt\n" + "a\n" * 900
        self.assertEqual(self.run_task(script), 0, self.out)
        self.assertEqual(self.text("out.txt").strip(), "ok")
        self.assertEqual([r["cut"] for r in self.journal("no_action")], ["echo"])

    @proves("P40")
    def test_copying_stays_when_it_is_the_job(self):
        self.put("test_m.py", "from m import one\nassert one() == 1, 'must be 1'\n")
        self.put("m.py", "def one():\n    return 1\n")
        both = "# all\n--- a.txt\na\nfrom m import one\nassert one() == 1, 'must be 1'\n"
        self.assertEqual(self.run_task(lambda n, body: name("all.txt") if kind(body) == "action" else f"```text\n{both}```", task="Put a.txt and test_m.py into all.txt",
                                       check="grep -q '^a$' all.txt && grep -q must all.txt && python3 test_m.py"), 0, self.out)
        self.assertEqual((self.text("all.txt"), len(self.requests)), (both, 2))
        shutil.rmtree(self.root / ".untildone")
        (self.root / "all.txt").unlink()

        def unchecked(n, body):
            if kind(body) == "action":
                return {"thought": "", "tool": "done"} if self.there("all.txt")[0] else name("all.txt")
            return f"```text\n{both}```" if kind(body) == "text" else {"file": "all.txt", "check": "true"}
        self.assertEqual(self.run_task(unchecked, task="Put a.txt and test_m.py into all.txt", check=""), 4, self.out)
        self.assertEqual(self.text("all.txt"), both)                  # no check: nothing is taken away

    def told_after(self, content, check):
        """What the model is told after it wrote `content` into out.txt."""
        self.again()
        self.assertEqual(self.run_task(lambda n, body: {**WRITE, "content": content} if n < 1 else WRITE, check=check), 0, self.out)
        return self.requests[1]["messages"][-1]["content"]

    @proves("P66")
    def test_a_failed_assert_says_the_actual_value(self):
        self.put("test_x.py", "t = open('out.txt').read().strip()\nassert t.upper() == 'OK', 'should be OK'\n")
        for check in ("python3 test_x.py", "python3 -c \"t = open('out.txt').read().strip(); assert t.upper() == 'OK'\""):
            self.assertIn("ACTUAL VALUE: t.upper() is 'NO'\nEXPECTED VALUE: 'OK'\nDIFFERENCE: ", self.told_after("no\n", check))

    @proves("P66")
    def test_a_silent_check_is_explained(self):
        self.assertIn("The command `cat out.txt` printed:\nno", self.told_after("no\n", "cat out.txt | grep -q ok"))
        told = self.told_after("no\n", "grep -q o out.txt && grep -q k out.txt")
        self.assertIn("+ grep -q k out.txt", told)
        self.assertIn('In words: the file out.txt must contain the text "k". Now it does not.', told)

    @proves("P66")
    def test_what_must_not_be_in_a_file_is_not_asked_for(self):
        """The trace of the shell does not show the `!`: the model was told to put in what had to go."""
        told = self.told_after("ok\ndebug = yes\n", "grep -q ok out.txt && ! grep -q debug out.txt")
        self.assertIn('In words: the file out.txt must NOT contain the text "debug". Now it does: take it out.', told)
        self.assertNotIn("must contain", told)


if __name__ == "__main__":
    unittest.main()


class NoTheory(Case):
    @proves("P880")
    def test_the_model_is_not_told_to_act_on_no_answer(self):
        """What is wrong is asked before a retry. When nothing usable came back, the note of the harness about that, "(no answer)", was
        given to the model as its own words, followed by "Now act on that"."""
        self.put("out.txt", "no\n")
        script = lambda n, body: {**WRITE, "content": f"no {n}\n"} if kind(body) == "action" else ""
        self.run_task(script, "--attempts", "3", "--turns", "2", "--rework", "0", check='test "$(cat out.txt)" = ok')
        self.assertTrue([r for r in self.requests if r["messages"][0]["content"].startswith("You find mistakes")])
        shown = [m["content"] for r in self.requests for m in r["messages"]]
        self.assertNotIn("(no answer)", shown)
        self.assertFalse([t for t in shown if t.startswith("Now act on that")])

    @proves("P880")
    def test_the_note_of_no_answer_is_not_shown_when_other_versions_are_drawn(self):
        """The same file again: other versions of it are drawn, and before some of them what is wrong is asked too. "(no answer)" stood there
        as words of the model, in front of the question for the file."""
        self.put("out.txt", "no\n")
        script = lambda n, body: {"thought": "", "tool": "write_file", "path": "out.txt"} if kind(body) == "action" else "```\nno\n```" if wants_file(body) else ""
        self.run_task(script, "--attempts", "3", "--turns", "3", "--rework", "0", check='test "$(cat out.txt)" = ok')
        self.assertTrue([r for r in self.journal("diagnosis") if r["text"] == ""])
        self.assertTrue([r for r in self.requests if r["messages"][-1]["content"].startswith("```") and len(r["messages"]) > 2])
        self.assertEqual([m for r in self.requests for m in r["messages"] if m["content"] == "(no answer)"], [])
