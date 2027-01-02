# Where untildone is

State of 3 January 2027, night, branches `blood` and `main`. Update this file when a number or a branch changes. **An agent that takes the work over
reads [HANDOFF.md](HANDOFF.md)**: what was tried in the last two days, what failed, and what is next, with the commands. The plan is in [ROADMAP.md](ROADMAP.md),
the history of every experiment in [EXPERIMENTS.md](EXPERIMENTS.md), and how to work on the code in [AGENTS.md](../AGENTS.md).

## In one paragraph

All work happens on the branch `blood`, which holds everything of `next`. The model for the first release is Flint 1.1 (40B) on a Mac mini
with 32 GB, and programs are written in Python unless the task asks for Blood. Runs end by themselves. Small programs work: 50 of
50 in the last round, without a false `SUCCESS`. What is not good enough yet: bigger projects, and three right programs of the 50 that ended as `UNPROVEN`.
Version 0.1.0 is not released. Since the evening of 1 January a run whose program is compared with an example says `SUCCESS` only when the rules of the task were tried to the end (P718); a task with
only a command as its check is not looked at in that way (P201, [DESIGN-REVIEW-2.md](DESIGN-REVIEW-2.md)). Runs of
bigger projects have no time limit: correct comes before fast.

Since 2 January the work is on how Flint thinks: 80 % of what it wrote in a project was thought, and most long thoughts were lost. A thought is now closed
at 1,000 tokens (`blood`), and on the branch `short-thoughts`, which is not in `blood` yet, it is asked for only when the work does not get on or a change
missed: the short project of four steps went from 12 to 30 minutes to about 3, right each time ([HANDOFF.md](HANDOFF.md), section 3). Ten agents are
repairing bugs on branches of their own; two are merged into `short-thoughts`. Five kinds of false `SUCCESS` that reviewers found are open there, each with an agent on it ([HANDOFF.md](HANDOFF.md), sections 5 and 6).

## What stands between this and a release (2 January 2027)

| Needed ([the bar](ROADMAP.md)) | State |
|---|---|
| 40 of the 50 small apps work, in one round on one version | **reached: 50 of 50** (`869bc1f`, `bench/history/stars-python-869bc1f.jsonl`); before that 49 (`8778ce3`) and 47 (`bd17215`) |
| no false `SUCCESS` in that round | **reached: 0 of 50** (`869bc1f`); before that 1 of 50 (`8778ce3`) and 2 of 50 (`bd17215`; a third one, `27-downloads`, was right: its hidden input was unclear and was corrected on 30 December). Each broke a sentence of the task that the example does not reach |
| bigger projects work | **three of four right from zero with Flint and said to be `SUCCESS`**: the website builder, the shop and the interpreter. The library was a false `SUCCESS` five times, each repaired; in its last four runs it ended `UNPROVEN` after 51 to 112 minutes with a program that fails only a line of the hidden check that the task does not ask for. A run with the new thinking was under way in the night of 3 January |
| `rework` repairs real failures of Python programs | reached, on the website builder and on small apps, also with a weak model of the cloud |
| a queue runs unattended over a night | **partly reached**: the line itself came through a night with Flint, with kills, stops and changes. Of ten projects 6 were right and said so, 1 right and `UNPROVEN`, 1 `FAILED` and said so, 1 false `SUCCESS`, 1 not finished (EXPERIMENTS, 2 January) |
| the 50 small apps once more, on the version to be released | not done; the rules for the verdict became stricter since the last round |
| installing as the README says, on a clean machine | **reached**: `go install ...@latest` from an empty home folder gives a program that starts (1 January 2027, `main` at `f35c36b`) |

## The Blood language (28 December 2026)

What `blood` had more than `next` at that time. Python has been the default since 30 December: of 50 small apps Flint finished 28 in Blood and 47 to 49 in
Python ([PYTHON-OR-BLOOD.md](PYTHON-OR-BLOOD.md)).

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

## What works, with the evidence of December (frognano-4b, branch `next`)

