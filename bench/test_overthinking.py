"""python3 bench/test_overthinking.py"""
import json
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path


class Meter(unittest.TestCase):
    def test_what_is_counted(self):
        turns = [("run cat a.py", False), ("run cd x; sed -n 1,9p a.py", False), ("run cat b.py", False), ("write_file a.py", True), ("run cat a.py", False), ("run ls", False), ("run ls", False)]
        with tempfile.TemporaryDirectory() as root:
            folder = Path(root, "one/.untildone")
            folder.mkdir(parents=True)
            lines = [{"t": n, "event": "turn", "step": 1, "call": call, "changed": changed, "s": 60} for n, (call, changed) in enumerate(turns)]
            lines.append({"t": 99, "event": "rule_tried", "rule": "x"})
            folder.joinpath("journal.jsonl").write_text("".join(json.dumps(e) + "\n" for e in lines) + '{"cut off', "utf-8")
            folder.joinpath("transcript.jsonl").write_text(json.dumps({"t": 1, "thinking": "xxx", "reply": "y"}) + "\n" + json.dumps({"t": 50, "thinking": "later", "reply": ""}) + "\n", "utf-8")
            got = json.loads(subprocess.run([sys.executable, Path(__file__).with_name("overthinking.py"), "--json", root], capture_output=True, text=True, check=True).stdout)
        self.assertEqual({k: got[0][k] for k in ("run", "turns", "changes", "in a row", "lost min", "min/chg", "thought")},
                         {"run": "one", "turns": 7, "changes": 1, "in a row": 3, "lost min": 2.0, "min/chg": 7.0, "thought": 75})


if __name__ == "__main__":
    unittest.main()
