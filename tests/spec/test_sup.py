"""The one that watches the worker, and what is left when it is killed itself."""
import json
import os
import shlex
import signal
import socket
import sys
import time
import unittest

from harness import HERE, WRITE, Case, proves


def free_port():
    with socket.socket() as probe:
        probe.bind(("127.0.0.1", 0))
        return probe.getsockname()[1]


def listens(port):
    with socket.socket() as probe:
        return probe.connect_ex(("127.0.0.1", port)) == 0


class Frozen(Case):
    @proves("P1190", "P4", "P14")
    def test_a_worker_that_froze_with_a_long_promise_does_not_hold_the_run_past_its_limit(self):
        """Before a worker asks how large the window of the server is, it promises its next sign of life within --first-token-seconds and a
        minute: four minutes with the usual settings. One that froze then was waited for all that time and 20 seconds more, however short
        --hours was."""
        self.settings(grace=2, poll=0.1)
        handler = self.model(lambda n, body: WRITE).server.RequestHandlerClass
        answer = handler.do_GET

        def slow(request):
            if request.path == "/props":                                     # the size of the window
                time.sleep(30)
            return answer(request)
        handler.do_GET = slow

        def promised():
            try:
                beat = json.loads(self.text(".untildone/heartbeat.json"))
            except (OSError, ValueError):
                return False
            return beat.get("pid") and beat.get("note") == "start" and beat.get("in") == 160
        began = time.monotonic()
        proc = self.start("run", "make out.txt say ok", "--check", "grep -q ok out.txt", "--url", self.models[-1].url, "--hours", "0.001", "--first-token-seconds", "100")
        self.wait_for(promised, 20)
        worker = self.worker_pid()
        os.kill(worker, signal.SIGSTOP)
        try:
            out = proc.communicate(timeout=240)[0].decode()
        finally:
            try:
                os.kill(worker, signal.SIGKILL)
            except OSError:
                pass
        self.assertEqual(proc.returncode, 2, out)
        self.assertLess(time.monotonic() - began, 80, out)                   # the limit, 20 s, and the 2 of this test; it was 165
        self.assertEqual([r["why"] for r in self.journal("worker_restart")], ["no sign of life (last: start)"], out)
        self.assertEqual(self.state()["status"], "incomplete")
        self.assertIn("not started again after a problem: no sign of life", out)


class Killed(Case):
    """The supervisor is killed, and with it the only one that knew of the model server it had started."""

    def killed_with_its_server(self):
        """A run with a model server of its own that works on a command, and is killed. It returns the port and the process of the server."""
        port, starts = free_port(), self.base / "starts"
        starts.write_text("once\n")                                             # so this one does nothing wrong
        text = json.dumps({"thought": "", "tool": "run", "command": "sleep 3; echo ok > out.txt"})
        self.server = shlex.join([sys.executable, str(HERE / "fake_model.py"), str(port), str(starts), "fails", text])
        self.url = f"http://127.0.0.1:{port}/v1"
        proc = self.start("run", "make out.txt say ok", "--check", "grep -q ok out.txt", "--url", self.url, "--hours", "0.05", "--server-cmd", self.server)
        self.wait_for(lambda: (self.root / ".untildone/server.json").exists() and self.worker_pid() and json.loads(self.text(".untildone/heartbeat.json")).get("child"), 40)
        server = json.loads(self.text(".untildone/server.json"))[0][0]
        self.addCleanup(lambda: listens(port) and os.kill(server, signal.SIGKILL))
        proc.kill()
        proc.wait()
        self.assertTrue(listens(port))                                          # nobody could have ended it
        return port, server

    @proves("P1191", "P645")
    def test_the_server_of_a_killed_run_is_ended_by_the_run_that_goes_on_with_it(self):
        """`untildone run` goes on, and does not take --server-cmd from the project folder. It worked with the server that was left, and left it
        again: a model of some gigabytes in memory, that no later run knew of."""
        port, server = self.killed_with_its_server()
        code, out = self.cli("run", "--hours", "0.05", limit=120)
        self.assertEqual((code, self.journal("server_start")), (0, [{"t": self.journal("server_start")[0]["t"], "event": "server_start", "again": False}]), out)
        self.wait_for(lambda: not listens(port), 5, "the model server of the killed run is still there")
        self.assertIn("--server-cmd", out)

    @proves("P1191", "P20", "P645")
    def test_the_server_of_a_killed_run_is_ended_before_the_same_command_starts_its_own(self):
        port, server = self.killed_with_its_server()
        code, out = self.cli("run", "--hours", "0.05", "--server-cmd", self.server, limit=120)
        self.assertEqual((code, len(self.journal("server_start")), len((self.base / "starts").read_text().splitlines())), (0, 2, 3), out)
        self.assertNotEqual(json.loads(self.text(".untildone/server.json"))[0][0], server)
        self.wait_for(lambda: not listens(port), 5, "a model server is still there")


if __name__ == "__main__":
    unittest.main()
