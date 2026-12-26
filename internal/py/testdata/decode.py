"""Makes decode.json. Run from the top of the repository: python3 internal/py/testdata/decode.py"""
import json
import random
from pathlib import Path

r = random.Random(3)
data = [bytes(r.choice([0x41, 0x80, 0x8f, 0x90, 0x9f, 0xa0, 0xbf, 0xc0, 0xc1, 0xc2, 0xdf, 0xe0, 0xe2, 0xed, 0xef, 0xf0, 0xf1, 0xf4, 0xf5, 0xff]) for _ in range(r.randrange(9))) for _ in range(3000)]
data += ["caf\u00e9 \u4e2d \U0001f600".encode()[:n] for n in range(15)]
floats = [r.uniform(-10, 10) for _ in range(500)] + [0.125, 0.375, 2.675, 1.005, 0.5, 1.5, 2.5, 1e22, 1766737000.123456, 0.0, -0.001]
Path(__file__).with_suffix(".json").write_text(json.dumps({"decode": [[list(b), b.decode("utf-8", "replace")] for b in data],
                                                           "round": [[x, n, round(x, n)] for x in floats for n in (1, 2)]}) + "\n")
