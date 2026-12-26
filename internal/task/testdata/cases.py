"""Makes cases.json: what tasklist.py answers, for the same in Go (markdown.json is no longer that of Python: TASK.md is read by the rules of SPEC.md). Run from the top of the repository:
python3 internal/task/testdata/cases.py"""
import json
import random
import sys
import tempfile
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parents[2]))
from untildone.task import write_json                                # noqa: E402
from untildone.tasklist import Queue                                 # noqa: E402

def lines():
    r = random.Random(2)
    for _ in range(200):
        rows = [{"id": n + 1, "task": r.choice(["a.md", "make  it\nnow " + "x" * 90, "\u00e9"]), "dir": r.choice("abc"), "check": "", "status": r.choice(["waiting"] * 3 + ["running", "finished", "failed"]),
                 "rounds": r.randrange(3), "errors": 0, "result": r.choice(["", "", "done"]), **({"first": r.random() < .3} if r.random() < .9 else {})} for n in range(r.randrange(7))]
        with tempfile.TemporaryDirectory() as temp:
            line = Queue(Path(temp) / "q.json")
            write_json(line.path, rows)
            yield [rows, (line.next() or {"id": 0})["id"], line.show()]


if __name__ == "__main__":
    out = {"queue": list(lines()),
           "suffix": [[n, str(Path(n).with_suffix(".x"))] for n in ("/a/queue.json", "/a/queue", "/a/.queue", "/a.b/queue", "/a/q.tar.gz", "/a/.q.json")]}
    (HERE / "cases.json").write_text(json.dumps(out, indent=0) + "\n")
