"""What a reader without any history found in the design (docs/DESIGN-REVIEW.md): places where the report or the verdict said less than was known."""
from harness import WRITE, Case, aside_from, kind, proves, wants_file

ALL = "import sys\nprint(sum(int(l) for l in open(sys.argv[1])))\n"
FIRST = "import sys\nn = [int(l) for l in open(sys.argv[1])]\nprint(n[0] + sum(n[1:]))\n"          # breaks off on an empty file
SUM = "Write add.py: `python3 add.py FILE` prints the sum of the numbers in FILE.{} n.out is what is printed for `python3 add.py n.txt`."
RULES = SUM.format("\n\n- Each line is a number.\n- The sum is a whole number.\n- It is on a line of its own.\n\n")


class DesignReview(Case):
    def writes(self, name, content, check="none"):
        def script(n, body):
            if kind(body) == "plan":
                return {"steps": [{"asked": "the program", "file": name, "do": "Write the program", "contains": ["print"]}]}
            return {**WRITE, "path": name, "content": content} if kind(body) == "action" or wants_file(body) else {"command": check, "file": "none"}
        return script

    def add(self, program, more="", *options, task=None):
        self.put("n.txt", "4\n9\n2\n")
        self.put("n.out", "15\n")
        return self.run_task(self.writes("add.py", program), "--rework", "0", "--effort", "1", "--hours", "0.1", *options, task=task or SUM.format(more), check="")

    @proves("P705")
    def test_a_key_of_the_terminal_reaches_a_command_only_when_the_task_names_it(self):
        keys = {"GITHUB_TOKEN": "tok-1", "AWS_SECRET_ACCESS_KEY": "sec-2", "MY_PASSWORD": "pw-3", "KEYBOARD_LAYOUT": "fine-4", "WEATHER_API_KEY": "wea-5", "PGPASSWORD": "pw-6", "NPM_CONFIG__AUTHTOKEN": "tok-7"}
        show = "import os\nprint(sorted(os.environ.items()), file=open('seen.txt', 'w'))\n"
        self.env.update(keys)
        code = self.run_task(self.writes("show.py", show), "--rework", "0", "--effort", "1", "--hours", "0.1",
                             task="Write show.py, which uses the variable WEATHER_API_KEY.", check="python3 show.py && test -s seen.txt")
        self.assertEqual(code, 0, self.out)
        seen = self.text("seen.txt")
        for hidden in ("tok-1", "sec-2", "pw-3", "pw-6", "tok-7"):
            self.assertNotIn(hidden, seen)
        self.assertIn("fine-4", seen)
        self.assertIn("wea-5", seen)

    @proves("P705")
    def test_a_key_is_known_by_the_end_of_its_name_also_without_a_line_before_it(self):
        keys = {"PGPASSWORD": "pw-1", "GITHUBTOKEN": "tok-2", "DBPASSWD": "pw-3", "KEYPASSPHRASE": "pw-4", "AWSCREDENTIALS": "sec-5", "COMPAT": "fine-6"}
        self.env.update(keys)
        self.assertEqual(self.run_task(lambda n, body: WRITE, check="env > seen.txt; grep -q ok out.txt"), 0, self.out)
        seen = self.text("seen.txt")
        self.assertEqual([name for name, value in keys.items() if value in seen], ["COMPAT"])

    @proves("P705")
    def test_the_other_names_that_programs_give_to_a_password_are_known(self):
        keys = {"MYSQL_PWD": "pw-1", "DB_PASS": "pw-2", "SSHPASS": "pw-3", "OPENAI_API_KEY_2": "key-4", "SECRET_KEY_BASE": "sec-5", "GITHUB_TOKEN1": "tok-6",
                "INIT_PWD_FILE": "fine-7", "PASSES": "fine-8", "GIT_CONFIG_COUNT": "1", "GIT_CONFIG_KEY_0": "untildone.test", "GIT_CONFIG_VALUE_0": "fine-9"}
        self.env.update(keys)
        self.assertEqual(self.run_task(lambda n, body: WRITE, check='env > seen.txt; test "$PWD" && grep -q ok out.txt'), 0, self.out)
        seen = self.text("seen.txt")
        self.assertEqual([name for name in keys if name + "=" in seen], ["INIT_PWD_FILE", "PASSES", "GIT_CONFIG_COUNT", "GIT_CONFIG_KEY_0", "GIT_CONFIG_VALUE_0"])

    @proves("P706")
    def test_the_report_says_that_the_rules_were_not_tried_and_why(self):
        self.assertEqual(self.add(ALL, "", "--ctx", "8192", task=RULES), 4, self.out)
        self.assertIn("The rules of the task were NOT tried: that needs a context window of 16384, and the model had 8192", self.out)
        self.tearDown()
        self.setUp()
        self.put("tables.py", "".join(f"# remark number {n * n} is about {n}\n" for n in range(900)))
        self.assertEqual(self.add(ALL, "", "--ctx", "16384", task=RULES), 4, self.out)
        self.assertIn("The rules of the task were NOT tried: the programs are too long", self.out)

    @proves("P707")
    @aside_from("to-the-end")
    def test_an_empty_file_counts_when_the_task_speaks_of_one(self):
        said = " For an empty file it prints 0."
        bare = ALL.replace("import sys\n", "import sys\nnext(open(sys.argv[1]))\n")       # it dies with `StopIteration`, a crash without a message
        self.assertNotEqual(bare, ALL)
        for more, program, code in ((said, FIRST, 4), (said, bare, 4), (said, ALL, 0), ("", FIRST, 0)):
            with self.subTest(more=more, code=code):
                self.tearDown()
                self.setUp()
                self.assertEqual(self.add(program, more), code, self.out)
                self.assertEqual("breaks off when n.txt is empty" in self.out.split("\n")[0], code == 4, self.out)

    @proves("P708")
    def test_an_example_is_an_example_in_other_languages(self):
        for task, code in (("conv.py を書いてください。Markdown を HTML に変換します。page.md と page.html は例です。", 4),
                           ("Écris conv.py, qui change Markdown en HTML. page.md et page.html sont un exemple.", 4),
                           ("Write conv.py, which turns Markdown into HTML. page.md and page.html are an example.", 4)):
            with self.subTest(task=task):
                self.tearDown()
                self.setUp()
                self.put("page.md", "# a\n")
                self.put("page.html", "<h1>a</h1>\n")
                script = self.writes("conv.py", "print('wrong')\n", "python3 conv.py page.md | grep -q wrong")
                self.assertEqual(self.run_task(script, "--rework", "0", "--effort", "1", "--hours", "0.1", task=task, check=""), code, self.out)
                self.assertRegex(self.out.split("\n")[0], "compares the result with your example page")