| Promise | Evidence | Where |
|---|---|---|
| A run ends by itself | 12 of 12 runs ended without a person and without a restart: 7 finished, 5 were ended by their time limit and said so (frognano-4b, six apps never tuned on, 10 minutes each, twice) | README, "How well does it work?" |
| A run survives a dead worker, a dead supervisor, a dead model server | contract tests `test_survives.py`, random runs with kills (`tests/fuzz.py`), older measurement with everything killed all the time | `tests/spec`, [RESULTS.md](RESULTS.md) |
| A time limit holds | no command and no check outlasts the run (promise P4); found by a run that overran by 143 s | commit `c2bbefc` |
| The queue loses nothing | six tasks with a real model: `queue stop`, a worker killed with SIGKILL, and every process killed at once. Each time the finished tasks stayed finished and the work went on. Five of six tasks ended; we stopped the run while the sixth was in its second round | [EXPERIMENTS.md](EXPERIMENTS.md), queue run |
| The model acts on every turn | each reply is forced to be one tool call (JSON schema); thinking has a limit that ends in an action | `internal/actions`, `internal/worker/turn.go` |
| Long context stays small | a fresh conversation per attempt, built from facts on disk; compaction inside an attempt | `internal/worker/brief.go`, `conversation.go` |
| The report is honest about weak checks | `WEAK CHECK` in the report when a wrong result would pass the check too (that changes neither the verdict nor the exit code, P113); exit code 4 (`UNPROVEN`) when nothing tested what a step made; who wrote a check is recorded | SPEC.md, promises on weak checks |
| The engine can be replaced | 309 contract tests drove the finished program from the outside in December; 1258 on 2 January | `tests/spec` |

Test state in December: `go test ./internal/...` passes (13 packages); the contract suite had 309 passed, 0 failed, 2 skipped at `c2bbefc`;
CI is green on Linux and macOS at `fa0e8d2`.
On 2 January 2027: 1258 contract tests passed, none failed and 7 were skipped at `96a4f5af` on the Mac ([AGENTS.md](../AGENTS.md)).

## What does not work well enough yet

| Problem | Numbers | Why |
|---|---|---|
| False "done" when the model writes its own check (December; since 1 January such a run ends as `UNPROVEN`, P711, unless another step has a check of the person) | 2 of 12 runs (was 6 of 12 before the rules `exact-ends` and `typed-only`) | a check the model wrote was too easy; or the one example of the task passes and other input fails |
| A check with a wrong fact in it | seen three times on the Roman numeral app: the model wrote `grep MDXCIX` for 1994 (right is `MCMXCIV`) and once bent the program to print it | the model invents the truth it is then checked against. The harness drops a check that never passes after a third of the effort (P54); it cannot know the fact |
| Not done in time on a CPU | 5 of 12 runs ended "not done" after 10 minutes | a 4B model on 4 cores makes about one action in 20 to 60 s |
| "Really right" is modest | 5 of 12 on the six apps; 15 and 16 of 20 on the older 20 tasks | the model, mostly. More than one example and checks from the person help most (plan mode) |
| Ctrl-C in the first second of `bench run` can end it without its goodbye | `TestCtrlCWhileNobodyAnswers` failed once in a full test run under load ("signal: interrupt"), and passed 3 of 3 alone | most likely: `bench run` starts itself again (`bench _go`), and for some milliseconds after that the new program has not yet taken over Ctrl-C, so the signal ends it the plain way. Nothing is lost (no run has begun), but the exit is by signal, not 130. Not fixed |

The answer of the product to the first two is plan mode: the person confirms the tests before the autonomous part starts. Plan mode v1
exists; it has not been measured with real users.

## Not verified

- A trial with Ollama on a Mac. The Mac mini was measured with llama.cpp only.
- A queue that runs for a whole day or longer. The longest real-model queue run was one night with Flint, ten projects (2 January, above); with a small model about 40 minutes.
- The rules `no-theory`, `short-action` and the words that explain a space at the end of a line were not measured alone.
- Plan mode with a small model as the planner, on real problems.
- Windows. The binary builds for it; nothing was run there.

## Open work (also in the roadmap)

1. Release 0.1.0: build the release files at the final commit, publish (the owner publishes). `main` has the Go version since 1 January 2027 and stood at `4505f5b2` on 2 January.
2. Checks built from the person's own examples are recorded as `check_from: model`, and the report says "(the model wrote this check)" beside them; they should be labelled as the person's. The verdict does count them as the person's (P711).
3. Catch a model-made check that contains a wrong fact earlier.
4. "Fresh drafts first": measured as an experiment (blind resampling); not the default loop yet.
5. Web front end (htmx 4, Basecoat CSS), after the CLI and TUI are released.
6. The model speed-up work for frognano-4b is finished and waits for its own repository (the owner creates it).

## The rule switches

`UNTILDONE_WITHOUT=name,name` switches rules off, to measure one alone ([BENCH.md](BENCH.md)). The list is `Rules` in
`internal/worker/without.go`.

## Exit codes of a run

0 done, every check passed (`SUCCESS`). 4 done, but not proven (`UNPROVEN`; the first line of the report says what is missing). 5 finished, a step was given up (its best version was kept).
2 not finished (time limit). 3 cannot run. 130 interrupted. The queue runner: 0, 1 (some project failed), 3, 130.
