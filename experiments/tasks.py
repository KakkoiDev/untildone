"""Small assignments a tiny model can do, each with checks. Quality is not measured: only whether the work gets finished."""
CALC_TEST = """from calc import add, sub, mul
assert add(2, 3) == 5
assert sub(5, 3) == 2
assert mul(4, 3) == 12
print("ok")
"""
BUGGY = """def average(numbers):
    total = 0
    for n in numbers:
        total += n
    return total / (len(numbers) - 1)


def largest(numbers):
    best = 0
    for n in numbers:
        if n > best:
            best = n
    return best
"""
BUG_TEST = """from stats import average, largest
assert average([2, 4, 6]) == 4, "average([2, 4, 6]) should be 4"
assert largest([3, 9, 1]) == 9
assert largest([-5, -2, -9]) == -2, "largest([-5, -2, -9]) should be -2"
print("ok")
"""


def steps(goal, *items):
    return f"# {goal}\n\n## Steps\n" + "".join(f"- [ ] {text}\n  check: `{check}`\n" for text, check in items)


TASKS = {
    "files": ({}, steps("Set up a small project folder",
        ("Create notes.md with a heading and one sentence about cats", "grep -qi cat notes.md"),
        ("Create the folder data with a file data/colors.txt that lists red, green and blue, one per line", "grep -q green data/colors.txt && test $(wc -l < data/colors.txt) -ge 2"),
        ("Create a file count.txt that contains the number of lines in data/colors.txt", "grep -qE '[23]' count.txt"))),
    "calc": ({"test_calc.py": CALC_TEST}, steps("Write a calculator module",
        ("Write calc.py with the functions add, sub and mul", "python3 test_calc.py"),
        ("Write main.py that imports calc and prints the result of add(20, 22)", "python3 main.py | grep -q 42"))),
    "bugfix": ({"stats.py": BUGGY, "test_stats.py": BUG_TEST}, steps("Repair the statistics module",
        ("Fix the bugs in stats.py so that test_stats.py passes", "python3 test_stats.py"),
        ("Create CHANGES.md that says what was fixed in average and largest", "grep -qi average CHANGES.md && grep -qi largest CHANGES.md"))),
    "shell": ({"in/a.log": "INFO start\nERROR disk\nINFO end\n", "in/b.log": "ERROR net\nERROR cpu\n", "in/c.txt": "hello\n"},
        steps("Sort out the log files",
        ("Copy every .log file from the folder in to a new folder logs", "test -s logs/a.log && test -s logs/b.log && test ! -e logs/c.txt"),
        ("Write all lines that contain ERROR in the log files to errors.txt", "test $(grep -c ERROR errors.txt) -eq 3"),
        ("Write the script count_errors.sh that prints the number of lines in errors.txt", "bash count_errors.sh | grep -q 3"))),
    "long": ({}, steps("Write a tiny library of unit converters, one file each",
        *[(f"Write {name}.py with the function {name}(x) that returns x {op}", f"python3 -c 'from {name} import {name}; assert abs({name}(10) - ({value})) < 0.01'")
          for name, op, value in (("km_to_m", "* 1000", 10000), ("m_to_cm", "* 100", 1000), ("kg_to_g", "* 1000", 10000), ("hours_to_minutes", "* 60", 600),
                                  ("days_to_hours", "* 24", 240), ("c_to_f", "* 9 / 5 + 32", 50), ("f_to_c", "minus 32, times 5 / 9", -12.2222), ("dozen_to_units", "* 12", 120),
                                  ("half", "/ 2", 5), ("square", "* x", 100))],
        ("Write README.md that lists all ten functions", "grep -q km_to_m README.md && grep -q square README.md && grep -q half README.md"))),
}

