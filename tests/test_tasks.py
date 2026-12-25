"""The experiments' own checks: each must fail on the untouched files, and all must pass together on a correct solution."""
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path[:0] = [str(ROOT), str(ROOT / "experiments")]
from compare import grade  # noqa: E402
from solutions import SOLUTIONS  # noqa: E402
from tasks import TASKS  # noqa: E402
from untildone.task import parse_markdown  # noqa: E402


class Tasks(unittest.TestCase):
    def test_checks(self):
        self.assertEqual(set(SOLUTIONS), set(TASKS))
        for name, (files, text) in TASKS.items():
            for solved in (False, True):
                with self.subTest(name, solved=solved), tempfile.TemporaryDirectory() as folder:
                    for rel, body in [*files.items(), *(SOLUTIONS[name].items() if solved else [])]:
                        path = Path(folder) / rel
                        path.parent.mkdir(parents=True, exist_ok=True)
                        path.write_text(body) if body is not None else path.rmdir() if path.is_dir() else path.unlink()
                    self.assertEqual(set(grade(folder, parse_markdown(text)[1])), {solved})
