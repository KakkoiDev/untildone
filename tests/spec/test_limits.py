"""A machine that is short of something, a clock that jumps, a worker that cannot live, a mistake in the harness itself."""
import json
import os
import shutil
import signal
import subprocess
import sys
import threading
import time
import unittest

from harness import LOOK, SLOW, WRITE, Case, alive, head, proves, shell, step_of

try:
    from resource import prlimit
except ImportError:                                                          # macOS: nobody can change the limits of another process
    prlimit = None

DAYS = 10 * 24 * 3600


class Memory(Case):
    """In a machine with 200 MB, as the program is told: nothing here needs more than 200 MB."""
    HOLD = "import sys, time; x = b'x' * int(sys.argv[1]); open(sys.argv[2], 'w').close(); time.sleep(int(sys.argv[3]))"

    def setUp(self):
        super().setUp()
        self.put("hold.py", self.HOLD)
        self.settings(memory=200_000_000)

    @proves("P72")
    def test_a_command_that_takes_more_than_half_of_the_memory_is_stopped(self):
        self.asks_first()
        self.assertEqual(self.run_task(lambda n, body: shell(f"echo $$ > pid; {sys.executable} hold.py 130000000 b.txt 90") if n < 1 else WRITE), 0, self.out)
        told = self.requests[1]["messages"][-1]["content"]
        self.assertIn("exit 125", told)
        self.assertIn("it used more than half of the memory", told)
        self.assertFalse(alive(self.text("pid").strip()))
        self.assertEqual(self.journal("worker_restart"), [])

    @proves("P72")
    def test_all_programs_of_a_command_count_together(self):
        self.asks_first()
        each = f"{sys.executable} hold.py 45000000"
        self.assertEqual(self.run_task(lambda n, body: shell(f"{each} 1.txt 90 & {each} 2.txt 90 & {each} 3.txt 90 & wait") if n < 1 else WRITE), 0, self.out)
        self.assertIn("it used more than half of the memory", self.requests[1]["messages"][-1]["content"])

    @proves("P72")
    def test_less_than_half_is_nobodys_business(self):
        self.asks_first()
        self.assertEqual(self.run_task(lambda n, body: shell(f"{sys.executable} hold.py 45000000 b.txt 2 && echo ok > out.txt")), 0, self.out)
        self.assertEqual(len(self.requests), 1)

    @unittest.skipUnless(sys.platform == "linux", "only Linux tells what programs share")
    @proves("P72")
    def test_memory_that_programs_share_counts_once(self):
        """A pool of workers has the data of its parent, without a copy of its own. Counted for each of them, a right program was stopped."""
        self.asks_first()
        self.put("pool.py", "import os, time\ndata = b'x' * 45_000_000\nfor n in range(5):\n    if os.fork() == 0:\n        time.sleep(2)\n        os._exit(0)\n"
                            "for n in range(5):\n    os.wait()\nopen('out.txt', 'w').write('ok\\n')\n")
        self.assertEqual(self.run_task(lambda n, body: shell(f"{sys.executable} pool.py")), 0, self.out)
        self.assertEqual(len(self.requests), 1, self.out)


