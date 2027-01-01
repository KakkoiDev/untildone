"""What the model is shown, in small windows and in big ones (brief, writer, pages of a long file).

Read from the requests that reach the fake server: what is there whole, what is cut and said to be cut, and what is not there.
"""
import re

from harness import WRITE, Case, kind, proves, wants_file

WINDOWS = (4096, 8192, 32768)
CUT = re.compile(r"\.\.\. \[\d+ characters left out\] \.\.\.")


def read(path, line=1):
    return {"thought": "", "tool": "read_file", "path": path, "from_line": line}


def writes(path, text):
    """An action that names the file, and then its content when that is asked for."""
    return lambda n, body: {"thought": "", "tool": "write_file", "path": path} if kind(body) == "action" else f"```\n{text}```"


def said(request):
    return "\n".join(m["content"] for m in request["messages"])


class Shown(Case):
    def run_in(self, window, script, *extra, **options):
        self.env["UNTILDONE_WITHOUT"] = "straight-to-file"
        self.again()
        return self.run_task(script, "--ctx", str(window), *extra, server={"n_ctx": window}, **options)

    @proves("P690")
    def test_a_page_of_a_long_file_reaches_the_model_without_a_hole(self):
        rows = [f"line number {n} of the file" for n in range(1, 401)]
        self.put("big.txt", "".join(row + "\n" for row in rows))
        for window in (2048, *WINDOWS):
            with self.subTest(window=window):
                self.run_in(window, lambda n, body: read("big.txt") if n < 1 else WRITE)
                page = self.requests[1]["messages"][-1]["content"]
                seen = [int(n) for n in re.findall(r"^(?:RESULT: )?(\d+)\| line number \1 of the file$", page, re.M)]
                self.assertEqual(seen, list(range(1, len(seen) + 1)), page[:3000])
                self.assertNotRegex(page, CUT)
                self.assertIn(f"continue with from_line={len(seen) + 1}]", page)
                self.assertGreater(len(seen), 5)

    @proves("P691")
    def test_who_writes_a_file_again_sees_all_of_it(self):
        """A file that is rewritten whole (up to 5000 characters) is in the request for its content, not only a file of half the room."""
        program = "".join(f"value_{n} = {n}  # kept\n" for n in range(190))
        self.assertTrue(4000 < len(program) < 5000, len(program))
        for window in WINDOWS:
            with self.subTest(window=window):
                self.put("values.py", program)
                self.put("b.txt", "small\n")
                self.run_in(window, writes("values.py", program + "done = 1\n"),
                            task="add `done = 1` to values.py", check="grep -q done values.py")
                asked = [said(r) for r in self.requests if wants_file(r, "values.py")]
                self.assertTrue(asked)
                self.assertEqual(asked[0].count("--- values.py\n" + program), 1, asked[0][:2000])
