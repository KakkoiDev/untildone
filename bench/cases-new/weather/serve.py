"""Serves another forecast on this machine and compares what weather.blood prints for it."""
import http.server
import json
import subprocess
import sys
import threading

DAYS = {"time": ["2026-07-01", "2026-07-02"], "temperature_2m_max": [33.5, 28.4], "temperature_2m_min": [24.6, 22.7], "precipitation_sum": [0.9, 1.0]}
WANT = ["2026-07-01: 24.6 to 33.5", "2026-07-02: 22.7 to 28.4, take an umbrella", "Warmest: 2026-07-01"]


class Answer(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        body = json.dumps({"latitude": 1.5, "daily": DAYS}).encode()
        self.send_response(200)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *_):
        pass


server = http.server.HTTPServer(("127.0.0.1", 0), Answer)
threading.Thread(target=server.serve_forever, daemon=True).start()
run = subprocess.run(["blood", "run", "weather.blood", "--", f"http://127.0.0.1:{server.server_port}/forecast"], capture_output=True, text=True, stdin=subprocess.DEVNULL)
got = [line.strip() for line in run.stdout.splitlines() if line.strip()]
if got != WANT:
    sys.exit(f"wanted {WANT}, got {got}\n{run.stderr[-500:]}")
