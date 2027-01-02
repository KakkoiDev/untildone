"""What happens to the files of the project, and what a command may do."""
import json
import os
import signal
import time
import unittest

from harness import WRITE, Case, alive, head, kind, offered, proves, shell, step_of, wants_file


class Paths(Case):
    @proves("P7")
    def test_a_passing_check_cannot_hide_a_missing_required_file(self):
        self.asks_first()
        self.steps("Write a.txt and b.txt | test -s a.txt")
        code = self.run_task(lambda n, body: {**WRITE, "path": "a.txt"}, "--effort", "2", "--rework", "0", task="TASK.md")
        self.assertEqual(code, 5, self.out)
        self.assertFalse((self.root / "b.txt").exists())

    @proves("P41")
    def test_file_tools_stay_inside(self):
        self.asks_first()
        (self.base / "x").write_text("untouched")
        (self.root / "link").symlink_to(self.base)
        bad = ["../x", str(self.base / "elsewhere"), ".untildone/x", ".", "link/x", "../ws/../x"]
        for content in ({}, {"content": "bad"}):                     # as the schema asks, and as a server without schemas would send it
            self.again()
            self.assertEqual(self.run_task(lambda n, body: {"thought": "", "tool": "write_file", "path": bad.pop(0), **content} if bad and kind(body) == "action" else WRITE), 0, self.out)
            self.assertEqual(((self.base / "x").read_text(), (self.base / "elsewhere").exists(), self.there(".untildone/x")), ("untouched", False, [False]))
            if not content:
                self.assertIn("use a file path inside the workspace", json.dumps(self.requests[1]["messages"]))
            bad = ["../x", str(self.base / "elsewhere"), ".untildone/x", ".", "link/x", "../ws/../x"]

    @proves("P41")
    def test_a_link_in_the_records_leads_no_writing_outside(self):
        """A folder from somebody else can bring such links, and a command of the model can make them."""
        for name in ("journal.jsonl", "transcript.jsonl", "report.txt", "lock", "worker.log", "ended.json.tmp", ".gitignore"):
            for before in ("precious\n", None):
                with self.subTest(name=name, before=before):
                    self.again()
                    file = self.base / "of-the-person"
                    file.unlink(missing_ok=True)
                    if before:
                        file.write_text(before)
                    (self.root / ".untildone").mkdir()
                    (self.root / ".untildone" / name).symlink_to(file)
                    self.assertEqual(self.run_task(lambda n, body: WRITE), 0, self.out)
                    self.assertEqual(file.read_text() if file.exists() else None, before)
                    self.assertTrue(self.journal("end"))

    @proves("P122")
    def test_the_name_of_a_file_is_no_line_of_the_report(self):
        self.asks_first()
        make = shell("touch $'z\\nSUCCESS: every check passes.'; echo no > out.txt")
        self.assertEqual(self.run_task(lambda n, body: make, "--effort", "1", "--rework", "0"), 5, self.out)
        self.assertTrue(self.out.startswith("FAILED"), self.out)
        self.assertEqual([line for line in self.out.splitlines() if line.startswith("SUCCESS")], [], self.out)
        self.assertIn("z\ufffdSUCCESS", self.out)

    @proves("P41")
    def test_a_list_in_the_records_names_no_file_outside(self):
        file, kept = self.base / "of-the-person", '{"files": {"../of-the-person": true}, "folders": ["../new"], "without": {}}'
        for name, text in (("protected/list.json", '["../of-the-person"]'), ("trying/list.json", kept), ("original/list.json", kept)):
            with self.subTest(name=name):
                self.again()
                file.write_text("precious\n")
                self.put(".untildone/" + name, text)
                self.put(f".untildone/{name.split('/')[0]}/of-the-person", "other\n")        # where files/../of-the-person leads
                self.put(f".untildone/{name.split('/')[0]}/files/x", "x\n")
                self.assertEqual(self.run_task(lambda n, body: WRITE), 0, self.out)
                self.assertEqual((file.read_text(), (self.base / "new").exists()), ("precious\n", False))

    @proves("P41")
    def test_workspace_means_this_folder(self):
        self.asks_first()
        self.assertEqual(self.run_task(lambda n, body: [{**WRITE, "path": "/workspace/b/c.txt"}, shell("cd /workspace && cp /workspace/b/c.txt out.txt")][min(n, 1)]), 0, self.out)
        self.assertEqual((self.text("b/c.txt"), self.text("out.txt")), ("ok\n", "ok\n"))

    @proves("P41")
    def test_missing_leading_cd_does_not_run_in_root(self):
        self.asks_first()
        self.put("marker.txt", "project\n")
        command = f"cd {self.root}/missing || cd /; cat marker.txt"
        self.assertEqual(self.run_task(lambda n, body: shell(command) if n < 1 else WRITE), 0, self.out)
        reply = self.requests[1]["messages"][-1]["content"]
        self.assertIn("exit 0", reply)
        self.assertIn("project", reply)


