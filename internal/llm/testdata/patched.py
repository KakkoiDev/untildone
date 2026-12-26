"""The Python program with the repairs of server.patch: PYTHON is the folder to import `untildone` from. When the repairs are in, it is the program itself."""
import atexit
import shutil
import subprocess
import tempfile
from pathlib import Path

HERE = Path(__file__).resolve().parent
PYTHON = HERE.parents[2]
if "class Refused" not in (PYTHON / "untildone/llm.py").read_text("utf-8"):
    folder = tempfile.mkdtemp()
    atexit.register(shutil.rmtree, folder, True)
    shutil.copytree(PYTHON / "untildone", Path(folder, "untildone"), ignore=shutil.ignore_patterns("__pycache__"))
    subprocess.run(["patch", "-s", "-p1", "-d", folder, "-i", HERE / "server.patch"], check=True)
    PYTHON = Path(folder)
