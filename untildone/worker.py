"""The agent loop. One process, disposable: everything it needs to continue is in the state file.

Terms: a *step* has a check. An *attempt* is one fresh conversation working on a step. A *turn* is one model reply.
"""
import hashlib
import json
import re
import shlex
import shutil
import time
import traceback
from pathlib import Path

from . import actions
from .kept import Kept
from .llm import ContextOverflow, Reply, ServerDown
from .workspace import clip

SYSTEM = """You are a worker that completes a task by acting. Each reply is ONE JSON object: a short thought, then one tool.
Tools:
{tools}
Rules:
- Act now. Never describe what you will do later; do the next small thing.
- The step is finished only when its CHECK command exits 0. It runs automatically after you change something.
- When the check fails, read its output and fix the cause. Do not repeat an action that already failed.
- Paths are relative to the workspace. Commands cannot ask questions and must end by themselves.
- To write a file, only name it: you are asked for its content in the next message.
Example: {{"thought":"The script is missing.","tool":"write_file","path":"hello.py"}}"""

# Reasoning is asked for as plain text for the same reason file content is: inside JSON, the first quote of quoted code
# ends the thought. "The function returns `greet(name).lower() + " was all a 1.7B model could say about the bug it had found.
QUESTION = "Which line is wrong or what is missing, and what must it be instead?"

# Each of these is a short prompt of its own. Inside the conversation about JSON actions, a 0.8B model wrote its next action
# into config.json, and a 1.7B model copied its last wrong file; asked like this both got it right.
WRITER = ("You write one file at a time. Reply with the complete content of the file you are asked for, in one ``` code block, "
          "and nothing else. Keep it as short as the job allows.")
FINDER = "You find mistakes. Answer in one or two short plain sentences. No code block, no JSON."

BODY = {
    "write_file": "Now write the complete content of {path}: the whole file, not only the changed part.",
    "append_file": "Now write only the text to add at the end of {path}.",
    "edit_lines": "Now write only the new text for lines {first} to {last} of {path}, without line numbers.",
}

NUDGE = {
    "first-token": "",
    "stall": "",
    "thinking": "You were thinking without acting, so the turn was stopped. Take one small action now.",
    "turn-time": "Your reply took too long, so it was stopped. Take one smaller action now.",
    "repetition": "Your reply repeated the same text over and over, so it was stopped. Do something different and shorter. "
                  "To produce repetitive content, run a command that generates it.",
    "echo": "You copied your instructions instead of writing the file. Write only what belongs in the file.",
    "length": "Your reply was too long and was cut off before it was usable. Take a smaller action: "
              "write the file in parts with write_file and append_file.",
}


NOT_THERE = r"(! *-|! *test +-|! *\[ +-)[efsd]\b"          # a check for something that must be gone


RAN_ON = ("copying", "repetition", "length", "turn-time")        # the reply did not end by itself; what came before the copying may be whole


def digest(*parts):
    return hashlib.sha256("\0".join(map(str, parts)).encode()).hexdigest()[:16]


def bare(text):
    """Without the line that opens a code block."""
    return re.sub(r"^\s*```\w*\n", "", text).lstrip()


def steady(text):
    """Times, durations, addresses and long numbers do not make an output new; counts do."""
    return re.sub(r"\d{1,2}:\d{2}(:\d{2})?|\d+(\.\d+)?\s?(ms|s|seconds)\b|0x[0-9a-f]+|\d{6,}", "#", text)


WORDS = {"type": "array", "items": {"type": "string", "minLength": 2, "maxLength": 40}, "minItems": 1, "maxItems": 2}


def contains(name, words):
    """The command that proves a file is there, holds these words and, for Python, can be compiled."""
    words = [w.strip(" '\"`,;:.") for w in words or [] if isinstance(w, str) and "\n" not in w]
    words = [w for w in words if len(w) > 1]
    if not name or not words or name.startswith("-"):
        return ""
    parts = [f"grep -qiF -- {shlex.quote(w)} {shlex.quote(name)}" for w in dict.fromkeys(words)]
    if name.endswith(".py"):
        parts.append(f"python3 -m py_compile {shlex.quote(name)}")
    return " && ".join(parts)


def judge(space, command, seconds=30):
    """What makes this command useless as a check, tried on the files as they are now. '' = nothing."""
    before = space.fingerprint()
    code, output = space.run(command, timeout=seconds)
    broken = re.search(r"bash: -c: .*|.*(command not found|unexpected EOF|invalid option|usage:).*", output, re.I)
    if space.fingerprint() != before:
        return "it changes files; a check may only look at or run the result"
    if code == 0:
        return "it already passes, before any work"
    if code == 124:
        return f"it did not end within {seconds} seconds"
    # 127 also means that a script the step has yet to write is missing: that is a proper failure
    if broken or code == 126 or code == 127 and "No such file" not in output:
        return "it cannot run: " + (broken.group(0) if broken else output)[:160]
    return ""


FILE = r"[\w-]+(?:[./][\w-]+)*\.[A-Za-z]\w{0,7}\b"
NO_NAME = {"for", "with", "in", "and", "that", "of", "where", "to", "from", "which", "the", "a", "an", "next", "structure", "called", "named", "if", "or", "on", "at"}


def may_go(text, name):
    """Does the step itself ask for this file to disappear? "Delete old.txt" and "Move the .jpg files" do; "Remove the function x
    from main.py" and "Rename get_px in shop.py and main.py" do not."""
    if not re.search(r"\b(delet\w*|remov\w*|eras\w*|purg\w*|mov(e|es|ing)|renam\w*|clean\w*|clear\w*|tidy\w*|sort\w*|get rid)\b", text, re.I):
        return False
    kept = re.sub(rf"\b(?:from|in|into|inside|of|to)\s+(?:the\s+)?(?:files?\s+)?{FILE}(?:\s*(?:,|and|,\s*and)\s*{FILE})*", " ", text, flags=re.I)
    path = Path(name)
    named = {n.lower() for n in re.findall(FILE, kept)}       # whole names: "Move old/final.txt to final.txt" says nothing against final.txt
    folders = {part.lower() for part in path.parts[:-1]} | ({path.name.lower()} if not path.suffix else set())
    return (bool({str(path).lower(), path.name.lower()} & named) or bool(path.suffix) and re.search(rf"(?<!\w){re.escape(path.suffix)}\b", kept, re.I) is not None
            or bool(folders & set(re.findall(r"[\w-]+", kept.lower()))) and not re.search(FILE + r"|(?<!\w)\.\w+", kept))


def to_delete(text):
    """What the step says to delete, in so many words: "Delete a.tmp and b.tmp", "remove the folder old". Only the thing right after
    the verb: "Remove the debug line from app.ini", "Remove a.txt from list.md" and "Never delete a.txt" name nothing."""
    names = []
    for verb in re.finditer(r"\b(?:delet|remov|eras)(?:e|es|ing)\s+(?:the\s+)?", text, re.I):
        if re.search(r"(?:\bnot|n't|\bnever|\bwithout)\s+(?:\w+\s+)?$", text[:verb.start()], re.I):
            continue
        thing = re.match(rf"(?:old\s+|empty\s+)?(?:files?\s+)?({FILE}(?:\s*(?:,\s*and|,|and)\s*{FILE})*)|(?:empty\s+)?(?:folder|directory)\s+([\w-][\w/-]*)", text[verb.end():], re.I)
        if thing and not re.match(r"\s+(?:from|in|out of)\b", text[verb.end() + thing.end():], re.I):
            names += re.findall(FILE, thing.group(1)) if thing.group(1) else [n for n in [thing.group(2).rstrip("/")] if n.lower() not in NO_NAME]
    return names


def wants_gone(check, root):
    """The existing files that this check wants to disappear."""
    names = re.findall(r"(?:! *test +-|(?:test|\[) +! +-|! *\[ +-)[efsdr]\s+(\S+)|! *(?:ls|cat|stat) +(\S+)", check)
    return [n for n in ((a or b).strip("'\"`;)]") for a, b in names) if n and (root / n).exists()]


