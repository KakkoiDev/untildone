"""Makes cases.json: what the Python workspace answers, for the same in Go. Run from the top of the repository:
python3 internal/workspace/testdata/cases.py"""
import json
import os
import random
import subprocess
import sys
import tempfile
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parents[2]))
os.environ["LC_ALL"] = "C.UTF-8"
from untildone import workspace                       # noqa: E402
from untildone.workspace import Workspace, clip, difference, unrooted      # noqa: E402
import fnmatch                                        # noqa: E402

A = lambda tool, **kw: ["act", {"tool": tool, **kw}]
W = lambda path, content, **kw: A("write_file", path=path, content=content, **kw)
LONG = "".join(f"line {n} " + "x" * (n % 60) + "\n" for n in range(1, 301))

# [name, bash that makes the project, steps]
STORIES = [
    ["write", "echo old > a.txt; mkdir d; printf 'one\\r\\ntwo\\r\\n' > crlf.txt; printf 'caf\\xe9\\n' > latin.txt; ln -s a.txt link; mkdir ../outside; ln -s ../outside out", [
        W("new.py", "print(1)\n"), W("new.py", "print(1)\n"), W("new.py", "print(1)"), W("new.py", "print(2)\nprint(3)\n"), W("a/b/c.txt", "deep\n"),
        W("d", "x"), W("a.txt/x", "x"), W("a.txt/x/y/z", "x"), W("crlf.txt", "one\ntwo\n"), W("latin.txt", "caf\u00e9\n"), W("link", "through\n"),
        W("out/x", "no"), W("empty", ""), W("empty", "\n\n"), W("empty", " \n"), W("uni.txt", "a\u2028b\x0cc\x85d\x1ee"), W("uni.txt", "\U0001f600 \u4e2d"),
        W("cut.py", "a = 1\nb = 'it''s'\n", partial=True), W("cut.py", "", partial=True), W("cut.py", "\n\n", partial=True), W("cut.py", "x\ty\\\"'\u200b\x01", partial=True),
        W("new\nline", "x"), W("a\x00b", "x"), W("dash.md", "-- a\n++ b\nc\n"), W("dash.md", "c\n"), ["listing", 40], ["listing", 3], ["fingerprint"]]],
    ["linux", ": > a", [W("x" * 300, "x"), W("a/x", "x"), ["run", "echo 'a", 0], ["run", "ulimit -Sf", 0], ["run", "no-such-thing", 0]]],
    ["append", "printf 'no end' > a; printf 'end\\n' > b; mkdir d; : > e", [
        A("append_file", path="a", content="x\n"), A("append_file", path="b", content="x\ny\n"), A("append_file", path="e", content="x"), A("append_file", path="e", content="y"),
        A("append_file", path="n/w", content="x\n"), A("append_file", path="d", content="x\n"), A("append_file", path="b", content="", partial=True),
        A("append_file", path="b", content="q\nw\n", partial=True), ["fingerprint"], ["listing", 40]]],
    ["edit", "seq 1 9 > n; : > e; printf 'a\\nb' > open", [
        A("edit_lines", path="n", first="2", last="3", content="two\nthree\n"), A("edit_lines", path="n", first="1", last="0", content="zero\n"),
        A("edit_lines", path="n", first="11", last="10", content="end\n"), A("edit_lines", path="n", first="13", last="12", content="end\n"), A("edit_lines", path="n", first="0", last="1", content="x"),
        A("edit_lines", path="n", first="3", last="1", content="x"), A("edit_lines", path="n", first="3", last="99", content="x"), A("edit_lines", path="n", first="3", last="3", content="glued"),
        A("edit_lines", path="n", first="1", last="1", content="zero\n"), A("edit_lines", path="n", first="1", last="2", content=""), A("edit_lines", path="e", first="1", last="0", content="x\n"),
        A("edit_lines", path="open", first="3", last="2", content="c"), A("edit_lines", path="open", first="x", last="2", content="c"), A("edit_lines", path="open", first=" 1 ", last="1", content="c\n"),
        A("edit_lines", path="gone", first="1", last="1", content="c"), A("edit_lines", path=".", first="1", last="1", content="c"), ["fingerprint"]]],
    ["read", "mkdir -p d/e .h; touch d/b d/.a d/Z; echo hi > a; : > none; printf 'a\\r\\nb\\rc' > cr; printf '\\xff\\xfe x \\xe2\\x82' > bad", [
        A("read_file", path="a"), A("read_file", path="none"), A("read_file", path="cr"), A("read_file", path="bad"), A("read_file", path="d"), A("read_file", path="d/e"), A("read_file", path="gone.py"),
        A("read_file", path="a/b"), A("read_file", path="../x"), A("read_file", path=""), A("read_file", path="."), W("long", LONG), A("read_file", path="long"), A("read_file", path="long", from_line="150"),
        A("read_file", path="long", from_line="999"), A("read_file", path="long", from_line="-4"), A("read_file", path="long", from_line="0"), A("read_file", path="long", from_line=""), A("read_file", path="long", from_line="x"),
        A("read_file", path="a", from_line="x"), W("wide", "w" * 6000 + "\n" + "v" * 500 + "\n"), A("read_file", path="wide"), A("read_file", path="wide", from_line="2"), W("just", "\u00e9" * 5000), A("read_file", path="just"),
        ["long_files"], ["listing", 25], A("fly", path="a"), A("fly", path="../a"), A("note", path="gone")]],
    ["delete", "mkdir -p d/e t; echo 1 > d/e/f; echo 2 > g; echo t > t/test_a.py; ln -s nowhere dead", [
        ["protect", ["python3 t/test_a.py"], []], A("delete", path="d"), A("delete", path="d"), A("delete", path="g"), A("delete", path="t"), A("delete", path="t/test_a.py"), W("t/test_a.py", "x"),
        A("append_file", path="t/test_a.py", content="x"), A("read_file", path="t/test_a.py"), A("delete", path="dead"), A("delete", path="t/none"), ["listing", 40], ["fingerprint"]]],
    ["paths", "mkdir -p src; echo 1 > src/a; ln -s src s; ln -s loop loop; ln -s .. up; ln -s .untildone state; mkdir .untildone", [
        *(["resolve", n] for n in ("src/a", "./src//a", " `src/a` ", "'src/a'", "\"src/a\"", "/src/a", "/a", "/a.py", "/", "//a", "", ".", "..", "../x", "src/../a", "src/../../x", "s/a", "s/../a", "loop", "loop/x",
          "up/x", "up/proj/x", "state/x", ".untildone", ".untildone/x", "x/.untildone/y", "/workspace/src/a", "/workspace", "/workspace/", "workspace/a", "proj/src/a", "proj", "proj/proj/a", "/no/such/file", "/tmp",
          "{root}/src/a", "{root}", "{root}/", "{root}/../x", "{root}x/a", "{root}/s/a", "~/a", "a b/c", "a\\b", "caf\u00e9", "it's", "a\nb", "-x", "...", "src/.", "src/..", "/..", "/../a", "/./a")),
        W("proj/x", "x"), ["mkdir", "proj"], ["resolve", "proj/src/a"], ["resolve", "proj"]]],
    ["folders", "mkdir -p a/b c .git/x node_modules/y a/dist z.egg-info k; touch a/x.pyc a/build c/.DS_Store c/f k/.hid; ln -s c lc; ln -s f c/lf", [
        ["listing", 40], ["fingerprint"], ["folders"], ["files"]]],
    ["run", "echo hi > a.txt", [
        ["run", c, 0] for c in ("echo out; echo err >&2", "true", "exit 3", "cat a.txt; cat {root}/a.txt; echo {root}/x {root}", "kill -9 $$", "kill -15 $$", "cat", "read x; echo \"[$x]\"",
          "false | true", "printf ' \\n x \\n\\n'", "printf '\\xff\\xe2\\x82 \\xf0\\x9f\\x98'", "python3 -c 'print(\"y\"*50000)'", "seq 1 20000", "echo $CI $PAGER $GIT_PAGER $GIT_TERMINAL_PROMPT $TERM $PYTHONDONTWRITEBYTECODE $DEBIAN_FRONTEND",
          "echo a\x00b", "pwd", "sleep 30 & echo started", "python3 -c 'print(\"y\"*20001+\"z\"*19999, end=\"\")'", "(trap '' TERM; exit 5)", "set -x; test -e b && echo x")]
     + [A("run", command=c) for c in ("echo hi", "true", "false", "cd /workspace && cat /workspace/a.txt", "ls my/workspace 2>/dev/null; echo /workspaces '~/workspace' \"/workspace\" '/workspace'")]
     + [["run", "sleep 9", 1], ["run", "echo before; sleep 9", 1.5], ["run", "sleep 9 & sleep 9", 1]]],
    ["protect", "mkdir tests; echo 1 > tests/test_a.py; echo 2 > check.sh; echo 3 > main.py; echo 4 > data.csv; echo 5 > my_test.go; chmod 755 check.sh", [
        ["protect", ["bash ./check.sh data.csv main.py"], []], ["protected"], ["protect", [], ["*.csv", "tests/[a-t]*"]], ["protected"], ["bash", "echo x > check.sh; rm -r tests; echo y > main.py"], ["restore"], ["restore"],
        ["bash", "cat check.sh tests/test_a.py main.py"], ["protect", ["npm run test"], []], ["protected"]]],
    ["back", "mkdir -p d keep; echo a > a.txt; echo b > d/b.txt; echo '#!/bin/sh' > x.sh; chmod 755 x.sh; head -c 5000001 /dev/zero > big", [
        ["save", "snap"], ["changed", "snap"], ["back", "snap", "aside", True], ["bash", "echo x > a.txt; rm -r d; echo file > d; echo n > new.txt; rm x.sh; echo > big"], ["changed", "snap"],
        ["back", "snap", "aside", True], ["fingerprint"], ["changed", "snap"], ["bash", "cd .untildone/aside; find . -type f | sort | xargs tail -n +1; cd ../..; ls -l x.sh | cut -c1-10"],
        ["bash", "mkdir -p logs/c.txt; rmdir keep; rm a.txt; mkdir a.txt; echo in > a.txt/in; echo n > n2"], ["listing", 40], ["back", "snap", "aside1", False], ["back", "snap", "aside2", True], ["fingerprint"], ["listing", 40],
        ["bash", "cd .untildone; find aside1 aside2 | sort"], ["back", "none", "aside3", True], ["changed", "none"]]],
]