@unittest.skipUnless(prlimit, "only Linux can take the room from a program that runs; elsewhere TestAMachineWithoutRoomIsWaitedFor in internal/proc")
class NoRoom(Case):
    """The limit of processes of a user stands for a full machine. It does not hold for root, so root becomes somebody else."""

    def start(self, *args, **options):
        if os.geteuid() == 0:
            program = self.base / "untildone"
            shutil.copy(self.bin[0], program)
            program.chmod(0o755)
            for path in (self.base, *self.base.rglob("*")):
                os.chown(path, 54321, 54321)
            self.bin, options = [str(program)], {**self.somebody, **options}
        return super().start(*args, **options)

    somebody = {"user": 54321, "group": 54321, "extra_groups": []} if os.geteuid() == 0 else {}
    FULL = """if True:
        import resource, sys, time
        pid, seconds, what, limit = int(sys.argv[1]), float(sys.argv[2]), getattr(resource, sys.argv[3]), int(sys.argv[4])
        before = resource.prlimit(pid, what)
        resource.prlimit(pid, what, (limit, before[1]))
        print("full", flush=True)
        time.sleep(seconds)
        resource.prlimit(pid, what, before)"""

    def full(self, pid, seconds, what="RLIMIT_NPROC", limit=1):
        """From now on, no new process for this one for some time. Only the same user may do that, so it is a program of its own."""
        helper = subprocess.Popen([sys.executable, "-c", self.FULL, str(pid), str(seconds), what, str(limit)], stdout=subprocess.PIPE, cwd="/", **self.somebody)
        self.assertEqual(helper.stdout.readline(), b"full\n")
        self.addCleanup(helper.stdout.close)
        self.addCleanup(helper.wait)
        return helper

    @proves("P73")
    def test_a_new_worker_waits_for_room(self):
        self.model(lambda n, body: ("hang",) if n < 1 else WRITE)
        proc = self.start("run", "make out.txt say ok", "--check", "grep -q ok out.txt", *self.options("--hours", "0.1", "--first-token-seconds", "60"))
        self.wait_for(lambda: self.requests and self.worker_pid())
        self.full(proc.pid, 9)
        os.kill(self.worker_pid(), signal.SIGKILL)
        self.assertEqual(self.ended(proc, 60), 0)
        waits = [r["wait_s"] for r in self.journal("no_room")]
        self.assertGreaterEqual(len(waits), 2)
        self.assertEqual(waits, [1, 2, 4, 8][:len(waits)])
        self.assertIn(b"the machine cannot start another program now", proc.stdout.read())

    @proves("P73")
    def test_a_new_worker_waits_while_no_file_can_be_opened(self):
        """The run ended with 3, because the log of the worker could not be opened, nor /dev/null."""
        self.model(lambda n, body: ("hang",) if n < 1 else WRITE)
        proc = self.start("run", "make out.txt say ok", "--check", "grep -q ok out.txt", *self.options("--hours", "0.1", "--first-token-seconds", "60"))
        self.wait_for(lambda: self.requests and self.worker_pid())
        self.full(proc.pid, 6, "RLIMIT_NOFILE", 3)
        os.kill(self.worker_pid(), signal.SIGKILL)
        self.assertEqual(self.ended(proc, 60), 0)
        self.assertIn(b"the machine cannot start another program now", proc.stdout.read())

    def a_command_without_room(self, seconds):
        self.asks_first()
        began = []

        def script(n, body):
            if n < 1:
                self.full(self.worker_pid(), seconds)
                began.append(time.monotonic())
                return shell("echo ok > out.txt")
            return WRITE
        self.assertEqual(self.run_task(script, "--hours", "0.2", limit=300), 0, self.out)
        self.assertGreater(time.monotonic() - began[0], min(seconds, 90))    # it did wait
        self.assertEqual(self.journal("worker_restart"), [])

    @proves("P73")
    def test_a_command_waits_for_room(self):
        self.a_command_without_room(4)
        self.assertEqual(len(self.requests), 1)                              # the model knows nothing of it

    @proves("P73")
    @unittest.skipUnless(SLOW, "takes 91 seconds and cannot be shorter; with --slow")
    def test_a_command_tries_eight_times(self):
        self.a_command_without_room(100)
        self.assertIn("exit 126", self.requests[1]["messages"][-1]["content"])


