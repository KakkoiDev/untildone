"""Runs the worker of the Python version on a folder that holds .untildone/state.json: python3 reference.py FOLDER"""
import sys
import time

from fixed import worker
from untildone.llm import Client
from untildone.task import Store
from untildone.workspace import Workspace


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
