"""The Python worker with the repairs that this one has already: `from fixed import worker`. A repair that worker.py has by now changes nothing here."""
import sys
import types
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / "llm/testdata"))
from patched import PYTHON as ROOT  # noqa: E402

sys.path.insert(0, str(ROOT))
import untildone  # noqa: E402

REPAIRS = [
    # `'[' -f x ']'` as bash shows it, names with a space or in quotes
    ('''    found = re.fullmatch(r"\\+ (?:test|\\[) ('!' |! )?-([efsd]) (\\S+)(?: \\])?", last)
    if not found:
        return "", {}
    negated, kind, name = found.groups()
    path = root / name.strip("'")
    aim = {"gone": name.strip("'")} if negated and path.exists() else {}
''', '''    if words[:1] == ["["]:
        words = ["test", *words[1:-1]]
    negated = words[1:2] == ["!"]
    words = words[:1] + words[1 + negated:]
    if words[:1] != ["test"] or len(words) != 3 or words[1] not in ("-e", "-f", "-s", "-d"):
        return "", {}
    kind, name = words[1][1], words[2]
    path = root / name
    aim = {"gone": name} if negated and path.exists() else {}
'''),
    # an action that brings its content along to a file that may not be written
    ('''                    action["content"] = ""
            bad, denied = 0, set()
''', '''                    action["content"] = ""
            elif action["tool"] in actions.WRITES:
                off_limits = self.unwritable(action["path"])
            bad, denied = 0, set()
'''),
]

source = (ROOT / "untildone/worker.py").read_text("utf-8")
for old, new in REPAIRS:
    source = source.replace(old, new)
worker = types.ModuleType("untildone.worker")
worker.__file__, worker.__package__ = str(ROOT / "untildone/worker.py"), "untildone"
sys.modules["untildone.worker"] = untildone.worker = worker
exec(compile(source, worker.__file__, "exec"), worker.__dict__)
