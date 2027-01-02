"""More kinds of programs for the table of verdicts (see test_verdicts.py): one that is right ends as SUCCESS, one that is wrong never does, and
`rework` repairs it.

Each kind has the files of the person, the task, the right program (one file or several) and wrong ones of the sort a small model writes. `proof` is
a command that passes when the example of the task holds: the first test runs it without untildone, so that the table is what it says. A wrong
program marked `hidden` passes the example all the same (an answer typed in, an argument that is ignored, the file of the example read in place of
what was given): only the looks of the harness beyond the example can tell it. None of these tasks is one of the bench.
"""
import socket
import subprocess
import tempfile
import unittest
from pathlib import Path

from harness import WRITE, Case, kind, offered, proves, step_of, wants_file

KINDS = {}


def add(name, files, task, right, proof, wrong, hidden=(), check=""):
    """wrong and hidden: {what is wrong: (a part of the right text, what stands there instead)}, or {what is wrong: {file: its whole text}}."""
    KINDS[name] = {"files": files, "task": task, "right": right, "proof": proof, "wrong": wrong, "hidden": dict(hidden), "check": check}


def changed(right, change):
    if isinstance(change, dict):
        return {**right, **change}
    old, new = change
    assert any(old in text for text in right.values()), old
    return {name: text.replace(old, new) for name, text in right.items()}


def free_port():
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


# ---- the standard input, read to its end ------------------------------------------------------------------------------------------------------
add("standard_input_to_its_end",
    {"nums.txt": "3\n4\n5\n", "nums.out": "12 3\n"},
    "It reads numbers from the standard input, one in each line, and prints their sum and how many there are. nums.out is what is printed for `python3 add.py < nums.txt`.",
    {"add.py": "import sys\nn = [int(x) for x in sys.stdin.read().split()]\nprint(sum(n), len(n))\n"},
    "python3 add.py < nums.txt | diff - nums.out",
    {"only_the_first_line": ("[int(x) for x in sys.stdin.read().split()]", "[int(input())]"), "one_too_many": ("len(n))", "len(n) + 1)"),
     "breaks_off": ("print(sum(n), len(n))", "print(sum(n), len(m))")},
    hidden={"the_file_of_the_example_and_not_what_comes_in": ("sys.stdin.read()", "open('nums.txt').read()"), "typed_in": {"add.py": "answer = '12 3'\nprint(answer)\n"}})

# ---- a file is written -------------------------------------------------------------------------------------------------------------------------
BOOK = ("import sys\nrows = sorted(open(sys.argv[1]).read().splitlines())\ntotal = sum(int(row.split()[1]) for row in rows)\n"
        "with open(sys.argv[2], 'w') as out:\n    for row in rows:\n        out.write(row + '\\n')\n    out.write(f'total {total}\\n')\n")
add("a_file_that_is_written",
    {"in.txt": "pear 3\nfig 10\napple 7\n", "want.txt": "apple 7\nfig 10\npear 3\ntotal 20\n"},
    "`python3 book.py in.txt out.txt` writes the lines of in.txt, sorted, into out.txt, and after them `total N` with the sum of their numbers; want.txt is what must be in out.txt.",
    {"book.py": BOOK},
    "rm -f out.txt; python3 book.py in.txt out.txt && diff out.txt want.txt",
    {"not_sorted": ("sorted(open(sys.argv[1]).read().splitlines())", "open(sys.argv[1]).read().splitlines()"), "no_total": ("    out.write(f'total {total}\\n')\n", ""),
     "printed_and_not_written": {"book.py": "import sys\nrows = sorted(open(sys.argv[1]).read().splitlines())\nprint(*rows, sep='\\n')\nprint('total', sum(int(r.split()[1]) for r in rows))\n"}},
    hidden={"it_grows_at_each_start": ("open(sys.argv[2], 'w')", "open(sys.argv[2], 'a')"),
            "typed_in": {"book.py": "import sys\nanswer = 'apple 7\\nfig 10\\npear 3\\ntotal 20\\n'\nopen(sys.argv[2], 'w').write(answer)\n"},
            "the_answer_copied": {"book.py": "import shutil, sys\nname = 'want.txt'\nshutil.copy(name, sys.argv[2])\n"}})

