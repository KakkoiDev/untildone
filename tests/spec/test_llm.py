"""The client for the model server, against servers that know less than llama.cpp or answer otherwise (the night of 2027-01-03)."""
import json
import time
import urllib.error
import urllib.request

from harness import Case, WRITE, head, kind, proves, step_of


def thoughts(body):
    return [m for m in body["messages"] if "reasoning_content" in m]


class OtherServers(Case):
    @proves("P1220")
    def test_a_server_that_refuses_a_thought_in_a_message_keeps_the_rest_of_the_request(self):
        """The thoughts went with the switches: such a server got no limit of a thought, no seed and no count of the tokens for the rest of the run."""
        self.asks_first()
        self.assertEqual(self.run_task(lambda n, body: ("http", 400, "Extra inputs are not permitted: messages.2.reasoning_content") if thoughts(body) else WRITE,
                                       "--think", "on", "--ctx", "32768"), 0, self.out)
        self.assertEqual(len([b for b in self.requests if thoughts(b)]), 1)                                  # found out once
        self.assertIn("response_format", self.requests[1])
        for body in self.requests[1:]:
            self.assertLessEqual({"seed", "stream_options", "reasoning_budget_tokens"}, set(body))
            self.assertEqual(body["messages"][0]["role"], "system")
        self.assertEqual(self.journal("server_error"), [])


class TheTestTools(Case):
    """What the other tests rely on, with a model that thinks and is shown turns of other work before its own (P1152)."""

    def test_the_step_and_the_head_are_those_of_the_work_and_not_of_the_shown_turns(self):
        """They were read from the second message, which is then the first shown turn: always step 1, of a task about mountains."""
        self.steps("make out.txt say ok | grep -q ok out.txt\nmake b.txt say ok | grep -q ok b.txt")
        seen = []

        def script(n, body):
            seen.append((step_of(body), "peaks.py" in head(body), any("peaks.py" in m["content"] for m in body["messages"])))
            return {**WRITE, "path": "out.txt" if step_of(body) == 1 else "b.txt"}
        self.assertEqual(self.run_task(script, "--think", "on", "--ctx", "32768", task="TASK.md"), 0, self.out)
        self.assertEqual({step for step, _, _ in seen}, {1, 2})
        self.assertFalse(any(theirs for _, theirs, _ in seen), seen)
        self.assertTrue(any(shown for _, _, shown in seen), seen)                                            # or the test says nothing

    def test_the_fake_server_counts_a_thought_as_part_of_the_prompt(self):
        model = self.model(lambda n, body: "ok", n_ctx=100)

        def status(**more):
            body = {"model": "bad", "max_tokens": 50, "messages": [{"role": "user", "content": "x" * 200}, {"role": "assistant", "content": "{}", **more}]}
            try:
                return urllib.request.urlopen(urllib.request.Request(model.url + "/chat/completions", json.dumps(body).encode()), timeout=10).status
            except urllib.error.HTTPError as refused:
                with refused:
                    return refused.code, json.load(refused)["error"]["message"]
        self.assertEqual(status(), 200)
        self.assertEqual(status(reasoning_content="y" * 300), (400, "request (125 tokens) exceeds the available context size"))


class ThoughtPull(Case):
    @staticmethod
    def leaks(n, body):
        """The choice, with the token in it as it leaks, and then the file."""
        return {"thought": "It says ok.</think> Write it.", "tool": "write_file", "path": "out.txt"} if kind(body) == "action" else "ok\n```"

    def think(self, off=""):
        """Every choice is asked with a thought (when one is asked for is P1240), and the first one is a choice."""
        self.again()
        self.env["UNTILDONE_WITHOUT"] = ",".join(filter(None, ("thinks-when-stuck", "straight-to-file", off)))

    @proves("P1241")
    def test_the_end_of_a_thought_is_pulled_at_a_server_that_names_its_token(self):
        for off in ("", "thought-pull"):
            with self.subTest(off=off):
                self.think(off)
                self.assertEqual(self.run_task(self.leaks, "--think", "on", server={"tokenize": {"tokens": [248069]}}), 0, self.out)
                pulled = [body for body in self.requests if "logit_bias" in body]
                if off:
                    self.assertEqual((pulled, self.models[-1].paths.count("/tokenize")), ([], 0))
                    continue
                self.assertTrue(pulled)
                self.assertEqual(self.models[-1].paths.count("/tokenize"), 1)
                for body in self.requests:      # only while it thinks, and for an answer in a form: in free text the token would be written into the file
                    thinks = body["reasoning_budget_tokens"] > 0 and "response_format" in body
                    self.assertEqual(body.get("logit_bias"), [[248069, 8.0]] if thinks else None, body)
                self.assertTrue(any(kind(body) == "text" for body in self.requests))
                replies = [json.loads(line)["reply"] for line in (self.root / ".untildone/transcript.jsonl").read_text("utf-8").splitlines()]
                self.assertTrue(any("It says ok. Write it." in reply for reply in replies), replies)          # the token that leaked is no part of the answer
                self.assertFalse(any("</think>" in reply for reply in replies), replies)

    @proves("P1241")
    def test_a_server_without_that_question_or_without_the_token_gets_no_pull(self):
        """Ollama and LM Studio answer 404; a model without the token gives several for the word; and one that never answers holds up one request for the 5 s of a small question."""
        for name, tokenize, least in (("no such question", None, 0), ("a page", "<html>It works!</html>", 0), ("several tokens", {"tokens": [60, 47, 1]}, 0),
                                      ("no token", {"tokens": []}, 0), ("not ready for ever", 503, 0), ("silence", "hang", 4)):
            with self.subTest(name):
                self.think()
                started = time.monotonic()
                self.assertEqual(self.run_task(self.leaks, "--think", "on", "--hours", "0.1", server={"tokenize": tokenize}), 0, self.out)
                took = time.monotonic() - started
                self.assertTrue(least <= took < least + 12, took)
                self.assertEqual([body for body in self.requests if "logit_bias" in body], [])
                self.assertTrue(any(body["reasoning_budget_tokens"] == 1000 for body in self.requests))      # it was asked to think
                self.assertLessEqual(self.models[-1].paths.count("/tokenize"), 3 if name == "not ready for ever" else 1)
                self.assertEqual(self.journal("server_error"), [])
                self.assertEqual(self.text("out.txt"), "ok\n")
