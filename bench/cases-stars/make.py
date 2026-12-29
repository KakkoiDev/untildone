#!/usr/bin/env python3
"""Writes the 50 cases of this folder: one small program for each of the 50 most starred kinds of project on GitHub (2026-12-29).

Each case has a task, an example of what goes in and what must come out, and a second input that the model never sees. What must come
out is worked out here, in Python. A rule that the second input needs is said in the task.   python3 make.py
"""
import collections, json, pathlib, re, shutil

HERE = pathlib.Path(__file__).parent
CASES = []


def case(name, text, args, first, second, answer):
    """first and second: the files that go in; the function that is decorated gets them and returns what must be printed."""
    def add(work):
        CASES.append((name, text, args, first, second, answer, work))
        return work
    return add


def lines(files, name):
    return [l for l in files[name].splitlines() if l.strip()]


@case("01-agent", "`blood run agent.blood -- FILE` carries out the steps in FILE, one on each line. `set NAME NUMBER` gives NAME a value, `add NAME NUMBER` adds to it, and `say TEXT` prints TEXT, where each `{NAME}` is replaced by the value of NAME. steps.txt is an example, and steps.out is what is printed for it.",
      "steps.txt", {"steps.txt": "set apples 3\nadd apples 4\nsay I have {apples} apples\nset pears 1\nsay {pears} pear and {apples} apples\n"},
      {"steps.txt": "say start\nset x 10\nset y 5\nadd x 5\nadd y 20\nsay {x} {y} {x}\nset x 1\nsay now {x}\n"}, "steps.out")
def agent(f):
    v, out = {}, []
    for l in lines(f, "steps.txt"):
        verb, rest = l.split(" ", 1)
        if verb == "say":
            out.append(re.sub(r"\{(\w+)\}", lambda m: str(v[m[1]]), rest))
        else:
            n, x = rest.split()
            v[n] = int(x) + (v[n] if verb == "add" else 0)
    return out


@case("02-disk", "`blood run disk.blood -- FOLDER` prints the size in bytes and the path of every file in FOLDER and in the folders below it, the largest first, files of the same size by path. box is an example, and box.txt is what is printed for `blood run disk.blood -- box`.",
      "box", {"box/a.txt": "hello\n", "box/deep/b.txt": "a longer text\n", "box/deep/c.txt": "x\n", "box/d.txt": "world\n"},
      {"box/one": "1\n", "box/two/three/four": "four four four\n", "box/two/five": "12345\n", "box/six": "2\n"}, "box.txt")
def disk(f):
    return [f"{len(t)} {n}" for n, t in sorted(f.items(), key=lambda x: (-len(x[1]), x[0]))]


@case("03-nearest", "`blood run nearest.blood -- FILE` guesses labels. Each line of FILE is `x,y,label` with whole numbers x and y. Where the label is `?`, it prints the label of the nearest point that has a label, one on each line, in the order of the file. points.csv is an example, and points.txt is what is printed for it.",
      "points.csv", {"points.csv": "1,1,cat\n2,1,cat\n9,9,dog\n8,9,dog\n2,2,?\n7,8,?\n"},
      {"points.csv": "0,0,red\n-5,-5,blue\n10,0,green\n8,1,?\n-4,-3,?\n1,-1,?\n"}, "points.txt")
def nearest(f):
    p = [l.split(",") for l in lines(f, "points.csv")]
    known = [(int(x), int(y), n) for x, y, n in p if n != "?"]
    return [min(known, key=lambda k: (k[0] - int(x)) ** 2 + (k[1] - int(y)) ** 2)[2] for x, y, n in p if n == "?"]


@case("04-routes", "`blood run routes.blood -- ROUTES REQUESTS` finds the handler of each request. A line of ROUTES is `METHOD PATH HANDLER`; a part of PATH that begins with `:` takes any one part. A line of REQUESTS is `METHOD PATH`. For each request it prints the handler of the first route that fits, followed by ` NAME=PART` for each `:NAME`, or `404` when none fits. routes.txt and requests.txt are an example, and answers.txt is what is printed for them.",
      "routes.txt requests.txt", {"routes.txt": "GET /users list\nGET /users/:id show\nPOST /users create\n", "requests.txt": "GET /users\nGET /users/7\nPOST /users\nDELETE /users\n"},
      {"routes.txt": "GET /a/:x/b/:y both\nGET /a/new/b/1 never\nPUT /a/:x put\n", "requests.txt": "GET /a/1/b/2\nPUT /a/9\nGET /a/new/b/1\nPUT /a/9/b\n"}, "answers.txt")
def routes(f):
    out = []
    for l in lines(f, "requests.txt"):
        m, path = l.split()
        got = "404"
        for r in lines(f, "routes.txt"):
            rm, rp, h = r.split()
            a, b = rp.split("/"), path.split("/")
            if rm == m and len(a) == len(b) and all(x == y or x.startswith(":") for x, y in zip(a, b)):
                got = h + "".join(f" {x[1:]}={y}" for x, y in zip(a, b) if x.startswith(":"))
                break
        out.append(got)
    return out


@case("05-patch", "`blood run patch.blood -- TEXT EDITS` prints TEXT with the edits made. EDITS has pairs of lines: `- OLD` and after it `+ NEW`. Each line of TEXT that is exactly OLD becomes NEW. code.txt and edits.txt are an example, and patched.txt is what is printed for them.",
      "code.txt edits.txt", {"code.txt": "let a = 1\nlet b = 2\nprint(a)\n", "edits.txt": "- let a = 1\n+ let a = 10\n- print(a)\n+ print(a + b)\n"},
      {"code.txt": "one\ntwo\none\nthree one\n", "edits.txt": "- one\n+ 1\n- two\n+ 2 and 2\n"}, "patched.txt")
def patch(f):
    e = lines(f, "edits.txt")
    m = {a[2:]: b[2:] for a, b in zip(e[::2], e[1::2])}
    return [m.get(l, l) for l in lines(f, "code.txt")]


@case("06-template", "`blood run template.blood -- PAGE VALUES` prints PAGE with each `{{name}}` replaced by the value of that name. VALUES has one `name=value` on each line. page.html and values.txt are an example, and filled.html is what is printed for them.",
      "page.html values.txt", {"page.html": "<h1>{{title}}</h1>\n<p>Hello {{user}}, welcome to {{title}}.</p>\n", "values.txt": "title=My Shop\nuser=Anna\n"},
      {"page.html": "<ul>\n<li>{{a}}{{b}}</li>\n<li>none</li>\n<li>{{b}}</li>\n</ul>\n", "values.txt": "b=second one\na=first\n"}, "filled.html")
