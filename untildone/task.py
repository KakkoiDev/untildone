"""The assignment, and the state that outlives any conversation or process."""
import json
import os
import random
import re
import time
from pathlib import Path

ITEM = re.compile(r"^\s*(?:[-*]|\d+[.)])\s+(?:\[[ xX]\]\s*)?(.+)$")
CHECK = re.compile(r"^\s*(?:[-*]\s+)?check\s*:\s*(.+)$", re.I)


def parse_markdown(text):
    """TASK.md: prose is the goal; each list item under `## Steps` is a step; an indented `check: command` proves it.

    With no Steps heading, only `- [ ]` items are steps, so ordinary bullets stay part of the goal.
    """
    goal, steps, in_steps, seen = [], [], False, bool(re.search(r"^#+\s*steps\b", text, re.I | re.M))
    for line in text.splitlines():
        if re.match(r"^#+\s", line):
            in_steps = bool(re.match(r"^#+\s*steps\b", line, re.I))
            if not in_steps:
                goal.append(re.sub(r"^#+\s*", "", line))
            continue
        check = CHECK.match(line)
        if check and steps:
            steps[-1]["check"] = check.group(1).strip().strip("`").strip()
            continue
        item = ITEM.match(line) if (in_steps or (not seen and re.match(r"^\s*[-*]\s+\[[ xX]\]", line))) else None
        if item and not (steps and re.match(r"^\s{2,}", line)):
            steps.append({"text": item.group(1).strip(), "check": ""})
        elif steps and line.startswith(("  ", "\t")) and line.strip():
            steps[-1]["text"] += "\n" + line.strip()
        elif not in_steps:
            goal.append(line)
    return "\n".join(goal).strip(), steps


def write_json(path, value):
    """Whole file or nothing: a kill in the middle of a save cannot lose the state."""
    temp = path.with_suffix(".tmp")
    with open(temp, "w") as out:
        json.dump(value, out, indent=1)
        out.flush()
        os.fsync(out.fileno())
    os.replace(temp, path)


def read_json(path, default=None):
    try:
        return json.loads(Path(path).read_text())
    except (OSError, ValueError):
        return default


class Store:
    """.untildone/ in the workspace: state.json (what is true), journal.jsonl (everything that happened)."""

    def __init__(self, root):
        self.dir = Path(root) / ".untildone"
        self.dir.mkdir(parents=True, exist_ok=True)
        (self.dir / ".gitignore").write_text("*\n")
        self.path = self.dir / "state.json"
        self.state = read_json(self.path)

    def create(self, goal, steps, protect, config):
        self.state = {"goal": goal, "created": time.time(), "status": "running", "protect": protect, "config": config,
                      "seed": random.randrange(2**31),
                      "turns": 0, "notes": [], "steps": []}
        for n, step in enumerate(steps, 1):
            self.add_step(n, step["text"], step.get("check", ""), "user" if step.get("check") else "")
        self.save()

    def add_step(self, number, text, check, source):
        self.state["steps"].append({"id": number, "text": text, "check": check, "check_from": source, "status": "todo",
                                    "attempts": 0, "turns": 0, "tried": [], "last_check": ""})

    def save(self):
        write_json(self.path, self.state)

    def log(self, event, **data):
        with open(self.dir / "journal.jsonl", "a") as out:
            out.write(json.dumps({"t": round(time.time(), 2), "event": event, **data}) + "\n")

    def transcript(self, messages, limit=50_000_000, **reply):
        """Every word to and from the model, for finding out later why it did something. Only messages not yet written."""
        path, seen = self.dir / "transcript.jsonl", getattr(self, "_seen", [])
        known = 0
        while known < min(len(seen), len(messages)) and seen[known] == messages[known]:
            known += 1
        self._seen = [dict(m) for m in messages]
        if path.exists() and path.stat().st_size > limit:           # a run of weeks must not fill the disk
            os.replace(path, self.dir / "transcript.old.jsonl")
        with open(path, "a") as out:
            out.write(json.dumps({"t": round(time.time(), 2), "kept": known, "new": messages[known:], **reply}) + "\n")

    def journal(self):
        rows = []
        try:
            for line in (self.dir / "journal.jsonl").read_text().splitlines():
                try:
                    rows.append(json.loads(line))
                except ValueError:
                    continue          # a line cut by a kill
        except OSError:
            pass
        return rows
