"""Loaded by Python itself while a check runs (PYTHONPATH). A failed `assert a == b` then also says what a really was, and a command
that the program started and that failed leaves what it printed, for the harness: a program that keeps the output of the command
to itself hides the one message that says what is wrong.

Plain Python shows only the line that failed. A tiny model cannot work out the value in its head; with it, it can compare.
"""
import sys


def _difference(actual, wanted):
    """What separates two strings, in words. A 0.8B model shown 'Hello, Ana!' and 'Hello, Ana' kept adding spaces."""
    import difflib
    case = "all letters must be CAPITALS" if wanted.isupper() else "all letters must be lower case" if wanted.islower() else "upper and lower case differ"
    if actual.lower() == wanted.lower():
        return "only this: " + case
    if actual.split() == wanted.split():
        return "only spaces or line breaks differ"
    out = []
    if wanted.isupper() and not actual.isupper() or wanted.islower() and not actual.islower():
        out.append(case)                       # said once, instead of letter by letter
        actual = actual.upper() if wanted.isupper() else actual.lower()
    parts = []                                 # a letter or two in common is chance: 'Hi' -> 'Hello, ', not "'i' after 'H' must be 'ello, '"
    for kind, a, b, c, d in difflib.SequenceMatcher(None, actual, wanted, autojunk=False).get_opcodes():
        if kind == "equal" and b - a > 2 or not parts or parts[-1][0] == "equal":
            parts.append(["equal" if kind == "equal" and b - a > 2 else "", a, b, c, d])
        else:
            parts[-1][2], parts[-1][4] = b, d
    for kind, a, b, c, d in parts:
        if not kind:                           # what is the same at either end of the part is not said
            kind = "delete" if c == d else "insert" if a == b else "replace"
            if actual[a:b].startswith(wanted[c:d]):
                kind, a = "delete", a + d - c
            elif wanted[c:d].startswith(actual[a:b]):
                kind, a, c = "insert", b, c + b - a
            kind = "equal" if a == b and c == d else kind
        at = "at the start" if a == 0 else "at the end" if b == len(actual) else f"after {actual[max(0, a - 12):a]!r}"
        if kind == "delete":
            out.append(f"{actual[a:b]!r} {at} is too much")
        elif kind == "insert":
            out.append(f"{wanted[c:d]!r} is missing {at}")
        elif kind == "replace":
            out.append(f"{actual[a:b]!r} {at} must be {wanted[c:d]!r}")
    return "; ".join(out) if len(out) <= 3 else ""


def _arguments():
    try:
        return sys.orig_argv
    except AttributeError:                     # Python 3.9
        import ctypes
        count, values = ctypes.c_int(), ctypes.POINTER(ctypes.c_wchar_p)()
        ctypes.pythonapi.Py_GetArgcArgv(ctypes.byref(count), ctypes.byref(values))
        return values[:count.value]


def _homes(name):
    """The installed packages that hold a module of this name, as it is on this machine."""
    import glob
    import os
    found = []
    for folder in sys.path:
        if not os.path.isdir(folder) or len(found) >= 3:
            continue
        for path in sorted(glob.glob(os.path.join(glob.escape(folder), "*", glob.escape(name) + "*")))[:20]:
            package, module = os.path.basename(os.path.dirname(path)), os.path.basename(path)
            inside = os.path.isfile(os.path.join(path, "__init__.py")) if module == name else module.split(".")[0] == name and module.endswith((".py", ".so", ".pyd"))
            if inside and package.isidentifier() and os.path.isfile(os.path.join(os.path.dirname(path), "__init__.py")) and package not in found:
                found.append(package)
    return found


