"""Replies of every kind and what the Python program makes of them, one JSON row per line: cases.py [seed] [count]

    python3 internal/actions/testdata/cases.py 1 6000 | gzip -9n > internal/actions/testdata/cases.jsonl.gz
"""
import itertools
import json
import random
import re
import sys
from pathlib import Path

HERE = Path(__file__).resolve()
sys.path.insert(0, str(HERE.parents[2] / "llm/testdata"))
from patched import PYTHON  # noqa: E402
sys.path.insert(0, str(PYTHON))
from untildone import actions  # noqa: E402

SEED, COUNT = int(sys.argv[1]) if len(sys.argv) > 1 else 1, int(sys.argv[2]) if len(sys.argv) > 2 else 6000
R = random.Random(SEED)
WORDS = ["ls", "done", "café", "日本語", "🙂", "x = 1", 'say "hi"', "it's", "a\\nb", "C:\\users\\new", "\t", "\u2028", "\x0b", "\x85", "\u00a0", "é́", "naïve", "{", "}", "[1, 2]",
         '{"a": 1}', "```", "~~~", "<think>", "</think>", "\\", "\\\\", "\\u00e9", "\x1f", "\r\n", "null", "0", "%s", "// c", "#!/bin/sh", "½", "٣"]
CODE = ["def f(x):\n    return x + 1\n\n\nprint(f(2))\n", "import sys\n\nfor line in sys.stdin:\n    print(line.strip(), end=\"\\n\")\n", "#!/bin/bash\nset -e\necho \"$1\" | wc -l\n",
        "# Title\n\nText with `code`.\n\n```bash\nls -la\n```\n\n- one\n- two\n", '{\n  "name": "demo",\n  "version": 3,\n  "tool": "x"\n}\n', "a,b\n1,2\n3,4\n5,6\n7,8\n",
        "const x = {a: 1, b: [1, 2]};\nfunction f() { return `${x.a}\\n`; }\nmodule.exports = {f};\n", "<html>\n<body>\n<p class=\"x\">Hé</p>\n</body>\n</html>\n", "x = 'a\\nb'\ny = \"c\\td\"\nprint(x, y)\n",
        "~~~\ninner\n~~~\n", "    ```python\n    x = 1\n    ```\n", "one line", "", "\n\n", "名前 = '太郎'\nprint(名前)\n", "a\rb\rc\x0cd\u2029e\n"]
NAMES = list(actions.TOOLS) * 3 + list(actions.ALIASES) + ["Run", " run ", "WRITE_FILE", "search", "", "python", "\u00a0done"]
PATHS = ["a.py", "src/main.py", "README.md", "hello.sh", "data.json", "日本.txt", "Makefile", "a.b/c", "x.HTM", "archive.tar.gz", "", ".gitignore", "a\\b.py", "notes.txt", "index.js"]
KEYS = ["command", "path", "content", "text", "first", "last", "from_line", "thought", "tool", "name", *actions.FIELDS, "fact", "extra", "arguments", "action"]


def text():
    return R.choice([lambda: R.choice(WORDS), lambda: R.choice(CODE), lambda: " ".join(R.choices(WORDS, k=R.randrange(1, 9))), lambda: "\n".join(R.choices(WORDS, k=R.randrange(1, 9))),
                     lambda: R.choice(CODE).replace("\n", "\\n"), lambda: json.dumps(R.choice(CODE))[1:-1]])()


def value(depth=0):
    kind = R.randrange(12)
    if kind < 6:
        return text()
    if kind == 6 and depth < 3:
        return [value(depth + 1) for _ in range(R.randrange(4))]
    if kind == 7 and depth < 3:
        return {R.choice(KEYS): value(depth + 1) for _ in range(R.randrange(4))}
    return R.choice([None, True, False, 0, 3, -1, 10 ** 25, 1.5, 1e22, 1e-7, 0.0, -0.0, float("inf"), 123456.789])


