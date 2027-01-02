# f05: the project `library` with Claude Haiku (low effort) as the weak model, 2 January 2027

p = cases-projects/library (one piece), s = cases-parts/library (in steps). p1 to s3 ran the base build (ca2d779); s4 ran the build
with the repair "a message that is handed back". Truth: the lines of hidden-check.txt (judge.py).

| Run | Verdict | Truth | Turns | Minutes |
|---|---|---|---|---|
| p1 | SUCCESS | right | 8 | 19.7 |
| s1 | SUCCESS | **wrong** (hidden check 3: `return` by a stranger says "no member", the task says "not lent") | 15 | 21.6 |
| s1 rework | SUCCESS | right | +5 | 3.2 |
| p2 | SUCCESS | right | 6 | 15.6 |
| s2 | SUCCESS | right | 14 | 27.8 |
| p3 | SUCCESS | right | 8 | 16.2 |
| s3 | SUCCESS | right | 15 | 23.5 |
| s4 (with the repair) | SUCCESS | right | 11 | 25.3 |
