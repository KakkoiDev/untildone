"""The one that watches the worker, and what is left when it is killed itself."""
import json
import os
import signal
import time
import unittest

from harness import WRITE, Case, proves


class Frozen(Case):
    @proves("P1190", "P4", "P14")
    def test_a_worker_that_froze_with_a_long_promise_does_not_hold_the_run_past_its_limit(self):
        """While it waits for a server that fails, a worker promises its next sign of life within 40 seconds, and before it asks whether the
        server works at all, within four minutes. One that froze then was waited for all that time and 20 seconds more, however short --hours was."""
        self.settings(grace=2, poll=0.1)
        self.model(lambda n, body: ("http", 500))

        def waits():
            try:
                beat = json.loads(self.text(".untildone/heartbeat.json"))
            except (OSError, ValueError):
                return False
            return beat.get("note") == "wait" and beat.get("in") == 40 and beat.get("pid")
        began = time.monotonic()
        proc = self.start("run", "make out.txt say ok", "--check", "grep -q ok out.txt", "--url", self.models[-1].url, "--hours", "0.0015")
        self.wait_for(waits, 5)
        worker = self.worker_pid()
        os.kill(worker, signal.SIGSTOP)
        try:
            out = proc.communicate(timeout=120)[0].decode()
        finally:
            try:
                os.kill(worker, signal.SIGKILL)
            except OSError:
                pass
        self.assertEqual(proc.returncode, 2, out)
        self.assertLess(time.monotonic() - began, 25, out)                   # 5.4 s, and 2 for the worker to show itself; it was 43
        self.assertEqual([r["why"] for r in self.journal("worker_restart")], ["no sign of life (last: wait)"], out)
        self.assertEqual(self.state()["status"], "incomplete")


if __name__ == "__main__":
    unittest.main()