def plainly(trace, root):
    """The last `test` or `grep` of a shell trace in words: small models misread `test '!' -e x`, and a silent grep.

    Also what that says about the next action: {"gone": file} must be removed, or {"file": file, "text": what it lacks}.
    """
    last = trace.splitlines()[-1] if trace.strip() else ""
    try:
        words = shlex.split(last.lstrip("+ "))
    except ValueError:
        words = []
    names = [w for w in words[1:] if not w.startswith("-")]
    if words[:1] == ["grep"] and len(names) == 2 and not re.search(r"[\[\\*^$|]", names[0]):
        flags = "".join(w for w in words[1:] if w.startswith("-"))
        if "v" not in flags and "c" not in flags and (root / names[1]).is_file():
            return f"\nIn words: the file {names[1]} must contain the text \"{names[0]}\". Now it does not.", {"file": names[1], "text": names[0]}
    found = re.fullmatch(r"\+ (?:test|\[) ('!' |! )?-([efsd]) (\S+)(?: \])?", last)
    if not found:
        return "", {}
    negated, kind, name = found.groups()
    path = root / name.strip("'")
    aim = {"gone": name.strip("'")} if negated and path.exists() else {}
    now = "does not exist" if not path.exists() else "exists, but it is a FOLDER" if path.is_dir() else "exists, but it is EMPTY" if not path.stat().st_size else "exists"
    must = {"e": "exist", "f": "exist as a file", "s": "exist as a file with content", "d": "exist as a folder"}[kind]
    return f"\nIn words: {name} must {'NOT ' if negated else ''}{must}. Now it {now.replace(', but it is', ' and is') if negated else now}.", aim


def searched(check):
    """The commands whose output a check pipes into grep: their real output explains a silent failure best."""
    out = []
    for pipe in re.finditer(r"\|\s*grep\b", check):
        before = check[:pipe.start()]
        starts = [m.end() for m in re.finditer(r"&&|\|\||;", before)]
        for command in (before[start:].strip(" !") for start in [*reversed(starts), 0]):
            try:
                if command and shlex.split(command) and command not in out:
                    out.append(command)
                    break
            except ValueError:
                pass                           # cut inside a quoted string: take a longer piece
    return out


