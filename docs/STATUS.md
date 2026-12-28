# Where untildone is

State of 28 December 2026, branch `next`. Update this file when a number or a branch changes. The plan is in [ROADMAP.md](ROADMAP.md),
the history of every experiment in [EXPERIMENTS.md](EXPERIMENTS.md), and how to work on the code in [AGENTS.md](../AGENTS.md).

## In one paragraph

The Go version (`next`) is feature complete for a first release: run, plan, queue, bench, status, log and the TUI are there, the
contract tests and the CI are green on Linux and macOS, and unattended runs with a real 4B model end by themselves every time. What
is not good enough yet is how often a run says "done" for work that is wrong, when the model had to write its own checks. Version
0.1.0 is not released; `main` still holds the first version, written in Python.

## On the branch `blood` (28 December 2026)

`blood` is `next` plus everything about the Blood language. None of it is merged into `next`.

| What | State | Where |
|---|---|---|
| A harness that writes only Blood: 12 rules with switches (`runs-blood` … `passed-on`), contract promises P140 to P149 | built, tested; **0 of 31 runs really right** with `frognano-4b` (Python: 5 of 12) | [BLOOD.md](BLOOD.md), EXPERIMENTS Phase 16 |
| A grammar of Blood for the model server | works, not built in (removes only what `as-told` already writes) | `docs/grammar/` |
| Training data that teaches a model Blood, and scripts for a Mac | made and checked; **nothing trained, no step run on a Mac** | `train/`, EXPERIMENTS Phase 17 |
| A reference of the language and its repository | written; claims marked verified or from the docs | [BLOOD-LANGUAGE.md](BLOOD-LANGUAGE.md) |
| The six apps as bench cases, in Python and in Blood | in the repository | `bench/cases-apps`, `bench/cases-blood` |
| Hand-over to a session on the owner's Mac | written | [MAC.md](MAC.md), [MAC-PROMPT.md](MAC-PROMPT.md) |
| The speed-up of `frognano-4b` | finished: the MoE conversion failed, the draft head works (1.4×) | [SPEED.md](SPEED.md), branch `nanofrog-moe-backup` |

Every experiment with its verdict in one line: [LEDGER.md](LEDGER.md) (151 entries: 68 worked, 39 failed or refuted, 25 mixed, 19 inconclusive).

## What works, with the evidence

| Promise | Evidence | Where |
|---|---|---|
| A run ends by itself | 12 of 12 runs ended without a person and without a restart: 7 finished, 5 were ended by their time limit and said so (frognano-4b, six apps never tuned on, 10 minutes each, twice) | README, "How well does it work?" |
| A run survives a dead worker, a dead supervisor, a dead model server | contract tests `test_survives.py`, random runs with kills (`tests/fuzz.py`), older measurement with everything killed all the time | `tests/spec`, [RESULTS.md](RESULTS.md) |
| A time limit holds | no command and no check outlasts the run (promise P4); found by a run that overran by 143 s | commit `c2bbefc` |
| The queue loses nothing | six tasks with a real model: `queue stop`, a worker killed with SIGKILL, and every process killed at once. Each time the finished tasks stayed finished and the work went on. Five of six tasks ended; we stopped the run while the sixth was in its second round | [EXPERIMENTS.md](EXPERIMENTS.md), queue run |
| The model acts on every turn | each reply is forced to be one tool call (JSON schema); thinking has a limit that ends in an action | `internal/actions`, `internal/worker/turn.go` |
| Long context stays small | a fresh conversation per attempt, built from facts on disk; compaction inside an attempt | `internal/worker/brief.go`, `conversation.go` |
| The report is honest about weak checks | exit code 4 and `WEAK CHECK` when a step was only weakly checked; who wrote a check is recorded | SPEC.md, promises on weak checks |
| The engine can be replaced | 309 contract tests drive the finished program from the outside | `tests/spec` |

Test state: `go test ./internal/...` passes (13 packages); the contract suite had 309 passed, 0 failed, 2 skipped at `c2bbefc`;
CI is green on Linux and macOS at `fa0e8d2`.

## What does not work well enough yet

| Problem | Numbers | Why |
|---|---|---|
| False "done" when the model writes its own check | 2 of 12 runs (was 6 of 12 before the rules `exact-ends` and `typed-only`) | a check the model wrote was too easy; or the one example of the task passes and other input fails |
| A check with a wrong fact in it | seen three times on the Roman numeral app: the model wrote `grep MDXCIX` for 1994 (right is `MCMXCIV`) and once bent the program to print it | the model invents the truth it is then checked against. The harness drops a check that never passes after a third of the effort (P54); it cannot know the fact |
| Not done in time on a CPU | 5 of 12 runs ended "not done" after 10 minutes | a 4B model on 4 cores makes about one action in 20 to 60 s |
| "Really right" is modest | 5 of 12 on the six apps; 15 and 16 of 20 on the older 20 tasks | the model, mostly. More than one example and checks from the person help most (plan mode) |
| Ctrl-C in the first second of `bench run` can end it without its goodbye | `TestCtrlCWhileNobodyAnswers` failed once in a full test run under load ("signal: interrupt"), and passed 3 of 3 alone | most likely: `bench run` starts itself again (`bench _go`), and for some milliseconds after that the new program has not yet taken over Ctrl-C, so the signal ends it the plain way. Nothing is lost (no run has begun), but the exit is by signal, not 130. Not fixed |

The answer of the product to the first two is plan mode: the person confirms the tests before the autonomous part starts. Plan mode v1
exists; it has not been measured with real users.

## Not verified

- A trial on the owner's Mac mini with Ollama. Everything was measured in a cloud container: 4 cores of an Intel Xeon, no graphics
  card, 16 GB, llama.cpp.
- A queue that runs for many hours or days. The longest real-model queue run was about 40 minutes.
- The rules `no-theory`, `short-action` and the words that explain a space at the end of a line were not measured alone.
- Plan mode with a small model as the planner, on real problems.
- Windows. The binary builds for it; nothing was run there.

## Open work (also in the roadmap)

1. Release 0.1.0: merge `next` into `main`, build the release files at the final commit, publish (the owner publishes).
2. Checks built from the person's own examples are recorded as `check_from: model`; they should be labelled as the person's.
3. Catch a model-made check that contains a wrong fact earlier.
4. "Fresh drafts first": measured as an experiment (blind resampling); not the default loop yet.
5. Web front end (htmx 4, Basecoat CSS), after the CLI and TUI are released.
6. The model speed-up work for frognano-4b is finished and waits for its own repository (the owner creates it).

## The rule switches

`UNTILDONE_WITHOUT=name,name` switches rules off, to measure one alone ([BENCH.md](BENCH.md)). The list is `Rules` in
`internal/worker/without.go`: closed, examples-stay, sound-plan, both-ways, strict-spaces, right-file, earned-done, proven-only,
honest-words, clean-proposals, compiles-is-weak, asked-plan, users-words, short-do, not-the-task, truth-stays, first-difference,
no-theory, straight-to-file, short-action, exact-ends, typed-only.

## Exit codes of a run

0 done, every check passed. 4 done, but not everything was checked. 5 finished, a step was given up (its best version was kept).
2 not finished (time limit). 3 cannot run. 130 interrupted. The queue runner: 0, 1, 3, 130.
