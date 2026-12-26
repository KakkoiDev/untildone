"""One streamed request to an OpenAI-compatible server, with every way it can hang or ramble bounded.

Works with llama-server, Ollama (/v1) and LM Studio. A turn always returns within a known time: no first token, a
stalled stream, a turn that runs too long, endless thinking and repeated text all cut the connection (which also makes
the server stop generating) and come back as `cut="..."` instead of blocking the agent.
"""
import http.client
import json
import queue
import re
import socket
import threading
import time
from dataclasses import dataclass, field
from urllib.parse import urlsplit


class ServerDown(Exception):
    """Nothing usable came back: connection refused/dropped, HTTP 5xx, model not loaded."""


class ContextOverflow(Exception):
    """The server refused the prompt because it does not fit."""


@dataclass
class Reply:
    text: str = ""
    thinking: str = ""
    finish: str = ""
    cut: str = ""            # why the harness stopped the turn: first-token, stall, turn-time, thinking, repetition
    usage: dict = field(default_factory=dict)
    seconds: float = 0.0
    first_token_s: float = 0.0


def repetition(text, window=1600):
    """The repeated unit if the end of `text` is the same thing over and over, else ''.

    Needs both a long repeated span (240+ characters) and 5+ copies, so ordinary code (rules, tables, imports) passes.
    """
    tail = text[-window:]
    n = len(tail)
    for period in range(1, n // 5 + 1):
        if tail[-1] != tail[-1 - period]:
            continue
        run = period
        while run < n and tail[-1 - run] == tail[-1 - run + period]:
            run += 1
        if run >= 240 and run >= 5 * period:
            return tail[-period:]
    # the same few sentences with a counter in front ("201. the cat sat", "202. the dog ran") never repeat exactly
    lines = [re.sub(r"\d+", "#", line).strip() for line in text[-4 * window:].splitlines()[:-1] if line.strip()][-40:]
    if len(lines) == 40 and len(set(lines)) <= 3 and all(sum(map(str.isalpha, line)) >= 8 for line in lines):
        return lines[-1]
    return ""


class Client:
    def __init__(self, base_url, model, api_key="", first_token_s=180, idle_s=45, turn_s=300, think_chars=0,
                 beat=lambda due, note="": None, extra=None):
        self.url = urlsplit(base_url.rstrip("/"))
        self.model, self.api_key = model, api_key
        self.first_token_s, self.idle_s, self.turn_s = first_token_s, idle_s, turn_s
        self.think_chars, self.beat, self.extra = think_chars, beat, extra or {}
        self.patience = max(think_chars, 400)      # grows for a model that thinks although it was told not to

    def _connect(self, timeout):
        cls = http.client.HTTPSConnection if self.url.scheme == "https" else http.client.HTTPConnection
        return cls(self.url.hostname, self.url.port, timeout=timeout)

    def _headers(self):
        headers = {"Content-Type": "application/json"}
        if self.api_key:
            headers["Authorization"] = "Bearer " + self.api_key
        return headers

    def get(self, path, timeout=5):
        conn = self._connect(timeout)
        try:
            conn.request("GET", path, headers=self._headers())
            res = conn.getresponse()
            body = res.read()
            return res.status, body
        finally:
            conn.close()

    def healthy(self):
        try:
            return self.get(self.url.path + "/models")[0] == 200
        except (OSError, http.client.HTTPException):
            return False

    def context_size(self):
        """The window the server really gives the model: llama-server /props, else Ollama /api/ps. None if unknown.

        Ollama silently drops the start of a prompt that is too long, so guessing high would lose the task itself.
        """
        try:
            status, body = self.get("/props")
            if status == 200:
                return int(json.loads(body)["default_generation_settings"]["n_ctx"])
        except (OSError, http.client.HTTPException, ValueError, KeyError, TypeError):
            pass
        try:
            conn = self._connect(self.first_token_s)
            try:                                          # an empty request loads the model without generating
                conn.request("POST", "/api/generate", json.dumps({"model": self.model}), self._headers())
                conn.getresponse().read()
            finally:
                conn.close()
            status, body = self.get("/api/ps")
            for row in json.loads(body).get("models", []) if status == 200 else []:
                if self.model in (row.get("name"), row.get("model")) and row.get("context_length"):
                    return int(row["context_length"])
        except (OSError, http.client.HTTPException, ValueError, KeyError, TypeError, AttributeError):
            pass
        return None

    def models(self):
        try:
            return [row["id"] for row in json.loads(self.get(self.url.path + "/models")[1])["data"]]
        except (OSError, http.client.HTTPException, ValueError, KeyError, TypeError):
            return []

    def refuses(self, model):
        """A name that is not in the list can still work (llama-server takes any), so ask."""
        conn = self._connect(self.first_token_s)
        try:
            conn.request("POST", self.url.path + "/chat/completions",
                         json.dumps({"model": model, "max_tokens": 1, "messages": [{"role": "user", "content": "hi"}]}), self._headers())
            return conn.getresponse().status == 404
        except (OSError, http.client.HTTPException):
            return False
        finally:
            conn.close()

    def first_model(self):
        try:
            return json.loads(self.get(self.url.path + "/models")[1])["data"][0]["id"]
        except (OSError, http.client.HTTPException, ValueError, KeyError, IndexError, TypeError):
            return None

    def chat(self, messages, schema=None, max_tokens=1500, temperature=0.2, seed=0, stops=(), so_far="", keep=lambda text, now=False: None):
        """`stops`: {text: (cut, room)} ends the reply once it has gone on for `room` characters after the start of that text.
        `so_far`: the beginning of the reply, when the messages already end with it. `keep` gets the text while it arrives."""
        max_tokens += self.patience // 3 if self.patience > 400 else 0          # thinking must not use up the answer
        body = {"model": self.model, "messages": messages, "stream": True, "max_tokens": max_tokens,
                "temperature": temperature, "seed": seed, "stream_options": {"include_usage": True}}
        # llama-server ends the thought itself at this many tokens, and the model goes on to its answer. A cut only ends the turn.
        body["reasoning_budget_tokens"] = self.think_chars // 5
        if not self.think_chars:        # each server reads the one it knows and ignores the other
            body["chat_template_kwargs"] = {"enable_thinking": False}
            body["reasoning_effort"] = "none"
        if schema:
            body["response_format"] = {"type": "json_schema",
                                       "json_schema": {"name": "action", "strict": True, "schema": schema}}
        body.update(self.extra)
        rows, conn = queue.Queue(), self._connect(self.first_token_s + self.turn_s)
        started = time.monotonic()

        def read():
            try:
                conn.request("POST", self.url.path + "/chat/completions", json.dumps(body), self._headers())
                res = conn.getresponse()
                if res.status != 200:
                    rows.put(("http", res.status, res.read().decode("utf-8", "replace")[:2000]))
                    return
                for raw in res:
                    line = raw.strip()
                    if line.startswith(b"data:"):
                        rows.put(("data", line[5:].strip()))
                rows.put(("end",))
            except Exception as error:          # any failure in this thread must reach the waiting side
                rows.put(("error", repr(error)))

        threading.Thread(target=read, daemon=True).start()
        reply, last, seen, checked, done = Reply(text=so_far), started, False, 0, False
        try:
            while True:
                now = time.monotonic()
                limit = last + (self.idle_s if seen else self.first_token_s)
                limit = min(limit, started + self.first_token_s + self.turn_s) if seen else limit
                self.beat(max(1.0, limit - now) + 5, "model")
                try:
                    row = rows.get(timeout=max(0.01, min(limit - now, 5)))
                except queue.Empty:
                    if time.monotonic() >= limit:
                        reply.cut = "stall" if seen else "first-token"
                        break
                    continue
                if row[0] == "http":
                    if row[1] in (400, 413) and re.search(r"context|too (long|large)|exceed", row[2], re.I):
                        raise ContextOverflow(row[2])
                    raise ServerDown(f"HTTP {row[1]}: {row[2][:300]}")
                if row[0] == "error":
                    raise ServerDown(row[1])
                if row[0] == "end":
                    if not done and not reply.finish:
                        raise ServerDown("the stream ended early")
                    break
                if row[1] == b"[DONE]":
                    done = True
                    continue
                try:
                    chunk = json.loads(row[1])
                except ValueError:
                    continue
                if not isinstance(chunk, dict) or not all(isinstance(c, dict) and isinstance(c.get("delta") or {}, dict) for c in chunk.get("choices") or []):
                    raise ServerDown(f"not a chat reply: {str(chunk)[:200]}")
                if chunk.get("error"):
                    raise ServerDown(str(chunk["error"])[:300])
                reply.usage = chunk.get("usage") or reply.usage
                for choice in chunk.get("choices") or []:
                    delta = choice.get("delta") or {}
                    text, thinking = delta.get("content") or "", delta.get("reasoning_content") or delta.get("reasoning") or ""
                    if not isinstance(text, str) or not isinstance(thinking, str):
                        raise ServerDown(f"not a chat reply: {str(delta)[:200]}")
                    if (text or thinking) and not seen:
                        seen, reply.first_token_s = True, time.monotonic() - started
                    if text or thinking:
                        last = time.monotonic()
                    reply.text += text
                    reply.thinking += thinking
                    reply.finish = choice.get("finish_reason") or reply.finish
                if reply.text.lstrip().startswith("<think>"):         # a server that does not separate the two
                    inside, end, after = reply.text.partition("</think>")
                    if end:
                        reply.thinking, reply.text = inside, after
                inside = len(reply.thinking) or len(reply.text) * reply.text.lstrip().startswith("<think>")
                size = len(reply.text) + len(reply.thinking)
                over = [name for stop, (name, room) in dict(stops).items() if stop in reply.text and len(reply.text) - reply.text.index(stop) > room + len(stop)]
                if over:
                    reply.cut = over[0]
                    break
                keep(reply.text)
                if size - checked >= 120:
                    checked = size
                    if repetition(reply.text or reply.thinking):
                        reply.cut = "repetition"
                        break
                if inside > self.patience and (not reply.text.strip() or not reply.thinking):
                    reply.cut = "thinking"
                    self.patience = min(16000, self.patience * 2)     # endless thinking stays cut; long thinking gets to its answer
                    break
                if seen and time.monotonic() - started > reply.first_token_s + self.turn_s:
                    reply.cut = "turn-time"
                    break
        except ServerDown:
            keep(reply.text, True)
            raise
        finally:
            try:
                if conn.sock:
                    conn.sock.shutdown(socket.SHUT_RDWR)
            except OSError:
                pass
            conn.close()
        reply.seconds = time.monotonic() - started
        return reply
