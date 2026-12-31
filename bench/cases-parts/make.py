"""Cuts shop, site and lang of cases-projects into steps, each with an example of its own, as a person would confirm them in plan mode.
The words and the hidden checks stay the same. What must come out is printed by the solution. Run it here: python3 make.py"""
import os, shutil, subprocess

HERE = os.path.dirname(os.path.abspath(__file__))


def put(path, text):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, "w") as f:
        f.write(text)


def make(case, program, cut, told, files, runs, steps):
    """files: of the examples. runs: NAME -> commands of NAME.sh. steps: (what to do, NAME)."""
    old, new = f"{HERE}/../cases-projects/{case}", f"{HERE}/{case}"
    shutil.rmtree(new, ignore_errors=True)
    shutil.copytree(old, new)
    for path, text in files.items():
        put(f"{new}/start/{path}", text)
    for name, commands in runs.items():
        put(f"{new}/start/{name}.sh", "".join(f"echo '> {c}'\n{c}\n" for c in commands))
    work = f"{new}/work"
    shutil.copytree(f"{new}/start", work)
    shutil.copy(f"{old}/solution/{program}", work)
    for name in runs:
        out = subprocess.run(["bash", f"{name}.sh"], cwd=work, capture_output=True, text=True, timeout=60)
        assert not out.stderr, (case, name, out.stderr)
        put(f"{new}/start/{name}.out", out.stdout)
    shutil.rmtree(work)
    shutil.copytree(f"{new}/start", f"{new}/solution", dirs_exist_ok=True)
    with open(f"{old}/TASK.md") as f:
        task = f.read().rstrip()
    assert cut in task
    text = task + "\n\n" + told + "\n\n## Steps\n\n"
    for n, (do, name) in enumerate(steps, 1):
        text += f"{n}. {do}\n   check: `{name if ' ' in name else f'bash {name}.sh | diff - {name}.out'}`\n"
    put(f"{new}/TASK.md", text)


SMALL = {
    "small/products.csv": "code,name,price,stock\nTEA,Green tea,3.35,10\nCUP,Cup,4.50,3\nBAG,Paper bag,0.10,100\nPOT,Tea pot,20.00,2\n",
    "small/customers.csv": "name,discount\nmia,10\nben,50\n",
    "small/orders.txt": "order 1 mia 2026-01-05\nTEA 1\nCUP 1\n\norder 2 tom 2026-01-20\nCUP 2\nBAG 5\norder 3 ben 2026-02-01\nTEA 1\nCUP 1\norder 4 tom 2026-02-02\nTEA 1\nJAR 2\nHAT 1\n\n"
                        "order 5 ben 2026-02-03\nTEA 1\norder 6 mia 2026-03-01\nBAG 2\nPOT 3\nCUP 9\norder 7 zoe 2026-03-02\nPOT 1\n",
}
make("shop", "shop.py", "`problems`", "Each step has an example of its own: NAME.sh shows how it is used, and NAME.out is what is printed for `bash NAME.sh`: each command after a `>`, and below it what "
     "the program prints for it. The folder small belongs to them.", SMALL,
     {"stock": ["python3 shop.py small stock"], "problems": ["python3 shop.py small problems"],
      "invoice": [f"python3 shop.py small invoice {n}" for n in (1, 2, 5, 3, 4, 99)],
      "customers": ["python3 shop.py small customers"], "months": ["python3 shop.py small months"],
      "best": ["python3 shop.py small best 2", "python3 shop.py small best 9"]},
     [("Write reading.py, which reads the three files of FOLDER, rules.py, which finds the good, the wrong and the refused orders, and shop.py with the command `stock`.", "stock"),
      ("Add the command `problems` to shop.py.", "problems"),
      ("Write money.py with the subtotal, the discount and the total of an order in whole cents, and use it in shop.py: the command `invoice`.", "invoice"),
      ("Write reports.py and use it in shop.py: the command `customers`.", "customers"),
      ("Add the command `months` to reports.py and shop.py.", "months"),
      ("Add the command `best` to reports.py and shop.py.", "best"),
      ("Try the whole program shop.py, and repair what is not right.",
       "for c in stock customers months problems; do python3 shop.py data $c | diff - expected/$c.txt || exit 1; done; for n in 1 4; do python3 shop.py data invoice $n | diff - expected/invoice-$n.txt || exit 1; done; python3 shop.py data best 2 | diff - expected/best-2.txt")])