def play(steps, root):
    space = Workspace(root)
    for step in steps:
        kind, *args = json.loads(json.dumps(step).replace("{root}", str(root)))
        inside = lambda name: root / ".untildone" / name
        if kind == "act":
            action = args[0]
            out = list(space.act(action))
        elif kind == "resolve":
            try:
                out = str(space.resolve(args[0]))
            except ValueError as error:
                out = "error: " + str(error)
        elif kind == "run":
            out = list(space.run(args[0], args[1]))
        elif kind == "bash":
            out = subprocess.run(["bash", "-c", args[0]], cwd=root, stdout=subprocess.PIPE).stdout.decode()
        elif kind == "mkdir":
            out = (root / args[0]).mkdir()
        elif kind == "back":
            out = space.back_to(inside(args[0]), inside(args[1]), args[2])
        elif kind == "folders":
            out = space.folders()
        elif kind == "files":
            out = [str(p) for p in space.files()]
        elif kind == "protected":
            out = sorted(space.protected)
        elif kind == "restore":
            out = sorted(space.restore_protected())
        else:
            out = {"listing": space.listing, "fingerprint": space.fingerprint, "long_files": space.long_files, "protect": space.protect,
                   "save": lambda name: space.save(inside(name)), "changed": lambda name: space.changed_since(inside(name))}[kind](*args)
        yield [step, json.loads(json.dumps(out).replace(str(root), "{root}"))]


