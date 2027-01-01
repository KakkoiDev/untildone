"""Programs in other languages than Python are judged as one in Python is: the typed answer, a test run without a test, the tests of the person."""
import os
import shutil
import unittest

from harness import WRITE, Case, aside_from, kind, proves, step_of, wants_file

GO = 'package main\n\nimport (\n\t"fmt"\n\t"os"\n\t"strconv"\n\t"strings"\n)\n\nfunc main() {\n\tb, _ := os.ReadFile(os.Args[1])\n\ts := 0\n\tfor _, w := range strings.Fields(string(b)) {\n' \
     '\t\tn, _ := strconv.Atoi(w)\n\t\ts += n\n\t}\n\tfmt.Println(s)\n}\n'
JS = "import fs from 'node:fs';\nconst n = fs.readFileSync(process.argv[2], 'utf8').trim().split('\\n').map(Number);\nconsole.log(n.reduce((a, b) => a + b, 0));\n"
PROGRAMS = {  # file: how it is started, the right text, a part of it and what stands there in a wrong one, the typed answer, the tool
    "sum.go": ("go run sum.go", GO, ("s += n", "s = n"), 'package main\n\nimport "fmt"\n\nfunc main() {\n\tfmt.Println(7)\n}\n', "go"),
    "sum.mjs": ("node sum.mjs", JS, ("a + b", "a * b"), "console.log(7);\n// the sum\n", "node"),
    "sum.sh": ("sh sum.sh", 's=0\nwhile read -r n; do s=$((s + n)); done < "$1"\necho $s\n', ("s + n", "n"), "echo 7\n# the sum\n", "sh"),
}
MODULE = {"go.mod": "module x\n\ngo 1.21\n"}
ADD = {  # the tool: the program, its text, the test, its text, other files, the check
    "go": ("add.go", "package main\n\nfunc Add(a, b int) int {\n\treturn a + b\n}\n\nfunc main() {}\n", "add_test.go",
           'package main\n\nimport "testing"\n\nfunc TestAdd(t *testing.T) {\n\tif Add(2, 3) != 5 {\n\t\tt.Fatal("no")\n\t}\n}\n', MODULE, "go test ./..."),
    "node": ("add.js", "exports.add = (a, b) => a + b;\n", "add.test.js",
             "const {add} = require('./add.js');\nrequire('node:test')('adds', () => require('node:assert').equal(add(2, 3), 5));\n", {}, "node --test add.test.js"),
}


