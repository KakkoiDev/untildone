# Swarm f03: where "nobody knows" counted as "the program is right"

All runs are with a stand-in model. Nothing here was measured with a real one.

- `base/` and `final/`: reports and journals of three runs with the same wrong program, with `ca2d7799` and with the repairs (`keep.py` makes them).
- `new-tests-on-ca2d7799.txt`: the new contract tests on the program from before the repairs. All fail.
- `slow-before.txt`, `slow-after.txt`, `slow-fast-before.txt`: a program of 14 s with a typed answer (`slow_typed_answer.py`).
- `open_cases.py`: three wrong programs that still end as SUCCESS (P221, P229, P710). Not repaired. From `tests/spec`, with `UNTILDONE_BIN`,
  `UNTILDONE_TEST_BIN` and `PYTHONPATH=.:..` set: `python3 ../../results/f03/open_cases.py`.
- `contract-*.txt`: the whole contract.
