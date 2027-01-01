"""What a new person does first: every command in README.md, docs/AGENT-GUIDE.md, docs/BENCH.md and in the examples of the help works as written.

The commands are read from those files, so a change of the program that breaks one of them fails here, and so does a new command in the
documents that cannot be typed. Only what stands for something else is filled in (FILL), the server is a fake one, and the runs of a bench
are cut short. The model writes right files at once. The install lines are not tried.
"""
import os
import re
import shlex
import shutil
import subprocess
import unittest
from pathlib import Path

from harness import CLONE, WRITE, Case, kind, proves, wants_file
from test_people import People as _People

# A word of a document that stands for something of the reader's own.
FILL = {"CASES": "bench", "COMMAND": "run", "GOAL": "write hello.py that prints hello"}
TASK = ("# Say hello\n\n## Steps\n- [ ] Write hello.py that prints Hello\n  check: `python3 hello.py | grep -q Hello`\n"
        "- [ ] Write README.md that explains how to run it\n  check: `grep -q hello.py README.md`\n")
CONTENT = {"hello.py": "print('hello')\nprint('Hello')\n", "hello.txt": "hello\n", "x.txt": "x\n", "README.md": "Run python3 hello.py\n", "sum.py": "print(18)\n"}
MODELS = ("qwen3:1.7b", "flint-1.1", "qwen3.5:0.8b")
COMMANDS = ("", "run", "rework", "draft", "plan", "check", "status", "log", "queue", "queue add", "queue run", "queue stop", "queue remove", "queue rework", "queue move",
            "bench", "bench init", "bench check", "bench run", "bench show", "bench compare", "ui")


def script(n, body):
    """A right file for whatever is asked."""
    said = " ".join(m["content"] for m in body["messages"][1:])
    step = re.search(r"content of (\S+)\.\s", said) or re.search(r"YOUR STEP NOW \(\d+\)\W*(.*)", said)
    name = next((name for name in CONTENT if name in (step.group(1) if step else said)), "out.txt")
    if kind(body) == "plan":
        return {"steps": [{"asked": "the file", "file": name, "do": "Write it", "contains": ["="]}]}
    if wants_file(body):
        return f"```\n{CONTENT.get(name, 'ok')}```"
    return {**WRITE, "path": name, "content": CONTENT.get(name, "ok\n")} if kind(body) == "action" else {"command": "none"}


def written(path):
    """The commands that a document shows: lines of its blocks of code, and `untildone ...` in its text."""
    text = (CLONE / path).read_text("utf-8")
    fence = re.compile(r"^```(\w*)\n(.*?)^```$", re.M | re.S)
    lines = [line for lang, block in fence.findall(text) if lang in ("", "bash") for line in block.splitlines()]
    text = fence.sub("", text)
    lines += re.findall(r"^    (.*)$", text, re.M) + re.findall(r"`([^`\n]+)`", re.sub(r"^    .*$", "", text, flags=re.M))
    return [line.strip() for line in lines if re.match(r"\s*([A-Z_]+=\S* +)*untildone( |$)", line)]


