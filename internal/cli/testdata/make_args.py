"""How Python's argparse reads many command lines: python3 internal/cli/testdata/make_args.py > internal/cli/testdata/args.json"""
import contextlib
import io
import json
import os
import sys
from pathlib import Path

os.environ["COLUMNS"] = "80"
for name in ("UNTILDONE_URL", "UNTILDONE_MODEL"):
    os.environ.pop(name, None)
sys.path.insert(0, str(Path(__file__).resolve().parent.parent.parent.parent))
from untildone.cli import parser  # noqa: E402

LINES = [[], ["-h"], ["--help"], ["--version"], ["--vers"], ["bogus"], ["run"], ["run", "-h"], ["run", "a goal"], ["run", "a", "b"], ["run", "--check", "x", "a"], ["run", "a", "--check=x y"],
         ["run", "a", "--check", "--x"], ["run", "a", "--check", "--x y"], ["run", "a", "--check", "-1"], ["run", "a", "--check", "-x"], ["run", "a", "--check", ""], ["run", "a", "--check"],
         ["run", "a", "--hou", "2"], ["run", "a", "--hou=2"], ["run", "--c", "x"], ["run", "--che", "x"], ["run", "--t", "1"], ["run", "--turn", "1"], ["run", "--turns", "1"], ["run", "--s"], ["run", "--st"],
         ["run", "--str"], ["run", "--hours", "x"], ["run", "--hours", "1e3"], ["run", "--hours", " 1_0.5 "], ["run", "--attempts", "1.5"], ["run", "--attempts", "1_000"], ["run", "--effort", "-3"], ["run", "--effort=-3"],
         ["run", "--hours", "-.5"], ["run", "--hours", "0x10"], ["run", "--quiet=1"], ["run", "--quiet", "--quiet"], ["run", "--protect", "a", "--protect", "b*"], ["run", "a", "--bogus"], ["run", "a", "--bogus", "b"],
         ["run", "--", "-x"], ["run", "--", "--quiet"], ["run", "a", "--", "--quiet"], ["run", "-x"], ["run", "-x y"], ["run", "-"], ["run", ""], ["run", "-5"], ["run", "a", "--url", "http://x/v1", "--model", "m:1b", "--ctx", "4096",
         "--shell-prefix", "nice -n 5", "--stall-turns", "2", "--command-seconds", "1", "--check-seconds", "2", "--first-token-seconds", "3", "--idle-seconds", "4", "--turn-seconds", "5", "--think", "600", "--no-constrain", "--strict"],
         ["run", "--url", "a", "--url", "b"], ["run", "ä 'x' \"y\"", "--ctx", "it's"], ["run", "--dir", "--quiet"], ["run", "a", "-h", "--bogus"], ["run", "a", "--hours", "x", "-h"], ["run", "--help", "--hours", "x"],
         ["--bogus", "run", "a"], ["--bogus"], ["draft"], ["draft", "x"], ["draft", "x", "--out", "T.md", "--force", "--dir", "d", "--url", "u", "--model", "m"], ["draft", "x", "y"], ["draft", "--o", "x"], ["check"],
         ["check", "X.md"], ["check", "X.md", "--dir", "d"], ["check", "--force"], ["queue"], ["queue", "bogus"], ["queue", "--bogus"], ["queue", "-h"], ["queue", "add"], ["queue", "add", "x"], ["queue", "add", "x", "--dir", "d", "--check", "c", "--first"],
         ["queue", "add", "x", "--dir", "."], ["queue", "add", "--first", "x"], ["queue", "add", "x", "--bogus"], ["queue", "add", "-h"], ["queue", "run"], ["queue", "run", "--slice", "0.5", "--watch"], ["queue", "run", "--sl", "2", "--url", "u", "--strict"],
         ["queue", "run", "--url", "u", "--slice", "2", "--quiet"], ["queue", "run", "--sliec", "2"], ["queue", "run", "--slice", "x"], ["queue", "run", "--url=u", "--hours", "-1"], ["queue", "run", "--w", "--check", "a b", "--check", "-a b"],
         ["queue", "run", "-h"], ["queue", "stop"], ["queue", "stop", "x"], ["queue", "remove"], ["queue", "remove", "3"], ["queue", "remove", "x"], ["queue", "remove", "-3"], ["log"], ["log", "--full", "--last", "5"], ["log", "--dir", "d", "--last", "-2"],
         ["log", "x"], ["log", "--last"], ["status"], ["status", "d"], ["status", "d", "e"], ["status", "--dir", "d"], ["_work"], ["_work", "d"], ["--version", "run"], ["run", "--version"]]


def read(line):
    out, err = io.StringIO(), io.StringIO()
    with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
        try:
            args, rest = parser().parse_known_args(line)
        except SystemExit as end:
            return {"line": line, "code": end.code, "out": out.getvalue(), "err": err.getvalue()}
    return {"line": line, "args": vars(args), "rest": rest}


print(json.dumps([read(line) for line in LINES], indent=1))