def action():
    tool = R.choice(NAMES)
    known = actions.ALIASES.get(tool, tool)
    args = {}
    if R.random() < 0.8:
        args["thought"] = R.choice(["I look first.", text(), "x" * 500, value()])
    for name in actions.TOOLS.get(known, ("command path",))[0].split():
        if R.random() < 0.06:
            continue
        others = [k for k, v in actions.FIELDS.items() if v == name]
        key = R.choice(others) if others and R.random() < 0.2 else name
        args[key] = R.choice(PATHS) if name == "path" else R.choice([1, 2, "3", 40]) if name in actions.NUMBERS else text() if R.random() < 0.9 else value()
    if known in actions.WRITES and R.random() < 0.7:
        args[R.choice(["content", "content", "code", "text", "contents"])] = text() if R.random() < 0.95 else value()
    if R.random() < 0.15:
        args[R.choice(KEYS)] = value()
    if R.random() < 0.2:
        items = list(args.items())
        R.shuffle(items)
        args = dict(items)
    shape = R.randrange(14)
    if shape < 6:
        return {"tool": tool, **args} if R.random() < 0.7 else {**args, "tool": tool}
    inner = args if shape % 2 else json.dumps(args, ensure_ascii=R.random() < 0.5)
    where = R.choice(["arguments", "args", "parameters", "input"])
    if shape < 10:
        return {R.choice(["name", "tool", "tool_name", "action", "function"]): tool, where: inner}
    if shape == 10:
        return {"thought": "outside", R.choice(["action", "function", "tool_call"]): {R.choice(["tool", "name"]): tool, **args}}
    if shape == 11:
        return {R.choice(["action", "function", "tool_call"]): {"name": tool, where: inner}, "id": 3}
    if shape == 12:
        return {"type": "function", "function": {"name": tool, where: inner}}
    return {R.choice(["tool", "name"]): R.choice([None, 3, tool, [tool]]), **args}


def written(what):
    kind = R.randrange(10)
    if kind < 7:
        return json.dumps(what, ensure_ascii=R.random() < 0.5, indent=R.choice([None, None, 2]), separators=R.choice([None, (",", ":")]))
    if kind == 7:
        return repr(what)
    if kind == 8:
        return json.dumps(what, ensure_ascii=False).replace("\\n", "\n").replace("\\t", "\t")
    return json.dumps(what).replace('\\"', '"')


def wrapped(what):
    around = R.randrange(12)
    if around < 5:
        return what
    return [f"```json\n{what}\n```", f"Sure! Here it is:\n{what}\nThat is all.", f"<tool_call>{what}</tool_call>", f"<think>maybe {text()}</think>\n{what}", f"<think>{what}",
            f"{{not this}} {what}", what + "\n" + what][around - 5]


def spoiled(what):
    for _ in range(R.choice([0, 0, 0, 1, 1, 2, 4])):
        at, kind = R.randrange(len(what) + 1), R.randrange(13)
        if kind < 4:
            what = what[:at]
        elif kind == 4:
            what = what[:at] + what[at + 1:]
        elif kind == 5:
            what = what[:at] + R.choice(list('{}[]"\\,:\n`~\' ') + ["\\u12", "\\n", "\u201c", "\u00a0", "```", "\n```\n", "<think>", "</think>"]) + what[at:]
        elif kind == 6:
            what = what.replace('"', "'")
        elif kind == 7:
            what = what.replace('"', '\\"')
        elif kind == 8:
            what = what.replace("\\n", "\\\\n")
        elif kind == 9:
            what = what.replace('": ', '" : ').replace("}", ",}")
        elif kind == 10:
            what = what.replace('"', "\u201d", R.randrange(1, 4))
        elif kind == 11:
            what = what[at:]
        else:
            what = R.choice(["\n", " ", "\u3000", "\x1c", "\r\n"]) + what + R.choice(["\n", " ", "\u2003", "\x0b"])
    return what


def shell():
    return R.choice(["", "I will do it.\n"]) + "```" + R.choice(["bash", "sh", "shell", "python", "bash ", "bash\u00a0\n", "sh\x1c"]) + "\n" + text() + R.choice(["\n```", "```", "", "\n```\nand\n```bash\nrm x\n```"])


