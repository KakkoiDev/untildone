"""Streams of every kind, and what the Python client makes of them, one JSON row per line: cases.py [seed] [count]

    python3 internal/llm/testdata/cases.py 1 400 | gzip -9n > internal/llm/testdata/cases.jsonl.gz
"""
import json
import random
import sys
import tempfile
import threading
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path

HERE = Path(__file__).resolve()
sys.path.insert(0, str(HERE.parent))
from patched import PYTHON  # noqa: E402

sys.path.insert(0, str(PYTHON))
from untildone import actions, kept, llm  # noqa: E402

Kept = kept.Kept

SEED, COUNT = int(sys.argv[1]) if len(sys.argv) > 1 else 1, int(sys.argv[2]) if len(sys.argv) > 2 else 400
R = random.Random(SEED)
CODE = [path.read_text() for path in sorted((HERE.parents[3] / "untildone").glob("*.py"))] + [(HERE.parents[3] / "README.md").read_text()]
STRANGE = [[], 3, "x", None, {}, {"choices": None}, {"choices": []}, {"choices": [3]}, {"choices": "abc"}, {"choices": [{}]}, {"choices": [{"delta": None}]}, {"choices": [{"delta": 3}]},
           {"choices": [{"delta": {"content": 3}}]}, {"choices": [{"delta": {"content": None}}]}, {"choices": [{"delta": {"content": []}}]}, {"choices": [{"delta": {"reasoning": ["a"]}}]},
           {"error": {"message": "Compute error"}}, {"error": "x", "choices": []}, {"error": None}, {"choices": [{"delta": {"role": "assistant"}}]}, {"usage": {"prompt_tokens": 7}},
           {"error": {"message": "This model's maximum context length is 2048 tokens"}}, {"error": "Input length exceeds the maximum: must be <= 4096"}, {"error": {"message": "failed to parse grammar"}},
           {"choices": [{"message": {"role": "assistant", "content": "whole"}, "finish_reason": "stop"}]}, {"choices": [{"delta": {}, "message": {"content": "m"}}]},
           {"choices": [{"delta": {"content": "a"}}, {"delta": {"content": "b"}}]}, {"choices": [{"delta": {"content": "x"}, "finish_reason": "length"}]}]


def prose(size):
    code = R.choice(CODE)
    at = R.randrange(max(1, len(code) - size))
    return code[at:at + size]


