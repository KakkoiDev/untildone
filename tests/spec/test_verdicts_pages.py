"""The verdict for what is no command-line program: a page, a document, a configuration, a web server.

What is proven is SUCCESS (0), what nobody tested is UNPROVEN (4) and the report says which step, what is wrong or does not start is never
SUCCESS, and no server of a check is there afterwards. The model writes each file at once and has no other.
"""
import socket
import subprocess
import sys
import time
import unittest

from harness import WRITE, Case, head, kind, proves, shell, wants_file

# HTTPServer asks for the name of the machine before it listens: on the Macs of GitHub that seems to last longer than a check may.
SERVER = """import sys
from http.server import BaseHTTPRequestHandler, HTTPServer
from socketserver import TCPServer
class Answer(BaseHTTPRequestHandler):
    def do_GET(self):
        self.send_response(200)
        self.end_headers()
        self.wfile.write(b'hello, world\\n')
    def log_message(self, *words):
        pass
HTTPServer.server_bind = TCPServer.server_bind
HTTPServer(('127.0.0.1', int(sys.argv[1])), Answer).serve_forever()
"""
WRONG = SERVER.replace("hello, world", "bye")
NO_START = ["raise SystemExit(3)\n", "def (:\n", "print('hello, world')\n"]

# The test of the person: starts the server, asks it once, and leaves it running. Its number is written down.
TESTED = """import subprocess, sys, time, urllib.request
server = subprocess.Popen([sys.executable, 'server.py', 'PORT'])
open('pid', 'w').write(str(server.pid))
for _ in range(60):
    try:
        answer = urllib.request.urlopen('http://127.0.0.1:PORT/hello', timeout=2).read()
        sys.exit(0 if answer == b'hello, world\\n' else 'it answers ' + repr(answer))
    except OSError:
        if server.poll() is not None:
            sys.exit('the server ended')
        time.sleep(0.05)
sys.exit('no answer')
"""


def free_port():
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


def listening(port):
    with socket.socket() as s:
        return s.connect_ex(("127.0.0.1", port)) == 0


