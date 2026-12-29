# How to use untildone: a guide for an agent

For an AI agent (or a person) that hands work to untildone and must report truthfully what came of it. Commands were checked against
`--help` on 2026-12-29. When this page and `untildone COMMAND --help` differ, the help is right; correct this page.

## The three phases

| Phase | Command | What comes out |
|---|---|---|
| Plan | `untildone plan --dir P` | `PLAN.md` and `TASK.md` with tests that the person confirmed |
| Implement | `untildone run TASK.md --dir P` | files, and a verdict |
| Verify | **being built**; today `run` repeats every step's check at its end | see "Verify and bench" |

Without the talk: `untildone draft "GOAL"` writes a TASK.md to edit, `untildone check` tries its checks without working, and
`untildone run TASK.md --dry-run` shows what a run would do.

## Write a task that can be proven

1. Name the file to write and the command that starts it: ``Write trades.blood: `blood run trades.blood -- FILE` prints ...``
2. Put an example into the folder: what goes in and what must come out. Give both the same name with another ending (`trades.txt`,
   `trades.out`), and say so: "trades.txt is an example, and trades.out is what is printed for it." Then the check is a comparison with
   the example, not something the model thought up. With other names, or two input files, this does not work yet.
3. Say every rule that matters. What is not in the task or the example is not tested.
4. Programs are written in Blood. `blood` must be on the PATH.
5. Ask for no README, tests or handling of rare cases unless the person wants them.

## Run it

```bash
untildone run TASK.md --dir P --model flint-1.1 --url http://127.0.0.1:8099/v1 --ctx 16384 --think on --hours 1
```

- `--think on` is for Flint, whose server ends long thoughts itself. The default is off, and FrogNano needs it off.
- Always give `--hours` when nobody watches. Without it the run works until it is done.
- The same command goes on after a stop. `--fresh` begins anew. `--rework N` is how often it takes up failures by itself (default 2).
- One model server and one run at a time on one machine. For several projects: `untildone queue add TASK.md --dir P`, then `queue run`.
- `untildone ui` is the screen for people. An agent uses `status --json` and `log --json`.

## Read the result

| Exit code | Verdict | What to tell the person |
|---|---|---|
| 0 | `SUCCESS` | it passes; name what was tested, from `WHAT WAS TESTED` in the report |
| 4 | `UNPROVEN` | it is finished, but nobody checked the content of some step |
| 5 | `FAILED` | some check does not pass; the best version was kept |
| 2 | `FAILED` | out of time, or a mistake in the command line |
| 3 | none | it could not run: model server, folder, options |
| 130 | none | stopped; the same command goes on |

- The report is `P/.untildone/report.txt`. Read it before you say anything about the result.
- A check "the model thought up" is weaker than an example of the person. Say so when it is all there is.
- Try the program yourself on another input before you call it good.

## When it failed

1. Read `WHAT WENT WRONG` in the report: the step, the check and what the program printed.
2. See what happened: `untildone log --dir P --last 40`; every prompt and reply: `--full`.
3. Decide whose fault it is: **the check** (could a right program pass it?), **the task** (is a rule missing?), or **the program**.
4. Give it back with words: `untildone rework "the seconds must have two digits" --dir P`. Better, with proof:
   `untildone rework --step 1 --check "COMMAND" --dir P`.
5. Do not edit the program yourself and then report that untildone did it.

## Verify and bench

- **Verify** (being built): at the end of a run the finished program is run from start to end on the examples of the person, and on
  variations of them. The verdict rests on the examples.
- **Bench of a project** (planned): the **same finished program** is run many times: on every example and many varied inputs, to see that it
  always gives the right answer, never crashes, and how long it takes. The program is not built again (decided by the owner, 2026-12-29).
- **`untildone bench`** is something else. It measures the model and untildone, not a program: each case is built from the beginning several
  times, because a model answers differently each time, and tried with a hidden check. [BENCH.md](BENCH.md) has the format.

```bash
untildone bench check CASES
untildone bench run CASES --model flint-1.1 --url URL --runs 3 --hours 0.17 --out runs/NAME.jsonl -- --ctx 16384 --think on
untildone bench show runs/NAME.jsonl
```

One run for each case finds faults. It does not measure reliability: for that use `--runs 3` or more, and `bench compare`.
