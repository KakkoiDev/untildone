"""Files and commands. Nothing here can block forever, escape the folder by accident, or change a protected check file."""
import fnmatch
import hashlib
import os
import re
import signal
import subprocess
import tempfile
import time
from pathlib import Path

SKIP = {".git", ".untildone", "node_modules", "__pycache__", ".pytest_cache", ".venv", "venv", ".mypy_cache",
        ".ruff_cache", "target", "dist", "build", ".DS_Store"}
TESTY = re.compile(r"(^|/)(tests?|specs?|check|verify)([^/]*$|/)|(_test|_spec|\.test|\.spec)\.\w+$", re.I)


def clip(text, limit, keep_tail=0.6):
    """Head and tail of a long output: errors come last, the command's own header comes first."""
    if len(text) <= limit:
        return text
    tail = int(limit * keep_tail)
    return f"{text[:limit - tail]}\n... [{len(text) - limit} characters left out] ...\n{text[-tail:]}"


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

    def fingerprint(self):
        """The state of the work by content: rewriting a file with the same bytes is not progress."""
        digest = hashlib.sha256()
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
        return "\n".join(rows + ([f"... and {len(files) - limit} more"] if len(files) > limit else [])) or "(empty)"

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
        name = name.strip().strip("`'\"")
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

    def run(self, command, timeout=None):
        """(exit code, output). Exit 124 = timed out. The whole process group dies with the command."""
        timeout = timeout or self.timeout
        env = {**os.environ, "CI": "1", "PAGER": "cat", "GIT_PAGER": "cat", "GIT_TERMINAL_PROMPT": "0", "TERM": "dumb",
               "PYTHONDONTWRITEBYTECODE": "1", "DEBIAN_FRONTEND": "noninteractive"}
        with tempfile.TemporaryFile() as out:
            try:
                proc = subprocess.Popen([*self.prefix, "bash", "-o", "pipefail", "-c", command], cwd=self.root, env=env,
                                        stdin=subprocess.DEVNULL, stdout=out, stderr=subprocess.STDOUT, start_new_session=True)
            except (OSError, ValueError) as error:       # ValueError: a NUL byte in the command
                return 126, f"could not start: {error}"
            self.on_child(proc.pid)
            started, code = time.monotonic(), None
            try:
                while code is None:
                    self.beat(15, "tool")
                    try:
                        code = proc.wait(timeout=1)
                    except subprocess.TimeoutExpired:
                        if time.monotonic() - started > timeout or os.fstat(out.fileno()).st_size > 50_000_000:
                            code = 124
            finally:
                try:                                       # also ends anything the command left in the background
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
        text = data.decode("utf-8", "replace").strip()
        if code == 124:
            text += f"\n[stopped after {timeout:g}s: use commands that end by themselves; no servers, watchers or prompts]"
        return code, text

    def act(self, action):
        """Execute a file tool or command. Returns (ok, result text)."""
        tool = action["tool"]
        if tool == "run":
            code, text = self.run(action["command"])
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
                return True, path.read_text("utf-8", "replace") or "(the file is empty)"
            if rel in self.protected:
                return False, f"error: {rel} is part of the check and cannot be changed. Change the code it tests."
            if tool == "write_file":
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_text(action["content"], "utf-8")
                return True, f"wrote {rel} ({len(action['content'].splitlines())} lines)" + self._partial(action)
            if tool == "append_file":
                path.parent.mkdir(parents=True, exist_ok=True)
                body = path.read_text("utf-8", "replace") if path.exists() else ""
                joint = "\n" if body and not body.endswith("\n") else ""
                path.write_text(body + joint + action["content"], "utf-8")
                return True, f"added {len(action['content'].splitlines())} lines to {rel}" + self._partial(action)
            if tool == "edit_file":
                body = path.read_text("utf-8", "replace")
                old, new = action["old"], action["new"]
                count = body.count(old) if old else 0
                if old and old == new:
                    return False, "error: `old` and `new` are the same, so nothing changed. `new` must be the corrected text."
                if count == 1:
                    path.write_text(body.replace(old, new), "utf-8")
                    return True, f"edited {rel}"
                why = "`old` is empty" if not old else f"`old` was found {count} times; it must match exactly once"
                why += ". Use write_file with the whole corrected file instead" if len(body) < 6000 else ""
                return False, f"error: {why}. Nothing changed. {rel} is now:\n{body}"
        except FileNotFoundError:
            return False, f"error: {rel} does not exist. Create it with write_file, or use one of these files:\n{self.listing(25)}"
        except (OSError, UnicodeError) as error:
            return False, f"error: {error}"
        return False, f"error: unknown tool {tool}"

    @staticmethod
    def _partial(action):
        if not action.get("partial"):
            return ""
        last = action["content"].rstrip("\n").splitlines()[-1:]
        return (f". Your reply was cut off, so only this much was saved. The last saved line is: {(last or [''])[0]!r}. "
                "Use append_file to add the rest from there.")
