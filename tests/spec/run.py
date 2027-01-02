"""The contract of SPEC.md, tried from the outside. Needs Python 3.9 or newer (standard library only), and Go to build the program.

    python3 tests/spec/run.py                                    all of it, on the program of this clone
    UNTILDONE_BIN=/path/to/untildone python3 tests/spec/run.py   on another program
    python3 tests/spec/run.py P7 queue                           only the tests with these promises, or these words in their name

Some tests need shorter waits or lower limits than the program has. They run with a program that was built for tests: UNTILDONE_TEST_BIN,
or UNTILDONE_BIN if it is one. It is made with
    go build -ldflags "-X github.com/KakkoiDev/untildone/internal/cli.forTests=yes" -o untildone-test ./cmd/untildone

JOBS=2 tests at a time, and beside them WAITING (twice JOBS; none with JOBS=1) of those in waiting.txt, which hardly use a processor.
--slow: with the real waiting times, where they are part of the promise; that takes minutes for each of these tests.
PART=1/2: only the first half of the tests, PART=2/2 the other one; both together are all of them, for machines with a time limit.
At the end: the promises that no test proves.
"""
import importlib
import json
import os
import re
import shlex
import signal
import subprocess
import sys
import tempfile
import time
import unittest
from concurrent.futures import ThreadPoolExecutor, as_completed
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.path[:0] = [str(HERE), str(HERE.parent)]
from program import choose  # noqa: E402

signal.signal(signal.SIGINT, signal.default_int_handler)   # a script that starts this with & has it ignored, and untildone respects that
LIMIT = 900          # seconds for one test
ELSEWHERE = {        # what is not tried from the outside, or cannot be on every system, and the Go test that tries it on all of them
    "P71": "TestAMacIsKeptAwake in internal/proc",
    "P73": "TestAMachineWithoutRoomIsWaitedFor in internal/proc",
    "P196": "TestAReplyHasAQuarterOfTheWindow in internal/worker",
    "P199": "TestAPartIsNotCalledLikeAModuleOfPython and TestTheEndOfAnotherToolCallIsNoName in internal/worker",
    "P1144": "TestAStepOfSeveralProgramsIsNotTakenAway in internal/worker",
    "P1145": "TestAStepOfAPersonSeesTheWholeProgram in internal/worker",
    "P1146": "TestTheNextAttemptIsToldWhatWasSaidLast in internal/worker",
    "P1148": "TestCatShowsHiddenSignsAsOnLinux in internal/workspace",
    "P1149": "TestAStepThatTriesAndRepairsAddsNothing in internal/worker",
    "P687": "TestVariationsThatThereWasNoTimeForAreNamed in internal/worker",
    "P380": "TestAFullDiskIsSaidAndBlamedOnNoStep in internal/supervisor",
}


def promises():
    """{"P1": its text} from SPEC.md."""
    text = (HERE.parent.parent / "SPEC.md").read_text("utf-8")
    return {number: what for number, what in re.findall(r"^\*\*(P\d+)\*\* +(.+)$", text, re.M)}


def for_tests():
    """The program built for tests, "" when there is none: told by whether it does what UNTILDONE_TEST_SETTINGS says."""
    for command in (os.environ.get("UNTILDONE_TEST_BIN", ""), os.environ.get("UNTILDONE_BIN", "")):
        if not command:
            continue
        words = shlex.split(command)
        if os.sep in words[0]:
            words[0] = os.path.abspath(words[0])
        with tempfile.TemporaryDirectory() as temp:
            env = {**{k: v for k, v in os.environ.items() if not k.startswith("UNTILDONE_")}, "HOME": temp, "UNTILDONE_TEST_SETTINGS": '{"effort": 7}'}
            subprocess.run([*words, "run", "x", "--check", "false", "--dir", temp + "/ws", "--url", "http://127.0.0.1:9/v1", "--hours", "0.00001"], env=env,
                           stdin=subprocess.DEVNULL, capture_output=True, timeout=120)
            state = Path(temp, "ws/.untildone/state.json")
            if state.exists() and json.loads(state.read_text("utf-8"))["config"]["effort"] == 7:
                return shlex.join(words)
    return ""


def tests():
    """{"module.Class.test": the promises it proves}."""
    found = {}
    for path in sorted(HERE.glob("test_*.py")):
        module = importlib.import_module(path.stem)
        for name, case in vars(module).items():
            if isinstance(case, type) and issubclass(case, unittest.TestCase) and case.__module__ == path.stem:
                for test in unittest.TestLoader().getTestCaseNames(case):
                    found[f"{path.stem}.{name}.{test}"] = getattr(getattr(case, test), "proves", ())
    return found