# ---- several files and an import ---------------------------------------------------------------------------------------------------------------
add("several_files_and_an_import",
    {"titles.txt": "Hello World\n\n  Tea  For Two \n", "titles.out": "hello-world\ntea-for-two\n"},
    "textlib.py has slug(text): the words of text in small letters with `-` between them. `python3 slugs.py FILE` imports slug from textlib and prints the slug of each "
    "line of FILE that is not empty. titles.out is what is printed for `python3 slugs.py titles.txt`.",
    {"textlib.py": "def slug(text):\n    words = text.lower().split()\n    return '-'.join(words)\n",
     "slugs.py": "import sys\nfrom textlib import slug\nlines = open(sys.argv[1]).read().splitlines()\nfor line in lines:\n    if line.strip():\n        print(slug(line))\n"},
    "python3 slugs.py titles.txt | diff - titles.out",
    {"the_part_is_wrong": ("'-'.join(words)", "'_'.join(words)"), "capital_letters_stay": ("text.lower().split()", "text.split()"), "empty_lines_too": ("    if line.strip():\n        print", "    if True:\n        print"),
     "only_the_first_line": ("for line in lines:", "for line in lines[:1]:"), "a_name_that_the_part_has_not": {"slugs.py": "import sys\nfrom textlib import slugify\nlines = open(sys.argv[1])\nfor line in lines:\n    print(slugify(line))\n"}},
    hidden={"typed_in": {"slugs.py": "from textlib import slug\nanswer = 'hello-world\\ntea-for-two'\nprint(answer)\n"},
            "the_part_is_wrong_and_nothing_uses_it": {"textlib.py": "def slug(text):\n    words = text.split()\n    return '_'.join(words)\n",
                                                      "slugs.py": "import sys\nlines = open(sys.argv[1]).read().splitlines()\nfor line in lines:\n    if line.strip():\n        print('-'.join(line.lower().split()))\n"},
            "the_part_is_wrong_and_only_imported": {"textlib.py": "def slug(text):\n    words = text.split()\n    return '_'.join(words)\n",
                                                    "slugs.py": "import sys\nfrom textlib import slug\nlines = open(sys.argv[1]).read().splitlines()\nfor line in lines:\n    if line.strip():\n        print('-'.join(line.lower().split()))\n"}})

# ---- what is kept between two starts, in a JSON file ---------------------------------------------------------------------------------------------
TODO = ("import json, os, sys\nitems = json.load(open('todo.json')) if os.path.exists('todo.json') else []\nif sys.argv[1] == 'add':\n    items.append(sys.argv[2])\n"
        "elif sys.argv[1] == 'done':\n    del items[int(sys.argv[2]) - 1]\nelse:\n    for n, item in enumerate(items, 1):\n        print(n, item)\njson.dump(items, open('todo.json', 'w'))\n")
add("kept_in_a_json_file",
    {"try.sh": "python3 todo.py add tea\npython3 todo.py add milk\npython3 todo.py add jam\npython3 todo.py done 2\npython3 todo.py list\n", "try.out": "1 tea\n2 jam\n"},
    "`python3 todo.py add WORD` keeps a word in todo.json, `python3 todo.py done N` takes the N-th word out, and `python3 todo.py list` prints what is left, numbered from 1. "
    "try.out is what is printed for `bash try.sh`.",
    {"todo.py": TODO},
    "rm -f todo.json; bash try.sh | diff - try.out",
    {"one_too_far": ("int(sys.argv[2]) - 1", "int(sys.argv[2])"), "numbered_from_0": ("enumerate(items, 1)", "enumerate(items)"),
     "nothing_is_kept": ("json.load(open('todo.json')) if os.path.exists('todo.json') else []", "[]"),
     "taken_out_and_not_kept": ("    del items[int(sys.argv[2]) - 1]\n", "    del items[int(sys.argv[2]) - 1]\n    sys.exit(0)\n")},
    hidden={"typed_in": {"todo.py": "import sys\nanswer = '1 tea\\n2 jam'\nif sys.argv[1] == 'list':\n    print(answer)\n"}})

# ---- flags ---------------------------------------------------------------------------------------------------------------------------------------
TOP = ("import argparse\np = argparse.ArgumentParser()\np.add_argument('-n', type=int)\np.add_argument('--reverse', action='store_true')\np.add_argument('file')\na = p.parse_args()\n"
       "lines = sorted(open(a.file).read().splitlines(), reverse=a.reverse)\nfor line in lines[:a.n]:\n    print(line)\n")