class NoLife(Case):
    """A worker that is killed as soon as it shows itself. Between the crashes the promise is 1, 2, 4 ... 128, 256, 300 s."""

    def run_killed(self, *args, limit):
        stop, killed = threading.Event(), set()

        def killer():
            while not stop.wait(0.02):
                pid = self.worker_pid()
                if pid and pid not in killed:
                    killed.add(pid)
                    try:
                        os.kill(pid, signal.SIGKILL)
                    except OSError:
                        pass
        threading.Thread(target=killer, daemon=True).start()
        try:
            return self.cli("run", "--url", "http://127.0.0.1:9/v1", "--hours", "1", *args, limit=limit)
        finally:
            stop.set()

    @proves("P74")
    def test_nine_crashes_before_there_is_a_step(self):
        self.in_minutes_or_with(max_wait=0.05)
        code, out = self.run_killed("make something", limit=600)
        self.assertEqual((code, len(self.journal("worker_restart")), len(self.journal("gave_up"))), (3, 9, 1), out)
        self.assertIn("giving up: it crashes at once, before it can do anything", out)

    @proves("P74")
    def test_seventeen_crashes_without_progress(self):
        self.settings(max_wait=0.05)                                         # else it takes 43 minutes
        self.steps("write out.txt | grep -q ok out.txt")
        code, out = self.run_killed("TASK.md", limit=300)
        self.assertEqual((code, len(self.journal("worker_restart")), len(self.journal("gave_up"))), (3, 17, 1), out)
        # nothing is lost: when the reason is gone, the same command goes on
        self.model(lambda n, body: WRITE)
        self.assertEqual(self.cli("run", "TASK.md", *self.options())[0], 0, self.out)

    @proves("P4")
    def test_the_time_limit_when_no_worker_lives_long_enough_to_see_it(self):
        self.settings(max_crashes=100)                                       # else the crashes may be too many before
        code, out = self.run_killed("make something", "--check", "false", "--hours", "0.0015", limit=120)
        self.assertEqual((code, self.state()["status"], self.journal("end")[0]["why"]), (2, "incomplete", "out of time while the worker kept crashing"), out)

    @proves("P74", "P13")
    def test_crashes_with_progress_between_them_are_no_reason_to_stop(self):
        self.asks_first()
        self.settings(max_wait=0.05, poll=0.1)

        def script(n, body):
            if n % 2:
                os.kill(self.worker_pid(), signal.SIGKILL)
            return shell(f"echo {n} > b.txt") if n < 44 else WRITE
        self.assertEqual(self.run_task(script, "--effort", "0", "--hours", "0.2"), 0, self.out)
        self.assertGreater(len(self.journal("worker_restart")), 17)


class NoDisk(Case):
    def test_half_of_a_task_file_is_none(self):
        """No room for the whole draft: the TASK.md of before stays, and without one there is none. Half of it is a task with fewer steps."""
        import resource
        for before in ("# Mine\n\n- [ ] one\n  check: `true`\n", None):
            with self.subTest(before):
                self.put("TASK.md", before) if before else (self.root / "TASK.md").unlink()
                code, out = self.cli("draft", "--force", preexec_fn=lambda: resource.setrlimit(resource.RLIMIT_FSIZE, (200, resource.RLIM_INFINITY)))
                self.assertEqual((code, "File too large" in out), (3, True), out)
                self.assertEqual(self.text("TASK.md") if (self.root / "TASK.md").exists() else None, before)


class Mistakes(Case):
    @proves("P75")
    def test_an_error_inside_the_harness_costs_one_attempt(self):
        """The copy of the best version cannot be made: a file is in the place of its folder."""
        self.put("test_x.py", "t = open('out.txt').read()\nassert 'one' in t\nassert 'two' in t\n")

        def script(n, body):
            return {**WRITE, "content": "one two\n"} if "EARLIER ATTEMPTS" in head(body) else shell("rm -rf .untildone/snapshot; echo x > .untildone/snapshot; echo one > out.txt")
        self.assertEqual(self.run_task(script, check="python3 test_x.py", task="make the file right"), 0, self.out)
        self.assertEqual([r["step"] for r in self.journal("harness_error")], [1])
        self.assertEqual([r["why"] for r in self.journal("attempt_over")], ["an internal error"])
        self.assertEqual((self.journal("worker_restart"), self.state()["steps"][0]["attempts"]), ([], 2))

    @proves("P75", "P13")
    def test_a_file_in_the_place_of_our_folders_stops_nothing(self):
        """The worker crashed at the beginning of every later step, and the run gave them all up."""
        for name in ("snapshot", "set-aside"):
            with self.subTest(name):
                self.again()
                self.steps("write 1.txt | test -s 1.txt\nwrite 2.txt | test -s 2.txt")
                self.assertEqual(self.run_task(lambda n, body: shell(f"rm -rf .untildone/{name}; echo x > .untildone/{name}; echo 1 > 1.txt") if step_of(body) == 1 else {**WRITE, "path": "2.txt"},
                                               task="TASK.md"), 0, self.out)
                self.assertEqual(self.journal("worker_restart"), [])
                (self.root / "1.txt").unlink()
                (self.root / "2.txt").unlink()


