"""Makes cases.json: what task.py and tasklist.py answer, for the same in Go. Run from the top of the repository:
python3 internal/task/testdata/cases.py"""
import json
import random
import sys
import tempfile
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parents[2]))
from untildone.task import parse_markdown, write_json                # noqa: E402
from untildone.tasklist import Queue                                 # noqa: E402

TASKS = [
    "# Write a calculator module\n\n## Steps\n- [ ] Write calc.py with add\n  check: `python3 test_calc.py`\n- [x] Write main.py\n  check: `python3 main.py | grep -q 42`\n",
    "Do it\n- a bullet\n- [ ] one\n- [ ] two\n  more of two\n\tand more\n  - check: `x`\n", "", "\n\n", "just a goal", "# T\n## Steps\n1. one\n2) two\n   - inner\n   check : a `b` c\n* three\n+ four\nnot a step\n## Notes\nafter\n- x",
    "## STEPS to take\n- a\nCHECK: `` echo `date` ``\n", "check: before any step\n- [ ] a", "- [ ]no space\n-[ ] none\n- [] odd\n- [X] big", "#Steps\n- a", "# Goal\r\n## Steps\r\n- a\r\n  check: b\r\n",
    "## Steps\n- a\u2028  check: c\n- \u00e9t\u00e9 \u3000 \n-\u00a0nbsp\n\u0661. arabic\n", "## Steps\n- check: x\n- a\n- check: y\n  z\n", "### steps\n-   \n- b\n\n  cont\n## Steps again\n- c", "## Stepsons\n- a\n- [ ] b", "a\n#\n# \n## b",
]


def random_tasks():
    r = random.Random(1)
    for _ in range(400):
        yield "".join(r.choice(["## Steps", "# Goal", "- ", "- [ ] ", "* [x] ", "1. ", "2) ", "  ", "\t", "check: ", "Check : ", "`", "do x", "\n", "\n", "\n", " ", "#", "steps", "\r\n", "\u00a0"]) for _ in range(r.randrange(30)))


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
    out = {"markdown": [[t, *parse_markdown(t)] for t in [*TASKS, *random_tasks()]], "queue": list(lines()),
           "suffix": [[n, str(Path(n).with_suffix(".x"))] for n in ("/a/queue.json", "/a/queue", "/a/.queue", "/a.b/queue", "/a/q.tar.gz", "/a/.q.json")]}
    (HERE / "cases.json").write_text(json.dumps(out, indent=0) + "\n")
