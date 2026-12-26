"""Writes rules.json: what the rules of worker.py answer, for rules_test.go. Run it here: python3 rules.py"""
import json
import random
import sys
import tempfile
from pathlib import Path
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parents[3]))
from untildone import worker as w  # noqa: E402
from untildone.workspace import Workspace  # noqa: E402

random.seed(11)
FILES = {"a.txt": "a\n", "old.txt": "x", "empty.txt": "", "src/main.py": "print(1)\n", "old/final.txt": "f", "photos/x.jpg": "j", "überblick.txt": "ü", "notes": "n", "TASK.md": "t"}
FOLDERS = ["out", "photos/new"]
STEPS = """Delete old.txt|Delete a.txt and old.txt|Remove the file a.txt, old.txt, and empty.txt.|Remove the function x from main.py|Remove a.txt from list.md|Never delete a.txt|Do not ever remove a.txt|Don't delete old.txt
remove the folder old|Remove the empty folder out/|Delete the directory that holds photos|Move the .jpg files into photos|Move old/final.txt to final.txt|Rename get_px in shop.py and main.py|Rename a.txt to b.txt|Clean up the folder out
Tidy the notes|Sort photos by date|Move everything from old to new|Get rid of the .tmp files|Write überblick.txt and delete a.txt|Create a new folder called results|Make a folder named out/data and copy a.txt there|Create an empty file x.log
Write demo.py using src/main.py|Make a new directory for the photos|Put the pictures in the folder named "pics"|Create an empty new folder `x-y`|Erase the old files a.txt,old.txt|Without deleting a.txt write b.txt|Delete ./a.txt|remove .bashrc
Write README.md, e.g. with an example|Write a page index.html with style.css|Rename the .JPEG files to .jpg|DELETE OLD.TXT|Deleting old files: a.txt|Remove the debug line from app.ini|Move final.txt into old|purge the logs folder""".replace("\n", "|").split("|")
NAMES = ["a.txt", "old.txt", "old/final.txt", "final.txt", "photos/x.jpg", "photos", "out", "out/", "notes", "src/main.py", "./a.txt", "/abs/old.txt", ".bashrc", "x.tmp", "überblick.txt", "src/../a.txt", "a.", "shop.py", "old", "empty.txt", "x.JPG"]
CHECKS = """test ! -e old.txt|! test -f a.txt|[ ! -e 'old.txt' ] && test -s b.txt|! [ -d old ]|! ls a.txt|! cat nothing.txt|test -e a.txt|test ! -e ./src/main.py; ! stat photos|(test ! -e "a.txt")|test ! -r a.txt
python3 main.py | grep -q 42|cat a.txt | grep x && ls src | grep main|echo 'a | grep b' | grep c|! python3 x.py | grep -q y || false | grep z|a=1; echo "x; y" | grep x|grep -q x a.txt|ls|grep a|python3 -c 'print("|")' | grep '|'
( cat a.txt | grep a ) | grep b|cat a.txt | grep a; cat a.txt | grep b|test ! -e TASK.md""".replace("\n", "|").split("|") + ["ls|grep a", "python3 -c 'print(\"|\")' | grep '|'", "python3 main.py | grep -q 42", "cat a.txt | grep x && ls src | grep main", "echo 'a | grep b' | grep c",
         "! python3 x.py | grep -q y || false | grep z", "a=1; echo \"x; y\" | grep x", "( cat a.txt | grep a ) | grep b", "cat a.txt | grep a; cat a.txt | grep b", "x | grep 'a' | grep b"]
TRACES = ["+ grep -q ok a.txt", "+ grep -qi 'two words' src/main.py", "+ grep -q '^x' a.txt", "+ grep -v x a.txt", "+ grep -c x a.txt", "+ grep x nofile", "+ grep -qiF -- x a.txt", "+ test -e nofile", "+ test '!' -e a.txt", "+ '[' -s empty.txt ']'",
          "+ [ -s empty.txt ]", "+ test -f photos", "+ test '!' -d photos", "+ [ ! -e nofile ]", "+ test ! -s empty.txt", "+ test -d a.txt", "+ x\n+ test -f 'a b'", "", "  \n", "+ grep 'x", "+ test -s 'a.txt'", "++ test -e x", "+ grep -q ok a.txt\n+ exit 1", "+ test -e überblick.txt",
          "+ test '!' -e 'a.txt'"]
OUTPUTS = ["took 3.2s", "at 12:30:01 and 9:05", "0xdeadbeef failed", "3 passed in 0.12 seconds", "12 34 123456 1234567", "5 msgs", "5 ms", "run 10s", "٣٤٥٦٧٨", "10:99:11 x", "1.5  s", "id 99999", "7secondsx 7seconds", "a1.2s"]
WORDS = [["hello"], ["it's", "def f',"], [" x "], ["ab", "ab", "a"], ["two\nlines", "ok."], [], None, [3, "yes"], ["\"quoted\"", "`tick`"], ["überall"], "text", ["--flag"], [""]]


def rows(function, *lists):
    return [[*args, function(*args)] for args in zip(*lists)]


def every(function, one, two):
    return [[a, b, function(a, b)] for a in one for b in two]


