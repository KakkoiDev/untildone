import re
from formula import read, Bad
class Err(Exception): pass
class Table:
    def __init__(self, rows):
        w = max([len(r) for r in rows] or [0]); self.rows = [r + [''] * (w - len(r)) for r in rows]; self.w = w
        self.trees, self.done = {}, {}
        for r, row in enumerate(self.rows):
            for c, t in enumerate(row):
                if t.startswith('='):
                    try: self.trees[r, c] = read(t[1:])
                    except Bad: self.done[r, c] = Err('#BAD')
                elif re.fullmatch(r'-?\d+(\.\d+)?', t): self.done[r, c] = float(t)
                else: self.done[r, c] = t
        self.circles()
        for k in list(self.trees): self.value(k)
    def inside(self, k): return k[0] < len(self.rows) and k[1] < self.w
    def needs(self, t):
        if t[0] == 'cell': return [t[1]] if self.inside(t[1]) else []
        if t[0] == 'range': return self.span(t[2], t[3]) if self.inside(t[2]) and self.inside(t[3]) else []
        return [k for s in t[1:] if isinstance(s, tuple) for k in self.needs(s)] if t[0] != 'num' else []
    def span(self, a, b):
        return [(r, c) for r in range(min(a[0], b[0]), max(a[0], b[0]) + 1) for c in range(min(a[1], b[1]), max(a[1], b[1]) + 1)]
    def circles(self):
        good = set(self.done); more = True
        while more:
            more = False
            for k, t in self.trees.items():
                if k not in good and all(n in good for n in self.needs(t)): good.add(k); more = True
        for k in self.trees:
            if k not in good: self.done[k] = Err('#CIRCLE')
    def value(self, k):
        if k not in self.done:
            try:
                t = self.trees[k]
                self.done[k] = (self.get(t[1]) if t[0] == 'cell' else self.work(t))
                if self.done[k] == '' and t[0] == 'cell': self.done[k] = 0.0
            except Err as e: self.done[k] = e
        return self.done[k]
    def get(self, k):
        if not self.inside(k): raise Err('#REF')
        v = self.value(k)
        if isinstance(v, Err): raise v
        return v
    def number(self, v):
        if v == '': return 0.0
        if isinstance(v, str): raise Err('#TEXT')
        return v
    def work(self, t):
        if t[0] == 'num': return t[1]
        if t[0] == 'cell': return self.number(self.get(t[1]))
        if t[0] == 'neg': return -self.work(t[1])
        if t[0] == 'range':
            if not self.inside(t[2]) or not self.inside(t[3]): raise Err('#REF')
            got = [v for v in [self.get(k) for k in self.span(t[2], t[3])] if not isinstance(v, str)]
            if t[1] == 'SUM': return sum(got)
            if t[1] == 'COUNT': return float(len(got))
            if not got: raise Err('#EMPTY')
            return {'MIN': min, 'MAX': max, 'AVG': lambda g: sum(g) / len(g)}[t[1]](got)
        a, b = self.work(t[1]), self.work(t[2])
        if t[0] == '/':
            if b == 0: raise Err('#ZERO')
            return a / b
        return a + b if t[0] == '+' else a - b if t[0] == '-' else a * b
