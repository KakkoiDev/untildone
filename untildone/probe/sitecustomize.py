"""Loaded by Python itself while a check runs (PYTHONPATH). A failed `assert a == b` then also says what a really was.

Plain Python shows only the line that failed. A tiny model cannot work out the value in its head; with it, it can compare.
"""
import sys


def _explain(kind, error, trace):
    sys.__excepthook__(kind, error, trace)
    try:
        if not issubclass(kind, AssertionError):
            return
        import ast
        import linecache
        while trace.tb_next:
            trace = trace.tb_next
        frame, line = trace.tb_frame, trace.tb_lineno
        source = "".join(linecache.getlines(frame.f_code.co_filename))
        if frame.f_code.co_filename == "<string>" and "-c" in sys.orig_argv:
            source = sys.orig_argv[sys.orig_argv.index("-c") + 1]
        nodes = [n for n in ast.walk(ast.parse(source)) if isinstance(n, ast.Assert) and n.lineno <= line <= n.end_lineno]
        tests = nodes[-1].test.values if isinstance(nodes[-1].test, ast.BoolOp) else [nodes[-1].test]
        for test in tests:
            if not isinstance(test, ast.Compare):
                continue
            value = lambda node: eval(compile(ast.Expression(node), "<check>", "eval"), frame.f_globals, frame.f_locals)
            if value(test):
                continue
            for node in [test.left, *test.comparators]:
                if not isinstance(node, ast.Constant):
                    print(f"ACTUAL VALUE: {ast.unparse(node)} is {value(node)!r}"[:400], file=sys.stderr)
            wanted = [n for n in test.comparators if isinstance(n, ast.Constant)]
            if wanted:
                print(f"EXPECTED VALUE: {wanted[0].value!r}"[:400], file=sys.stderr)
            break
    except Exception:
        pass          # only ever an extra; the normal traceback is already printed


sys.excepthook = _explain
