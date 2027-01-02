# f07: the website builder with Claude Haiku (low effort) as the model, 2027-01-02

Base ca2d7799, `--ctx 32768 --think off`, hidden checks as `judge` in bench/night/night.py does them.

| Run | Verdict | Hidden checks | Turns | Minutes |
|---|---|---|---|---|
| one piece 1 | SUCCESS | right | 11 | 9.8 |
| in steps 1 | SUCCESS | right | 10 | 9.1 |
| one piece 2 | SUCCESS | right | 9 | 10.7 |
| in steps 2 | SUCCESS | right | 7 | 9.7 |
| one piece 3 | SUCCESS | right | 8 | 10.0 |
| in steps 3 | SUCCESS | right | 7 | 8.8 |

Beyond the hidden checks: in steps 1 and 2 keep `**x**` inside the text of a link (`[**x**](u.html)`). In part1 the first `marks.py` did it
right; the repair for a case that the model thought up (asterisks in a link address) broke it (transcript.jsonl). No check reached it.

`rework` of both, with the words and the example: repaired both. Before the repair of said-names (P1128) it also wrote `u.html` into the
project (rw-before: 4 turns, WEAK CHECK); after it (rw-part1: 2 turns, no such file).
