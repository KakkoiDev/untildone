"""JSON texts, good and broken, and what Python's json makes of them: python3 json_cases.py | bzip2 -9 > json.jsonl.bz2"""
import json
import random
import re

R = random.Random(1)
PARTS = ['"', "'", "\\", "\\n", "\\u00e9", "\\ud83d\\ude42", "\\ud83d", "\\u12", "\\/", "\\x", "é", "🙂", "\u2028", "\x7f", "\x00", "\n", "\t", " ", "{", "}", "[", "]", ",", ":", "0", "-1", "-0", "01", "1.5", "1.", ".5",
         "1e5", "1E400", "-1e-7", "1e+16", "123456789012345678901234567890", "9223372036854775807", "9223372036854775808", "true", "false", "null", "NaN", "Infinity", "-Infinity", "nul", "\u00a0", "\r\n"]


def value(depth=0):
    kind = R.randrange(9)
    if kind < 2 and depth < 4:
        return [value(depth + 1) for _ in range(R.randrange(4))]
    if kind < 4 and depth < 4:
        return {R.choice(["a", "b", "é", "", "a\n"]): value(depth + 1) for _ in range(R.randrange(4))}
    return R.choice([None, True, False, R.randrange(-5, 5), R.randrange(10 ** 30), R.random() * 10 ** R.randrange(-9, 25), R.choice([1e16, 1e15, 0.0001, 0.00001, 5e-324, 1.7976931348623157e308, -0.0, 100.0]),
                     "".join(R.choices(PARTS, k=R.randrange(5)))])


def whole(text):
    return re.sub("[\ud800-\udfff]", "\ufffd", text)


def again(what):
    if isinstance(what, str):
        return whole(what)
    if isinstance(what, list):
        return [again(v) for v in what]
    return {whole(k): again(v) for k, v in what.items()} if isinstance(what, dict) else what


for n in range(4000):
    if n % 2:
        text = json.dumps(value(), ensure_ascii=n % 4 == 1, indent=R.choice([None, 1]))
        if n % 3:
            at = R.randrange(len(text) + 1)
            text = text[:at] + R.choice(["", *PARTS]) + text[at + R.randrange(3):]
    else:
        text = "".join(R.choices(PARTS, k=R.randrange(1, 9)))
    text = whole(text)
    row = {"text": text}
    try:
        got = again(json.loads(text, strict=False))
        row.update(ascii=json.dumps(got), raw=json.dumps(got, ensure_ascii=False), indent=json.dumps(got, indent=1))
    except ValueError:
        pass
    try:
        row["end"] = len(text[:json.JSONDecoder(strict=False).raw_decode(text)[1]].encode())
    except ValueError:
        pass
    print(json.dumps(row))
