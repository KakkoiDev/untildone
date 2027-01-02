"""A night with the line: several projects, and what happens to them meanwhile. In the morning none is forgotten, done twice or stuck,
and the line says the truth of each."""
import json
import os
import shutil
import signal
import threading
import time
import unittest

from harness import WRITE, Case, alive, head, proves, shell, step_of

OK, GOOD = "grep -q ok out.txt", "grep -q good out.txt"


class Night(Case):
    def project(self, name, check=OK):
        """A project in the line. The model tells it by the goal."""
        self.put(f"{name}/TASK.md", f"# Project {name}\n## Steps\n- write out.txt for {name}.\n" + (f"  check: `{check}`\n" if check else ""))
        self.assertEqual(self.cli("queue", "add", f"{name}/TASK.md")[0], 0, self.out)

    def model_by_project(self, act=lambda name, turn: WRITE):
        """A model that does what `act` says for a project; `self.asked` has the project of each request."""
        self.asked = []

        def script(n, body):
            name = head(body).split("write out.txt for ")[1].split(".")[0]
            self.asked.append(name)
            return act(name, self.asked.count(name))
        self.model(script)

    def order(self):
        """The projects as the model got them, without the turns of one run."""
        return [name for name, before in zip(self.asked, [None, *self.asked]) if name != before]

    def rows(self):
        return json.loads((self.base / "line/queue.json").read_text())

    def shown(self):
        return [(row["id"], row["status"]) for row in json.loads(self.cli("queue", "--json")[1])]

    @proves("P58", "P59", "P130", "P131")
    def test_a_whole_night(self):
        go = threading.Event()

        def act(name, turn):
            if name == "good" and turn == 1:
                go.wait(60)
            if name == "slow" and turn == 1:
                time.sleep(6.5)                                                                       # more than its share of the time
            return WRITE
        self.model_by_project(act)
        for name, check in ("good", OK), ("wrong", GOOD), ("unproven", ""), ("slow", OK), ("unwanted", OK):
            self.project(name, check)
        runner = self.start("queue", "run", "--slice", "0.0015", "--url", self.models[-1].url, "--quiet", "--effort", "2", "--rework", "0", "--first-token-seconds", "30")
        self.wait_for(lambda: self.asked)
        self.project("late")
        self.assertEqual(self.cli("queue", "remove", "5")[0], 0, self.out)
        self.assertEqual(self.cli("queue", "move", "6", "first")[0], 0, self.out)
        self.assertEqual(self.shown(), [(1, "running"), (6, "waiting"), (2, "waiting"), (3, "waiting"), (4, "waiting")])
        go.set()
        self.assertEqual(self.ended(runner, 90), 1, self.out)                 # one of them failed: P712
        rows = {row["id"]: row for row in self.rows()}
        self.assertEqual({k: row["status"] for k, row in rows.items()}, {k: "finished" for k in (1, 2, 3, 4, 6)})
        self.assertEqual([rows[k]["result"] for k in (1, 4, 6)], ["done, every check passed"] * 3)
        self.assertEqual(rows[2]["result"], "finished, some checks do not pass")
        self.assertEqual(rows[3]["result"], "finished, some steps were not tested")
        self.assertGreaterEqual(rows[4]["rounds"], 1)
        self.assertNotIn("unwanted", self.asked)
        self.assertEqual(self.order()[:2], ["good", "late"])
        once = [name for k, name in ((1, "good"), (2, "wrong"), (3, "unproven"), (6, "late")) if not rows[k]["rounds"]]   # a busy machine: back in line
        self.assertEqual([self.order().count(name) for name in once], [1] * len(once), self.asked)
        listed = self.cli("queue")[1]
        self.assertIn("5/5 tasks finished", listed)
        for mark in "[x] 1.", "[~] 2.", "[x] 3.", "[x] 4.", "[x] 6.":
            self.assertIn(mark, listed)
        before, asked = self.rows(), len(self.asked)                                                # the next evening
        self.cli("queue", "run", *self.options("--quiet"))
        self.assertEqual((self.rows(), len(self.asked)), (before, asked), self.out)

    @proves("P1141", "P58")
    def test_a_task_whose_share_is_over_is_not_told_that_the_person_allowed_too_little(self):
        def act(name, turn):
            if turn == 1:
                time.sleep(6.5)                                                                       # more than its share of the time
            return WRITE
        self.model_by_project(act)
        self.project("slow", OK)
        code, out = self.cli("queue", "run", "--slice", "0.0015", "--url", self.models[-1].url, "--effort", "2", "--rework", "0", "--first-token-seconds", "30")
        self.assertEqual(code, 0, out)                                                                # it went on, and is done
        self.assertRegex(out, r"its share of the time in the queue ran out before .*the queue goes on with it")
        self.assertNotIn("you allowed (--hours)", out)

    @proves("P59", "P500", "P640", "P712")
    def test_a_night_with_a_killed_runner_and_a_server_that_comes_back(self):
        """Six tasks of six ends. The runner is killed during the third, the model server is gone during the fourth."""
        killed, out = [], threading.Event()

        def act(name, turn):
            if name == "killed" and not killed or name == "outage" and not out.is_set():
                return ("hang",)
            return WRITE
        self.model_by_project(act)
        for name, check in ("good", OK), ("wrong", GOOD), ("killed", OK), ("outage", OK), ("deleted", OK), ("untested", ""):
            self.project(name, check)
        shutil.rmtree(self.root / "deleted")
        port = self.models[-1].server.server_address[1]
        script = self.models[-1].script
        options = self.options("--quiet", "--effort", "2", "--rework", "0", "--hours", "0.05", "--slice", "0.05")
        runner = self.start("queue", "run", *options, start_new_session=True)
        self.wait_for(lambda: "killed" in self.asked, 60)
        os.killpg(runner.pid, signal.SIGKILL)
        runner.wait()
        killed.append(True)
        runner = self.start("queue", "run", *options)
        self.wait_for(lambda: "outage" in self.asked, 60)
        self.models[-1].close()
        time.sleep(6)                                                          # longer than a reply is waited for
        out.set()
        self.model(script, port=port)
        self.assertEqual(self.ended(runner, 120), 1, self.out)
        self.assertEqual([(row["status"], row["result"], row["errors"], row["rounds"]) for row in self.rows()],
                         [("finished", "done, every check passed", 0, 0), ("finished", "finished, some checks do not pass", 0, 0),
                          ("finished", "done, every check passed", 0, 0), ("finished", "done, every check passed", 0, 0),
                          ("failed", "could not run (exit 3): its folder is not there any more", 3, 3),
                          ("finished", "finished, some steps were not tested", 0, 0)])
        self.assertEqual([name for name in self.order() if name == "good"], ["good"], self.asked)
        self.assertEqual(self.there("deleted"), [False])

    @proves("P59")
    def test_two_runners_that_start_at_once_do_each_task_once(self):
        go = threading.Event()

        def act(name, turn):
            go.wait(60)
            return WRITE
        self.model_by_project(act)
        self.project("one")
        self.project("two")
        options = self.options("--quiet", "--first-token-seconds", "60", "--hours", "0.1")
        runners = [self.start("queue", "run", *options) for _ in range(2)]
        self.wait_for(lambda: any(r.poll() is not None for r in runners))
        go.set()
        self.assertEqual(sorted(self.ended(r, 60) for r in runners), [0, 3])
        self.assertEqual(self.asked, ["one", "two"])

    @proves("P500", "P59")
    def test_after_the_machine_went_off_nothing_is_running_and_nothing_is_done_twice(self):
        again = []
        self.model_by_project(lambda name, turn: WRITE if name == "one" or again else ("hang",))
        for name in "one", "two", "three":
            self.project(name)
        options = self.options("--quiet", "--first-token-seconds", "60", "--hours", "0.1")
        runner = self.start("queue", "run", *options, start_new_session=True)
        self.wait_for(lambda: "two" in self.asked)
        os.killpg(runner.pid, signal.SIGKILL)                                                       # the queue, its run and the worker
        runner.wait()
        again.append(True)
        before = (self.base / "line/queue.json").read_text()
        self.wait_for(lambda: self.shown() == [(1, "finished"), (2, "waiting"), (3, "waiting")], why=f"the line says {self.shown()}")
        self.assertIn("stopped before its end", self.cli("queue")[1])
        self.assertEqual((self.base / "line/queue.json").read_text(), before)                       # looking changes nothing
        self.assertEqual(self.cli("queue", "run", *options)[0], 0, self.out)
        self.assertEqual(self.order(), ["one", "two", "three"], self.asked)                          # two goes on, one is not done again
        self.assertEqual([(row["status"], row["errors"], row["rounds"]) for row in self.rows()], [("finished", 0, 0)] * 3)

    @proves("P59", "P60")
    def test_a_run_that_is_killed_but_gets_further_each_time_is_not_given_up(self):
        """A machine that runs out of memory now and then: three kills in a long night, each after more work was done, were three times "could not run"."""
        names, hung = ["a", "b", "c", "d", "e"], []
        self.put("p/TASK.md", "# Project many\n## Steps\n" + "".join(f"- write {n}.txt\n  check: `grep -q ok {n}.txt`\n" for n in names))

        def act(n, body):
            left = [name for name in names if not (self.root / f"p/{name}.txt").exists()]
            if len(names) - len(left) > len(hung) and len(hung) < 3:
                hung.append(left[0])
                return ("hang",)
            return {"thought": "", "tool": "write_file", "path": f"{left[0]}.txt", "content": "ok\n"}
        self.model(act)
        self.assertEqual(self.cli("queue", "add", "p/TASK.md")[0], 0, self.out)
        runner = self.start("queue", "run", *self.options("--quiet", "--first-token-seconds", "60", "--hours", "0.1"))
        for kills in 1, 2, 3:
            self.wait_for(lambda: len(hung) >= kills, 30)
            os.kill(int((self.root / "p/.untildone/lock").read_text()), signal.SIGKILL)
        self.assertEqual(self.ended(runner, 60), 0, self.out)
        row, = self.rows()
        self.assertEqual((row["status"], row["result"], row["errors"], row["rounds"]), ("finished", "done, every check passed", 0, 3))
        self.assertEqual(self.there(*(f"p/{name}.txt" for name in names)), [True] * 5)

    @proves("P60")
    def test_a_run_that_is_killed_at_the_same_place_each_time_is_given_up(self):
        """The line must not go round for ever with it, and it says what happened."""
        self.model(lambda n, body: ("hang",))
        self.project("one")
        runner = self.start("queue", "run", *self.options("--quiet", "--first-token-seconds", "60", "--hours", "0.1"))
        for kills in 1, 2, 3:
            self.wait_for(lambda: len(self.requests) >= kills, 30)
            os.kill(int((self.root / "one/.untildone/lock").read_text()), signal.SIGKILL)
        self.assertEqual(self.ended(runner, 60), 1, self.out)
        row, = self.rows()
        self.assertEqual((row["status"], row["errors"]), ("failed", 3), row)
        self.assertIn("killed", row["result"])

    @proves("P59", "P500")
    def test_a_task_that_gets_further_after_each_kill_is_not_given_up(self):
        """Its run is killed four times in a night, each time after one more step: that is no task that could not run."""
        here, going, on = [], threading.Event(), [1]

        def act(n, body):
            step = step_of(body)
            if step > on[0]:
                here.append(step)
                going.wait(60)
            return {"thought": "", "tool": "write_file", "path": f"part{step}.txt", "content": "ok\n"}
        self.addCleanup(going.set)
        self.model(act)
        self.put("long/TASK.md", "# A long task\n## Steps\n" + "".join(f"- write part{k}.txt with ok.\n  check: `grep -q ok part{k}.txt`\n" for k in range(1, 7)))
        self.assertEqual(self.cli("queue", "add", "long/TASK.md")[0], 0, self.out)
        runner = self.start("queue", "run", *self.options("--quiet", "--first-token-seconds", "60", "--turn-seconds", "90", "--idle-seconds", "60", "--hours", "0.1"))
        for kill in range(1, 5):
            self.wait_for(lambda: kill + 1 in here, 12, f"step {kill + 1} did not begin")
            on[0] = kill + 1
            os.kill(int((self.root / "long/.untildone/lock").read_text()), signal.SIGKILL)
            if kill == 4:
                on[0] = 9
        self.assertEqual(self.ended(runner, 60), 0, self.out)
        self.assertEqual([(row["status"], row["result"]) for row in self.rows()], [("finished", "done, every check passed")])

    @proves("P712")
    def test_a_later_task_in_the_same_folder_does_not_repair_a_failed_one(self):
        self.model(lambda n, body: WRITE)                                                           # out.txt says ok, and never good
        for goal, check in ("first", GOOD), ("second", OK):
            self.cli("queue", "add", goal, "--check", check, "--dir", "a")
        code = self.cli("queue", "run", *self.options("--quiet", "--effort", "2", "--rework", "0"))[0]
        self.assertEqual([row["result"] for row in self.rows()], ["finished, some checks do not pass", "done, every check passed"])
        self.assertEqual(code, 1, self.out)

    def kill_the_runner_of_a_task_at_work(self):
        """The run goes on by itself. Gives its process id."""
        go = threading.Event()
        self.addCleanup(go.set)

        def act(name, turn):
            go.wait(60)
            return WRITE
        self.model_by_project(act)
        self.project("one")
        options = self.options("--quiet", "--first-token-seconds", "60", "--turn-seconds", "90", "--idle-seconds", "60", "--hours", "0.1")
        runner = self.start("queue", "run", *options)
        self.wait_for(lambda: self.asked)
        pid = int((self.root / "one/.untildone/lock").read_text())
        self.addCleanup(lambda: alive(pid) and os.kill(pid, signal.SIGKILL))
        runner.kill()
        runner.wait()
        return pid, options

    @proves("P59")
    def test_queue_stop_ends_a_run_that_a_second_runner_waits_for(self):
        pid, options = self.kill_the_runner_of_a_task_at_work()
        second = self.start("queue", "run", *options, stdout=(self.base / "second").open("w"))
        self.wait_for(lambda: "waiting for it" in (self.base / "second").read_text())
        self.assertEqual(self.cli("queue", "stop")[0], 0, self.out)
        self.assertEqual(self.ended(second, 30), 130)
        self.assertFalse(alive(pid), self.out)
        self.assertEqual([row["status"] for row in self.rows()], ["waiting"])

    @proves("P501")
    def test_remove_says_that_the_run_of_a_killed_runner_still_works(self):
        pid, _ = self.kill_the_runner_of_a_task_at_work()
        self.assertEqual(self.cli("queue", "remove", "1")[0], 0, self.out)
        self.assertNotIn("as it was", self.out)
        self.assertIn(f"kill -INT {pid}", self.out)
        os.kill(pid, signal.SIGTERM)                                                                # what is said there ends it
        self.wait_for(lambda: not alive(pid))

    @proves("P640")
    def test_a_project_that_disappears_is_not_done_in_an_empty_folder(self):
        self.model_by_project()
        self.project("stays")
        (self.root / "proj").mkdir()
        self.put("proj/mine.txt", "work of a month\n")
        self.assertEqual(self.cli("queue", "add", "write out.txt for goal.", "--check", OK, "--dir", "proj")[0], 0, self.out)
        self.assertEqual(self.cli("queue", "add", "write out.txt for new.", "--check", OK, "--dir", "new")[0], 0, self.out)
        self.assertIn("made the folder", self.out)                                                  # a folder for a new project is made at once
        shutil.rmtree(self.root / "proj")                                                           # the person moves it away
        self.assertEqual(self.cli("queue", "run", *self.options("--quiet"))[0], 1, self.out)
        self.assertEqual([(row["status"], row["result"]) for row in self.rows()],
                         [("finished", "done, every check passed"), ("failed", "could not run (exit 3): its folder is not there any more"), ("finished", "done, every check passed")])
        self.assertEqual((self.order(), self.there("proj", "new")), (["stays", "new"], [False, True]))

    @proves("P500", "P58")
    def test_an_urgent_task_beside_a_killed_one_is_shown_where_it_will_run(self):
        again = []
        self.model_by_project(lambda name, turn: WRITE if again else ("hang",))
        self.project("one")
        options = self.options("--quiet", "--first-token-seconds", "60", "--hours", "0.1")
        runner = self.start("queue", "run", *options, start_new_session=True)
        self.wait_for(lambda: self.asked)
        os.killpg(runner.pid, signal.SIGKILL)
        runner.wait()
        again.append(True)
        self.put("urgent/TASK.md", f"# Project urgent\n## Steps\n- write out.txt for urgent.\n  check: `{OK}`\n")
        self.assertEqual(self.cli("queue", "add", "urgent/TASK.md", "--first")[0], 0, self.out)
        self.wait_for(lambda: self.shown() == [(2, "waiting"), (1, "waiting")], why="the line says another order than the one it runs in")
        del self.asked[:]
        self.assertEqual(self.cli("queue", "run", *options)[0], 0, self.out)
        self.assertEqual(self.order(), ["urgent", "one"])

    @proves("P737")
    def test_a_project_that_is_deleted_while_it_runs_is_not_done(self):
        def act(name, turn):
            for _ in range(50):                                                # the person deletes it while the model writes
                if name == "goes" and (self.root / "proj").exists():           # and again, when a sign of life was written on the way
                    shutil.rmtree(self.root / "proj", ignore_errors=True)
            return WRITE
        self.model_by_project(act)
        self.put("proj/mine.txt", "work of a month\n")
        self.assertEqual(self.cli("queue", "add", "write out.txt for goes.", "--check", OK, "--dir", "proj")[0], 0, self.out)
        self.project("stays")
        self.assertEqual(self.cli("queue", "run", *self.options("--quiet"))[0], 1, self.out)
        self.assertEqual([(row["status"], row["result"]) for row in self.rows()],
                         [("failed", "could not run (exit 3): its folder is not there any more"), ("finished", "done, every check passed")], self.out)
        self.assertEqual(self.there("proj"), [False], "the folder was made again")

    @proves("P737")
    def test_a_run_whose_folder_is_moved_away_says_so(self):
        def act(n, body):
            if n == 0:
                (self.root / "proj").rename(self.root / "moved")
            return WRITE
        self.model(act)
        self.put("proj/mine.txt", "work of a month\n")
        code, out = self.cli("run", "make out.txt say ok", "--check", OK, "--dir", "proj", *self.options())[:2]
        self.assertEqual(code, 3, self.out)
        self.assertIn("is not there any more", self.out)
        self.assertEqual(self.there("proj", "moved/out.txt"), [False, False], self.out)

    @proves("P738")
    def test_what_was_set_aside_outlasts_a_command_that_cleans(self):
        def act(n, body):
            if n == 0:
                return {"thought": "", "tool": "delete", "path": "a.txt"}
            if n == 1:
                time.sleep(2.5)                                                # a real model takes that long for a reply
                return shell("git init -q . && git clean -fdxq")
            return WRITE
        self.model(act)
        self.put("a.txt", "mine\n")
        code = self.cli("run", "delete a.txt, then make out.txt say ok", "--check", f"test ! -e a.txt && {OK}", *self.options())[0]
        self.assertEqual(code, 0, self.out)
        kept = [path.read_text() for path in (self.root / ".untildone/set-aside").rglob("a.txt")]
        self.assertIn("mine\n", kept, self.out)

    @proves("P59")
    def test_a_killed_run_leaves_no_file_of_ours_in_the_project(self):
        self.put(".untildone-123456789", "half a fi")                          # a kill while a file was put back
        self.put("src/.untildone-42", "half")
        self.put(".untildone-notes", "mine\n")
        self.assertEqual(self.run_task(lambda n, body: WRITE), 0, self.out)
        self.assertEqual(self.there(".untildone-123456789", "src/.untildone-42", ".untildone-notes"), [False, False, True])

    @proves("P59")
    def test_a_stopped_line_lets_a_check_take_away_what_it_made(self):
        """The script of a case that the model thought up removes its copy of the project at its end. Each stop in the middle left one in /tmp."""
        left = self.base / "left"
        left.mkdir()
        self.env["LEFT"] = str(left)
        self.put("one/check.sh", 'folder=$(mktemp -d "$LEFT/copy.XXXX"); trap \'rm -rf "$folder"\' EXIT\ntest -e out.txt || exit 1\nsleep 60\n')
        self.model_by_project()
        self.project("one", "bash check.sh")
        runner = self.start("queue", "run", *self.options("--quiet", "--hours", "0.1"))
        self.wait_for(lambda: self.there("one/out.txt") == [True] and list(left.iterdir()), 30)
        self.assertEqual(self.cli("queue", "stop")[0], 0, self.out)
        self.assertEqual(self.ended(runner, 30), 130)
        self.assertEqual(list(left.iterdir()), [])

    @proves("P93")
    def test_a_run_that_is_killed_now_and_then_but_works_in_between_is_not_given_up(self):
        killed = []
        self.model_by_project(lambda name, turn: WRITE if len(killed) == 4 else shell(f"echo {turn} >> notes.txt"))
        self.project("long")
        runner = self.start("queue", "run", *self.options("--quiet", "--effort", "40", "--hours", "0.1"))
        for _ in range(4):
            turns = len(self.asked) + 3                                        # it works before each kill
            self.wait_for(lambda: len(self.asked) >= turns or runner.poll() is not None, 40)
            self.assertIsNone(runner.poll(), f"the line ended after {len(killed)} kills: {self.rows()}")
            pid = int((self.root / "long/.untildone/lock").read_text())
            killed.append(pid)
            os.kill(pid, signal.SIGKILL)
        self.assertEqual(self.ended(runner, 60), 0, self.rows())
        self.assertEqual([(row["status"], row["result"]) for row in self.rows()], [("finished", "done, every check passed")])

    @proves("P641")
    def test_the_line_says_which_project_a_task_is(self):
        for name in "shop", "blog":
            self.project(name)
        listed = self.cli("queue")[1]
        self.assertRegex(listed, r"1\. Project shop \(TASK\.md\)  in ")
        self.assertRegex(listed, r"2\. Project blog \(TASK\.md\)  in ")


if __name__ == "__main__":
    unittest.main()