def _where(kind, error):
    """A name that is not there, and where this machine has it: a small model writes `import ImageOps` for ever."""
    import importlib.util
    name = getattr(error, "name", None) or ""
    if not name and issubclass(kind, NameError) and "name '" in str(error):  # the Python of a Mac (3.9) has the name in the message only
        name = str(error).split("name '")[1].split("'")[0]
    if issubclass(kind, ImportError) and " from '" in str(error):            # cannot import name 'g' from 'package.module'
        module, name = str(error).split(" from '")[1].split("'")[0], str(error).split("'")[1]
        holders = sorted(m for m, value in list(sys.modules.items()) if m.split(".")[0] == module.split(".")[0] and m != module and hasattr(value, name))
        if holders and name.isidentifier():
            print(f'WHERE IT IS: {module} has no {name}. These have one: {", ".join(holders[:4])}', file=sys.stderr)
    elif not name.isidentifier():
        return
    elif issubclass(kind, ModuleNotFoundError):
        for package in _homes(name):
            print(f'WHERE IT IS: there is no module {name} of its own. It is part of {package}: write "from {package} import {name}"', file=sys.stderr)
    elif issubclass(kind, NameError):
        if name in sys.stdlib_module_names if hasattr(sys, "stdlib_module_names") else importlib.util.find_spec(name):
            print(f'WHERE IT IS: {name} is a module that was not imported: add "import {name}"', file=sys.stderr)
            return
        for package in _homes(name):
            print(f'WHERE IT IS: {name} is a module of {package} that was not imported: add "from {package} import {name}"', file=sys.stderr)


def _show(value, deep=True):
    """repr, but of an object that has none of its own what it holds: <tokens.Token object at 0x1063063c0> tells nothing, and differs each time."""
    kind = type(value)
    if kind.__repr__ is object.__repr__ and hasattr(value, "__dict__"):
        held = ", ".join(f"{name}={_show(one, False) if deep else type(one).__name__ if type(one).__repr__ is object.__repr__ else repr(one)[:40]}" for name, one in list(vars(value).items())[:6])
        return f"{kind.__name__}({held})"
    if kind in (list, tuple) and value and any(type(one).__repr__ is object.__repr__ for one in value[:4]):
        return f"[{', '.join(_show(one, deep and len(value) < 4) for one in value[:4])}{f', ... {len(value)} in all' if len(value) > 4 else ''}]"
    import re
    return re.sub(r"<([\w.]+) object at 0x[0-9a-fA-F]+>", r"\1(...)", repr(value))


def _brief(value, deep=True):
    """_show for an error that the program goes on after: it calls nothing of the program, reads little, and is only a text."""
    kind = type(value)
    if kind in (str, bytes):
        return repr(value[:200])
    if kind in (int, float, bool, type(None)):
        return repr(value)
    if not deep:
        return kind.__name__
    if kind in (list, tuple, set, dict):
        out = []
        for one in value:
            if len(out) == 8:
                out.append(f"... {len(value)} in all")
                break
            out.append(f"{_brief(one, False)}: {_brief(value[one], False)}" if kind is dict else _brief(one, False))
        return ("[%s]" if kind is list else "(%s)" if kind is tuple else "{%s}") % ", ".join(out)
    try:
        held = list(object.__getattribute__(value, "__dict__").items())[:6]
    except Exception:
        held = []
    return f"{kind.__name__}({', '.join(f'{name}={_brief(one, False)}' for name, one in held)})"


_caught = []                                   # the last error that the project itself caught


