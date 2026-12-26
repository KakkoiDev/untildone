"""The tests of test_untildone.py that look from the outside, against a compiled untildone instead of the Python one.

    python3 tests/binary.py [class or part of its name ...]        builds the program first; needs Go
    UNTILDONE_BIN=/path/to/untildone python3 tests/binary.py       takes that one (see `build` for what the tests need of it)

Nothing is copied: the same test code runs, and each time it would start `python -m untildone` the program is started. The tests that
call Python functions are left out; they have their counterparts in internal/.
"""
import ast
import json
import os
import re
import signal
import subprocess
import sys
import tempfile
import types
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.path[:0] = [str(HERE.parent), str(HERE)]
import test_untildone as original  # noqa: E402
signal.signal(signal.SIGINT, signal.default_int_handler)   # a script that starts this with & has it ignored, and untildone respects that

# These look at the inside.
INSIDE = {"test_an_urgent_task_goes_first", "test_a_mac_is_kept_awake", "test_a_kept_reply_is_not_used_for_ever", "test_the_last_round_of_checks_cannot_hold_up_the_end",
          "test_a_machine_without_room_for_a_process_is_waited_for", "test_a_request_that_always_breaks_the_server_is_not_sent_for_ever", "test_an_error_in_the_harness_costs_one_attempt",
          "test_only_what_the_step_says_to_delete_must_go", "test_the_difference_of_two_strings_is_said_in_words", "test_messages_only_grow_between_compactions"}
CLASSES = [name for name, case in vars(original).items() if isinstance(case, type) and issubclass(case, original.Case) and name not in ("Case", "Files")]
BIN = os.environ.get("UNTILDONE_BIN", "")
SETTINGS = "UNTILDONE_TEST_SETTINGS"          # a program built for tests reads shorter waiting times from here


def build(folder):
    os.chmod(folder, 0o755)                                 # one test runs it as somebody else
    out = str(Path(folder) / "untildone")
    subprocess.run(["go", "build", "-ldflags", "-X github.com/KakkoiDev/untildone/internal/cli.forTests=yes", "-o", out, "./cmd/untildone"], cwd=HERE.parent, check=True)
    return out


def translated(command, options):
    """The same command for the program. A piece of Python that changes the waiting times becomes a setting."""
    if sys.executable in command[1:]:                       # another program starts it (setpriv)
        at = command.index(sys.executable)
        rest, options = translated(command[at:], options)
        return command[:at] + rest, options
    if command[1:3] == ["-m", "untildone"]:
        return [BIN, *command[3:]], options
    if command[1:2] == ["-c"] and "untildone.cli" in command[2]:
        said, words = re.search(r"cfg\.update\((.*?)\)", command[2]), re.search(r"c\.main\((\[.*\])\)", command[2])
        if said:
            options = {**options, "env": {**(options.get("env") or os.environ), SETTINGS: json.dumps(eval(f"dict({said.group(1)})"))}}
        return [BIN, *(ast.literal_eval(words.group(1)) if words else command[3:])], options
    return command, options


def main(argv):
    """In the place of cli.main: whatever the test has done to the supervisor is asked from a supervisor that does nothing."""
    before = {"url": "http://127.0.0.1:9/v1", "model": "", "api_key": ""}
    settings = dict(before)
    original.sup.Supervisor.__init__(types.SimpleNamespace(), types.SimpleNamespace(dir=Path("/")), settings)
    changed = {k: v for k, v in settings.items() if k not in before}
    return subprocess.run([BIN, *argv], env={**os.environ, SETTINGS: json.dumps(changed)}, timeout=300).returncode


class Processes(types.SimpleNamespace):
    """subprocess, as the tests see it."""

    def __getattr__(self, name):
        return getattr(subprocess, name)

    def run(self, command, **options):
        command, options = translated(command, options)
        return subprocess.run(command, **options)

    def Popen(self, command, **options):
        command, options = translated(command, options)
        return subprocess.Popen(command, **options)


if BIN:
    original.subprocess = Processes()
    original.cli = types.SimpleNamespace(main=main)
    for _name in CLASSES:
        _case = getattr(original, _name)
        for _test in INSIDE & set(vars(_case)):
            delattr(_case, _test)
        globals()[_name] = _case


if __name__ == "__main__":
    import run
    if not Path(BIN or "/").is_absolute():
        os.environ["UNTILDONE_BIN"] = str(Path(BIN).resolve())
    with tempfile.TemporaryDirectory() as temp:
        if not BIN:
            os.environ["UNTILDONE_BIN"] = build(temp)
        run.classes = lambda: [f"tests.binary.{name}" for name in CLASSES]
        run.main()
