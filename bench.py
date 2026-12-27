#!/usr/bin/env python3
"""bench.py: the same workloads for every model and setting, through llama-server.

  bench.py --label dense-q4 --model dense.gguf --out results.jsonl [--parallel 4] [-- extra llama-server arguments]

Workloads (greedy, a fixed number of new tokens, so every candidate does the same amount of work):
  short   a coding question of about 60 tokens, 128 new tokens
  long    about 3000 tokens of Python source and a question, 128 new tokens
  cached  the same source again with another question: the server reuses the prefix, so this is what a turn of an agent costs
  edit    the model is asked to give a file back with one small change (what an agent does all day; much of the output is a copy)
Measured: time to the first token, tokens per second for reading the prompt and for writing, peak memory of the server.
With --parallel N the server gets N slots and N short requests at once: tokens per second in total."""
import argparse, json, os, subprocess, sys, sysconfig, time, threading, urllib.request
p = argparse.ArgumentParser()
p.add_argument('--label', required=True); p.add_argument('--model', required=True); p.add_argument('--out', required=True)
p.add_argument('--server', default=os.path.join(os.environ.get('LLAMA_BIN', ''), 'llama-server'))
p.add_argument('--port', type=int, default=8190); p.add_argument('--threads', type=int, default=4)
p.add_argument('--new', type=int, default=128); p.add_argument('--parallel', type=int, default=0)
p.add_argument('--only', default=''); p.add_argument('extra', nargs='*')
args = p.parse_args()
url = f'http://127.0.0.1:{args.port}'
slots = max(1, args.parallel)
cmd = [args.server, '-m', args.model, '--port', str(args.port), '-t', str(args.threads), '-c', str(8192 * slots), '-np', str(slots), '--jinja',
       '--reasoning-budget', '0', '--chat-template-kwargs', '{"enable_thinking":false}', '--cache-ram', '0'] + args.extra
log = open(f'{args.out}.{args.label}.server.log', 'w')
server = subprocess.Popen(cmd, stdout=log, stderr=subprocess.STDOUT)
def post(path, body, stream=False):
    req = urllib.request.Request(url + path, json.dumps(body).encode(), {'Content-Type': 'application/json'})
    return urllib.request.urlopen(req, timeout=3600)
try:
    began = time.time()
    while True:
        try:
            if json.load(urllib.request.urlopen(url + '/health', timeout=3)).get('status') == 'ok': break
        except Exception: pass
        if server.poll() is not None: sys.exit(f'{args.label}: the server stopped, see {log.name}')
        if time.time() - began > 600: sys.exit('the server did not start')
        time.sleep(1)
    load_s = time.time() - began
    lib = sysconfig.get_paths()['stdlib']
    source = open(f'{lib}/textwrap.py').read()[:9000]
    small = open(f'{lib}/bisect.py').read()[:2600]
    def prompt(messages):
        return json.load(post('/apply-template', {'messages': messages}))['prompt']
    work = {
        'short': prompt([{'role': 'user', 'content': 'Write a Python function parse_duration(text) that turns strings like "1h30m", "45s" or "2d" into seconds, raises ValueError for anything else, and add three unit tests.'}]),
        'long': prompt([{'role': 'user', 'content': f'Here is a module:\n\n```python\n{source}\n```\n\nExplain in a few sentences what the class TextWrapper does, then write a unit test for its handling of long words.'}]),
        'cached': prompt([{'role': 'user', 'content': f'Here is a module:\n\n```python\n{source}\n```\n\nList the public functions of this module with one line each.'}]),
        'edit': prompt([{'role': 'user', 'content': f'Here is bisect.py:\n\n```python\n{small}\n```\n\nRename the parameter `lo` to `low` everywhere and give back the complete file in one code block, nothing else.'}]),
    }
    def run(name, text, new):
        t0 = time.time(); first = None; out = ''; last = {}
        with post('/completion', {'prompt': text, 'n_predict': new, 'temperature': 0, 'stream': True, 'cache_prompt': True, 'ignore_eos': name != 'edit', 'id_slot': -1}) as r:
            for line in r:
                if not line.startswith(b'data: '): continue
                d = json.loads(line[6:])
                if d.get('content') and first is None: first = time.time() - t0
                out += d.get('content', '')
                if d.get('stop'): last = d
        tm = last.get('timings', {})
        return {'workload': name, 'first_token_s': round(first or 0, 3), 'prompt_tokens': tm.get('prompt_n'), 'prompt_tps': round(tm.get('prompt_per_second') or 0, 2),
                'new_tokens': tm.get('predicted_n'), 'write_tps': round(tm.get('predicted_per_second') or 0, 2), 'total_s': round(time.time() - t0, 2),
                'cached_tokens': tm.get('cache_n'), 'draft_n': tm.get('draft_n'), 'draft_accepted': tm.get('draft_n_accepted'), 'text': out[:6000]}
    rows = []
    if args.parallel:
        results = [None] * slots
        def one(i): results[i] = run('short', work['short'] + ' ' * i, args.new)
        t0 = time.time(); threads = [threading.Thread(target=one, args=(i,)) for i in range(slots)]
        [t.start() for t in threads]; [t.join() for t in threads]
        took = time.time() - t0
        rows.append({'workload': f'parallel{slots}', 'new_tokens': sum(r['new_tokens'] for r in results), 'total_s': round(took, 2), 'write_tps_total': round(sum(r['new_tokens'] for r in results) / took, 2)})
    else:
        run('short', prompt([{'role': 'user', 'content': 'Say hello.'}]), 8)       # warm up
        for name in ('short', 'long', 'cached', 'edit'):
            if args.only and name not in args.only.split(','): continue
            rows.append(run(name, work[name], 700 if name == 'edit' else args.new))
    peak = 0
    for line in open(f'/proc/{server.pid}/status'):
        if line.startswith('VmHWM'): peak = int(line.split()[1]) / 1024
    with open(args.out, 'a') as f:
        for row in rows:
            row.update(label=args.label, model=os.path.basename(args.model), extra=' '.join(args.extra), threads=args.threads, peak_mb=round(peak), load_s=round(load_s, 1))
            f.write(json.dumps(row) + '\n')
            print(args.label, {k: v for k, v in row.items() if k not in ('text', 'label', 'model', 'extra')}, flush=True)
finally:
    server.terminate()
    try: server.wait(20)
    except Exception: server.kill()