PAGE = "<html><head><title>{{title}}</title></head>\n<body>\n{{content}}\n</body></html>\n"


def site(name, **posts):
    return {f"{name}/template.html": PAGE, **{f"{name}/posts/{n}.md": t for n, t in posts.items()}}


SITES = {
    **site("one", plain="title: A < B & C\ndate: 2026-01-02\n\nThe first line\nand the second.\n\n\n\nAnother block, 1 < 2.\n"),
    **site("two", blocks="date: 2026-01-03\ntitle: Blocks\n\n# Big\n\n## Small\n\n- one\n- two & three\n\n```\nif a < b:\n    **stay** `as` it is\n```\n\n# no heading\nas it has two lines\n"),
    **site("three", marks="title: *Marks* stay\ndate: 2026-01-04\n\nA **strong** and an *other* word, `a < *b*` as code.\n\n# With *em*\n\n- see [the page](https://example.com/a?b=1)\n- **one** and **two**\n"),
    **site("four", b="title: Second\ndate: 2026-02-01\ntags: red, blue\n\nText.\n", a="title: Same day\ndate: 2026-02-01\n\nText.\n", c="title: Old\ndate: 2025-12-31\ntags: blue\n\nText.\n"),
}
make("site", "site.py", "template.html", "Each step has an example of its own: NAME.sh shows how it is used, and NAME.out is what is printed for `bash NAME.sh`: each command after a `>`, and below it what "
     "it prints. The folders one, two, three and four belong to them.", SITES,
     {"post": ["python3 site.py one out-one", "cat out-one/plain.html"], "blocks": ["python3 site.py two out-two", "cat out-two/blocks.html"],
      "marks": ["python3 site.py three out-three", "cat out-three/marks.html"],
      "index": ["python3 site.py four out-four", "cat out-four/index.html", "cat out-four/b.html"],
      "tags": ["python3 site.py four out-tags", "ls out-tags", "cat out-tags/tag-blue.html", "cat out-tags/tag-red.html"]},
     [("Write posts.py, which reads the posts of SOURCE, blocks.py, which turns text into paragraphs, and site.py, which writes the page of each post.", "post"),
      ("Add headings, lists and code to blocks.py.", "blocks"),
      ("Write marks.py with `**text**`, `*text*`, text between backticks and links, and use it in blocks.py.", "marks"),
      ("Write pages.py and use it in site.py: index.html, and the tags at the end of the page of a post.", "index"),
      ("Add the page of each tag to pages.py.", "tags"),
      ("Try the whole program site.py, and repair what is not right.", "rm -rf .out && python3 site.py source .out && diff -r -B expected .out")])

