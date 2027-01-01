"""What a compiler would say of the Python files named on the command line: names, functions and methods that are not there, and calls
with too many or too few values. It reads the files and runs nothing. It says only what is certain: whatever a program could still
make by itself while it runs (exec, setattr, import *, a base class) is left out."""
import ast
import builtins
import os
import symtable
import sys
import tokenize

MOST = 5
sources, trees, unread_files = {}, {}, ""
for name in sys.argv[1:]:
    text = ""
    try:
        text = tokenize.open(name).read()
        tree = ast.parse(text)
        symtable.symtable(text, name, "exec")  # it refuses what the first one lets through
        trees[name], sources[name] = tree, text
    except (OSError, ValueError, SyntaxError, RecursionError):
        unread_files += text
# Python has these before it looks into the folder: `import time` is not the time.py of the project. A folder with an __init__.py wins too.
there = set(sys.builtin_module_names) | {"_collections_abc", "abc", "codecs", "genericpath", "io", "os", "posixpath", "site", "stat"}
module = {name[:-3].replace("/", "."): name for name in trees if name[:-3] not in there and not os.path.isfile(name[:-3] + "/__init__.py")}
functions = (ast.FunctionDef, ast.AsyncFunctionDef)
said = {}


def loose(tree, inside=True):
    """Can names come into being that nobody can read in the file? `inside`: also in its objects."""
    own = {id(n.func) for n in ast.walk(tree) if isinstance(n, ast.Call) and isinstance(n.func, ast.Name) and n.func.id in ("setattr", "vars") and n.args and isinstance(n.args[0], ast.Name) and n.args[0].id == "self"}
    for n in ast.walk(tree):
        if isinstance(n, ast.ImportFrom) and any(a.name == "*" for a in n.names):
            return True
        if id(n) in own and not inside:
            continue
        if isinstance(n, ast.Name) and n.id in ("exec", "eval", "globals", "setattr", "locals", "vars", "__getattr__", "__dict__"):
            return True
        if isinstance(n, functions) and n.name in ("__getattr__", "__getattribute__") or isinstance(n, ast.Attribute) and n.attr in ("__dict__", "modules"):
            return True
    return False


def tables(table):
    yield table
    for child in table.get_children():
        yield from tables(child)


SCOPES = {ast.Lambda: "lambda", ast.GeneratorExp: "genexpr", ast.ListComp: "listcomp", ast.SetComp: "setcomp", ast.DictComp: "dictcomp"}


def owners(tree, known):
    """{id of a node: the function that it stands in}, named as symtable names it."""
    out, todo = {}, [(tree, ("top", 0), frozenset())]
    while todo:
        node, key, mine = todo.pop()
        out[id(node)] = None if isinstance(node, ast.Name) and node.id in mine else key  # set by the [... for x in ...] around it
        if hasattr(node, "generators"):
            mine = mine | {n.id for g in node.generators for n in ast.walk(g.target) if isinstance(n, ast.Name)}
        if type(node) in SCOPES or hasattr(node, "name") and isinstance(node, functions + (ast.ClassDef,)):
            inner = (SCOPES.get(type(node)) or node.name, node.lineno)
            if inner in known or type(node) not in SCOPES:  # a newer Python has no scope of its own for [x for x in y]
                key = inner
        todo += [(child, key, mine) for child in ast.iter_child_nodes(node)]
    return out


def shape(node):
    """(fewest, most or None, names, words) of a function as it is called; None when that is not certain."""
    a = node.args
    names = [x.arg for x in a.posonlyargs + a.args]
    must = len(names) - len(a.defaults)
    words = [x.arg for x, d in zip(a.kwonlyargs, a.kw_defaults) if d is None]
    return names, must, a.vararg is not None, {x.arg for x in a.kwonlyargs}, words, a.kwarg is not None


def written(name, node, first=0):
    args = ast.unparse(node.args)
    return f"{name}({', '.join(args.split(', ')[first:]) if first else args})"


