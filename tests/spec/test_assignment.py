"""What the user writes: TASK.md, its ticks, and checks as people write them."""
import json
import re
import time
import unittest

from harness import CLONE, WRITE, Case, head, proves, shell, step_of, wants_file


class Assignment(Case):
    @proves("P90")
    def test_a_ticked_step_without_a_check_is_left_alone(self):
        self.put("TASK.md", "# G\n## Steps\n- [x] write notes.txt\n- [ ] write out.txt\n  check: `grep -q ok out.txt`\n")
        self.assertEqual(self.run_task(lambda n, body: WRITE, task="TASK.md"), 4, self.out)
        self.assertEqual((["content of out.txt" in head(r) for r in self.requests], self.there("notes.txt")), ([True], [False]))
        self.assertRegex(self.out, r"done: 2/2 steps[^\n]*\n  \[x\] 1\. write notes\.txt .*\(ticked by you, not checked\)\n  \[x\] 2\. write out\.txt [^(]*\n")
        self.assertEqual([(s["status"], s["check_from"], s.get("ticked", False), s["attempts"]) for s in self.state()["steps"]], [("done", "none", True, 0), ("done", "user", False, 1)])

    @proves("P90")
    def test_the_check_of_a_ticked_step_decides(self):
        self.put("TASK.md", "# G\n## Steps\n- [x] write out.txt\n  check: `grep -q ok out.txt`\n")
        self.assertEqual(self.run_task(lambda n, body: WRITE, task="TASK.md"), 0, self.out)
        self.assertEqual((len(self.requests), self.text("out.txt"), "ticked" in self.out), (1, "ok\n", False), self.out)

    @proves("P90")
    def test_a_tick_that_the_model_writes_counts_for_nothing(self):
        """TASK.md is outside the project folder, where nothing puts it back."""
        self.asks_first()
        task = self.base / "TASK.md"
        task.write_text("# G\n## Steps\n- [ ] think about it\n  check: `grep -q ok out.txt`\n- [ ] write two.txt\n")
        tick = shell(f"sed -i.bak 's/\\[ \\]/[x]/' '{task}'")
        self.assertEqual(self.run_task(lambda n, body: tick, "--attempts", "1", "--turns", "2", task=str(task), check=""), 2, self.out)
        self.assertIn("- [x] write two.txt", task.read_text())
        self.assertNotIn("ticked", self.out)
        code = self.run_task(lambda n, body: {**WRITE, "path": "two.txt"} if step_of(body) == 2 else WRITE, task=str(task), check="")
        self.assertEqual((code, self.there("out.txt", "two.txt")), (4, [True, True]), self.out)
        self.assertIn("The tick of step 2 was changed after this task began", self.out)
        self.assertNotIn("ticked by you", self.out)

    @proves("P91")
    def test_a_long_output_into_grep_or_head_does_not_fail_by_chance(self):
        names = [f"p{n}.py" for n in range(1, 9)]
        self.steps("\n".join(f"Write {n} | python3 {n} | {'head -1 | ' * (n > 'p4')}grep -q Hello" for n in names))
        named = lambda body: next((name for name in names if wants_file(body, name)), names[step_of(body) - 1])  # noqa: E731
        script = lambda n, body: {**WRITE, "path": named(body), "content": 'print("Hello")\nfor i in range(3000):\n    print("row", i)\n'}  # noqa: E731
        self.assertEqual((self.run_task(script, "--hours", "0.1", task="TASK.md"), len(self.requests)), (0, len(names)), self.out)

    @proves("P91")
    def test_a_program_that_writes_on_after_grep_has_ended(self):
        """Not by chance here, but each time. The bash 3.2 of a Mac did not read the rest."""
        slow = "(cat out.txt; sleep 0.3; echo more; echo more)"
        self.steps(f"Write out.txt | {slow} | grep -q ok && {slow} | head -n 1 | grep -q ok")
        self.assertEqual((self.run_task(lambda n, body: WRITE, task="TASK.md"), len(self.requests)), (0, 1), self.out)

    @proves("P91")
    def test_a_program_that_holds_the_pipe_open_is_not_waited_for(self):
        self.steps("Write out.txt | test -s out.txt && (sleep 60 & cat out.txt) | grep -q ok")
        started = time.monotonic()
        self.assertEqual(self.run_task(lambda n, body: WRITE, task="TASK.md"), 0, self.out)
        self.assertLess(time.monotonic() - started, 20)

    @proves("P92")
    def test_every_step_and_check_that_a_person_sees_is_read(self):
        for case in json.loads((CLONE / "tests/cases/task_files.json").read_text("utf-8")):
            with self.subTest(case["why"]):
                (self.root / "TASK.md").write_bytes(case["file"].encode(case.get("encoding", "utf-8")))
                out = self.cli("check")[1]
                found = re.findall(r"^\d+\. (.*)\n   check: ((?:.|\n)*?)\n   (?:ok|PROBLEM)", out, re.M)
                self.assertEqual([list(row) for row in found], case["steps"], out)
                n = len(case["steps"])
                self.assertRegex(out, rf"(?m)^{n} step{'s' * (n != 1)}, ")

    @proves("P53")
    def test_a_step_with_two_files_is_not_done_with_the_first(self):
        for task in ("Write out.txt and two.txt", "Write out.txt\n  and two.txt", "out.txtとtwo.txtを作成する"):
            with self.subTest(task):
                self.again()
                (self.root / "two.txt").unlink(missing_ok=True)
                self.put("TASK.md", f"# G\n## Steps\n- [ ] {task}\n")
                code = self.run_task(lambda n, body: WRITE if not (self.root / "out.txt").exists() else {**WRITE, "path": "two.txt"}, task="TASK.md")
                self.assertEqual((code, self.there("out.txt", "two.txt"), self.state()["steps"][0]["check"]), (4, [True, True], "test -s out.txt && test -s two.txt"), self.out)


if __name__ == "__main__":
    unittest.main()