def _remember():
    """Python 3.12 and later tell each error that is caught. A program may give it back as a value and end itself much later.

    What is kept are texts, never the error: it holds the frames, and they hold all that their functions had. A file that the program does not close
    is closed when its function ends; with the error kept here it stayed open, and what was written into it was not there when the program read it."""
    import os
    here, watch, own, seen = os.getcwd() + os.sep, sys.monitoring, {}, [0]
    watch.use_tool_id(4, "untildone")

    def ours(name):
        if name not in own:
            path = os.path.abspath(name)
            own[name] = name[:1] != "<" and path.startswith(here) and os.sep + ".untildone" + os.sep not in path and "site-packages" not in path
        return own[name]

    def note(code, offset, error):
        try:
            if not ours(code.co_filename) or isinstance(error, SystemExit):
                return
            seen[0] += 1
            trace, whole, rows = error.__traceback__, [], []
            while trace:                       # an error that passes a thousand calls with a `finally` comes here a thousand times: nothing is asked on the way
                whole.append(trace)
                trace = trace.tb_next
            while whole and len(rows) < 4:
                trace = whole.pop()
                if ours(trace.tb_frame.f_code.co_filename):
                    rows.insert(0, (trace.tb_frame, trace.tb_lineno))
            way = []
            for frame, number in rows:
                held = {}
                if seen[0] <= 2000:            # a program that catches errors all the time must not become slow
                    for name, value in list(frame.f_locals.items())[:8]:
                        if name != "self" and name[:1] != "_" and not isinstance(value, (type(sys), type(ours), type)):
                            held[name] = _brief(value)[:200]
                    if "self" in frame.f_locals:
                        for name, value in list(getattr(frame.f_locals["self"], "__dict__", {}).items())[:12]:
                            if type(value) in (int, str, float, bool, type(None)):
                                held[f"self.{name}"] = _brief(value)[:200]
                way.append((frame.f_code.co_filename, number, frame.f_code.co_name, held))
            _caught[:] = [(f"{type(error).__name__}: {error}"[:300], way)]
        except Exception:
            pass

    watch.register_callback(4, watch.events.EXCEPTION_HANDLED, note)
    watch.set_events(4, watch.events.EXCEPTION_HANDLED)


def _hidden():
    """The error that is being handled while the program ends itself: `except Exception: print("cannot read line 1"); sys.exit(1)`, or the last
    one that it caught before."""
    import linecache
    import os
    kind, error, trace = sys.exc_info()
    if error is None and _caught:
        said, way = _caught[0]
        return {"error": said, "before": True, "way": [{"file": os.path.relpath(name), "line": number, "in": function,
                "text": linecache.getline(os.path.abspath(name), number).strip()[:160], "values": held} for name, number, function, held in way]}
    if error is None or issubclass(kind, SystemExit):
        return None
    here, rows = os.getcwd() + os.sep, []
    while trace:
        frame, number = trace.tb_frame, trace.tb_lineno
        path = os.path.abspath(frame.f_code.co_filename)
        if frame.f_code.co_filename[:1] != "<" and path.startswith(here) and os.sep + ".untildone" + os.sep not in path and "site-packages" not in path:
            import types
            own = {name: value for name, value in list(frame.f_locals.items())[:8] if name != "self"}
            if "self" in frame.f_locals:       # all that it holds would hide the rest
                own.update({f"self.{name}": value for name, value in list(getattr(frame.f_locals["self"], "__dict__", {}).items())[:12] if isinstance(value, (int, str, float, type(None)))})
            held = {name: _show(value)[:200] for name, value in own.items()
                    if not name.startswith("_") and not isinstance(value, (types.ModuleType, types.FunctionType, type))}
            rows.append({"file": os.path.relpath(path), "line": number, "in": frame.f_code.co_name, "text": linecache.getline(path, number).strip()[:160], "values": held})
        trace = trace.tb_next
    return {"error": f"{kind.__name__}: {error}"[:300], "way": rows[-4:], "before": False}


