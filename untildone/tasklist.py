"""One small machine, many tasks: they wait in line, and one model works through them.

Every task keeps its state in its own folder, so a task that has no answer yet can step back, let the others go first,
and continue later exactly where it was. Tasks can be added while the queue runs.
"""
import fcntl
import os
import signal
import subprocess
import sys
import time
from pathlib import Path

from .process import start
from .task import read_json, write_json

RESULT = {0: "done, every check passed", 4: "finished, some steps without a check", 5: "finished, some checks do not pass"}


def place():
    return Path(os.environ.get("UNTILDONE_QUEUE") or Path.home() / ".untildone" / "queue.json")


class Queue:
    def __init__(self, path=None):
        self.path = Path(path or place())
        self.path.parent.mkdir(parents=True, exist_ok=True)

    def change(self, edit):
        """Read, edit and write under a lock, so `add` and a running queue never overwrite each other."""
        with open(self.path.with_suffix(".lock"), "w") as lock:
            fcntl.flock(lock, fcntl.LOCK_EX)
            rows = read_json(self.path, [])
            out = edit(rows)
            write_json(self.path, rows)
            return out

    def rows(self):
        return read_json(self.path, [])

    def add(self, task, folder, check="", first=False):
        def edit(rows):
            number = max([r["id"] for r in rows], default=0) + 1
            rows.append({"id": number, "task": task, "dir": folder, "check": check, "status": "waiting", "rounds": 0, "errors": 0, "result": "", "first": first})
            return number
        return self.change(edit)

    def update(self, number, **values):
        self.change(lambda rows: [r.update(values) for r in rows if r["id"] == number])

    def remove(self, number):
        def edit(rows):
            keep = [r for r in rows if r["id"] != number]
            gone = len(rows) - len(keep)
            rows[:] = keep
            return gone
        return self.change(edit)

    def next(self):
        """The waiting task with the fewest turns in line so far. Tasks of one folder never overtake each other."""
        busy, free = set(), []
        for row in self.rows():
            if row["status"] in ("waiting", "running"):
                if row["dir"] not in busy:
                    free.append(row)
                busy.add(row["dir"])
        return min(free, key=lambda r: (r["rounds"], not r.get("first"), r["id"]), default=None)

    def show(self):
        rows = self.rows()
        out = [f"{sum(r['status'] == 'finished' for r in rows)}/{len(rows)} tasks finished"]
        for r in rows:
            mark = {"finished": "x", "failed": "!", "running": ">"}.get(r["status"], " ")
            again = f", {r['rounds']} times back in line" if r["rounds"] else ""
            out.append(f"  [{mark}] {r['id']}. {' '.join(r['task'].split())[:80]}  in {r['dir']}  {r['result'] or r['status']}{again}")
        return "\n".join(out)

    def run(self, options, hours=1.0, watch=False, say=print):
        lock = open(self.path.with_suffix(".running"), "w")
        try:
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except OSError:
            say("this queue is already running")
            return 3
        signal.signal(signal.SIGHUP, signal.SIG_IGN)
        while True:
            row = self.next()
            if not row:
                if not watch:
                    break
                time.sleep(2)
                continue
            self.update(row["id"], status="running")
            say(f"[{row['id']}] {' '.join(row['task'].split())[:80]}  in {row['dir']}")
            command = [sys.executable, "-m", "untildone", "run", row["task"], "--dir", row["dir"], "--hours", str(hours), *options]
            started, process = time.time(), start(command + (["--check", row["check"]] if row["check"] else []))
            try:
                code = process.wait()
            except KeyboardInterrupt:
                process.send_signal(signal.SIGINT)         # it saves its state and stops the worker
                process.wait()
                code = 130
            if code == 130:
                self.update(row["id"], status="waiting")
                say("stopped; `untildone queue run` continues")
                return 130
            if code in RESULT:
                self.update(row["id"], status="finished", result=RESULT[code])
            elif code == 2:                                # its time is up without an answer: the others first
                self.update(row["id"], status="waiting", rounds=row["rounds"] + 1)
            else:
                errors = row["errors"] + 1
                self.update(row["id"], status="failed" if errors >= 3 else "waiting", rounds=row["rounds"] + 1, errors=errors,
                            result=f"could not run (exit {code})" if errors >= 3 else "")
                time.sleep(1 if time.time() - started > 30 else 3)
        say(self.show())
        return 0 if all(r["status"] == "finished" for r in self.rows()) else 1
