"""A model server that misbehaves: the run ends within its limit, goes on when the server is back, costs no step of the work, and the report
says that it was the server."""
import os
import shlex
import signal
import sys
import unittest

from harness import HERE, WRITE, Case, alive, proves, shell
from test_survives import free_port

# What a server, or what stands before it, can send instead of an answer.
NOT_AN_ANSWER = {
    "too_many_requests": ("http", 429, "slow down"),
    "the_key_ran_out": ("http", 401, "who are you"),
    "not_ready": ("http", 503, "loading"),
    "the_page_of_a_proxy": ("raw", 200, "<html><body>Bad gateway</body></html>\n"),
    "nothing_at_all": ("raw", 200, ""),
    "half_of_the_json": ("raw", 200, 'data: {"choices": [{"delta": {"content": "{\\"tho\n'),
    "an_error_with_status_200": ("raw", 200, 'data: {"error": {"message": "Compute error"}}\n\n'),
}
CHECK = ("run", "make out.txt say ok", "--check", "grep -q ok out.txt")


class BadServer(Case):
    def work(self):
        """(turns, attempts) of the step."""
        step = self.state()["steps"][0]
        return step.get("turns", 0), step.get("attempts", 0)

    @proves("P18")
    def test_what_is_no_answer_costs_no_work(self):
        self.settings(second=0.05)
        for name, what in NOT_AN_ANSWER.items():
            with self.subTest(name):
                self.again()
                self.assertEqual(self.run_task(lambda n, body: what if n < 2 else WRITE), 0, self.out)
                self.assertEqual((self.work(), len(self.journal("server_error"))), ((1, 1), 2), self.out)

    @proves("P82", "P4", "P450")
    def test_a_limit_or_a_lost_model_ends_in_time_and_the_next_run_goes_on(self):
        """The smallest request fails too: for a limit of requests, and for a model that somebody took from the server."""
        self.settings(second=0.02)
        for status in (429, 404):
            with self.subTest(status=status):
                self.again()
                server = self.model(lambda n, body: ("http", status, "not now"))
                server.failing = status
                code, out = self.cli(*CHECK, *self.options("--hours", "0.0012", "--effort", "1"))
                self.assertEqual((code, self.state()["status"], self.work()), (2, "incomplete", (0, 0)), out)
                self.assertRegex(out, r"FAILED: the time you allowed \(--hours\) ran out before step 1 was done, and the model server was not working")
                self.assertIn(f"HTTP {status}", out)
                self.model(lambda n, body: WRITE)
                self.assertEqual(self.cli("run", *self.options("--effort", "1"))[0], 0, self.out)

    @proves("P650")
    def test_steps_given_up_while_the_server_fails_are_said_to_be_its_doing(self):
        """A GPU out of memory: health and the smallest request are fine, every other request fails."""
        self.settings(second=0.005)
        code = self.run_task(lambda n, body: ("http", 500, "CUDA out of memory"), "--effort", "1", "--rework", "0")
        self.assertEqual(code, 5, self.out)
        self.assertRegex(self.out, r"FAILED: step 1 does not pass its check, and the model server was not working")
        self.assertIn("CUDA out of memory", self.out)

    @proves("P650")
    def test_a_failure_with_a_server_that_works_does_not_blame_it(self):
        self.settings(second=0.02)
        self.assertEqual(self.run_task(lambda n, body: ("http", 500) if n < 1 else shell("echo no > out.txt"), "--effort", "1", "--rework", "0"), 5, self.out)
        self.assertNotIn("server was not working", self.out)

    @proves("P651")
    def test_a_window_that_no_prompt_fits_in_is_named(self):
        self.settings(second=0.02)
        code = self.run_task(lambda n, body: ("http", 400, "the request exceeds the available context size"), "--effort", "1", "--rework", "0")
        self.assertEqual(code, 5, self.out)
        self.assertIn("the model server was not working", self.out)
        self.assertIn("refuses every prompt as too long", self.out)

    @proves("P652")
    def test_a_server_that_comes_back_with_a_smaller_window_gets_smaller_prompts(self):
        """Ollama does not refuse a prompt that is too long: it cuts off its start, and says nothing."""
        self.settings(second=0.02)
        loaded = [{"name": "bad", "context_length": 12000}]

        def script(n, body):
            if n:
                return WRITE
            loaded[0]["context_length"] = 5000                   # started again, with other settings
            return ("drop",)
        self.assertEqual(self.run_task(script, server={"props": False, "loaded": loaded}), 0, self.out)
        self.assertEqual([r["ctx"] for r in self.journal("worker_start")], [12000])
        self.assertEqual(self.state()["config"]["ctx"], 5000, self.out)
        self.assertLessEqual(self.requests[-1]["max_tokens"], 5000 // 2)

    @proves("P653")
    def test_what_a_server_command_that_fails_leaves_behind_is_ended(self):
        """A script that starts the server and breaks down: each start left one more process, with its model in memory."""
        port, starts, pids = free_port(), self.base / "starts", self.base / "pids"
        starts.write_text("once\n")
        text = '{"thought": "", "tool": "write_file", "path": "out.txt", "content": "ok"}'
        server = shlex.join([sys.executable, str(HERE / "fake_model.py"), str(port), str(starts), "fails", text])
        script = f"sleep 300 >/dev/null 2>&1 & echo $! >> {pids}; [ $(wc -l < {pids}) -lt 3 ] && exit 1; exec {server}"
        self.addCleanup(lambda: [os.kill(int(pid), signal.SIGKILL) for pid in pids.read_text().split() if alive(int(pid))] if pids.exists() else None)
        code, out = self.cli(*CHECK, "--url", f"http://127.0.0.1:{port}/v1", "--hours", "0.02", "--server-cmd", shlex.join(["bash", "-c", script]))
        left = [int(pid) for pid in pids.read_text().split()]
        self.assertEqual((code, len(left)), (0, 3), out)
        self.wait_for(lambda: not any(alive(pid) for pid in left), 5, f"of {left} some are still there")



if __name__ == "__main__":
    unittest.main()
