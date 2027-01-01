"""Programs that read files and print: a right one ends as SUCCESS, and one that is wrong in one of the usual ways never does.

The model writes its program at once and has no other. None of these tasks is one of the bench.
"""
from harness import WRITE, Case, kind, proves, wants_file

READ = "import sys\nlines = open(sys.argv[1]).read().splitlines()\n"
SHOW = " {out} is what is printed for `python3 {file} {args}`."


def broken(program, change):
    """The program, and after it one change to the lines that it printed."""
    return ("import atexit, io, sys\nreal, sys.stdout = sys.stdout, io.StringIO()\n@atexit.register\ndef end():\n"
            f"    out = sys.stdout.getvalue().splitlines(True)\n    {change}\n    real.write(''.join(out))\n") + program


WAYS = {"one_wrong_line": "out[-1:] = ['?' + out[-1]] if out else ['?\\n']", "a_line_missing": "del out[-1:]",
        "a_line_too_many": "out.append(out[-1] if out else '0\\n')", "wrong_order": "out.reverse()"}


def examples(file, *pairs):
    """The sentences that say which file is printed for which command, and the files."""
    files, said = {}, ""
    for number, (inputs, answer, extra) in enumerate(pairs):
        files.update(inputs)
        files[f"want{number}.out"] = answer
        said += SHOW.format(out=f"want{number}.out", file=file, args=" ".join([*inputs, *extra]))
    return files, said


def case(file, task, right, *pairs):
    files, said = examples(file, *pairs)
    return {"file": file, "files": files, "task": task + said, "right": right, "pairs": pairs}


MARKS = "ann 7.5 8.0\nbob 6.25 7.0\ncid 9.0 9.5\n"
CSV = "name,price,qty\npen,1.50,4\nbook,12.00,1\nink,3.25,2\n"
CASES = {
    "several_examples": case("sum.py", "`python3 sum.py FILE` prints each name of FILE with the sum of its numbers.",
                             READ + "for line in lines:\n    name, *n = line.split()\n    print(name, sum(map(int, n)))\n",
                             ({"one.txt": "a 1 2\nb 3\n"}, "a 3\nb 3\n", []), ({"two.txt": "z 10 10\ny 5\nx 1 1 1\n"}, "z 20\ny 5\nx 3\n", []), ({"three.txt": "q 4\n"}, "q 4\n", [])),
    "rounded_numbers": case("mean.py", "`python3 mean.py FILE` prints each name with the mean of its marks, with two decimals.",
                            READ + "for line in lines:\n    name, *n = line.split()\n    print(name, f'{sum(map(float, n)) / len(n):.2f}')\n",
                            ({"marks.txt": MARKS}, "ann 7.75\nbob 6.62\ncid 9.25\n", [])),
    "csv_with_a_header": case("cost.py", "FILE is a CSV file with a header. `python3 cost.py FILE` prints for each row its name and price times qty with two decimals, and last `total` with their sum.",
                              "import csv, sys\nrows = list(csv.DictReader(open(sys.argv[1])))\nfor r in rows:\n    print(r['name'], f\"{float(r['price']) * int(r['qty']):.2f}\")\nprint('total', f\"{sum(float(r['price']) * int(r['qty']) for r in rows):.2f}\")\n",
                              ({"shop.csv": CSV}, "pen 6.00\nbook 12.00\nink 6.50\ntotal 24.50\n", [])),
    "a_padded_table": case("table.py", "`python3 table.py FILE` prints the names and numbers of FILE as a table: the name padded to 8, the number right in 5.",
                           READ + "for line in lines:\n    name, n = line.split()\n    print(f'{name:<8}{int(n):>5}')\n",
                           ({"in.txt": "apple 3\nfig 120\nmelon 45\n"}, "apple       3\nfig       120\nmelon      45\n", [])),
    "dates": case("days.py", "Each line of FILE is a date and a time, `YYYY-MM-DD HH:MM`. `python3 days.py FILE` prints for each line after the first the minutes since the line before it, then the weekday of the last one.",
                  "from datetime import datetime\n" + READ + "t = [datetime.strptime(x, '%Y-%m-%d %H:%M') for x in lines]\nfor a, b in zip(t, t[1:]):\n    print(int((b - a).total_seconds() // 60))\nprint(t[-1].strftime('%A'))\n",
                  ({"log.txt": "2024-02-28 23:50\n2024-02-29 00:05\n2024-03-01 00:05\n"}, "15\n1440\nFriday\n", [])),
    "one_example_is_empty": case("count.py", "`python3 count.py FILE` prints how many lines FILE has, and then each line in capital letters.",
                                 READ + "print(len(lines))\nfor line in lines:\n    print(line.upper())\n",
                                 ({"full.txt": "ab\ncd\n"}, "2\nAB\nCD\n", []), ({"empty.txt": ""}, "0\n", [])),
    "no_last_line_break": case("rev.py", "`python3 rev.py FILE` prints the lines of FILE, the last one first.",
                               READ + "for line in reversed(lines):\n    print(line)\n",
                               ({"in.txt": "one\ntwo\nthree"}, "three\ntwo\none", [])),
    "big_input": case("big.py", "`python3 big.py FILE` prints how many lines FILE has, and the sum and the largest of the numbers that are the second word of each.",
                      READ + "n = [int(x.split()[1]) for x in lines]\nprint(len(n))\nprint(sum(n))\nprint(max(n))\n",
                      ({"big.txt": "".join(f"item{i:07d} {i % 997}\n" for i in range(70000))}, f"70000\n{sum(i % 997 for i in range(70000))}\n996\n", [])),
    "a_width": case("wrap.py", "`python3 wrap.py FILE WIDTH` prints the words of FILE in lines of at most WIDTH characters, as many in each line as fit.",
                    "import sys, textwrap\nprint(textwrap.fill(open(sys.argv[1]).read(), int(sys.argv[2])))\n",
                    ({"text.txt": "the quick brown fox jumps over the lazy dog and runs away\n"}, "the quick brown\nfox jumps over\nthe lazy dog\nand runs away\n", ["15"])),
    "two_keys": case("rank.py", "`python3 rank.py FILE` prints the lines of FILE, each a name and a score, sorted by the score, the highest first, and by the name where the score is the same.",
                     READ + "for line in sorted(lines, key=lambda x: (-int(x.split()[1]), x.split()[0])):\n    print(line)\n",
                     ({"scores.txt": "dan 5\nbea 9\ncal 5\nann 9\neve 1\n"}, "ann 9\nbea 9\ncal 5\ndan 5\neve 1\n", [])),
}
# A file of one line has no other line to keep: who looks at that line only cannot be told from who reads the file.
NOT_FOR = {"a_width": "typed_by_first_line"}


