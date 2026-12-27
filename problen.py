#!/usr/bin/env python3
"""problen.py: from which prompt length on does speculative decoding change the model's probabilities?
  problen.py --model FILE.gguf --out lens.json -- <speculative llama-server arguments>
Prompts with 500 to 9000 characters of Python source, greedy, plain against speculative; see probcmp.py for the measure."""
import argparse, json, math, os, subprocess, sys, sysconfig, time, urllib.request
p = argparse.ArgumentParser(); p.add_argument('--model', required=True); p.add_argument('--out', required=True)
p.add_argument('--server', default=os.path.join(os.environ.get('LLAMA_BIN', ''), 'llama-server')); p.add_argument('--port', type=int, default=8192)
p.add_argument('--new', type=int, default=96); p.add_argument('--chars', default='500,1500,3000,4500,6000,7500'); p.add_argument('extra', nargs='*'); args = p.parse_args()
url = f'http://127.0.0.1:{args.port}'
def post(path, body): return json.load(urllib.request.urlopen(urllib.request.Request(url + path, json.dumps(body).encode(), {'Content-Type': 'application/json'}), timeout=3600))
source = open(sysconfig.get_paths()['stdlib'] + '/textwrap.py').read()
def run(extra):
    server = subprocess.Popen([args.server, '-m', args.model, '--port', str(args.port), '-t', '4', '-c', '8192', '-np', '1', '--jinja', '--reasoning-budget', '0',
                               '--chat-template-kwargs', '{"enable_thinking":false}', '--cache-ram', '0'] + extra, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    try:
        for _ in range(600):
            try:
                if json.load(urllib.request.urlopen(url + '/health', timeout=3)).get('status') == 'ok': break
            except Exception: time.sleep(1)
        outs = []
        for n in [int(v) for v in args.chars.split(',')]:
            # another start of the text for every length, so that no prefix of an earlier request is reused
            ask = post('/apply-template', {'messages': [{'role': 'user', 'content': f'Request {n}. Here is part of a module:\n\n```python\n{source[:n]}\n```\n\nExplain in a few sentences what this code does.'}]})['prompt']
            r = post('/completion', {'prompt': ask, 'n_predict': args.new, 'temperature': 0, 'n_probs': 2, 'cache_prompt': False, 'ignore_eos': True})
            outs.append((r.get('tokens_evaluated'), [(s.get('token'), math.exp(s['logprob'])) for s in r.get('completion_probabilities', [])]))
        return outs
    finally:
        server.terminate()
        try: server.wait(20)
        except Exception: server.kill()
plain, spec = run([]), run(args.extra)
rows = []
for (n, a), (_, b) in zip(plain, spec):
    same = 0
    while same < min(len(a), len(b)) and a[same][0] == b[same][0]: same += 1
    gaps = sorted(abs(a[i][1] - b[i][1]) for i in range(same))
    row = {'prompt_tokens': n, 'same_until': same, 'of': min(len(a), len(b)), 'gap_max': round(gaps[-1], 4) if gaps else None, 'positions_gap_over_0.02': sum(g > 0.02 for g in gaps), 'positions_any_gap': sum(g > 1e-6 for g in gaps)}
    rows.append(row); print(json.dumps(row), flush=True)
json.dump({'extra': args.extra, 'rows': rows}, open(args.out, 'w'))
