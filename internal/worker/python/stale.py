"""Names that are read in a loop after an earlier loop of the same function set them, and that nothing else sets: they still have the value of
the last round of that loop. Python says nothing, and the program prints the same value on every line. It reads the files named on the
command line and runs nothing. It says only what is certain: a name that is set anywhere else, that the program looks at between the two
loops, or that a `break` may have stopped at, is left out."""
import ast
import sys
import tokenize

MOST = 5
functions = (ast.FunctionDef, ast.AsyncFunctionDef)
comprehensions = (ast.ListComp, ast.SetComp, ast.DictComp, ast.GeneratorExp)
scopes = functions + (ast.ClassDef, ast.Lambda)
loops = (ast.For, ast.AsyncFor, ast.While)


def own(node, mine=frozenset()):
    """(node, names that a comprehension around it has for itself), without what is inside a function or class in it"""
    yield node, mine
    if isinstance(node, scopes):
        return
    if hasattr(node, "generators"):
        mine = mine | {n.id for g in node.generators for n in ast.walk(g.target) if isinstance(n, ast.Name)}
    for child in ast.iter_child_nodes(node):
        yield from own(child, mine)


def reads(parts, name, mine=frozenset()):
    return [n for part in parts for n, its in own(part, mine) if isinstance(n, ast.Name) and isinstance(n.ctx, ast.Load) and n.id == name and name not in its]


def repeated(node):
    """What a loop does in each of its rounds. What it goes through is not part of it."""
    if isinstance(node, loops):
        return node.body
    first, *others = node.generators
    made = [node.key, node.value] if isinstance(node, ast.DictComp) else [node.elt]
    return made + first.ifs + [part for g in others for part in [g.iter] + g.ifs]


def header(node):
    return [node.iter] if isinstance(node, (ast.For, ast.AsyncFor)) else [node.test] if isinstance(node, ast.While) else [node.generators[0].iter]


def set_by(node):
    """the names that this node sets, other than by a Name"""
    if isinstance(node, functions + (ast.ClassDef,)):
        return [node.name]
    if isinstance(node, (ast.Import, ast.ImportFrom)):
        return [(a.asname or a.name).split(".")[0] for a in node.names]
    return [getattr(node, "rest", None) if type(node).__name__ == "MatchMapping" else getattr(node, "name", None)]


def breaks(statements):
    """Is there a `break` that ends the loop with these statements?"""
    for n in statements:
        if isinstance(n, ast.Break):
            return True
        if isinstance(n, loops):
            if breaks(n.orelse):
                return True
        elif not isinstance(n, scopes) and breaks(list(ast.iter_child_nodes(n))):
            return True
    return False


def apart(tree):
    """{id of a node: the ways through `if`, `try` and `match` that lead to it}"""
    out, todo = {}, [(tree, {})]
    while todo:
        node, way = todo.pop()
        out[id(node)] = way
        for field, value in ast.iter_fields(node):
            for child in value if isinstance(value, list) else [value]:
                if not isinstance(child, ast.AST):
                    continue
                if isinstance(node, ast.If) and field != "test":
                    todo.append((child, {**way, id(node): field}))
                elif field == "handlers" or field == "cases":
                    todo.append((child, {**way, id(node): id(child)}))
                elif type(node).__name__.startswith("Try") and field in ("body", "orelse"):
                    todo.append((child, {**way, id(node): "body"}))
                else:
                    todo.append((child, way))
    return out


def position(node):
    return node.lineno, node.col_offset


def stale(tree):
    """(name, the loop that set it, the first read of it in a later loop)"""
    everything = list(ast.walk(tree))
    # names that come into being in a way that nobody can read here
    if any(isinstance(n, ast.Name) and n.id in ("exec", "eval", "globals", "locals", "vars") or isinstance(n, ast.ImportFrom) and any(a.name == "*" for a in n.names) for n in everything):
        return
    elsewhere = {name for n in everything if isinstance(n, (ast.Global, ast.Nonlocal)) for name in n.names}
    ways = apart(tree)
    for scope in [tree] + [n for n in everything if isinstance(n, functions)]:
        nodes = [n for statement in scope.body for n, _ in own(statement)]
        stores = {}
        for n, mine in (pair for statement in scope.body for pair in own(statement)):
            if isinstance(n, ast.Name) and not isinstance(n.ctx, ast.Load) and n.id not in mine:
                stores.setdefault(n.id, []).append(n)
        other = elsewhere | {name for n in nodes for name in set_by(n)}
        other |= {n.target.id for n in nodes if isinstance(n, ast.NamedExpr)}
        if isinstance(scope, functions):
            other |= {a.arg for a in ast.walk(scope.args) if isinstance(a, ast.arg)}
        fors = [n for n in nodes if isinstance(n, (ast.For, ast.AsyncFor))]
        in_header = {id(m) for n in fors for m in ast.walk(n.iter)}
        later_loops = sorted((n for n in nodes if isinstance(n, loops + comprehensions) and id(n) not in in_header), key=position)
        for first in fors:
            target = {id(n) for n in ast.walk(first.target)}
            if breaks(first.body):
                continue  # it stopped where it found something, and that is used
            for name, sets in stores.items():
                if name in other or name.startswith("_") or not all(id(s) in target for s in sets):
                    continue
                looked = sorted((n for n in reads(scope.body, name) if n.lineno > first.end_lineno), key=position)
                if not looked:
                    continue
                for later in later_loops:
                    if later.lineno <= first.end_lineno or any(ways[id(first)].get(k, v) != v for k, v in ways[id(later)].items()):
                        continue
                    its = {n.id for g in getattr(later, "generators", []) for n in ast.walk(g.target) if isinstance(n, ast.Name)}
                    inside = sorted(reads(repeated(later), name, frozenset(its)), key=position)
                    # the program looked at it before this loop, or goes through it here: it knows that it still has it
                    if inside and not reads(header(later), name) and position(looked[0]) >= position(later):
                        yield name, first, inside[0]
                        break


said = {}
for path in sys.argv[1:]:
    try:
        text = tokenize.open(path).read()
        lines = text.split("\n")
        for name, first, read in stale(ast.parse(text)):
            said.setdefault((path, read.lineno, name), f"{path} line {read.lineno}: {name} still has the value of the last round of the loop of line {first.lineno}\n"
                            f"  {read.lineno} | {lines[read.lineno - 1].strip()[:160]}\n  {first.lineno} | {lines[first.lineno - 1].strip()[:160]}")
    except (OSError, ValueError, SyntaxError, RecursionError):
        pass

rows = [said[key] for key in sorted(said)]
print("\n".join(rows[:MOST] + ([f"and {len(rows) - MOST} more like these"] if len(rows) > MOST else [])))
