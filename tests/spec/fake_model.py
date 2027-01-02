"""A model server that does what a test says, over HTTP only. `script(n, body)` decides the answer to chat request n (from 0):

a dict (sent as JSON text), a string (sent as it is), or a tuple:
("http", status[, message]), ("drop",) no answer, ("hang",) silence, ("stall", text) silence after this text,
("think", chars[, finish]) reasoning without an answer, ("ponder",) reasoning for ever, slowly, ("thinks", chars, action, inline) reasoning, then an action,
("forever", text) the same text for ever, ("drip",) new text for ever, slowly, ("cut", text) ended by the length limit,
("raw", status, text) this body as it is, ("slow", text) 40 characters in every half second, ("breaks", text, function) the connection is lost after this text, and the function is called.

The question whether a model exists (max_tokens 1) is answered by the server itself and is not one of the requests.
"""
import hashlib
import json
import os
import sys
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from socketserver import TCPServer


class Quick(ThreadingHTTPServer):
    """Does not ask for the name of this machine: on a Mac the answer can take half a minute."""

    def server_bind(self):
        TCPServer.server_bind(self)
        self.server_name, self.server_port = "localhost", self.server_address[1]


class FakeModel:
    def __init__(self, script, n_ctx=8192, port=0, models=("bad",), unknown=(), props=True, loaded=None, key="", tokenize=None):
        """`unknown`: models it answers 404 for. `props`: like llama-server; without it `loaded` is what Ollama says in /api/ps.
        `key`: without it every answer is 401. `tokenize`: what it says to POST /tokenize, as llama-server `{"tokens": [N]}`; "hang" is
        silence, a number that status; without it there is no such question, as at other servers."""
        self.script, self.requests, self.headers, self.paths, self.lock, outer = script, [], [], [], threading.Lock(), self
        self.sick = False                                        # True: every request is an error, /models too
        self.failing = False                                     # True or a status: the smallest request is an error

        class Handler(BaseHTTPRequestHandler):
            def log_message(self, *_):
                pass

            def json(self, value, status=200):
                body = json.dumps(value).encode()
                self.send_response(status)
                self.send_header("Content-Length", str(len(body)))
                self.end_headers()
                self.wfile.write(body)

            def locked(self):
                if wrong := key and self.headers.get("Authorization") != "Bearer " + key:
                    self.json({"error": "no key"}, 401)
                return wrong

            def do_GET(self):
                outer.paths.append(self.path)
                if self.locked():
                    return None
                if outer.sick:
                    return self.json({"error": "sick"}, 503)
                if self.path == "/props" and props:
                    return self.json({"default_generation_settings": {"n_ctx": n_ctx}})
                if self.path == "/api/ps" and loaded:
                    return self.json({"models": loaded})
                if self.path == "/v1/models":
                    return self.json({"data": [{"id": name} for name in models]})
                self.json({"error": "not found"}, 404)

            def send(self, finish=None, **delta):
                self.wfile.write(b"data: " + json.dumps({"choices": [{"delta": delta, "finish_reason": finish}]}).encode() + b"\n\n")
                self.wfile.flush()

            def do_POST(self):
                outer.paths.append(self.path)
                body = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
                if self.locked():
                    return None
                if self.path == "/tokenize" and tokenize is not None:
                    if tokenize == "hang":
                        return time.sleep(3600)
                    return self.json({"error": "Loading model"}, tokenize) if isinstance(tokenize, int) else self.json(tokenize)
                if self.path != "/v1/chat/completions":
                    return self.json({}, 200 if loaded else 404)
                if outer.failing and self.path == "/v1/chat/completions" and body.get("max_tokens") == 1:
                    return self.json({"error": "Compute error"}, 500 if outer.failing is True else outer.failing)
                if body.get("max_tokens") == 1:
                    return self.json({"error": "no such model"} if body["model"] in unknown else {}, 404 if body["model"] in unknown else 200)
                with outer.lock:
                    n = len(outer.requests)
                    outer.requests.append(body)
                    outer.headers.append(dict(self.headers))
                size = sum(len(m["content"]) + len(m.get("reasoning_content") or "") for m in body["messages"]) // 4     # a thought takes room too
                if size > n_ctx:
                    return self.json({"error": {"message": f"request ({size} tokens) exceeds the available context size"}}, 400)
                what = outer.script(n, body)
                if isinstance(what, dict):
                    what = json.dumps(what)
                kind = what[0] if isinstance(what, tuple) else "text"
                try:
                    if kind == "http":
                        return self.json({"error": what[2] if len(what) > 2 else "Compute error"}, what[1])
                    if kind == "drop":
                        return self.connection.close()
                    if kind == "hang":
                        return time.sleep(3600)
                    if kind == "raw":
                        self.send_response(what[1])
                        self.end_headers()
                        return self.wfile.write(what[2].encode())
                    self.send_response(200)
                    self.send_header("Content-Type", "text/event-stream")
                    self.end_headers()
                    if kind == "stall":
                        self.send(content=what[1])
                        return time.sleep(3600)
                    if kind == "think":
                        for n in range(what[1] // 50):
                            self.send(reasoning_content=f"Hmm, wait, maybe option {n * 7919 % 9973} is better? Let me see. "[:50])
                        return self.send(finish=what[2] if len(what) > 2 else "stop")
                    if kind == "ponder":
                        for n in range(10 ** 6):
                            self.send(reasoning_content=f"Maybe option {n * 7919 % 9973}. ")
                            time.sleep(0.2)
                    if kind == "forever":
                        while True:
                            self.send(content=what[1])
                    if kind == "drip":
                        began = time.monotonic()
                        for n in range(10 ** 6):                       # by the clock, as "slow": on a Mac of GitHub a sleep of 0.2 s took 0.33
                            self.send(content=hashlib.md5(b"%d" % n).hexdigest() + " ")
                            time.sleep(max(0, began + 0.2 * (n + 1) - time.monotonic()))
                    if kind == "slow":
                        began = time.monotonic()
                        for at in range(0, len(what[1]), 40):
                            self.send(content=what[1][at:at + 40])     # by the clock: a sleep can take longer than it should
                            time.sleep(max(0, began + 0.5 * (at // 40 + 1) - time.monotonic()))
                        return self.send(finish="stop")
                    if kind == "breaks":
                        self.send(content=what[1][:-100])
                        time.sleep(1.1)
                        self.send(content=what[1][-100:])
                        time.sleep(0.2)
                        what[2]()
                        return self.connection.close()
                    if kind == "thinks":
                        thought = "".join(f"Option {i * 7919 % 9973}: maybe line {i}. " for i in range(what[1] // 25))[:what[1]]
                        if what[3]:
                            what = "<think>" + thought + "</think>" + json.dumps(what[2])
                        else:
                            for at in range(0, len(thought), 50):
                                self.send(reasoning_content=thought[at:at + 50])
                            what = json.dumps(what[2])
                    text = what[1] if kind == "cut" else what
                    for at in range(0, len(text), 40):
                        self.send(content=text[at:at + 40])
                    self.send(finish="length" if kind == "cut" else "stop")
                    self.wfile.write(b"data: [DONE]\n\n")
                except OSError:
                    pass                                         # the client cut the connection, as it should

        self.server = Quick(("127.0.0.1", port), Handler)
        self.server.daemon_threads = True
        # close() waits until serve_forever looks: with its half second, each test waited a quarter of one for each of its servers
        threading.Thread(target=self.server.serve_forever, args=(0.02,), daemon=True).start()
        self.url = f"http://127.0.0.1:{self.server.server_address[1]}/v1"

    def close(self):
        self.server.shutdown()
        self.server.server_close()


def main(port, starts, wrong, text):
    """As a program, for --server-cmd. The first time it is started it goes wrong: "dies" at a request, or "fails" every one. After that it
    answers with `text`. With "always" it fails every one each time. `starts` is a file with a line for each start."""
    with open(starts, "a") as out:
        out.write("started\n")
    first = len(open(starts).readlines()) == 1

    def script(n, body):
        if first and wrong == "dies":
            os._exit(1)
        return ("http", 500) if first or wrong == "always" else text
    FakeModel(script, port=int(port))
    time.sleep(600)


if __name__ == "__main__":
    main(*sys.argv[1:])