def _values(trace):
    """What the names in the line that failed held, in the innermost line of a file of this project: what a debugger shows."""
    import linecache
    import os
    import re
    import types
    here, frames = os.getcwd() + os.sep, []
    while trace:
        frames.append((trace.tb_frame, trace.tb_lineno))
        trace = trace.tb_next
    for frame, number in reversed(frames):
        path = os.path.abspath(frame.f_code.co_filename)
        if not path.startswith(here) or os.sep + ".untildone" + os.sep in path or "site-packages" in path:
            continue
        line, shown = linecache.getline(path, number).strip(), 0
        for name in dict.fromkeys(re.findall(r"[A-Za-z_]\w*", re.sub(r"""(["']).*?\1""", "", line))):
            if name not in frame.f_locals and (frame.f_code.co_name != "<module>" or name not in frame.f_globals):
                continue
            value = frame.f_locals.get(name, frame.f_globals.get(name))
            if isinstance(value, (types.ModuleType, types.FunctionType, types.BuiltinFunctionType, type)) or shown >= 5:
                continue
            text = _show(value)
            if shown == 0:
                print(f"VALUES at {os.path.relpath(path)} line {number}: {line}"[:300], file=sys.stderr)
            print(f"  {name} = {text[:240]}{' ...' if len(text) > 240 else ''}", file=sys.stderr)
            shown += 1
        return


def _explain(kind, error, trace):
    _print_error(kind, error, trace)
    try:
        import os
        if trace and os.environ.get("UNTILDONE_REACHED"):          # how far the script got, for the harness only
            with open(os.environ["UNTILDONE_REACHED"], "a") as out:
                out.write(f"{trace.tb_frame.f_code.co_filename}\t{trace.tb_lineno}\n")
        if issubclass(kind, (ImportError, NameError)):
            _where(kind, error)
        if not issubclass(kind, AssertionError):
            if not issubclass(kind, (ImportError, SyntaxError, KeyboardInterrupt)):
                _values(trace)
            return
        import ast
        import linecache
        while trace.tb_next:
            trace = trace.tb_next
        frame, line = trace.tb_frame, trace.tb_lineno
        source = "".join(linecache.getlines(frame.f_code.co_filename))
        if frame.f_code.co_filename == "<string>" and "-c" in _arguments():
            source = _arguments()[_arguments().index("-c") + 1]
        nodes = [n for n in ast.walk(ast.parse(source)) if isinstance(n, ast.Assert) and n.lineno <= line <= n.end_lineno]
        tests = nodes[-1].test.values if isinstance(nodes[-1].test, ast.BoolOp) else [nodes[-1].test]
        for test in tests:
            if not isinstance(test, ast.Compare):
                continue
            value = lambda node: eval(compile(ast.Expression(node), "<check>", "eval"), frame.f_globals, frame.f_locals)
            if value(test):
                continue
            found = []
            for node in [test.left, *test.comparators]:
                if not isinstance(node, ast.Constant):
                    found.append(value(node))
                    print(f"ACTUAL VALUE: {ast.unparse(node)} is {found[-1]!r}"[:400], file=sys.stderr)
            wanted = [n for n in test.comparators if isinstance(n, ast.Constant)]
            if wanted:
                print(f"EXPECTED VALUE: {wanted[0].value!r}"[:400], file=sys.stderr)
                if isinstance(test.ops[0], ast.Eq) and len(found) == 1 and isinstance(found[0], str) and isinstance(wanted[0].value, str):
                    words = _difference(found[0][:2000], wanted[0].value[:2000])
                    print(f"DIFFERENCE: {words}"[:400], file=sys.stderr) if words else None
            break
    except Exception:
        pass          # only ever an extra; the normal traceback is already printed


