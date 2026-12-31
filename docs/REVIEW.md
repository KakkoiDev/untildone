# Independent review of untildone

2026-12-31, branch `blood`, commit `8842ca4`. The initial review did not change the harness. Findings are ordered by the handoff's failure kinds. The reproductions below were run as temporary tests in `internal/worker`; that test file was removed after the review. `go test ./internal/worker -run 'TestReview' -count=1` passed with all three reproduced behaviors. A passing reproduction test here confirms what the code does, not that the behavior is correct.

## Follow-up: a short run skips the only check against a typed answer

- **Kind:** false `SUCCESS` (1).
- **What goes wrong:** `finalLook` skips all variations of the person's example when fewer than 90 seconds remain. A program that always prints a numeric example answer can evade `typedIn` (which looks for words shared with the input) and finish with exit 0, although it does not compute the task's result.
- **Smallest way to see it:** The full fake-server test `test_short_run_cannot_call_a_typed_answer_success` supplies `n.txt` with three lines, expected output `3`, and a model that writes `last.py` to read the file and print `3` regardless of its contents. With `--hours 0.01`, the pre-fix binary reported `SUCCESS` and exit 0; the repaired binary reports `UNPROVEN` and exit 4.
- **Place:** `internal/worker/finallook.go`, `internal/worker/run.go`, `internal/cli/verdict.go` and `internal/cli/run.go`.
- **Status:** **proven** with a complete fake-server run before and after the repair. No real-model measurement was made.
- **Simplest repair:** When a compared program cannot be tried on varied input before the deadline, record that fact and withhold `SUCCESS`.

## Follow-up: a passing check hides a missing file

- **Kind:** false `SUCCESS` (1).
- **What goes wrong:** `check` accepts a passing command even when another file the step says to write is absent. `workOn` can then finish the step before any turn, and the final verdict says `SUCCESS`.
- **Smallest way to see it:** In a full fake-server run, `a.txt` already exists and the step says `Write a.txt and b.txt | test -s a.txt`; `b.txt` is missing. Before the repair the run ended with `SUCCESS`, exit 0, and zero turns. After the repair it ends with `FAILED`, exit 5, while `b.txt` remains missing. The focused Go test also checks that the same check passes once both files exist.
- **Place:** `internal/worker/checks.go`, `check`; `internal/worker/run.go`, `workOn` and `lastLook`.
- **Status:** **proven** with a complete fake-server run before and after the repair.
- **Simplest repair:** Make a passing check fail when a file explicitly required by the step is still missing.

## 1. An unchecked example can disappear from the final verdict

- **Kind:** false `SUCCESS` (1).
- **What goes wrong:** `notCompared` returns no warning as soon as *any* check compares an example, or *any* step has `check_from: user`. It does not establish that each example supplied in the task was checked. A program can pass one example and fail another while the final verdict still has the inputs for `SUCCESS`.
- **Smallest way to see it:** In a worker test, give the task `Make app.py. a.in and a.out are examples. b.in and b.out are examples.` and create those four files. `w.notCompared()` initially returns an example. Set the only step's check to `sameAs("python3 app.py a.in", "a.out")` with `CheckFrom = "model"`; `w.notCompared()` now returns `nil`, although `b.in`/`b.out` remain unchecked. The same happens with the unrelated user check `test -s app.py`. A program that prints the right answer only for `a.in` illustrates the resulting false success path: that check passes, `Untested` finds no untested step, and `verdict` has no `NotCompared` reason to withhold `SUCCESS`.
- **Place:** `internal/worker/shownpair.go`, `notCompared`; `internal/worker/run.go`, `lastLook`; `internal/cli/verdict.go`, `verdict`.
- **Status:** **proven** for the unchecked-example state; **suspected** for a full-run false `SUCCESS`. The verdict path was traced in code, but no complete fake-server run was made.
- **Simplest repair:** Compare each task example with the comparisons actually present in passing checks. Report each unmatched pair as unproven. A user check should suppress this warning only when it checks that pair.

## 2. Scratch cleanup can delete a file a person added during the run

- **Kind:** work of the person lost (3).
- **What goes wrong:** `clearScratch` calls `os.Remove` on `debug.py` when it was absent from the original snapshot, without knowing who created it. A person who adds that file while the program's parts are being repaired loses it at the end of an attempt, with no copy in `set-aside/`.
- **Smallest way to see it:** In a worker test, make steps for `part.py` (`PartOf = "main.py"`) and `main.py`, save the original snapshot with neither `debug.py` nor that name in a step, then create `debug.py` containing `my notes`. `w.scratch(w.partFiles(mainStep))` returns `debug.py`; `w.clearScratch(mainStep)` removes the file. This was reproduced.
- **Place:** `internal/worker/parts.go`, `scratch` and `clearScratch`; called from `internal/worker/run.go`, `workOn`.
- **Status:** **proven** for deletion of a newly added file. The test simulated an external addition; it did not run a concurrent human edit.
- **Simplest repair:** Move the scratch file into `set-aside/` instead of deleting it. That preserves an external addition without needing to infer who wrote it.

## 3. Progress credit makes the no-answer allowance nine times `--effort`

- **Kind:** tries wasted (5).
- **What goes wrong:** `spent` first triples the limit when a required file is missing, then allows progress credit of twice that tripled limit. Thus an unfinished step can consume `9 × --effort` tries in one round. P7 says no-answer steps get `3 × --effort`; P209 says progress can grant up to three times as many in all. With default `--effort 30`, this path permits 270 tries before a step is settled. `--rework` can grant further rounds. The run's `--hours` deadline still bounds wall time.
- **Smallest way to see it:** In a worker test with `Effort = 10`, a step saying `Write missing.py` with that file absent and `Farthest = 89` is not spent at `Turns = 89`; it is spent at `Turns = 90`. This was reproduced. `Farthest` is recorded when a failed check gets farther after a file change, so the state is reachable if a multi-file step improves a check while another required file remains absent.
- **Place:** `internal/worker/run.go`, `spent` and `produced`; `internal/worker/turn.go`, progress recording.
- **Status:** **proven** for the allowance calculation; an end-to-end run that spends all 90 tries was not made.
- **Simplest repair:** Cap a no-answer step at `3 × --effort` for the round after applying progress credit. If nine times is intended, specify and test that explicit budget instead.

## Looked at and found right

- The step budget calculation has a finite cap when `--effort` is positive; I found no unbounded retry loop in `spent` itself. `--rework` has a round counter and requires time left.
- `sameAs` puts the program in a pipeline and commands run with `pipefail`, so a program that prints the expected text and then exits with an error does not pass that generated check.
- `workspace.Run` caps a command's timeout to the remaining run time, with a separate bounded allowance for final checks after the deadline.
- The Python check probe's diagnostics are written to stderr or `.untildone/said`; I did not find a direct path in the inspected hooks that rewrites stdout or changes the program's exit code.

## Not looked at

- No real-model measurements, full fake-server run, full contract suite, fuzz suite, or sustained queue run were made. No model server was started.
- I did not audit the whole supervisor, queue, CLI argument parser, every rule interaction, or the complete Python probe behavior under third-party debuggers and test runners.
- I did not inspect validation-case runs or change rules, prompts, tests, or product code.