def half_file():
    """Nearly all of a call with the content in it: a server that ignores the schema, and the end of the tokens."""
    args = {"path": R.choice(PATHS), "content": R.choice(CODE) + text() + R.choice(CODE)}
    whole = json.dumps(R.choice([{"thought": "x", "tool": R.choice(["write_file", "append_file", "write"]), **args}, {"name": "write_file", "arguments": args}]), ensure_ascii=R.random() < 0.5)
    return whole[:R.randrange(len(whole) // 3, len(whole))]


def file_reply(started):
    content = text() if R.random() < 0.4 else R.choice(CODE)
    fence = R.choice(["```", "```", "```", "````", "~~~", "  ```"])
    before = R.choice(["", "", "", "Here is the file:\n", "Sure! " + "x" * R.choice([10, 76, 90]) + "\n", "\n\n", "<think>hm\n</think>\n", "One.\nTwo.\n"])
    after = R.choice(["", "", "\n", "\nThis file does it.", "\n\n```\nls\n```", "\nThis is"])
    return R.choice([lambda: content, lambda: content + "\n```" + after, lambda: before + fence + R.choice(["", "python", "json", "日本"]) + "\n" + content + "\n" + fence.strip() + after,
                     lambda: before + fence + "python\n" + content, lambda: written(action()), lambda: written({"thought": "it is there", "path": "a.py"}), lambda: started + content + "```"])()


def clean(what):
    """A half of a surrogate pair cannot be in a Go string."""
    if isinstance(what, str):
        return re.sub("[\ud800-\udfff]", "\ufffd", what)
    if isinstance(what, dict):
        return {clean(k): clean(v) for k, v in what.items()}
    return [clean(v) for v in what] if isinstance(what, (list, tuple)) else what


def differs(reply):
    """Go repairs this and Python does not: cut in the middle of `C:\\\\u12`, where the backslash is itself escaped."""
    return any(len(found.group(1)) % 2 == 0 for found in re.finditer(r"(\\+)u[0-9a-fA-F]{0,3}\s*$", re.sub(r"<think>.*?(</think>|$)", "", reply, flags=re.S)))


def row(**fields):
    print(json.dumps(clean(fields)))


compiled = 0
real = actions.compiles


def counted(source):
    global compiled
    compiled += 1
    return real(source)


actions.compiles = counted
for n in range(COUNT):
    slow = compiled > COUNT / 60                     # Go has to start python3 for each
    before = compiled
    if n % 3 < 2:
        reply = spoiled(shell()) if n % 30 == 0 else half_file() if n % 15 == 1 else spoiled(wrapped(written(action())))
        if differs(reply):
            continue
        done, problem = actions.parse(reply)
        if not slow or compiled == before:
            row(kind="parse", text=reply, action=done and [[k, v] for k, v in done.items() if k != "partial"], partial=bool(done and done.get("partial")), problem=problem or "")
        continue
    started = R.choice(["", actions.opening(R.choice(PATHS))])
    reply, cut = spoiled(file_reply(started)), R.random() < 0.4
    content, partial = actions.body(reply, cut, started)
    row(kind="body", text=reply, cut=cut, started=started, content=content, partial=partial)
    path = R.choice(PATHS)
    fixed = actions.unescaped(path, content)
    if not slow or compiled == before:
        row(kind="unescaped", path=path, text=content, content=fixed)
    row(kind="object", text=reply, content=json.dumps(clean(actions._first_object(reply))))
for path in PATHS + ["a/b.c/d", "x.", ".", "a.PY", "Ünï.ÇÖDE"]:
    row(kind="opening", path=path, content=actions.opening(path))
tools = list(actions.TOOLS)
for allowed, long_files, paths, gone in itertools.product([None, [], ["run"], ["done", "run"], tools[1:5], ["delete", "write_file"]], [False, True], [None, [], ["a.py", "b/é.py"]], ["", "old.txt"]):
    thought = R.choice([0, 80, 240])
    row(kind="schema", allowed=allowed, thought=thought, long=long_files, paths=paths, gone=gone, content=json.dumps(actions.schema(allowed, thought, long_files, paths, gone)))