def _overhear():
    """Notes commands that end with an error and whose output the program caught. Nothing the program prints or gets changes."""
    import os
    path = os.environ.get("UNTILDONE_SAID")
    if not path:
        return

    def note(command, code, *printed):
        try:
            text = ""
            for one in printed:
                if one and not text.strip():
                    text = one.decode("utf-8", "replace") if isinstance(one, bytes) else str(one)
            if not code or not text.strip():
                return                         # it printed where everyone can see, or it said nothing
            if not isinstance(command, str):
                command = " ".join(str(word) for word in command)
            import json
            with open(path, "a") as out:
                out.write(json.dumps({"command": command[:300], "exit": code, "said": text.strip()[-500:]}) + "\n")
        except Exception:
            pass

    def listen(subprocess):
        done, failed = subprocess.CompletedProcess.__init__, subprocess.CalledProcessError.__init__

        def completed(self, args, returncode, stdout=None, stderr=None):
            done(self, args, returncode, stdout, stderr)
            note(args, returncode, stderr, stdout)

        def called(self, returncode, cmd, output=None, stderr=None):
            failed(self, returncode, cmd, output, stderr)
            note(cmd, returncode, stderr, output)

        subprocess.CompletedProcess.__init__, subprocess.CalledProcessError.__init__ = completed, called

    if "subprocess" in sys.modules:
        listen(sys.modules["subprocess"])
        return

    class Later:
        """Waits until the program itself imports subprocess. To import it here would bring select, signal, types and twenty more along, and a file
        of the project with such a name would then not be found: `import select` gave the program the one of Python."""
        @staticmethod
        def find_spec(name, path=None, target=None):
            if name != "subprocess":
                return None
            sys.meta_path.remove(Later)
            for finder in list(sys.meta_path):
                spec = finder.find_spec(name, path, target)
                if spec:
                    break
            else:
                return None
            load = getattr(spec.loader, "exec_module", None)

            def exec_module(module):
                load(module)
                try:
                    listen(module)
                except Exception:
                    pass
            try:
                spec.loader.exec_module = exec_module
            except Exception:
                pass
            return spec

    sys.meta_path.insert(0, Later)


def _leaves():
    """Notes where the program ended itself with an error, and with which values: a traceback for an exit that was meant."""
    import os
    path = os.environ.get("UNTILDONE_SAID")
    if not path:
        return
    leave = sys.exit
    if os.path.exists(path) and os.path.getsize(path):
        with open(path, "a") as out:           # the check went on after what is noted there
            out.write('{"ran": 1}\n')
    try:
        _remember()
    except Exception:
        pass                                   # an older Python, or a debugger has the place

    def exit(code=None):
        try:
            frame = sys._getframe(1)
            file = os.path.abspath(frame.f_code.co_filename)
            if code not in (None, 0) and file.startswith(os.getcwd() + os.sep):
                import json
                import types
                values = {}
                for name, value in frame.f_locals.items():
                    if not name.startswith("_") and not isinstance(value, (types.ModuleType, types.FunctionType, type)) and len(values) < 5:
                        values[name] = _show(value)[:160]
                row, hidden = {"left": os.path.relpath(file), "line": frame.f_lineno, "in": frame.f_code.co_name, "code": repr(code)[:120], "values": values}, _hidden()
                with open(path, "a") as out:
                    out.write(json.dumps({**row, "hidden": hidden} if hidden else row) + "\n")
        except Exception:
            pass
        leave(code)

    sys.exit = exit


