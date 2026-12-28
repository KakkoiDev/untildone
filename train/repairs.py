#!/usr/bin/env python3
"""repairs.py: lines of valid Blood, spoiled the way a model that knows Rust writes them, with what the Blood compiler
then says. The right line is known (it is the line as it was), and the compiler is the judge: a spoiled line is kept
only when `blood check` refuses the package at exactly that line.

    python3 train/repairs.py --blood ~/blood --out train/data/repairs.raw.jsonl [--shard 0/3] [--per-kind 400]

It copies one package at a time into a temporary folder and checks it there; the Blood repository is only read.
Needs the `blood` compiler on PATH. Nothing of the repository is run, only checked.
"""
import argparse, json, os, random, re, shutil, subprocess, sys, tempfile, time

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import bloodsrc

# name, what to find in the code of a line, what to put there. Rust on the right-hand side.
KINDS = [
    ('let_mut', r'\blet (?!mut\b)(\w+)', r'let mut \1'),
    ('colons', r'\b(std(?:\.\w+)+)\(', lambda m: m.group(1).replace('.', '::') + '('),
    ('new', r': (Vec|Map|Set)<([\w, .<>]+)> = \[\]', r': \1<\2> = \1::new()'),
    ('cast', r'\.to_(u8|u16|u32|u64|i32|i64|f64)\(\)', r' as \1'),
    ('borrow', r'\((?:mut )?([a-z_]\w*)\)', r'(&\1)'),
    ('borrow_mut', r'([(,] ?)mut ([a-z_]\w*)', r'\1&mut \2'),
    ('println', r'\bstd\.sys\.Stdio\.(e?println)\(', r'\1!('),
    ('no_question', r'\)\?(?=\s*$)', r')'),
    ('fails_one_less', r'fails \{ [\w.]+, ', r'fails { '),
    ('fails_gone', r' fails \{ [\w., ]+\} \{\s*$', r' {'),
    ('string_type', r'\bstr\b(?=[,)>\]]| =| \{)', r'String'),
    ('usize', r': u64\b', r': usize'),
    ('push_str', r'\.push\((?=")', r'.push_str('),
    ('iter', r'\bfor (\w+) in ([a-z_][\w.]*) \{', r'for \1 in \2.iter() {'),
    ('parse', r'\bstd\.num\.parse_(u64|i64|u32|i32|f64)\(([\w.]+)\)', r'\2.parse::<\1>()'),
    ('to_string', r'\.to_str\(\)', r'.to_string()'),
    ('as_bytes', r'\.byte\(([\w +-]+)\)', r'.as_bytes()[\1]'),
    ('clone_gone', r'(\b[a-z_][\w.]*)\.clone\(\)', r'\1'),
    ('mut_gone', r'([(,] ?)mut ([a-z_]\w*)(?=[,)])', r'\1\2'),
    ('arm_gone', r',\s*_ => \?\s*\}', r' }'),
    ('index_text', r'\b([a-z_]\w*)\.byte\((\w+)\)', r'\1[\2]'),
    ('some', r'\?\? ([\w".]+)\s*$', r'.unwrap_or(\1)'),
    ('len_field', r'\.len\(\)', r'.length'),
    ('semicolon_type', r'-> u8 (fails|\{)', r'-> i32 \1'),
]
QUOTES = re.compile(r'"((?:[^"\\$\n\']|\\[nt\\]){2,40})"')
REJECTED = re.compile(r'^\[[a-z]+\] rejected .* at ([^\s:]+\.blood):(\d+):(\d+)', re.M)


STRING = re.compile(r'"(?:[^"\\\n]|\\.)*"')


def comment_at(line):
    """Where the comment of the line begins, its length when it has none."""
    n = 0
    while n < len(line):
        if line.startswith('//', n):
            return n
        n = bloodsrc.skip(line, n) if line[n] == '"' else n + 1
    return len(line)


def spoil(line, kind, find, put):
    """The line with the first place that fits changed, None when nothing fits. What a string holds and the comment stay."""
    cut = comment_at(line)
    code, tail = line[:cut], line[cut:]
    if kind == 'quotes':
        m = QUOTES.search(code)
        return None if not m else code[:m.start()] + "'" + m.group(1) + "'" + code[m.end():] + tail
    kept = []

    def mask(m):
        kept.append(m.group(0))
        return '"\x00%d\x00"' % (len(kept) - 1)
    masked = STRING.sub(mask, code)
    new = re.sub(find, put, masked, count=1)
    if new == masked:
        return None
    return re.sub('"\x00(\\d+)\x00"', lambda m: kept[int(m.group(1))], new) + tail


