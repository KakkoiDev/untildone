# Handoff: check untildone

For an agent (or a person) who did not write this code. As of 2026-12-31, branch `blood`. **Your job is to find what is wrong, not to continue the work.**

The owner asked for this because bugs in the harness are found all the time, most of them made by the agent that wrote the last 120 or so
commits (since 2026-12-28). That agent also wrote the tests, the measurements and the documents. So take none of them as proof: a test written by the author of a bug
often has the same mistake in it.

## The one thing that must hold

**A run ends by itself, and its report is true.** Check every finding against that, in this order:

1. A false `SUCCESS` (exit 0, and the program does not do what the task says). The worst result there is.
2. A run that does not end, or that overruns `--hours`.
3. Work of the person or finished work of the model that is lost.
4. A right program that is reported as `FAILED`.
5. Tries that are wasted.

The owner does not want: polish, edge cases that no task asks for, more rules. "For this input I want this output."

## Read first, 20 minutes

1. [AGENTS.md](../AGENTS.md): the principles and the layout.
2. [SUCCESSES-AND-FAILURES.md](SUCCESSES-AND-FAILURES.md): what worked, what failed, what we did wrong.
3. [SPEC.md](../SPEC.md), sections 6 and 8, and the 200 promises (`P1` and so on).
4. [STATUS.md](STATUS.md) is of 28 December and **out of date**: it says Blood where Python is the default now, and knows nothing of bigger projects.

## Bugs of ours that were found lately

They show the kind of mistake to look for.

| Bug | How it was found | The kind |
|---|---|---|
| A step that began again from its files counted getting back to where it was as "farther than ever", and earned 96 tries where 30 are promised | an old contract test, before the commit | two rules that are each right and wrong together |
| All repairs of a program of several files were taken away after 16 turns, with two of three examples right | a real run of 51 minutes | an old rule that does not fit a new kind of step |
| The last step could not write the parts it had to mend | a real run | the same |
| A case made by the harness contradicted itself; the model read it for 9 minutes | a real run | the harness asks for something impossible |
| A check could not be passed by any right program | several times | the same |
| One "neither" from the model threw away the example of the person | 50 apps in a row | one weak answer decides too much |
| A program with the answer of the example typed in got `SUCCESS` | a hidden check | a check that proves less than it says |
| A forgiven white space gave 9 false `SUCCESS` of 9 | a measurement | the same |
| Our own scripts left programs of the model running: two kernel panics | the machine went down | a limit on a process and not on its children |

## Where to look

Ordered by what I would expect to find. "I" is the agent that wrote it.

1. **How the rules work together.** There are 92 switches in `internal/worker/without.go`. Each has a test of its own; few are tested together, and most were never
   measured alone with a real model. Look at everything that changes `Best`, `Record`, `Cleaned`, `Farthest`, `Before`, `Reached`, `Score` in
   `internal/worker` (`run.go`, `turn.go`, `checks.go`, `takeup.go`): these are many fields for one question, "did it get farther?".
2. **Whether every run ends.** `progress-earns` (P209) gives a step up to three times its tries. Together with `--rework`, `spared` turns (P147) and the triple for a step
   without an answer (P7): what is the true maximum? I have not worked it out.
3. **`SUCCESS`.** Follow the way from a passed check to exit 0: `internal/cli/verdict.go`, `internal/worker/finallook.go`, `triedrules.go`, `usesinput.go`, `weak.go`. Try to get a false `SUCCESS`
   with a fake model server (`tests/spec` has one). Two real ones in Python are known: `05-patch` and `40-ask`.
4. **The parts of a program** (`internal/worker/parts.go`, `agreed.go`; P197 to P202, P205, P207). Written in two days, with changes after every run. The youngest and least proven code.
5. **Python programs of ours that run beside the program of the model**: `internal/workspace/probe/sitecustomize.py` and `internal/worker/python/missing.py`. Can they change what the program prints, its exit code or its speed? The probe uses `sys.monitoring`.
6. **Undoing** (`repair`, `startClean`, `backTo`, `set-aside/`): can it lose a file of the person?
7. **What can be removed.** `internal/worker` has 11,400 lines. The owner suspects over-engineering. Most rules were made for a 4B model (FrogNano): do not call one useless because Flint, a bigger model, never needs it.

## Tests that I do not trust fully

- `TestUntildoneIsKilledUnderTheBench` (`internal/bench`) fails when the machine is busy and passes alone. The cause is known since: the bench stops on purpose after five starts in a row without a new
  turn (`one.go`, `idle == 5`), and beside other suites a turn does not fit into the 1.7 s between two kills. The run is recorded as not finished, which is true. The test should wait for a turn, not for a time.
- `TestRecorded` failed once in five runs of the same code while other tests were running, and I did not see why.
- `test_the_time_limit_while_every_worker_dies` (P4) failed once under load: the run gave up after its tries (exit 5) before the limit (exit 2). Each killed worker counts as a try. Is that right?
- `test_strict_never_settles…` (P6) and seed 11 of `tests/fuzz.py` have failed under load and pass alone.
- The recorded scenes were recorded again with nearly every rule. They show that something changed, not that the change is right.
- A contract test with a fake model proves that a rule acts, not that it helps a real model.

## What is measured, and how well

- 50 small apps in Python, three rounds: solid. The figures are in [PYTHON-OR-BLOOD.md](PYTHON-OR-BLOOD.md).
- Programs of several files: **one run each**, and every run on another version. Only `shop` has worked, once. These numbers prove little.
- The rules `parts-stay`, `right-lines` and `progress-earns` (P207 to P209) were made from one run and had not been tried with a real model when this was written.

## How to run things

```bash
go build -o /tmp/ud ./cmd/untildone && go build -ldflags "-X github.com/KakkoiDev/untildone/internal/cli.forTests=yes" -o /tmp/udt ./cmd/untildone
```

```bash
go vet ./... && go test ./internal/... -count=1
```

```bash
cd tests/spec && UNTILDONE_BIN=/tmp/ud UNTILDONE_TEST_BIN=/tmp/udt JOBS=6 python3 run.py
```

```bash
UNTILDONE_BIN=/tmp/udt JOBS=4 python3 tests/fuzz.py
```

Each rule can be switched off: `UNTILDONE_WITHOUT=name,name`. A run explains itself in `.untildone/journal.jsonl` and `untildone log --full`; `transcript.jsonl` has every prompt and reply.
With a real model: [AGENT-GUIDE.md](AGENT-GUIDE.md) and [BENCH.md](BENCH.md).

## Rules for you

- Do not change a principle in AGENTS.md without the owner. Do not release anything.
- Never write a rule, a prompt or a card for one bench case. Do not open the runs of `bench/cases-validate` to make a rule: they are there to check the others, and have never been run.
- One model server at a time, and none beside a measurement that is running: ask first. Run programs written by a model only with a limit on time and memory for everything they start.
- A failing test is not made to pass by loosening it.

## What to hand back

A file `docs/REVIEW.md`, one entry for each finding, worst first:

- what goes wrong, in one sentence, and which of the five kinds above it is
- the smallest way to see it: a command, a task, or a fake model of a few lines
- the place in the code
- `proven` (you saw it happen) or `suspected`
- the simplest repair; taking something out is better than adding a rule

Say also what you looked at and found right, and what you did not look at. No finding is worth less for being about something this document calls solid.
