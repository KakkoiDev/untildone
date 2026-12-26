"""Every test, all classes at the same time: python3 tests/run.py [class or part of its name ...]"""
import os
import re
import subprocess
import sys
import time
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

HERE = Path(__file__).resolve().parent


def classes():
    for path in sorted(HERE.glob("test_*.py")):
        for name, body in re.findall(r"^class (\w+)\(.*?\):\n(.*?)(?=^class |\Z)", path.read_text("utf-8"), re.M | re.S):
            if re.search(r"^    def test_", body, re.M):
                yield f"tests.{path.stem}.{name}"


def run(name):
    start = time.monotonic()
    try:
        done = subprocess.run([sys.executable, "-W", "ignore", "-m", "unittest", name], cwd=HERE.parent, stdin=subprocess.DEVNULL,
                              stdout=subprocess.PIPE, stderr=subprocess.STDOUT, timeout=900)
        code, out = done.returncode, done.stdout.decode("utf-8", "replace")
    except subprocess.TimeoutExpired as error:
        code, out = 1, (error.stdout or b"").decode("utf-8", "replace") + "\nFAIL: a test did not end within 900 seconds\n"
    return name, code, out, time.monotonic() - start


def main():
    wanted = [n for n in classes() if not sys.argv[1:] or any(w.lower() in n.lower() for w in sys.argv[1:])]
    if not wanted:
        sys.exit("no such test class")
    failed = 0
    with ThreadPoolExecutor(int(os.environ.get("JOBS", 0)) or len(wanted)) as pool:
        for name, code, out, seconds in pool.map(run, wanted):
            tests = re.search(r"Ran (\d+) test", out)
            print(f"{'ok  ' if not code else 'FAIL'} {name}  {tests.group(1) if tests else '?'} tests, {seconds:.0f} s", flush=True)
            if code:
                failed += 1
                print(out, flush=True)
                if os.environ.get("GITHUB_ACTIONS"):            # shown on the page of the commit, without a login
                    for part in re.split(r"^={20,}$", out, flags=re.M)[1:] or [out]:
                        text = (part.strip()[:300] + "\n...\n" + part.strip()[-3000:]).replace("%", "%25").replace("\r", "").replace("\n", "%0A")
                        print(f"::error title={name}::{text}", flush=True)
    sys.exit(bool(failed))


if __name__ == "__main__":
    main()
