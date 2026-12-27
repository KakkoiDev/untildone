#!/usr/bin/env python3
"""toolcalls.py: does the model still call its tools correctly?

  toolcalls.py --label NAME --model FILE.gguf --tools LEAF_TOOLS --out results.jsonl [-- extra llama-server arguments]

LEAF_TOOLS is frognano/harness/leaf/tools.py of a checkout of github.com/microsoft/FrogNano; it is read as data, never run.
Twelve requests, each of which needs exactly one of the five tools (Read, Write, Edit, Glob, Bash), with the model's own system
prompt and tool definitions, greedy. A call counts as valid when the server parsed it as a tool call, the tool exists, its
arguments are JSON and hold every required parameter; as right when it is also the tool the request needs."""
import argparse, ast, json, os, subprocess, sys, time, urllib.request
p = argparse.ArgumentParser()
p.add_argument('--label', required=True); p.add_argument('--model', required=True); p.add_argument('--tools', required=True); p.add_argument('--out', required=True)
p.add_argument('--server', default=os.path.join(os.environ.get('LLAMA_BIN', ''), 'llama-server'))
p.add_argument('--port', type=int, default=8191); p.add_argument('--threads', type=int, default=4); p.add_argument('extra', nargs='*')
args = p.parse_args()
consts = {}
for node in ast.parse(open(args.tools).read()).body:
    if isinstance(node, ast.Assign) and isinstance(node.targets[0], ast.Name):
        try: consts[node.targets[0].id] = ast.literal_eval(node.value)
        except Exception: pass
SYSTEM, TOOLS = consts['SYSTEM_PROMPT'], consts['OPENAI_TOOLS']
required = {t['function']['name']: t['function']['parameters'].get('required', []) for t in TOOLS}
ASKS = [('Read', 'Show me what is in src/app/config.py.'), ('Read', 'Open README.md, I want to see lines 40 to 80.'),
        ('Write', 'Create the file hello.py with one line that prints "hello".'), ('Write', 'Make a new file notes/todo.txt that holds the two lines "buy milk" and "call Sam".'),
        ('Edit', 'In utils/text.py replace the string `def slugify(s):` with `def slugify(s: str) -> str:`.'), ('Edit', 'In setup.cfg change every `python_requires = >=3.8` to `python_requires = >=3.10`.'),
        ('Glob', 'Which Python test files are there under tests/? Use a file pattern.'), ('Glob', 'Find every Markdown file in the docs folder and below.'),
        ('Bash', 'Run the test suite with pytest -q.'), ('Bash', 'What does `git status --short` say?'),
        ('Bash', 'Count the lines of src/main.py with wc.'), ('Read', 'Look at the first 30 lines of pyproject.toml.')]
url = f'http://127.0.0.1:{args.port}'
log = open(f'{args.out}.{args.label}.server.log', 'w')
server = subprocess.Popen([args.server, '-m', args.model, '--port', str(args.port), '-t', str(args.threads), '-c', '8192', '-np', '1', '--jinja',
                           '--reasoning-budget', '0', '--chat-template-kwargs', '{"enable_thinking":false}', '--cache-ram', '0'] + args.extra, stdout=log, stderr=subprocess.STDOUT)
try:
    began = time.time()
    while True:
        try:
            if json.load(urllib.request.urlopen(url + '/health', timeout=3)).get('status') == 'ok': break
        except Exception: pass
        if server.poll() is not None or time.time() - began > 600: sys.exit(f'{args.label}: the server did not start, see {log.name}')
        time.sleep(1)
    valid = right = 0; rows = []; t0 = time.time(); tokens = 0
    for want, ask in ASKS:
        body = {'messages': [{'role': 'system', 'content': SYSTEM}, {'role': 'user', 'content': ask}], 'tools': TOOLS, 'temperature': 0, 'max_tokens': 300}
        reply = json.load(urllib.request.urlopen(urllib.request.Request(url + '/v1/chat/completions', json.dumps(body).encode(), {'Content-Type': 'application/json'}), timeout=1800))
        msg = reply['choices'][0]['message']; tokens += reply.get('usage', {}).get('completion_tokens', 0)
        calls = msg.get('tool_calls') or []
        ok = False; name = ''
        if calls:
            name = calls[0]['function']['name']
            try:
                given = json.loads(calls[0]['function']['arguments']) if isinstance(calls[0]['function']['arguments'], str) else calls[0]['function']['arguments']
                ok = name in required and isinstance(given, dict) and all(k in given for k in required[name])
            except Exception: ok = False
        valid += ok; right += ok and name == want
        rows.append({'ask': ask, 'want': want, 'tool': name, 'valid': ok, 'calls': calls, 'content': (msg.get('content') or '')[:300]})
    out = {'label': args.label, 'model': os.path.basename(args.model), 'extra': ' '.join(args.extra), 'asked': len(ASKS), 'valid': valid, 'right_tool': right,
           'seconds': round(time.time() - t0, 1), 'new_tokens': tokens, 'rows': rows}
    open(args.out, 'a').write(json.dumps(out) + '\n')
    print(args.label, {k: v for k, v in out.items() if k not in ('rows', 'label')}, flush=True)
finally:
    server.terminate()
    try: server.wait(20)
    except Exception: server.kill()
