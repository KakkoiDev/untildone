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
