"""An OpenAI-compatible server that misbehaves on purpose. `script(n, body)` decides what request n gets:

a dict (an action), a string (raw text), or a tuple: ("http", 500), ("drop",), ("hang",), ("stall", text),
("think", chars), ("forever", text), ("cut", text), ("breaks", text, function), ("do", function): the function gets the handler and
writes the answer itself. `gets`: {path: function} does the same for GET requests.
"""
import json
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from socketserver import TCPServer


class Quick(ThreadingHTTPServer):
    """Does not ask for the name of this machine: on a Mac the answer can take half a minute."""

    def server_bind(self):
        TCPServer.server_bind(self)
        self.server_name, self.server_port = "localhost", self.server_address[1]


def wants_file(body, name=""):
    """Is this the request for the content of a file (of this one), in a conversation of its own (SPEC.md 8.4)?"""
    return body["messages"][0]["content"].startswith("You write one file") and (not name or any(f"content of {name}." in m["content"] for m in body["messages"]))


class BadModel:
    def __init__(self, script, n_ctx=8192, port=0, gets=None):
        self.script, self.requests, self.lock, outer = script, [], threading.Lock(), self

        class Handler(BaseHTTPRequestHandler):
            def log_message(self, *_):
                pass

            def json(self, value, status=200, **headers):
                body = json.dumps(value).encode()
                self.send_response(status)
                for name, text in headers.items():
                    self.send_header(name, text)
                self.send_header("Content-Length", str(len(body)))
                self.end_headers()
                self.wfile.write(body)

            def do_GET(self):
                if self.path in (gets or {}):
                    try:
                        return gets[self.path](self)
                    except OSError:
                        return None
                if self.path == "/props":
                    return self.json({"default_generation_settings": {"n_ctx": n_ctx}})
                self.json({"data": [{"id": "bad"}]})

            def send(self, **delta):
                finish = delta.pop("finish", None)
                self.wfile.write(b"data: " + json.dumps({"choices": [{"delta": delta, "finish_reason": finish}]}).encode() + b"\n\n")
                self.wfile.flush()

            def do_POST(self):
                body = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
                if not self.path.endswith("/chat/completions"):
                    return self.json({"error": "not found"}, 404)
                with outer.lock:
                    n = len(outer.requests)
                    outer.requests.append(body)
                size = sum(len(m["content"]) for m in body["messages"]) // 4
                if size > n_ctx:
                    return self.json({"error": {"message": f"request ({size} tokens) exceeds the available context size"}}, 400)
                what = outer.script(n, body)
                if isinstance(what, dict) and "content" in what and what.get("tool") == "write_file" and wants_file(body, what["path"]):
                    what = f"```\n{what['content']}```"     # it need not care whether it is asked for the action or, at once, for the file
                if isinstance(what, dict):
                    what = json.dumps(what)
                kind = what[0] if isinstance(what, tuple) else "text"
                try:
                    if kind == "do":
                        return what[1](self)
                    if kind == "http":
                        return self.json({"error": "Compute error"}, what[1])
                    if kind == "drop":
                        return self.connection.close()
                    if kind == "hang":
                        return time.sleep(3600)
                    self.send_response(200)
                    self.end_headers()
                    if kind == "stall":
                        self.send(content=what[1])
                        return time.sleep(3600)
                    if kind == "think":
                        for _ in range(what[1] // 50):
                            self.send(reasoning_content=f"Hmm, wait, maybe option {time.monotonic_ns() % 9973} is better? Let me see. "[:50])
                        return self.send(finish="stop")
                    if kind == "forever":
                        while True:
                            self.send(content=what[1])
                    if kind == "breaks":                   # ("breaks", text, what happens then): dies in the middle of a reply
                        self.send(content=what[1][:-100])
                        time.sleep(1.1)
                        self.send(content=what[1][-100:])
                        time.sleep(0.2)
                        what[2]()
                        return self.connection.close()
                    if kind == "slow-thinker":             # ("slow-thinker", chars, action, inline)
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
                except (BrokenPipeError, ConnectionResetError, OSError):
                    pass

        self.server = Quick(("127.0.0.1", port), Handler)
        self.server.daemon_threads = True
        threading.Thread(target=self.server.serve_forever, daemon=True).start()
        self.url = f"http://127.0.0.1:{self.server.server_address[1]}/v1"

    def asked(self, times=1, seconds=60):
        """Waits until so many requests came."""
        end = time.monotonic() + seconds
        while len(self.requests) < times:
            if time.monotonic() > end:
                raise AssertionError(f"{len(self.requests)} requests in {seconds} s")
            time.sleep(0.02)

    def close(self):
        self.server.shutdown()
        self.server.server_close()
