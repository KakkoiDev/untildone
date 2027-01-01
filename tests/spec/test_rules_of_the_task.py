"""The look at the rules of the task after the example is right (P201): what a person takes for granted of it."""
from harness import WRITE, Case, kind, proves, wants_file

RULE = "It may still break this rule of the task:\n"
TASK = "`python3 show.py WORDS` shows words. example.out is what is printed for `bash example.sh`.\n\n- It prints each word once.\n- The words are sorted.\n- Each word is on a line of its own."
PLAIN = "import sys\nprint(*sorted(sys.argv[1:]), sep='\\n')\n"             # right for the example, and breaks the first rule
ONCE = "import sys\nprint(*sorted(set(sys.argv[1:])), sep='\\n')\n"
BROKEN = "print('words')\n"
UNREADABLE = {"case": "a file", "files": [], "commands": [["cat", "gone.txt"]], "must_print": ["c"]}
TWICE = {"case": "a word twice", "files": [], "commands": [["python3", "show.py", "c", "c"]], "must_print": ["c"]}
OPTIONS = ("--ctx", "16384", "--rework", "0", "--hours", "0.1")


class Rules(Case):
    def writer(self, case, first=PLAIN, repair=ONCE, before=lambda: None):
        """case(rule): the case of the model for a rule. It writes `first`, and `repair` when it is asked to repair what a case found."""
        self.put("example.sh", "python3 show.py a b\n")
        self.put("example.out", "a\nb\n")

        def script(n, body):
            text = body["messages"][-1]["content"]
            if RULE in text:
                before()
                return case(text.split(RULE)[1].split("\n")[0])
            if "What must command" in text:
                return {"because": "each word once", "prints": ["c"]}
            if "What does each command print" in text:
                return {"1": {"command": "x", "because": "it is so", "prints": ["c"]}}
            if kind(body) == "plan":
                return {"steps": [{"asked": "shows words", "file": "show.py", "do": "Show the words", "contains": ["print"]}]}
            if kind(body) == "action" or wants_file(body):
                return {**WRITE, "path": "show.py", "content": repair if "do not hold yet" in str(body["messages"]) else first}
            return {"command": "none", "file": "none"}
        return script

    def asked(self):
        return sum(RULE in r["messages"][-1]["content"] for r in self.requests)

    def left(self):
        return sorted(p.name for p in self.root.iterdir() if p.name != ".untildone")

    @proves("P655", "P330")
    def test_what_was_not_tried_is_still_said_after_a_repair_and_in_a_second_run(self):
        """The last look was taken again and forgot the rules: SUCCESS, and nothing said that two of three had never been tried."""
        script = self.writer(lambda rule: TWICE if "once" in rule else UNREADABLE)
        self.assertEqual(self.run_task(script, *OPTIONS, task=TASK, check=""), 0, self.out)
        self.assertEqual(self.text("show.py"), ONCE, self.out)
        said = "NOT TRIED: no case could be run for 2 of the 3 rules"
        self.assertEqual(self.out.count(said), 1, self.out)
        asked = self.asked()
        for _ in range(2):
            self.assertEqual(self.cli("run", *self.options(*OPTIONS))[0], 0, self.out)
            self.assertEqual((self.out.count(said), self.out.count("rules in the task, each with a case"), self.asked()), (1, 1, asked), self.out)
        self.cli("rework", "print nothing for no words", "--check", "python3 show.py c | grep -q c", *self.options(*OPTIONS))
        self.assertIn("WHAT WAS TESTED", self.out)
        self.assertNotIn("rules in the task", self.out)                       # they were tried on the program from before these words
