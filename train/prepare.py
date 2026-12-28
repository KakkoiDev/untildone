#!/usr/bin/env python3
"""prepare.py: the training set that teaches a small model the Blood programming language.

    python3 train/prepare.py --blood ~/blood --repairs train/data/repairs.raw.jsonl.gz --out train/data

Reads a checkout of https://github.com/anomalyco/blood (MIT) and writes train.jsonl, valid.jsonl and stats.json: one
chat per line, {"messages": [{"role": "system"|"user"|"assistant", "content": …}, …]}. The same input and seed give the
same files. Six kinds of example, each for something the 4B model was seen not to know:

  api      what a library function does and how it is declared   (the method that does not exist, the type that does not fit)
  fn       a documented function, written from its doc and head   (how Blood is written, in the small)
  test     a test block, from its name                            (how the library is called; `test "…" { assert … }`)
  file     a whole file, from its path and its first comment      (how a file is laid out: namespace, main, fails, provide)
  repair   one refused line, with what the compiler said          (Rust habits; made by repairs.py, judged by the compiler)
  program  a whole command-line program, from a task sentence     (train/programs: written for this set, each proven by its cases)

The prompts of `file`, `fn` and `repair` are the ones the harness untildone sends (internal/worker/brief.go, mend.go), so
that what is learned is asked for in the same words later. Files too close to the bench tasks are left out (bloodsrc.HELD_OUT).
"""
import argparse, gzip, hashlib, json, os, random, re, sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import bloodsrc

WRITER = ("You write one file at a time. Reply with the complete content of the file you are asked for, in one ``` code block, "
          "and nothing else. Keep it as short as the job allows.")
ADDER = "You write the part of a file that is asked for. Reply with one ``` code block and nothing else."
MENDER = "You repair one line of a file. Reply with that line as it must be, in one ``` code block, and nothing else."
KNOWS = "You answer questions about the Blood programming language and its library. Short and exact."

# Characters of each kind at --scale 1, about 3.3 characters to a token: 1.6 million tokens in all, which is about what a
# Mac mini trains on in one night (train/TOOLCHAIN.md, section 6). --scale 4 takes nearly everything there is.
BUDGET = {'program': 10_000_000, 'repair': 1_400_000, 'api': 900_000, 'fn': 1_200_000, 'test': 800_000, 'file': 900_000}
LONGEST = 8_000  # characters of one example; the training cuts at 3,072 tokens


def chat(system, user, answer, kind, source):
    return {'messages': [{'role': 'system', 'content': system}, {'role': 'user', 'content': user}, {'role': 'assistant', 'content': answer}],
            'kind': kind, 'source': source}


def block(code):
    return '```blood\n' + code.rstrip('\n') + '\n```'


def first_sentence(doc):
    flat = ' '.join(doc.split('\n\n')[0].split())
    m = re.match(r'(.{20,240}?[.!?])(\s|$)', flat)
    return m.group(1) if m else (flat if 20 <= len(flat) <= 240 else '')


def where(path):
    """How a prompt names the place of a function: the library, or a package."""
    parts = path.split('/')
    return 'the standard library' if parts[0] == 'std' else f'the package `{parts[1]}`' if len(parts) > 2 else f'`{path}`'


def from_file(path, text):
    """Every example that one file gives, as (kind, chat)."""
    lines = text.count('\n') + 1
    doc = bloodsrc.head_doc(text)
    if lines <= 220 and len(text) <= LONGEST - 600 and (doc or 'pub fn main(' in text):
        ask = f'Write `{path}`.' + (f'\n\n{doc}' if doc else '')
        yield 'file', chat(WRITER, ask, block(text), 'file', path)
    for name, signature, fdoc, whole in bloodsrc.functions(text):
        size = whole.count('\n') + 1
        if len(fdoc) >= 20 and signature.startswith('pub ') and len(fdoc) + len(signature) < 2500:
            yield 'api', chat(KNOWS, f'In Blood, in {where(path)}: what does `{name}` do, and how is it declared?', f'{fdoc}\n\n{block(signature)}', 'api', path)
            if first_sentence(fdoc):
                yield 'api', chat(KNOWS, f'In Blood, in {where(path)}: which function is this?\n{first_sentence(fdoc)}', f'`{name}`\n\n{block(signature)}', 'api', path)
        if len(fdoc) >= 20 and 3 <= size <= 60 and len(whole) + len(fdoc) < LONGEST - 600:
            yield 'fn', chat(ADDER, f'Write this Blood function for `{path}`.\n\n{fdoc}\n\nIt begins:\n```blood\n{signature} {{\n```', block(whole), 'fn', path)
    for name, test in bloodsrc.tests(text):
        if 3 <= test.count('\n') + 1 <= 50 and len(test) < LONGEST - 600:
            yield 'test', chat(ADDER, f'Write the Blood test "{name}" for `{path}`.', block(test), 'test', path)


def from_repair(row):
    """One record of repairs.py, in the words of the harness (internal/worker/mend.go)."""
    first, shown, line = row['first'], row['shown'], row['line']
    last = first + len(shown) - 1
    listed = '\n'.join(f'{n:>{len(str(last))}} | {text}' for n, text in zip(range(first, last + 1), shown))
    ask = (f"{row['file']} cannot be read by its language, so it did not run. Lines {first} to {last} of it:\n```\n{listed}\n```\n"
           f"It stopped at line {line} and says:\n{row['says']}\n\n"
           f"Write line {line} as it must be: only that line, without its number, changed so that this is gone. When what is wrong stands before it, "
           "write what is missing there and then the line.")
    return chat(MENDER, ask, block(row['right']), 'repair', row['path'])


