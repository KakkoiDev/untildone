"""The replies of a small model as they come, from a server that does not hold it to the format: what is meant is done, what cannot be
meant is refused, nothing wrong is written, and the run ends."""
import json

from harness import Case, proves, shell, wants_file

RIGHT = "ok\n"
CALL = {"tool": "write_file", "path": "out.txt", "content": RIGHT}


def file_is(reply):
    """A model that answers the request for the file with `reply`."""
    return lambda n, body: reply if wants_file(body) else {"tool": "write_file", "path": "out.txt"}


def first(reply, then=shell("echo ok > out.txt")):
    """A model that says `reply` for the first action and then does what is right."""
    return lambda n, body: reply if n == 0 else then


class TheFile(Case):
    def written(self, reply):
        code = self.run_task(file_is(reply), check="grep -qx ok out.txt")
        self.assertEqual((code, self.text("out.txt")), (0, RIGHT), self.out)

    @proves("P695")
    def test_sentences_before_a_block_that_the_server_opened_itself(self):
        self.written("Sure!\nHere is the file:\n\n```text\nok\n```\n\nIt says ok.")

    @proves("P695")
    def test_a_short_file_and_how_to_use_it(self):
        self.written("ok\n```\nRead it with:\n```bash\ncat out.txt\n```")

    @proves("P696")
    def test_the_file_inside_the_call_once_more(self):
        for reply in (json.dumps(CALL), "```json\n" + json.dumps(CALL) + "\n```"):
            with self.subTest(reply=reply):
                self.written(reply)
                self.again()

    @proves("P696", "P31")
    def test_a_call_for_another_file_is_not_this_file(self):
        code = self.run_task(file_is(json.dumps({**CALL, "path": "other.txt"})))
        self.assertEqual((code, self.there("out.txt", "other.txt")), (5, [False, False]), self.out)
        self.assertIn("no usable content", {r["problem"] for r in self.journal("no_action")})


class TheAction(Case):
    def setUp(self):
        super().setUp()
        self.asks_first()

    def done_by(self, reply):
        code = self.run_task(first(reply, then={"tool": "read_file", "path": "a.txt"}), "--turns", "2")
        self.assertEqual((code, self.journal("no_action")), (0, []), self.out)

    @proves("P697")
    def test_a_thought_that_never_ends_does_nothing(self):
        code = self.run_task(first('I am not sure.\n<think>\nI could do {"tool":"run","command":"touch thought"}'))
        self.assertEqual((code, self.there("thought")), (0, [False]), self.out)

    @proves("P698", "P31")
    def test_null_names_nothing(self):
        for reply in ({"tool": "write_file", "path": None, "content": "x\n"}, {"tool": "run", "command": None}):
            with self.subTest(reply=reply):
                code = self.run_task(first(reply))
                self.assertEqual((code, self.there("null"), len(self.journal("no_action"))), (0, [False], 1), self.out)
                self.again()

    @proves("P698")
    def test_null_is_not_the_content_of_a_file(self):
        """The file is asked for, as when the call says nothing of it: one that was there had only the word "null" in it then."""
        self.put("out.txt", "what was there\n")
        call = json.dumps({"tool": "write_file", "path": "out.txt", "content": None})
        code = self.run_task(lambda n, body: "ok\n```" if wants_file(body) else call, "--turns", "1", "--attempts", "1", check="grep -qx ok out.txt")
        self.assertEqual((code, self.text("out.txt")), (0, RIGHT), self.out)

    @proves("P699")
    def test_a_long_file_inside_the_call_is_written_whole(self):
        """Longer than an action is (the stop that ends a command which goes on and on): a file is not a command."""
        content = "".join(f"line {i} of a file that is long {i * 7919 % 9973}\n" for i in range(90)) + "ok\n"
        call = {"thought": "", "tool": "write_file", "path": "out.txt", "content": content}
        for reply in (call, {"name": "create_file", "arguments": {"path": "out.txt", "content": content}}):
            with self.subTest(reply=list(reply)):
                code = self.run_task(first(reply), "--turns", "2", "--effort", "2", "--rework", "0")
                self.assertEqual((code, self.journal("no_action")), (0, []), self.out)
                self.assertEqual(self.text("out.txt"), content)
                self.again()

    @proves("P699")
    def test_the_call_in_the_shapes_that_models_use(self):
        command = "echo ok > out.txt"
        for reply in (f"I will do it.\n```json\n{json.dumps(shell(command))}\n```\nDone.",
                      "<tool_call>\n" + json.dumps({"name": "bash", "arguments": {"cmd": command}}) + "\n</tool_call>",
                      json.dumps(shell(command), indent=2).replace("\n", "\r\n"),
                      f"ファイルを作ります。\n```bash\n{command}\n```"):
            with self.subTest(reply=reply):
                self.done_by(reply)
                self.again()

    @proves("P31")
    def test_a_tool_that_does_not_exist_for_ever(self):
        code = self.run_task(lambda n, body: {"tool": "browser", "url": "x"})
        self.assertEqual(code, 5, self.out)
        self.assertIn("Nothing ran", self.requests[1]["messages"][-1]["content"])

    @proves("P29", "P30")
    def test_the_same_command_for_ever(self):
        code = self.run_task(lambda n, body: shell("true"))
        self.assertEqual(code, 5, self.out)
        self.assertTrue(self.journal("repeat_refused"))

    @proves("P41")
    def test_a_file_outside_is_refused_and_the_work_goes_on(self):
        outside = self.base / "deep/theirs.txt"
        for path in (str(outside), "../theirs.txt"):
            with self.subTest(path=path):
                code = self.run_task(first({"tool": "write_file", "path": path, "content": "x\n"}))
                self.assertEqual((code, outside.exists(), (self.base / "theirs.txt").exists()), (0, False, False), self.out)
                self.assertIn("inside the workspace", self.requests[1]["messages"][-1]["content"])
                self.again()


