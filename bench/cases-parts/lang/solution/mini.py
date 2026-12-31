import re, sys
sys.setrecursionlimit(20000)


class Bad(Exception):
    pass


class Err(Exception):
    pass


class Ret(Exception):
    pass


KEYS = {'let', 'print', 'if', 'else', 'while', 'fn', 'return', 'true', 'false', 'nil', 'and', 'or', 'not'}
TOK = re.compile(r'(\s+|#[^\n]*)|(\d+)|"([^"]*)"|([A-Za-z_]\w*)|(==|!=|<=|>=|[-+*/%<>=(){}\[\],;])')


def lex(t):
    out, i, line = [], 0, 1
    while i < len(t):
        m = TOK.match(t, i)
        if not m:
            return out + [('bad', None, line)]
        if m[2]:
            out.append(('num', int(m[2]), line))
        elif m[3] is not None:
            out.append(('str', m[3], line))
        elif m[4]:
            out.append((m[4] if m[4] in KEYS else 'name', m[4], line))
        elif m[5]:
            out.append((m[5], m[5], line))
        line += m[0].count('\n')
        i = m.end()
    return out + [('end', None, len(t.splitlines()) or 1)]


LEVELS = [['or'], ['and'], ['==', '!='], ['<', '<=', '>', '>='], ['+', '-'], ['*', '/', '%']]


class Parser:
    def __init__(s, toks):
        s.t, s.i = toks, 0

    def at(s, *k):
        return s.t[s.i][0] in k

    def take(s, *k):
        t = s.t[s.i]
        if t[0] not in k:
            raise Bad(t[2])
        s.i += 1
        return t

    def block(s):
        s.take('{')
        out = []
        while not s.at('}'):
            out.append(s.stmt())
        s.take('}')
        return out

    def stmt(s):
        if s.at('let'):
            s.i += 1
            n = s.take('name')
            s.take('=')
            e = s.expr()
            s.take(';')
            return ('let', n[1], e)
        if s.at('print'):
            s.i += 1
            e = s.expr()
            s.take(';')
            return ('print', e)
        if s.at('if'):
            s.i += 1
            c, a, b = s.expr(), s.block(), []
            if s.at('else'):
                s.i += 1
                b = [s.stmt()] if s.at('if') else s.block()
            return ('if', c, a, b)
        if s.at('while'):
            s.i += 1
            c = s.expr()
            return ('while', c, s.block())
        if s.at('fn'):
            s.i += 1
            n = s.take('name')[1]
            s.take('(')
            ps = []
            if not s.at(')'):
                ps.append(s.take('name')[1])
                while s.at(','):
                    s.i += 1
                    ps.append(s.take('name')[1])
            s.take(')')
            return ('fn', n, ps, s.block())
        if s.at('return'):
            s.i += 1
            e = ('lit', None) if s.at(';') else s.expr()
            s.take(';')
            return ('return', e)
        if s.at('{'):
            return ('block', s.block())
        e = s.expr()
        if s.at('=') and e[0] in ('name', 'index'):
            s.i += 1
            v = s.expr()
            s.take(';')
            return ('set', e, v)
        s.take(';')
        return ('do', e)

    def expr(s, l=0):
        if l == len(LEVELS):
            return s.unary()
        a = s.expr(l + 1)
        while s.at(*LEVELS[l]):
            o = s.take(*LEVELS[l])
            a = ('bin', o[0], a, s.expr(l + 1), o[2])
        return a

    def unary(s):
        if s.at('not', '-'):
            o = s.take('not', '-')
            return ('un', o[0], s.unary(), o[2])
        e = s.prim()
        while s.at('(', '['):
            o = s.take('(', '[')
            if o[0] == '[':
                e = ('index', e, s.expr(), o[2])
                s.take(']')
            else:
                e = ('call', e, s.args(')'), o[2])
        return e

    def args(s, end):
        out = []
        if not s.at(end):
            out.append(s.expr())
            while s.at(','):
                s.i += 1
                out.append(s.expr())
        s.take(end)
        return out

    def prim(s):
        t = s.take('num', 'str', 'true', 'false', 'nil', 'name', '(', '[')
        if t[0] in ('num', 'str'):
            return ('lit', t[1])
        if t[0] in ('true', 'false', 'nil'):
            return ('lit', {'true': True, 'false': False, 'nil': None}[t[0]])
        if t[0] == 'name':
            return ('name', t[1], t[2])
        if t[0] == '[':
            return ('list', s.args(']'))
        e = s.expr()
        s.take(')')
        return e


