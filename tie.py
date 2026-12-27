"""tie.py PORT SPEED.jsonl [SPEED2.jsonl]: where a speculative run's text departs from the plain run's, ask a PLAIN server for the
probabilities of the next token at that very point. A near-tie means harmless numerics; a clear preference for the plain run's
token means the speculative run computed something else (for example a state that was not rolled back correctly)."""
import json, sys, sysconfig, urllib.request
port = sys.argv[1]; url = f'http://127.0.0.1:{port}'
def post(path, body):
    return json.load(urllib.request.urlopen(urllib.request.Request(url + path, json.dumps(body).encode(), {'Content-Type': 'application/json'}), timeout=3600))
lib = sysconfig.get_paths()['stdlib']
source = open(f'{lib}/textwrap.py').read()[:9000]; small = open(f'{lib}/bisect.py').read()[:2600]
def prompt(messages): return post('/apply-template', {'messages': messages})['prompt']
work = {
    'short': prompt([{'role': 'user', 'content': 'Write a Python function parse_duration(text) that turns strings like "1h30m", "45s" or "2d" into seconds, raises ValueError for anything else, and add three unit tests.'}]),
    'long': prompt([{'role': 'user', 'content': f'Here is a module:\n\n```python\n{source}\n```\n\nExplain in a few sentences what the class TextWrapper does, then write a unit test for its handling of long words.'}]),
    'cached': prompt([{'role': 'user', 'content': f'Here is a module:\n\n```python\n{source}\n```\n\nList the public functions of this module with one line each.'}]),
    'edit': prompt([{'role': 'user', 'content': f'Here is bisect.py:\n\n```python\n{small}\n```\n\nRename the parameter `lo` to `low` everywhere and give back the complete file in one code block, nothing else.'}]),
}
rows = [json.loads(l) for f in sys.argv[2:] for l in open(f)]
base = {r['workload']: r['text'] for r in rows if r['label'] == 'base'}
for r in rows:
    b, t = base.get(r['workload']), r['text']
    if b is None or t == b or r['label'].startswith('base') or r['label'].startswith('q8'): continue
    n = next((i for i, (x, y) in enumerate(zip(t, b)) if x != y), min(len(t), len(b)))
    # back to a token boundary: cut the common prefix at the last space, the server continues from there
    cut = b.rfind(' ', 0, n) if ' ' in b[:n] else n
    out = post('/completion', {'prompt': work[r['workload']] + b[:cut], 'n_predict': 6, 'temperature': 0, 'n_probs': 5, 'cache_prompt': True})
    probs = out.get('completion_probabilities', [])
    print(f"\n{r['label']} {r['workload']}: departs at char {n}; plain wrote {b[cut:n+25]!r}, speculative wrote {t[cut:n+25]!r}")
    for step in probs[:4]:
        tops = step.get('top_logprobs') or step.get('probs') or []
        import math
        print('   ', repr(step.get('token', step.get('content'))), [(x.get('token', x.get('tok_str')), round(math.exp(x['logprob']) if 'logprob' in x else x.get('prob', 0), 3)) for x in tops[:4]])
