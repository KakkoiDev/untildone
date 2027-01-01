"""Arguments: Python files of the project. Standard input: PATH<tab>LINE for each line that was run. Prints FILE<tab>LINE<tab>TEXT for each
place that says something to the person who uses the program and that was never run."""
import ast
import sys
import tokenize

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

for name, (tree, lines) in trees.items():
    seen = set()
    for path, numbers in ran.items():          # a check may run a copy of the project in another folder
        if path == name or path.endswith("/" + name):
            seen |= numbers
    if not seen:                               # no check runs this file at all: that is another matter
        continue
    places = [n for n in ast.walk(tree) if isinstance(n, ast.Expr) and isinstance(n.value, ast.Call) and says(n.value, own) and words(n.value)]
    for n in sorted(places, key=lambda n: n.lineno):
        if seen.isdisjoint(range(n.lineno, n.end_lineno + 1)):
            print(name, n.lineno, lines[n.lineno - 1].strip().replace("\t", " ")[:160], sep="\t")