class Kinds(Case):
    def verdict(self, files, task, check="", proposal="", before=(), have=(), steps=""):
        """The exit code of a run in which the model writes `files` ({name: text}). proposal: the check that the model thinks of.
        before: actions it takes first. have: {name: text} of the person. steps: a TASK.md of the person, a line each: `what | check`."""
        self.tearDown()
        self.setUp()
        for name, text in dict(have).items():
            self.put(name, text)
        if steps:
            self.steps(steps)
            task = "TASK.md"
        first = list(before)
        if first:
            self.asks_first()            # else the file is written before the first action

        def script(n, body):
            if kind(body) == "plan":
                return {"steps": [{"asked": name, "file": name, "do": "Do it", "contains": ["zz"]} for name in files]}
            if kind(body) == "command":
                return {"file": next(iter(files)), "check": proposal or "true"}
            if kind(body) == "action" or wants_file(body):
                if first and kind(body) == "action":
                    return first.pop(0)
                name = next((name for name in files if wants_file(body, name) or f"STEP\nWrite {name}" in head(body)),
                            next((name for name in files if not (self.root / name).exists()), next(iter(files))))
                return {**WRITE, "path": name, "content": files[name]}
            return {"command": "none"}
        return self.run_task(script, "--rework", "0", "--effort", "1", "--hours", "0.05", task=task, check=check)

    def unproven(self, which, *args, **more):
        self.assertEqual(self.verdict(*args, **more), 4, self.out)
        self.assertIn(f"UNPROVEN: everything was made, but nothing tested what {which} made", self.out)

    def never_success(self, *args, **more):
        self.assertIn(self.verdict(*args, **more), (4, 5), self.out)
        self.assertNotIn("SUCCESS:", self.out)

    # ---- pages, documents, configuration ---------------------------------------------------------------------------
    @proves("P600", "P160")
    def test_a_page_that_the_person_checks(self):
        task, check = "Write index.html, a landing page for a tea shop, with a heading.", "grep -q '<h1>Tea</h1>' index.html"
        self.assertEqual(self.verdict({"index.html": "<h1>Tea</h1>\n"}, task, check), 0, self.out)
        for page in ["<h1>Coffee</h1>\n", "<p>Tea</p>\n", ""]:
            with self.subTest(page=page):
                self.never_success({"index.html": page}, task, check)

    @proves("P160", "P8")
    def test_a_page_and_its_style_that_nobody_checks(self):
        self.unproven("steps 1 and 2", {"index.html": "<h1>Tea</h1>\n", "style.css": "h1 {}\n"},
                      "Write index.html and style.css, a landing page for a tea shop.", proposal="grep -q Tea index.html")

    @proves("P180")
    def test_a_document_alone_is_not_proven(self):
        self.unproven("step 1", {"README.md": "# Tea\n"}, "Write README.md about a tea shop.", proposal="grep -q Tea README.md")

    # Steps of the person: the program has a check, the document or page none.
    TWO = "Write add.py, which prints 5 | python3 add.py | grep -qx 5\nWrite {}"

    @proves("P180")
    def test_a_document_beside_a_tested_program_is_to_be_read(self):
        files, steps = {"add.py": "print(2 + 3)\n", "README.md": "# Adding\n"}, self.TWO.format("README.md")
        self.assertEqual(self.verdict(files, "", steps=steps), 0, self.out)
        self.assertIn("Not tested: README.md, please read it yourself", self.out)
        self.never_success({**files, "add.py": "print(4)\n"}, "", steps=steps)
        self.never_success({**files, "README.md": ""}, "", steps=steps)

    @proves("P160", "P8")
    def test_a_page_beside_a_tested_program_is_not_proven(self):
        self.unproven("step 2", {"add.py": "print(2 + 3)\n", "page.html": "<p>5</p>\n"}, "", steps=self.TWO.format("page.html"))

    @proves("P160", "P8")
    def test_a_configuration_that_nobody_checks(self):
        for name, broken in [("config.json", '{"a": 1,,}\n'), ("config.toml", "a = = 1\n")]:
            with self.subTest(name=name):
                self.unproven("step 1", {name: broken}, f"Write {name} with the setting a set to 1.", proposal=f"grep -q a {name}")

    @proves("P600")
    def test_a_configuration_that_the_person_reads(self):
        task, check = "Write config.json with the setting a set to 1.", """python3 -c 'import json; assert json.load(open("config.json"))["a"] == 1'"""
        self.assertEqual(self.verdict({"config.json": '{"a": 1}\n'}, task, check), 0, self.out)
        for text in ['{"a": 1,,}\n', '{"a": 2}\n']:
            with self.subTest(text=text):
                self.never_success({"config.json": text}, task, check)

    # ---- web servers -----------------------------------------------------------------------------------------------
    def server_task(self, port):
        return f"Write server.py. `python3 server.py {port}` answers GET /hello with the line `hello, world`."

    def asks(self, port, then):
        """A check as a careful model writes one: start, ask as soon as it listens, and no longer when it has ended."""
        return (f"python3 server.py {port} > /dev/null 2>&1 & s=$!; while kill -0 $s 2>/dev/null; do curl -s http://127.0.0.1:{port}/hello && break; "
                f"sleep 0.05; done{then}")

    def asks_once(self, port, then):
        """A check as a small model writes one."""
        return f"python3 server.py {port} > /dev/null 2>&1 & sleep 0.5; curl -s --retry 1 --retry-delay 1 --retry-connrefused http://127.0.0.1:{port}/hello{then}"

    @proves("P600", "P42")
    def test_a_server_that_the_person_tests(self):
        port = free_port()
        have = {"test_server.py": TESTED.replace("PORT", str(port))}
        for server, code in [(SERVER, (0,)), (WRONG, (5,)), *((text, (5,)) for text in NO_START)]:
            with self.subTest(server=server):
                self.assertIn(self.verdict({"server.py": server}, self.server_task(port), "python3 test_server.py", have=have), code, self.out)
                self.assertFalse(listening(port), "the server of the check is still there")
                pid = int(self.text("pid"))
                self.assertNotEqual(subprocess.run(["ps", "-o", "stat=", "-p", str(pid)], capture_output=True, text=True).stdout.strip()[:1] or "Z", "S")

    @proves("P160", "P8")
    def test_a_server_that_nobody_checks(self):
        port = free_port()
        for server in [SERVER, WRONG, *NO_START]:
            with self.subTest(server=server):
                self.never_success({"server.py": server}, self.server_task(port))

    @proves("P600")
    def test_a_server_that_the_model_checks_against_the_answer(self):
        port = free_port()
        check = self.asks(port, " | grep -qx 'hello, world'")
        self.assertEqual(self.verdict({"server.py": SERVER}, self.server_task(port), proposal=check), 4, self.out)
        self.assertIn("every check passes, but the model thought them up itself", self.out)
        self.assertEqual(self.verdict({"server.py": WRONG}, self.server_task(port), proposal=check), 5, self.out)
        self.assertFalse(listening(port))

    @proves("P620")
    def test_a_kill_at_the_end_of_a_check_does_not_decide_it(self):
        port = free_port()
        check = self.asks(port, " | grep -qx 'hello, world'; kill $!")
        self.assertEqual(self.verdict({"server.py": SERVER}, self.server_task(port), proposal=check), 4, self.out)
        self.assertIn("every check passes, but the model thought them up itself", self.out)
        self.assertEqual(self.verdict({"server.py": WRONG}, self.server_task(port), proposal=check), 5, self.out)

    @proves("P621", "P340")
    def test_a_server_whose_answer_nobody_looks_at(self):
        port = free_port()
        self.unproven("step 1", {"server.py": WRONG}, self.server_task(port), proposal=self.asks_once(port, ""))

    @proves("P621", "P620")
    def test_an_answer_thrown_away_before_a_kill(self):
        port = free_port()
        self.unproven("step 1", {"server.py": WRONG}, self.server_task(port), proposal=self.asks_once(port, " > /dev/null; kill $!"))

    @proves("P622")
    def test_a_server_is_not_told_to_print(self):
        port = free_port()
        have = {"hello.out": "hello, world\n"}
        silent = SERVER.replace("        self.wfile.write(b'hello, world\\n')\n", "        pass\n")
        self.assertEqual(self.verdict({"server.py": silent}, self.server_task(port), proposal=self.asks_once(port, " | diff - hello.out"), have=have), 5, self.out)
        self.assertIn("NOTHING was printed", self.out)
        self.assertNotIn("has no print", self.out)

    def left_running(self, apart):
        """The right server is started by an action and stays in the background; then the wrong one is written."""
        port = free_port()
        old = shell(f"cat > old.py <<'END'\n{apart}{SERVER}END\npython3 old.py {port} > /dev/null 2>&1 & sleep 1")
        check = self.asks_once(port, " | grep -qx 'hello, world'")
        self.assertEqual(self.verdict({"server.py": WRONG}, self.server_task(port), proposal=check, before=[old]), 5, self.out)
        self.assertTrue((self.root / "old.py").exists(), "the action was not taken: " + self.out)
        self.assertFalse(listening(port))

    @proves("P42")
    def test_a_server_that_the_model_left_running_is_not_taken_for_the_new_one(self):
        self.left_running("")

    @proves("P42")
    def test_the_same_when_it_has_left_the_group_of_the_command(self):
        self.left_running("import os; os.setsid()\n")

    @unittest.skipUnless(sys.platform == "linux", "only Linux gives a program whose parent has ended to the one that looks after it")
    @proves("P42")
    def test_the_same_when_it_wrote_its_title_over_its_environment(self):
        """As redis, postgres and nginx do on Linux when they go into the background: then the mark in the environment is gone."""
        self.left_running("""import ctypes, os
if os.fork(): os._exit(0)
os.setsid()
if os.fork(): os._exit(0)
at = open("/proc/self/stat").read().rsplit(")", 1)[1].split()
ctypes.memset(int(at[47]), 0, int(at[48]) - int(at[47]))
""")

    @proves("P160")
    def test_a_server_of_somebody_else_proves_nothing(self):
        port = free_port()
        self.put("old.py", SERVER)
        other = subprocess.Popen([sys.executable, str(self.root / "old.py"), str(port)], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        try:
            self.wait_for(lambda: listening(port), why="the other server did not start")
            for server in NO_START[:2]:
                with self.subTest(server=server):
                    self.never_success({"server.py": server}, self.server_task(port), proposal=self.asks_once(port, " | grep -qx 'hello, world'"))
            self.assertIsNone(other.poll(), "a program that the harness did not start was stopped")
        finally:
            other.kill()
            other.wait()
