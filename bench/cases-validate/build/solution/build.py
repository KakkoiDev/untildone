import os, re, subprocess, sys
class Stop(Exception): pass
def load(name):
    if not os.path.isfile(name): raise Stop(f'no file {name}')
    var, rules, now = {}, [], None
    for n, line in enumerate(open(name).read().split('\n'), 1):
        if line.startswith('#') or not line.strip(): continue
        if line[0] in ' \t':
            if now is None: raise Stop(f'line {n} cannot be read')
            now[2].append(line.strip()); continue
        m = re.fullmatch(r'(\w+)\s*=\s*(.*?)\s*', line)
        if m: var[m[1]] = m[2]; continue
        m = re.fullmatch(r'([^\s:]+)\s*:(.*)', line)
        if not m: raise Stop(f'line {n} cannot be read')
        now = [m[1], m[2], []]; rules.append(now)
    def fill(t):
        while re.search(r'\$\(\w+\)', t): t = re.sub(r'\$\((\w+)\)', lambda m: var.get(m[1], ''), t)
        return t
    return [(fill(t), fill(d).split(), [fill(c) for c in cs]) for t, d, cs in rules]
def main():
    rules = load(sys.argv[1]); byname = {r[0]: r for r in rules}
    goal = sys.argv[2] if len(sys.argv) > 2 else rules[0][0]
    order, seen = [], set()
    def visit(name, path):
        if name in path: raise Stop('circle: ' + ' -> '.join(path[path.index(name):] + [name]))
        if name in seen: return
        if name not in byname:
            if not os.path.exists(name): raise Stop(f'nothing makes {name}')
            seen.add(name); return
        for d in byname[name][1]: visit(d, path + [name])
        seen.add(name); order.append(name)
    visit(goal, [])
    built, ran = set(), False
    for name in order:
        _, deps, commands = byname[name]
        if os.path.exists(name) and not any(d in built or os.path.exists(d) and os.path.getmtime(d) > os.path.getmtime(name) for d in deps): continue
        built.add(name)
        for c in commands:
            c = c.replace('$@', name).replace('$<', deps[0] if deps else '').replace('$^', ' '.join(deps))
            print('$ ' + c, flush=True); ran = True
            code = subprocess.run(c, shell=True).returncode
            if code: raise Stop(f'{name} failed with {code}')
    if not ran: print(f'{goal} is up to date')
try: main()
except Stop as e: print(e); sys.exit(1)
