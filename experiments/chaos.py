"""A real model on a bad night: the harness has to finish anyway.

A proxy in front of the server breaks a share of the requests (HTTP 500, dropped connection, a hang before the first
token, silence mid-reply, a reply that repeats for ever, prose instead of an action). Meanwhile the worker process and
the model server are killed with SIGKILL at intervals. The harness owns the server through --server-cmd.

python3 experiments/chaos.py --server-cmd "llama-server -m x.gguf --port 8101 ..." --port 8101 --task files --out runs/chaos
"""
import argparse
import http.client
import json
import os
import random
import re
import signal
import subprocess
import sys
import threading
import time
from collections import Counter
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.path[:0] = [str(HERE.parent), str(HERE)]
from compare import answered, grade  # noqa: E402
from tasks import TASKS  # noqa: E402
from untildone.cli import report  # noqa: E402
from untildone.task import Store, parse_markdown, read_json  # noqa: E402

KINDS = ["http500", "drop", "hang", "silence", "repeat", "prose"]


def proxy(port, rate, seed, tally):
    dice = random.Random(seed)

    class Handler(BaseHTTPRequestHandler):
        def log_message(self, *_):
            pass

        def forward(self, method, body=None):
            conn = http.client.HTTPConnection("127.0.0.1", port, timeout=600)
            conn.request(method, self.path, body, {"Content-Type": "application/json"})
            return conn, conn.getresponse()

        def do_GET(self):
            try:
                conn, res = self.forward("GET")
                data = res.read()
                self.send_response(res.status)
                self.send_header("Content-Length", str(len(data)))
                self.end_headers()
                self.wfile.write(data)
            except OSError:
                self.connection.close()

        def text(self, text):
            self.wfile.write(b"data: " + json.dumps({"choices": [{"delta": {"content": text}}]}).encode() + b"\n\n")
            self.wfile.flush()

        def do_POST(self):
            body = self.rfile.read(int(self.headers["Content-Length"]))
            fault = dice.choice(KINDS) if dice.random() < rate else None
            tally[fault or "clean"] += 1
            try:
                if fault == "http500":
                    self.send_response(500)
                    self.end_headers()
                    return self.wfile.write(b'{"error":"Compute error"}')
                if fault == "drop":
                    return self.connection.close()
                if fault == "hang":
                    return time.sleep(600)
                if fault:
                    self.send_response(200)
                    self.end_headers()
                    if fault == "silence":
                        self.text('{"thought":"Let me')
                        return time.sleep(600)
                    if fault == "prose":
                        self.text("Great question! I will now carefully think about how to approach this task.")
                        return self.wfile.write(b"data: [DONE]\n\n")
                    while True:
                        self.text("wait, but actually, ")
                conn, res = self.forward("POST", body)
                self.send_response(res.status)
                self.end_headers()
                while chunk := res.read1(4096):
                    self.wfile.write(chunk)
                    self.wfile.flush()
                conn.close()
            except (OSError, http.client.HTTPException):
                self.close_connection = True

    server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
    server.daemon_threads = True
    threading.Thread(target=server.serve_forever, daemon=True).start()
    return f"http://127.0.0.1:{server.server_address[1]}/v1"


def main():
    p = argparse.ArgumentParser()
    p.add_argument("--server-cmd", required=True)
    p.add_argument("--port", type=int, required=True)
    p.add_argument("--task", default="files")
    p.add_argument("--out", required=True)
    p.add_argument("--rate", type=float, default=0.2, help="share of requests that are broken")
    p.add_argument("--kill-worker", type=float, default=45, help="seconds between kills of the worker")
    p.add_argument("--kill-server", type=float, default=100)
    p.add_argument("--seconds", type=float, default=0, help="limit; 0 = none")
    p.add_argument("--seed", type=int, default=1)
    p.add_argument("--no-checks", action="store_true", help="take the checks out of the task: the model has to propose its own")
    args = p.parse_args()
    folder = Path(args.out).resolve()
    folder.mkdir(parents=True)
    files, text = TASKS[args.task]
    given = re.sub(r"\n +check: .*", "", text) if args.no_checks else text
    for rel, body in {**files, "TASK.md": given}.items():
        (folder / rel).parent.mkdir(parents=True, exist_ok=True)
        (folder / rel).write_text(body)
    tally, kills, stop = Counter(), Counter(), threading.Event()
    url = proxy(args.port, args.rate, args.seed, tally)

    def killer(what, every, find):
        while not stop.wait(every):
            pid = find()
            if pid:
                try:
                    os.kill(pid, signal.SIGKILL)
                    kills[what] += 1
                except OSError:
                    pass

    def server_pid():
        out = subprocess.run(["pgrep", "-f", rf"^[^ ]*llama-server .*--port {args.port}( |$)"], capture_output=True, text=True).stdout.split()
        return int(out[0]) if out else None

    threading.Thread(target=killer, args=("worker", args.kill_worker, lambda: (read_json(folder / ".untildone/heartbeat.json", {}) or {}).get("pid")), daemon=True).start()
    threading.Thread(target=killer, args=("server", args.kill_server, server_pid), daemon=True).start()
    started = time.time()
    code = subprocess.run([sys.executable, "-m", "untildone", "run", str(folder / "TASK.md"), "--dir", str(folder), "--url", url, "--server-cmd", args.server_cmd,
                           "--hours", str(args.seconds / 3600), "--first-token-seconds", "40", "--idle-seconds", "10", "--quiet"], cwd=HERE.parent).returncode
    stop.set()
    passed = grade(folder, parse_markdown(text)[1])
    row = dict(task=args.task, checks=not args.no_checks, exit=code, steps=f"{sum(passed)}/{len(passed)}", answered=f"{sum(answered(folder, parse_markdown(text)[1], passed, files))}/{len(passed)}", seconds=round(time.time() - started), kills=dict(kills), requests=dict(tally))
    (folder / "chaos.json").write_text(json.dumps(row))
    print(json.dumps(row))
    print(report(Store(folder)))


if __name__ == "__main__":
    main()
