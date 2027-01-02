"""The client for the model server, against servers that know less than llama.cpp or answer otherwise (the night of 2027-01-03)."""
from harness import Case, WRITE, proves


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