class Clock(Case):
    """The clock on the wall is set while it works: ten days forward or back."""

    def setUp(self):
        super().setUp()
        self.clock = self.base / "clock"
        self.settings(grace=1, poll=0.2, clock=str(self.clock))

    @proves("P81")
    def test_a_clock_that_is_set_does_not_disturb_the_work(self):
        self.asks_first()
        for jump in (DAYS, -DAYS):
            with self.subTest(jump):
                self.again()
                self.clock.write_text("0")

                def script(n, body):
                    if n == 2:
                        self.clock.write_text(str(jump))
                    time.sleep(0.7)
                    return shell(f"sleep 0.5; echo {n} > b.txt") if n < 5 else WRITE
                self.assertEqual(self.run_task(script, "--hours", "0.1"), 0, self.out)
                self.assertEqual((len(self.requests), self.journal("worker_restart")), (6, []))
                self.assertGreater(abs(self.journal("end")[0]["t"] - self.journal("worker_start")[0]["t"]), DAYS / 2)      # it was set indeed

    @proves("P81", "P4")
    def test_the_time_limit_is_the_time_that_passes(self):
        self.asks_first()
        self.clock.write_text("0")

        def script(n, body):
            if n == 2:
                self.clock.write_text(str(-DAYS))
            time.sleep(0.3)
            return shell(f"echo {n} > b.txt")
        self.assertEqual(self.run_task(script, "--effort", "0", "--hours", "0.003", limit=60), 2, self.out)

    @proves("P81")
    def test_a_clock_that_is_set_does_not_change_why_the_run_says_it_ended(self):
        """The report compared the clock at the end with the clock at the limit. Set forward, the tries of --attempts became the time of
        --hours; set back, the other way round."""
        self.asks_first()
        for jump, extra, said in ((DAYS, ("--hours", "0.1", "--attempts", "1"), "all the tries that you allowed (--attempts 1) were used"),
                                  (-DAYS, ("--hours", "0.002", "--effort", "0"), "the time you allowed (--hours) ran out")):
            with self.subTest(jump):
                self.again()
                self.clock.write_text("0")

                def script(n, body):
                    if n == 1:
                        self.clock.write_text(str(jump))
                    time.sleep(0.3)
                    return shell(f"echo {n} > b.txt")
                self.assertEqual(self.run_task(script, *extra, limit=60), 2, self.out)
                self.assertIn(said, self.out)
                self.cli("status")
                self.assertIn(said, (self.root / ".untildone/report.txt").read_text())

    @proves("P81", "P14")
    def test_a_clock_that_is_set_back_does_not_hide_a_frozen_worker(self):
        self.asks_first()
        self.clock.write_text("0")
        self.model(lambda n, body: time.sleep(0.3) or (LOOK if n < 2 else ("hang",) if n < 3 else WRITE))
        proc = self.start("run", "make out.txt say ok", "--check", "grep -q ok out.txt", *self.options("--hours", "0.1"))
        self.wait_for(lambda: len(self.requests) == 3)
        self.clock.write_text(str(-DAYS))
        os.kill(self.worker_pid(), signal.SIGSTOP)
        self.assertEqual(self.ended(proc, 80), 0)
        self.assertIn("no sign of life", self.journal("worker_restart")[0]["why"])

class LongJournal(Case):
    def test_status_and_the_last_lines_of_a_long_journal_take_little_memory(self):
        self.assertEqual(self.run_task(lambda n, body: WRITE), 0, self.out)
        row = json.dumps({"t": 1.0, "event": "turn", "step": 1, "tool": "run", "call": "python3 -m pytest -q", "ok": False, "changed": True}) + "\n"
        with open(self.root / ".untildone/journal.jsonl", "a") as out:
            out.write(row * (40_000_000 // len(row)))
        for args in (["status"], ["log", "--last", "3"]):
            with self.subTest(args):
                proc = self.start(*args, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
                _, status, used = os.wait4(proc.pid, 0)
                proc.returncode = os.waitstatus_to_exitcode(status)
                megabytes = used.ru_maxrss // (1024 * 1024 if sys.platform == "darwin" else 1024)
                self.assertEqual((proc.returncode, megabytes < 150), (0, True), f"{megabytes} MB")


if __name__ == "__main__":
    unittest.main()