@unittest.skipUnless(shutil.which("go") and shutil.which("node"), "needs Go and Node")
class OtherLanguages(Case):
    def setUp(self):
        super().setUp()
        for name, folder in (("GOCACHE", ".cache/go-build"), ("GOPATH", "go")):      # the home of a test is empty
            self.env[name] = os.environ.get(name) or os.path.join(os.path.expanduser("~"), folder)

    def verdict(self, files, file, program, task, check="", proposes="none", without=""):
        self.tearDown()
        self.setUp()
        self.env["UNTILDONE_WITHOUT"] = without
        for name, text in files.items():
            self.put(name, text)

        def script(n, body):
            if kind(body) == "plan":
                return {"steps": [{"asked": "the program", "file": file, "do": "Do it", "contains": ["="]}]}
            return {**WRITE, "path": file, "content": program} if kind(body) == "action" or wants_file(body) else {"command": proposes, "check": proposes}
        return self.run_task(script, "--rework", "0", "--effort", "1", "--hours", "0.1", task=f"Write {file}. {task}", check=check)

    @proves("P1006")
    @aside_from("to-the-end")
    def test_a_typed_answer_is_seen_and_what_the_task_shows_is_compared(self):
        for file, (start, right, change, typed, tool) in PROGRAMS.items():
            shown = f"It prints the sum of the numbers in a file. in.out is what is printed for `{start} in.txt`."
            for task, check in ((shown, ""), ("It prints the sum of the numbers in a file.", f"{start} in.txt | diff - in.out")):
                for program, code in ((right, 0), (right.replace(*change), 5), (typed, 4)):
                    with self.subTest(file=file, check=check, program=program):
                        self.assertEqual(self.verdict({"in.txt": "3\n4\n", "in.out": "7\n"}, file, program, task, check), code, self.out)
        file, (start, right, _, typed, _) = "sum.go", PROGRAMS["sum.go"]                # the switch gives the old verdicts back
        self.assertEqual(self.verdict({"in.txt": "3\n4\n", "in.out": "7\n"}, file, typed, "It prints a sum.", f"{start} in.txt | diff - in.out", without="other-starts"), 0, self.out)
        self.assertEqual(self.verdict({"in.txt": "3\n4\n", "in.out": "7\n"}, file, right, f"It prints a sum. in.out is what is printed for `{start} in.txt`.", without="other-starts"), 4, self.out)

    @proves("P1006")
    @aside_from("to-the-end")
    def test_an_argument_is_another_one_too(self):
        right = 'package main\n\nimport (\n\t"fmt"\n\t"os"\n\t"strconv"\n)\n\nfunc main() {\n\tn, _ := strconv.Atoi(os.Args[1])\n\tfmt.Println(n * n)\n}\n'
        for program, code in ((right, 0), ('package main\n\nimport "fmt"\n\nfunc main() {\n\tfmt.Println(49)\n}\n', 4)):
            with self.subTest(program=program):
                self.assertEqual(self.verdict({**MODULE, "seven.out": "49\n"}, "main.go", program, "`go run . N` prints the square of N.", "go run . 7 | diff - seven.out"), code, self.out)

    @proves("P1007")
    @aside_from("to-the-end")
    def test_a_test_run_without_a_test_proves_nothing(self):
        for tool, check in (("go", "go test ./..."), ("node", "node --test")):
            file, right, test, text, files, _ = ADD[tool]
            wrong = right.replace("a + b", "a - b")
            with self.subTest(tool):
                self.assertEqual(self.verdict(files, file, wrong, "It adds two numbers.", check), 4, self.out)
                self.assertIn("its check runs the tests, and there are none: " + check, self.out)
                self.assertEqual(self.verdict(files, file, wrong, "It adds two numbers.", check, without="no-tests-ran"), 0, self.out)
                self.assertEqual(self.verdict({**files, test: text}, file, right, "It adds two numbers.", check), 0, self.out)
                self.assertEqual(self.verdict({**files, test: text}, file, wrong, "It adds two numbers.", check), 5, self.out)

    @proves("P1008", "P711")
    @aside_from("to-the-end")
    def test_the_tests_of_the_person_are_a_proof_in_their_language(self):
        for tool, (file, right, test, text, files, check) in ADD.items():
            with self.subTest(tool):
                self.assertEqual(self.verdict({**files, test: text}, file, right, f"It adds two numbers. {test} has to pass.", proposes=check), 0, self.out)
                self.assertEqual(self.verdict({**files, test: text}, file, right.replace("a + b", "a - b"), f"It adds two numbers. {test} has to pass.", proposes=check), 5, self.out)
                self.assertEqual(self.verdict({**files, test: text}, file, right, f"It adds two numbers. {test} has to pass.", proposes=check, without="other-tests"), 4, self.out)

    @proves("P1008", "P1007")
    @aside_from("to-the-end")
    def test_the_tests_that_the_model_writes_are_run(self):
        """`go test ./...` passes where there is no test yet, so it was refused as a check of the step that writes the first one, and a failing test was done."""
        file, right, test, text, files, check = ADD["go"]
        for program, codes in ((right, (4,)), (right.replace("a + b", "a - b"), (5,))):
            with self.subTest(program=program):
                self.tearDown()
                self.setUp()
                self.put("go.mod", files["go.mod"])

                def script(n, body, program=program):
                    if kind(body) == "plan":
                        return {"steps": [{"asked": "the program", "file": file, "do": "Write Add(a, b)", "contains": ["="]}, {"asked": "the tests", "file": test, "do": "Write tests", "contains": ["Add"]}]}
                    if kind(body) != "action" and not wants_file(body):
                        return {"command": check, "check": check}
                    tests = wants_file(body, test) or kind(body) == "action" and step_of(body) == 2
                    return {**WRITE, "path": test if tests else file, "content": text if tests else program}
                task = f"Write {file} with Add(a, b), the sum of two numbers, and tests for it in {test}."
                self.assertIn(self.run_task(script, "--rework", "0", "--effort", "1", "--hours", "0.1", task=task, check=""), codes, self.out)
                self.assertIn("go test ./...", self.state()["steps"][1]["check"])


class Loop(Case):
    @proves("P190")
    @aside_from("to-the-end")
    def test_a_command_of_a_loop_is_not_said_to_be_slow(self):
        """Outside of the loop $c is empty, and the program ends at once: the report said that it did not come to its end in 10 s."""
        self.put("data/n.txt", "3\n4\n")
        self.put("sum.out", "7\n")
        self.put("max.out", "4\n")
        program = "import sys\nn = [int(x) for x in open(sys.argv[1] + '/n.txt')]\nprint({'sum': sum, 'max': max}[sys.argv[2]](n))\n"
        check = "for c in sum max; do python3 calc.py data $c | diff - $c.out || exit 1; done"
        self.assertEqual(self.run_task(lambda n, body: {**WRITE, "path": "calc.py", "content": program}, "--rework", "0", "--hours", "0.1",
                                       task="Write calc.py. `python3 calc.py FOLDER COMMAND` works out the sum or the max.", check=check), 0, self.out)
        self.assertNotIn("does not come to its end", self.out)
        self.assertNotIn("could not be tried", self.out)                               # it is tried with the first value of the loop
        self.assertIn("data/n.txt with an empty line at the end: it crashes", self.out)


if __name__ == "__main__":
    unittest.main()