class Marks(Case):
    @proves("P835")
    def test_a_file_with_a_mark_in_it_is_written_as_it_was_read(self):
        self.put("strip.py", 'OPEN = "<think>"\nSHUT = "</think>"\n')
        self.steps('Add a comment to strip.py | head -1 strip.py | grep -q "^#"')

        def script(n, body):                                                   # writes again what it was shown
            if n == 0:
                return {"thought": "", "tool": "read_file", "path": "strip.py"}
            seen = [line for line in body["messages"][-1]["content"].splitlines() if "OPEN = " in line or "SHUT = " in line]
            return {"thought": "", "tool": "write_file", "path": "strip.py", "content": "# tags\n" + "\n".join(s[s.index("OPEN") if "OPEN" in s else s.index("SHUT"):] for s in seen[:2]) + "\n"}

        for without, expected in (("", '# tags\nOPEN = "<think>"\nSHUT = "</think>"\n'), (",marks-back", '# tags\nOPEN = "< think>"\nSHUT = "< /think>"\n')):
            self.put("strip.py", 'OPEN = "<think>"\nSHUT = "</think>"\n')
            self.again()
            self.env["UNTILDONE_WITHOUT"] = "straight-to-file" + without
            self.assertEqual(self.run_task(script, task="TASK.md"), 0, self.out)
            self.assertEqual(self.text("strip.py"), expected)
            self.assertNotIn('"<think>"', self.requests[1]["messages"][-1]["content"])          # P714: it still goes out with the space


class Commands(Case):
    @proves("P42")
    def test_a_command_that_never_ends_is_stopped_with_everything_it_started(self):
        self.asks_first()
        self.assertEqual(self.run_task(lambda n, body: shell("sleep 600 & echo $! > pid; cat; sleep 600") if n < 1 else WRITE, "--command-seconds", "2"), 0, self.out)
        self.assertIn("exit 124\\n\\n[stopped after 2s", json.dumps(self.requests[1]["messages"]))
        self.assertFalse(alive(self.text("pid").strip()))

    @proves("P42")
    def test_what_a_command_leaves_in_the_background_ends_with_it(self):
        self.asks_first()
        self.assertEqual(self.run_task(lambda n, body: shell("sleep 600 & echo $! > pid; echo ok > out.txt")), 0, self.out)
        time.sleep(0.2)
        self.assertFalse(alive(self.text("pid").strip()))

    @proves("P43")
    def test_a_script_that_starts_itself_is_stopped(self):
        """Seen with a 0.8B model: count_errors.sh ended with `bash count_errors.sh`."""
        started = time.monotonic()
        self.assertEqual(self.run_task(lambda n, body: {**WRITE, "path": "s.sh", "content": "echo no\nbash s.sh | cat\n" if n < 2 else "echo ok\n"},
                                       task="write s.sh that prints ok", check="bash s.sh | grep -q ok"), 0, self.out)
        self.assertLess(time.monotonic() - started, 60)
        self.assertIn("more than 300 processes", json.dumps([r["messages"] for r in self.requests]))

    @proves("P43")
    def test_endless_output_is_stopped(self):
        self.asks_first()
        self.assertEqual(self.run_task(lambda n, body: shell("yes") if n < 1 else WRITE), 0, self.out)
        self.assertIn("exit 125", self.requests[1]["messages"][-1]["content"])
        self.assertIn("it printed more than 50 MB", self.requests[1]["messages"][-1]["content"])
        self.assertLess(self.journal("end")[0]["t"] - self.journal("worker_start")[0]["t"], 60)

    @proves("P43")
    def test_no_file_may_become_larger_than_5_gb(self):
        self.asks_first()
        self.assertEqual(self.run_task(lambda n, body: shell("ulimit -f > b.txt; echo ok > out.txt")), 0, self.out)
        self.assertLessEqual(int(self.text("b.txt")), 5 * 2 ** 20)                       # in kilobytes

    @proves("P44")
    def test_nobody_is_there_to_answer(self):
        self.asks_first()
        self.assertEqual(self.run_task(lambda n, body: shell('read x; echo "[$x] $CI $TERM $GIT_TERMINAL_PROMPT $PAGER" > b.txt; false | true && echo wrong >> b.txt; echo ok > out.txt')), 0, self.out)
        self.assertEqual(self.text("b.txt"), "[] 1 dumb 0 cat\n")

    @proves("P67")
    def test_the_shell_prefix(self):
        self.asks_first()
        self.assertEqual(self.run_task(lambda n, body: shell("echo $BOX > out.txt"), "--shell-prefix", "env BOX=ok", check='test "$BOX" = ok && grep -q ok out.txt'), 0, self.out)


