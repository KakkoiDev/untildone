#!/usr/bin/env python3
"""Runs every program on every case with the real Blood compiler.

Use: python3 verify.py [NAME...]     exit code 0 only when everything passes.
`blood` must be on the PATH, or lie in ../../blood/home/.blood/bin."""
import os
import subprocess
import sys

ROOT = os.path.dirname(os.path.abspath(__file__))
HOME = os.path.normpath(os.path.join(ROOT, "..", "..", "blood", "home"))


def environment():
    env = dict(os.environ)
    if os.path.isdir(HOME):
        env["HOME"] = HOME
        env["PATH"] = os.path.join(HOME, ".blood", "bin") + os.pathsep + env.get("PATH", "")
    return env


def read(path, default=None):
    if default is not None and not os.path.exists(path):
        return default
    with open(path, "rb") as f:
        return f.read()


def run_case(name, number, env):
    """None when the case passes, else what is wrong."""
    folder = os.path.join(ROOT, name)
    base = os.path.join(folder, "cases", number)
    args = read(base + ".args", b"").decode("utf-8").splitlines()
    code = int(read(base + ".code", b"0").decode().strip())
    try:
        done = subprocess.run(["blood", "run", name + ".blood", "--", *args], cwd=folder, env=env,
                              input=read(base + ".in"), capture_output=True, timeout=30)
    except subprocess.TimeoutExpired:
        return "longer than 30 seconds"
    err = done.stderr.decode("utf-8", "replace").strip()
    if done.returncode != code:
        return f"exit code {done.returncode}, expected {code}: {err[:600]}"
    if done.stdout != read(base + ".out"):
        return f"printed {done.stdout!r}, expected {read(base + '.out')!r} {err[:300]}"
    if code and (not err or "rejected" in err):
        return f"no proper message on standard error: {err[:300]}"
    return None


def main():
    names = sys.argv[1:] or sorted(
        d for d in os.listdir(ROOT) if not d.startswith(".") and os.path.isdir(os.path.join(ROOT, d)))
    env = environment()
    good = cases = 0
    for name in names:
        folder = os.path.join(ROOT, name, "cases")
        numbers = sorted((f[:-3] for f in os.listdir(folder) if f.endswith(".in")), key=int)
        wrong = [(n, w) for n in numbers if (w := run_case(name, n, env))]
        cases += len(numbers)
        if len(numbers) < 2:
            wrong.append(("-", "fewer than two cases"))
        good += not wrong
        print(f"{'FAIL' if wrong else 'ok  '} {name} ({len(numbers)} cases)")
        for number, what in wrong:
            print(f"     case {number}: {what}")
    print(f"{good} of {len(names)} programs pass, {cases} cases")
    return 0 if names and good == len(names) else 1


if __name__ == "__main__":
    sys.exit(main())