def _imported():
    """A program that ends itself with 0 while a test only imports it ends the test too, before it has tested anything: that passed."""
    import builtins
    import os

    class Ended(SystemExit):
        said = ""

        @property
        def code(self):
            try:
                sys._getframe(1)               # a test that catches it gets what it was
            except ValueError:                 # Python itself asks, at the very end: nobody caught it
                return self.said
            return self.args[0] if self.args else None

    def more(frame):
        """Something comes after the import: `import app` alone, in a main.py, starts a program."""
        import dis
        return any(i.offset > frame.f_lasti and i.opname.startswith(("CALL", "RAISE", "COMPARE", "POP_JUMP", "IMPORT_NAME", "LOAD_ASSERTION"))
                   for i in dis.get_instructions(frame.f_code))

    def looks(frame):
        """A test called the program (the rule exit-in-test), and what it looks at comes after that: `assert add(2, 3) == 5`. A program of several
        files ends itself like this as well, after it has printed how it is used: so only in what is called a test, or comes from the command line."""
        import dis
        import re
        name = os.path.basename(frame.f_code.co_filename)
        if not (name[:1] == "<" or re.search("test|spec|check|verif", name, re.I)) or "exit-in-test" in re.split("[, ]", os.environ.get("UNTILDONE_WITHOUT", "")):
            return False
        steps, last = list(dis.get_instructions(frame.f_code)), frame.f_lasti
        after = [i for i in steps if i.offset > last]
        if after and after[0].opname == "POP_TOP":
            # `if word == "help": commands.show_help()` in a checklist.py: nobody looks at what came of it there, and what comes after the `if` is for
            # another word. The `if __name__ == "__main__"` around a whole test is none of these, and a loop comes back to what it compares.
            for n, one in enumerate(steps):
                if one.offset < last and one.opname.startswith("POP_JUMP") and isinstance(one.argval, int) and one.argval > last and not any(i.argval == "__name__" for i in steps[max(0, n - 6):n]):
                    body = [i for i in after if i.offset < one.argval]
                    if not any("JUMP_BACKWARD" in i.opname or i.opname == "JUMP_ABSOLUTE" for i in body):
                        after = body
        return any(i.opname in ("RAISE_VARARGS", "COMPARE_OP") for i in after)

    def refuse(code, frame, left):
        """Raises Ended when the program left in the frame `left` while it was imported from `frame` or from what called that,
        or while a test called it."""
        try:
            file, inside, tested, called, loads = os.path.abspath(left.f_code.co_filename), os.getcwd() + os.sep, False, frame, True
            while frame and "importlib" not in frame.f_code.co_filename:
                frame = frame.f_back
            if not frame:                      # nothing is being imported: the program was called
                frame, loads = called, False
            while frame and frame.f_globals.get("__name__") != "__main__":
                # `python3 -m unittest` does nothing in its __main__ after it has called what loads and runs the tests
                tested = tested or "importlib" not in frame.f_code.co_filename and not os.path.abspath(frame.f_code.co_filename).startswith(inside) and more(frame)
                frame = frame.f_back
            if code in (None, 0, False) and frame and file.startswith(inside) and file != os.path.abspath(frame.f_code.co_filename) and ((tested or more(frame)) if loads else looks(frame)):
                out = Ended(code)
                name = os.path.relpath(file)
                out.said = (f"{name} ended everything while it was only imported, so nothing after the import was tested. "
                            f"Put what starts the program in {name} under: if __name__ == \"__main__\":") if loads else (
                            f"{name} ended everything in {called.f_code.co_name}, which the test had called, so the test saw no result. "
                            f"Return the result there, and do not call exit.")
                raise out
        except (AttributeError, OSError, ValueError):
            pass

    def ends(leave):
        def exit(code=None):
            frame = sys._getframe(1)
            if frame.f_code.co_name == "exit" and frame.f_code.co_filename == __file__:
                frame = frame.f_back           # the one of _leaves
            refuse(code, frame, frame)
            leave(code)
        return exit

    external = sys.modules["_frozen_importlib_external"]
    load = external.SourceFileLoader.exec_module

    def exec_module(self, module):
        try:
            load(self, module)
        except SystemExit as error:            # `raise SystemExit(main())` calls no exit
            trace = error.__traceback__
            while trace.tb_next:
                trace = trace.tb_next
            if type(error) is SystemExit:
                refuse(error.code, sys._getframe(0), trace.tb_frame)
            raise

    # Python leaves the lines of its own import out of a traceback, and those of this one with them.
    exec_module.__code__ = exec_module.__code__.replace(co_filename="<frozen importlib._bootstrap_external>")
    external.SourceFileLoader.exec_module = exec_module
    sys.exit = ends(sys.exit)
    for name in ("exit", "quit"):
        if hasattr(builtins, name):
            setattr(builtins, name, ends(getattr(builtins, name)))