# Written after the harness was tuned on the tasks above and run without changing it: these are the ones to compare on.
GREET = """def greet(name)
    return "Hi" + name


def shout(name):
    return greet(name).lower() + "!"
"""
GREET_TEST = """from greet import greet, shout
assert greet("Ana") == "Hello, Ana", "greet('Ana') should be 'Hello, Ana'"
assert shout("Ana") == "HELLO, ANA!", "shout('Ana') should be 'HELLO, ANA!'"
print("ok")
"""
HELD_OUT = {
    "config": ({}, steps("Make a small configurable program",
        ("Create config.json with the keys name (value demo) and version (value 3)", "python3 -c 'import json; c = json.load(open(\"config.json\")); assert c[\"name\"] == \"demo\" and int(c[\"version\"]) >= 3'"),
        ("Write show.py that reads config.json and prints the name and the version", "python3 show.py | grep -q demo && python3 show.py | grep -q [34]"),
        ("Change the version in config.json to 4", "python3 show.py | grep -q 4"))),
    "greet": ({"greet.py": GREET, "test_greet.py": GREET_TEST}, steps("Repair the greeting module",
        ("Fix greet.py so that test_greet.py passes", "python3 test_greet.py"),
        ("Write hello.py that uses greet to greet World and prints the result", "python3 hello.py | grep -q 'Hello, World'"))),
    "sales": ({"data/sales.csv": "item,amount\napple,10\npear,20\nplum,30\n"}, steps("Report on the sales",
        ("Write total.py that reads data/sales.csv and prints the sum of the amount column", "python3 total.py | grep -q 60"),
        ("Save the output of total.py in total.txt", "grep -q 60 total.txt"),
        ("Write best.txt with the name of the item that has the largest amount", "grep -qi plum best.txt && test $(wc -w < best.txt) -le 12"))),
    "rename": ({"shop.py": "def get_px(item):\n    return {\"tea\": 3, \"cake\": 5}[item]\n", "main.py": "from shop import get_px\n\nprint(get_px(\"tea\") + get_px(\"cake\"))\n"},
        steps("Give a function a better name",
        ("Rename the function get_px to get_price in shop.py and main.py", "! grep -q get_px shop.py main.py && grep -q 'def get_price' shop.py && python3 main.py | grep -q 8"),
        ("Add the item juice with price 4 to shop.py", "python3 -c 'from shop import get_price; assert get_price(\"juice\") == 4 and get_price(\"tea\") == 3'"))),
    "docs": ({}, steps("Write a small handbook",
        ("Write docs/install.md that explains how to install Python", "test $(wc -w < docs/install.md) -ge 20 && grep -qi python docs/install.md"),
        ("Write docs/usage.md that explains how to run a Python script", "test $(wc -w < docs/usage.md) -ge 20 && grep -qi run docs/usage.md"),
        ("Write docs/faq.md with three questions and answers about Python", "test $(grep -c '?' docs/faq.md) -ge 3"),
        ("Write docs/index.md with links to the three other files in docs", "grep -q install.md docs/index.md && grep -q usage.md docs/index.md && grep -q faq.md docs/index.md"))),
}
TASKS.update(HELD_OUT)

# A second unseen set, written before the last version of the harness was run on it (the set above had become tuning data).
CART = """def subtotal(prices):
    result = 1
    for price in prices:
        result += price
    return result


def with_tax(amount):
    return amount * 0.10
"""
CART_TEST = """from cart import subtotal, with_tax
assert subtotal([10, 20]) == 30, "subtotal([10, 20]) should be 30"
assert subtotal([]) == 0, "subtotal([]) should be 0"
assert round(with_tax(100), 2) == 110, "with_tax(100) should be 110 (10 percent tax added)"
print("ok")
"""
FINAL = {
    "words": ({"story.txt": "the cat sat on the mat\nthe dog ran\n"}, steps("Count the words in a story",
        ("Write count.py that prints how many words story.txt has", "python3 count.py | grep -qw 9"),
        ("Write the.py that prints how many times the word the occurs in story.txt", "python3 the.py | grep -qw 3"),
        ("Write result.md that says both numbers", "grep -q 9 result.md && grep -q 3 result.md"))),
    "cart": ({"cart.py": CART, "test_cart.py": CART_TEST}, steps("Repair the shopping cart",
        ("Fix cart.py so that test_cart.py passes", "python3 test_cart.py"),
        ("Write demo.py that prints the subtotal of the prices 5, 6 and 7 using cart.py", "python3 demo.py | grep -qw 18"))),
    "backup": ({"notes/a.md": "alpha\n", "notes/b.md": "beta\n", "notes/skip.tmp": "junk\n"}, steps("Back up the notes",
        ("Copy the .md files from notes to a new folder backup", "test -s backup/a.md && test -s backup/b.md && test ! -e backup/skip.tmp"),
        ("Write list.txt with the names of the files in backup, one per line", "grep -q a.md list.txt && grep -q b.md list.txt"),
        ("Delete notes/skip.tmp", "test ! -e notes/skip.tmp && test -s notes/a.md"))),
    "page": ({}, steps("Make a small web page",
        ("Create index.html with the title Tea Shop and a heading", "grep -qi '<title>.*Tea Shop.*</title>' index.html && grep -qi '<h1' index.html"),
        ("Create style.css that sets a background color for body, and link it from index.html", "grep -q 'body' style.css && grep -qi background style.css && grep -q style.css index.html"),
        ("Add a list with three kinds of tea to index.html", "test $(grep -oi '<li' index.html | wc -l) -ge 3 && grep -qi 'Tea Shop' index.html"))),
    "fizz": ({}, steps("Write two number games",
        ("Write fizz.py with a function fizz(n) that returns Fizz when n is divisible by 3, and otherwise the number as text", "python3 -c 'from fizz import fizz; assert fizz(3) == \"Fizz\" and fizz(9) == \"Fizz\" and fizz(4) == \"4\"'"),
        ("Write even.py with a function even(numbers) that returns a list of only the even numbers", "python3 -c 'from even import even; assert even([1, 2, 3, 4]) == [2, 4] and even([]) == []'"),
        ("Write play.py that prints fizz(n) for n from 1 to 6, one per line", "test $(python3 play.py | grep -c Fizz) -eq 2 && python3 play.py | grep -q 5"))),
}
TASKS.update(FINAL)