def looped(size):
    unit = prose(R.choice([1, 2, 5, 20, 48, 49, 100, 319, 320, 321, 400])) or "x"
    kind = R.randrange(4)
    if kind == 0:
        lines = [prose(R.randrange(3, 40)).replace("\n", " ") + R.choice(["", " über die Straße"]) for _ in range(R.randrange(1, 5))]
        return "\n".join(f"{n}{R.choice(['.', ':', '٣'])} {lines[n % len(lines)]}" for n in range(size // 20))
    return prose(R.randrange(300)) + unit * (size // len(unit) + 1) + (prose(R.randrange(1, 30)) if kind == 1 else "")


def reply():
    return R.choice([lambda: prose(R.randrange(1, 1200)), lambda: json.dumps({"thought": prose(50), "tool": "run", "command": prose(30)}), lambda: looped(R.randrange(100, 2500)), lambda: "",
                     lambda: "日本語とé🙂 " * R.randrange(1, 60)])()


def split(text):
    most, out = R.choice([1, 7, 40, 300]) if len(text) < 500 else R.choice([7, 40, 300, 3000]), []
    while text:
        n = R.randrange(1, most + 1)
        out.append(text[:n])
        text = text[n:]
    return out


SMILE = "\ud83d", "\ude00"


def halves():
    """Emoji cut in two by a server that counts in UTF-16."""
    parts = [R.choice([*SMILE, "a", "é ", "\n", SMILE[0] + "x", "y" + SMILE[0], "".join(SMILE)]) for _ in range(R.randrange(1, 30))]
    rows = [{"choices": [{"delta": {R.choice(["content", "content", "reasoning"]): part}}]} for part in parts]
    return "".join(f"data: {json.dumps(row)}\n\n" for row in rows) + 'data: {"choices": [{"finish_reason": "stop"}]}\n\n'


def stream():
    if R.random() < 0.1:
        return json.dumps({"choices": [{"message": {"role": "assistant", "content": reply()}, "finish_reason": R.choice(["stop", None])}], "usage": {"prompt_tokens": 9}}) + R.choice(["", "\n"])
    rows, think = [], R.choice(["", "", "", prose(R.randrange(900)), looped(R.randrange(200, 1200)), "y" * R.choice([399, 400, 401]), prose(R.randrange(1000, 3000))])
    style, text = R.choice(["reasoning_content", "reasoning", "inline", "inline"]), reply()
    if think and style == "inline":
        text = R.choice(["", "\n", " \u2003"]) + "<think>" + think + R.choice(["</think>", "</think>", "", "</think>\n\n<think>" + think[:500] + "</think>"]) + text
    elif think:
        rows += [{"choices": [{"delta": {style: part}}]} for part in split(think)]
    rows += [{"choices": [{"delta": {"content": part}, "finish_reason": None}]} for part in split(text)]
    if R.random() < 0.15:
        rows.insert(R.randrange(len(rows) + 1), R.choice(STRANGE))
    if R.random() < 0.9:
        rows.append({"choices": [{"delta": {}, "finish_reason": R.choice(["stop", "stop", "length"])}]})
        if R.random() < 0.7:
            rows.append({"choices": [], "usage": {"prompt_tokens": R.randrange(9999), "completion_tokens": 5, "details": {"x": 1}, "rate": 0.5}})
    lines = [R.choice(["data: ", "data: ", "data: ", "data:"]) + json.dumps(row, ensure_ascii=R.random() < 0.5) + R.choice(["\n\n", "\n\n", "\r\n\r\n", "\n"]) for row in rows]
    if R.random() < 0.3:
        lines.insert(R.randrange(len(lines) + 1), R.choice([": keep-alive\n\n", "event: x\n", "data: {\"broken\n", "data:\n", "\n\n\n", "nothing\n", "error: {\"code\":400,\"message\":\"the request exceeds the available context size\"}\n", "error: Compute error\n",
                                                                  "{\"error\": \"no\"}\n"]))
    return "".join(lines) + R.choice(["data: [DONE]\n\n", "data: [DONE]\n\n", "data: [DONE]", ""])


class Handler(BaseHTTPRequestHandler):
    def log_message(self, *_):
        pass

    def do_POST(self):
        Handler.asked = self.rfile.read(int(self.headers["Content-Length"])).decode()
        Handler.times += 1
        refused = Handler.refuses & parts(json.loads(Handler.asked))
        self.send_response(Handler.refusal[0] if refused else Handler.status)
        self.end_headers()
        try:
            self.wfile.write((Handler.refusal[1] if refused else Handler.raw).encode())
        except OSError:
            pass


def parts(body):
    """What a server may not take."""
    roles = [m["role"] for m in body["messages"]]
    return {name for name, there in (("switches", "reasoning_budget_tokens" in body), ("schema", "response_format" in body), ("system", roles[0] == "system"), ("last", roles[-1] == "assistant")) if there}


REFUSED = ["the request exceeds the available context size", "Compute error", '{"error": "Too Large"}', "", "x" * 3000, "é" * 2500, "prompt is too long", "Prompt tokens (9) exceed it", "Input should be 'low'",
           '{"error": {"message": "request (9000 tokens) exceeds the available context size", "n_ctx": 2048}}', "context size limited by 123456 and 4096", "inputs must have less than 3000 tokens",
           "Requested tokens (5000) exceed context window of 2048", "System role not supported", "failed to load model vocabulary required for format", "controls", "jinja", "Model Length: 4096"]


def client_case():
    think, so_far = R.choice([0, 0, 0, 100, 1500]), R.choice(["", "", "", prose(R.randrange(200)), looped(300)])
    settings = {"model": R.choice(["m", "qwen3:1.7b", "日本"]), "think": think, "extra": R.choice([{}, {}, {"top_k": 3, "stream": True, "seed": 7, "cache_prompt": True}])}
    client = llm.Client(url, settings["model"], "key", think_chars=think, extra=settings["extra"])
    settings["window"] = client.window = R.choice([0, 0, 1024, 8192])
    Handler.refuses = set(R.sample(["switches", "schema", "system", "last"], R.choice([0, 0, 0, 1, 2, 4])))
    settings["refuses"] = sorted(Handler.refuses)
    turns = []
    for _ in range(R.choice([1, 1, 2, 4])):
        Handler.status, Handler.raw, Handler.times = 200, stream(), 0
        Handler.refusal = R.choice([(400, "no"), (422, "extra_forbidden"), (500, "failed to parse grammar"), (400, "é" * 2500)])
        if R.random() < 0.15:
            Handler.status, Handler.raw = R.choice([400, 413, 422, 429, 500, 503, 401, 403, 404]), R.choice(REFUSED)
        stops = {R.choice(["\n" + prose(R.randrange(3, 9)), "\n", "e", "def ", "日本", "```"]): (R.choice(["echo", "copying"]), R.choice([0, 0, 40, 400])) for _ in range(R.choice([0, 0, 1, 3]))}
        messages = [{"role": "system", "content": prose(30)}, {"role": "user", "content": R.choice(["日本 🙂 \x7f\x00\u2028", prose(200)])}]
        messages = messages[R.choice([0, 0, 0, 1]):] + [{"role": "assistant", "content": prose(20)}] * R.choice([0, 0, 1])
        if R.random() < 0.05:
            Handler.status, Handler.raw, stops, so_far = 200, halves(), {}, ""
        schema = R.choice([None, None, actions.schema(["run", "read_file"], 80, True)])
        args = dict(max_tokens=R.choice([80, 2048]), temperature=R.choice([0.2, 1.2, 0.30000000000000004, 1.0, 0.1 * 7]), seed=R.randrange(2 ** 31))
        kept, turn = [], dict(messages=[[m["role"], m["content"]] for m in messages], schema=schema, stops=[[k, *v] for k, v in stops.items()], so_far=so_far, status=Handler.status, raw=Handler.raw, refusal=Handler.refusal, **args)
        try:
            got = client.chat(messages, schema, stops=stops, so_far=so_far, keep=lambda text, now=False: kept.append((text, now)), **args)
            turn.update(text=got.text, thinking=got.thinking, finish=got.finish, cut=got.cut, usage={k: v for k, v in got.usage.items() if type(v) is int}, error="", began=got.first_token_s > 0)
        except llm.ContextOverflow as error:
            turn.update(error=f"overflow {error.window} {error}")
        except llm.ServerDown as error:
            turn.update(error="down " + (str(error) if not str(error).startswith("not a chat") else ""))
        turn.update(asked=Handler.asked, times=Handler.times, without=sorted(client.without), patience=client.patience, kept=len(kept), last=joined(kept[-1][0]) if kept else "", now=bool(kept) and kept[-1][1])
        turns.append(turn)
    return {"kind": "chat", **settings, "turns": turns}


def kept_case():
    """What a few workers, one after the other, do with the same replies.json."""
    clock, keys, steps = 100.0, [f"k{n}" for n in range(R.choice([2, 4, 12]))], []
    kept.time.monotonic = lambda: clock
    texts = ["", " \n", "a", "ab\n", "日本語", "x" * 40, "x" * 41, "🙂 é\ud800"]
    with tempfile.TemporaryDirectory() as folder:
        path = Path(folder, "replies.json")
        if R.random() < 0.2:
            path.write_text(R.choice(["", "[]", "{", '{"grown": 3}', '{"replies": []}', '{"grown": 5, "replies": {"k0": {"half": "ab", "stuck": 2}}}']))
        before = path.read_text() if path.exists() else None
        now = Kept(path)
        for _ in range(R.randrange(1, 40)):
            what, key, text = R.choice(["new", "whole", "half", "half", "grow", "grow", "grow", "longer", "complete", "complete", "over", "wait"]), R.choice(keys), clean(R.choice(texts))
            step = {"do": what, "key": key, "text": text, "now": R.random() < 0.6, "cut": R.choice(["", "", "stall"]), "before": before}
            if what == "new":
                now = Kept(path)
            elif what == "whole":
                row = now.whole(key)
                step["got"] = row and [row["whole"], row["finish"]]
            elif what == "half":
                step["got"] = now.half(key)
            elif what == "grow":
                now.grow(key, text, step["now"])
            elif what == "longer":
                step["got"] = now.longer(key, text)
            elif what == "complete":
                now.complete(key, llm.Reply(text=text, finish="stop", cut=step["cut"]))
            elif what == "over":
                now.turn_over()
            else:
                clock += 1.5
            step["file"] = path.read_text() if path.exists() else None
            steps.append(step)
    return {"kind": "kept", "steps": steps}


def joined(text):
    if text[-1:] == SMILE[0]:
        text = text[:-1]                              # Go gives it when the other half is there
    return text.encode("utf-16", "surrogatepass").decode("utf-16", "replace")


def clean(text):
    return text.replace("\ud800", "\ufffd")


server = HTTPServer(("127.0.0.1", 0), Handler)
threading.Thread(target=server.serve_forever, daemon=True).start()
url = f"http://127.0.0.1:{server.server_address[1]}/v1"
for n in range(COUNT):
    if n % 3 == 0:
        case = client_case()
        if "\ud800" <= max(json.dumps(case, ensure_ascii=False)) <= "\udfff":
            continue
        print(json.dumps(case))
    if n % 6 == 0:
        first = kept.time.monotonic
        print(json.dumps(kept_case()))
        kept.time.monotonic = first
    text = R.choice([looped, looped, prose])(R.randrange(1, 9000))
    print(json.dumps({"kind": "repetition", "text": text, "unit": llm.repetition(text)}))
    messages = [{"role": R.choice(["user", "assistant"]), "content": R.choice([prose(40), "日本 🙂\x7f\x00\t\"\\/\u2028\ufffd"])} for _ in range(R.randrange(4))]
    print(json.dumps({"kind": "key", "messages": [[m["role"], m["content"]] for m in messages], "key": Kept.key(messages)}))
