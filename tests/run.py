"""Every test of untildone. Needs Go, and Python 3.9 or newer for the tests from the outside (standard library only). No model.

    python3 tests/run.py                                everything, one part after the other

    python3 tests/run.py go                             go vet, gofmt, and the tests inside the program
    python3 tests/run.py screen                         the tests of `untildone ui`, in a real terminal
    python3 tests/run.py failures [part of a name ...]  test_untildone.py: each way an unattended agent fails
    python3 tests/run.py spec [P7] [part of a name ...] tests/spec: the promises of SPEC.md
    python3 tests/run.py fuzz [from to]                 fuzz.py: random work, with kills

The last three build the program first, or take the one in $UNTILDONE_BIN (made as in program.py). JOBS=2: so many at a time.
"""
import os
import re
import signal
import subprocess
import sys
import tempfile
import time
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

from program import choose

HERE = Path(__file__).resolve().parent
signal.signal(signal.SIGINT, signal.default_int_handler)   # a script that starts this with & has it ignored, and untildone respects that


def classes():
    """The classes of test_untildone.py that have tests."""
    for name, body in re.findall(r"^class (\w+)\(.*?\):\n(.*?)(?=^class |\Z)", (HERE / "test_untildone.py").read_text("utf-8"), re.M | re.S):
        if re.search(r"^    def test_", body, re.M):
            yield name


def one(name):
    start = time.monotonic()
    try:
        done = subprocess.run([sys.executable, "-W", "ignore", "-m", "unittest", f"test_untildone.{name}"], cwd=HERE, stdin=subprocess.DEVNULL,
                              stdout=subprocess.PIPE, stderr=subprocess.STDOUT, timeout=900)
        code, out = done.returncode, done.stdout.decode("utf-8", "replace")
    except subprocess.TimeoutExpired as error:
        code, out = 1, (error.stdout or b"").decode("utf-8", "replace") + "\nFAIL: a test did not end within 900 seconds\n"
    return name, code, out, time.monotonic() - start


def failures(words):
    """All classes at the same time, or $JOBS of them."""
    wanted = [n for n in classes() if not words or any(w.lower() in n.lower() for w in words)]
    if not wanted:
        sys.exit("no such test class; there are " + " ".join(classes()))
    count, failed = 0, 0
    with ThreadPoolExecutor(int(os.environ.get("JOBS", 0)) or len(wanted)) as pool:
        for name, code, out, seconds in pool.map(one, wanted):
            tests, skipped = re.search(r"Ran (\d+) test", out), re.search(r"skipped=\d+", out)
            count += int(tests.group(1)) if tests else 0
            print(f"{'ok  ' if not code else 'FAIL'} {name}  {tests.group(1) if tests else '?'} tests, {seconds:.0f} s{', ' + skipped.group() if skipped else ''}", flush=True)
            if code:
                failed += 1
                print(out, flush=True)
                if os.environ.get("GITHUB_ACTIONS"):            # shown on the page of the commit, without a login
                    for part in re.split(r"^={20,}$", out, flags=re.M)[1:] or [out]:
                        text = (part.strip()[:300] + "\n...\n" + part.strip()[-3000:]).replace("%", "%25").replace("\r", "").replace("\n", "%0A")
                        print(f"::error title={name}::{text}", flush=True)
    print(f"{count} tests in {len(wanted)} classes, {failed} classes failed", flush=True)
    return not failed


def runs(*command):
    print("$ " + " ".join(command), flush=True)
    return subprocess.run(command, cwd=HERE.parent).returncode == 0


def formatted():
    print("$ gofmt -l cmd internal tui", flush=True)
    files = subprocess.run(["gofmt", "-l", "cmd", "internal", "tui"], cwd=HERE.parent, check=True, stdout=subprocess.PIPE, text=True).stdout
    print(files, end="", flush=True)
    return not files


PARTS = {
    "go": lambda _: all([runs("go", "vet", "./..."), formatted(), runs("go", "test", "./cmd/...", "./internal/...")]),
    "screen": lambda _: runs("go", "test", "-timeout", "30m", "./tui/..."),
    "failures": failures,
    "spec": lambda words: runs(sys.executable, str(HERE / "spec/run.py"), *words),
    "fuzz": lambda words: runs(sys.executable, str(HERE / "fuzz.py"), *words),
}


def main(words):
    if words and words[0] not in PARTS:
        sys.exit(__doc__)
    wrong = []
    with tempfile.TemporaryDirectory() as folder:
        for name in words[:1] or PARTS:
            if name in ("failures", "spec", "fuzz"):            # those in Go build what they need
                choose(folder)
            print(f"---- {name}", flush=True)
            if not PARTS[name](words[1:]):
                wrong.append(name)
    print("---- everything passed" if not wrong else "---- FAILED: " + ", ".join(wrong))
    sys.exit(bool(wrong))


if __name__ == "__main__":
    main(sys.argv[1:])