def check(folder, timeout):
    try:
        done = subprocess.run(['blood', 'check'], cwd=folder, capture_output=True, text=True, timeout=timeout, stdin=subprocess.DEVNULL)
    except subprocess.TimeoutExpired:
        return None
    return done.stdout + done.stderr


def says(printed, where):
    """What the harness shows of a refusal: its line, cut at 300 characters, and up to two hints."""
    lines = printed.split('\n')
    n = lines.index(where.group(0).split('\n')[0]) if where.group(0) in lines else -1
    out = [where.group(0).strip()[:300]]
    for more in lines[n + 1:n + 8]:
        if re.match(r'\s*hint:', more) and len(out) < 3:
            out.append(more.strip()[:300])
    return '\n'.join(out)


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument('--blood', required=True)
    ap.add_argument('--out', required=True)
    ap.add_argument('--shard', default='0/1')
    ap.add_argument('--per-kind', type=int, default=400)
    ap.add_argument('--per-package', type=int, default=120)
    ap.add_argument('--most-files', type=int, default=80)
    ap.add_argument('--seed', type=int, default=7)
    args = ap.parse_args()
    part, parts = map(int, args.shard.split('/'))
    kinds = KINDS + [('quotes', None, None)]
    packages = []
    for root in ('pkg', 'apps', 'examples'):
        base = os.path.join(args.blood, root)
        for name in sorted(os.listdir(base)) if os.path.isdir(base) else []:
            if os.path.isfile(os.path.join(base, name, 'package.blood')) and not bloodsrc.HELD_OUT.search(name):
                packages.append(os.path.join(root, name))
    packages = [p for n, p in enumerate(packages) if n % parts == part]
    count = {k[0]: 0 for k in kinds}
    kept = tried = 0
    began = time.time()
    with open(args.out, 'a', encoding='utf-8') as out:
        for package in packages:
            rng = random.Random(f'{args.seed} {package}')
            source = os.path.join(args.blood, package)
            sources = [os.path.relpath(os.path.join(d, f), source) for d, _, fs in os.walk(source) for f in fs if f.endswith('.blood')]
            if len(sources) > args.most_files:
                continue
            with tempfile.TemporaryDirectory() as tmp:
                folder = os.path.join(tmp, os.path.basename(package))
                shutil.copytree(source, folder, symlinks=False, ignore=shutil.ignore_patterns('.git', '.blood', 'target'))
                first = check(folder, 180)
                if first is None or REJECTED.search(first) or 'error' in first.lower():
                    print(f'-- {package}: does not check alone, left out', flush=True)
                    continue
                places = []
                for rel in sorted(sources):
                    if rel == 'package.blood' or bloodsrc.HELD_OUT.search(rel):
                        continue
                    lines = bloodsrc.read(os.path.join(folder, rel)).split('\n')
                    for n, line in enumerate(lines):
                        if not line.strip() or line.strip().startswith('//') or len(line) > 160:
                            continue
                        for kind, find, put in kinds:
                            if count[kind] < args.per_kind:
                                new = spoil(line, kind, find, put)
                                if new and new != line:
                                    places.append((rel, n, kind, new))
                rng.shuffle(places)
                places.sort(key=lambda p: count[p[2]])  # the kinds that are rare so far first
                done = 0
                for rel, n, kind, new in places:
                    if done >= args.per_package or count[kind] >= args.per_kind:
                        continue
                    full = os.path.join(folder, rel)
                    text = bloodsrc.read(full)
                    lines = text.split('\n')
                    old = lines[n]
                    lines[n] = new
                    with open(full, 'w', encoding='utf-8') as f:
                        f.write('\n'.join(lines))
                    printed = check(folder, 60)
                    with open(full, 'w', encoding='utf-8') as f:
                        f.write(text)
                    tried += 1
                    where = REJECTED.search(printed or '')
                    if not where or os.path.basename(where.group(1)) != os.path.basename(rel) or int(where.group(2)) != n + 1:
                        continue  # read all the same, refused elsewhere, or not said where: no example
                    lo, hi = max(0, n - 3), min(len(lines), n + 4)
                    out.write(json.dumps({'kind': kind, 'path': f'{package}/{rel}', 'file': os.path.basename(rel), 'line': n + 1, 'first': lo + 1,
                                          'shown': lines[lo:hi], 'says': says(printed, where), 'right': old}, ensure_ascii=False) + '\n')
                    out.flush()
                    count[kind] += 1
                    kept += 1
                    done += 1
                print(f'{package}: {done} kept | all: {kept} of {tried} tried, {time.time() - began:.0f} s', flush=True)
    print('by kind:', json.dumps(count), flush=True)


if __name__ == '__main__':
    main()
