"""What the model is shown, in small windows and in big ones (brief, writer, pages of a long file).

Read from the requests that reach the fake server: what is there whole, what is cut and said to be cut, and what is not there.
"""
import re

from harness import WRITE, Case, head, kind, offered, proves, shell, wants_file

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

    @proves("P1031")
    def test_a_task_is_not_cut_in_a_prompt_that_has_room_for_it(self):
        """A task of 1000 tokens in a window of 8192: who wrote the file saw the half of it, in a prompt that was three quarters empty."""
        rules = [f"Rule {n}: the command c{n} prints the word w{n} and ends with exit code {n} when it is given nothing." for n in range(40)]
        for window in (8192, 32768):
            for off in ("", "whole-task"):
                with self.subTest(window=window, off=off):
                    self.steps("Write out.txt | grep -q ok out.txt", goal="\n".join(rules))
                    self.env["UNTILDONE_WITHOUT"] = off
                    self.again()
                    self.run_task(writes("out.txt", "ok\n"), "--ctx", str(window), server={"n_ctx": window}, task="TASK.md")
                    asked = [said(r) for r in self.requests if wants_file(r, "out.txt")]
                    self.assertTrue(asked)
                    self.assertEqual(all(rule in asked[0] for rule in rules), not off or window > 8192, asked[0])

    @proves("P1033", "P35")
    def test_a_shortened_conversation_is_not_longer_than_the_window(self):
        """The parts of the brief may take all of the room together, and the newest turns 30% more. Ollama cuts off the start of such a
        prompt, which holds the task, and says nothing."""
        for n in range(8):
            self.put(f"mod{n}.py", "".join(f"value_{n}_{k} = {k}  # a line\n" for k in range(70)))
        self.steps("Write out.txt with ok. " + "More words on it. " * 200 + "STEP-END | seq 3000; grep -q ok out.txt", goal="GOAL-BEGIN " + "Goal text here. " * 400)
        for window in (4096, 8192):
            with self.subTest(window=window):
                self.run_in(window, lambda n, body: shell(f"echo {n} >> log.txt; seq {n}000 {n}400"), "--turns", "14", "--attempts", "1",
                            "--effort", "14", "--rework", "0", task="TASK.md")
                self.assertTrue(self.journal("compact"))
                room = (window - window // 4 - 256) * 3              # characters, as long as the server has not counted any tokens
                self.assertLessEqual(max(sum(len(m["content"]) for m in r["messages"]) for r in self.requests), room)
                self.assertEqual([e["after"] for e in self.journal("compact") if e["after"] > room], [])
                last = head(self.requests[-1])
                for part in ("GOAL-BEGIN", "STEP-END", "CHECK: seq 3000; grep -q ok out.txt", "DONE SO FAR IN THIS ATTEMPT"):
                    self.assertIn(part, last)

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

    @proves("P883")
    def test_a_file_too_long_to_be_shown_to_its_writer_is_not_written_whole(self):
        program = "".join(f"value_{n} = {n}  # kept and needed by others\n" for n in range(500))

        def script(n, body):
            if kind(body) != "action":
                return "```\ndone = 1\n```"
            if n < 1:
                return {"thought": "", "tool": "write_file", "path": "values.py"}
            return {"thought": "", "tool": "append_file", "path": "values.py", "content": "done = 1\n"}
        self.put("values.py", program)
        code = self.run_in(8192, script, task="add `done = 1` to values.py", check="grep -q done values.py")
        self.assertEqual(code, 0, self.out)
        self.assertEqual(self.text("values.py"), program + "done = 1\n")
        self.assertIn("too long to be written whole", said(self.requests[1]))
        self.assertIn("edit_lines", str(offered(self.requests[1])))
        self.assertNotIn("write_file", str(offered(self.requests[1])))

    @proves("P691")
    def test_the_file_to_write_is_shown_also_when_300_others_stand_before_it(self):
        for n in range(320):
            self.put(f"a/x{n:04}.txt", f"{n}\n")
        program = "".join(f"value_{n} = {n}\n" for n in range(50))
        self.put("z/values.py", program)
        self.run_in(8192, writes("z/values.py", program + "done = 1\n"), task="add `done = 1` to z/values.py", check="grep -q done z/values.py")
        asked = [said(r) for r in self.requests if wants_file(r, "z/values.py")]
        self.assertTrue(asked)
        self.assertIn("--- z/values.py\n" + program, asked[0])

    @proves("P34")
    def test_a_file_that_fits_in_characters_is_shown_also_when_its_bytes_are_more(self):
        """2400 characters of Japanese are 7200 bytes: the room of the files is counted in characters."""
        program = "".join(f"# これは大切な説明の行です番号{n:03}\n" for n in range(120))
        self.assertTrue(len(program) < 2500 < 4592 < len(program.encode()), (len(program), len(program.encode())))
        self.put("notes.py", program)
        self.run_in(8192, lambda n, body: WRITE)
        self.assertIn("--- notes.py\n" + program, head(self.requests[0]))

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


class Bounded(Case):
    def test_the_question_for_a_check_of_a_long_task_fits_the_window(self):
        """A task without steps that the model cannot plan is one step, and that step is the whole task. The question for its check
        carried it whole: 35,000 characters for a window of 8,192 tokens, which the server refused, and the window was then smaller
        for the rest of the run."""
        goal = "Answer the questions below in a good way.\n" + "".join(f"Question {n}: what does the number {n} mean to us today?\n" for n in range(600))
        self.put("TASK.md", goal)
        script = lambda n, body: shell("true") if kind(body) == "action" else {} if kind(body) != "text" else "```\nx\n```"
        self.run_task(script, "--attempts", "1", "--effort", "1", "--rework", "0", task="TASK.md", server={"n_ctx": 8192})
        asked = [r for r in self.requests if kind(r) == "command"]
        self.assertTrue(asked)
        self.assertEqual(self.journal("overflow"), [])
        self.assertLess(max(len(said(r)) for r in asked), 12000)
        self.assertIn("Write one shell command", said(asked[0]))