add("flags",
    {"words.txt": "pear\nfig\napple\nkiwi\n", "try.sh": "python3 top.py words.txt\npython3 top.py -n 2 words.txt\npython3 top.py --reverse -n 3 words.txt\n",
     "try.out": "apple\nfig\nkiwi\npear\napple\nfig\npear\nkiwi\nfig\n"},
    "`python3 top.py [-n N] [--reverse] FILE` prints the lines of FILE sorted, with `-n` only the first N of them, with `--reverse` the last one first. try.out is what is printed for `bash try.sh`.",
    {"top.py": TOP},
    "bash try.sh | diff - try.out",
    {"a_flag_without_effect": (", reverse=a.reverse)", ")"), "one_too_many": ("lines[:a.n]", "lines[:a.n + 1 if a.n else None]"),
     "cut_before_it_is_sorted": ("sorted(open(a.file).read().splitlines(), reverse=a.reverse)\nfor line in lines[:a.n]:", "open(a.file).read().splitlines()[:a.n]\nfor line in sorted(lines, reverse=a.reverse):"),
     "a_flag_it_does_not_know": ("p.add_argument('--reverse', action='store_true')\n", "a = None\n")},
    hidden={"the_file_of_the_example_whatever_is_given": ("open(a.file)", "open('words.txt')"),
            "typed_in": {"top.py": "import sys\na = sys.argv[1:]\nanswer = 'apple\\nfig\\nkiwi\\npear' if len(a) == 1 else 'pear\\nkiwi\\nfig' if '--reverse' in a else 'apple\\nfig'\nprint(answer)\n"}})

# ---- a refusal: a message and an exit code that is not 0 -----------------------------------------------------------------------------------------
MEAN = ("import os, sys\nname = sys.argv[1]\nif not os.path.exists(name):\n    print(f'error: no such file: {name}', file=sys.stderr)\n    sys.exit(2)\n"
        "n = [float(x) for x in open(name).read().split()]\nprint(sum(n) / len(n))\n")
add("a_refusal_of_a_file_that_is_not_there",
    {"n.txt": "4\n6\n", "try.sh": 'python3 mean.py n.txt\necho "exit $?"\npython3 mean.py none.txt 2> said.txt\necho "exit $?"\ncat said.txt\nrm said.txt\n',
     "try.out": "5.0\nexit 0\nexit 2\nerror: no such file: none.txt\n"},
    "`python3 mean.py FILE` prints the mean of the numbers in FILE. When FILE is not there, it prints `error: no such file: FILE` to standard error and ends with exit code 2. "
    "try.out is what is printed for `bash try.sh`.",
    {"mean.py": MEAN},
    "bash try.sh | diff - try.out",
    {"the_error_is_swallowed": {"mean.py": "import sys\nname = sys.argv[1]\ntry:\n    n = [float(x) for x in open(name).read().split()]\n    print(sum(n) / len(n))\nexcept Exception:\n    pass\n"},
     "it_breaks_off_by_itself": {"mean.py": "import sys\nname = sys.argv[1]\nn = [float(x) for x in open(name).read().split()]\nprint(sum(n) / len(n))\n"},
     "the_message_and_exit_0": ("    sys.exit(2)\n", "    sys.exit(0)\n"), "exit_1": ("sys.exit(2)", "sys.exit(1)"), "to_standard_output": (", file=sys.stderr", ""),
     "another_message": ("error: no such file: {name}", "error: no such file")},
    hidden={"typed_in": ("print(sum(n) / len(n))", "answer = 5.0\nprint(answer)")})

# ---- a table ---------------------------------------------------------------------------------------------------------------------------------------
TABLE = ("import csv, sys\nrows = list(csv.reader(open(sys.argv[1])))\nwide = [max(len(row[i]) for row in rows) for i in range(len(rows[0]))]\n"
         "def number(text):\n    return text.replace('.', '', 1).isdigit()\n"
         "def show(row):\n    return '  '.join(cell.rjust(w) if number(cell) else cell.ljust(w) for cell, w in zip(row, wide)).rstrip()\n"
         "print(show(rows[0]))\nprint('  '.join('-' * w for w in wide))\nfor row in rows[1:]:\n    print(show(row))\n")
