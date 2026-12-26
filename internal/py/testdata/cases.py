"""Writes cases.json.bz2: what Python itself answers, for py_test.go. Run it in this folder: python3 cases.py"""
import bz2
import json
import random
import re
import shlex

random.seed(7)
PATTERNS = [            # those of the program, and some that are only hard
    (r"^\s*```\w*\n", ""), (r"\d{1,2}:\d{2}(:\d{2})?|\d+(\.\d+)?\s?(ms|s|seconds)\b|0x[0-9a-f]+|\d{6,}", ""),
    (r"[\w-]+(?:[./][\w-]+)*\.[A-Za-z]\w{0,7}\b", ""), (r"[\w-]+(?:[./][\w-]+)*\.[A-Za-z]\w{0,7}\b", "I"), (r"[\w./-]+", ""),
    (r"\b(delet\w*|remov\w*|eras\w*|purg\w*|mov(e|es|ing)|renam\w*|clean\w*|clear\w*|tidy\w*|sort\w*|get rid)\b", "I"),
    (r"\b(?:delet|remov|eras)(?:e|es|ing)\s+(?:the\s+)?", "I"), (r"(?:\bnot|n't|\bnever|\bwithout)\s+(?:\w+\s+)?$", "I"),
    (r"(?:! *test +-|(?:test|\[) +! +-|! *\[ +-)[efsdr]\s+(\S+)|! *(?:ls|cat|stat) +(\S+)", ""), (r"\|\s*grep\b", ""), (r"&&|\|\||;", ""),
    (r"\+ (?:test|\[) ('!' |! )?-([efsd]) (\S+)(?: \])?", ""), (r"^\++ ", "M"), (r"\b(\d+) passed", ""), (r"(?<!\w)\.txt\b", "I"), (r"(?<![\w./-])a\.txt(?![\w/-])", ""),
    (r"^--- (?:[^\n(]+?)(?= \(part of|$)", "M"), (r"^(?:CURRENT CONTENT OF THE )?FILES\n(.*?)(?=\n\n[A-Z][A-Z ]{6,}\n|\Z)", "MS"),
    (r"^(?:assert\b|from \w+ import|def test_|class Test).{8,}", "M"), (r"<think>.*?(</think>|$)", "S"), (r"(?<![\w/.-])TASK\.md\b", ""), (r"\bempty\b", "I"),
    (r"\bnew (?:folder|directory) (?:called |named )?[`'\"]?([\w-][\w/-]*)|\b(?:folder|directory) (?:called|named) [`'\"]?([\w-][\w/-]*)", "I"),
    (r"^[ \t]*(`{3,}|~{3,})[^\n]*$", "M"), (r"[^\n]{0,80}\n?[ \t]*```\w*\n", ""), (r"```(?:bash|sh|shell)\s*\n(.*?)```", "S"),
    (r"(?<![\w.~/-])/workspace(?=/|\s|$|[;&|\"')])", ""), (r"(^|/)(tests?|specs?|check|verify)([^/]*$|/)|(_test|_spec|\.test|\.spec)\.\w+$", "I"),
    (r"bash: -c: .*|.*(command not found|unexpected EOF|invalid option|usage:).*", "I"), (r"^\s*(?:[-*]|\d+[.)])\s+(?:\[[ xX]\]\s*)?(.+)$", ""),
    (r"[\[\\*^$|]", ""), (r"\||;|\n", ""), (r"\w*", ""), (r"\s*$", ""), (r"(a|ab)(c|bcd)?(d*)", ""), (r"(?:a|b)*?c", ""), (r"(\w+?)\s(\w+)", ""), (r"(?:(a)|b)*", ""), (r"[^\W\d_]+", "I"),
    (r"\\u[0-9a-fA-F]{0,3}$", ""), (r"(?:x{2}|yz)+", "I"), (r"(?<=\d\d)[a-c]*", ""), (r"kiss", "I"), (r"[A-Z]+", "I"),
    (r"(?i:remove|KISS)\s+[a-z]+|(?i:c)[a-z]", ""), (r"(`{3}|')(.*?)\1", "S"), (r"(\w)\1", ""), (r"([a-z])\w*\1", "I"), (r"(?:(a)|b)\1|(?i:x(?:y|z))", ""),
]
BITS = ["a.txt", "b.py", "old/final.txt", "überblick.txt", "a.txtand", " and ", ", ", "delete ", "Remove ", "the ", "file ", "from ", "never ", "don't ", "12:30", "3.5 ms", "0x1f", "1234567", "٣٤", "é", "名前.md",
        "```", "```py\n", "\n", "\n\n", "--- ", "FILES\n", "NOTES AND MORE\n", "+ ", "++ ", "test ", "! ", "-e ", "[ ", " ]", "'!' ", "| grep ", "&& ", ";", "<think>", "</think>", "new folder ", "called ", "`x-y/z` ",
        "empty ", "3 passed", "command not found", "bash: -c: ", "/workspace", "/workspace/a", "TASK.md", "tests/test_a.py", "- [ ] ", "1. ", "\t", "\r\n", "\u2028", "\x1c", "\x85", "ſ", "K", "İ", "ı", "xxYz", "abcd", "abbcdd", "c",
        "assert f(1) == 2", "from a import b", "\\n", "\\u12", "$", "*", "_", "²", "ⅷ", "e\u0301", "😀", "\xa0", "KISS", "kıss", "."]
FLAGS = {"I": re.I, "M": re.M, "S": re.S}


def offset(text, at):
    return -1 if at < 0 else len(text[:at].encode())


def spans(text, m):
    return m and [[offset(text, m.start(n)), offset(text, m.end(n))] for n in range(m.re.groups + 1)]


rows = []
for pattern, flags in PATTERNS:
    regex = re.compile(pattern, sum(FLAGS[f] for f in flags))
    for _ in range(120):
        text = "".join(random.choice(BITS) for _ in range(random.randrange(1, 14)))
        rows.append({"pattern": pattern, "flags": flags, "text": text, "all": [spans(text, m) for m in regex.finditer(text)],
                     "match": spans(text, regex.match(text)), "full": spans(text, regex.fullmatch(text)), "sub": regex.sub("#", text)})


def split(text):
    try:
        return shlex.split(text)
    except ValueError:
        return None


texts = []
for _ in range(600):
    text = "".join(random.choice(BITS + ["'", '"', "\\", " ", " ", "$x", "@%+", "\r", "\x00", "\x7f", "\u200b", "\v"]) for _ in range(random.randrange(0, 12)))
    n = random.randrange(0, 20)
    texts.append({"text": text, "n": n, "lines": text.splitlines(), "keep": text.splitlines(keepends=True), "split": text.split(), "strip": text.strip(), "lstrip": text.lstrip(), "rstrip": text.rstrip(),
                  "len": len(text), "head": text[:n], "tail": text[-n:] if n else "", "quote": shlex.quote(text), "shlex": split(text), "repr": repr(text), "escape": re.escape(text)})
numbers = [[x, f"{x:g}"] for x in [0, 1, 1.25, 2.5, 10, 30, 100, 120, 0.5, 99999.0, 123456.0, 1234567.0, 3.0001, 0.00001, 17.75]]
json.dump({"regex": rows, "texts": texts, "numbers": numbers}, bz2.open("cases.json.bz2", "wt"), indent=0)
print(len(rows), len(texts))