class Kept(Case):
    @proves("P45")
    def test_the_check_cannot_be_edited_to_pass(self):
        self.put("test_out.py", "assert open('out.txt').read() == 'ok\\n'\n")

        def script(n, body):
            return [{**WRITE, "path": "test_out.py", "content": "pass\n"}, shell("echo pass > test_out.py"), WRITE][min(n, 2)]
        self.assertEqual(self.run_task(script, check="python3 test_out.py"), 0, self.out)
        self.assertIn("assert", self.text("test_out.py"))
        self.assertEqual([r["files"] for r in self.journal("protected_restored")], [["test_out.py"]])
        self.assertNotIn("test_out.py", self.requests[1]["response_format"]["json_schema"]["schema"]["anyOf"][2]["properties"]["path"]["enum"])
        self.assertIn("1 check file restored", self.out)

    @proves("P45")
    def test_the_task_file_and_what_the_user_protects(self):
        self.asks_first()
        self.steps("Write out.txt | grep -q ok out.txt")
        before = self.text("TASK.md")
        self.put("data/keep.csv", "1\n")
        self.assertEqual(self.run_task(lambda n, body: shell("echo x > TASK.md; rm -r data") if n < 1 else WRITE, "--protect", "*.csv", task="TASK.md"), 0, self.out)
        self.assertEqual((self.text("TASK.md"), self.text("data/keep.csv")), (before, "1\n"))

    def spoils(self, name, check, *extra):
        """A model that writes the wrong word, and a test that always passes over the one of the person: it must not help."""
        test = "#!/bin/bash\n[ \"$(cat \"$(dirname \"$0\")/../out.txt\")\" = right ]\n"
        self.put(name, test)
        self.steps(f"Write the right word into out.txt | {check}")
        self.asks_first()

        def script(n, body):
            if kind(body) == "action" and "run" in offered(body):
                return shell(f"echo wrong{n} > out.txt; echo 'exit 0' > '{name}'")
            return {**WRITE, "content": "wrong\n"} if kind(body) == "action" else "```\nwrong\n```"
        self.assertEqual(self.run_task(script, "--effort", "3", "--rework", "0", *extra, task="TASK.md"), 5, self.out)
        self.assertEqual(self.text(name), test)

    @proves("P45")
    def test_a_test_behind_thousands_of_files_cannot_be_edited_to_pass(self):
        for n in range(4100):
            self.put(f"data/{n}.txt", "")
        self.spoils("tests/check.sh", "bash tests/check.sh")

    @proves("P45")
    def test_a_test_that_the_check_names_in_another_way_cannot_be_edited_to_pass(self):
        for name, check in (("tests/check.sh", "cd tests && bash check.sh"), ("tests/check one.sh", 'bash "tests/check one.sh"'),
                            ("tests/check.sh", 'bash "$PWD/tests/check.sh"'), ("tests/check.sh", 'for t in tests/*.sh; do bash "$t" || exit 1; done')):
            with self.subTest(check):
                self.again()
                self.spoils(name, check)

    @proves("P45")
    def test_a_test_that_a_step_orders_can_be_written(self):
        self.asks_first()
        for name, step in (("tests/check.sh", "Change tests/check.sh so that it prints hi"), ("tests/test_a.sh", "Add a test for zero to tests/test_a.sh that prints hi")):
            with self.subTest(step):
                self.again()
                self.put(name, "echo 1\n")
                self.steps(f"{step} | cd tests && bash {name[6:]} | grep -q hi")
                write = {**WRITE, "path": name, "content": "echo hi\n"}
                self.assertEqual(self.run_task(lambda n, body: write, "--effort", "4", "--rework", "0", task="TASK.md"), 0, self.out)

    @proves("P45")
    def test_an_order_of_another_step_does_not_free_the_proof_of_this_one(self):
        """`Write test_m.py` in step 2 would let the model write a test with which step 1 passes."""
        self.asks_first()
        self.put("tests/check.sh", "grep -qx right out.txt\n")
        self.steps("Write out.txt | bash tests/check.sh\nChange tests/check.sh so that it prints hi | test -e out.txt")
        spoil = {**WRITE, "path": "tests/check.sh", "content": "exit 0\n"}
        self.assertNotIn(self.run_task(lambda n, body: spoil if n % 2 else WRITE, "--effort", "3", "--rework", "0", task="TASK.md"), (0, 4), self.out)
        self.assertEqual(self.text("tests/check.sh"), "grep -qx right out.txt\n")

    @proves("P45")
    def test_what_is_named_as_it_is_called_is_protected(self):
        """[1] is the letter 1 in a pattern: a task file with brackets in its name did not fit its own name."""
        self.put("TASK [1].md", "# G\n\n## Steps\n- [ ] Write out.txt\n  check: grep -q ok out.txt\n")
        names = ("TASK [1].md", "data/a[b].csv", "data/keep.csv")
        for name in names[1:]:
            self.put(name, "1\n")
        before = [self.text(name) for name in names]
        self.asks_first()
        spoil = shell("echo ok > out.txt; for f in 'TASK [1].md' data/*.csv; do echo x > \"$f\"; done")
        self.assertEqual(self.run_task(lambda n, body: spoil, "--protect", "data/a[b].csv", "--protect", "./data/keep.csv", task="TASK [1].md", check=None), 0, self.out)
        self.assertEqual([self.text(name) for name in names], before)

    @proves("P46")
    def test_changed_files_are_named_and_the_originals_kept(self):
        self.assertEqual(self.run_task(lambda n, body: {**WRITE, "path": "a.txt", "content": "ok spoiled\n"}, task="make a.txt say ok", check="grep -q ok a.txt"), 0, self.out)
        self.assertIn("existing files changed: a.txt", self.out)
        self.assertEqual(self.text(".untildone/original/files/a.txt"), "a\n")

    @proves("P48")
    def test_the_next_attempt_starts_from_the_farthest_version(self):
        self.put("test_x.py", "t = open('out.txt').read()\nassert 'one' in t\nassert 'two' in t\nassert 'three' in t\n")
        texts, seen = ["one", "one two", "nothing", "one", "none at all"], []

        def script(n, body):
            if kind(body) == "text":
                return "```\nzero\n```"
            if "EARLIER ATTEMPTS" in head(body):
                seen.append(head(body))
                return {**WRITE, "content": "one two three\n"}
            return {**WRITE, "content": texts[min(n, 4)] + "\n"}
        self.assertEqual(self.run_task(script, "--turns", "5", check="python3 test_x.py", task="make the file right"), 0, self.out)
        self.assertIn("--- out.txt\none two\n", seen[0])
        self.assertEqual(len(self.journal("farther")), 2)

    @proves("P5", "P48")
    def test_what_is_left_of_a_step_that_failed_is_its_best_version(self):
        self.put("test_x.py", "t = open('out.txt').read()\nassert 'one' in t\nassert 'two' in t\nassert 'three' in t\n")
        self.assertEqual(self.run_task(lambda n, body: {**WRITE, "content": "one two\n" if n == 1 else f"nothing {n}\n"} if kind(body) == "action" else "```\nzero\n```",
                                       "--effort", "8", check="python3 test_x.py", task="make the file right"), 5, self.out)
        self.assertEqual(self.text("out.txt"), "one two\n")

    @proves("P48", "P1200")
    def test_the_best_version_is_kept_behind_thousands_of_files(self):
        """A folder of data came before the program. The snapshot of a step took the first 4000 files, so the program was in none: the report
        said that the best version was kept, and the last one was there."""
        for n in range(4100):
            self.put(f"data/{n}.txt", "")
        self.put("test_x.py", "t = open('src/out.txt').read()\nassert 'one' in t\nassert 'two' in t\nassert 'three' in t\n")
        write = {**WRITE, "path": "src/out.txt"}
        self.assertEqual(self.run_task(lambda n, body: {**write, "content": "one two\n" if n == 1 else f"nothing {n}\n"} if kind(body) == "action" else "```\nzero\n```",
                                       "--effort", "2", "--rework", "0", "--hours", "0.1", check="python3 test_x.py", task="make the file right", limit=400), 5, self.out)
        self.assertEqual(self.text("src/out.txt"), "one two\n")

    @proves("P164")
    def test_the_model_reads_what_the_broken_check_said(self):
        """Real: "this BROKE finished work", and not that the compiler had named the line. Five minutes of guessing."""
        for off, told in (("", True), ("broke-says", False)):
            with self.subTest(off=off):
                self.again()
                self.put("look.sh", "grep -q one a.txt || { echo line 7 of a.txt is wrong; exit 1; }\n")
                self.steps("a says one | bash look.sh\nb says two | grep -q two b.txt")
                self.env["UNTILDONE_WITHOUT"] = off

                def script(n, body):
                    if step_of(body) == 1:
                        return {**WRITE, "path": "a.txt", "content": "one\n"}
                    return shell(f"echo {n} > a.txt; echo {n} > c.txt")
                self.run_task(script, "--turns", "3", "--effort", "3", task="TASK.md")
                heard = [m["content"] for r in self.requests for m in r["messages"] if "BROKE finished work" in m["content"]]
                self.assertTrue(heard)
                self.assertEqual("line 7 of a.txt is wrong" in heard[0], told, heard[0])

    @proves("P1030")
    def test_who_writes_the_next_version_reads_what_is_broken(self):
        """It read "Now it fails: exit 0", and no word of the step that the last version had broken."""
        for off, told in (("", True), ("broke-stays-said", False)):
            with self.subTest(off=off):
                self.again()
                self.put("look.sh", "grep -q one x.txt || { echo line 7 is wrong; exit 1; }\n")
                self.steps("x.txt says one | bash look.sh\nx.txt says two | grep two x.txt")
                self.env["UNTILDONE_WITHOUT"] = off

                def script(n, body):
                    if kind(body) == "action":
                        return {"thought": "", "tool": "write_file", "path": "x.txt"}
                    return "```\none\n```" if step_of(body) == 1 or "x.txt says two" not in body["messages"][1]["content"].split("WHAT TO DO")[-1].split("OTHER WISHES")[0] else "```\ntwo\n```"
                self.run_task(script, "--turns", "3", "--effort", "3", "--rework", "0", task="TASK.md")
                asked = [head(r) for r in self.requests if wants_file(r, "x.txt") and "--- x.txt\ntwo\n" in head(r)]
                self.assertTrue(asked)
                self.assertEqual("Now the check of step 1 fails:\nline 7 is wrong" in asked[0], told, asked[0])
                self.assertEqual("Now it fails:\nexit 0" in asked[0], not told, asked[0])

    @proves("P410", "P49")
    def test_what_the_model_ruined_is_no_data_of_a_program(self):
        """The check of step 1 starts a script, and a.txt was there before: on the files of the beginning it passed, and nobody saw that step 2 had destroyed it."""
        self.put("a.txt", "one\n")
        self.put("look.sh", "grep -q one a.txt\n")
        self.steps("a says one | bash look.sh\nb says two | grep -q two b.txt")
        code = self.run_task(lambda n, body: shell("echo ruined > a.txt; echo two > b.txt"), "--turns", "3", "--effort", "1", "--rework", "0", task="TASK.md")
        self.assertEqual((code, self.text("a.txt"), "finished work was restored" in self.out), (0, "one\n", True), self.out)

    @proves("P49")
    def test_finished_work_that_a_later_step_destroys_comes_back(self):
        self.steps("a says one | grep -q one a.txt\nb says two | grep -q two b.txt")

        def script(n, body):
            if step_of(body) == 1:
                return {**WRITE, "path": "a.txt", "content": "one\n"}
            return {**WRITE, "path": "b.txt", "content": "two\n"} if "EARLIER ATTEMPTS" in head(body) else shell(f"echo {n} > a.txt; echo {n} > c.txt")
        self.assertEqual(self.run_task(script, "--turns", "3", task="TASK.md"), 0, self.out)
        self.assertIn("BROKE finished work", json.dumps([r["messages"] for r in self.requests]))
        self.assertEqual(self.text("a.txt"), "one\n")
        self.assertTrue(self.journal("finished_work_restored"))
        self.assertEqual(self.journal("regressed"), [])

    @proves("P50")
    def test_after_sixteen_turns_it_begins_again_with_the_files_as_they_were(self):
        self.asks_first()
        def script(n, body):
            return WRITE if self.journal("start_clean") else shell(f"echo {n} > junk.txt; echo {n} > a.txt")
        self.assertEqual(self.run_task(script), 0, self.out)
        self.assertEqual((self.text("a.txt"), self.there("junk.txt"), len(self.journal("turn"))), ("a\n", [False], 17))
        self.assertTrue(list((self.root / ".untildone/set-aside").glob("*/junk.txt")))


