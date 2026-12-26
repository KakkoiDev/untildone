"""The pure rules, as tables in tests/cases/*.json, tried on the Python implementation. Another language needs only its own `RULES`.

Each file: {"about": the rule, "cases": [{"name": why this case, "in": ..., "out": ...}]}
"odd": true marks what the code does today although it looks like an accident. A decision to change it starts in that row.
"""
import json
import sys
import tempfile
import unittest
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parent))
from untildone import actions  # noqa: E402
from untildone.llm import repetition  # noqa: E402
from untildone.task import parse_markdown  # noqa: E402
from untildone.worker import contains, plainly, searched  # noqa: E402
from untildone.workspace import Workspace, unrooted  # noqa: E402


def folder(given, use):
    """`use(root)` in a new project folder `ws` that holds given["files"], given["folders"] and given["links"]."""
    with tempfile.TemporaryDirectory() as temp:
        root = Path(temp).resolve() / "ws"
        root.mkdir()
        for name in given.get("folders", []):
            (root / name).mkdir(parents=True, exist_ok=True)
        for name, text in given.get("files", {}).items():
            (root / name).parent.mkdir(parents=True, exist_ok=True)
            (root / name).write_text(text, "utf-8")
        for name, target in given.get("links", {}).items():
            (root / name).symlink_to(target)
        return use(root)


def read_action(given):
    action, problem = actions.parse(given)
    return {"action": action} if action else {"problem": problem}


def file_content(given):
    content, partial = actions.body(given["text"], given.get("cut", False), given.get("started", ""))
    return {"content": content, "partial": partial}


def repeated(given):
    return repetition(given["start"] + given["again"] * given["times"] + given["end"] if isinstance(given, dict) else given)


def task_md(given):
    goal, steps = parse_markdown(given)
    return {"goal": goal, "steps": steps}


def explain(given):
    words, aim = folder(given, lambda root: plainly(given["trace"], root))
    return {"words": words.strip(), "aim": aim}


def path(given):
    """The file this name means, relative to the project folder. null: refused."""
    def use(root):
        try:
            return str(Workspace(root).resolve(given["name"].replace("{ROOT}", str(root))).relative_to(root))
        except ValueError:
            return None
    return folder(given, use)


RULES = {
    "read_action": read_action,
    "cut_action": read_action,
    "file_content": file_content,
    "cut_content": file_content,
    "code_block_opening": actions.opening,
    "double_escaped": lambda given: actions.unescaped(given["path"], given["text"]),
    "repetition": repeated,
    "task_md": task_md,
    "explain_check": explain,
    "piped_into_grep": searched,
    "check_from_words": lambda given: contains(given["file"], given["contains"]),
    "path": path,
    "workspace_folder": unrooted,
}


class Cases(unittest.TestCase):
    maxDiff = None


def add(name):
    def test(self):
        for case in json.loads((HERE / "cases" / f"{name}.json").read_text("utf-8"))["cases"]:
            with self.subTest(case.get("name") or case["in"]):
                self.assertEqual(RULES[name](case["in"]), case["out"])
    setattr(Cases, f"test_{name}", test)


for rule in RULES:
    add(rule)


class Tables(Cases):
    """run.py looks for classes with a test written out."""

    def test_every_table_has_a_rule(self):
        self.assertLessEqual(set(RULES), {p.stem for p in (HERE / "cases").glob("*.json")})


del Cases          # its tests run as part of Tables


if __name__ == "__main__":
    unittest.main()