class File:
    def __init__(self, name):
        self.name, self.tree, self.lines = name, trees[name], sources[name].split("\n")
        self.loose, self.open, self.has, self.calls, self.shown = loose(self.tree), loose(self.tree, False), set(), {}, []
        top = symtable.symtable(sources[name], name, "exec")
        for s in top.get_symbols():
            if s.is_assigned() or s.is_imported() or s.is_namespace():
                self.has.add(s.get_name())
        for t in tables(top):
            self.has.update(s.get_name() for s in t.get_symbols() if s.is_declared_global() and (s.is_assigned() or s.is_imported() or s.is_namespace()))
        # [last := x for x in y] sets `last` outside of the brackets, and symtable tells it only inside
        self.has.update(n.target.id for n in ast.walk(self.tree) if isinstance(n, ast.NamedExpr))
        self.table = top
        bound = [n.name for n in ast.walk(self.tree) if isinstance(n, functions + (ast.ClassDef,))]
        stored = {n.id for n in ast.walk(self.tree) if isinstance(n, ast.Name) and not isinstance(n.ctx, ast.Load)} | {n.arg for n in ast.walk(self.tree) if isinstance(n, ast.arg)}
        self.stored = stored
        for n in self.tree.body:
            once = hasattr(n, "name") and bound.count(n.name) == 1 and n.name not in stored
            if isinstance(n, functions):
                self.shown.append(written(n.name, n))
                if once and not n.decorator_list:
                    self.calls[n.name] = (shape(n), 0, written(n.name, n))
            elif isinstance(n, ast.ClassDef):
                start = [m for m in n.body if isinstance(m, functions) and m.name == "__init__"]
                self.shown.append(written(n.name, start[0], 1) if start else n.name)
                if once and start and len(start) == 1 and not n.decorator_list and not start[0].decorator_list and not n.bases and not n.keywords and not any(isinstance(m, functions) and m.name == "__new__" for m in n.body):
                    self.calls[n.name] = (shape(start[0]), 1, written(n.name, start[0], 1))
        self.shown += sorted(self.has - {x.split("(")[0] for x in self.shown} - self.imported())

    def imported(self):
        return {(a.asname or a.name).split(".")[0] for n in ast.walk(self.tree) if isinstance(n, (ast.Import, ast.ImportFrom)) for a in n.names}

    def say(self, node, what, more=""):
        line = self.lines[node.lineno - 1].strip()
        said.setdefault((self.name, node.lineno, what), f"{self.name} line {node.lineno}: {what}\n  {node.lineno} | {line[:160]}" + (f"\n  {more}" if more else ""))


files = {name: File(name) for name in trees}


def base_name(base):
    while isinstance(base, ast.Subscript):  # class Users(Repo[int])
        base = base.value
    return base.attr if isinstance(base, ast.Attribute) else getattr(base, "id", "")


below = {base_name(b) for f in files.values() for c in ast.walk(f.tree) if isinstance(c, ast.ClassDef) for b in c.bases}
below |= {base_name(n.value) for f in files.values() for n in ast.walk(f.tree) if isinstance(n, ast.Assign) and any(getattr(t, "id", "") in below for t in n.targets)}  # Base = Shape
below |= {a.name for f in files.values() for n in ast.walk(f.tree) if isinstance(n, ast.ImportFrom) for a in n.names if a.asname in below}  # from base import Shape as Base
given = set(dir(builtins)) | {"exit", "quit", "help", "copyright", "credits", "license"}  # Python adds the last ones when it starts, but not with -S, as here


def found(f, name):
    """The module of the project that `import name` brings into the file f; None when it is not certain which. A program in a folder looks beside
    itself first, and a changed sys.path may put a file of the same name before this one."""
    first, folder = name.split(".")[0], os.path.dirname(f.name)
    if name not in module or folder and (os.path.isfile(f"{folder}/{first}.py") or os.path.isdir(f"{folder}/{first}")):
        return None
    if any("sys.path" in text for text in sources.values()) and any(other.endswith("/" + module[name]) for other in trees):
        return None
    return files[module[name]]


def has(f):
    return f"{f.name} has: {', '.join(f.shown[:14])}"[:400] if f.shown else f"{f.name} has no function"


def body(c):
    """What stands in the body of a class, also in an `if`, `try` or `with` there, without what is inside its functions and classes."""
    todo = list(c.body)
    while todo:
        node = todo.pop()
        yield node
        if not isinstance(node, functions + (ast.ClassDef, ast.Lambda)):
            todo += ast.iter_child_nodes(node)


def about(node, me):
    """What is in this method and speaks of the same object: a function or class inside it may have a `self` of its own."""
    yield node
    for child in ast.iter_child_nodes(node):
        if not (isinstance(child, functions + (ast.Lambda,)) and any(isinstance(a, ast.arg) and a.arg == me for a in ast.walk(child.args))):
            yield from about(child, me)


def count(f, call, what, target):
    (names, must, many, words, need, any_word), first, text = target
    if any(isinstance(a, ast.Starred) for a in call.args) or any(k.arg is None for k in call.keywords):
        return
    given, names, must = len(call.args), names[first:], max(0, must - first)
    by_name = {k.arg for k in call.keywords}
    if given > len(names) and not many:
        f.say(call, f"{what} gets {given} values, and takes {len(names)}", "it is: " + text)
    elif wrong := sorted(by_name - set(names) - words) if not any_word else []:
        f.say(call, f"{what} has no parameter {wrong[0]}", "it is: " + text)
    elif lacks := [n for n in names[given:must] if n not in by_name] + [n for n in need if n not in by_name]:
        f.say(call, f"{what} is called without {', '.join(lacks)}", "it is: " + text)


