"""Arguments: Python files of the project. Standard input: one line with the TASK as a JSON string, then PATH<tab>LINE for each line that was
run. Prints FILE<tab>LINE<tab>TEXT for each place that says something to the person who uses the program and that was never run."""
import ast
import json
import re
import sys
import tokenize

task = " ".join(json.loads(sys.stdin.readline() or '""').split())  # empty: nothing that is handed back counts
ran = {}
for row in sys.stdin.read().splitlines():
    path, _, line = row.rpartition("\t")
    if path:
        ran.setdefault(path, set()).add(int(line))

trees = {}
for name in sys.argv[1:]:
    try:
        with tokenize.open(name) as f:  # as Python reads it: a BOM and a `coding:` line are no mistake
            source = f.read()
        trees[name] = (ast.parse(source), source.split("\n"))
    except (OSError, SyntaxError, ValueError):
        pass


def called(call):
    f = call.func
    return f.id if isinstance(f, ast.Name) else f.attr if isinstance(f, ast.Attribute) else ""


def words(call):
    """Something to read is in what the call is given: not only a value, a file or a sign."""
    values = [*call.args, *(k.value for k in call.keywords if k.arg not in ("end", "sep", "file"))]
    return any(isinstance(n, ast.Constant) and isinstance(n.value, str) and any(c.isalpha() for c in n.value) for v in values for n in ast.walk(v))


def says(call, own):
    f = call.func
    if isinstance(f, ast.Attribute) and f.attr == "write":
        return isinstance(f.value, ast.Attribute) and f.value.attr in ("stdout", "stderr")
    if isinstance(f, ast.Attribute) and f.attr == "exit":
        return isinstance(f.value, ast.Name) and f.value.id == "sys"
    return isinstance(f, ast.Name) and f.id in ("print", "exit") or called(call) in own


own = set()                                    # functions of the project that hand their words on: def fail(text): print(text); sys.exit(1)
for tree, _ in trees.values():
    for f in ast.walk(tree):
        if isinstance(f, (ast.FunctionDef, ast.AsyncFunctionDef)):
            given = {a.arg for a in [*f.args.posonlyargs, *f.args.args, *f.args.kwonlyargs]}
            if any(isinstance(c, ast.Call) and says(c, ()) and any(isinstance(n, ast.Name) and n.id in given for a in c.args for n in ast.walk(a))
                   and not words(c) for c in ast.walk(f)):
                own.add(f.name)

def messages(value):
    """The strings in a value, each as its parts that are written in the program: what stands between the values that are put in."""
    if isinstance(value, ast.JoinedStr):
        yield [p.value for p in value.values if isinstance(p, ast.Constant)]
    elif isinstance(value, ast.Constant) and isinstance(value.value, str):
        yield re.split(r"\{[^{}]*\}|%[-#0-9.]*[a-zA-Z]", value.value)
    elif value is not None:
        for child in ast.iter_child_nodes(value):
            yield from messages(child)


def asked(parts):
    """A message that the task quotes: every part with letters stands in the task, and one of them has more than a word."""
    parts = [" ".join(p.split()) for p in parts if any(c.isalpha() for c in p)]
    return any(" " in p for p in parts) and all(p in task for p in parts)


def handed_back(node):
    """`return f"error: no member {name}"`: a function of a program of several files hands its words back, and another line prints them."""
    return isinstance(node, (ast.Return, ast.Raise)) and any(map(asked, messages(node.value if isinstance(node, ast.Return) else node.exc)))


found = []                                     # (0 for what the task quotes and 1 for the rest, then as the files stand)
for name, (tree, lines) in trees.items():
    seen = set()
    for path, numbers in ran.items():          # a check may run a copy of the project in another folder
        if path == name or path.endswith("/" + name):
            seen |= numbers
    if not seen:                               # no check runs this file at all: that is another matter
        continue
    said = [n for n in ast.walk(tree) if isinstance(n, ast.Expr) and isinstance(n.value, ast.Call) and says(n.value, own) and words(n.value)]
    back = [n for n in ast.walk(tree) if task and handed_back(n)]
    # What the task quotes comes first: a case is written for the first few places only, and only for words of the task (P227).
    for rank, places in enumerate((back, said)):
        for n in sorted(places, key=lambda n: n.lineno):
            if seen.isdisjoint(range(n.lineno, n.end_lineno + 1)):
                found.append((rank, name, n.lineno, lines[n.lineno - 1].strip().replace("\t", " ")[:160]))

for _, name, number, text in sorted(found, key=lambda f: f[0]):
    print(name, number, text, sep="\t")