class BrokenAndBare(Case):
    @proves("P699")
    def test_a_block_inside_a_broken_call_is_not_run(self):
        self.asks_first()
        block = "```bash\ntouch from_the_file\n```"
        for reply in ('{"tool": "write_file", "path": "README.md", "content": "Say "hi".\n' + block + '\n"}',
                      '{"thought": "the "readme" next", "tool": "write_file", "path": "README.md"}\n' + block):
            with self.subTest(reply=reply):
                code = self.run_task(first(reply))
                self.assertEqual((code, self.there("from_the_file"), len(self.journal("no_action"))), (0, [False], 1), self.out)
                self.again()

    @proves("P766")
    def test_what_stands_before_the_end_of_a_thought_does_nothing(self):
        self.asks_first()
        reply = ("I could run " + json.dumps(shell("touch thought")) + " but I will not.\n</think>\n\n" + json.dumps(shell("echo ok > out.txt")))
        code = self.run_task(first(reply))
        self.assertEqual((code, self.there("thought")), (0, [False]), self.out)

    @proves("P766")
    def test_the_thought_before_its_end_is_not_in_the_file(self):
        code = self.run_task(file_is("I write the word.\n</think>\n\n```text\nok\n```"), check="grep -qx ok out.txt")
        self.assertEqual((code, self.text("out.txt")), (0, RIGHT), self.out)

    @proves("P766")
    def test_the_end_of_a_thought_inside_a_file_is_a_line_of_the_file(self):
        """A sample of what a model says was saved without its first half, with SUCCESS."""
        sample = "Question\n\nI think.\n</think>\n\nAnswer\n"
        for reply in (sample + "```", f"```text\n{sample}```", f"```text\n{sample}```\nDone."):
            with self.subTest(reply=reply):
                code = self.run_task(file_is(reply), check="grep -q Answer out.txt")
                self.assertEqual((code, self.text("out.txt")), (0, sample), self.out)
                self.again()

    @proves("P695")
    def test_a_program_that_returns_a_call_is_a_program(self):
        program = 'def last():\n    return {"name": "done", "left": 0}\n'
        code = self.run_task(file_is(f"```python\n{program}```"), task="write out.py", check="grep -q return out.py")
        self.assertEqual((code, self.there("out.py")), (0, [True]), self.out)
        self.assertEqual(self.text("out.py"), program)

    @proves("P695")
    def test_words_after_a_file_whose_lines_end_as_on_windows(self):
        self.run_task(file_is("ok\r\n```\r\n\r\nIt says ok.\r\n```bash\r\ncat out.txt\r\n```\r\n"), check="grep -q ok out.txt")
        self.assertEqual(self.text("out.txt").split(), ["ok"], self.out)

    @proves("P695")
    def test_a_program_with_a_call_in_a_string_is_a_program(self):
        program = "import json\n\nprint(json.loads('{\"name\": \"done\"}')[\"name\"])\n"
        code = self.run_task(file_is(f"```python\n{program}```"), task="write out.py", check='test "$(python3 out.py)" = done')
        self.assertEqual((code, self.text("out.py")), (0, program), self.out)


class ALongFile(Case):
    @proves("P883")
    def test_change_file_does_not_write_a_file_again_that_the_writer_is_not_shown(self):
        """A server without a format lets the model name any file. One of 4500 lines became the two lines that the step asked to add: SUCCESS."""
        long = "".join(f"def f{n}(x):\n    return x + {n}\n\n" for n in range(1500))
        self.put("big.py", long)
        self.put("small.py", "".join(f"a{n} = {n}\n" for n in range(20)))

        def script(n, body):
            return "```python\ndef g():\n    return 1\n```" if wants_file(body) else {"thought": "add g", "tool": "change_file", "path": "big.py"}
        self.run_task(script, "--turns", "2", "--attempts", "1", task="add a function g to big.py, and use it in small.py", check="python3 -c 'import big; big.g()'")
        self.assertEqual(self.text("big.py"), long, self.out)
        self.assertTrue(self.journal("unseen_write_refused"), self.out)