class Env:
    def __init__(s, up=None):
        s.v, s.up = {}, up

    def find(s, n, line):
        e = s
        while e:
            if n in e.v:
                return e.v
            e = e.up
        raise Err(f'error on line {line}: no variable {n}')


def show(v):
    if v is None:
        return 'nil'
    if isinstance(v, bool):
        return 'true' if v else 'false'
    if isinstance(v, list):
        return '[' + ', '.join(map(show, v)) + ']'
    return str(v) if not isinstance(v, tuple) else 'function'


def same(a, b):
    if type(a) is not type(b):
        return False
    if isinstance(a, list):
        return len(a) == len(b) and all(map(same, a, b))
    return a is b if isinstance(a, tuple) else a == b


def truth(v):
    return not (v is None or v is False or (type(v) is int and v == 0))


def fail(line, m='wrong kind of value'):
    raise Err(f'error on line {line}: {m}')


def ev(e, env):
    k = e[0]
    if k == 'lit':
        return e[1]
    if k == 'name':
        return env.find(e[1], e[2])[e[1]]
    if k == 'list':
        return [ev(x, env) for x in e[1]]
    if k == 'un':
        v = ev(e[2], env)
        if e[1] == 'not':
            return not truth(v)
        return -v if type(v) is int else fail(e[3])
    if k == 'index':
        a, i = ev(e[1], env), ev(e[2], env)
        place(a, i, e[3])
        return a[i]
    if k == 'call':
        f, a = ev(e[1], env), [ev(x, env) for x in e[2]]
        if not isinstance(f, tuple):
            fail(e[3])
        if len(a) != (len(f[1]) if f[0] == 'fn' else f[1]):
            fail(e[3], 'wrong number of values')
        if f[0] == 'own':
            return f[2](a, e[3])
        inner = Env(f[3])
        inner.v.update(zip(f[1], a))
        try:
            run(f[2], inner)
        except Ret as r:
            return r.args[0]
        return None
    _, o, l, r, line = e
    if o in ('and', 'or'):
        a = truth(ev(l, env))
        return truth(ev(r, env)) if a == (o == 'and') else a
    a, b = ev(l, env), ev(r, env)
    if o in ('==', '!='):
        return same(a, b) == (o == '==')
    t = type(a)
    if t is not type(b) or t not in ((int, str, list) if o == '+' else (int, str) if o[0] in '<>' else (int,)):
        fail(line)
    if o in '/%':
        if b == 0:
            fail(line, 'division by zero')
        q = abs(a) // abs(b) * (1 if (a < 0) == (b < 0) else -1)
        return q if o == '/' else a - q * b
    return {'+': lambda: a + b, '-': lambda: a - b, '*': lambda: a * b, '<': lambda: a < b, '<=': lambda: a <= b, '>': lambda: a > b, '>=': lambda: a >= b}[o]()


def place(a, i, line):
    if not isinstance(a, list) or type(i) is not int:
        fail(line)
    if not 0 <= i < len(a):
        fail(line, 'no such place')


def run(body, env):
    for s in body:
        k = s[0]
        if k == 'let':
            env.v[s[1]] = ev(s[2], env)
        elif k == 'print':
            print(show(ev(s[1], env)))
        elif k == 'if':
            run(s[2] if truth(ev(s[1], env)) else s[3], Env(env))
        elif k == 'while':
            while truth(ev(s[1], env)):
                run(s[2], Env(env))
        elif k == 'fn':
            env.v[s[1]] = ('fn', s[2], s[3], env)
        elif k == 'return':
            raise Ret(ev(s[1], env))
        elif k == 'block':
            run(s[1], Env(env))
        elif k == 'do':
            ev(s[1], env)
        elif s[1][0] == 'name':
            v = ev(s[2], env)
            env.find(s[1][1], s[1][2])[s[1][1]] = v
        else:
            a, i = ev(s[1][1], env), ev(s[1][2], env)
            v = ev(s[2], env)
            place(a, i, s[1][3])
            a[i] = v


def main():
    top = Env()
    top.v = {'len': ('own', 1, lambda a, l: len(a[0]) if isinstance(a[0], (str, list)) else fail(l)),
             'push': ('own', 2, lambda a, l: a[0].append(a[1]) if isinstance(a[0], list) else fail(l)),
             'str': ('own', 1, lambda a, l: show(a[0]))}
    p, tree = Parser(lex(open(sys.argv[1]).read())), []
    try:
        while not p.at('end'):
            tree.append(p.stmt())
        run(tree, top)
    except Bad as e:
        print('cannot read line', e.args[0])
        sys.exit(1)
    except Err as e:
        print(e)
        sys.exit(1)


main()
