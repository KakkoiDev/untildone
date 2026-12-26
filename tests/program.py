"""The program that the tests try: $UNTILDONE_BIN, else one built from this clone, which needs Go."""
import os
import shutil
import subprocess
import sys
from pathlib import Path

HERE = Path(__file__).resolve().parent


def build(folder):
    """The program for tests: it can be told shorter waiting times, in UNTILDONE_TEST_SETTINGS. Otherwise it is the same."""
    if not shutil.which("go"):
        sys.exit("The tests build untildone first, and that needs Go: https://go.dev/dl/ (or give them a program: UNTILDONE_BIN=/path/to/untildone)")
    os.chmod(folder, 0o755)                                 # one test runs it as somebody else
    out = str(Path(folder) / "untildone")
    subprocess.run(["go", "build", "-ldflags", "-X github.com/KakkoiDev/untildone/internal/cli.forTests=yes", "-o", out, "./cmd/untildone"], cwd=HERE.parent, check=True)
    return out


def choose(folder):
    """Puts the program into $UNTILDONE_BIN, and takes what somebody has set for untildone itself out of the environment."""
    program = shutil.which(os.environ.get("UNTILDONE_BIN") or build(folder)) or sys.exit("UNTILDONE_BIN is not a program: " + os.environ["UNTILDONE_BIN"])
    for name in ("URL", "MODEL", "API_KEY", "QUEUE", "TEST_SETTINGS"):
        os.environ.pop("UNTILDONE_" + name, None)
    os.environ["UNTILDONE_CONFIG"] = ""                     # not the settings of whoever runs the tests
    os.environ["UNTILDONE_BIN"] = os.path.abspath(program)
    return os.environ["UNTILDONE_BIN"]
