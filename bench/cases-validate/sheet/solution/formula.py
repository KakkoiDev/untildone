import re
TOKEN = re.compile(r'\s*(?:(\d+(?:\.\d+)?)|([A-Za-z]+\d+)|([A-Za-z]+)|([-+*/():]))')
class Bad(Exception): pass
def cell(name):
    m = re.fullmatch(r'([A-Za-z])([1-9]\d*)', name)
    if not m:
        if re.fullmatch(r'[A-Za-z]+\d+', name): return (10**9, 10**9)
        raise Bad
    return int(m[2]) - 1, ord(m[1].upper()) - 65
def read(text):
    tokens, at, text = [], 0, text.rstrip()
    while at < len(text):
        m = TOKEN.match(text, at)
        if not m: raise Bad
        tokens.append((m.lastindex, m[m.lastindex])); at = m.end()
    pos = 0
    def peek(): return tokens[pos][1] if pos < len(tokens) else None
    def take(want=None):
        nonlocal pos
        if pos >= len(tokens) or want and tokens[pos][1] != want: raise Bad
        pos += 1
        return tokens[pos - 1]
    def many(sub, ops):
        left = sub()
        while peek() in ops:
            op = take()[1]; left = (op, left, sub())
        return left
    def add(): return many(mul, ('+', '-'))
    def mul(): return many(unary, ('*', '/'))
    def unary():
        if peek() == '-': take(); return ('neg', unary())
        kind, word = take()
        if kind == 1: return ('num', float(word))
        if kind == 2: return ('cell', cell(word))
        if kind == 3 and word.upper() in ('SUM', 'MIN', 'MAX', 'AVG', 'COUNT'):
            take('(')
            k, a = take()
            if k != 2: raise Bad
            take(':')
            k, b = take()
            if k != 2: raise Bad
            take(')')
            return ('range', word.upper(), cell(a), cell(b))
        if word == '(':
            inner = add(); take(')'); return inner
        raise Bad
    tree = add()
    if pos != len(tokens): raise Bad
    return tree
