"""groups-keep.py: files the records of every finished run of groups-sweep.sh in groups-logs/, and prints the comparison of versions.

groups-logs/results.jsonl has one line for each run: version, setting, round, verdict, hidden check, minutes, and what bench/overthinking.py counts.
groups-logs/NAME.tar.gz has the whole .untildone folder (journal, every request and reply, state, report) and the program that was made."""
import collections, glob, json, os, re, subprocess, sys, tarfile
B = os.path.expanduser('~/.local/share/untildone-bench'); R = os.path.expanduser('~/Code/untildone')
H = B + '/groups-logs'; os.makedirs(H, exist_ok=True)
OUT = H + '/results.jsonl'; V = {0: 'SUCCESS', 4: 'UNPROVEN', 5: 'FAILED', 2: 'FAILED', 3: 'COULD NOT RUN', 130: 'STOPPED'}
known = {json.loads(l)['name'] for l in open(OUT)} if os.path.exists(OUT) else set()
for f in sorted(glob.glob(R + '/runs/groups/*.jsonl')):
    name = os.path.basename(f)[:-6]; m = re.match(r'(.+?)-([0-9a-f]{7}(?:L\d+)?)-(.+)-(\d+)$', name)
    rows = [json.loads(l) for l in open(f)]; rows = [x for x in rows if x.get('case') and not x.get('broken')]
    if name in known or not m or not rows: continue
    r = rows[-1]
    w = R + '/runs/groups/' + (r.get('folder') or '-')  # where the bench puts a finished run
    at = [os.path.dirname(p) for p in glob.glob(w + '/**/.untildone', recursive=True)]
    if not at: print('NO RECORDS for', name); continue
    o = subprocess.run(['python3', R + '/bench/overthinking.py', '--json', at[0]], capture_output=True, text=True)
    c = json.loads(o.stdout) if o.returncode == 0 else {}; c = c[0] if isinstance(c, list) else c
    acted = collections.Counter(json.loads(l).get('event') for l in open(at[0] + '/.untildone/journal.jsonl'))
    with tarfile.open(f'{H}/{name}.tar.gz', 'w:gz') as t: t.add(at[0], name)
    line = dict(name=name, case=m[1], version=m[2], setting=m[3], round=int(m[4]), right=r['passed'], verdict=V.get(r['exit'], r['exit']),
                failed=r.get('hidden_failed'), minutes=round(r['seconds'] / 60, 1), steps=[r.get('steps_done'), r.get('steps')], counts=c, events=acted)
    open(OUT, 'a').write(json.dumps(line) + '\n')
rows = [json.loads(l) for l in open(OUT)] if os.path.exists(OUT) else []
by = collections.defaultdict(list)
for r in rows: by[r['case'], r['setting'], r['version']].append(r)
if rows: print(f"{'case':7} {'setting':22} {'version':8} runs right false-SUCCESS minutes turns idle")
for k in sorted(by):
    g = by[k]; n = len(g); mean = lambda f: sum(f(x) for x in g) / n
    print(f"{k[0]:7} {k[1]:22} {k[2]:8} {n:4} {sum(x['right'] for x in g):5} {sum(x['verdict'] == 'SUCCESS' and not x['right'] for x in g):13} {mean(lambda x: x['minutes']):7.1f} {mean(lambda x: x['counts'].get('turns', 0)):5.0f} {sum(x['counts'].get('idle', 0) * x['counts'].get('turns', 0) for x in g) / max(1, sum(x['counts'].get('turns', 0) for x in g)):3.0f} %")
