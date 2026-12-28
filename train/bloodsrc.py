"""Reading Blood source text: what both generators need. No dependency beyond Python 3.9."""
import os, re

# Files too close to the six bench tasks in bench/cases-blood are left out of every training set, so that the bench
# still measures something. (Looked for in Blood 0.0.25: nothing in its repository solves one of the six.)
HELD_OUT = re.compile(r'roman|numeral|md2html|mdhtml|markdown|logstat|access.?log|twins|dedup|csv2json|csvjson', re.I)
ROOTS = ('std', 'pkg', 'apps', 'examples')


def files(blood):
    """Every .blood file of the repository that may be trained on, sorted, as paths relative to it."""
    out = []
    for root in ROOTS:
        for folder, names, found in os.walk(os.path.join(blood, root)):
            names[:] = sorted(n for n in names if not n.startswith('.'))
            for name in sorted(found):
                path = os.path.relpath(os.path.join(folder, name), blood)
                if name.endswith('.blood') and not HELD_OUT.search(path):
                    out.append(path)
    return out


def read(path):
    try:
        with open(path, encoding='utf-8') as f:
            return f.read()
    except (OSError, UnicodeDecodeError):
        return ''


def skip(text, at):
    """at stands on a quote, an apostrophe or the first slash of a comment: the place behind it. Else at."""
    c = text[at]
    if c == '"':
        n = at + 1
        while n < len(text) and text[n] != '"':
            n += 2 if text[n] == '\\' else 1
        return min(n + 1, len(text))
    if c == "'":
        m = re.compile(r"'(?:\\.[^']{0,8}|[^'\\\n])'").match(text, at)
        return m.end() if m else at + 1
    if text.startswith('//', at):
        n = text.find('\n', at)
        return len(text) if n < 0 else n
    return at


def closes(text, open_at):
    """The place behind the bracket that closes the one at open_at, -1 when none does."""
    depth, n = 0, open_at
    while n < len(text):
        c = text[n]
        if c in '"\'' or text.startswith('//', n):
            after = skip(text, n)
            if after > n + 1 or c == '"':
                n = after
                continue
        if c in '([{':
            depth += 1
        elif c in ')]}':
            depth -= 1
            if depth <= 0:
                return n + 1
        n += 1
    return -1


def code_of(line):
    """The line without what a string holds and without its comment (strings become "")."""
    out, n = [], 0
    while n < len(line):
        if line.startswith('//', n):
            break
        if line[n] == '"':
            out.append('""')
            n = skip(line, n)
            continue
        out.append(line[n])
        n += 1
    return ''.join(out)


TEST = re.compile(r'^([ \t]*)test\s+"((?:[^"\\\n]|\\.)*)"\s*\{', re.M)
FN = re.compile(r'^([ \t]*)((?:pub\s+)?fn\s+([\w.]+))', re.M)
NAMESPACE = re.compile(r'^namespace\s+([\w.]+)', re.M)


def tests(text):
    """(name, block) of every test block."""
    for m in TEST.finditer(text):
        end = closes(text, m.end() - 1)
        if end > 0:
            yield m.group(2), dedent(text[m.start():end], m.group(1))


def dedent(block, indent):
    return '\n'.join(l[len(indent):] if l.startswith(indent) else l for l in block.split('\n'))


def doc_above(lines, n):
    """The /// lines right above line n, as text."""
    doc = []
    while n > 0 and lines[n - 1].strip().startswith('///'):
        n -= 1
        doc.append(re.sub(r'^\s*/// ?', '', lines[n]))
    return '\n'.join(reversed(doc)).strip()


def functions(text):
    """(name, signature, doc, whole function) of every function that begins a line."""
    lines = text.split('\n')
    starts = [0]
    for l in lines:
        starts.append(starts[-1] + len(l) + 1)
    for n, line in enumerate(lines):
        m = FN.match(line)
        if not m:
            continue
        # the body is the last bracket group that opens before the head's line ends, or on the line that ends with {
        at, body = starts[n] + len(m.group(1)), -1
        scan = at
        while scan < len(text):
            c = text[scan]
            if c in '"\'' or text.startswith('//', scan):
                after = skip(text, scan)
                if after > scan:
                    scan = after
                    continue
            if c == '(' or c == '[':
                scan = closes(text, scan)
                if scan < 0:
                    break
                continue
            if c == '{':
                end = closes(text, scan)
                if end < 0:
                    break
                rest = text[end:text.find('\n', end) if text.find('\n', end) >= 0 else len(text)]
                if rest.strip() == '' or rest.strip().startswith('//'):
                    body = scan
                    break
                scan = end
                continue
            if c == '\n' and text[scan + 1:scan + 2] not in (' ', '\t', ')', '{') and scan > at + len(m.group(2)):
                break  # the head is over and no body came: a declaration
            scan += 1
        if body < 0:
            continue
        end = closes(text, body)
        signature = ' '.join(text[at:body].split())
        yield m.group(3), signature, doc_above(lines, n), dedent(text[at:end], m.group(1))


def head_doc(text):
    """The /// lines a file begins with."""
    doc = []
    for line in text.split('\n'):
        if not line.startswith('///'):
            break
        doc.append(re.sub(r'^/// ?', '', line))
    return '\n'.join(doc).strip()
