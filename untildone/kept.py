"""Replies that outlive the process that asked for them.

A worker or a server that dies in the middle of a reply used to take all of it along. Writing a file takes a small model
longer than some machines stay up: with a kill every 20 seconds a 1.7B never finished one, and the step ended with nothing.
So the text is saved while it arrives, and the same question later goes on where it stopped.
"""
import hashlib
import json
import time

from .task import read_json, write_json


class Kept:
    def __init__(self, path):
        self.path, self.saved_at = path, 0.0
        found = read_json(path, {})
        found = found if isinstance(found, dict) and isinstance(found.get("replies"), dict) else {}
        self.grown, self.now = found.get("grown", 0), found.get("replies", {})
        self.before = {key for key, row in self.now.items() if "whole" in row}      # of an earlier worker

    @staticmethod
    def key(messages):
        return hashlib.sha256(json.dumps(messages).encode()).hexdigest()[:16]

    def save(self):
        self.saved_at = time.monotonic()
        self.now = dict(list(self.now.items())[-8:])
        write_json(self.path, {"grown": self.grown, "replies": self.now})

    def whole(self, key):
        """A complete reply an earlier worker got but could not use before it died. Not more than three times: it may be what kills it."""
        row = self.now.get(key)
        if key not in self.before or "whole" not in row:
            return None
        self.before.discard(key)
        row["used"] += 1
        if row["used"] > 3:
            del self.now[key]
        self.save()
        return row if row["used"] <= 3 else None

    def half(self, key):
        """The beginning of the reply to the same question. Dropped when three tries in a row could not add anything."""
        row = self.now.get(key) or {}
        if "half" not in row:
            return ""
        row["stuck"] += 1
        if row["stuck"] > 3:
            del self.now[key]
        self.save()
        return row["half"] if row["stuck"] <= 3 else ""

    def grow(self, key, text, now=False):
        row = self.now.get(key) or {}
        more = len(text) - len(row.get("half", ""))
        if text.strip() and more > 0 and (now or time.monotonic() - self.saved_at > 1):
            self.now[key] = {"half": text, "stuck": 0}
            self.grown += more                         # the supervisor sees this as progress
            self.save()

    def longer(self, key, half):
        return len((self.now.get(key) or {}).get("half", "")) > len(half)

    def complete(self, key, reply):
        self.now.pop(key, None)
        if not reply.cut and reply.text.strip():
            self.now[key] = {"whole": reply.text, "finish": reply.finish, "used": 0}
        self.save()

    def turn_over(self):
        """The turn is in the state now, so its replies must not be used again. A half one may still be."""
        if any("whole" in row for row in self.now.values()):
            self.now = {key: row for key, row in self.now.items() if "half" in row}
            self.save()
        self.before = set()
