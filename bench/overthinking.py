#!/usr/bin/env python3
"""How much a model thinks and looks, and how little it does: one line for each run, from its records, without a model, in a second.

    python3 bench/overthinking.py FOLDER...            folders with .untildone, or folders in which such are
    python3 bench/overthinking.py --steps FOLDER...    each step too
    python3 bench/overthinking.py --json FOLDER...

Counted are the turns in which a step was worked on. The look at the rules of the task after the last step is not.

  idle      turns after which no file was different, in percent
  again     turns that looked only at files that this step had looked at before and that no change had named since, in percent. Other lines of such a
            file count too. A command that names no file counts when the same one was given before and nothing was changed since
  in a row  the most turns one after the other without a change
  min/chg   minutes for each turn that changed something: the number to compare
  thought   of what the model wrote, the part that was thought, in percent
  lost min  minutes of the turns under `again`

It says how the time was spent, not whether the work is right: a run that changes something in every turn can fail. In ten runs of a 40B model the
thought was 65 to 92 percent in the good ones too. What sets a stuck run apart is `in a row` (10 and more) and `again` (20 percent and more).
"""
import json
import re
import sys
from pathlib import Path

FILE = re.compile(r"[\w*./-]*\w\.\w{1,5}\b|\*\.\w{1,5}\b")
NO_WORK = re.compile(r"(?:^|[;&|]\s*)(?:cd|echo)\b[^;&|\n]*|2>\S+|\|\|?\s*true\b")


def rows(path):
    for line in path.read_text("utf-8", "replace").splitlines() if path.exists() else []:
        try:
            yield json.loads(line)
        except ValueError:          # a run that was killed while it wrote
            continue


class Count:
    def __init__(self):
        self.turns = self.changes = self.again = self.row = self.most = 0
        self.seconds = self.lost = 0.0
        self.seen, self.calls = set(), set()

    def turn(self, e):
        call, seconds = e.get("call") or "", e.get("s") or 0
        self.turns, self.seconds = self.turns + 1, self.seconds + seconds
        plain = " ".join(NO_WORK.sub(" ", call).split())
        files = {name.split("/")[-1] for name in FILE.findall(plain)}
        if e.get("changed"):
            self.changes, self.row = self.changes + 1, 0
            self.seen -= files
            self.calls.clear()
            return
        self.row += 1
        self.most = max(self.most, self.row)
        if e["event"] == "turn" and (files <= self.seen if files else plain in self.calls):
            self.again, self.lost = self.again + 1, self.lost + seconds
        self.seen |= files
        self.calls.add(plain)


def measure(folder):
    """(whole, {step: Count}, part of the writing that is thought or None)"""
    steps, last = {}, 0
    for e in rows(folder / "journal.jsonl"):
        if e.get("event") in ("turn", "no_action"):
            steps.setdefault(e.get("step"), Count()).turn(e)
            last = e["t"]
    whole = Count()
    for c in steps.values():
        for name in ("turns", "changes", "again", "seconds", "lost"):
            setattr(whole, name, getattr(whole, name) + getattr(c, name))
        whole.most = max(whole.most, c.most)
    thought = said = 0
    for r in rows(folder / "transcript.jsonl"):
        if r.get("t", 0) <= last + 1:
            thought, said = thought + len(r.get("thinking") or ""), said + len(r.get("reply") or "")
    return whole, steps, thought / (thought + said) if thought + said else None


def numbers(c, thought=None):
    part = lambda n: round(100 * n / c.turns) if c.turns else 0
    return {"turns": c.turns, "changes": c.changes, "idle": part(c.turns - c.changes), "again": part(c.again), "in a row": c.most, "minutes": round(c.seconds / 60, 1),
            "min/chg": round(c.seconds / 60 / c.changes, 1) if c.changes else None, "lost min": round(c.lost / 60, 1), "thought": None if thought is None else round(100 * thought)}


def main(args):
    flags = {a for a in args if a.startswith("--")}
    wrong = flags - {"--steps", "--json"}
    if wrong or len(flags) == len(args):
        sys.exit(__doc__ if not wrong else f"unknown: {' '.join(sorted(wrong))}")
    found = []
    for name in (a for a in args if a not in flags):
        here = Path(name)
        found += [here / ".untildone"] if (here / ".untildone/journal.jsonl").exists() else [here] if (here / "journal.jsonl").exists() else sorted(p.parent for p in here.glob("**/.untildone/journal.jsonl"))
    out = []
    for folder in found:
        whole, steps, thought = measure(folder)
        if whole.turns:
            name = folder.parent if folder.name == ".untildone" else folder
            group = name.parent.name.removesuffix(".runs") if name.parent.name.endswith(".runs") or name.name == "project" else ""
            out.append({"run": f"{group}/{name.name}" if group else name.name, **numbers(whole, thought), "steps": {k: numbers(c) for k, c in steps.items()}})
    if "--json" in flags:
        print(json.dumps(out, indent=1))
        return
    if not out:
        sys.exit("no run with turns in these folders")
    heads = ["turns", "changes", "idle", "again", "in a row", "minutes", "min/chg", "lost min", "thought"]
    wide = max(len(r["run"]) for r in out)
    print(" " * wide, *(h.rjust(8) for h in heads))
    for r in out:
        print(r["run"].ljust(wide), *(str("-" if r[h] is None else f"{r[h]} %" if h in ("idle", "again", "thought") else r[h]).rjust(8) for h in heads))
        for k, n in r["steps"].items() if "--steps" in flags else ():
            print(f"  step {k}".ljust(wide), *(str("-" if n[h] is None else f"{n[h]} %" if h in ("idle", "again", "thought") else n[h]).rjust(8) for h in heads))


if __name__ == "__main__":
    main(sys.argv[1:])
