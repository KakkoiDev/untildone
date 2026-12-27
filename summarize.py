#!/usr/bin/env python3
"""summarize.py WORKDIR: the tables of the README from the raw files of a run (KL logs of llama-perplexity, speed rows of bench.py)."""
import glob, json, os, re, sys, collections
W = sys.argv[1]
def kl(name):
    try: text = open(f'{W}/kl-{name}.log').read()
    except OSError: return None
    g = lambda pat: (re.search(pat, text) or [None, ''])[1]
    return {'kld': g(r'Mean    KLD:\s+([\d.]+)'), 'same': g(r'Same top p:\s+([\d.]+)'), 'rms': g(r'RMS Δp\s+:\s+([\d.]+)')}
def speed(file):
    rows = collections.defaultdict(dict)
    for line in open(f'{W}/{file}') if os.path.exists(f'{W}/{file}') else []:
        r = json.loads(line); rows[r['label']][r['workload']] = r
    return rows
print('## Distance from the full-precision model (same top token %, mean KL)\n')
print('| model | same top token | mean KL | RMS change of p |\n|---|---|---|---|')
for label, name in [('dense F16 (noise floor)', 'dense-f16'), ('MoE 8 of 8, F16', 'moe-all'), ('MoE 6 of 8, F16', 'moe-e8k6-f16'), ('MoE 4 of 8, F16', 'moe-e8k4-f16'),
                    ('MoE 2 of 8, F16', 'moe-e8k2-f16'), ('MoE 2 of 8, Q4_K_M', 'moe-e8k2'), ('dense Q8_0', 'Q8_0-imat'), ('dense Q6_K', 'Q6_K-imat'), ('dense Q5_K_M', 'Q5_K_M-imat'),
                    ('dense Q4_K_M', 'Q4_K_M-imat'), ('dense Q4_K_M, no importance matrix', 'dense-q4'), ('dense IQ4_XS', 'IQ4_XS-imat'), ('dense Q4_0', 'Q4_0-imat'), ('dense Q3_K_M', 'Q3_K_M-imat')]:
    k = kl(name)
    if k: print(f"| {label} | {k['same']} % | {k['kld']} | {k['rms']} % |")
for file in sorted(glob.glob(f'{W}/speed*.jsonl')):
    rows = speed(os.path.basename(file))
    print(f'\n## {os.path.basename(file)}: tokens written per second (time to first token, s)\n')
    loads = ['short', 'long', 'cached', 'edit']
    print('| run | ' + ' | '.join(loads) + ' | drafts accepted | peak MB |\n|---|' + '---|' * (len(loads) + 2))
    for label, by in rows.items():
        cells = [f"{by[w]['write_tps']} ({by[w]['first_token_s']})" if w in by else '' for w in loads]
        acc = [f"{by[w]['draft_accepted']}/{by[w]['draft_n']}" for w in loads if w in by and by[w].get('draft_n')]
        print(f"| {label} | " + ' | '.join(cells) + f" | {' '.join(acc)} | {next(iter(by.values()))['peak_mb']} |")