def from_programs(folder):
    """train/programs/NAME/NAME.blood with task.txt: one example for each way the task is asked."""
    for name in sorted(os.listdir(folder)) if os.path.isdir(folder) else []:
        code, asks = bloodsrc.read(os.path.join(folder, name, name + '.blood')), bloodsrc.read(os.path.join(folder, name, 'task.txt'))
        if not code or bloodsrc.HELD_OUT.search(name):
            continue
        for ask in (a.strip() for a in re.split(r'\n\s*\n', asks)):
            if ask:
                yield chat(WRITER, f'{ask}\n\nWrite `{name}.blood`.', block(code), 'program', f'programs/{name}')


def held_for_validation(source):
    return int(hashlib.sha1(source.encode()).hexdigest(), 16) % 50 == 0


def commit_of(blood):
    try:
        head = open(os.path.join(blood, '.git', 'HEAD')).read().strip()
        if head.startswith('ref: '):
            return open(os.path.join(blood, '.git', head[5:])).read().strip()
        return head
    except OSError:
        return 'unknown'


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument('--blood', required=True, help='a checkout of the Blood repository')
    ap.add_argument('--repairs', default='', help='what repairs.py wrote (.jsonl or .jsonl.gz); without it no repair examples')
    ap.add_argument('--programs', default=os.path.join(os.path.dirname(os.path.abspath(__file__)), 'programs'))
    ap.add_argument('--programs-times', type=int, default=3, help='how often each whole program is in the training set: they are few, and they are the job')
    ap.add_argument('--out', required=True)
    ap.add_argument('--scale', type=float, default=1.0, help='0.2 for a set a fifth the size')
    ap.add_argument('--seed', type=int, default=7)
    args = ap.parse_args()

    found = {kind: [] for kind in BUDGET}
    for path in bloodsrc.files(args.blood):
        for kind, example in from_file(path, bloodsrc.read(os.path.join(args.blood, path))):
            found[kind].append(example)
    if args.repairs:
        opener = gzip.open if args.repairs.endswith('.gz') else open
        with opener(args.repairs, 'rt', encoding='utf-8') as f:
            for line in f:
                row = json.loads(line)
                if not bloodsrc.HELD_OUT.search(row['path']):
                    found['repair'].append(from_repair(row))

    found['program'] = list(from_programs(args.programs))

    rng = random.Random(args.seed)
    train, valid, stats, seen = [], [], {}, set()
    for kind, examples in found.items():
        rng.shuffle(examples)
        if kind == 'file':  # whole programs first: they are few, and they are what the model is asked for
            examples.sort(key=lambda e: 'pub fn main(' not in e['messages'][2]['content'])
        if kind == 'test':  # the standard library first: its tests call it the way a program does
            examples.sort(key=lambda e: not e['source'].startswith('std/'))
        if kind == 'api':  # the standard library first: every program uses it
            examples.sort(key=lambda e: (not e['source'].startswith('std/'), e['source'].startswith('std/rt/') or '.win_' in e['messages'][1]['content']))
        left, taken, chars = BUDGET[kind] * args.scale, 0, 0
        for e in examples:
            size = sum(len(m['content']) for m in e['messages'])
            key = hashlib.sha1((e['messages'][1]['content'] + '\x00' + e['messages'][2]['content']).encode()).digest()
            if size > LONGEST or key in seen or left < size:
                continue
            seen.add(key)
            left -= size
            chars += size
            taken += 1
            if kind == 'program':  # every one of them is trained on; what is held back for them is the bench
                train.extend([e] * args.programs_times)
            else:
                (valid if held_for_validation(e['source']) else train).append(e)
        stats[kind] = {'found': len(examples), 'taken': taken, 'characters': chars, 'tokens_about': round(chars / 3.3)}
    rng.shuffle(train)
    rng.shuffle(valid)
    os.makedirs(args.out, exist_ok=True)
    for name, rows in (('train.jsonl', train), ('valid.jsonl', valid)):
        with open(os.path.join(args.out, name), 'w', encoding='utf-8') as f:
            for e in rows:
                f.write(json.dumps({'messages': e['messages']}, ensure_ascii=False) + '\n')
    total = sum(s['characters'] for s in stats.values())
    programs = sum(1 for e in train if e['messages'][0]['content'] == WRITER and 'pub fn main(' in e['messages'][2]['content'])
    stats = {'kinds': stats, 'train': len(train), 'valid': len(valid), 'whole_programs_with_main': programs, 'characters': total, 'tokens_about': round(total / 3.3),
             'blood_commit': commit_of(args.blood), 'held_out': bloodsrc.HELD_OUT.pattern, 'seed': args.seed, 'scale': args.scale}
    with open(os.path.join(args.out, 'stats.json'), 'w', encoding='utf-8') as f:
        json.dump(stats, f, indent=1)
    print(json.dumps(stats, indent=1))


if __name__ == '__main__':
    main()
