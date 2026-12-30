import csv, sys
from cells import Table, Err
def show(v):
    if isinstance(v, Err): return str(v)
    if isinstance(v, str): return v
    s = f'{v:.2f}'.rstrip('0').rstrip('.')
    return '0' if s == '-0' else s
with open(sys.argv[1], newline='') as f: rows = list(csv.reader(f))
t = Table(rows)
csv.writer(sys.stdout, lineterminator='\n').writerows([[show(t.done[r, c]) for c in range(t.w)] for r in range(len(t.rows))])