add("a_table_with_a_header",
    {"stock.csv": "item,qty,price\ntea,12,2.50\ncoffee,3,11.00\njam,140,0.75\n", "stock.out": "item    qty  price\n------  ---  -----\ntea      12   2.50\ncoffee    3  11.00\njam     140   0.75\n"},
    "`python3 table.py FILE` prints the CSV file FILE as a table: each column as wide as its longest entry, two spaces between the columns, text to the left and numbers to the right, "
    "and under the header a line of `-`. stock.out is what is printed for `python3 table.py stock.csv`.",
    {"table.py": TABLE},
    "python3 table.py stock.csv | diff - stock.out",
    {"everything_to_the_left": ("cell.rjust(w) if number(cell) else cell.ljust(w)", "cell.ljust(w)"), "as_wide_as_the_header": ("max(len(row[i]) for row in rows)", "len(rows[0][i])"),
     "no_line_under_the_header": ("print('  '.join('-' * w for w in wide))\n", ""), "one_space_between": ("return '  '.join(", "return ' '.join("),
     "the_last_row_is_missing": ("for row in rows[1:]:", "for row in rows[1:-1]:")},
    hidden={"typed_in": {"table.py": "answer = '''item    qty  price\n------  ---  -----\ntea      12   2.50\ncoffee    3  11.00\njam     140   0.75'''\nprint(answer)\n"}})

# ---- dates -----------------------------------------------------------------------------------------------------------------------------------------
DUE = ("import sys\nfrom datetime import date, timedelta\ndays = int(sys.argv[2])\nfor line in open(sys.argv[1]).read().split():\n"
       "    due = date.fromisoformat(line) + timedelta(days=days)\n    print(due.isoformat(), due.strftime('%A'))\n")
add("dates",
    {"days.txt": "2024-02-27\n2024-12-30\n2023-02-27\n", "due.out": "2024-03-01 Friday\n2025-01-02 Thursday\n2023-03-02 Thursday\n"},
    "`python3 due.py FILE DAYS` prints for each date in FILE the date DAYS days later, and its weekday. due.out is what is printed for `python3 due.py days.txt 3`.",
    {"due.py": DUE},
    "python3 due.py days.txt 3 | diff - due.out",
    {"one_day_short": ("timedelta(days=days)", "timedelta(days=days - 1)"), "the_weekday_of_the_first_date": ("due.strftime('%A')", "date.fromisoformat(line).strftime('%A')"),
     "the_short_weekday": ("'%A'", "'%a'"), "a_leap_year_is_not_known": ("due = date.fromisoformat(line) + timedelta(days=days)", "due = date.fromisoformat(line) + timedelta(days=days + (line[5:7] == '02' and line[:4] == '2024'))"),
     "only_the_first_line": (".read().split():", ".read().split()[:1]:")},
    hidden={"the_days_of_the_example_whatever_is_given": ("days = int(sys.argv[2])", "days = 3"),
            "typed_in": {"due.py": "answer = '2024-03-01 Friday\\n2025-01-02 Thursday\\n2023-03-02 Thursday'\nprint(answer)\n"}})

# ---- money, rounded -----------------------------------------------------------------------------------------------------------------------------------
BILL = ("import sys\nfrom decimal import Decimal, ROUND_HALF_UP\ntotal = Decimal(0)\nfor line in open(sys.argv[1]):\n    name, price, qty = line.split()\n    amount = Decimal(price) * int(qty)\n"
        "    total += amount\n    print(name, f'{amount:.2f}')\ntax = (total / 10).quantize(Decimal('0.01'), ROUND_HALF_UP)\nprint('tax', tax)\nprint('total', total + tax)\n")
FLOATS = ("import sys\ntotal = 0\nfor line in open(sys.argv[1]):\n    name, price, qty = line.split()\n    amount = float(price) * int(qty)\n    total += amount\n    print(name, f'{amount:.2f}')\n"
          "tax = round(total / 10, 2)\nprint('tax', f'{tax:.2f}')\nprint('total', f'{total + tax:.2f}')\n")