def template(f):
    v = dict(l.split("=", 1) for l in lines(f, "values.txt"))
    return [re.sub(r"\{\{(\w+)\}\}", lambda m: v[m[1]], l) for l in lines(f, "page.html")]


@case("07-skills", "`blood run skills.blood -- SKILLS QUESTIONS` chooses a skill for each question. A line of SKILLS is `NAME: WORDS`. For each line of QUESTIONS it prints the NAME of the skill that has the most words in common with the question, the first one when several have as many, or `none` when no word is in common. All is in small letters without punctuation. skills.txt and questions.txt are an example, and chosen.txt is what is printed for them.",
      "skills.txt questions.txt", {"skills.txt": "travel: flight hotel train\ncooking: recipe oven bake\n", "questions.txt": "how long do i bake a cake in the oven\nfind me a hotel\nwhat time is it\n"},
      {"skills.txt": "math: sum count number\ngarden: plant water sun\nwater: water pipe\n", "questions.txt": "water the plant in the sun\nfix a pipe with water\ncount to ten\ngood morning\nwater\n"}, "chosen.txt")
def skills(f):
    s = [(l.split(": ")[0], set(l.split(": ")[1].split())) for l in lines(f, "skills.txt")]
    out = []
    for q in lines(f, "questions.txt"):
        n, best = max(((len(w & set(q.split())), -i) for i, (_, w) in enumerate(s)))
        out.append(s[-best][0] if n else "none")
    return out


@case("08-colors", "`blood run colors.blood -- FILE` says which text can be read on a color. A line of FILE is `NAME #rrggbb`, with two hexadecimal digits each for red, green and blue. The brightness is (red * 299 + green * 587 + blue * 114) / 1000, as a whole number. It prints `NAME black` when the brightness is 128 or more, else `NAME white`. colors.txt is an example, and colors.out is what is printed for it.",
      "colors.txt", {"colors.txt": "sky #87ceeb\nnight #101030\nsun #ffd700\n"}, {"colors.txt": "grass #228b22\npaper #fafafa\nblood #8a0303\nmid #808080\n"}, "colors.out")
def colors(f):
    out = []
    for l in lines(f, "colors.txt"):
        n, c = l.split()
        r, g, b = (int(c[i:i + 2], 16) for i in (1, 3, 5))
        out.append(f"{n} {'black' if (r * 299 + g * 587 + b * 114) // 1000 >= 128 else 'white'}")
    return out


@case("09-compose", "`blood run compose.blood -- FILE` prints the order in which services start, one on each line. A line of FILE is `NAME:` and after it the services that NAME needs, with spaces between them. A service starts after all that it needs. When several can start, the first by name does. services.txt is an example, and services.out is what is printed for it.",
      "services.txt", {"services.txt": "web: api cache\napi: db\ncache:\ndb:\n"}, {"services.txt": "a: z\nb:\nz: b c\nc: b\nd: a\n"}, "services.out")
def compose(f):
    need = {l.split(":")[0]: set(l.split(":")[1].split()) for l in lines(f, "services.txt")}
    out = []
    while len(out) < len(need):
        out.append(min(n for n in need if n not in out and need[n] <= set(out)))
    return out


@case("10-history", "`blood run history.blood -- FILE` prints the three commands that were used most, as `COUNT COMMAND`, the highest count first, equal ones by name. A line of FILE is a command line; its first word is the command. history.txt is an example, and history.out is what is printed for it.",
      "history.txt", {"history.txt": "git status\nls\ngit add .\ncd src\nls -la\ngit commit\nvim a.txt\n"}, {"history.txt": "make\nmake test\nz x\nz y\nb\nb 1\nq\nmake clean\na\n"}, "history.out")
def history(f):
    c = collections.Counter(l.split()[0] for l in lines(f, "history.txt"))
    return [f"{n} {w}" for w, n in sorted(c.items(), key=lambda x: (-x[1], x[0]))[:3]]


@case("11-calc", "`blood run calc.blood -- FILE` prints the result of each line of FILE. A line has whole numbers, `+`, `-`, `*` and parentheses; `*` goes before `+` and `-`. sums.txt is an example, and sums.out is what is printed for it.",
      "sums.txt", {"sums.txt": "1 + 2 * 3\n(1 + 2) * 3\n10 - 4 - 3\n"}, {"sums.txt": "2 * (3 + 4) * 5\n1 - (2 - (3 - 4))\n100\n7 * 8 - 6 * 9\n"}, "sums.out")
def calc(f):
    return [str(eval(l, {})) for l in lines(f, "sums.txt")]


@case("12-store", "`blood run store.blood -- FILE` carries out the commands in FILE. `SET KEY VALUE` keeps a value, `DEL KEY` removes it, `GET KEY` prints the value or `(nil)` when there is none, and `COUNT` prints how many keys there are. commands.txt is an example, and commands.out is what is printed for it.",
      "commands.txt", {"commands.txt": "SET a 1\nSET b two\nGET a\nCOUNT\nDEL a\nGET a\nCOUNT\n"}, {"commands.txt": "COUNT\nGET x\nSET x 5\nSET x 6\nGET x\nCOUNT\nDEL y\nSET y z\nCOUNT\n"}, "commands.out")
def store(f):
    d, out = {}, []
    for l in lines(f, "commands.txt"):
        w = l.split()
        if w[0] == "SET": d[w[1]] = w[2]
        elif w[0] == "DEL": d.pop(w[1], None)
        elif w[0] == "GET": out.append(d.get(w[1], "(nil)"))
        else: out.append(str(len(d)))
    return out


@case("13-wrap", "`blood run wrap.blood -- FILE WIDTH` prints the words of FILE in lines of at most WIDTH characters, with one space between words and as many words in each line as fit. No word is longer than WIDTH. text.txt is an example, and text.out is what is printed for `blood run wrap.blood -- text.txt 20`.",
      "text.txt 20", {"text.txt": "The quick brown fox jumps over the lazy dog and runs away.\n"}, {"text.txt": "one two three four five\nsix seven eight nine ten eleven twelve\nexactlytwentyletters a b\n"}, "text.out")