def run(name):
    start = time.monotonic()
    proc = subprocess.Popen([sys.executable, "-W", "ignore", __file__, "--one", name], stdin=subprocess.DEVNULL, stdout=subprocess.PIPE,
                            stderr=subprocess.STDOUT, start_new_session=True)
    try:
        out = proc.communicate(timeout=LIMIT)[0].decode("utf-8", "replace")
    except subprocess.TimeoutExpired:
        os.killpg(proc.pid, signal.SIGKILL)
        out = proc.communicate()[0].decode("utf-8", "replace") + f"\nit did not end within {LIMIT} seconds"
    return name, {0: "ok", 77: "skip"}.get(proc.returncode, "FAIL"), out, time.monotonic() - start


def waiting(wanted, jobs):
    """(the tests of waiting.txt that are wanted, in its order; all the others; how many of the first at a time)."""
    listed = [line.strip() for line in (HERE / "waiting.txt").read_text("utf-8").splitlines() if line.strip() and not line.startswith("#")]
    slots = int(os.environ.get("WAITING") or (2 * jobs if jobs > 1 else 0))
    idle = [n for n in listed if n in wanted] if slots > 0 else []
    return idle, [n for n in wanted if n not in idle], slots


def one(name):
    result = unittest.TextTestRunner(verbosity=0).run(unittest.defaultTestLoader.loadTestsFromName(name))
    sys.exit(1 if not result.wasSuccessful() else 77 if result.skipped else 0)       # one part skipped does not hide another that failed


def main(words):
    if "--slow" in words:
        words.remove("--slow")
        os.environ["UNTILDONE_SPEC_SLOW"] = "1"
    os.environ["UNTILDONE_TEST_BIN"] = for_tests()
    known, all_tests = promises(), tests()
    wanted = {n: p for n, p in all_tests.items() if not words or any(w in p or not re.fullmatch(r"P\d+", w) and w.lower() in n.lower() for w in words)}
    if not wanted:
        sys.exit("no such test")
    if os.environ.get("PART"):
        part, parts = map(int, os.environ["PART"].split("/"))
        if not 1 <= part <= parts:
            sys.exit(f"PART={part}/{parts}: there is no such part")
        wanted = dict(list(wanted.items())[part - 1::parts])
    count, proven, skipped, failed = {"ok": 0, "skip": 0, "FAIL": 0}, set(), set(), []
    jobs = int(os.environ.get("JOBS", 0)) or 2
    idle, busy, slots = waiting(wanted, jobs)
    with ThreadPoolExecutor(jobs) as pool, ThreadPoolExecutor(max(1, slots)) as beside:
        runs = [beside.submit(run, n) for n in idle] + [pool.submit(run, n) for n in busy]
        for done in as_completed(runs):                              # each as it ends: one that hangs holds nothing back
            name, how, out, seconds = done.result()
            count[how] += 1
            {"ok": proven, "skip": skipped}.get(how, set()).update(wanted[name])
            print(f"{how:4} {' '.join(wanted[name]):12} {name.split('.', 1)[1]}  {seconds:.0f} s", flush=True)
            if how == "FAIL":
                failed.append(name)
                shown = out if len(out) < 5000 else out[:2500] + "\n...\n" + out[-2500:]
                print(shown, flush=True)
                if os.environ.get("GITHUB_ACTIONS"):                # shown on the page of the commit, without a login
                    print(f"::error title={name}::" + shown.replace("%", "%25").replace("\r", "").replace("\n", "%0A"), flush=True)
    print(f"\n{count['ok']} passed, {count['FAIL']} failed, {count['skip']} skipped" + ("".join("\n  FAIL " + n for n in failed)))
    for what, numbers in (("Tests name promises that SPEC.md does not have", {p for ps in all_tests.values() for p in ps} - set(known)),
                          ("Promises whose only tests were skipped (they need a program built for tests, or another system)", skipped - proven - {p for n in failed for p in wanted[n]}),
                          ("Promises without a test", set(known) - {p for ps in all_tests.values() for p in ps})):
        rows = sorted(numbers, key=lambda p: int(p[1:]))
        print(f"\n{what}: {'none' if not rows else ''}" + "".join(
            f"\n  {p}  {known.get(p, '')[:140]}" + (f"\n       proved on this system by {ELSEWHERE[p]}" if p in ELSEWHERE else "") for p in rows))
    listed = (HERE / "waiting.txt").read_text("utf-8").split()
    if gone := [n for n in listed if n.startswith("test_") and n not in all_tests]:
        print("\nIn waiting.txt but no such test: " + ", ".join(gone))
    sys.exit(bool(failed))


if __name__ == "__main__":
    if sys.argv[1:2] == ["--one"]:
        one(sys.argv[2])
    with tempfile.TemporaryDirectory() as temp:
        choose(temp)
        main(sys.argv[1:])
