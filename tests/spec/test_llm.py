"""The client for the model server, against servers that know less than llama.cpp or answer otherwise (the night of 2027-01-03)."""
import json
import urllib.error
import urllib.request

from harness import Case, WRITE, head, proves, step_of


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