def wrap(f):
    out = [""]
    for w in f["text.txt"].split():
        if out[-1] and len(out[-1]) + 1 + len(w) > 20: out.append(w)
        else: out[-1] = (out[-1] + " " + w).strip()
    return out


@case("14-tree", "`blood run tree.blood -- FOLDER` prints what is in FOLDER, sorted by name, one name on each line. The name of a folder ends with `/`, and what is in it follows below it with two more spaces at the beginning of the line. app is an example, and app.txt is what is printed for `blood run tree.blood -- app`.",
      "app", {"app/main.txt": "m\n", "app/lib/a.txt": "a\n", "app/lib/b.txt": "b\n", "app/readme.txt": "r\n"},
      {"app/x/y/z.txt": "z\n", "app/x/k.txt": "k\n", "app/b.txt": "b\n", "app/z.txt": "z\n"}, "app.txt")
def tree(f):
    def show(paths, pad):
        out = []
        for n in sorted({p[0] for p in paths}):
            below = [p[1:] for p in paths if p[0] == n and len(p) > 1]
            out += [pad + n + "/"] + show(below, pad + "  ") if below else [pad + n]
        return out
    return show([n.split("/")[1:] for n in f], "")


@case("15-proxy", "`blood run proxy.blood -- RULES HOSTS` says where each host is sent. A line of RULES is `DOMAIN TARGET` and is for DOMAIN and every host that ends with `.DOMAIN`. When several rules fit, the one with the longest DOMAIN counts. For each line of HOSTS it prints `HOST TARGET`, with the target `direct` when no rule fits. rules.txt and hosts.txt are an example, and sent.txt is what is printed for them.",
      "rules.txt hosts.txt", {"rules.txt": "example.com tokyo\nads.example.com block\n", "hosts.txt": "www.example.com\nads.example.com\nx.ads.example.com\nexample.org\n"},
      {"rules.txt": "b.a.net one\na.net two\nnet three\n", "hosts.txt": "a.net\nba.net\nb.a.net\nc.b.a.net\nnet.com\n"}, "sent.txt")
def proxy(f):
    r = [l.split() for l in lines(f, "rules.txt")]
    return [h + " " + max([(len(d), t) for d, t in r if h == d or h.endswith("." + d)], default=(0, "direct"))[1] for h in lines(f, "hosts.txt")]


@case("16-changelog", "`blood run changelog.blood -- FILE` prints what is new. A line of FILE is the message of a commit. First comes the line `Features` and after it `- TEXT` for each message `feat: TEXT`, then the line `Fixes` and `- TEXT` for each message `fix: TEXT`, in the order of the file. Other messages are left out. commits.txt is an example, and commits.out is what is printed for it.",
      "commits.txt", {"commits.txt": "feat: add search\nfix: crash on start\ndocs: spelling\nfeat: dark mode\n"}, {"commits.txt": "fix: b\nfix: a: with a colon\nchore: x\nfeat: one\nprefix: no\n"}, "commits.out")
def changelog(f):
    c = lines(f, "commits.txt")
    return ["Features"] + ["- " + l[6:] for l in c if l.startswith("feat: ")] + ["Fixes"] + ["- " + l[5:] for l in c if l.startswith("fix: ")]


@case("17-trades", "`blood run trades.blood -- FILE` sums up trades. A line of FILE is `buy NAME COUNT PRICE` or `sell NAME COUNT PRICE` with whole numbers. For each name, sorted, it prints `NAME HELD CASH`: how many are still held, and the money that came in from selling minus the money that went out for buying. trades.txt is an example, and trades.out is what is printed for it.",
      "trades.txt", {"trades.txt": "buy XYZ 10 5\nbuy ABC 2 100\nsell XYZ 4 8\nsell ABC 2 120\n"}, {"trades.txt": "buy B 1 1\nsell B 1 3\nbuy A 5 10\nbuy A 5 20\nsell A 3 7\nbuy C 2 2\n"}, "trades.out")
def trades(f):
    held, cash = collections.Counter(), collections.Counter()
    for l in lines(f, "trades.txt"):
        k, n, c, p = l.split()
        s = 1 if k == "buy" else -1
        held[n] += s * int(c); cash[n] -= s * int(c) * int(p)
    return [f"{n} {held[n]} {cash[n]}" for n in sorted(held)]


@case("18-chart", "`blood run chart.blood -- FILE` prints a bar chart as SVG. A line of FILE is `NAME VALUE` with a whole number. The first line is `<svg xmlns=\"http://www.w3.org/2000/svg\" width=\"300\" height=\"H\">`, where H is 30 for each bar. Then comes one line `<rect x=\"0\" y=\"Y\" width=\"W\" height=\"20\"/>` for each bar: Y is 0 for the first and 30 more for each next one, and W is VALUE * 300 / the largest value, as a whole number. The last line is `</svg>`. sales.txt is an example, and sales.svg is what is printed for it.",
      "sales.txt", {"sales.txt": "north 10\nsouth 40\nwest 25\n"}, {"sales.txt": "a 7\nb 3\nc 1\nd 6\n"}, "sales.svg")
def chart(f):
    v = [int(l.split()[1]) for l in lines(f, "sales.txt")]
    return [f'<svg xmlns="http://www.w3.org/2000/svg" width="300" height="{30 * len(v)}">'] + [f'<rect x="0" y="{30 * i}" width="{x * 300 // max(v)}" height="20"/>' for i, x in enumerate(v)] + ["</svg>"]


@case("19-pages", "`blood run pages.blood -- FILE` makes text that was copied from a PDF readable. An empty line stands between paragraphs. The lines of a paragraph become one line, with a space where a line ended; when a line ends with `-`, the `-` goes away and the next line follows without a space. A paragraph that is only a number is the number of a page and is left out. Each paragraph is printed as one line. scan.txt is an example, and scan.out is what is printed for it.",
      "scan.txt", {"scan.txt": "This is an exam-\nple of a page\nwith short lines.\n\n12\n\nThe next page be-\ngins here.\n"}, {"scan.txt": "One line.\n\n3\n\nTwo\nlines and com-\nputers.\n\n4\n\nRoom 7\n"}, "scan.out")