class Conversation:
    """Messages that only grow (the server's prompt cache stays valid), then are rebuilt from facts in one step.

    Rebuilding calls no model, so it costs milliseconds, cannot invent anything and cannot fail. The window is fixed,
    so the server's memory use is too.
    """

    def __init__(self, system, brief, ctx, reply):
        self.system, self.brief, self.ctx, self.reply = system, brief, ctx, reply
        self.ratio = 3.0                # characters per token; corrected by what the server reports
        self.ledger = []                # one line per action of this attempt
        self.turns = []                 # each: [assistant, user, (assistant, user)]
        self.head = None
        self.compactions = 0

    def messages(self):
        if self.head is None:
            self.head = self.brief(self.ledger[:len(self.ledger) - len(self.turns)], self.budget())
        out = [{"role": "system", "content": self.system}, {"role": "user", "content": self.head}]
        for turn in self.turns:
            out += [{"role": ("assistant", "user")[n % 2], "content": text} for n, text in enumerate(turn)]
        return out

    def budget(self):
        """Characters the prompt may use."""
        return int((self.ctx - self.reply - 256) * self.ratio)

    def size(self):
        return sum(len(m["content"]) + 16 for m in self.messages())

    def add(self, turn, line):
        self.turns.append(turn)
        self.ledger.append(line)

    def learn(self, usage):
        tokens = usage.get("prompt_tokens") or 0
        if tokens > 200:
            self.ratio = min(4.5, max(1.2, 0.5 * self.ratio + 0.5 * self.size() / tokens))

    def compact(self, force=False):
        """Keep the newest turns that fit in 30% of the window; everything older becomes facts in the brief."""
        if not force and self.size() <= self.budget():
            return None
        started, before = time.perf_counter(), self.size()
        room, keep = int(self.budget() * (0.12 if force else 0.3)), []
        for turn in reversed(self.turns):
            cost = sum(map(len, turn))
            if keep and cost > room:
                break
            keep.insert(0, [clip(text, max(400, room // len(turn))) for text in turn] if cost > room else turn)
            room -= cost
        self.turns, self.head = keep, None
        self.compactions += 1
        return {"before": before, "after": self.size(), "kept_turns": len(keep), "ms": round((time.perf_counter() - started) * 1000, 2)}


class Worker:
    def __init__(self, store, space, client, cfg):
        self.store, self.space, self.client, self.cfg = store, space, client, cfg
        self.state = store.state
        self.kept = Kept(store.dir / "replies.json")
        self.failures = 0               # server failures in a row
        self.copied = []                # what the content of a file may have been copied from, see `ends`
        self.recheck_cost = 0.0

    # ---- checks: the only way anything becomes done -----------------------------------------------------------------
    def check(self, step):
        restored = self.space.restore_protected()
        if restored:
            self.store.log("protected_restored", files=restored)
        started = time.monotonic()
        reached = self.store.dir / "reached"
        reached.unlink(missing_ok=True)
        code, output = self.space.run(step["check"], timeout=self.cfg["check_timeout"], explain=True)
        self.recheck_cost = time.monotonic() - started
        trace = ""
        if code and self.recheck_cost < 5 and (not output or "&&" in step["check"]):
            _, trace = self.space.run("set -x; " + step["check"], timeout=self.cfg["check_timeout"])
        step["score"], step["aim"] = self.how_far(output, trace, reached), {}
        if code and not output and trace:
            # `grep -q` and `test` fail without a word; the shell's trace shows which part failed and with what values
            output = "the check printed nothing; the last command below is the one that failed:\n" + "\n".join(trace.splitlines()[-8:])
            words, step["aim"] = plainly(trace, self.space.root)
            output += words
            for command in searched(step["check"])[:3]:
                _, printed = self.space.run(command, timeout=self.cfg["check_timeout"], explain=True)
                output += f"\nThe command `{command}` printed:\n{clip(printed, 500) or '(nothing)'}"
        step["last_check"] = f"exit {code}\n{clip(output, 1800)}"
        if restored:
            step["last_check"] += f"\n(note: {', '.join(restored)} belongs to the check; your change to it was undone)"
        return code == 0

    def how_far(self, output, trace, reached):
        """How far a failing check got: parts of the command, tests passed, line of the test script. More is closer.

        Only places the model cannot write to count: a line number in its own file says nothing.
        """
        line = 0
        try:
            for row in reached.read_text().splitlines():
                name, _, number = row.partition("\t")
                path = Path(name) if name.startswith("/") else self.space.root / name
                if name == "<string>" or path.is_relative_to(self.space.root) and str(path.relative_to(self.space.root)) in self.space.protected:
                    line = int(number)
        except (OSError, ValueError):
            pass
        return [len(re.findall(r"^\++ ", trace, re.M)), sum(int(n) for n in re.findall(r"\b(\d+) passed", output)), line]

    def finish(self, step, how):
        step["status"], step["cost"] = "done", self.recheck_cost
        step["prints"] = []
        for command in searched(step["check"])[:2] if self.recheck_cost < 5 else []:       # a later step often needs the result
            code, output = self.space.run(command, timeout=self.cfg["check_timeout"])
            if not code and output.strip():
                step["prints"].append(f"`{command}` prints: {clip(' / '.join(output.strip().splitlines()), 160)}")
        shutil.rmtree(self.snapshot(step), ignore_errors=True)
        shutil.rmtree(self.snapshot(step, "-best"), ignore_errors=True)
        for other in self.state["steps"]:
            other.pop("saved", None)          # the finished work belongs in every later "as it was"
        self.store.log("step_done", step=step["id"], how=how, attempts=step["attempts"], turns=step["turns"])
        self.store.save()

    # ---- the model ------------------------------------------------------------------------------------------------
    def ask(self, messages, schema, temperature, seed, tokens=0, stops=()):
        """One reply. Waits out a dead server (the supervisor restarts it) instead of failing the task."""
        key, room = self.kept.key(messages), tokens or self.cfg["reply_tokens"]
        whole = self.kept.whole(key)
        if whole:
            self.store.log("reply_reused", chars=len(whole["whole"]))
            return Reply(text=whole["whole"], finish=whole["finish"])
        goes_on = not schema and not self.cfg["think"]        # a forced format or a thought cannot be taken up in the middle
        while True:
            half = self.kept.half(key) if goes_on else ""
            if len(half) > 5 * room:                  # as long as a reply may be, in pieces
                self.kept.complete(key, Reply(cut="length"))
                return Reply(text=half, cut="length")
            opening = messages[-1]["content"] if messages and messages[-1]["role"] == "assistant" else ""
            asked = messages[:len(messages) - bool(opening)] + [{"role": "assistant", "content": opening + half}] if half else messages
            if half:
                self.store.log("reply_continued", chars=len(half))
            try:
                reply = self.client.chat(asked, schema if self.cfg["constrain"] else None, max(200, room - len(half) // 4) if half else room, temperature, seed, stops,
                                         half, (lambda text, now=False: self.kept.grow(key, text, now)) if goes_on else (lambda text, now=False: None))
            except ServerDown as error:
                self.failures = 1 if goes_on and self.kept.longer(key, half) else self.failures + 1       # it does get somewhere
                self.store.log("server_error", n=self.failures, error=str(error)[:300])
                wait = min(30, 2 ** min(self.failures, 5))
                # `sick` asks the supervisor to restart the server: alive but failing every request counts as dead
                until = time.monotonic() + wait
                while time.monotonic() < until:
                    self.client.beat(wait + 10, "sick" if self.failures >= 3 else "wait")
                    time.sleep(0.5)
                if self.failures >= 8 and self.client.healthy():
                    return self.no_reply()
                continue
            self.store.transcript(messages, model=self.client.model, thinking=reply.thinking, reply=reply.text, cut=reply.cut, temperature=round(temperature, 2), seed=seed)
            if reply.cut == "first-token":
                self.failures += 1
                self.client.first_token_s = min(1800, self.client.first_token_s * 2)      # a slow machine, or a hang
                self.store.log("no_first_token", n=self.failures, next_wait_s=self.client.first_token_s)
                if self.failures >= 3:
                    self.client.beat(60, "sick")
                    time.sleep(1)
                if self.failures >= 8:
                    return self.no_reply()
                continue
            self.failures = 0
            added, begin = reply.text[len(half):], bare(half)[:30]
            if len(begin) > 12 and bare(added).startswith(begin):         # a server that does not go on, but starts again
                reply.text = added
            self.kept.complete(key, reply)
            return reply

    def no_reply(self):
        """The server is up, but fails on this request every time. Then it counts as an empty reply, so that the next request is another one."""
        self.store.log("request_given_up", n=self.failures)
        self.failures = 0
        return Reply(text="", cut="server")

    # ---- the brief: everything a fresh conversation needs, bounded ---------------------------------------------------
    def brief(self, step, way=""):
        def build(ledger, budget):
            steps = self.state["steps"]
            part = lambda share: int(budget * share)
            out = ["TASK\n" + clip(self.state["goal"], part(0.18), 0.3)]
            # Steps that come later are not shown: a small model starts on them and forgets the one it is in.
            rows = ["\n    ".join([f"[x] {s['id']}. {s['text'].splitlines()[0][:110]}", *s.get("prints", [])]) for s in steps if s["status"] in ("done", "settled")]
            if rows:
                out.append("ALREADY FINISHED (leave it as it is)\n" + "\n".join(rows[-8:]))
            out.append(f"YOUR STEP NOW ({step['id']})\n{clip(step['text'], part(0.12), 0.3)}\n"
                       f"CHECK: {step['check'] or 'none; use done when finished'}")
            if step["last_check"]:
                out.append("CHECK OUTPUT NOW\n" + clip(step["last_check"], part(0.12)))
            missing = [n for n in self.named(step) if not (self.space.root / n).exists()]
            if missing:
                out.append("STILL MISSING: " + ", ".join(missing))
            if self.state["notes"]:
                out.append("NOTES\n" + clip("\n".join("- " + n for n in self.state["notes"][-15:]), part(0.08)))
            out.append("FILES\n" + clip(self.space.listing(30), part(0.07), 0.2))
            sources = self.sources(step, part(0.26))
            if sources:
                out.append("CURRENT CONTENT OF THE FILES\n" + "\n".join(sources))
            if step["tried"]:
                out.append("EARLIER ATTEMPTS THAT DID NOT WORK\n" + clip("\n".join("- " + t for t in step["tried"][-4:]), part(0.08)))
            if ledger:
                out.append("DONE SO FAR IN THIS ATTEMPT\n" + clip("\n".join(ledger[-20:]), part(0.09)))
            if way == "command" and not ledger:
                out.append("This time do it with one shell command (cp, mv, mkdir, grep, sed, python3 ...).")
            out.append("Reply with your next action.")
            return "\n\n".join(out)
        return build

    def sources(self, step, room):
        """File contents for the brief: changed ones first, then those the step or its check names, then the small ones.

        A tiny model often edits a file it has not read. Showing the files costs less than hoping it looks.
        """
        words = set(re.findall(r"[\w./-]+", step["text"] + " " + step["check"]))
        rows = []
        for path in self.space.files(300):
            rel = str(path.relative_to(self.space.root))
            size = path.stat().st_size if path.exists() else 0
            if not 0 < size <= room or rel in self.state["protect"]:
                continue
            touched = step.get("touched", [])
            rank = (0, -touched.index(rel)) if rel in touched else (1, 0) if rel in words or path.name in words else (2, size)
            rows.append((rank, rel, path))
        out = []
        for rank, rel, path in sorted(rows, key=lambda row: row[:2]):
            try:
                body = path.read_text("utf-8")
            except (OSError, UnicodeError):
                continue                      # not text
            if len(body) + len(rel) + 40 > room:
                continue
            room -= len(body) + len(rel) + 40
            out.append(f"--- {rel}{' (part of the check: cannot be changed)' if rel in self.space.protected else ''}\n{body}")
        return out

    def seed(self, *parts):
        """Different in every turn and every run, yet the same when a turn is repeated after a crash."""
        return int(digest(self.state.get("seed", 0), *parts), 16) % 2**31

    def named(self, step):
        """The files the step itself talks about: those still missing, else those it may change."""
        names = re.findall(r"[\w-]+(?:[./][\w-]+)*\.[A-Za-z]\w{0,7}\b", step["text"])
        names = [n for n in dict.fromkeys(names) if n not in ("e.g", "i.e") and not self.unwritable(n)]
        missing = [n for n in names if not (self.space.root / n).exists()]
        # "Write demo.py using cart.py": demo.py stays the file to work on once it exists, and cart.py is finished work
        return missing or [n for n in step.get("creates", []) if n in names] or names

    def also(self, step, path):
        """What the other steps ask of the same file. Seen together it is written once; one by one, a 0.8B model cannot
        change a page it has written, or drops what an earlier step needed."""
        name = re.compile(rf"(?<![\w./-]){re.escape(path)}(?![\w/-])")
        rows = [f"- {'keep' if s['status'] in ('done', 'settled') else 'also'}: {s['text'].splitlines()[0][:200]}"
                for s in self.state["steps"] if s is not step and (name.search(s["text"]) or name.search(s["check"]))]
        return f"OTHER WISHES FOR {path}\n" + "\n".join(rows[:6]) if rows else ""

    def ends(self, prompt):
        """Where a reply starts to copy its prompt. A small model goes on after its file with the next one it was shown, or adds
        the lines of the test, which then fail as soon as the file is imported.

        Copying can be the job ("merge these files"). So such a reply runs on until it is longer than everything there was to
        copy, it is tried whole, and only when the check refuses it is it tried without the copied part (`shorter`).
        """
        shown = re.findall(r"^--- (?:[^\n(]+?)(?= \(part of|$)", prompt, re.M)
        for rel in self.space.protected:
            if rel.endswith(".py") and (self.space.root / rel).is_file():
                text = (self.space.root / rel).read_text("utf-8", "replace")
                shown += [line[:60] for line in re.findall(r"^(?:assert\b|from \w+ import|def test_|class Test).{8,}", text, re.M)[:40]]
        files = re.search(r"^(?:CURRENT CONTENT OF THE )?FILES\n(.*?)(?=\n\n[A-Z][A-Z ]{6,}\n|\Z)", prompt, re.M | re.S)
        self.copied = ["\n" + head for head in shown]
        return {**{head: ("copying", 400 + len(files.group(1) if files else prompt)) for head in self.copied},
                **{"\n" + words: ("echo", 0) for words in ("It is right when this command succeeds:", "CHECK OUTPUT NOW", "Reply with your next action.")}}

    def shorter(self, text):
        """The text without what was copied from the prompt after it; '' if nothing was."""
        at = min((text.index(mark) for mark in self.copied if mark in text), default=0)
        return text[:at].rstrip("\n") + "\n" if at and text[:at].strip() else ""

    def job(self, step, last, path=""):
        """The user message of a prompt without conversation: files, what to do, how it fails now, one request."""
        room = int((self.cfg["ctx"] - self.cfg["reply_tokens"] - 256) * 2.6)
        files = "\n".join(self.sources(step, int(room * 0.5)))
        out = ["TASK\n" + clip(self.state["goal"], int(room * 0.12), 0.3), "FILES\n" + (files or "(none yet)"),
               "WHAT TO DO\n" + clip(step["text"], int(room * 0.12), 0.3)]
        prints = [line for s in self.state["steps"] for line in s.get("prints", [])]
        if prints:
            out.insert(2, "RESULTS SO FAR\n" + clip("\n".join(prints[-6:]), int(room * 0.08)))
        if path and self.also(step, path):
            out.append(self.also(step, path))
        if self.state["notes"]:
            out.insert(1, "NOTES\n" + clip("\n".join("- " + n for n in self.state["notes"][-15:]), int(room * 0.06)))
        if step["check"]:
            out.append(f"It is right when this command succeeds: {step['check']}\nNow it fails:\n{clip(step['last_check'], int(room * 0.1))}")
        return "\n\n".join([*out, last])

    # ---- one attempt ------------------------------------------------------------------------------------------------
    def attempt(self, step):
        """Work on a step in a fresh conversation. Returns 'done' or the reason to start over."""
        cfg, step["attempts"] = self.cfg, step["attempts"] + 1
        step["status"], step["since"] = "active", step["turns"]
        self.store.save()
        self.store.log("attempt", step=step["id"], n=step["attempts"])
        long_files = self.space.long_files()
        tools = "\n".join(f"- {name}({', '.join(args.split())}): {what}" for name, (args, what) in actions.TOOLS.items()
                          if (name != "done" or not step["check"]) and (name != "edit_lines" or long_files) and (name != "delete" or re.search(NOT_THERE, step["check"])))
        # Retries do not only repeat, they change the way: the files the step names, a shell command, then anything goes.
        way = ("named", "named", "command", "free")[step.get("fails", 0) % 4]
        talk = Conversation(SYSTEM.format(tools=tools), self.brief(step, way), cfg["ctx"], cfg["reply_tokens"])
        # The first try acts at once. A retry first says in plain text what is wrong, in one bounded reply.
        thought = 240
        if step["tried"]:                      # not after a crash: then nothing has failed yet
            talk.add([self.diagnose(step, 0.4, step["attempts"]), "Now act on that. Reply with one JSON object for one tool."],
                     "said what is wrong")
        heat = min(1.0, cfg["temperature"] + 0.2 * ((step["attempts"] - 1) % 5))
        seen_states, seen_checks = {self.space.fingerprint()}, {digest(steady(step["last_check"]))}
        results, idle, strikes, bad, looks, denied = {}, 0, 0, 0, 0, set()
        progress, acted, off_limits, same = False, False, False, ""
        earlier, refusals = "", 0
        state_now = next(iter(seen_states))

        for turn in range(1, cfg["attempt_turns"] + 1):
            if time.time() > cfg["deadline"]:
                return "out of time"
            packed = talk.compact()
            if packed:
                self.store.log("compact", step=step["id"], **packed)
            allowed = self.offered(step, denied | (set() if long_files else {"edit_lines"}), idle, progress, acted)
            aim = step.get("aim") or {}
            gone = aim.get("gone", "")
            if gone:                              # a 0.8B model writes new text into a file that must go, or copies it there again
                refusals = refusals + 1 if gone == earlier else 0
                allowed = ["delete", "run"] if not refusals else ["delete"]     # first the chance to move it elsewhere
            else:
                allowed = ["run"] if way == "command" and "run" in allowed else [t for t in allowed if t != "delete"]
            earlier = gone
            try:
                focus = self.named(step) if way == "named" else []
                focus = [p for p in focus if p != same] or focus       # it had nothing new for that file: the next one
                if aim.get("file") and not self.unwritable(aim["file"]):
                    focus = [aim["file"]]                              # the check names the file that lacks something
                paths = focus or (self.writable(step) if off_limits else None)
                reply = self.ask(talk.messages(), actions.schema(allowed, thought, long_files, paths, gone), min(1.2, heat + 0.25 * bad + 0.1 * min(idle, 4)),
                                 self.seed(step["id"], step["attempts"], turn, bad))
            except ContextOverflow as error:
                talk.ratio = max(1.2, talk.ratio * 0.7)       # the estimate was too kind for this text
                self.store.log("overflow", error=str(error)[:200], **(talk.compact(force=True) or {}))
                bad += 1
                if bad >= 6:
                    return "the prompt did not fit"
                continue
            talk.learn(reply.usage)
            self.state["turns"] += 1
            step["turns"] += 1
            why = reply.cut or ("length" if reply.finish == "length" else "")
            action, problem = actions.parse(reply.text, bool(why))
            if why == "repetition":                            # salvaged text would be the loop itself
                action, problem = None, "repetition"
            if action and action["tool"] not in allowed:       # only possible when the server ignores the schema
                action, problem = None, f"{action['tool']} is not available this turn; use {', '.join(allowed)}"
            row = dict(step=step["id"], attempt=step["attempts"], turn=turn, s=round(reply.seconds, 1), first_s=round(reply.first_token_s, 1),
                       tokens=reply.usage.get("completion_tokens"), prompt=reply.usage.get("prompt_tokens"), cut=why)
            if not action:
                bad += 1
                self.store.log("no_action", problem=problem, text=reply.text[-300:], thinking=len(reply.thinking), **row)
                if bad >= 4:
                    return f"no usable action {bad} times in a row ({problem})"
                message = NUDGE.get(why) or f"Nothing ran: {problem}. Reply with one JSON object for one tool."
                if why == "thinking" and reply.thinking.strip():       # as little-coder does: what it thought is not lost
                    message = f"You have thought enough:\n{reply.thinking.strip()[-700:]}\n\nDecide now. Do not think further; reply with the one action that follows from this."
                if why != "stall":
                    # keep a stub, never the bad text: a small model copies what it sees itself say
                    talk.add(['{"thought":"(stopped)"}', message], f"turn {turn}: no action ({problem})")
                continue
            said = [json.dumps({k: v for k, v in action.items() if k != "partial"}, ensure_ascii=False)]
            if action["tool"] in actions.WRITES and "content" not in action:
                refused = off_limits = self.unwritable(action["path"])
                if not refused:
                    said.append(BODY[action["tool"]].format(**action) + " Reply with one ``` code block and nothing else.")
                    start = "" if cfg["think"] else actions.opening(action["path"])
                    fresh = action["tool"] == "write_file"
                    reply = self.written(step, action["path"], start, min(1.2, heat + 0.1 * min(idle, 4)), self.seed(step["id"], step["attempts"], turn, "body")) \
                        if fresh else self.content(talk, said, start, min(1.2, heat + 0.1 * min(idle, 4)), self.seed(step["id"], step["attempts"], turn, "body"))
                    row["s"] = round(row["s"] + reply.seconds, 1)
                    row["tokens"] = (row["tokens"] or 0) + (reply.usage.get("completion_tokens") or 0)
                    row["cut"] = why = reply.cut or ("length" if reply.finish == "length" else "")
                    text, partial = actions.body(reply.text, bool(why), start)
                    if why in RAN_ON and self.shorter(text):
                        text, partial, why = self.shorter(text), False, ""
                    if why in ("repetition", "echo") or not text.strip():
                        bad += 1
                        self.store.log("no_action", problem="no usable content", text=reply.text[-300:], **row)
                        talk.add([said[0], NUDGE.get(why) or "Nothing was written: the content was empty."], f"turn {turn}: no content for {action['path']}")
                        if bad >= 4:
                            return "no usable file content"
                        continue
                    action["content"], action["partial"] = actions.unescaped(action["path"], text), partial
                    said.append(f"```\n{text}```")
                else:
                    action["content"] = ""
            bad, denied = 0, set()

            tool, brief_call, again = action["tool"], self.describe(action), False
            key = digest(tool, action.get("content", ""), action.get("from_line", ""), *[action.get(a, "") for a in actions.TOOLS[tool][0].split()])
            if tool == "done":
                ok, result = True, "The check decides."
            elif tool == "note":
                fact = " ".join(action["text"].split())[:200]
                ok, new = True, fact and fact not in self.state["notes"]
                if new:
                    self.state["notes"] = (self.state["notes"] + [fact])[-30:]
                result = "Noted. Now act." if new else "Already noted. Now act."
            elif results.get(key, ("",))[0] == state_now and tool == "write_file" and len(said) == 3 and step["check"] and self.recheck_cost < 10:
                again, ok, result = True, True, "you wrote exactly the same content again, and it does not pass"
            elif results.get(key, ("",))[0] == state_now:
                # Same call, same files: it would give the same answer. Refuse, show the answer, take the tool away.
                strikes += 1
                ok, result = False, ("REFUSED: you already did exactly this and nothing changed since. Its result was:\n"
                                     + clip(results[key][1], 700) + "\nDo something different now.")
                denied = {tool} if tool != "run" or strikes >= 2 else set()
                self.store.log("repeat_refused", step=step["id"], call=brief_call, strikes=strikes)
            else:
                rel = None if off_limits or tool not in actions.WRITES else str(self.space.resolve(action["path"]).relative_to(self.space.root))
                ok, result = self.space.act(action)
                results[key] = (state_now, result)
                if rel and ok and "(+):\n" in result:
                    step["last_edit"] = f"in {rel}: " + clip(" / ".join(result.split("(+):\n")[1].split("\n")), 260)
                if rel and ok:
                    step["touched"] = ([t for t in step.get("touched", []) if t != rel] + [rel])[-6:]

            state_before, state_now = state_now, self.space.fingerprint()
            changed = state_now != state_before
            if changed and results.get(key):
                results[key] = (state_now, results[key][1]) if tool in actions.WRITES else results[key]
            looks = 0 if changed or tool in ("done", "note") else looks + 1

            passed = None
            if step["check"] and (changed or again or tool == "done" or (tool == "run" and ok)):
                passed = self.check(step)
                short = self.shorter(action["content"]) if tool == "write_file" and not passed and self.recheck_cost < 10 else ""
                if short:
                    target, score = self.space.resolve(action["path"]), step["score"]
                    target.write_text(short, "utf-8")
                    passed = self.check(step)
                    self.store.log("copied_part_left_out", step=step["id"], path=action["path"], check=passed, kept=passed or step["score"] > score)
                    if passed or step["score"] > score:
                        action["content"] = short
                        result = f"wrote {action['path']} ({len(short.splitlines())} lines); lines you had copied from other files were left out"
                        if len(said) == 3:
                            said[2] = f"```\n{short}```"
                    else:
                        target.write_text(action["content"], "utf-8")
                        passed = self.check(step)
                fails_the_old_way = passed is False and digest(steady(step["last_check"])) in seen_checks
                if fails_the_old_way and tool == "write_file" and len(said) == 3 and self.recheck_cost < 10 and (again or step["attempts"] > 1 or turn > 1):
                    rel = str(self.space.resolve(action["path"]).relative_to(self.space.root))
                    text, passed = self.other_versions(step, talk.system, start, action, seen_checks)
                    if text != action["content"]:
                        said[2] = f"```\n{text}```"
                        result = f"wrote {rel} ({len(text.splitlines())} lines)"
                state_now = self.space.fingerprint()
                changed = changed or state_now != state_before
            same = action.get("path", "") if tool == "write_file" and not changed else ""
            broken = self.broken_by(step) if changed else []
            if broken and passed:
                # Done, but at the cost of something finished: not done. If that keeps happening the checks may contradict
                # each other; then let it through, so that run() sees it and can say so.
                step["clashes"] = step.get("clashes", 0) + 1
                passed = step["clashes"] > 4
            farther = passed is False and not broken and changed and step["score"] > step["best"]
            worse = passed is False and changed and step["score"] < step["best"]
            if farther:
                step["best"], step["cleaned"] = step["score"], step["turns"]
                self.space.save(self.snapshot(step, "-best"))
                self.store.log("farther", step=step["id"], score=step["score"])
            self.store.log("turn", tool=tool, call=brief_call, ok=ok, changed=changed, check=passed, partial=bool(action.get("partial")), **row)
            if passed:
                return "done"
            if tool == "done" and not step["check"]:
                return "done"

            fresh_check = passed is False and digest(steady(step["last_check"])) not in seen_checks
            progress = state_now not in seen_states or fresh_check
            seen_states.add(state_now)
            if passed is False:
                seen_checks.add(digest(steady(step["last_check"])))
            idle = 0 if progress else idle + 1
            acted = acted or changed or tool == "run"

            message = f"RESULT: {clip(result, int(talk.budget() * 0.2))}"
            if passed is False:
                message += f"\n\nCHECK STILL FAILS ({step['check']}):\n{clip(step['last_check'], int(talk.budget() * 0.1))}"
                message += "\n\nThis got farther than before: keep it, and fix what is left." if farther else \
                           "\n\nThis is WORSE than an earlier version: the check now stops sooner." if worse else ""
            if broken:
                self.store.log("broke", step=step["id"], broken=[b["id"] for b in broken])
                message += "\n\nWARNING: this BROKE finished work. Repair it: " + "; ".join(f"step {b['id']} ({clip(b['text'], 80)}), check: {clip(b['check'], 160)}" for b in broken)
            if looks >= 4:
                denied |= {"read_file"}
                message += "\n\nYou have looked enough. Change something now: write or edit a file, or run a command that does the work."
            talk.add([*said, message],
                     f"turn {turn}: {brief_call} -> {'ok' if ok else 'failed'}: {' '.join(result.split())[:90]}")
            self.store.save()
            self.kept.turn_over()
            if strikes >= 4:
                return "it kept repeating the same actions"
            if idle >= cfg["stall_turns"]:
                return f"{idle} turns without any new result"
        return f"{cfg['attempt_turns']} turns were not enough"

    def written(self, step, path, start, temperature, seed):
        """The content of one file, from a prompt that holds nothing but the job."""
        messages = [{"role": "system", "content": WRITER}, {"role": "user", "content": self.job(step, f"Write the complete content of {path}." + self.lacks(step, path), path)}]
        try:
            return self.ask(messages + [{"role": "assistant", "content": start}] * bool(start), None, temperature, seed, stops=self.ends(messages[1]["content"]))
        except ContextOverflow as error:
            self.store.log("overflow", error=str(error)[:200])
            return Reply(finish="length")

    @staticmethod
    def lacks(step, path):
        aim = step.get("aim") or {}
        return f" The text {aim['text']} is missing in it: put it in, exactly like that." if aim.get("file") == path else ""

    def diagnose(self, step, temperature, seed):
        """One or two sentences on what is wrong, as plain text."""
        aim = step.get("aim") or {}
        if aim.get("file"):                    # known for certain: a small model would only guess something else
            return f"The file {aim['file']} does not contain the text {aim['text']}. It must be put in."
        messages = [{"role": "system", "content": FINDER}, {"role": "user", "content": self.job(step, QUESTION)}]
        try:
            reply = self.ask(messages, None, temperature, seed, tokens=140)
        except ContextOverflow:
            return "(no answer)"
        text = "" if reply.cut else re.sub(r"<think>.*?(</think>|$)", "", reply.text, flags=re.S).strip()
        self.store.log("diagnosis", step=step["id"], text=text[:300], cut=reply.cut, s=round(reply.seconds, 1))
        return text or "(no answer)"

    def unwritable(self, name):
        """Would this write be refused anyway? Then do not spend a reply on its content."""
        try:
            return str(self.space.resolve(name).relative_to(self.space.root)) in self.space.protected
        except ValueError:
            return True

    def writable(self, step):
        """Files a write may name: the existing ones that are not part of the check, and those the step talks about."""
        have = [str(p.relative_to(self.space.root)) for p in self.space.files(300)]
        named = re.findall(r"[\w-]+(?:[./][\w-]+)*\.\w{1,8}\b", step["text"] + " " + step["check"])
        return [p for p in dict.fromkeys([*named, *have]) if not self.unwritable(p)][:40] or None

    def content(self, talk, said, start, temperature, seed):
        """The second half of a write: the file as plain text, no JSON around it."""
        messages = talk.messages() + [{"role": ("assistant", "user")[n % 2], "content": text} for n, text in enumerate(said + [start] * bool(start))]
        try:
            return self.ask(messages, None, temperature, seed, stops=self.ends(messages[1]["content"]))
        except ContextOverflow as error:
            self.store.log("overflow", error=str(error)[:200])
            talk.ratio = max(1.2, talk.ratio * 0.7)
            talk.compact(force=True)
            return Reply(finish="length")

    @staticmethod
    def offered(step, denied, idle, progress, acted):
        """The tools this turn. What is left out cannot be sampled, so hesitation has nowhere to go.

        `done` and `note` are where a small model hides instead of acting. With a check, `done` has no use at all (the
        harness checks after every change); without one it needs some action first. `note` follows progress only.
        """
        out = [t for t in actions.TOOLS if t not in denied]
        if step["check"] or not acted:
            out.remove("done") if "done" in out else None
        if not progress:
            out.remove("note") if "note" in out else None
        if idle >= 3:                 # looking around has stopped paying: only tools that do something
            out = [t for t in out if t in actions.WRITES or t in ("run", "done")]
        return out

    @staticmethod
    def describe(action):
        main = action.get("command") or action.get("path") or action.get("text") or ""
        return f"{action['tool']} {' '.join(main.split())[:100]}".strip()

    def snapshot(self, step, kind=""):
        return self.store.dir / "snapshot" / f"step{step['id']}{kind}"

    def start_clean(self, step):
        """After a while without success, begin again from the files as they were: broken leftovers can trap a small model."""
        saved = self.store.dir / "set-aside" / f"step{step['id']}-turn{step['turns']}"
        files = self.space.back_to(self.snapshot(step), saved)
        step["touched"], step["best"] = [], None
        self.store.log("start_clean", step=step["id"], files=files[:20], kept_in=str(saved))

    def broken_by(self, step):
        """Finished steps whose checks fail now. Only the cheap ones are watched all the time; the end checks them all."""
        out = []
        for other in self.state["steps"]:
            if other["status"] == "done" and other["check"] and other.get("cost", 0) < 3 and other is not step:
                code, _ = self.space.run(other["check"], timeout=20)
                if code:
                    out.append(other)
        return out

    def other_versions(self, step, system, start, action, seen_checks):
        """The file just written fails its check. Draw other versions of the same file and let the check choose.

        In a conversation a small model copies its own last file. Asked afresh, knowing only the files and the failure, it
        gives real alternatives: say what is wrong, then write the file, at different temperatures.
        """
        focus = self.named(step)
        if step.get("creates") and focus and action["path"] not in [*focus, (step.get("aim") or {}).get("file")]:
            return action["content"], False    # finished work, or an input: other versions of it do not help this step
        path = self.space.resolve(action["path"])
        first, kept, tried, failure = action["content"], None, {action["content"]}, step["last_check"]
        best, doubles, aim = step["score"], 0, step.get("aim")
        # Small changes first: they are cheap. A 0.8B model can write the line that is missing, but not the whole page again with it.
        small, whole = 0 if len(action["content"].splitlines()) < 2 else 4 if (step.get("aim") or {}).get("file") else 12, self.cfg["versions"]
        for n in range(-small, whole):
            heat, seed = (0.4, 0.8, 0.6, 1.0)[n % 4] if n >= 0 else (0.4, 0.5, 0.9, 0.7)[n % 4], self.seed(step["id"], step["turns"], "v", n)
            if n < 0:
                reply = (self.with_line(step, action["path"], heat, seed) if (step.get("aim") or {}).get("file")
                         else self.one_line(step, action["path"], n, heat, seed))
                if not reply:
                    continue
            elif n % 2:                          # two ways to ask, because each model does better with a different one
                reply = self.written(step, action["path"], start, heat, seed)
            else:
                fresh = Conversation(system, self.brief(step), self.cfg["ctx"], self.cfg["reply_tokens"])
                asked = BODY["write_file"].format(**action) + self.lacks(step, action["path"]) + " Reply with one ``` code block and nothing else."
                asked = "\n\n".join(filter(None, [self.also(step, action["path"]), asked]))
                reply = self.content(fresh, [self.diagnose(step, heat, seed), asked], start, heat, seed)
            text, partial = (reply.text, False) if n < 0 else actions.body(reply.text, bool(reply.cut or reply.finish == "length"), start)
            text = actions.unescaped(action["path"], text)
            ran_on = (reply.cut or reply.finish) in RAN_ON and self.shorter(text)
            if ran_on:
                text, partial = ran_on, False
            if text in tried:
                doubles += n >= 0
                if doubles == 2:
                    break                      # it has no other idea; more draws would only cost time
                continue
            if partial or not text.strip() or reply.cut in ("repetition", "echo") and not ran_on:
                continue
            tried.add(text)
            step["draws"] = step.get("draws", 0) + (1 if n >= 0 else 0.25)
            path.write_text(text, "utf-8")
            passed = self.check(step)
            short = self.shorter(text) if not passed and n >= 0 else ""
            if short and short not in tried:                      # the check decides whether the copied part belongs there
                tried.add(short)
                whole_text, score = text, step["score"]
                path.write_text(short, "utf-8")
                passed = self.check(step)
                text = short
                if not passed and step["score"] < score:
                    text = whole_text
                    path.write_text(text, "utf-8")
                    self.check(step)
            self.store.log("version", step=step["id"], n=n + 1 if n >= 0 else "line", path=action["path"], check=passed, s=round(reply.seconds, 1))
            if passed:
                return text, True
            if step["score"] > best:           # the next ones are drawn from here
                kept, best, first, failure, aim = text, step["score"], text, step["last_check"], step["aim"]
                continue
            elif kept is None and step["score"] == best and digest(steady(step["last_check"])) not in seen_checks:
                kept = text                    # fails in a way not seen before: a better place to go on from
            path.write_text(first, "utf-8")    # every draw answers the same question
            step["last_check"], step["aim"] = failure, aim
        path.write_text(kept or first, "utf-8")
        self.check(step)
        return kept or first, False

    def with_line(self, step, name, heat, seed):
        """The file as it is plus what the check misses in it: the model gives the line, then the place. None if it cannot."""
        missing, path = (step.get("aim") or {}).get("text", ""), self.space.resolve(name)
        lines = path.read_text("utf-8", "replace").splitlines() if path.is_file() else []
        if (step.get("aim") or {}).get("file") != name or not 0 < len(lines) <= 150:
            return None
        start = actions.opening(name)
        about = f"{name}:\n{start}" + "\n".join(lines) + f"\n```\n\nTo do: {clip(step['text'], 600, 0.3)}\n\n"
        reply = self.small(about + f"One line is missing in {name}: a line that contains {missing}. Write that one line and nothing else.", start, heat, seed)
        new = [line for line in actions.body(reply.text, False, start)[0].splitlines() if line.strip() and line not in lines]
        if not 0 < len(new) <= 3 or missing.lower() not in "\n".join(new).lower():
            return None
        shape = {"type": "object", "properties": {"after": {"type": "integer", "minimum": 0, "maximum": len(lines)}}, "required": ["after"], "additionalProperties": False}
        place = self.small(f"{name} with line numbers:\n" + "\n".join(f"{n}: {line}" for n, line in enumerate(lines, 1)) + "\n\nThis will be added:\n" + "\n".join(new)
                           + '\n\nAfter which line number does it belong? Reply with {"after": number}.', "", 0.2, seed, shape)
        at = (actions._first_object(place.text) or {}).get("after")
        at = min(max(at, 0), len(lines)) if isinstance(at, int) else len(lines)
        text = "\n".join(lines[:at] + new + lines[at:]) + "\n"
        return None if name.endswith(".py") and not actions.compiles(text) else Reply(text=text, seconds=reply.seconds + place.seconds)

    def one_line(self, step, name, n, heat, seed):
        """The file with one line changed. Two seconds instead of twelve, and nothing else can get lost on the way.

        Every second time the model says which line is wrong; it is often mistaken, so in between each line gets its turn.
        """
        path = self.space.resolve(name)
        lines = path.read_text("utf-8", "replace").splitlines() if path.is_file() else []
        full = [n for n, line in enumerate(lines, 1) if line.strip()]
        if not full or len(lines) > 80:
            return None
        about = ""
        for rel in [rel for rel in sorted(self.space.protected) if rel in step["check"]][:2]:
            try:
                about += f"--- {rel}\n{clip((self.space.root / rel).read_text('utf-8'), 1500)}\n"
            except (OSError, UnicodeError):
                pass
        about += (f"To do: {clip(step['text'], 600, 0.3)}\n\nNow this fails: {clip(step['check'], 300)}\n{clip(step['last_check'], 900, 0.2)}\n\n{name} with line numbers:\n"
                  + "\n".join(f"{n}: {line}" for n, line in enumerate(lines, 1)) + "\n\n")
        spent = 0.0
        if n % 2:
            step["line"] = step.get("line", -1) + 1
            at = full[step["line"] % len(full)]
        else:
            shape = {"type": "object", "properties": {"line": {"type": "integer", "enum": full}}, "required": ["line"], "additionalProperties": False}
            reply = self.small(about + f'One line of {name} is wrong. Which line number? Reply with {{"line": number}}.', "", heat, seed, shape)
            at, spent = (actions._first_object(reply.text) or {}).get("line"), reply.seconds
            if at not in full:
                return None
        old = lines[at - 1]
        indent = old[:len(old) - len(old.lstrip())]
        start = actions.opening(name) + indent
        reply = self.small(about + f"Line {at} is wrong:\n{old}\n\nWrite what line {at} must be instead. Reply with that one line only.", start, heat, seed)
        answer = reply.text.removeprefix(actions.opening(name)).strip("\n").split("```")[0].rstrip().split("\n")
        new, more = answer[0].strip(), 1
        if new == old.strip() and 1 < len(answer) <= 4:        # "def greet(name):" and then the next line, corrected
            new, more = "\n".join([new, *answer[1:]]), len(answer)
        text = "\n".join([*lines[:at - 1], indent + new, *lines[at - 1 + more:]]) + "\n"
        return Reply(text=text, seconds=spent + reply.seconds) if new else None

    def small(self, prompt, start, heat, seed, shape=None):
        """A question with an answer of one line."""
        messages = [{"role": "system", "content": "You edit files one line at a time."}, {"role": "user", "content": prompt}, *([{"role": "assistant", "content": start}] if start else [])]
        try:
            return self.ask(messages, shape, heat, seed, tokens=80)
        except ContextOverflow:
            return Reply(finish="length")

    # ---- planning: only when the assignment has no steps or no checks ----------------------------------------------------
    def structured(self, prompt, schema, tries=5):
        for n in range(tries):
            messages = [{"role": "system", "content": "You plan work precisely. Reply with JSON only."}, {"role": "user", "content": prompt}]
            try:
                reply = self.ask(messages, schema, min(1.0, 0.2 + 0.2 * n), n + 1)
            except ContextOverflow:
                prompt = clip(prompt, len(prompt) // 2, 0.3)
                continue
            value = actions._first_object(reply.text)
            if value:
                yield value

    def plan(self, ask=True):
        """A goal without steps becomes 1-6 steps, one per file. If the model cannot plan, the goal itself is the one step.

        The model only says which file, what to do and which words must be in it. The commands are written here: asked for
        shell commands, a 1.7B model checked `index.html` for a page it had called `tea.html`.
        """
        text = {"type": "string", "minLength": 5, "maxLength": 300}
        item = {"type": "object", "properties": {"asked": {"type": "string", "minLength": 3, "maxLength": 80}, "file": {"type": "string", "minLength": 3, "maxLength": 80}, "do": {**text, "minLength": 20}, "contains": WORDS},
                "required": ["asked", "file", "do", "contains"], "additionalProperties": False}
        shape = {"type": "object", "properties": {"steps": {"type": "array", "items": item, "minItems": 1, "maxItems": 6}},
                 "required": ["steps"], "additionalProperties": False}
        about = f"TASK\n{clip(self.state['goal'], 6000, 0.3)}\n\nFILES NOW\n{self.space.listing(40)}\n\n"
        rest = ("`do` says exactly what to put in it, and `contains` is one or two short words that will surely be in the finished file "
                "and are not in it now. A file that the task only reads gets no step. No steps for planning.")
        # Neither question finds everything: the first forgets the script whose result is asked for, the second a page's
        # stylesheet. The plan with more files is the more complete one.
        steps = {}
        for prompt in (about + "Which files must be written or changed to do this task? Give one step for each file, in the order to make "
                       "them, as few as possible. `asked` is the thing in the words of the task, `file` is its name, " + rest,
                       about + "Go through the task from its first word to its last. For every thing it asks to make or change (a script, a "
                       "page, a result, a document, a test), give one step: `asked` is that thing in the words of the task, `file` is the "
                       "file it goes in. A script and the result it saves are two things. " + rest):
            found = {}
            for value in self.structured(prompt, shape, 2) if ask else ():
                found = self.planned(value.get("steps") or [])
                if found:
                    break
            new = [n for n in found if not (self.space.root / n).is_file()]
            if len(new) > len([n for n in steps if not (self.space.root / n).is_file()]) or not steps:
                steps = found
        for name in [n for n in steps if (self.space.root / n).is_file()]:
            if len(steps) > 1 and self.only_read(name):       # an input is not a thing to write
                self.store.log("input_file", path=name)
                del steps[name]
        for n, (do, check) in enumerate(list(steps.values()) or [[self.state["goal"], ""]], 1):
            usable = bool(check) and not judge(self.space, check)
            self.store.add_step(n, do, check if usable else "", "model" if usable else "")
        self.store.log("plan", steps=[row[0] for row in steps.values()], fallback=not steps)
        self.store.save()

    @staticmethod
    def planned(rows):
        """{file: [what to do, check]}; the same file twice is one step."""
        steps = {}
        for row in rows:
            if isinstance(row, str):                # a server without schemas: plain sentences
                row = {"file": "", "do": row}
            if isinstance(row, dict) and str(row.get("do", "")).strip():
                name, do = str(row.get("file") or "").strip().lstrip("/"), str(row["do"]).strip()
                if name and name not in do:
                    do = f"Write {name}: {do}"
                if name in steps and name:
                    if do not in steps[name][0]:
                        steps[name][0] += "\nAlso: " + do
                else:
                    steps[name or do] = [do, contains(name, row.get("contains"))]
        return steps

    def only_read(self, name):
        """Is this existing file just an input? Asked in two ways; one 'change' is enough to keep its step."""
        shape = {"type": "object", "properties": {"answer": {"type": "string", "enum": ["change", "read"]}}, "required": ["answer"], "additionalProperties": False}
        about = f"TASK\n{clip(self.state['goal'], 3000, 0.3)}\n\nThe file {name} exists already. "
        for question in (f"Does the task ask to change what is in {name}, or only to read it and write the result somewhere else? Answer change or read.",
                         f"When the task is done, must {name} be different from now (change), or exactly the same as now (read)?"):
            if next(self.structured(about + question, shape, 1), {}).get("answer") != "read":
                return False
        return True

    def make_check(self, step):
        """A check the model proposes counts only if it runs and fails now: one that already passes proves nothing."""
        name = {"type": "string", "minLength": 3, "maxLength": 80}
        words = {"type": "object", "properties": {"file": name, "contains": WORDS}, "required": ["file", "contains"], "additionalProperties": False}
        command = {"type": "object", "properties": {"file": name, "check": {"type": "string", "minLength": 3, "maxLength": 300}},
                   "required": ["file", "check"], "additionalProperties": False}
        # What the step asks for by name is required by the harness, whatever the model proposes: a 1.7B model asked to write the.py
        # that counts words in story.txt proposed `test ! -e story.txt`, and then deleted the story.
        made, needs = self.makes(step)
        if needs and (step.get("rejected_checks") or not made):       # its own words failed for a whole round, or there are no words to look for
            return self.settled_check(step, needs, "file")
        have = [] if made else self.named(step)
        if made or have:
            words["properties"]["file"] = {"type": "string", "enum": [made] if made else have}
        about = f"TASK\n{clip(self.state['goal'], 3000, 0.3)}\n\nSTEP\n{step['text']}\n\nFILES NOW\n{self.space.listing(40)}\n\n"
        easy = about + ("Which file does this step write or change, and which one or two short words will surely be in it when the step is "
                        "done, and are not in it now?")
        hard = about + ("Write one shell command that exits 0 only when this step is done, and fails now. Name the main file the step "
                        "produces or changes. The command must only look at or run the result, never create it. Examples: "
                        "`grep -q 'def add' calc.py`, `python3 hello.py | grep -qi hello`, `test ! -e old.txt`.")
        rejected = step.get("rejected_checks", [])
        step["asked"] = step.get("asked", 0) + 1              # saved first, for the same reason as in run()
        self.store.save()
        for prompt, shape, tries in ((easy, words, 2), (hard, command, 4)) if step["asked"] <= 3 else ():
            for value in self.structured(prompt + "".join(f"\nNot this one: {c}" for c in rejected[-4:]), shape, tries):
                check = str(value.get("check") or "").strip().strip("`") or contains(str(value.get("file") or "").strip(), value.get("contains"))
                gone = [n for n in wants_gone(check, self.space.root) if not may_go(step["text"], n)]
                reason = ("it says nothing" if not check else f"it wants {gone[0]} gone, and the step does not ask for that" if gone
                          else "it looks at the assignment, not at the work" if re.search(r"(?<![\w/.-])TASK\.md\b", check) and "TASK.md" not in step["text"]
                          else judge(self.space, check))
                self.store.log("check_proposed", step=step["id"], check=check, rejected=reason)
                if not reason:
                    step["rejected_checks"] = rejected
                    alone = check if not re.search(r"\|\||;|\n", check) else f"( {check} )"
                    return self.settled_check(step, check if not needs or made in check else f"{needs} && {alone}", "model")
                rejected.append(check)
        step["rejected_checks"] = rejected
        self.settled_check(step, needs, "file" if needs else "none")

    def settled_check(self, step, check, source):
        step["check"], step["check_from"], step["asked"] = check, source, 0 if check else step.get("asked", 0)
        self.store.save()

    def makes(self, step):
        """(file, command): the first thing the step names that is not there yet, and the command that proves it is. A folder, or files to delete: no file name."""
        names = [n for n in dict.fromkeys(re.findall(FILE, step["text"])) if n not in ("e.g", "i.e") and not self.unwritable(n)]
        new = [n for n in step.get("creates", [n for n in names if not (self.space.root / n).exists()]) if not may_go(step["text"], n)]
        empty = re.search(r"\bempty\b", step["text"], re.I)
        gone = [f"test ! -e {shlex.quote(n)}" for n in to_delete(step["text"]) if n not in new]
        if new or gone:
            return new[0] if new else "", " && ".join([f"test -{'e' if empty else 's'} {shlex.quote(n)}" for n in new[:1]] + gone)
        found = re.search(r"\bnew (?:folder|directory) (?:called |named )?[`'\"]?([\w-][\w/-]*)|\b(?:folder|directory) (?:called|named) [`'\"]?([\w-][\w/-]*)", step["text"], re.I)
        folder = (found.group(1) or found.group(2)).rstrip("/") if found else ""
        if not folder or folder.lower() in NO_NAME or step.get("folder") != folder and (self.space.root / folder).exists():
            return "", ""
        step["folder"] = folder                       # still the thing to make once it exists
        filled = re.search(r"\b(cop(y|ies)|mov(e|es)|put|save|collect)\b", step["text"], re.I) and not empty
        name = shlex.quote(folder)
        return "", f'test -n "$(ls {name}/)"' if filled else f"test -d {name}"

    # ---- the whole task ----------------------------------------------------------------------------------------------
    def run(self):
        """Until every check passes together, or the time is up. Returns the final status."""
        cfg, state = self.cfg, self.state
        self.space.protect([s["check"] for s in state["steps"] if s["check_from"] == "user"], state["protect"])
        if not (self.store.dir / "original" / "list.json").exists():
            self.space.save(self.store.dir / "original")       # stays: whatever the model does to a file of yours can be undone
        if not state["steps"]:
            state["plans"] = state.get("plans", 0) + 1       # counted before the work: a worker that is killed halfway must not start over for ever
            self.store.save()
            self.plan(state["plans"] <= 3)
        skip = self.store.dir / "skip"
        if skip.exists():                         # the supervisor: the worker crashed on this step every time
            skip.unlink()
            if all(s["status"] in ("done", "settled") for s in state["steps"]):       # all that was left is the last look at the checks
                state["why"] = "the worker crashed on the last round of checks again and again, so that round was left out"
                return self.close("finished")
            for step in sorted((s for s in state["steps"] if s["status"] not in ("done", "settled")), key=lambda s: s["status"] != "active")[:1]:
                self.settle(step, "the worker crashed on it again and again")
        while True:
            open_steps = [s for s in state["steps"] if s["status"] not in ("done", "settled")]
            if not open_steps:
                broken = []
                for s in state["steps"]:
                    passes = not s["check"] or self.check(s)
                    if s["status"] == "settled":          # it had its chance; later work may have repaired it
                        s["status"] = "done" if passes and s["check"] else "settled"
                    elif not passes and cfg["effort"] and s.get("regressed", 0) >= 3:
                        self.settle(s, "other steps keep breaking it")
                    elif not passes:
                        broken.append(s)
                if not broken:
                    state.pop("why", None)
                    return self.close("finished" if any(s["status"] == "settled" for s in state["steps"]) else "done")
                for step in broken:               # a later step undid an earlier one
                    step["status"] = "todo"
                    step["regressed"] = step.get("regressed", 0) + 1
                    self.store.log("regressed", step=step["id"])
                if max(s.get("regressed", 0) for s in broken) >= 5 and not state.get("why"):
                    # Finished five times and broken again by the others each time. Perhaps no amount of work satisfies both.
                    # That is for a person to decide, so it is reported in the status, and the work goes on.
                    state["why"] = ("checks contradict each other: finishing the other steps keeps breaking step "
                                    + ", ".join(str(s["id"]) for s in broken))
                    self.store.log("contradiction", why=state["why"])
                self.store.save()
                continue
            over = time.time() > cfg["deadline"]
            passing = [s for s in open_steps if s["check"] and self.check(s)] if over else []
            if passing:                           # the clock ran out between the work and its check
                for step in passing:
                    self.finish(step, "check")
                continue
            if over or (cfg["max_attempts"] and all(s["attempts"] >= cfg["max_attempts"] for s in open_steps)):
                return self.close("incomplete")
            # In order, but a step that has used up its round waits while the others get theirs.
            step = min(open_steps, key=lambda s: (s["turns"] // cfg["round_turns"], s["id"]))
            if not step["check"] and step["check_from"] != "none":
                self.make_check(step)
            if step["check"] and self.check(step):
                self.finish(step, "already passing" if not step["turns"] else "check")
                continue
            if self.spent(step):                  # also here: a worker that is killed again and again never reaches the end of an attempt
                self.settle(step, f"{step['turns']} turns, {step['attempts']} attempts")
                continue
            if step["status"] == "active" and step["turns"] > step.get("since", 0):
                # The last attempt was cut off after it had done something, which was not enough: go another way, or the same thing happens again.
                step["fails"] = step.get("fails", 0) + 1
                self.store.log("interrupted_attempt", step=step["id"], n=step["attempts"])
            if step["turns"] - step.get("cleaned", 0) >= cfg["clean_turns"]:
                step["cleaned"] = step["turns"]
                self.start_clean(step)
                self.check(step) if step["check"] else None
            if not step.get("best"):
                step["best"] = step.get("score") or [0, 0, 0]
                shutil.rmtree(self.snapshot(step, "-best"), ignore_errors=True)
            if step.get("saved") != step["id"]:
                self.space.save(self.snapshot(step))
                step["saved"] = step["id"]
            step.setdefault("began", self.space.fingerprint())
            step.setdefault("creates", [n for n in self.named(step) if not (self.space.root / n).exists()])
            try:
                outcome = self.attempt(step)
            except Exception as error:            # a mistake in the harness costs one attempt, never the task
                self.store.log("harness_error", step=step["id"], error=traceback.format_exc()[-1500:])
                outcome = f"an internal error ({type(error).__name__})"
            if outcome == "done":
                self.finish(step, "check" if step["check"] else "model's word")
                continue
            last = " | ".join(line for line in step["last_check"].splitlines()[-3:] if line.strip())
            edit = step.pop("last_edit", "")
            step["tried"] = (step["tried"] + [(f"this change was not enough: {edit}; " if edit else f"attempt {step['attempts']} ended because {outcome}; ")
                                              + f"the check then said: {last[:220]}"])[-6:]
            step["fails"] = step.get("fails", 0) + 1
            step["status"] = "todo"
            if self.broken_by(step):          # what was finished comes back; new files of this step stay
                files = self.space.back_to(self.snapshot(step), self.store.dir / "set-aside" / f"step{step['id']}-broke-turn{step['turns']}", new_files=False)
                self.store.log("finished_work_restored", step=step["id"], files=files[:20])
            if step["check"] and self.snapshot(step, "-best").exists():
                self.check(step)
                if step["score"] < step["best"]:       # the next attempt starts from the best there was, not from the last
                    files = self.space.back_to(self.snapshot(step, "-best"), self.store.dir / "set-aside" / f"step{step['id']}-worse-turn{step['turns']}")
                    self.store.log("back_to_best", step=step["id"], files=files[:20], score=step["best"], was=step["score"])
                    self.check(step)
            self.store.log("attempt_over", step=step["id"], n=step["attempts"], why=outcome)
            if self.spent(step):
                if not step["check"] or not self.check(step):
                    self.settle(step, f"{step['turns']} turns, {step.get('draws', 0):g} other versions")
                    continue
            if step["check_from"] == "model" and self.tries(step) - step.get("check_turn", 0) >= (cfg["effort"] or 30) // 3:
                step["check_turn"] = self.tries(step)
                step.setdefault("rejected_checks", []).append(step["check"])      # its own check may be the impossible part
                step["check"], step["check_from"], step["last_check"] = "", "", ""
            self.store.save()

    @staticmethod
    def tries(step):
        return max(step["turns"] + step.get("draws", 0), step["attempts"])

    def spent(self, step):
        """With an answer a step ends after `effort` tries. Without any it gets three times as long, and then ends too: nothing goes on for ever."""
        return bool(self.cfg["effort"]) and self.tries(step) >= self.cfg["effort"] * (1 if self.produced(step) else 3)

    def produced(self, step):
        """Is there an answer at all? The files the step names exist, and something is different from when it began."""
        missing = [n for n in [*self.named(step), *([step["folder"]] if step.get("folder") else [])] if not (self.space.root / n).exists()]
        return not missing and self.space.fingerprint() != step.get("began")

    def settle(self, step, why):
        """Enough: keep the best version and move on. It is reported as not passing, never as done."""
        step["status"], step["empty"] = "settled", not self.produced(step)
        for kind in ("", "-best"):
            shutil.rmtree(self.snapshot(step, kind), ignore_errors=True)
        for other in self.state["steps"]:
            other.pop("saved", None)
        self.store.log("settled", step=step["id"], why=why, empty=step["empty"])
        self.store.save()

    def close(self, status):
        self.state["status"] = status
        self.state["ended"] = time.time()
        self.store.log("end", status=status)
        self.store.save()
        return status