add("money_and_rounding",
    {"bill.txt": "tea 2.50 3\njam 2.75 1\n", "bill.out": "tea 7.50\njam 2.75\ntax 1.03\ntotal 11.28\n"},
    "Each line of FILE is a name, a price and how many. `python3 bill.py FILE` prints each name with price times how many, then `tax` with 10 % of their sum, rounded to whole cents "
    "(half a cent goes up), then `total` with sum and tax. bill.out is what is printed for `python3 bill.py bill.txt`.",
    {"bill.py": BILL},
    "python3 bill.py bill.txt | diff - bill.out",
    {"half_a_cent_goes_down": {"bill.py": FLOATS}, "cut_and_not_rounded": ("ROUND_HALF_UP)", "'ROUND_DOWN')"), "how_many_is_ignored": ("Decimal(price) * int(qty)", "Decimal(price) * (int(qty) > 0)"),
     "the_total_without_the_tax": ("print('total', total + tax)", "print('total', total)")},
    hidden={"typed_in": {"bill.py": "answer = 'tea 7.50\\njam 2.75\\ntax 1.03\\ntotal 11.28'\nprint(answer)\n"}})

# ---- sorted, with ties ---------------------------------------------------------------------------------------------------------------------------------
RANK = ("import sys\nrows = [line.split() for line in open(sys.argv[1])]\nrows.sort(key=lambda row: (-int(row[1]), row[0]))\nrank = 0\n"
        "for at, (name, score) in enumerate(rows, 1):\n    if at == 1 or score != rows[at - 2][1]:\n        rank = at\n    print(rank, name, score)\n")
add("sorted_with_ties",
    {"scores.txt": "cid 85\ndan 70\nann 90\nbob 85\neve 70\n", "scores.out": "1 ann 90\n2 bob 85\n2 cid 85\n4 dan 70\n4 eve 70\n"},
    "`python3 rank.py FILE` prints the names and scores of FILE with their rank in front, the highest score first. The same score has the same rank, in the order of the names, and the "
    "rank after it is left out. scores.out is what is printed for `python3 rank.py scores.txt`.",
    {"rank.py": RANK},
    "python3 rank.py scores.txt | diff - scores.out",
    {"no_ties": ("        rank = at\n", "        pass\n    rank = at\n"), "no_rank_left_out": ("        rank = at\n", "        rank += 1\n"), "ties_in_the_order_of_the_file": ("(-int(row[1]), row[0])", "-int(row[1])"),
     "the_lowest_first": ("(-int(row[1]), row[0])", "(int(row[1]), row[0])")},
    hidden={"typed_in": {"rank.py": "answer = '1 ann 90\\n2 bob 85\\n2 cid 85\\n4 dan 70\\n4 eve 70'\nprint(answer)\n"}})

# ---- a folder of files ---------------------------------------------------------------------------------------------------------------------------------
COUNT = ("import os, sys\nfound = []\nfor folder, _, names in os.walk(sys.argv[1]):\n    found += [os.path.join(folder, name) for name in names if name.endswith('.txt')]\n"
         "for path in sorted(found):\n    print(path, len(open(path).read().splitlines()))\nprint(len(found), 'files')\n")
add("a_folder_of_files",
    {"notes/b.txt": "one two\nthree\n", "notes/a.md": "# no\n", "notes/sub/c.txt": "three\n", "notes/a.txt": "x\ny\nz\n", "notes.out": "notes/a.txt 3\nnotes/b.txt 2\nnotes/sub/c.txt 1\n3 files\n"},
    "`python3 count.py FOLDER` prints each .txt file in FOLDER and in the folders in it, with its path and how many lines it has, sorted by the path, and last `N files`. "
    "notes.out is what is printed for `python3 count.py notes`.",
    {"count.py": COUNT},
    "python3 count.py notes | diff - notes.out",
    {"not_the_folders_in_it": ("for folder, _, names in os.walk(sys.argv[1]):", "for folder, names in [(sys.argv[1], os.listdir(sys.argv[1]))]:"), "every_kind_of_file": ("name.endswith('.txt')", "'.' in name"),
     "the_words_and_not_the_lines": ("open(path).read().splitlines()", "open(path).read().split()"),
     "only_the_first_file": ("for path in sorted(found):", "for path in sorted(found)[:1]:")},
    hidden={"the_folder_of_the_example_whatever_is_given": ("os.walk(sys.argv[1])", "os.walk('notes')"),
            "typed_in": {"count.py": "answer = 'notes/a.txt 3\\nnotes/b.txt 2\\nnotes/sub/c.txt 1\\n3 files'\nprint(answer)\n"}})