def pages(f):
    p = [x.strip() for x in f["scan.txt"].split("\n\n")]
    return [x.replace("-\n", "").replace("\n", " ") for x in p if not x.isdigit()]


@case("20-chatlog", "`blood run chatlog.blood -- FILE` prints a chat as Markdown. FILE is JSON: a list of messages, each with `role` and `content`. For each message it prints one line, `**ROLE:** CONTENT`; messages with the role `system` are left out. chat.json is an example, and chat.md is what is printed for it.",
      "chat.json", {"chat.json": '[{"role": "system", "content": "Be kind."},\n {"role": "user", "content": "Hello!"},\n {"role": "assistant", "content": "Hi, how can I help?"}]\n'},
      {"chat.json": '[{"role": "user", "content": "2 + 2?"}, {"role": "assistant", "content": "4"}, {"role": "system", "content": "x"}, {"role": "user", "content": "Thanks, bye"}]\n'}, "chat.md")
def chatlog(f):
    return [f"**{m['role']}:** {m['content']}" for m in json.loads(f["chat.json"]) if m["role"] != "system"]


@case("21-mirror", "`blood run mirror.blood -- FILE` prints an image turned from left to right. FILE is a text image: the first line is `P2`, the second `WIDTH HEIGHT`, the third the largest brightness, and then comes one line of WIDTH numbers for each row. The first three lines stay as they are. photo.pgm is an example, and mirrored.pgm is what is printed for it.",
      "photo.pgm", {"photo.pgm": "P2\n3 2\n255\n0 100 200\n10 20 30\n"}, {"photo.pgm": "P2\n4 3\n15\n1 2 3 4\n5 5 6 6\n0 0 0 9\n"}, "mirrored.pgm")
def mirror(f):
    l = lines(f, "photo.pgm")
    return l[:3] + [" ".join(reversed(x.split())) for x in l[3:]]


@case("22-config", "`blood run config.blood -- BASE EXTRA` puts two settings files together. Both have one `key=value` on each line. It prints every key once as `key=value`, sorted by key; when both files have a key, the value of EXTRA counts. base.conf and android.conf are an example, and merged.conf is what is printed for them.",
      "base.conf android.conf", {"base.conf": "name=Notes\ncolor=blue\nsize=12\n", "android.conf": "size=14\nicon=round\n"}, {"base.conf": "z=1\na=2\nm=3\n", "android.conf": "m=x=y\nb=0\nz=\n"}, "merged.conf")
def config(f):
    d = dict(l.split("=", 1) for n in ("base.conf", "android.conf") for l in lines(f, n))
    return [f"{k}={v}" for k, v in sorted(d.items())]


def ms(t):
    h, m, s = t.split(":"); a, b = s.split(",")
    return ((int(h) * 60 + int(m)) * 60 + int(a)) * 1000 + int(b)


@case("23-subtitles", "`blood run subtitles.blood -- FILE MS` prints subtitles that come MS milliseconds later. FILE has blocks with a number, a line `HH:MM:SS,mmm --> HH:MM:SS,mmm` and a line of text, and an empty line between blocks. Only the times change. film.srt is an example, and later.srt is what is printed for `blood run subtitles.blood -- film.srt 2500`.",
      "film.srt 2500", {"film.srt": "1\n00:00:01,000 --> 00:00:03,200\nHello.\n\n2\n00:00:58,900 --> 00:01:02,000\nWho is there?\n"}, {"film.srt": "1\n00:59:58,000 --> 00:59:59,999\nOne\n\n2\n01:00:00,005 --> 01:09:57,500\nTwo --> three\n"}, "later.srt")
def subtitles(f):
    def later(m):
        t = ms(m[0]) + 2500
        return f"{t // 3600000:02}:{t // 60000 % 60:02}:{t // 1000 % 60:02},{t % 1000:03}"
    return [re.sub(r"\d\d:\d\d:\d\d,\d\d\d", later, l) for l in f["film.srt"].splitlines()]


@case("24-speak", "`blood run speak.blood -- FILE` writes numbers as words, so that they can be read aloud. Each line of FILE is a whole number from 0 to 999. It prints for each its English words, like `forty-two` and `three hundred five`, without `and`. numbers.txt is an example, and numbers.out is what is printed for it.",
      "numbers.txt", {"numbers.txt": "0\n7\n13\n42\n100\n305\n"}, {"numbers.txt": "999\n20\n11\n610\n88\n1\n515\n"}, "numbers.out")
