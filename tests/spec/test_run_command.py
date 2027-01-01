"""What `run` is given on the command line is used, or it is said that it is not."""
import signal
import unittest

from harness import WRITE, Case, kind, proves, shell


class Protect(Case):
    def test_a_path_as_the_shell_completes_it_protects_the_file(self):
        for pattern in ("./a.txt", str(self.root / "a.txt")):
            with self.subTest(pattern):
                self.again()
                code = self.run_task(lambda n, body: shell("echo model > a.txt; echo ok > out.txt"), "--protect", pattern)
                self.assertEqual((code, self.text("a.txt")), (0, "a\n"), self.out)

    def test_it_is_not_forgotten_when_a_step_is_added(self):
        """A command wrote over the file, and the run ended as SUCCESS."""
        one = "make out.txt | grep -q ok out.txt"
        spoil = shell("echo model > a.txt; echo ok > out.txt; echo ok > two.txt")
        self.asks_first()
        self.steps(one)
        self.assertEqual(self.run_task(lambda n, body: shell("echo ok > out.txt"), "--protect", "a.txt", task="TASK.md"), 0, self.out)
        self.steps(one + "\nmake two.txt | grep -q ok two.txt")
        self.assertEqual((self.run_task(lambda n, body: spoil, task="TASK.md"), self.text("a.txt")), (0, "a\n"), self.out)
        self.assertIn("still protected, as before: a.txt", self.out)
        self.assertNotIn("TASK.md. With", self.out)
        self.steps(one)
        self.run_task(lambda n, body: spoil, "--fresh", task="TASK.md")
        self.assertEqual(self.state()["protect"], ["TASK.md"])


class Begins(Case):
    @proves("P123")
    def test_a_task_begun_afresh_does_not_get_the_reply_of_the_model_before(self):
        """Stopped while the command of a reply ran: with --fresh it ran once more, also with another model."""
        self.asks_first()
        self.steps("make out.txt | grep -q ok out.txt")
        self.model(lambda n, body: shell("echo old >> old.txt; sleep 60"))
        proc = self.start("run", "TASK.md", *self.options("--hours", "0.1"))
        self.wait_for((self.root / "old.txt").exists)
        proc.send_signal(signal.SIGINT)
        self.assertEqual(self.ended(proc, 30), 130)
        (self.root / "old.txt").unlink()
        self.assertEqual(self.run_task(lambda n, body: WRITE, "--fresh", task="TASK.md"), 0, self.out)
        self.assertEqual((self.there("old.txt"), self.journal("reply_reused")), ([False], []))


class Draft(Case):
    def test_a_check_of_several_lines_comes_back_whole(self):
        check = "python3 count.py | grep -q 1\npython3 count.py | grep -q zzz"

        def script(n, body):
            if kind(body) == "plan":
                return {"steps": [{"do": "write count.py that prints the number of lines of a.txt", "creates": ["count.py"], "expect": ""}]}
            return {"file": "count.py", "check": check}

        self.model(script)
        code, out = self.cli("draft", "make count.py", "--url", self.models[-1].url)
        self.assertEqual(code, 0, out)
        self.put("count.py", "print(1)\n")  # passes the first line, not the second
        code, out = self.cli("check")
        self.assertIn("python3 count.py | grep -q zzz", out)
        self.assertNotIn("passes already", out)
        self.assertIn("fails now as it should", out)


class BesideARun(Case):
    def test_trying_the_checks_leaves_a_run_in_the_same_folder_alone(self):
        """`check` puts back what its checks changed. That was also what the run had written meanwhile, and its command was killed."""
        self.steps("make out.txt say ok | grep -q ok out.txt\nmake late.txt | sleep 3; test -s late.txt")
        self.model(lambda n, body: shell("touch began; sleep 2; echo ok > out.txt; echo late > late.txt"))
        run = self.start("run", "TASK.md", *self.options())
        self.wait_for(lambda: self.there("began") == [True])
        code, out = self.cli("check")
        self.ended(run, 60)
        self.assertEqual((code, run.returncode), (3, 0), out)
        self.assertIn("a run works in this folder now", out)
        self.assertEqual((self.text("out.txt"), self.text("late.txt")), ("ok\n", "late\n"))
        self.assertEqual([r for r in self.journal("turn") if "exit -9" in str(r)], [])


if __name__ == "__main__":
    unittest.main()