M = {
    "tokens": 'print 1; # a comment\nprint "a # b";\nprint true; print false;\n  print\n  nil;\nprint 42;\n',
    "sums": 'print 1 + 2 * 3 - 4;\nprint (1 + 2) * 3;\nprint 10 - 3 - 2;\nprint -7 / 2; print -7 % 2; print 7 / -2;\nprint "a" + "b";\nprint 1 < 2; print "b" <= "a"; print 2 * 3 == 6;\nprint 1 == "1"; print nil != false;\n'
            'print not 0; print not "";\nprint 0 or nil; print 1 and "x";\nprint 1 + 1 == 2 and not false;\n',
    "names": 'let a = 1;\n{\n  let a = 2;\n  print a;\n  a = 3;\n  print a;\n}\nprint a;\n{ a = 5; }\nprint a;\nif a > 3 { print "big"; } else if a > 1 { print "middle"; } else { print "small"; }\nif 0 { print "no"; } else { print "yes"; }\n'
             'let n = 3;\nwhile n { print n; n = n - 1; }\n',
    "lists": 'let l = [1, "a", [2]];\nprint l;\nprint l[1]; print l[2][0];\nl[0] = 9;\npush(l, nil);\nprint l; print len(l); print len("four");\nprint [1] + [2, 3];\nprint [1, [2]] == [1, [2]];\nprint str([1, "b"]) + "!";\nlet same = l;\npush(same, 1);\nprint len(l);\n',
    "calls": 'fn add(a, b) { return a + b; }\nprint add(1, 2);\nfn counter() {\n  let n = 0;\n  fn next() { n = n + 1; return n; }\n  return next;\n}\nlet c = counter();\nc(); print c();\nlet d = counter();\nprint d();\n'
             'fn fact(n) { if n < 2 { return 1; } return n * fact(n - 1); }\nprint fact(10);\nfn twice(f, x) { return f(f(x)); }\nfn inc(x) { return x + 1; }\nprint twice(inc, 5);\nfn nothing() { return; }\nprint nothing();\n'
             'fn loud(x) { print x; return true; }\nprint false and loud("not run");\nprint true or loud("not run");\n',
    "wrong1": 'print "before";\nprint 1 +\n  missing;\nprint "after";\n', "wrong2": 'let a = 1;\nprint a / 0;\n', "wrong3": 'print 1 + "a";\n', "wrong4": 'fn f(a) { return a; }\nprint f(1, 2);\n',
    "wrong5": 'let l = [1];\nprint l[0];\nprint l[1];\n', "wrong6": 'let a = 3;\na();\n', "wrong7": 'let l = [1];\nl[-1] = 2;\n', "wrong8": 'print len(5);\n', "wrong9": 'print 1 < "a";\n',
    "bad1": 'print 1;\nlet = 5;\n', "bad2": 'print 1;\nif 1 { print 2;\n', "bad3": 'print 1\nprint 2;\n', "bad4": 'let a = 1;\nprint a $ 2;\n',
}
run = lambda *names: [f"python3 mini.py small/{n}.mini" for n in names]
make("lang", "mini.py", "Mini", "Each step has an example of its own: NAME.sh shows how it is used, and NAME.out is what is printed for `bash NAME.sh`: each command after a `>`, and below it what "
     "the program prints for it. The folder small belongs to them.", {f"small/{n}.mini": t for n, t in M.items()},
     {"tokens": run("tokens"), "sums": run("sums"), "names": run("names"), "lists": run("lists"), "calls": run("calls"),
      "wrong": run(*(f"wrong{n}" for n in range(1, 10))), "unread": run(*(f"bad{n}" for n in range(1, 5)))},
     [("Write lexer.py, which cuts the text into tokens with their lines, tree.py, which makes the tree, runner.py, which runs it, and mini.py: `print` with numbers, texts, `true`, `false` and `nil`.", "tokens"),
      ("Add the operators and `(` `)` to tree.py and runner.py.", "sums"),
      ("Add variables, blocks, `if` and `while` to tree.py and runner.py.", "names"),
      ("Add lists, places in them, `len`, `push` and `str` to tree.py and runner.py.", "lists"),
      ("Add functions, calls and `return` to tree.py and runner.py.", "calls"),
      ("Add what is printed when a program goes wrong while it runs, `error on line N: MESSAGE`, to runner.py and mini.py.", "wrong"),
      ("Add what is printed when a program cannot be read, `cannot read line N`, to lexer.py, tree.py and mini.py.", "unread"),
      ("Try the whole program mini.py, and repair what is not right.", "for f in examples/*.mini; do python3 mini.py $f | diff - ${f%.mini}.out || exit 1; done")])
