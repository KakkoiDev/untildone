"""A project folder with one of everything in its records, and what Python's status and log show of it:

    python3 internal/cli/testdata/make_records.py
"""
import contextlib
import io
import json
import os
import shutil
import sys
import time
from pathlib import Path

os.environ["TZ"] = "UTC"
time.tzset()
HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parent.parent.parent))
from untildone import cli  # noqa: E402
from untildone.draft import markdown  # noqa: E402

ROOT = HERE / "project"
shutil.rmtree(ROOT, ignore_errors=True)
records = ROOT / "records"             # .untildone, which git and the tests of others would skip
(records / "original/files").mkdir(parents=True)
for n in range(14):
    (records / f"original/files/f{n:02}.txt").write_text("before\n")
    (ROOT / f"f{n:02}.txt").write_text("after\n" if n else "before\n")
(ROOT / "f05.txt").unlink()
(records / "original/list.json").write_text(json.dumps({"files": {**{f"f{n:02}.txt": True for n in range(14)}, "big.bin": False}, "folders": []}))


def step(n, text, status, source, last="", **more):
    return {"id": n, "text": text, "check": "x", "check_from": source, "status": status, "attempts": n, "turns": n * 3, "tried": [], "last_check": last, **more}


state = {"goal": "Größe\nand more words", "created": 1.5, "status": "finished", "protect": [], "config": {"url": "u"}, "seed": 1, "turns": 45, "notes": [], "model": "tiny:1b", "why": "checks 1 and 2 contradict each other",
         "steps": [step(1, "first\nmore of it", "done", "user", "exit 0"), step(2, "ä" * 100, "settled", "model", "exit 1\n" + "word  \t\n" * 60, empty=False), step(3, "three", "settled", "file", "", empty=True),
                   step(4, "four", "active", "none", "exit 2\nno"), step(5, "five", "todo", "")]}
(records / "state.json").write_text(json.dumps(state))
rows = [{"event": e} for e in ("attempt_over", "attempt_over", "repeat_refused", "compact", "server_error", "no_first_token", "worker_restart", "protected_restored", "regressed", "finished_work_restored", "version", "version", "version")]
rows += [{"event": "no_action", "cut": c, "why": ""} for c in ("stall", "echo", "stall", "")] + [{"event": "server_start", "again": a} for a in (False, True, True)]
rows += [{"event": "turn", "step": 1, "ok": True, "none": None, "list": [], "score": [1, 2.0, -0.5], "text": "two\n lines  'quoted'", "object": {"a": [None, "x'y"], "b": 1e20}, "s": 0, "tab": "\t\x1b[31m\u00e9", "long": "x " * 200}]
with open(records / "journal.jsonl", "w") as out:
    for n, row in enumerate(rows):
        out.write(json.dumps({"t": 1790000000.12 + n * 61.5, **row}) + "\n")
    out.write('{"t": 1790000000, "eve')
with open(records / "transcript.jsonl", "w") as out:
    for row in ({"kept": 0, "new": [{"role": "system", "content": "be good"}, {"role": "user", "content": "do\nit"}], "seed": 1, "thinking": "", "reply": "yes", "cut": ""},
                {"kept": 2, "new": [{"role": "assistant", "content": "yes"}], "seed": 2, "thinking": "hm", "reply": "Größe", "cut": "stall"}):
        out.write(json.dumps({"t": 1790000000.99, **row}) + "\n")


def said(what, *args):
    out = io.StringIO()
    with contextlib.redirect_stdout(out):
        what(*args)
    return out.getvalue()


records.rename(ROOT / ".untildone")
try:
    os.chdir(ROOT)
    want = {"status": said(cli.main, ["status"]), "log": said(cli.main, ["log"]), "log --last 2": said(cli.main, ["log", "--last", "2"]), "log --last -2": said(cli.main, ["log", "--last", "-2"]),
            "log --last 99": said(cli.main, ["log", "--last", "99"]), "log --full": said(cli.main, ["log", "--full"]), "log --full --last 1": said(cli.main, ["log", "--full", "--last", "1"])}
    want["markdown"] = markdown("  Title\n\n more  \n", [{"text": "a\n b", "check": "x `y`"}, {"text": "c", "check": ""}])
finally:
    (ROOT / ".untildone/.gitignore").unlink(missing_ok=True)
    (ROOT / ".untildone").rename(records)
(HERE / "records.json").write_text(json.dumps(want, indent=1, ensure_ascii=False))