def _older(theirs, write):
    """The lines that are run, before Python 3.12 (a Mac has 3.9): with the trace of a debugger. A function of which each line was run is not
    traced any more, so that a loop that runs for long does not become slow."""
    import _thread
    left, names = {}, {}

    def lines(code):
        """The lines of this code, from the table that Python has of them."""
        if hasattr(code, "co_lines"):
            return {line for _, _, line in code.co_lines() if line}
        line, found = code.co_firstlineno, set()
        for step, more in zip(code.co_lnotab[::2], code.co_lnotab[1::2]):
            if step:
                found.add(line)
            line += more - 256 if more > 127 else more
        return found | {line}

    def called(frame, event, value):
        code = frame.f_code
        if code not in left:
            name = code.co_filename
            if name not in names:
                names[name] = theirs(name)
            left[code] = lines(code) if names[name] else set()
        return inside if left[code] else None

    def inside(frame, event, value):
        code = frame.f_code
        if event == "line" and frame.f_lineno in left[code]:
            left[code].discard(frame.f_lineno)
            write(names[code.co_filename], frame.f_lineno)
            if not left[code]:
                frame.f_trace = None
                return None
        return inside

    start = _thread.start_new_thread

    def traced(function, *more):
        def run(*args, **named):
            sys.settrace(called)
            return function(*args, **named)
        return start(run, *more)

    _thread.start_new_thread = traced          # `threading` takes it from there
    sys.settrace(called)


def _lines():
    """Notes each line of the project the first time that it is run, for the harness only."""
    import os
    path = os.environ.get("UNTILDONE_LINES")
    if not path:
        return
    homes = tuple({os.path.realpath(p) + os.sep for p in (sys.prefix, sys.base_prefix, os.path.dirname(os.__file__))})
    out = os.open(path, os.O_WRONLY | os.O_APPEND | os.O_CREAT, 0o600)      # written at once: a program may be killed or leave with os._exit

    def theirs(name):
        """The whole name of a file of the project; "" for any other."""
        if name[:1] == "<":
            return ""
        name = os.path.realpath(name)
        return "" if name.startswith(homes) or "site-packages" in name or name == __file__ else name

    def write(name, line):
        try:
            os.write(out, f"{name}\t{line}\n".encode("utf-8", "surrogateescape"))
        except OSError:
            pass                               # the program closed it

    if not hasattr(sys, "monitoring"):
        _older(theirs, write)
        return
    watch = sys.monitoring
    watch.use_tool_id(3, "untildone lines")

    def note(code, line):
        name = theirs(code.co_filename)
        if name:
            write(name, line)
        return watch.DISABLE

    watch.register_callback(3, watch.events.LINE, note)
    watch.set_events(3, watch.events.LINE)


def _theirs():
    """Python loads one sitecustomize, and this one hides that of the machine: with it go the packages that it adds (Nix does so)."""
    import os
    here = os.path.realpath(os.path.dirname(__file__))
    paths = [finder for finder in sys.meta_path if getattr(finder, "__name__", "") == "PathFinder"]      # importlib would bring types and warnings along
    spec = paths and paths[0].find_spec("sitecustomize", [folder for folder in sys.path if os.path.realpath(folder) != here])
    if spec and spec.loader:
        theirs, ours = sys.modules["_frozen_importlib"].module_from_spec(spec), sys.modules.get("sitecustomize")
        sys.modules["sitecustomize"] = theirs                    # it knows its own __file__, and a program that imports it gets it
        try:
            spec.loader.exec_module(theirs)
        except BaseException:
            sys.modules["sitecustomize"] = ours
            raise


try:
    _theirs()
except Exception:
    pass
_print_error = sys.excepthook                   # of Python, or of the sitecustomize of this machine
sys.excepthook = _explain
try:
    _lines()
except Exception:
    pass
try:
    _imported()
except Exception:
    pass
try:
    _overhear()
    _leaves()
except Exception:
    pass