class Readme(Case):
    terminal = _People.terminal

    def setUp(self):
        super().setUp()
        for name in ("NO_COLOR", "PAGER", "LESS", "XDG_CONFIG_HOME"):
            self.env.pop(name, None)
        self.env["TERM"] = "xterm"

    def fresh(self):
        """A new folder and a new home, with the files that the documents speak of."""
        shutil.rmtree(self.root)
        shutil.rmtree(self.home)
        shutil.rmtree(self.base / "line", ignore_errors=True)
        self.home.mkdir()
        self.root.mkdir()
        for name in ("my-task.md", "my-project/my-task.md", "P/TASK.md", "my-project/TASK.md"):
            self.put(name, TASK)
        self.put("sales.csv", "a,1\n")
        self.put("a.csv", "a,18\n")

    def quiet(self, *args, codes=(0,), env=None):
        done = subprocess.run([*self.bin, *args], cwd=self.root, env={**self.env, **(env or {})}, stdin=subprocess.DEVNULL, capture_output=True, text=True, timeout=120)
        self.assertIn(done.returncode, codes, f"untildone {shlex.join(args)}\n{done.stdout}{done.stderr}")
        return done.stdout + done.stderr

    def results(self, name, *models):
        """A results file of a bench with these models, made once and then copied."""
        if models not in self.made:
            cases = self.base / "cases"
            if not cases.exists():
                self.quiet("bench", "init", str(self.base / "made"))
                shutil.copytree(self.base / "made/cases/sum", cases / "sum")
            out = self.base / f"{len(self.made)}.jsonl"
            self.quiet("bench", "run", str(cases), *(w for m in models for w in ("--model", m)), "--runs", "1", "--out", str(out), "--", "--effort", "1", "--rework", "0")
            self.made[models] = out
        shutil.copy(self.made[models], self.root / name)

    def prepare(self, words):
        """What has to have happened before a person can type this."""
        command = " ".join(words[:2]) if words[:1] in (["queue"], ["bench"]) else " ".join(words[:1])
        if command not in ("draft", "bench check", "bench run", "bench init") and not (command == "run" and "--dir" in words):
            # `draft` would not replace one, the bench would take the folder for a case, and `run --dir` is not to find one here by luck.
            self.put("TASK.md", TASK)
        where = words[words.index("--dir") + 1] if "--dir" in words else "."
        if words == ["rework"]:                                  # "try again what failed": so something has
            self.put("TASK.md", "# Say hello\n\n## Steps\n- [ ] Write hello.py\n  check: `grep -q nothing hello.py`\n")
            self.quiet("run", "TASK.md", "--effort", "1", "--rework", "0", codes=(5,))
        elif command in ("status", "log", "rework") or command == "run" and (len(words) == 1 or words[1].startswith("-")):
            if command == "status" and len(words) > 1 and not words[1].startswith("-"):
                where = words[1]
            self.put(f"{where}/TASK.md", TASK)
            self.quiet("run", "TASK.md" if where == "." else f"{where}/TASK.md", "--dir", where)
        if command in ("queue", "queue move", "queue rework", "queue remove"):
            for n in range(1, 7):
                self.quiet("queue", "add", "x", "--check", "grep -q nothing x" if command == "queue rework" else "true", "--dir", f"q{n}")
        if "--accept" in words:                                  # something that only a check of the model proves
            self.quiet("queue", "run", "--effort", "1", "--rework", "0", codes=(1,))
            for n in range(1, 7):
                file = self.root / f"q{n}/.untildone/state.json"
                state = json.loads(file.read_text())
                state["steps"][0].update(status="done", check="true", check_from="user")
                state["drafted"] = True
                file.write_text(json.dumps(state))
        elif command == "queue rework":                          # only what is over can be repaired
            self.quiet("queue", "run", "--effort", "1", "--rework", "0", codes=(1,))
        if command == "queue run":
            self.quiet("queue", "add", "TASK.md", "--dir", "my-project")
        if command in ("bench check", "bench run", "bench show", "bench compare"):
            self.quiet("bench", "init")
            shutil.copytree(self.root / "bench/cases", self.root / "cases")
        if command in ("bench show", "bench compare"):
            files = [w for w in words if w.endswith(".jsonl")] or ["bench-results.jsonl"]
            for n, name in enumerate(files):
                (self.root / name).parent.mkdir(exist_ok=True)
                self.results(name, *(MODELS[:2] if command == "bench compare" and len(files) == 1 else (MODELS[n],)))

    def typed(self, line):
        """One command as it stands there."""
        line = line.replace("…", "bench").replace(" ...", " bench")
        words = shlex.split(line, comments=True)
        env = {}
        while "=" in words[0]:
            name, _, value = words.pop(0).partition("=")
            env[name] = value
        words = words[1:words.index("|") if "|" in words else None]
        words = [FILL.get(w, w) for w in words]
        url = self.models[-1].url
        words = [url if w == "URL" or re.fullmatch(r"http://127\.0\.0\.1:\d+/v1", w) else w for w in words]
        if words[-2:] == ["log", "--dir"]:
            words.append("P")
        self.fresh()
        self.prepare(words)
        if words[:2] == ["bench", "run"]:                       # as written, but short: one run of each case, one try for each step
            if "--runs" in words:
                words[words.index("--runs") + 1] = "1"
            else:
                words[2:2] = ["--runs", "1"]
            words += ([] if "--" in words else ["--"]) + ["--effort", "1", "--rework", "0"]
        help_asked = "--help" in words
        if not words:
            self.assertIn("untildone --help", self.quiet(codes=(2,)))
        elif words[0] in ("plan", "ui") and not help_asked:
            # It talks with a person: at a terminal it is there, and can be left.
            self.terminal(*words, answer="quit\r" if words[0] == "plan" else "q", code=130 if words[0] == "plan" else 0, keys_after=2, **env)
        elif words[:2] == ["queue", "run"] and "--watch" in words:
            proc = self.start(*words, env={**self.env, **env})
            self.wait_for((self.root / "my-project/.untildone/report.txt").exists, 60, "the watched line did not work")
            self.quiet("queue", "stop")
            self.assertEqual(self.ended(proc, 60), 130)
        else:
            codes = (0, 4, 5) if words[0] == "rework" and not help_asked else (0,)
            self.quiet(*words, codes=codes, env=env)

    def every(self, lines, least):
        lines = list(dict.fromkeys(lines))
        self.assertGreaterEqual(len(lines), least, "the commands were not found: " + str(lines))
        self.made = {}
        self.model(script, models=MODELS)
        self.env["UNTILDONE_URL"] = self.models[-1].url
        for line in lines:
            with self.subTest(command=line):
                self.typed(line)

    @proves("P700")
    def test_the_commands_of_the_readme(self):
        self.every(written("README.md"), 15)

    @proves("P700")
    def test_the_commands_of_the_guide_for_agents(self):
        self.every(written("docs/AGENT-GUIDE.md"), 12)

    @proves("P700")
    def test_the_commands_about_the_bench(self):
        self.every(written("docs/BENCH.md"), 7)

    def examples(self, *commands):
        lines = []
        for command in commands:
            text = self.quiet(*command.split(), "--help")
            part = re.search(r"^EXAMPLES\n(.*?)\n\n", text, re.M | re.S)
            self.assertTrue(part or not command, command)
            shown = part.group(1) if part else text
            lines += [re.split(r"\s{2,}", line.strip())[0] for line in shown.splitlines() if line.strip().startswith("untildone ")]
        return lines

    @proves("P700")
    def test_the_examples_in_the_help_for_the_work(self):
        self.every(self.examples(*(c for c in COMMANDS if not c.startswith(("queue", "bench")))), 20)

    @proves("P700")
    def test_the_examples_in_the_help_for_the_queue(self):
        self.every(self.examples(*(c for c in COMMANDS if c.startswith("queue"))), 10)

    @proves("P700")
    def test_the_examples_in_the_help_for_the_bench(self):
        self.every(self.examples(*(c for c in COMMANDS if c.startswith("bench"))), 10)

    # ---- the settings file ------------------------------------------------------------------------------------------
    @proves("P108")
    def test_the_address_is_set_once_in_the_settings_file_of_the_readme(self):
        """The block of the README, with the address of this server: then no command needs it."""
        block = re.search(r"^```\n((?:[a-z-]+ = .*\n)+)```$", (CLONE / "README.md").read_text("utf-8"), re.M).group(1)
        self.assertIn("url = ", block)
        url = self.model(script, models=MODELS).url
        user = self.home / ".config/untildone/config"
        user.parent.mkdir(parents=True)
        user.write_text(re.sub(r"url = .*", f"url = {url}", block))
        self.quiet("draft", "write hello.py that prints hello")
        self.quiet("run", "TASK.md", codes=(0, 4, 5))
        self.quiet("rework", "say hello twice", codes=(0, 4, 5))
        self.quiet("queue", "add", "TASK.md", "--dir", "my-project")
        self.put("my-project/TASK.md", TASK)
        self.quiet("queue", "run")
        self.quiet("bench", "init")
        self.quiet("bench", "run", "bench/cases/sum", "--runs", "1", "--", "--effort", "1", "--rework", "0")
        self.assertTrue(self.requests)

    # ---- the bench --------------------------------------------------------------------------------------------------
    def bench(self, *args, codes=(0,), env=None):
        return self.quiet("bench", "run", "cases", "--model", "qwen3:1.7b", *args, "--", "--effort", "1", "--rework", "0", codes=codes, env=env)

    def one_case(self, hidden):
        self.env["UNTILDONE_URL"] = self.model(script, models=MODELS).url
        self.put("cases/hello/TASK.md", TASK)
        self.put("cases/hello/hidden-check.txt", hidden)

    @proves("P701")
    def test_a_bench_run_again_does_only_what_is_missing(self):
        """And never puts runs without a rule into a file of runs with it."""
        self.one_case("python3 hello.py | grep -q Hello\n")
        self.bench("--runs", "1")
        first = self.text("bench-results.jsonl")
        self.bench("--runs", "1")
        self.assertEqual(self.text("bench-results.jsonl"), first)
        said = self.bench("--runs", "3")
        now = self.text("bench-results.jsonl")
        self.assertEqual((now.startswith(first), len(now.splitlines())), (True, 3), said)
        said = self.bench("--runs", "4", codes=(3,), env={"UNTILDONE_WITHOUT": "both-ways"})
        self.assertIn("both-ways", said)
        self.assertEqual(self.text("bench-results.jsonl"), now)

    @proves("P703")
    def test_a_hidden_check_that_changes_files_works_on_a_copy(self):
        """The folder that is kept for the person is as the model left it."""
        self.one_case("python3 hello.py | grep -q Hello\necho 'print(1)' > hello.py && rm README.md\n")
        self.bench("--runs", "1")
        kept = next((self.root / "bench-results.runs").iterdir())
        self.assertEqual(((kept / "hello.py").read_text(), (kept / "README.md").exists()), (CONTENT["hello.py"], True))

    @proves("P702")
    def test_the_rules_that_the_document_lists_are_those_of_the_program(self):
        listed = re.findall(r"`([a-z-]+)`", re.search(r"The rules that have a switch: (.*?)\. A name that is no rule", (CLONE / "docs/BENCH.md").read_text("utf-8")).group(1))
        rules = re.findall(r'"([a-z-]+)"', re.search(r"^var Rules = \[\]string\{(.*)\}$", (CLONE / "internal/worker/without.go").read_text("utf-8"), re.M).group(1))
        self.assertEqual((sorted(set(listed) - set(rules)), sorted(set(rules) - set(listed))), ([], []))
        self.put("TASK.md", TASK)
        self.env["UNTILDONE_WITHOUT"] = ",".join(listed)
        self.quiet("run", "TASK.md", "--dry-run")
        self.env["UNTILDONE_WITHOUT"] = "no-such-rule"
        self.assertIn("no-such-rule", self.quiet("run", "TASK.md", "--dry-run", codes=(2,)))


if __name__ == "__main__":
    unittest.main()
