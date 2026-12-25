"""A correct result for every task: proof that its checks can all pass at the same time."""
SOLUTIONS = {
    "files": {"notes.md": "# Cats\nCats sleep.\n", "data/colors.txt": "red\ngreen\nblue\n", "count.txt": "3\n"},
    "calc": {"calc.py": "def add(a, b): return a + b\ndef sub(a, b): return a - b\ndef mul(a, b): return a * b\n",
             "main.py": "from calc import add\nprint(add(20, 22))\n"},
    "bugfix": {"stats.py": "def average(n): return sum(n) / len(n)\ndef largest(n): return max(n)\n", "CHANGES.md": "average, largest\n"},
    "shell": {"logs/a.log": "INFO start\nERROR disk\nINFO end\n", "logs/b.log": "ERROR net\nERROR cpu\n",
              "errors.txt": "ERROR disk\nERROR net\nERROR cpu\n", "count_errors.sh": "wc -l < errors.txt\n"},
    "long": {**{f"{n}.py": f"def {n}(x): return {e}\n" for n, e in (
        ("km_to_m", "x * 1000"), ("m_to_cm", "x * 100"), ("kg_to_g", "x * 1000"), ("hours_to_minutes", "x * 60"), ("days_to_hours", "x * 24"),
        ("c_to_f", "x * 9 / 5 + 32"), ("f_to_c", "(x - 32) * 5 / 9"), ("dozen_to_units", "x * 12"), ("half", "x / 2"), ("square", "x * x"))},
        "README.md": "km_to_m square half\n"},
    "config": {"config.json": '{"name": "demo", "version": 4}', "show.py": "import json\nc = json.load(open('config.json'))\nprint(c['name'], c['version'])\n"},
    "greet": {"greet.py": "def greet(n): return 'Hello, ' + n\ndef shout(n): return greet(n).upper() + '!'\n", "hello.py": "from greet import greet\nprint(greet('World'))\n"},
    "sales": {"total.py": "import csv\nprint(sum(int(r['amount']) for r in csv.DictReader(open('data/sales.csv'))))\n", "total.txt": "60\n", "best.txt": "plum\n"},
    "rename": {"shop.py": "def get_price(i):\n    return {'tea': 3, 'cake': 5, 'juice': 4}[i]\n", "main.py": "from shop import get_price\nprint(get_price('tea') + get_price('cake'))\n"},
    "docs": {"docs/install.md": "python " * 20, "docs/usage.md": "run " * 20, "docs/faq.md": "a?\nb?\nc?\n", "docs/index.md": "install.md usage.md faq.md\n"},
    "words": {"count.py": "print(len(open('story.txt').read().split()))\n", "the.py": "print(open('story.txt').read().split().count('the'))\n", "result.md": "9 words, 3 times the\n"},
    "cart": {"cart.py": "def subtotal(p): return sum(p)\ndef with_tax(a): return a * 1.10\n", "demo.py": "from cart import subtotal\nprint(subtotal([5, 6, 7]))\n"},
    "page": {"index.html": "<title>Tea Shop</title><link rel=stylesheet href=style.css><h1>Tea</h1><ul>\n<li>a\n<li>b\n<li>c\n</ul>\n", "style.css": "body { background: #fff }\n"},
    "fizz": {"fizz.py": "def fizz(n): return 'Fizz' if n % 3 == 0 else str(n)\n", "even.py": "def even(n): return [x for x in n if x % 2 == 0]\n",
             "play.py": "from fizz import fizz\nfor n in range(1, 7):\n    print(fizz(n))\n"},
    "backup": {"backup/a.md": "alpha\n", "backup/b.md": "beta\n", "list.txt": "a.md\nb.md\n", "notes/skip.tmp": None},
}
