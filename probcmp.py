#!/usr/bin/env python3
"""probcmp.py: does speculative decoding leave the model's own probabilities untouched?

  probcmp.py --model FILE.gguf --out probs.json -- <speculative llama-server arguments>

The same three requests (short prompt; long prompt; the long prompt again with another question, so the prefix is reused), greedy,
once on a plain server and once with the extra arguments. For every position where both runs have written the same text so far,
the probability each run reports for its chosen token is compared. If speculation is exact, they agree up to rounding (about
0.01); a larger gap at many positions means that the speculative run computes with a different state."""
import argparse, json, math, os, subprocess, sys, sysconfig, time, urllib.request
p = argparse.ArgumentParser(); p.add_argument('--model', required=True); p.add_argument('--out', required=True)
p.add_argument('--server', default=os.path.join(os.environ.get('LLAMA_BIN', ''), 'llama-server')); p.add_argument('--port', type=int, default=8192)
p.add_argument('--new', type=int, default=160); p.add_argument('extra', nargs='*'); args = p.parse_args()
url = f'http://127.0.0.1:{args.port}'
def post(path, body): return json.load(urllib.request.urlopen(urllib.request.Request(url + path, json.dumps(body).encode(), {'Content-Type': 'application/json'}), timeout=3600))
def run(extra):
    server = subprocess.Popen([args.server, '-m', args.model, '--port', str(args.port), '-t', '4', '-c', '8192', '-np', '1', '--jinja', '--reasoning-budget', '0',
                               '--chat-template-kwargs', '{"enable_thinking":false}', '--cache-ram', '0'] + extra, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    try:
        for _ in range(600):
            try:
                if json.load(urllib.request.urlopen(url + '/health', timeout=3)).get('status') == 'ok': break
            except Exception: time.sleep(1)
        lib = sysconfig.get_paths()['stdlib']; source = open(f'{lib}/textwrap.py').read()[:9000]
        tmpl = lambda content: post('/apply-template', {'messages': [{'role': 'user', 'content': content}]})['prompt']
        asks = [tmpl('Write a Python function parse_duration(text) that turns strings like "1h30m", "45s" or "2d" into seconds, raises ValueError for anything else, and add three unit tests.'),
                tmpl(f'Here is a module:\n\n```python\n{source}\n```\n\nExplain in a few sentences what the class TextWrapper does, then write a unit test for its handling of long words.'),
                tmpl(f'Here is a module:\n\n```python\n{source}\n```\n\nList the public functions of this module with one line each.')]
        outs = []
        for ask in asks:
            r = post('/completion', {'prompt': ask, 'n_predict': args.new, 'temperature': 0, 'n_probs': 3, 'cache_prompt': True, 'ignore_eos': True})
            outs.append([(s.get('token'), math.exp(s['logprob']), [(t['token'], round(math.exp(t['logprob']), 4)) for t in s.get('top_logprobs', [])]) for s in r.get('completion_probabilities', [])])
        return outs
    finally:
        server.terminate()
        try: server.wait(20)
        except Exception: server.kill()
plain, spec = run([]), run(args.extra)
report = []
for name, a, b in zip(('short', 'long', 'reused prefix'), plain, spec):
    same = 0
    while same < min(len(a), len(b)) and a[same][0] == b[same][0]: same += 1
    gaps = sorted(abs(a[i][1] - b[i][1]) for i in range(same))
    row = {'request': name, 'tokens': min(len(a), len(b)), 'same_until': same, 'gap_median': gaps[len(gaps) // 2] if gaps else None, 'gap_p95': gaps[int(len(gaps) * 0.95)] if gaps else None,
           'gap_max': gaps[-1] if gaps else None, 'positions_gap_over_0.02': sum(g > 0.02 for g in gaps)}
    if same < min(len(a), len(b)): row['at_departure'] = {'plain': a[same][2], 'speculative': b[same][2]}
    report.append(row); print(json.dumps(row), flush=True)
json.dump({'extra': args.extra, 'report': report, 'plain': plain, 'speculative': spec}, open(args.out, 'w'))
