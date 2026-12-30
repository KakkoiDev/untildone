import json, os, re, sys
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from threading import Lock
from urllib.parse import urlsplit, parse_qs
port, file = int(sys.argv[1]), sys.argv[2]
data = json.load(open(file)) if os.path.exists(file) else {'last': 0, 'notes': []}
lock = Lock()
def keep():
    with open(file + '.new', 'w') as f: json.dump(data, f)
    os.replace(file + '.new', file)
def good(n, new):
    if not isinstance(n, dict) or set(n) - {'text', 'tags', 'done'} or new and 'text' not in n: return False
    if 'text' in n and (not isinstance(n['text'], str) or not n['text'].strip()): return False
    if 'tags' in n and (not isinstance(n['tags'], list) or not all(isinstance(t, str) for t in n['tags'])): return False
    return not ('done' in n and not isinstance(n['done'], bool))
class H(BaseHTTPRequestHandler):
    def log_message(self, *a): pass
    def say(self, code, value=None):
        body = b'' if code == 204 else (json.dumps(value) + '\n').encode()
        self.send_response(code)
        if code != 204: self.send_header('Content-Type', 'application/json'); self.send_header('Content-Length', str(len(body)))
        self.end_headers(); self.wfile.write(body)
    def do(self):
        raw = self.rfile.read(int(self.headers.get('Content-Length') or 0))
        with lock: self.say(*self.work(raw))
    do_GET = do_POST = do_PATCH = do_DELETE = do_PUT = do
    def work(self, raw):
        url, m = urlsplit(self.path), self.command
        no, bad, never = (404, {'error': 'not found'}), (400, {'error': 'bad note'}), (405, {'error': 'not allowed'})
        try: body = json.loads(raw)
        except ValueError: body = None
        if url.path == '/tags':
            if m != 'GET': return never
            count = {}
            for n in data['notes']:
                for t in n['tags']: count[t] = count.get(t, 0) + 1
            return 200, dict(sorted(count.items()))
        if url.path == '/notes':
            if m == 'GET':
                q = {k: v[-1] for k, v in parse_qs(url.query, keep_blank_values=True).items()}; got = data['notes']
                if 'tag' in q: got = [n for n in got if q['tag'] in n['tags']]
                if 'done' in q: got = [n for n in got if n['done'] == (q['done'] == 'true')]
                if 'q' in q: got = [n for n in got if q['q'].lower() in n['text'].lower()]
                return 200, got
            if m != 'POST': return never
            if not good(body, True): return bad
            data['last'] += 1
            note = {'id': data['last'], 'text': body['text'], 'tags': list(dict.fromkeys(body.get('tags', []))), 'done': body.get('done', False)}
            data['notes'].append(note); keep(); return 201, note
        found = re.fullmatch(r'/notes/(\d+)', url.path)
        note = next((n for n in data['notes'] if found and n['id'] == int(found[1])), None)
        if not note: return no
        if m == 'GET': return 200, note
        if m == 'DELETE': data['notes'].remove(note); keep(); return 204, None
        if m != 'PATCH': return never
        if not good(body, False): return bad
        for k in body: note[k] = list(dict.fromkeys(body[k])) if k == 'tags' else body[k]
        keep(); return 200, note
ThreadingHTTPServer(('127.0.0.1', port), H).serve_forever()
