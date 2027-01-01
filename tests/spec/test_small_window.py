"""What the model is shown, in small windows and in big ones (brief, writer, pages of a long file).

Read from the requests that reach the fake server: what is there whole, what is cut and said to be cut, and what is not there.
"""
import re

from harness import WRITE, Case, head, kind, proves, shell, wants_file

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

    @proves("P35")
    def test_a_long_check_output_is_cut_where_it_says_so_and_its_end_stays(self):
        check = "echo FIRST-WORDS; seq 1000 1999; echo THE-REASON; grep -q ok out.txt"
        for window in (2048, *WINDOWS):
            with self.subTest(window=window):
                self.run_in(window, lambda n, body: WRITE, check=check)
                told = head(self.requests[0])
                shown = told[told.index("CHECK OUTPUT NOW"):]
                self.assertIn("FIRST-WORDS", shown)
                self.assertIn("THE-REASON", shown)
                self.assertRegex(shown, CUT)
                self.assertIn("CHECK: " + check, told)

    @proves("P35")
    def test_everything_long_at_once_still_fits_and_keeps_the_task(self):
        """A long task and step, many finished steps, a big file and a long output. The server refuses what does not fit."""
        goal = "GOAL-BEGIN " + "many words about the goal " * 200 + "GOAL-END"
        self.steps("\n".join(f"Write f{n}.txt with ok | grep -q ok f{n}.txt" for n in range(12))
                   + "\nSTEP-BEGIN " + "and more about the step " * 100 + "in out.txt | seq 500; grep -q ok out.txt", goal=goal)
        for n in range(12):
            self.put(f"f{n}.txt", "ok\n")
        self.put("big.txt", "a line of a big file\n" * 2000)
        for window in (2048, 8192):
            with self.subTest(window=window):
                self.assertEqual(self.run_in(window, lambda n, body: WRITE, task="TASK.md"), 0, self.out)
                told = head([r for r in self.requests if "YOUR STEP NOW (13)" in said(r)][0])
                for part in ("GOAL-BEGIN", "GOAL-END", "STEP-BEGIN", "in out.txt", "CHECK: seq 500; grep -q ok out.txt"):
                    self.assertIn(part, told)
                self.assertRegex(told, CUT)

    @proves("P34")
    def test_the_old_output_of_a_check_is_not_shown_as_the_one_of_now(self):
        check = "cat out.txt; grep -q ok out.txt"

        def script(n, body):
            return {**WRITE, "content": ["OLD-ERROR\n", "NEW-ERROR\n", "NEW-ERROR\n"][n] if n < 3 else "ok\n"}
        self.assertEqual(self.run_in(8192, script, "--turns", "2", check=check), 0, self.out)
        later = head(self.requests[2])
        now = later[later.index("CHECK OUTPUT NOW"):later.index("\n\n", later.index("CHECK OUTPUT NOW"))]
        self.assertIn("NEW-ERROR", now)
        self.assertNotIn("OLD-ERROR", now)

    @proves("P34")
    def test_no_file_is_shown_twice_in_one_prompt(self):
        self.put("b.txt", "bee\n")
        self.run_in(8192, lambda n, body: {**WRITE, "content": f"no {n}\n"} if n < 5 else WRITE, task="make out.txt say ok, using a.txt and b.txt")
        for request in self.requests:
            names = re.findall(r"^--- (\S+)$", request["messages"][1]["content"], re.M)
            self.assertEqual(len(names), len(set(names)), names)

    @proves("P32")
    def test_a_file_longer_than_one_reply_is_finished_in_parts(self):
        first = "".join(f"row {n}\n" for n in range(100))

        def script(n, body):
            if kind(body) == "action":
                more = "write_file" not in said(body) or "cut off" not in said(body)
                return {"thought": "", "tool": "write_file" if more else "append_file", "path": "out.txt"}
            return "```\nlast row\n```" if "add at the end" in said(body) else ("cut", "```\n" + first)
        code = self.run_in(8192, script, task="write 101 rows into out.txt", check="grep -qx 'row 0' out.txt && grep -qx 'row 98' out.txt && grep -qx 'last row' out.txt")
        self.assertEqual(code, 0, self.out)
        self.assertIn("The last saved line is: 'row 98'", said(self.requests[2]))
        self.assertEqual(self.text("out.txt"), first.removesuffix("row 99\n") + "last row\n")