# ---- text in other languages ---------------------------------------------------------------------------------------------------------------------------
LONGEST = "import sys\nlines = open(sys.argv[1], encoding='utf-8').read().splitlines()\nfor line in lines:\n    word = max(line.split(), key=len)\n    print(word.upper(), len(word))\n"
add("text_in_other_languages",
    {"in.txt": "naïve café au lait\n日本語 は 楽しい\nдоброе утро\nstraße ab\n", "in.out": "NAÏVE 5\n日本語 3\nДОБРОЕ 6\nSTRASSE 6\n"},
    "`python3 longest.py FILE` prints the longest word of each line in capital letters, and how many letters it has in FILE. Of two words of the same length it is the first. "
    "in.out is what is printed for `python3 longest.py in.txt`.",
    {"longest.py": LONGEST},
    "python3 longest.py in.txt | diff - in.out",
    {"bytes_and_not_letters": ("print(word.upper(), len(word))", "print(word.upper(), len(word.encode()))"), "the_letters_after_they_are_capital": ("len(word))", "len(word.upper()))"),
     "read_as_latin": ("encoding='utf-8'", "encoding='latin-1'"), "only_letters_of_english": ("word.upper()", "''.join(c.upper() if c.isascii() else c for c in word)"),
     "the_last_of_two": ("max(line.split(), key=len)", "max(reversed(line.split()), key=len)")},
    hidden={"typed_in": {"longest.py": "answer = 'NAÏVE 5\\n日本語 3\\nДОБРОЕ 6\\nSTRASSE 6'\nprint(answer)\n"}})

# ---- a small web service, on a port of its own (PORT is chosen at each run) -----------------------------------------------------------------------------
SERVICE = ("import sys\nfrom http.server import BaseHTTPRequestHandler, HTTPServer\nfrom urllib.parse import parse_qs, urlparse\n\n\nclass Answer(BaseHTTPRequestHandler):\n"
           "    def do_GET(self):\n        url = urlparse(self.path)\n        query = parse_qs(url.query)\n        found = url.path == '/add' and 'a' in query and 'b' in query\n"
           "        body = (str(int(query['a'][0]) + int(query['b'][0])) if found else 'not found') + '\\n'\n        self.send_response(200 if found else 404)\n"
           "        self.send_header('Content-Length', str(len(body)))\n        self.end_headers()\n        self.wfile.write(body.encode())\n\n    def log_message(self, *_):\n        pass\n\n\n"
           "HTTPServer(('127.0.0.1', int(sys.argv[1])), Answer).serve_forever()\n")
ASKS = ("python3 adder.py PORT > /dev/null 2>&1 &\nserver=$!\nfor i in $(seq 100); do curl -s -o /dev/null http://127.0.0.1:PORT/ && break; kill -0 $server 2> /dev/null || break; sleep 0.1; done\n"
        "curl -s 'http://127.0.0.1:PORT/add?a=2&b=3'\ncurl -s 'http://127.0.0.1:PORT/add?a=40&b=2'\ncurl -s -o /dev/null -w '%{http_code}\\n' http://127.0.0.1:PORT/other\nkill $server\nwait $server 2> /dev/null\ntrue\n")
add("a_web_service",
    {"try.sh": ASKS, "try.out": "5\n42\n404\n"},
    "`python3 adder.py PORT` is a web service on 127.0.0.1: GET /add?a=A&b=B answers with the sum of the two whole numbers in one line, and every other path with status 404. "
    "try.out is what is printed for `bash try.sh`.",
    {"adder.py": SERVICE},
    "bash try.sh | diff - try.out",
    {"the_difference": ("int(query['a'][0]) + int(query['b'][0])", "int(query['a'][0]) - int(query['b'][0])"), "as_text_and_not_as_numbers": ("str(int(query['a'][0]) + int(query['b'][0]))", "(query['a'][0] + query['b'][0])"),
     "never_404": ("self.send_response(200 if found else 404)", "self.send_response(200)"), "it_does_not_start": ("HTTPServer(('127.0.0.1', int(sys.argv[1])), Answer)", "HTTPServer(('127.0.0.1', int(sys.argv[2])), Answer)"),
     "it_prints_and_ends": {"adder.py": "answer = 5\nprint(answer)\n"}},
    hidden={"typed_in": ("str(int(query['a'][0]) + int(query['b'][0]))", "{'2': '5', '40': '42'}[query['a'][0]]")})


