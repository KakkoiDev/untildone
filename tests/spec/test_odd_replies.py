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
