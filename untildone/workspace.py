"""Files and commands. Nothing here can block forever, escape the folder by accident, or change a protected check file."""
import difflib
import fnmatch
import hashlib
import os
import json
import re
import shutil
import signal
import subprocess
import tempfile
import time
from pathlib import Path

from . import process

SKIP = {".git", ".untildone", "node_modules", "__pycache__", ".pytest_cache", ".venv", "venv", ".mypy_cache",
        ".ruff_cache", "target", "dist", "build", ".DS_Store"}
def unrooted(text):
    """`/workspace/x` is a habit from training data, not a real path: read it as this folder."""
    return text if Path("/workspace").exists() else re.sub(r"(?<![\w.~/-])/workspace(?=/|\s|$|[;&|\"')])", ".", text)


LONG = 5000            # characters; a longer file is read in pages and edited by line
TESTY = re.compile(r"(^|/)(tests?|specs?|check|verify)([^/]*$|/)|(_test|_spec|\.test|\.spec)\.\w+$", re.I)


def clip(text, limit, keep_tail=0.6):
    """Head and tail of a long output: errors come last, the command's own header comes first."""
    if len(text) <= limit:
        return text
    tail = int(limit * keep_tail)
    return f"{text[:limit - tail]}\n... [{len(text) - limit} characters left out] ...\n{text[-tail:]}"


def difference(before, after, limit=900):
    """What a write really changed. Small models drop the rest of a file, or write it back unchanged, without noticing."""
    if not before:
        return ""
    if before == after:
        return ". NOTHING CHANGED: the file already had exactly this content"
    rows = [r for r in difflib.unified_diff(before.splitlines(), after.splitlines(), lineterm="", n=0)
            if r[:1] in "+-" and r[:3] not in ("---", "+++") and r[1:].strip()]
    return "\nLines removed (-) and added (+):\n" + clip("\n".join(rows), limit) if rows else ""