# A third unseen set. The logs of the second were read to improve the harness, so that one has become tuning data as well.
# Written after that change and before any model had seen it.
CLOCK = """def to_minutes(text):
    hours, minutes = text.split(".")
    return int(hours) * 60 + minutes


def later(a, b):
    return a if to_minutes(a) < to_minutes(b) else b
"""
CLOCK_TEST = """from clock import to_minutes, later
assert to_minutes("2:30") == 150, "to_minutes('2:30') should be 150"
assert later("9:15", "10:05") == "10:05", "later('9:15', '10:05') should be '10:05'"
print("ok")
"""
THIRD = {
    "todo": ({"todo.json": '[{"task": "wash", "done": true}, {"task": "cook", "done": false}, {"task": "shop", "done": false}]\n'}, steps("Work with a list of things to do",
        ("Write open.py that reads todo.json and prints the tasks that are not done, one per line", "python3 open.py | grep -q cook && python3 open.py | grep -q shop && ! python3 open.py | grep -q wash"),
        ("Write stats.py that prints how many tasks todo.json has", "python3 stats.py | grep -qw 3"),
        ("Write report.md with a heading and the names of the open tasks", "grep -q '^#' report.md && grep -qi cook report.md && grep -qi shop report.md"))),
    "clock": ({"clock.py": CLOCK, "test_clock.py": CLOCK_TEST}, steps("Repair the clock module",
        ("Fix clock.py so that test_clock.py passes", "python3 test_clock.py"),
        ("Write now.py that uses clock.py to print how many minutes 3:20 is", "python3 now.py | grep -qw 200"))),
    "tidy": ({"old/draft.txt": "draft\n", "old/final.txt": "final\n", "photo1.jpg": "x\n", "photo2.jpg": "y\n", "todo.txt": "buy milk\n"}, steps("Tidy up a folder",
        ("Move the two .jpg files into a new folder photos", "test -s photos/photo1.jpg && test -s photos/photo2.jpg && test ! -e photo1.jpg && test ! -e photo2.jpg"),
        ("Move old/final.txt to final.txt, then remove the folder old", "test -s final.txt && test ! -e old"),
        ("Write index.txt that names every file in photos", "grep -q photo1.jpg index.txt && grep -q photo2.jpg index.txt"))),
    "settings": ({"app.ini": "[app]\ncolor = blue\nsize = 10\ndebug = yes\n"}, steps("Change the settings of a program",
        ("Change color to green in app.ini and keep the other settings", "grep -q 'green' app.ini && grep -q 'size = 10' app.ini && ! grep -q blue app.ini"),
        ("Remove the debug line from app.ini", "! grep -q debug app.ini && grep -q 'size = 10' app.ini"),
        ("Write read.py that reads app.ini and prints the color", "python3 read.py | grep -q green"))),
    "table": ({"people.csv": "name,age\nAna,31\nBen,25\nCleo,40\n"}, steps("Make a table of people",
        ("Write oldest.py that reads people.csv and prints the name of the oldest person", "python3 oldest.py | grep -q Cleo && ! python3 oldest.py | grep -q Ben"),
        ("Write people.md with a Markdown table of everyone in people.csv", "test $(grep -c '|' people.md) -ge 4 && grep -q Ana people.md && grep -q 40 people.md"),
        ("Add a person called Dan, aged 22, to people.csv", "grep -q 'Dan, *22' people.csv && grep -q 'Ana,31' people.csv"),
        ("Write names.sh that prints only the names from people.csv", "bash names.sh | grep -q Ana && bash names.sh | grep -q Dan && ! bash names.sh | grep -q 31"))),
}
TASKS.update(THIRD)