def guarded(tree, error):
    """{id of each node in a `try` that goes on after this error, or in a `with` that expects it: assertRaises, pytest.raises, suppress}"""
    wide = (error, "Exception", "BaseException")
    out = {id(m) for n in ast.walk(tree) if type(n).__name__ in ("Try", "TryStar") and any(h.type is None or error in ast.unparse(h.type) or ast.unparse(h.type) in wide for h in n.handlers) for b in n.body for m in ast.walk(b)}
    for n in ast.walk(tree):
        if isinstance(n, ast.With) and any(isinstance(c := i.context_expr, ast.Call) and ast.unparse(c.func).split(".")[-1] in ("raises", "assertRaises", "assertRaisesRegex", "suppress")
                                           and any(w in ast.unparse(a) for a in c.args for w in wide) for i in n.items):
            out.update(id(m) for b in n.body for m in ast.walk(b))
    return out


def unread(tree):
    """{id of each node in an annotation that Python never looks at while the program runs}: those of the variables in a function, and all of them
    after `from __future__ import annotations`. Python 3.14 looks at none."""
    later = any(isinstance(n, ast.ImportFrom) and n.module == "__future__" and any(a.name == "annotations" for a in n.names) for n in tree.body)
    out, todo = set(), [(tree, later)]
    while todo:
        node, never = todo.pop()
        notes = [node.annotation] if isinstance(node, (ast.AnnAssign, ast.arg)) else [node.returns] if isinstance(node, functions) else []
        if never and (later or isinstance(node, ast.AnnAssign)):
            out.update(id(m) for n in notes if n for m in ast.walk(n))
        never = later or isinstance(node, functions) or never and not isinstance(node, ast.ClassDef)
        todo += [(child, never) for child in ast.iter_child_nodes(node)]
    return out

# What a file of the project can give to a module, or asks it for first: `config.level = 3`, `hasattr(config, "extra")`. Not what an object
# gets for itself with `self.`.
nodes = [n for f in files.values() for n in ast.walk(f.tree)]
given_later = {n.attr for n in nodes if isinstance(n, ast.Attribute) and not isinstance(n.ctx, ast.Load) and not (isinstance(n.value, ast.Name) and n.value.id in ("self", "cls"))}
asks = [n for n in nodes if isinstance(n, ast.Call) and isinstance(n.func, ast.Name) and n.func.id in ("hasattr", "getattr") and len(n.args) > 1]
given_later |= {n.args[1].value for n in asks if isinstance(n.args[1], ast.Constant) and isinstance(n.args[1].value, str)}

# and what every file then has: `builtins.shout = ...`, and the `_` of gettext.install("app")
given |= {n.attr for n in nodes if isinstance(n, ast.Attribute) and not isinstance(n.ctx, ast.Load) and isinstance(n.value, ast.Name) and n.value.id in ("builtins", "__builtins__")}
if any(isinstance(n, ast.Attribute) and n.attr == "install" for n in nodes) and any(isinstance(n, ast.Name) and n.id == "gettext" for n in nodes):
    given.add("_")


def filled(tree, alias):
    """The modules that get names here which nobody can read: setattr(config, key, value), config.__dict__.update(...)"""
    held = [n.args[0] for n in ast.walk(tree) if isinstance(n, ast.Call) and isinstance(n.func, ast.Name) and n.func.id in ("setattr", "vars") and n.args]
    held += [n.value for n in ast.walk(tree) if isinstance(n, ast.Attribute) and n.attr == "__dict__"]
    return {alias[n.id] for n in held if isinstance(n, ast.Name) and n.id in alias}


set_here = {n.attr for g in files.values() for n in ast.walk(g.tree) if isinstance(n, ast.Attribute) and not isinstance(n.ctx, ast.Load)}

# before anything is said: which modules are filled from outside
for f in files.values():
    for other in filled(f.tree, {a.asname or a.name: files[module[a.name]] for n in ast.walk(f.tree) if isinstance(n, ast.Import) for a in n.names if a.name in module}):
        other.open = True