class Workspace:
    def __init__(self, root, prefix=(), timeout=120, beat=lambda due, note="": None, on_child=lambda pid: None):
        self.root = Path(root).resolve()
        self.prefix, self.timeout, self.beat, self.on_child = list(prefix), timeout, beat, on_child
        self.protected = {}

    # ---- looking -------------------------------------------------------------------------------------------------
    def files(self, limit=4000):
        found = []
        for folder, dirs, names in os.walk(self.root):
            dirs[:] = sorted(d for d in dirs if d not in SKIP and not d.endswith(".egg-info"))
            for name in sorted(names):
                path = Path(folder) / name
                if name in SKIP or name.endswith(".pyc") or path.is_symlink():
                    continue
                found.append(path)
                if len(found) >= limit:
                    return found
        return found

    def folders(self, limit=2000):
        """Every folder, as relative names. An empty one made by mistake is as much a leftover as a file."""
        found = []
        for folder, dirs, _ in os.walk(self.root):
            dirs[:] = sorted(d for d in dirs if d not in SKIP and not d.endswith(".egg-info"))
            found += [str((Path(folder) / d).relative_to(self.root)) for d in dirs]
            if len(found) >= limit:
                break
        return found[:limit]

    def empty_folders(self):
        return [d for d in self.folders() if not any((self.root / d).iterdir())]

    def fingerprint(self):
        """The state of the work by content: rewriting a file with the same bytes is not progress."""
        digest = hashlib.sha256("\0".join(self.folders()).encode())
        for path in self.files():
            try:
                stat = path.stat()
                digest.update(str(path.relative_to(self.root)).encode() + b"\0")
                digest.update(path.read_bytes() if stat.st_size < 1_000_000 else f"{stat.st_size}:{stat.st_mtime_ns}".encode())
            except OSError:
                continue
        return digest.hexdigest()

    def listing(self, limit=40):
        files = self.files()
        rows = [f"{p.relative_to(self.root)} ({p.stat().st_size} bytes)" for p in files[:limit] if p.exists()]
        rows += [f"{d}/ (an empty FOLDER, not a file)" for d in self.empty_folders()[:10]]
        return "\n".join(rows + ([f"... and {len(files) - limit} more"] if len(files) > limit else [])) or "(empty)"

    # ---- snapshots -----------------------------------------------------------------------------------------------
    def save(self, where, limit=200_000_000):
        """A copy of the files as they are, taken when a step starts. Covers what shell commands change, too."""
        shutil.rmtree(where, ignore_errors=True)
        rows, total = {}, 0
        for path in self.files():
            rel, size = str(path.relative_to(self.root)), path.stat().st_size
            total += size
            rows[rel] = size <= 5_000_000 and total <= limit
            if rows[rel]:
                (where / "files" / rel).parent.mkdir(parents=True, exist_ok=True)
                shutil.copy2(path, where / "files" / rel)
        where.mkdir(parents=True, exist_ok=True)
        (where / "list.json").write_text(json.dumps({"files": rows, "folders": self.folders()}))           # written last: no list, no snapshot

    def changed_since(self, where):
        """Files of the snapshot that are different or gone now."""
        try:
            rows = json.loads((where / "list.json").read_text())["files"]
        except (OSError, ValueError):
            return []
        return [rel for rel, kept in sorted(rows.items()) if kept and not (
            (self.root / rel).is_file() and (self.root / rel).read_bytes() == (where / "files" / rel).read_bytes())]

    def back_to(self, where, aside, new_files=True):
        """Undo everything since the snapshot, keeping what is undone in `aside`. Returns the names."""
        try:
            saved = json.loads((where / "list.json").read_text())
            rows, folders = saved["files"], saved["folders"]
        except (OSError, ValueError):
            return []
        undone = []
        now = {str(p.relative_to(self.root)): p for p in self.files()}
        for rel in sorted(set(rows) | (set(now) if new_files and len(now) < 4000 else set())):
            path, copy = self.root / rel, where / "files" / rel
            if rel in rows and (not rows[rel] or (path.is_file() and path.read_bytes() == copy.read_bytes())):
                continue
            if path.is_file():
                (aside / rel).parent.mkdir(parents=True, exist_ok=True)
                shutil.move(path, aside / rel)
            if rel in rows:
                if path.is_dir():
                    shutil.move(path, aside / (rel + ".folder"))
                for parent in reversed(path.relative_to(self.root).parents):
                    if (self.root / parent).is_file():
                        (self.root / parent).unlink()
                path.parent.mkdir(parents=True, exist_ok=True)
                shutil.copy2(copy, path)
            undone.append(rel)
        if new_files:
            for rel in reversed(self.folders()):                      # deepest first; only empty ones can go
                if rel not in folders and not any((self.root / rel).iterdir()):
                    (self.root / rel).rmdir()
                    undone.append(rel + "/")
        for rel in folders:
            if not (self.root / rel).exists():
                (self.root / rel).mkdir(parents=True)
        return undone

    # ---- protected files -----------------------------------------------------------------------------------------
    def protect(self, checks, patterns):
        """Freeze the test files the checks use, and anything named by the user, so a check cannot be edited to pass."""
        words = set(re.findall(r"[\w./-]+", " ".join(checks)))
        runner = re.search(r"\b(pytest|unittest|(npm|pnpm|yarn|bun|cargo|go) (run )?test|node --test)\b", " ".join(checks))
        for path in self.files():
            rel = str(path.relative_to(self.root))
            named = rel in words or os.path.normpath(rel) in {os.path.normpath(w) for w in words}
            if ((named or runner) and TESTY.search(rel)) or any(fnmatch.fnmatch(rel, p) for p in patterns):
                self.protected[rel] = path.read_bytes()

    def restore_protected(self):
        changed = []
        for rel, body in self.protected.items():
            path = self.root / rel
            try:
                if path.read_bytes() == body:
                    continue
            except OSError:
                pass
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_bytes(body)
            changed.append(rel)
        return changed

    # ---- doing ---------------------------------------------------------------------------------------------------
    def resolve(self, name):
        name = unrooted(name.strip().strip("`'\""))
        path = Path(name)
        if path.is_absolute():
            try:
                path = path.resolve().relative_to(self.root)
            except ValueError:
                path = Path(*path.parts[-1:]) if len(path.parts) <= 2 else None
        elif path.parts and path.parts[0] == self.root.name and not (self.root / path.parts[0]).exists():
            path = Path(*path.parts[1:])
        full = (self.root / path).resolve() if path is not None else None
        if full is None or full == self.root or not full.is_relative_to(self.root) or ".untildone" in full.parts:
            raise ValueError(f"use a file path inside the workspace, like src/app.py (got {name!r})")
        return full

    def wait_for_room(self, seconds, _):
        until = time.monotonic() + seconds
        while time.monotonic() < until:
            self.beat(15, "tool")
            time.sleep(0.5)

    def run(self, command, timeout=None, explain=False):
        """(exit code, output). Exit 124 = timed out, 125 = ran away. The whole process group dies with the command."""
        timeout = timeout or self.timeout
        env = {**os.environ, "CI": "1", "PAGER": "cat", "GIT_PAGER": "cat", "GIT_TERMINAL_PROMPT": "0", "TERM": "dumb",
               "PYTHONDONTWRITEBYTECODE": "1", "DEBIAN_FRONTEND": "noninteractive"}
        if explain:
            env["PYTHONPATH"] = os.pathsep.join(filter(None, [str(Path(__file__).parent / "probe"), env.get("PYTHONPATH")]))
            env["UNTILDONE_REACHED"] = str(self.root / ".untildone" / "reached")
        with tempfile.TemporaryFile() as out:
            try:
                proc = process.start([*self.prefix, "bash", "-o", "pipefail", "-c", command], 8, self.wait_for_room, cwd=self.root, env=env,
                                     stdin=subprocess.DEVNULL, stdout=out, stderr=subprocess.STDOUT, start_new_session=True, preexec_fn=process.small_files)
            except (OSError, ValueError) as error:       # ValueError: a NUL byte in the command
                return 126, f"could not start: {error}"
            self.on_child(proc.pid)
            started, code, wrong = time.monotonic(), None, ""
            try:
                while code is None:
                    self.beat(15, "tool")
                    try:
                        code = proc.wait(timeout=0.1 if time.monotonic() - started < 2 else 0.5)
                    except subprocess.TimeoutExpired:
                        wrong = process.runaway(proc.pid)
                        if wrong:
                            code = 125
                        elif time.monotonic() - started > timeout or os.fstat(out.fileno()).st_size > 50_000_000:
                            code = 124
            finally:
                try:                                       # also ends anything the command left in the background
                    for _ in range(5):                     # more than once: new ones may start meanwhile
                        os.killpg(proc.pid, signal.SIGKILL)
                except (ProcessLookupError, PermissionError):
                    pass
                proc.wait()
                self.on_child(None)
            size = os.fstat(out.fileno()).st_size
            out.seek(0)
            data = out.read(20_000)
            if size > 40_000:
                out.seek(size - 20_000)
                data += b"\n...\n" + out.read()
            else:
                data += out.read()
        # Long absolute paths cost tokens, and small models copy them (wrongly) into their next command.
        text = data.decode("utf-8", "replace").strip().replace(str(self.root) + "/", "")
        if wrong:
            text = f"{text[-1500:]}\n[stopped: {wrong}]"
        if code == 124:
            text += f"\n[stopped after {timeout:g}s: use commands that end by themselves; no servers, watchers or prompts]"
        return code, text

    def act(self, action):
        """Execute a file tool or command. Returns (ok, result text)."""
        tool = action["tool"]
        if tool == "run":
            code, text = self.run(unrooted(action["command"]))
            return code == 0, f"exit {code}\n{text or '(no output)'}"
        try:
            path = self.resolve(action["path"])
        except ValueError as error:
            return False, f"error: {error}"
        rel = str(path.relative_to(self.root))
        try:
            if tool == "read_file":
                if path.is_dir():
                    return True, "a folder with: " + ", ".join(sorted(p.name for p in path.iterdir())[:80])
                text = path.read_text("utf-8", "replace")
                return True, self.numbered(text, int(action.get("from_line") or 1)) if len(text) > LONG else text or "(the file is empty)"
            if rel in self.protected:
                return False, f"error: {rel} is part of the check and cannot be changed. Change the code it tests."
            if tool == "delete":                      # moved, not destroyed: a small model may be wrong
                if not path.exists():
                    return False, f"error: {rel} does not exist"
                if any(p == rel or p.startswith(rel + "/") for p in self.protected):
                    return False, f"error: {rel} is part of the check and cannot be removed"
                aside = self.root / ".untildone/set-aside" / f"deleted-{time.time_ns()}" / rel
                aside.parent.mkdir(parents=True, exist_ok=True)
                path.rename(aside)
                return True, f"removed {rel}"
            if tool == "write_file":
                path.parent.mkdir(parents=True, exist_ok=True)
                before = path.read_text("utf-8", "replace") if path.is_file() else ""
                path.write_text(action["content"], "utf-8")
                return True, f"wrote {rel} ({len(action['content'].splitlines())} lines)" + self._partial(action) + difference(before, action["content"])
            if tool == "append_file":
                path.parent.mkdir(parents=True, exist_ok=True)
                body = path.read_text("utf-8", "replace") if path.exists() else ""
                joint = "\n" if body and not body.endswith("\n") else ""
                path.write_text(body + joint + action["content"], "utf-8")
                return True, f"added {len(action['content'].splitlines())} lines to {rel}" + self._partial(action)
            if tool == "edit_lines":
                before = path.read_text("utf-8", "replace")
                lines, first, last = before.splitlines(keepends=True), int(action["first"]), int(action["last"])
                if not 1 <= first <= len(lines) + 1 or not first - 1 <= last <= len(lines):
                    return False, f"error: {rel} has {len(lines)} lines; first and last must be inside. Nothing changed."
                after = "".join(lines[:first - 1]) + action["content"] + "".join(lines[last:])
                path.write_text(after, "utf-8")
                return True, f"replaced lines {first}-{last} of {rel}" + difference(before, after)
        except FileNotFoundError:
            return False, f"error: {rel} does not exist. Create it with write_file, or use one of these files:\n{self.listing(25)}"
        except (OSError, ValueError) as error:
            return False, f"error: {error}"
        return False, f"error: unknown tool {tool}"

    @staticmethod
    def numbered(text, start, limit=4000):
        """A page of a long file with line numbers, for edit_lines."""
        lines, out, size = text.splitlines(), [], 0
        start = min(max(1, start), len(lines))
        for n, line in enumerate(lines[start - 1:], start):
            size += len(line) + 6
            if size > limit and out:
                return "\n".join(out) + f"\n[{len(lines)} lines in all; continue with from_line={n}]"
            out.append(f"{n}| {line[:400]}")
        return "\n".join(out)

    def long_files(self):
        """Is there a text file too long to rewrite whole? Only then are the line tools worth their complexity."""
        return any(LONG < p.stat().st_size < 1_000_000 and str(p.relative_to(self.root)) not in self.protected for p in self.files(500) if p.exists())

    @staticmethod
    def _partial(action):
        if not action.get("partial"):
            return ""
        last = action["content"].rstrip("\n").splitlines()[-1:]
        return (f". Your reply was cut off, so only this much was saved. The last saved line is: {(last or [''])[0]!r}. "
                "Use append_file to add the rest from there.")