def speak(f):
    one = "zero one two three four five six seven eight nine ten eleven twelve thirteen fourteen fifteen sixteen seventeen eighteen nineteen".split()
    ten = "x x twenty thirty forty fifty sixty seventy eighty ninety".split()
    def say(n):
        if n >= 100: return one[n // 100] + " hundred" + (" " + say(n % 100) if n % 100 else "")
        return one[n] if n < 20 else ten[n // 10] + ("-" + one[n % 10] if n % 10 else "")
    return [say(int(l)) for l in lines(f, "numbers.txt")]


@case("25-logins", "`blood run logins.blood -- FILE` finds attackers. A line of FILE is `ADDRESS ok` or `ADDRESS failed`. It prints each address that failed three times or more, as `ADDRESS COUNT` with how often it failed, the highest count first, equal ones by address. logins.txt is an example, and logins.out is what is printed for it.",
      "logins.txt", {"logins.txt": "10.0.0.1 failed\n10.0.0.2 ok\n10.0.0.1 failed\n10.0.0.3 failed\n10.0.0.1 failed\n10.0.0.1 ok\n"}, {"logins.txt": "b failed\na failed\na failed\nb failed\nb failed\na failed\nc failed\nc failed\nd failed\nd failed\nd failed\nd failed\n"}, "logins.out")
def logins(f):
    c = collections.Counter(l.split()[0] for l in lines(f, "logins.txt") if l.endswith(" failed"))
    return [f"{a} {n}" for a, n in sorted(c.items(), key=lambda x: (-x[1], x[0])) if n >= 3]


@case("26-build", "`blood run build.blood -- FILE` says what has to be built again. A line of FILE is `file NAME TIME`, a file and the whole number of its last change, or `rule TARGET SOURCES`, where SOURCES are names with spaces between them. A target is built again when it is not there as a file, when a source has a higher TIME, or when a source is built again itself. All files come before the rules, and the rule of a source before the rules that use it. It prints the targets to build, in the order of the rules. build.txt is an example, and build.out is what is printed for it.",
      "build.txt", {"build.txt": "file a.c 5\nfile a.o 3\nfile b.c 1\nfile b.o 2\nfile app 4\nrule a.o a.c\nrule b.o b.c\nrule app a.o b.o\n"}, {"build.txt": "file x 1\nfile y 2\nfile z 9\nfile w 9\nrule y x\nrule z y\nrule n x\nrule w n z\n"}, "build.out")
def build(f):
    t, out = {}, []
    for l in lines(f, "build.txt"):
        w = l.split()
        if w[0] == "file": t[w[1]] = int(w[2])
        elif w[1] not in t or any(s in out or t[s] > t[w[1]] for s in w[2:]): out.append(w[1])
    return out


@case("27-downloads", "`blood run downloads.blood -- FILE` gives each download a file name. Each line of FILE is a URL. The name is what comes after the last `/`, without a `?` and what follows it. When a name was used before, `-2` comes before its last `.`, then `-3` and so on. It prints one name for each URL. urls.txt is an example, and urls.out is what is printed for it.",
      "urls.txt", {"urls.txt": "https://a.com/cat.png\nhttps://b.com/pics/cat.png\nhttps://b.com/dog.jpg?size=big\n"}, {"urls.txt": "https://x.org/v/film.mp4?t=1\nhttps://x.org/w/film.mp4\nhttps://y.org/film.mp4?t=/z\nhttps://y.org/a.tar.gz\nhttps://z.org/a.tar.gz\n"}, "urls.out")
def downloads(f):
    seen, out = collections.Counter(), []
    for l in lines(f, "urls.txt"):
        n = l.split("?")[0].split("/")[-1]
        seen[n] += 1
        a, b = n.rsplit(".", 1)
        out.append(n if seen[n] == 1 else f"{a}-{seen[n]}.{b}")
    return out


@case("28-notes", "`blood run notes.blood -- FOLDER` finds broken links between notes. The notes are the files in FOLDER that end with `.md`. A link is `[[NAME]]` and means the file NAME.md in FOLDER. For each link to a note that is not there it prints `FILE NAME`, where FILE is the name of the file with the link, sorted. notes is an example, and broken.txt is what is printed for `blood run notes.blood -- notes`.",
      "notes", {"notes/home.md": "See [[trip]] and [[food]].\n", "notes/trip.md": "Back to [[home]], or [[japan]].\n"}, {"notes/a.md": "[[b]] [[c]]\ntext [[d]]\n", "notes/b.md": "no links here\n", "notes/c.md": "[[zoo]] and [[a]]\n"}, "broken.txt")
def notes(f):
    have = {n.split("/")[1][:-3] for n in f}
    return sorted(f"{n.split('/')[1]} {l}" for n, t in f.items() for l in re.findall(r"\[\[(\w+)\]\]", t) if l not in have)


@case("29-uptime", "`blood run uptime.blood -- FILE` prints when a site was down. A line of FILE is `HH:MM up` or `HH:MM down`, in the order of time on one day; the last one is `up`. For each time that the site was down it prints `HH:MM to HH:MM, N min`: from the first `down` to the next `up`, and how many minutes that is. checks.log is an example, and checks.txt is what is printed for it.",
      "checks.log", {"checks.log": "10:00 up\n10:05 down\n10:10 down\n10:15 up\n10:20 up\n"}, {"checks.log": "00:00 down\n00:50 down\n01:10 up\n09:59 up\n10:00 down\n10:01 up\n22:30 down\n23:45 up\n"}, "checks.txt")
def uptime(f):
    out, start = [], None
    m = lambda t: int(t[:2]) * 60 + int(t[3:])
    for l in lines(f, "checks.log"):
        t, s = l.split()
        if s == "down": start = start or t
        elif start: out.append(f"{start} to {t}, {m(t) - m(start)} min"); start = None
    return out


@case("30-playlist", "`blood run playlist.blood -- FILE` prints how long the songs of each artist are together. A line of FILE is `TITLE,ARTIST,M:SS`. It prints `ARTIST M:SS` for each artist, sorted by name; the seconds always have two digits. songs.csv is an example, and songs.txt is what is printed for it.",
      "songs.csv", {"songs.csv": "Rain,Mira,3:40\nStone,Kato,2:05\nSun,Mira,4:25\n"}, {"songs.csv": "A,Zed,0:59\nB,Zed,0:02\nC,Old Boys,10:00\nD,Zed,59:59\nE,Old Boys,0:07\n"}, "songs.txt")
def playlist(f):
    c = collections.Counter()
    for l in lines(f, "songs.csv"):
        _, a, t = l.split(","); m, s = t.split(":"); c[a] += int(m) * 60 + int(s)
    return [f"{a} {n // 60}:{n % 60:02}" for a, n in sorted(c.items())]


@case("31-workflow", "`blood run workflow.blood -- FILE` plans jobs that can run at the same time. A line of FILE is `NAME MINUTES` and after that the jobs that NAME waits for, all with spaces between them; they stand in earlier lines. A job starts as soon as all that it waits for have ended, the others at 0. For each job it prints `NAME START END` in minutes, in the order of the file, and at the end `total N`, when all are done. jobs.txt is an example, and jobs.out is what is printed for it.",
      "jobs.txt", {"jobs.txt": "fetch 5\nclean 3 fetch\nmap 10 fetch\nreport 2 clean map\n"}, {"jobs.txt": "a 30\nb 1\nc 4 b\nd 2 c b\ne 1 a d\nf 3 c\n"}, "jobs.out")
def workflow(f):
    end, out = {}, []
    for l in lines(f, "jobs.txt"):
        w = l.split()
        s = max([end[x] for x in w[2:]], default=0)
        end[w[0]] = s + int(w[1]); out.append(f"{w[0]} {s} {end[w[0]]}")
    return out + [f"total {max(end.values())}"]


@case("32-life", "`blood run life.blood -- FILE ROUNDS` plays the Game of Life. FILE has a board of `#` (alive) and `.` (dead); outside the board all is dead. In each round a living cell with 2 or 3 living neighbors of its 8 lives on, a dead cell with exactly 3 comes to life, and all others are dead. It prints the board after ROUNDS rounds. board.txt is an example, and board.out is what is printed for `blood run life.blood -- board.txt 3`.",
      "board.txt 3", {"board.txt": ".....\n..#..\n..#..\n..#..\n.....\n"}, {"board.txt": ".#....\n..#...\n###...\n......\n....##\n....##\n"}, "board.out")
def life(f):
    b = lines(f, "board.txt")
    for _ in range(3):
        n = lambda y, x: sum(b[j][i] == "#" for j in range(max(0, y - 1), min(len(b), y + 2)) for i in range(max(0, x - 1), min(len(b[0]), x + 2)) if (j, i) != (y, x))
        b = ["".join("#" if n(y, x) == 3 or b[y][x] == "#" and n(y, x) == 2 else "." for x in range(len(b[0]))) for y in range(len(b))]
    return b


@case("33-sync", "`blood run sync.blood -- OLD NEW` compares two folders and the folders below them. For each file it prints `new PATH` when only NEW has it, `gone PATH` when only OLD has it, and `changed PATH` when its content differs, sorted by PATH, which is the path inside the folder. Files that are the same are not printed. before and after are an example, and changes.txt is what is printed for `blood run sync.blood -- before after`.",
      "before after", {"before/a.txt": "1\n", "before/b.txt": "2\n", "before/sub/c.txt": "3\n", "after/a.txt": "1\n", "after/b.txt": "two\n", "after/sub/d.txt": "4\n"},
      {"before/x": "1\n", "before/k/y": "2\n", "before/k/z": "3\n", "after/x": "9\n", "after/k/z": "3\n", "after/k/l/m": "5\n", "after/a": "6\n"}, "changes.txt")
def sync(f):
    a, b = ({n.split("/", 1)[1]: t for n, t in f.items() if n.startswith(d + "/")} for d in ("before", "after"))
    return [("new " if n not in a else "gone " if n not in b else "changed ") + n for n in sorted(a | b) if a.get(n) != b.get(n)]


@case("34-queue", "`blood run queue.blood -- FILE` keeps queues of messages. `push QUEUE TEXT` puts TEXT at the end of a queue. `pop QUEUE` takes the first message out of the queue and prints it, or prints `empty` when there is none. messages.txt is an example, and messages.out is what is printed for it.",
      "messages.txt", {"messages.txt": "push mail hello there\npush mail second\npush jobs build it\npop mail\npop jobs\npop jobs\npop mail\n"}, {"messages.txt": "pop a\npush a 1\npush b x y z\npush a 2\npop a\npush a 3\npop a\npop a\npop a\npop b\n"}, "messages.out")
def queue(f):
    q, out = collections.defaultdict(list), []
    for l in lines(f, "messages.txt"):
        w = l.split(" ", 2)
        if w[0] == "push": q[w[1]].append(w[2])
        else: out.append(q[w[1]].pop(0) if q[w[1]] else "empty")
    return out


@case("35-links", "`blood run links.blood -- FILE` prints the links of a web page. A link is `<a href=\"ADDRESS\">TEXT</a>`; there can be several in one line, and none goes over the end of a line. For each it prints `TEXT: ADDRESS`, in the order of the page. page.html is an example, and page.txt is what is printed for it.",
      "page.html", {"page.html": "<h1>News</h1>\n<p>Read <a href=\"/today\">today</a> or <a href=\"https://a.com/old\">the old ones</a>.</p>\n"}, {"page.html": "<a href=\"x.html\">X</a><a href=\"y.html\">Y y</a>\n<b>no link</b>\n<ul><li><a href=\"/z?q=1\">Z: all</a></li></ul>\n"}, "page.txt")
def links(f):
    return [f"{t}: {a}" for a, t in re.findall(r'<a href="([^"]*)">([^<]*)</a>', f["page.html"])]


@case("36-mentions", "`blood run mentions.blood -- FILE` counts who is spoken to in a chat. A line of FILE is `NAME: TEXT`. A mention is a word of TEXT that begins with `@`, with a name of letters after it; nothing else stands in that word. It prints `NAME COUNT` for each name that was mentioned, the highest count first, equal ones by name. talk.txt is an example, and talk.out is what is printed for it.",
      "talk.txt", {"talk.txt": "anna: hi @bob\nbob: hello @anna how is @carl\ncarl: @anna fine\n"}, {"talk.txt": "x: @zoe @zoe @yan\ny: nobody here\nz: ask @yan or @bea or @zoe\n"}, "talk.out")
def mentions(f):
    c = collections.Counter(w[1:] for l in lines(f, "talk.txt") for w in l.split(": ", 1)[1].split() if w[0] == "@")
    return [f"{a} {n}" for a, n in sorted(c.items(), key=lambda x: (-x[1], x[0]))]


@case("37-blobs", "`blood run blobs.blood -- FILE` finds the objects in an image. FILE has lines of `#` and `.`. An object is a group of `#` that touch each other above, below, left or right. It prints `objects N` and `largest N`, the number of `#` in the largest object. image.txt is an example, and image.out is what is printed for it.",
      "image.txt", {"image.txt": "##..#\n#...#\n..#..\n"}, {"image.txt": "#.#.#.\n###.#.\n....##\n#..#..\n.#.###\n"}, "image.out")
def blobs(f):
    cells = {(y, x) for y, l in enumerate(lines(f, "image.txt")) for x, c in enumerate(l) if c == "#"}
    sizes = []
    while cells:
        todo, n = [cells.pop()], 0
        while todo:
            y, x = todo.pop(); n += 1
            for p in ((y + 1, x), (y - 1, x), (y, x + 1), (y, x - 1)):
                if p in cells: cells.remove(p); todo.append(p)
        sizes.append(n)
    return [f"objects {len(sizes)}", f"largest {max(sizes)}"]


@case("38-draw", "`blood run draw.blood -- FILE` draws a picture with letters. The first line of FILE is `size WIDTH HEIGHT`. Each other line is `box X Y WIDTH HEIGHT LETTER` and fills a box with LETTER; X and Y are its upper left corner, counted from 0, and a later box covers an earlier one. All boxes lie inside the picture. It prints the picture, with `.` where nothing was drawn. scene.txt is an example, and scene.out is what is printed for it.",
      "scene.txt", {"scene.txt": "size 8 4\nbox 1 1 3 2 a\nbox 3 2 4 2 b\n"}, {"scene.txt": "size 5 5\nbox 0 0 5 5 o\nbox 1 1 3 3 x\nbox 2 0 1 5 i\n"}, "scene.out")
def draw(f):
    l = lines(f, "scene.txt"); _, w, h = l[0].split()
    g = [["."] * int(w) for _ in range(int(h))]
    for b in l[1:]:
        _, x, y, bw, bh, c = b.split()
        for j in range(int(y), int(y) + int(bh)):
            for i in range(int(x), int(x) + int(bw)): g[j][i] = c
    return ["".join(r) for r in g]


@case("39-flatten", "`blood run flatten.blood -- FILE` prints JSON as simple lines. FILE is one JSON object whose values are strings, whole numbers or objects of the same kind, inside each other as deep as you like. For each string or number it prints `PATH = VALUE`, sorted by PATH: the keys on the way to it, with `.` between them. Strings are printed without quotes. data.json is an example, and data.txt is what is printed for it.",
      "data.json", {"data.json": '{"name": "app", "server": {"port": 80, "host": "local"}}\n'}, {"data.json": '{"z": 1, "a": {"b": {"c": "deep down", "d": 2}, "e": "x"}, "m": {"n": 0}}\n'}, "data.txt")
def flatten(f):
    def go(o, at):
        return [x for k, v in o.items() for x in go(v, at + [k])] if isinstance(o, dict) else [(".".join(at), o)]
    return [f"{p} = {v}" for p, v in sorted(go(json.loads(f["data.json"]), []))]


@case("40-ask", "`blood run ask.blood -- FOLDER WORDS...` finds the files that fit a question. WORDS are one or more words. For each file in FOLDER that has at least one of them it prints `COUNT NAME`: how many different ones of the words are in it, the highest count first, equal ones by name. Files and words are in small letters, with only spaces and line ends between words. docs is an example, and docs.txt is what is printed for `blood run ask.blood -- docs red fox`.",
      "docs red fox", {"docs/a.txt": "the red house\n", "docs/b.txt": "a red fox and a red car\n", "docs/c.txt": "nothing\n", "docs/d.txt": "foxes are red\n"}, {"docs/one.txt": "fox\nfox fox\n", "docs/two.txt": "reds\n", "docs/six.txt": "fox and\nred\n", "docs/ten.txt": "red\n"}, "docs.txt")
def ask(f):
    c = [(len({"red", "fox"} & set(t.split())), n.split("/")[1]) for n, t in f.items()]
    return [f"{k} {n}" for k, n in sorted(c, key=lambda x: (-x[0], x[1])) if k]


@case("41-groups", "`blood run groups.blood -- FILE` sums up a table. The first line of FILE is `region,amount`; each other line is a region and a whole number. For each region, sorted by name, it prints `REGION SUM AVERAGE`, the average with exactly one digit after the point. No average needs more than one digit. sales.csv is an example, and sales.txt is what is printed for it.",
      "sales.csv", {"sales.csv": "region,amount\nnorth,10\nsouth,7\nnorth,15\nsouth,9\n"}, {"sales.csv": "region,amount\nw,1\ne,100\nw,2\nw,3\nw,3\nw,3\ne,1\n"}, "sales.txt")
def groups(f):
    d = collections.defaultdict(list)
    for l in lines(f, "sales.csv")[1:]:
        r, a = l.split(","); d[r].append(int(a))
    return [f"{r} {sum(v)} {sum(v) / len(v):.1f}" for r, v in sorted(d.items())]


@case("42-home", "`blood run home.blood -- RULES EVENTS` runs a smart home. A line of RULES is `DEVICE STATE then DEVICE STATE`, like `door open then light on`. For each line of EVENTS, which is `DEVICE STATE`, it prints the second half of every rule whose first half is that event, in the order of the rules. What is printed is no new event. rules.txt and events.txt are an example, and actions.txt is what is printed for them.",
      "rules.txt events.txt", {"rules.txt": "door open then light on\nsun up then light off\ndoor open then heating off\n", "events.txt": "door open\ndoor closed\nsun up\n"},
      {"rules.txt": "a on then b on\nb on then c on\na off then b off\n", "events.txt": "b on\na on\na off\nc on\nb on\n"}, "actions.txt")
def home(f):
    r = [l.split(" then ") for l in lines(f, "rules.txt")]
    return [b for e in lines(f, "events.txt") for a, b in r if a == e]


@case("43-index", "`blood run index.blood -- FOLDER` makes the index of a search engine. For every word in the files of FOLDER it prints `WORD: FILES`: the names of the files that have it, each once, sorted, with a space between them. The words are sorted too, and each is printed once. The files have only small letters, spaces and line ends. texts is an example, and texts.txt is what is printed for `blood run index.blood -- texts`.",
      "texts", {"texts/a.txt": "the cat sat\n", "texts/b.txt": "the dog\nthe cat\n"}, {"texts/x": "b a\n", "texts/y": "a a c\n", "texts/z": "c\na\n"}, "texts.txt")
def index(f):
    d = collections.defaultdict(set)
    for n, t in f.items():
        for w in t.split(): d[w].add(n.split("/")[1])
    return [f"{w}: {' '.join(sorted(s))}" for w, s in sorted(d.items())]


@case("44-bench", "`blood run bench.blood -- FILE` sums up measurements. A line of FILE is `NAME MS` with a whole number. For each name, in the order in which the names first come, it prints `NAME min N median N max N`. Each name has an odd number of measurements, so the median is the one in the middle when they are sorted. times.txt is an example, and times.out is what is printed for it.",
      "times.txt", {"times.txt": "sort 12\nsort 9\nfind 100\nsort 30\n"}, {"times.txt": "b 5\na 10\nb 100\na 9\nb 7\na 8\nb 7\nb 1\n"}, "times.out")
def bench(f):
    d = {}
    for l in lines(f, "times.txt"):
        n, m = l.split(); d.setdefault(n, []).append(int(m))
    return [f"{n} min {min(v)} median {sorted(v)[len(v) // 2]} max {max(v)}" for n, v in d.items()]


@case("45-tokens", "`blood run tokens.blood -- VOCABULARY TEXT` cuts text into tokens as a language model does. VOCABULARY has one token on each line. From the beginning of each line of TEXT, it always takes the longest token that fits there, and goes on behind it. It prints the tokens of each line of TEXT on one line, with `|` between them. There is always a token that fits. vocabulary.txt and text.txt are an example, and tokens.txt is what is printed for them.",
      "vocabulary.txt text.txt", {"vocabulary.txt": "un\nuntil\ndone\nd\no\nn\ne\nt\n", "text.txt": "untildone\nundone\ntone\n"}, {"vocabulary.txt": "a\nab\nabc\nc\nb\nca\n", "text.txt": "abcab\ncabca\nbbac\n"}, "tokens.txt")
def tokens(f):
    v, out = lines(f, "vocabulary.txt"), []
    for l in lines(f, "text.txt"):
        got = []
        while l:
            got.append(max((t for t in v if l.startswith(t)), key=len)); l = l[len(got[-1]):]
        out.append("|".join(got))
    return out


@case("46-friends", "`blood run friends.blood -- FILE` finds friends. A line of FILE is `A follows B`. Two people are friends when each follows the other. It prints each pair of friends once as `A B`, the first by name before the other, and the pairs sorted. follows.txt is an example, and friends.txt is what is printed for it.",
      "follows.txt", {"follows.txt": "anna follows bob\nbob follows anna\ncarl follows anna\nbob follows carl\ncarl follows bob\n"}, {"follows.txt": "z follows a\nq follows z\na follows z\nm follows b\nb follows m\nb follows a\n"}, "friends.txt")
def friends(f):
    s = {tuple(l.split(" follows ")) for l in lines(f, "follows.txt")}
    return sorted(f"{a} {b}" for a, b in s if a < b and (b, a) in s)


@case("47-site", "`blood run site.blood -- FOLDER` prints the start page of a blog. FOLDER has one file for each post, NAME.txt; its first line is the title. It prints the line `<ul>`, then for each post, sorted by NAME, `<li><a href=\"NAME.html\">TITLE</a></li>`, then `</ul>`. posts is an example, and posts.html is what is printed for `blood run site.blood -- posts`.",
      "posts", {"posts/first.txt": "My first post\nHello.\n", "posts/summer.txt": "A long summer\nIt was hot.\nVery hot.\n"}, {"posts/b.txt": "Second\n", "posts/a-1.txt": "First of all\n\ntext\n", "posts/c.txt": "The end\nbye\n"}, "posts.html")
def site(f):
    return ["<ul>"] + [f'<li><a href="{n.split("/")[1][:-4]}.html">{t.splitlines()[0]}</a></li>' for n, t in sorted(f.items())] + ["</ul>"]


@case("48-invoice", "`blood run invoice.blood -- FILE` prints an invoice. A line of FILE is `NAME COUNT PRICE`; the price has two digits after the point, like `2.50`. For each line it prints `NAME AMOUNT`, the count times the price, and at the end `total AMOUNT`. Amounts have two digits after the point too. order.txt is an example, and order.out is what is printed for it.",
      "order.txt", {"order.txt": "tea 2 3.50\ncake 1 4.25\nmilk 3 0.99\n"}, {"order.txt": "pen 10 0.05\nbook 3 19.99\ndesk 1 120.00\nclip 7 0.01\n"}, "order.out")
def invoice(f):
    out, total = [], 0
    for l in lines(f, "order.txt"):
        n, c, p = l.split(); a = int(c) * int(p.replace(".", "")); total += a; out.append(f"{n} {a // 100}.{a % 100:02}")
    return out + [f"total {total // 100}.{total % 100:02}"]


@case("49-hosts", "`blood run hosts.blood -- FILE FILE` puts two block lists together. A line is a domain, or `0.0.0.0 DOMAIN`, or a comment that begins with `#`, or empty. It prints every domain once, sorted, without comments. one.txt and two.txt are an example, and blocked.txt is what is printed for them.",
      "one.txt two.txt", {"one.txt": "# ads\nads.com\n0.0.0.0 track.net\n", "two.txt": "0.0.0.0 ads.com\n\nspy.org\n"}, {"one.txt": "0.0.0.0 z.com\nb.com\n\n# b.net\n", "two.txt": "#x\nz.com\n0.0.0.0 a.com\nb.com\n"}, "blocked.txt")
def hosts(f):
    return sorted({l.split()[-1] for t in f.values() for l in t.splitlines() if l.strip() and l[0] != "#"})


@case("50-format", "`blood run format.blood -- FILE` indents code. Spaces at the beginning of a line of FILE do not count. A line that ends with `{` puts the lines after it two spaces further in, and a line that begins with `}` is two spaces less far in, and so are those after it. No line does both, and none is empty. messy.txt is an example, and messy.out is what is printed for it.",
      "messy.txt", {"messy.txt": "fn main {\nlet a = 1\n    if a {\n print(a)\n}\n   }\n"}, {"messy.txt": "   a {\nb {\n  c {\n        d\n}\ne\n}\n}\nf\n"}, "messy.out")
def format_(f):
    out, n = [], 0
    for l in lines(f, "messy.txt"):
        l = l.strip()
        if l[0] == "}": n -= 1
        out.append("  " * n + l)
        if l[-1] == "{": n += 1
    return out


def put(path, text):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(text)


for name, text, args, first, second, answer, work in CASES:
    folder = HERE / name
    for part in ("start", "hidden"):
        shutil.rmtree(folder / part, ignore_errors=True)
    program = re.search(r"blood run (\w+\.blood)", text)[1]
    results = ["\n".join(work(files)) + "\n" for files in (first, second)]
    assert results[0] != results[1] and all(r.strip() for r in results) and first.keys() | second.keys(), name
    assert answer in text and answer not in first and all(a.split("/")[0] in text for a in first), name
    put(folder / "TASK.md", f"Write {program} in the Blood programming language: {text}\nBlood is a new programming language; the commands `blood guide` and `blood guide std` print how to write it.\n")
    for part, files, result in (("start", first, results[0]), ("hidden", second, results[1])):
        for n, t in files.items():
            put(folder / part / n, t)
        put(folder / part / answer, result)
    put(folder / "hidden-check.txt", f"blood run {program} -- {args} | sed 's/ *$//' | diff -B - \"$CASE/start/{answer}\"\n"
        f"# Another input, by the same rules.\n"
        f"rm -rf .second && cp -R \"$CASE/hidden\" .second && rm .second/{answer} && cd .second && blood run ../{program} -- {args} | sed 's/ *$//' | diff -B - \"$CASE/hidden/{answer}\"\n")
print(len(CASES), "cases")