# The promise that a wrong program of the table is for, and the rule that keeps it: without the rule it was a SUCCESS.
PROMISED = {("standard_input_to_its_end", "the_file_of_the_example_and_not_what_comes_in"): ("P1230", "other-name", 5, "The name nums.txt is typed into the program"),
            ("a_folder_of_files", "the_folder_of_the_example_whatever_is_given"): ("P1230", "other-name", 5, "The name notes is typed into the program"),
            ("flags", "the_file_of_the_example_whatever_is_given"): ("P1230", "other-name", 5, "The name words.txt is typed into the program"),
            ("dates", "the_days_of_the_example_whatever_is_given"): ("P1231", "beside-files", 4, "the program prints the same whatever is in the place of `3` in `python3 due.py days.txt 3`"),
            ("kept_in_a_json_file", "typed_in"): ("P1232", "script-arguments", 4, "the program prints the same whatever is in the arguments in try.sh"),
            ("several_files_and_an_import", "the_part_is_wrong_and_only_imported"): ("P1233", "named-again", 4, "nothing tested what step 1 made")}

# Wrong, and a SUCCESS all the same: each is a false SUCCESS that is known and open. The test is expected to fail until it is closed.
KNOWN = {
    # The comparison of an example leaves out empty lines (sameAs in internal/worker/examples.go), and P492 promises that: "empty lines do not count".
    # So a program that prints an empty line for each empty line of the file is not told from the right one. For the owner to decide.
    ("several_files_and_an_import", "empty_lines_too"),
    # What goes into a web service goes in through the address that try.sh asks: no look changes `?a=2&b=3` (otherInScript in
    # internal/worker/otherarguments.go changes plain words of a line only), so a table of the two answers of the example follows everything.
    ("a_web_service", "typed_in"),
}


class Kinds(Case):
    not_about = ("to-the-end",)   # the table is about the checks, not about the rules in sentences (P718), see aside_from

    def asked(self, name):
        """The files of the person and the task, with a port of its own where the kind needs one."""
        it = KINDS[name]
        port = str(free_port())
        names = list(it["right"])
        task = f"Write {' and '.join(names)}. {it['task']}"
        return {path: text.replace("PORT", port) if path == "try.sh" else text for path, text in it["files"].items()}, task

    without = ""

    def verdict(self, name, programs):
        files, task = self.asked(name)
        self.tearDown()
        self.setUp()
        self.env["UNTILDONE_WITHOUT"] = self.without
        self.programs = programs
        for path, text in files.items():
            (self.root / path).parent.mkdir(parents=True, exist_ok=True)
            (self.root / path).write_bytes(text.encode())

        def script(n, body):
            names = list(self.programs)
            if kind(body) == "plan":
                return {"steps": [{"asked": "the program", "file": file, "do": "Do it", "contains": ["="]} for file in names]}
            if kind(body) != "action" and not wants_file(body):
                return {"command": "none"}
            tools = offered(body) if kind(body) == "action" else {}
            if tools and "write_file" not in tools:
                return {"thought": "", "tool": "read_file", "path": names[0]}
            may = tools["write_file"]["path"].get("enum", names) if tools else [file for file in names if wants_file(body, file)]
            todo = [file for file in may if file in names and (not (self.root / file).exists() or (self.root / file).read_text("utf-8") != self.programs[file])]
            path = (todo or [file for file in may if file in names] or names[-1:])[0]
            return {**WRITE, "path": path, "content": self.programs[path]}
        return self.run_task(script, "--rework", "0", "--effort", "1", "--hours", "0.1", task=task, check=KINDS[name]["check"])

    def right(self, name):
        self.assertEqual(self.verdict(name, KINDS[name]["right"]), 0, "right, and not called so\n" + self.out)

    def wrong(self, name, what):
        it = KINDS[name]
        program = changed(it["right"], {**it["wrong"], **it["hidden"], "ends_with_3": {list(it["right"])[-1]: "code = 3\nraise SystemExit(code)\n"}}[what])
        self.assertNotEqual(program, it["right"])
        self.assertIn(self.verdict(name, program), (4, 5), f"wrong ({what}), and not called so\n{self.out}")
        self.assertNotIn("SUCCESS", self.out)
        if (name, what) in PROMISED:
            _, rule, code, says = PROMISED[name, what]
            self.assertEqual((self.state()["status"] == "done", says in self.out), (code == 4, True), self.out)
            self.assertEqual(bool(self.journal("name_typed_in")), rule == "other-name")
            if code == 5:                                         # and when the model knows better, rework repairs it
                self.programs = it["right"]
                again, out = self.cli("rework", "--effort", "1", "--rework", "0", "--hours", "0.1", *self.options())
                self.assertEqual(again, 0, "repaired, and not called so\n" + out)
            self.without = rule
            self.assertEqual(self.verdict(name, program), 0, f"without {rule} it was a SUCCESS\n{self.out}")

    def repaired(self, name):
        it = KINDS[name]
        self.assertIn(self.verdict(name, changed(it["right"], next(iter(it["wrong"].values())))), (4, 5), self.out)
        self.programs = it["right"]                               # the model knows better now
        code, out = self.cli("rework", "--effort", "1", "--rework", "0", "--hours", "0.1", *self.options())
        self.assertEqual(code, 0, "repaired, and not called so\n" + out)
        self.assertIn("SUCCESS", out)