with tempfile.TemporaryDirectory() as temp:
    root = Path(temp).resolve()
    for name, text in FILES.items():
        (root / name).parent.mkdir(parents=True, exist_ok=True)
        (root / name).write_text(text)
    for name in FOLDERS:
        (root / name).mkdir(parents=True)
    space = Workspace(root)
    space.protect([], ["src/*"])
    maker = w.Worker.__new__(w.Worker)
    maker.space = space
    makes, named = [], []
    for text in STEPS:
        for extra in ({}, {"creates": []}, {"creates": ["b.txt", "a.txt"]}, {"folder": "out"}):
            step = {"id": 1, "text": text, "check": "", **json.loads(json.dumps(extra))}
            before = maker.named(step)
            made, needs = maker.makes(step)
            makes.append([text, extra, before, made, needs, step.get("folder", "")])
    # Only builtins of the shell and programs that say nothing: the words of ls, grep and bash itself are others on another system.
    commands = ["true", "test -e b.txt", "test -s a.txt", "echo \"bash: -c: line 1: unexpected EOF while looking for matching \\`''\"; exit 2", "echo 'bash: nosuchcommand: command not found'; exit 127",
                "echo \"python3: can't open file 'nofile.py': [Errno 2] No such file or directory\"; exit 2", "echo 'bash: nofile.sh: No such file or directory'; exit 127", "echo 'first'; echo 'x: UNEXPECTED EOF'; echo last; exit 1",
                "echo x > made.txt; false", "sleep 5", "touch a.txt; false", "echo \"ls: unrecognized option '--x'\"; exit 2", "echo \"ls: unrecognized option '--x'\"; echo 'Usage: ls [OPTION]...'; exit 2", "echo 'grep: invalid option -- z'; exit 2",
                "echo usage: me; exit 3", "echo usage: me", "echo aaaa; exit 126", "echo 'bash: ./a.txt: Permission denied'; exit 126", "echo 'x: No such file'; exit 126", "mkdir made; false", "exit 127", "printf '%0400d' 0; exit 127", "printf 'usage: %0400d' 0; exit 1"]
    judged = []
    for command in commands:
        judged.append([command, w.judge(space, command, 1)])
        for name in ("made.txt", "made"):
            path = root / name
            path.rmdir() if path.is_dir() else path.unlink(missing_ok=True)
    plans = [[], ["Write a.txt with ok", " "], [{"file": "a.txt", "do": "Write a.txt"}, {"file": "a.txt", "do": "Add b"}, {"file": "a.txt", "do": "Add b"}], [{"file": "/b.py", "do": "say it", "contains": ["it's", "x"]}],
             [{"file": "", "do": "one"}, {"do": "one"}, {"do": "two", "contains": ["zz"]}], [{"file": 3, "do": ["a", 1, None, True, 1.5]}], [{"file": "x.md"}, 7, None, ["a"]], [{"file": "a.txt", "do": "  "}],
             [{"file": " c.txt ", "do": " c.txt gets text ", "contains": ["text", "Text", "text"], "asked": "x"}], [{"file": "a.txt", "do": "x"}, "a.txt", {"file": "a.txt", "do": "y a.txt"}], [{"file": "d.txt", "do": {"k": "v", "l": [1]}}]]
    talk = []
    for n in range(60):
        ctx, reply = random.choice([(1024, 256), (2048, 512), (4096, 1024), (8192, 2048)])
        c = w.Conversation("system " * 5, lambda ledger, budget: f"brief {budget} " + " / ".join(ledger), ctx, reply)
        script, out = [], []
        for _ in range(random.randrange(3, 14)):
            what = random.choice(["add", "add", "add", "learn", "compact", "force", "long"])
            if what in ("add", "long"):
                turn = [random.choice(["né ", "x", "ab\n"]) * random.randrange(1, 4000 if what == "long" else 300) for _ in range(random.choice([2, 2, 4]))]
                line = f"line {len(c.ledger)}"
                c.add(turn, line)
                script.append(["add", turn, line])
                out.append(None)
            elif what == "learn":
                tokens = random.choice([None, 100, 201, 900, 5000])
                c.learn({"prompt_tokens": tokens} if tokens is not None else {})
                script.append(["learn", tokens or 0, ""])
                out.append(None)
            else:
                script.append(["compact", what == "force", ""])
                with mock.patch.object(w.time, "perf_counter", return_value=0):
                    packed = c.compact(what == "force")
                out.append(packed and [packed["before"], packed["after"], packed["kept_turns"]])
            out[-1] = [out[-1], c.size(), c.budget(), c.ratio, w.digest(json.dumps(c.messages()))]
        talk.append({"ctx": ctx, "reply": reply, "script": script, "out": out})
    json.dump({"files": FILES, "folders": FOLDERS,
               "digest": [[list(parts), w.digest(*parts)] for parts in (["a", "b"], [0, 3, "x", -2], [""], ["é", 2**31])],
               "steady": rows(w.steady, OUTPUTS), "bare": rows(w.bare, ["```py\nx = 1\n", "  ```\n\n  a", "x\n```\ny", "\n\n```txt\nq", "``` a\nb", "```héy\nz"]),
               "contains": [[name, words, w.contains(name, words)] for name in ("a.txt", "it's.py", "", "-x.txt") for words in WORDS],
               "may_go": every(w.may_go, STEPS, NAMES), "to_delete": rows(w.to_delete, STEPS), "wants_gone": [[c, w.wants_gone(c, root)] for c in CHECKS],
               "plainly": [[t, *w.plainly(t, root)] for t in TRACES], "searched": rows(w.searched, CHECKS), "judge": judged, "makes": makes,
               "planned": [[plan, [[k, *v] for k, v in w.Worker.planned(plan).items()]] for plan in plans], "talk": talk},
              open(Path(__file__).with_name("rules.json"), "w"), indent=0)
