"""Build the coding-agent text used to calibrate and to evaluate.
  corpus.py SERVER_URL OUTDIR LEAF_TOOLS [OWN_PROGRAMS.jsonl TASKS_DIR]
LEAF_TOOLS is frognano/harness/leaf/tools.py of a checkout of github.com/microsoft/FrogNano (read as data, never run).
OWN_PROGRAMS.jsonl (optional): rows {"case", "code"} with programs the dense model wrote itself; TASKS_DIR/<case>/TASK.md is the task.
Writes OUTDIR/calib.txt and OUTDIR/eval.txt: documents separated by lines that hold only <<<>>>.
Every document is a conversation in the model's own chat format (rendered by llama-server's /apply-template from the template in
the GGUF), with FrogNano's own system prompt and tools (Leaf: Read, Write, Edit, Glob, Bash), about real Python source files of
this machine's standard library. Files for calib and eval are disjoint."""
import ast, json, os, random, sys, sysconfig, urllib.request
url, out, LEAF = sys.argv[1], sys.argv[2], sys.argv[3]
consts = {}
for node in ast.parse(open(LEAF).read()).body:   # the repository is data: its constants are read, nothing of it is run
    if isinstance(node, ast.Assign) and isinstance(node.targets[0], ast.Name):
        try: consts[node.targets[0].id] = ast.literal_eval(node.value)
        except Exception: pass
SYSTEM, TOOLS = consts['SYSTEM_PROMPT'], consts['OPENAI_TOOLS']
def render(messages, tools):
    body = {'messages': messages}
    if tools: body['tools'] = TOOLS
    req = urllib.request.Request(url + '/apply-template', json.dumps(body).encode(), {'Content-Type': 'application/json'})
    text = json.load(urllib.request.urlopen(req, timeout=60))['prompt']
    tail = '<|im_start|>assistant\n'
    for cut in (tail + '<think>\n\n</think>\n\n', tail + '<think>\n', tail):
        if text.endswith(cut): return text[:-len(cut)]
    return text
def call(name, **args): return {'type': 'function', 'function': {'name': name, 'arguments': args}}
def numbered(lines, first): return '\n'.join(f'{first + n:6d}\t{l}' for n, l in enumerate(lines))
lib = sysconfig.get_paths()['stdlib']
names = sorted(n for n in os.listdir(lib) if n.endswith('.py') and 8000 < os.path.getsize(f'{lib}/{n}') < 120000)
rng = random.Random(7); rng.shuffle(names)
def document(name, n, tools):
    src = open(f'{lib}/{name}', encoding='utf-8', errors='replace').read().splitlines()
    r = random.Random(f'{name}/{n}')
    start = r.randrange(0, max(1, len(src) - 40)); chunk = src[start:start + 22]
    code = [l for l in chunk if l.strip() and not l.strip().startswith('#')]
    old = code[len(code) // 2] if code else 'pass'
    new = old + '  # checked' if r.random() < 0.3 else old.replace('return ', 'return (', 1) + (')' if 'return ' in old else '') if 'return ' in old else old.rstrip() + '\n' + ' ' * (len(old) - len(old.lstrip())) + 'logger.debug("reached %s", __name__)'
    path = f'src/{name}'
    asks = [f'The function around line {start + 10} of {path} misbehaves for empty input. Find the cause and fix it.',
            f'Add logging to {path} near line {start + 10} so that we can see when that branch runs, then run the tests.',
            f'Review {path} lines {start + 1}-{start + 22} and make the smallest change that keeps the behaviour and passes the tests.']
    m = [{'role': 'system', 'content': SYSTEM}, {'role': 'user', 'content': asks[n % 3]},
         {'role': 'assistant', 'content': f'I will read the relevant part of {path} first.', 'tool_calls': [call('Read', file_path=path, offset=start + 1, limit=22)]},
         {'role': 'tool', 'content': numbered(chunk, start + 1)},
         {'role': 'assistant', 'content': 'The line below is the one to change. I will make a minimal edit.', 'tool_calls': [call('Edit', file_path=path, old_string=old, new_string=new)]},
         {'role': 'tool', 'content': f'Edited {path}: 1 replacement.'},
         {'role': 'assistant', 'content': '', 'tool_calls': [call('Bash', command=f'python -m pytest -q tests/test_{name[:-3]}.py', description='Run the tests of the module')]},
         {'role': 'tool', 'content': f'{r.randrange(3, 60)} passed in {r.random() * 3:.2f}s'},
         {'role': 'assistant', 'content': f'The tests pass. I changed one line in {path}:\n\n```python\n{new}\n```\n\nNothing else was touched.'}]
    if n % 4 == 1:   # a new file written whole, as the Write tool takes it
        body = '\n'.join(src[start:start + 25])
        m[4] = {'role': 'assistant', 'content': 'I will put the helper into its own module.', 'tool_calls': [call('Write', file_path=f'src/_{name}', content=body)]}
        m[5] = {'role': 'tool', 'content': f'Wrote src/_{name} ({len(body)} bytes).'}
    return render(m, tools)
OWN, TASKS = (sys.argv[4], sys.argv[5]) if len(sys.argv) > 5 else ('', '')   # the dense model's own programs for small tasks
def own(cases):
    docs = []
    for line in open(OWN) if OWN else []:
        row = json.loads(line)
        if row['case'] in cases:
            task = open(f"{TASKS}/{row['case']}/TASK.md").read().strip()
            docs.append(render([{'role': 'user', 'content': task + '\nReply with the complete file in one code block.'}, {'role': 'assistant', 'content': '```\n' + row['code'] + '```'}], False))
    return docs
def write(file, files, per, cases):
    docs = [document(name, i, tools=(i % 8 == 0)) for i, name in enumerate(files) for n in range(per)] + own(cases)
    open(f'{out}/{file}', 'w').write('\n<<<>>>\n'.join(docs) + '\n')
    print(file, len(docs), 'documents,', sum(len(d) for d in docs), 'characters, from', len(files), 'files')
write('calib.txt', names[:30], 1, ('roman', 'twins', 'columns'))
write('eval.txt', names[40:54], 1, ('csvjson', 'logstats', 'mdhtml'))
json.dump({'calib': names[:30], 'eval': names[40:54]}, open(f'{out}/files.json', 'w'))
