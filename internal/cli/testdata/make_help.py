"""Writes the help texts of the Python version, which this one shows word for word: python3 internal/cli/testdata/make_help.py"""
import os
import sys
from pathlib import Path

HERE = Path(__file__).resolve().parent
os.environ["COLUMNS"] = "80"
sys.path.insert(0, str(HERE.parent.parent.parent))
from untildone.cli import parser  # noqa: E402


def write(name, one):
    (HERE.parent / "help" / f"{name}.txt").write_text(one.format_help(), "utf-8")
    for action in one._actions:
        for sub, child in (action.choices or {}).items() if hasattr(action, "_name_parser_map") else ():
            write(sub.strip("_") if name == "top" else f"{name}-{sub}", child)


write("top", parser())