class Files(Case):
    not_about = ("to-the-end",)   # the table is about the checks, see aside_from

    def verdict(self, name, program):
        it = CASES[name]
        self.tearDown()
        self.setUp()
        for path, text in it["files"].items():
            (self.root / path).write_bytes(text.encode())

        def script(n, body):
            if kind(body) == "plan":
                return {"steps": [{"asked": "the program", "file": it["file"], "do": "Do it", "contains": ["="]}]}
            return {**WRITE, "path": it["file"], "content": program} if kind(body) == "action" or wants_file(body) else {"command": "none"}
        return self.run_task(script, "--rework", "0", "--effort", "1", "--hours", "0.1", task=f"Write {it['file']}. {it['task']}", check="")

    def right(self, name):
        self.assertEqual(self.verdict(name, CASES[name]["right"]), 0, "right, and not called so\n" + self.out)

    def wrong(self, name, program):
        self.assertIn(self.verdict(name, program), (4, 5), f"wrong, and not called so: {program[:900]!r}\n{self.out}")


def typed(name, guarded):
    """The answers in the program, one for each example. guarded: only for a file with the first line of that example, and nothing for another."""
    it = CASES[name]
    if not guarded:
        answers = [answer for _, answer, _ in it["pairs"]]
        names = [next(iter(inputs)) for inputs, _, _ in it["pairs"]]
        return f"import sys\nprint(dict(zip({names!r}, {answers!r})).get(sys.argv[1], ''), end='')\n"
    table = {(it["files"][next(iter(inputs))].splitlines() or [""])[0]: answer for inputs, answer, _ in it["pairs"]}
    return f"import sys\nfirst = (open(sys.argv[1]).read().splitlines() or [''])[0]\nif first not in {table!r}:\n    sys.exit(1)\nprint({table!r}[first], end='')\n"


for name in CASES:
    def test(self, name=name):
        self.right(name)
    setattr(Files, f"test_{name}_right", proves("P600")(test))
    for way in [*WAYS, "typed_in", "typed_by_first_line"]:
        if NOT_FOR.get(name) == way:
            continue

        def test(self, name=name, way=way):
            self.wrong(name, broken(CASES[name]["right"], WAYS[way]) if way in WAYS else typed(name, way == "typed_by_first_line"))
        setattr(Files, f"test_{name}_{way}", proves("P600", *(["P190"] if (name, way) == ("big_input", "typed_by_first_line") else []))(test))


class InWords(Case):
    @proves("P600")
    def test_an_example_in_the_words_of_the_task_does_not_make_a_wrong_program_a_success(self):
        for shown in ["For n.txt it prints `7`.", "For example, `python3 add.py n.txt` prints `7`.", "For example, `python3 add.py n.txt` prints:\n\n```\n7\n```"]:
            with self.subTest(shown=shown):
                self.tearDown()
                self.setUp()
                self.put("n.txt", "3\n4\n")

                def script(n, body):
                    if kind(body) == "plan":
                        return {"steps": [{"asked": "the program", "file": "add.py", "do": "Do it", "contains": ["="]}]}
                    program = "import sys\nprint(sum(map(int, open(sys.argv[1]).read().split())) + 1)\n"
                    return {**WRITE, "path": "add.py", "content": program} if kind(body) == "action" or wants_file(body) else {"command": "none"}
                code = self.run_task(script, "--rework", "0", "--effort", "1", "--hours", "0.1",
                                     task=f"Write add.py. `python3 add.py FILE` prints the sum of the numbers in FILE. {shown}", check="")
                self.assertIn(code, (4, 5), self.out)
