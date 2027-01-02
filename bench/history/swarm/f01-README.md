# f01: the contract tests, faster

Whole suite (`tests/spec/run.py`), Linux, 4 cores, as root, JOBS=4, in seconds of wall time.

| File | Code | Cores | Result | Seconds |
|---|---|---|---|---|
| before.txt | ca2d779 | 4 | 1204 passed, 1 failed, 2 skipped | 1368 |
| after1.txt, after2.txt | e0ba4e8 | 4 | 1204 passed, 1 failed, 2 skipped | 908, 831 |
| final1.txt, final2.txt, final3.txt | 9ab0033 | 4 | 1205 passed, 0 failed, 2 skipped | 824, 904, 809 |
| before3.txt | ca2d779 | 3 (taskset) | 1204 passed, 1 failed, 2 skipped | 1390 |
| after3.txt | 9ab0033 | 3 (taskset) | 1205 passed, 0 failed, 2 skipped | 1055 |

The one failure before is P46, test_what_has_no_copy_is_said_to_have_none: root can read a file with mode 0.

per-test-before.jsonl: for each test of ca2d779, its seconds, the CPU seconds of what it started (cumulative where a test
runs tearDown more than once) and the pauses in its journals, from a run with a temporary change to harness.py.
