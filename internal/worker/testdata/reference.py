"""Runs the worker of the Python version on a folder that holds .untildone/state.json: python3 reference.py FOLDER"""
import sys
import time
from pathlib import Path

sys.path[:0] = [str(Path(__file__).resolve().parents[3])]
from untildone import worker  # noqa: E402
from untildone.llm import Client  # noqa: E402
from untildone.task import Store  # noqa: E402
from untildone.workspace import Workspace  # noqa: E402


class Fast:
    """The clock of the worker: a sleep is over at once, and the clock then shows that it took place."""
    slept = 0.0
    time, perf_counter = time.time, time.perf_counter

    @classmethod
    def sleep(cls, seconds):
        cls.slept += seconds

    @classmethod
    def monotonic(cls):
        return time.monotonic() + cls.slept


worker.time = Fast
store = Store(sys.argv[1])
cfg = store.state["config"]
client = Client(cfg["url"], cfg["model"], cfg["api_key"], cfg["first_token_s"], cfg["idle_s"], cfg["turn_s"], cfg["think"])
print(worker.Worker(store, Workspace(sys.argv[1], [], cfg["command_s"]), client, cfg).run())
