# Measurements

The newest are in the [README](../README.md#how-well-does-it-work). These are older, made with the first versions, which were written in Python.

## Five small tasks

Five small tasks (2 to 4 steps), Qwen3.5-0.8B and Qwen3-1.7B on a 4-core CPU, two runs each: 20 runs.

| Commit `7c0f3d0`, no time limit | Qwen3-1.7B | Qwen3.5-0.8B | Both |
|---|---|---|---|
| Finished by itself, every step answered | **10/10** | **10/10** | **20/20** |
| Every check passing | 10/10 | 8/10 | 18/20 |
| Steps with a passing check | 28/28 | 26/28 | 54/56 |
| Needed the harness to step in | 0/10 | 7/10 | 7/20 |
| Median time (longest) | 1 min (5 min) | 3 min (21 min) | 67 s |

The 1.7B model needed no help on these tasks. The 0.8B model did: it failed one step in two of its runs (`greet`, `rename`).
After 30 turns its best version was kept, and the report says that the check does not pass. The harness was improved on these
same five tasks, so this shows that it finishes, not how it does on new work.

The first version, with 4 minutes per run, against [pi](https://pi.dev) on the same tasks:

| Every check passing | Qwen3-1.7B | Qwen3.5-0.8B | Both | Ended as if finished, with work left |
|---|---|---|---|---|
| stock pi | 1/10 | 1/10 | 2/20 | 15 |
| pi restarted in a loop | 3/10 | 3/10 | 6/20 | 0 |
| untildone, first version | 7/10 | 7/10 | 14/20 | 0 |

One of these tasks (`config`) then had two checks that contradicted each other, for all three; it has been corrected since.

## Against pi and CLU, on tasks it had never seen

Five other tasks (`words`, `cart`, `backup`, `page`, `fizz`), written before untildone was run on them. Two runs each, at most
10 minutes per run, the same model server for everyone: 100 runs, untildone at commit `ff4fe53`,
[CLU](https://github.com/Continuous-Learning-Utility/clu) at `c4132ce`.

| Qwen3-1.7B | Every check passing | Said it was finished, but checks fail | Hit the 10 minutes | Median time |
|---|---|---|---|---|
| **untildone** | **10/10** | 0 | 0 | 36 s |
| pi in a loop | 8/10 | 0 | 3 | 136 s |
| CLU in a loop | 4/10 | 0 | 6 | 600 s |
| pi | 4/10 | 6 | 0 | 80 s |
| CLU | 2/10 | 6 | 0 | 126 s |

| Qwen3.5-0.8B | Every check passing | Said it was finished, but checks fail | Hit the 10 minutes | Median time |
|---|---|---|---|---|
| pi in a loop | **8/10** | 0 | 2 | 289 s |
| **untildone** | 5/10 | 0 | 5 | 560 s |
| CLU in a loop | 3/10 | 0 | 7 | 600 s |
| CLU | 2/10 | 8 | 0 | 114 s |
| pi | 1/10 | 9 | 0 | 89 s |

- With the 1.7B model untildone did best and was fastest. **With the 0.8B model it lost to pi in a loop.** In all five
  misses the time ran out before untildone moved on. In three of them the model kept rewriting the wrong file; in two it
  kept making mistakes in the right one. It never said that it was finished.
- "In a loop" is not how pi and CLU work by themselves: the test script starts them again until the checks of the task pass.
- The runs were not sealed off from each other. In 4 of the 100, all pi's, the model looked into the folder of another run; one
  of those four passed (`cart` with the 0.8B, pi in a loop). `compare.py --hide` later gave every run a file system view of its own.
- Ten runs per cell are few: a difference of one or two says nothing.

## When things break on purpose

Twenty tasks per model, untildone at commit `5cc545a`, no time limit. Three of ten replies were broken (dropped, cut, silent, repeated, prose,
error 500), the agent was killed every 20 seconds and the model server every 40 seconds, until the task ended.

| | Qwen3-1.7B | Qwen3.5-0.8B |
|---|---|---|
| Finished by itself, every step answered | **20/20** | **20/20** |
| Every check passing | 16/20 | 13/20 |
| Agent killed | 294 times | 674 times |
| Model server killed | 145 times | 328 times |
| Median time (longest) | 2 min (26 min) | 9 min (48 min) |

Not tested: a real Mac, tasks that take a whole night. The rows are in [bench/history](../bench/history). The scripts that made them drove the
Python version; they went with it: `git show bfac128:experiments/compare.py` (also `chaos.py`, `summary.py`).
