#!/usr/bin/env python3
"""ledger.py: writes docs/LEDGER.md, one line for every entry of docs/EXPERIMENTS.md. Run it after adding an entry:

    python3 docs/ledger.py            writes the file
    python3 docs/ledger.py --check    exit code 1 when the file is out of date or an entry has no verdict
"""
import os, re, sys

HERE = os.path.dirname(os.path.abspath(__file__))
KINDS = ('worked', 'failed', 'refuted', 'mixed', 'inconclusive')


def anchor(title):
    """The link GitHub gives a heading."""
    return re.sub(r'[^a-z0-9 _-]', '', title.lower()).replace(' ', '-')


def entries(text):
    phase, cur, out = '', None, []
    for line in text.split('\n'):
        if line.startswith('## '):
            phase, cur = line[3:].strip(), None
        elif line.startswith('### '):
            cur = {'phase': phase, 'title': line[4:].strip(), 'verdict': '', 'lesson': ''}
            out.append(cur)
        elif cur is not None:
            for key in ('verdict', 'lesson'):
                m = re.match(r'- \*\*%s:\*\*\s*(.*)' % key.capitalize(), line)
                if m and not cur[key]:
                    cur[key] = m.group(1).strip()
    return out


def kind(verdict):
    word = re.sub(r'[`*]', '', verdict).strip().lower()
    for k in KINDS:
        if word.startswith(k):
            return k
    return 'failed' if re.match(r'0 of|did not', word) else 'other'


def cell(text):
    return text.replace('|', '\\|').strip()


def why(verdict):
    """The verdict without its first word."""
    rest = re.sub(r'^[`*]*(%s)[`*]*[\s.:,;]*' % '|'.join(KINDS), '', verdict.strip(), flags=re.I)
    return rest[:1].upper() + rest[1:]


def ledger(text):
    rows = entries(text)
    count = {k: sum(kind(r['verdict']) == k for r in rows) for k in KINDS + ('other',)}
    out = ['# Everything tried, in one line each', '',
           'Made by `python3 docs/ledger.py` from [EXPERIMENTS.md](EXPERIMENTS.md); do not edit by hand. Each line links to the full entry',
           'with its setup and numbers.', '',
           f'**{len(rows)} experiments:** {count["worked"]} worked, {count["failed"] + count["refuted"]} failed or were refuted, '
           f'{count["mixed"]} mixed, {count["inconclusive"]} inconclusive' + (f', {count["other"]} other' if count['other'] else '') + '.', '',
           '## What failed or was refuted', '',
           'Read this before proposing something: it may be here. A failure is no ban; it says what a new attempt must do differently.', '',
           '| Tried | Why it failed | Lesson |', '|---|---|---|']
    for r in rows:
        if kind(r['verdict']) in ('failed', 'refuted'):
            out.append(f'| [{cell(r["title"])}](EXPERIMENTS.md#{anchor(r["title"])}) | {cell(why(r["verdict"]))} | {cell(r["lesson"])} |')
    out += ['', '## Everything, in the order it happened']
    phase = None
    for r in rows:
        if r['phase'] != phase:
            phase = r['phase']
            out += ['', f'### {phase}', '', '| Experiment | Verdict | Lesson |', '|---|---|---|']
        out.append(f'| [{cell(r["title"])}](EXPERIMENTS.md#{anchor(r["title"])}) | **{kind(r["verdict"])}** {cell(why(r["verdict"]))} | {cell(r["lesson"])} |')
    return '\n'.join(out) + '\n', rows


def main():
    with open(os.path.join(HERE, 'EXPERIMENTS.md'), encoding='utf-8') as f:
        text, rows = ledger(f.read())
    path = os.path.join(HERE, 'LEDGER.md')
    if '--check' in sys.argv:
        missing = [r['title'] for r in rows if not r['verdict']]
        for title in missing:
            print('no verdict:', title)
        old = open(path, encoding='utf-8').read() if os.path.exists(path) else ''
        if old != text:
            print('docs/LEDGER.md is out of date: run python3 docs/ledger.py')
        sys.exit(1 if missing or old != text else 0)
    with open(path, 'w', encoding='utf-8') as f:
        f.write(text)
    print(f'{len(rows)} entries written to docs/LEDGER.md')


if __name__ == '__main__':
    main()