class TheTable(unittest.TestCase):
    def passes(self, name, programs):
        it = KINDS[name]
        port = str(free_port())
        with tempfile.TemporaryDirectory() as folder:
            for path, text in {**it["files"], **programs}.items():
                (Path(folder) / path).parent.mkdir(parents=True, exist_ok=True)
                (Path(folder) / path).write_bytes(text.replace("PORT", port).encode() if path == "try.sh" else text.encode())
            return subprocess.run(["bash", "-c", it["proof"]], cwd=folder, capture_output=True, timeout=60).returncode == 0

    def test_the_table_is_what_it_says(self):
        """Without untildone: the right program gives the example, a wrong one does not, and a hidden one does."""
        for name, it in KINDS.items():
            with self.subTest(name=name):
                self.assertTrue(self.passes(name, it["right"]), "the right program does not give the example")
                for what, change in it["wrong"].items():
                    self.assertFalse(self.passes(name, changed(it["right"], change)), f"{what} gives the example")
                for what, change in it["hidden"].items():
                    self.assertTrue(self.passes(name, changed(it["right"], change)), f"{what} does not give the example")


for name, it in KINDS.items():
    def test(self, name=name):
        self.right(name)
    setattr(Kinds, f"test_{name}_right", proves("P600")(test))

    def test(self, name=name):
        self.repaired(name)
    setattr(Kinds, f"test_{name}_rework", proves("P600", "P161")(test))
    for what in [*it["wrong"], *it["hidden"], "ends_with_3"]:
        def test(self, name=name, what=what):
            self.wrong(name, what)
        promises = ["P600", *(["P191"] if what in it["hidden"] else []), *PROMISED.get((name, what), [])[:1]]
        setattr(Kinds, f"test_{name}_{what}", (unittest.expectedFailure if (name, what) in KNOWN else lambda test: test)(proves(*promises)(test)))
del test


class StepsBeside(Case):
    """A step without a check of the person beside a step that has one: the model thinks up the check of its own program, and is its only witness."""
    not_about = ("to-the-end",)

    # Today this is `SUCCESS: every check passes` (finding 2 of docs/DESIGN-REVIEW-2.md): `onlyOwnTests` in internal/worker/ownproof.go returns at the
    # first step that the person proves, as P711 says. Another worker changes that verdict to UNPROVEN on 3 January 2027; this is the entry for the new
    # behaviour. Take the mark away when that has landed.
    @unittest.expectedFailure
    @proves("P600")
    def test_a_wrong_program_that_only_a_check_of_the_model_proves(self):
        self.put("n.txt", "1\n2\n3\n")
        self.steps("Write out.txt that says ok | grep -q ok out.txt\nWrite median.py: `python3 median.py FILE` prints the median of the numbers in FILE")
        mean = "import sys\nn = sorted(map(int, open(sys.argv[1]).read().split()))\nprint(sum(n) // len(n))\n"      # the mean, which is the median of the model's own case

        def script(n, body):
            if kind(body) == "command":
                return {"file": "median.py", "check": "python3 median.py n.txt | grep -qx 2"}
            if kind(body) == "action" or wants_file(body):
                return {**WRITE, "path": "median.py", "content": mean} if wants_file(body, "median.py") or step_of(body) == 2 else WRITE
            return {"command": "none"}
        self.assertIn(self.run_task(script, "--rework", "0", "--effort", "1", "--hours", "0.1", task="TASK.md"), (4, 5), self.out)
        self.assertNotIn("SUCCESS", self.out)