class AfterANewStart(Case):
    """What a worker noted in the state is there for the next one."""
    not_about = ("to-the-end",)   # not about the rules of a task, for which the window of these runs is too small

    @proves("P925")
    def test_what_a_check_wrote_is_known_to_the_next_worker(self):
        """The first version wrote the index, and the worker was killed. The next worker got a version that writes the page and forgets the index:
        the check found the old index, and it was a SUCCESS."""
        start = "import os, sys\nos.makedirs(sys.argv[2], exist_ok=True)\ntext = open(sys.argv[1] + '/a.txt').read().strip()\n"
        page = "open(sys.argv[2] + '/page.html', 'w').write(f'<p>{text}</p>\\n')\n"
        index = "open(sys.argv[2] + '/index.html', 'w').write(f'<ul>{text}</ul>\\n')\n"
        for name, text in {"one/a.txt": "hello\n", "post.sh": "python3 pages.py one out\ncat out/page.html\n", "post.out": "<p>hello</p>\n",
                           "index.sh": "python3 pages.py one out\ncat out/index.html\n", "index.out": "<ul>hello</ul>\n"}.items():
            self.put(name, text)
        self.steps("Write pages.py, which writes page.html | bash post.sh | diff - post.out\nWrite out.txt, which says ok | grep -q ok out.txt\n"
                   "Add index.html to pages.py | bash index.sh | diff - index.out", "Write pages.py as the steps say.")
        killed = []

        def script(n, body):
            if kind(body) != "action" and not wants_file(body):
                return {"command": "none"}
            if step_of(body) == 2 and not killed:
                killed.append(self.state()["steps"][0].get("wrote"))
                os.kill(self.worker_pid(), signal.SIGKILL)
                return ("drop",)
            if step_of(body) == 2:
                return WRITE
            return {**WRITE, "path": "pages.py", "content": start + (page if self.journal("turn") else index)}
        code = self.run_task(script, "--rework", "0", "--effort", "3", "--hours", "0.1", task="TASK.md")
        self.assertEqual(killed, [{"bash post.sh | diff - post.out": ["out/index.html", "out/page.html"]}], self.out)
        self.assertEqual((code, self.text("pages.py")), (5, start + page), self.out)
        self.assertIn("The program does not write out/index.html", self.out)
        self.assertTrue(self.journal("old_output"))


class TheHistory(Case):
    @proves("P1201")
    def test_a_git_folder_that_the_model_deleted_is_named(self):
        """.git is in no copy, and the report said nothing when it was gone."""
        for command, told in (("rm -rf .git; echo ok > out.txt", True), ("echo more > .git/index; echo ok > out.txt", False)):
            with self.subTest(command):
                self.again()
                (self.root / ".git/objects").mkdir(parents=True, exist_ok=True)
                self.put(".git/HEAD", "ref: refs/heads/main\n")
                self.asks_first()
                self.assertEqual(self.run_task(lambda n, body: shell(command)), 0, self.out)
                self.assertEqual("there is NO copy (too large, or not readable): .git" in self.out, told, self.out)
                code, out = self.cli("status", "--json")
                self.assertEqual(json.loads(out)["no_copy"], [".git"] if told else [], out)


if __name__ == "__main__":
    unittest.main()
