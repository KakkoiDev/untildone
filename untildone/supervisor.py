"""Keeps a worker (and optionally the model server) alive. Contains no agent logic, so there is little in it to fail.

The worker promises when it will next give a sign of life. If it breaks the promise it is killed with everything it
started, and a new one continues from the state file. Killing the supervisor is safe too: run the same command again.
"""
import fcntl
import os
import shlex
import shutil
import signal
import subprocess
import sys
import time

from .llm import Client
from .process import start
from .task import read_json, write_json

DONE, INCOMPLETE, FINISHED = 0, 2, 5


# Python looks for modules in the current folder first. There the model writes files, and one called json.py must not stop the worker.
LAUNCH = ("import sys; sys.path[:] = [sys.argv[1], *(p for p in sys.path if p)]; sys.argv = ['untildone', *sys.argv[2:]]; "
          "from untildone.cli import main; sys.exit(main())")


def stay_awake(platform=sys.platform):
    """A sleeping Mac works on nothing. caffeinate keeps it awake and ends together with this process."""
    if platform == "darwin" and shutil.which("caffeinate"):
        start(["caffeinate", "-i", "-s", "-w", str(os.getpid())], stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL,
              stderr=subprocess.DEVNULL, start_new_session=True)
        return True
    return False


def kill_group(pid):
    try:
        os.killpg(pid, signal.SIGKILL)
    except (ProcessLookupError, PermissionError, TypeError):
        pass


class Heart:
    """Worker side. beat(due, note): alive now, and will say so again within `due` seconds."""

    def __init__(self, path):
        self.path, self.child, self.last, self.note, self.parent = path, None, 0, "", os.getppid()

    def beat(self, due, note=""):
        if os.getppid() != self.parent:           # the supervisor is gone: leave the work to its successor
            kill_group(self.child)
            os._exit(9)
        now = time.time()
        if now - self.last > 0.5 or note != self.note:
            self.last, self.note = now, note
            write_json(self.path, {"due": now + due, "note": note, "child": self.child, "pid": os.getpid()})

    def on_child(self, pid):
        self.child, self.last = pid, 0
        self.beat(20, "tool")


class Supervisor:
    def __init__(self, store, cfg, say=print):
        self.store, self.cfg, self.say = store, cfg, say
        self.beat_path = store.dir / "heartbeat.json"
        self.server = self.worker = None
        self.client = Client(cfg["url"], cfg["model"], cfg["api_key"])
        self.restarts = 0

    def server_up(self, restart=False):
        """Start the model server when we own it. Without --server-cmd the worker just waits for it to come back."""
        if not self.cfg["server_cmd"]:
            return
        if restart and self.server:
            kill_group(self.server.pid)
            self.server.wait()
            self.server = None
        if self.server and self.server.poll() is None:
            return
        if not self.server and not restart and self.client.healthy():
            return                                # someone else's server is fine
        self.store.log("server_start", again=restart or bool(self.server))
        with open(self.store.dir / "server.log", "ab") as log:
            self.server = start(shlex.split(self.cfg["server_cmd"]), waiting=self.no_room, stdin=subprocess.DEVNULL, stdout=log,
                                stderr=log, start_new_session=True)
        until = time.time() + self.cfg["server_wait"]
        while time.time() < until and self.server.poll() is None and not self.client.healthy():
            time.sleep(0.5)

    def expect_worker(self):
        write_json(self.beat_path, {"due": time.time() + 60, "note": "start", "child": None})

    def no_room(self, seconds, error):
        self.store.log("no_room", error=str(error), wait_s=seconds)
        self.say(f"the machine cannot start another program now ({error}); trying again in {seconds}s")
        time.sleep(seconds)
        self.expect_worker()

    def start_worker(self):
        self.expect_worker()
        with open(self.store.dir / "worker.log", "ab") as log:
            self.worker = start([sys.executable, "-c", LAUNCH, os.path.dirname(os.path.dirname(os.path.abspath(__file__))), "_work", str(self.store.dir.parent)],
                                waiting=self.no_room, stdin=subprocess.DEVNULL, stdout=log, stderr=log, start_new_session=True)

    def stop_worker(self):
        beat = read_json(self.beat_path, {})
        kill_group(self.worker.pid)
        kill_group(beat.get("child"))
        self.worker.wait()

    def run(self):
        lock = open(self.store.dir / "lock", "w")
        try:
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except OSError:
            self.say("already running in this folder")
            return 3
        signal.signal(signal.SIGTERM, lambda *_: (_ for _ in ()).throw(KeyboardInterrupt()))
        signal.signal(signal.SIGHUP, signal.SIG_IGN)      # closing the terminal is not a reason to stop
        stay_awake()
        crashes, then, sick_at = 0, None, 0
        try:
            self.server_up()
            self.start_worker()
            while True:
                time.sleep(self.cfg["poll"])
                code = self.worker.poll()
                if code in (DONE, INCOMPLETE, FINISHED):
                    return code
                beat = read_json(self.beat_path, {})
                if code is None:
                    if self.server and self.server.poll() is not None:
                        self.server_up()
                    if beat.get("note") == "sick" and time.time() - sick_at > 60:
                        sick_at = time.time()
                        self.server_up(restart=True)
                    if time.time() <= beat.get("due", 0) + self.cfg["grace"]:
                        continue
                why = f"exit {code}" if code is not None else f"no sign of life (last: {beat.get('note')})"
                self.stop_worker()
                self.restarts += 1
                state = read_json(self.store.path, {}) or {}
                turns, steps = state.get("turns", 0), state.get("steps", [])
                # progress is a turn, a plan, or a step that ended (also one that was left because of the crashes)
                now = (turns, len(steps), sum(s["status"] in ("done", "settled") for s in steps),
                       (read_json(self.store.dir / "replies.json", {}) or {}).get("grown", 0))       # or more of a reply than there was
                crashes = 1 if now != then else crashes + 1
                then = now
                self.store.log("worker_restart", why=why, n=self.restarts)
                self.say(f"worker restarted: {why}")
                alive = bool(steps and beat.get("pid"))          # it did start, so it is something in the work
                if crashes > self.cfg["max_crashes"] * (2 if alive else 1):
                    # it cannot work here (a broken setup, a full disk), which waiting does not repair
                    self.store.log("gave_up", why=f"{crashes} crashes in a row without one turn")
                    self.say(f"giving up: the worker crashes before it can do anything; see {self.store.dir}/worker.log. The same command continues the work.")
                    return 3
                if crashes == self.cfg["max_crashes"] and alive:       # perhaps it is this step: leave it, go on with the next
                    (self.store.dir / "skip").touch()
                if time.time() > self.cfg["deadline"] + 60:       # the worker keeps the time, unless it cannot start
                    state = read_json(self.store.path, {}) or {}
                    write_json(self.store.path, {**state, "status": "incomplete", "ended": time.time()})
                    self.store.log("end", status="incomplete", why="out of time while the worker kept crashing")
                    return INCOMPLETE
                time.sleep(min(self.cfg.get("max_wait", 300), 0.5 * 2 ** min(crashes, 10)))
                self.server_up()
                self.start_worker()
        except KeyboardInterrupt:
            self.store.log("interrupted")
            self.say("stopped; run the same command again to continue")
            return 130
        finally:
            if self.worker and self.worker.poll() is None:
                self.stop_worker()
            if self.server:
                kill_group(self.server.pid)