def stories():
    for name, setup, steps in STORIES:
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp).resolve() / "proj"
            root.mkdir()
            subprocess.run(["bash", "-c", setup], cwd=root, check=True)
            yield {"name": name, "setup": setup, "steps": list(play(steps, root))}


def texts():
    r = random.Random(4)
    words = ["a", "b", "", " ", "x = 1", "-- c", "++ d", "\t", "\u00e9\u4e2d", "def f():", "    return 1", "}"]
    file = lambda n, pool: "".join(r.choice(pool) + r.choice(["\n"] * 9 + ["\r\n"]) for _ in range(n)) + r.choice(["", "", "end"])
    out = {"clip": [], "difference": [], "numbered": [], "unrooted": [], "fnmatch": []}
    for _ in range(300):
        text = "".join(r.choice("ab\u00e9\u4e2d\U0001f600 \n") for _ in range(r.randrange(80)))
        args = [text, r.randrange(1, 60), r.choice([0.6, 0.3, 0.2, 0.0, 0.7, 1.0])]
        out["clip"].append([args, clip(*args)])
    for _ in range(500):
        pool = words if r.random() < .5 else [f"line {n}" for n in range(r.choice([5, 40, 300]))]
        before = file(r.randrange(r.choice([4, 20, 260])), pool)
        lines = before.splitlines(keepends=True)
        for _ in range(r.randrange(6)):
            at = r.randrange(len(lines) + 1)
            lines[at:at + r.randrange(3)] = [w + "\n" for w in r.choices(pool, k=r.randrange(3))]
        after = "".join(lines) if r.random() < .8 else file(r.randrange(20), pool)
        out["difference"].append([[before, after], difference(before, after)])
    for start in (-1, 0, 1, 7, 299, 300, 301):
        out["numbered"].append([[LONG, start], Workspace.numbered(LONG, start)])
    for text in ("ls my/workspace /workspaces", "/workspace", "cd /workspace; ls", "x/workspace", "(/workspace)", "\"/workspace\"", "/workspace.", "~/workspace", "-/workspace", "=/workspace/a|/workspace|b", "\u00e9/workspace", "/workspace/workspace", "/workspace&/workspace>x",
                 "/workspace\u00a0x", "../workspace", "a /workspace\nb"):
        out["unrooted"].append([[text], unrooted(text)])
    for _ in range(3000):
        name = "".join(r.choice("ab/.[]!-c") for _ in range(r.randrange(6)))
        pattern = "".join(r.choice("ab/.*?[]!-c*") for _ in range(r.randrange(8)))
        out["fnmatch"].append([[name, pattern], fnmatch.fnmatch(name, pattern)])
    return out


if __name__ == "__main__":
    assert not Path("/workspace").exists()
    (HERE / "cases.json").write_text(json.dumps({"stories": list(stories()), "texts": texts()}, indent=0) + "\n")