for f in files.values():
    alias, taken, may_fail = {}, {}, guarded(f.tree, "ImportError")
    for n in ast.walk(f.tree):
        if isinstance(n, ast.Import):
            for a in n.names:
                if (other := found(f, a.name)) and (a.asname or "." not in a.name):
                    alias[a.asname or a.name] = other
        elif isinstance(n, ast.ImportFrom) and not n.level and (other := found(f, n.module)):
            for a in n.names:
                if a.name == "*" or f"{n.module}.{a.name}" in module:
                    continue
                if a.name not in other.has | given_later and not other.open and not a.name.startswith("__") and id(n) not in may_fail:
                    f.say(n, f"{a.name} is not in {other.name}", has(other))
                elif a.name in other.calls:
                    taken[a.asname or a.name] = other.calls[a.name]
    names = [(a.asname or a.name).split(".")[0] for n in ast.walk(f.tree) if isinstance(n, (ast.Import, ast.ImportFrom)) for a in n.names]
    mine = {n.name for n in ast.walk(f.tree) if isinstance(n, functions + (ast.ClassDef,))}
    sure = lambda name: name not in f.stored and names.count(name) < 2 and name not in mine
    tried, refused = guarded(f.tree, "AttributeError"), guarded(f.tree, "TypeError")
    for n in ast.walk(f.tree):
        if isinstance(n, ast.Attribute) and isinstance(n.value, ast.Name) and n.value.id in alias and sure(n.value.id):
            other = alias[n.value.id]
            if n.attr not in other.has | given_later and not other.open and id(n) not in tried and not n.attr.startswith("__") and isinstance(n.ctx, ast.Load):
                f.say(n, f"{n.attr} is not in {other.name}", has(other))
        if isinstance(n, ast.Call) and id(n) not in refused:
            if isinstance(n.func, ast.Name) and n.func.id in taken and sure(n.func.id):
                count(f, n, n.func.id, taken[n.func.id])
            elif isinstance(n.func, ast.Name) and n.func.id in f.calls and n.func.id not in names:
                count(f, n, n.func.id, f.calls[n.func.id])
            elif isinstance(n.func, ast.Attribute) and isinstance(n.func.value, ast.Name) and n.func.value.id in alias and sure(n.func.value.id):
                target = alias[n.func.value.id].calls.get(n.func.attr)
                if target:
                    count(f, n, n.func.attr, target)
    if f.open:
        continue
    # names that are nowhere
    lost = {}
    for t in tables(f.table):  # each function on its own: `t` may be lost in one and right in the next
        # is_global alone is true for everything in a function that is named "top"
        here = {s.get_name() for s in t.get_symbols() if s.is_referenced() and s.is_global() | (t.get_type() == "module") and s.get_name() not in f.has
                and (s.is_declared_global() or not (s.is_assigned() or s.is_parameter() or s.is_imported() or s.is_namespace()))
                and s.get_name() not in given and not s.get_name().startswith("__")}
        key = ("top", 0) if t.get_type() == "module" else (t.get_name(), t.get_lineno())
        lost[key] = lost[key] & here if key in lost else here
    scope = owners(f.tree, lost)
    looked_for = guarded(f.tree, "NameError") | unread(f.tree)
    for n in ast.walk(f.tree):
        if isinstance(n, ast.Name) and isinstance(n.ctx, ast.Load) and id(n) not in looked_for and n.id in lost.get(scope.get(id(n), ("top", 0)), ()):
            f.say(n, f"{n.id} is not defined")
    if f.loose:
        continue
    # methods that a class does not have
    for c in ast.walk(f.tree):
        if not isinstance(c, ast.ClassDef) or c.bases or c.keywords or c.decorator_list or c.name in below or c.name in unread_files:  # a class that builds on it may bring the method
            continue
        if any(isinstance(n, ast.Attribute) and n.attr == "__setattr__" for n in ast.walk(c)):  # object.__setattr__(self, name, value)
            continue
        own = {n.name for n in body(c) if isinstance(n, functions + (ast.ClassDef,))} | {n.id for m in c.body for n in ast.walk(m) if isinstance(n, ast.Name) and not isinstance(n.ctx, ast.Load)}
        own |= {(a.asname or a.name).split(".")[0] for n in body(c) if isinstance(n, (ast.Import, ast.ImportFrom)) for a in n.names}
        for m in c.body:
            if isinstance(m, functions) and not m.decorator_list and m.args.args:
                me = m.args.args[0].arg
                for n in about(m, me):
                    if isinstance(n, ast.Call) and isinstance(n.func, ast.Attribute) and isinstance(n.func.value, ast.Name) and n.func.value.id == me:
                        if n.func.attr not in own | set_here | given_later and id(n) not in tried and not hasattr(object, n.func.attr):
                            f.say(n, f"{me}.{n.func.attr} is not in the class {c.name}", f"{c.name} has: {', '.join(sorted(own))}"[:400])

rows = [said[key] for key in sorted(said)]
print("\n".join(rows[:MOST] + ([f"and {len(rows) - MOST} more like these"] if len(rows) > MOST else [])))
