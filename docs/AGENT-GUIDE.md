# How to use untildone: a guide for an agent

For an AI agent (or a person) that hands work to untildone and must report truthfully what came of it. Commands were checked against
`--help` on 2026-12-29, and the parts about the end of a run on 2027-01-01 and, with a scripted model, on 2027-01-03. When this page and `untildone COMMAND --help` differ, the help is right; correct this page.

## The three phases

| Phase | Command | What comes out |
|---|---|---|
| Plan | `untildone plan --dir P` | `PLAN.md` and `TASK.md` with tests that the person confirmed |
| Implement | `untildone run P/TASK.md --dir P` | files, and a verdict |
| Verify | part of `run`: when every check passes, it repeats them and tries the rules of the task | the lines under `WHAT WAS TESTED` |

Without the talk: `untildone draft "GOAL"` writes a TASK.md to edit (its checks count as the model's, and the run as `UNPROVEN`, until the person has read them and the line `<!-- untildone draft: ... -->` is taken out; do not take it out for them), `untildone check` tries its checks without working, and
`untildone run TASK.md --dry-run` shows what a run would do.
The name of the task file is looked for from the folder you are in, not from `--dir`: from outside of `P` it is `P/TASK.md`.

## Write a task that can be proven

1. Name the file to write and the command that starts it: ``Write trades.py: `python3 trades.py FILE` prints ...``
2. Put an example into the folder: what goes in and what must come out. Give both the same name with another ending (`trades.txt`,
   `trades.out`), and say so: "trades.txt is an example, and trades.out is what is printed for it." Then the check is a comparison with
   the example, not something the model thought up. Is there more than one input, put the commands into a script and name what it prints: "try.out is what is printed for `bash try.sh`."
   A script ends with the exit code of its last command, and a check needs 0: when that command shows an error on purpose, put a line `true` behind it.
3. Say every rule that matters, best as a list with one rule on each line. Give an example for each rule that a program could easily get
   wrong: an example proves only what it reaches. `untildone plan` names the cases that no example shows and brings an input for each.
4. Programs are written in Python with its standard library. Say "in the Blood programming language" to get Blood; `blood` must then be on the PATH.
   Python 3.12 or later lets the report name the messages of the program that no check has seen.
5. Ask for no README, tests or handling of rare cases unless the person wants them.

## Run it

```bash
untildone run P/TASK.md --dir P --model flint-1.1 --url http://127.0.0.1:8099/v1 --ctx 16384 --think on
```

- `--think on` is for Flint. A thought ends at 1,000 tokens where the server can do that (llama.cpp); `--think 10000` allows 2,000. The default is off, and FrogNano needs it off.
- Without `--hours` the run works until every step is done or given up, and it ends by itself then. Give a limit only when the machine is needed
  again at a certain time: correct comes before fast (decision of the owner, 1 January 2027). A bigger project needs a few hours.
- Give `--ctx 16384` or more when the task has rules in sentences ("a member may have at most three books"). In a smaller window these sentences cannot be
  tried at the end, and a run whose rules were not all tried ends as `UNPROVEN`, also when the program is right (P718).
- What you give of `--url` (on this machine), `--model`, `--ctx` and `--think` is remembered; another address, `--server-cmd` and `--shell-prefix` (the sandbox) have to be given again. It is remembered in the folder: the next `run` or `rework` there uses it
  unless the command line, the environment or a settings file says otherwise. The key is never kept.
- The same command goes on after a stop. `--fresh` begins anew. `--rework N` is how often it takes up failures by itself (default 2).
- One model server and one run at a time on one machine. For several projects: `untildone queue add P/TASK.md --dir P`, then `queue run`; its exit code is 1 when one of them failed.
- `untildone ui` is the screen for people. An agent uses `status --json` and `log --json`.

## Read the result

| Exit code | Verdict | What to tell the person |
|---|---|---|
| 0 | `SUCCESS` | it passes; name what was tested, and every line with `NOT TESTED`, from `WHAT WAS TESTED` in the report |
| 4 | `UNPROVEN` | it is finished, but something is not proven, and the first line says what: nothing tested what some step made, only tests that the model thought up passed, or the rules of the task were not tried (then `--ctx 16384` or more). Give an example or a check of the person in the task, and it can be `SUCCESS` |
| 5 | `FAILED` | some check does not pass; the best version was kept |
| 2 | `FAILED` | the limit of `--hours` or `--attempts` was reached |
| 2 | none | a mistake in the command line: nothing was done |
| 3 | none | it could not run: model server, folder, options |
| 130 | none | stopped; the same command goes on |

- The report is `P/.untildone/report.txt`. Read it before you say anything about the result.
- `SUCCESS` says that the checks pass, not that the program is right. It was false for 1 or 2 of 50 small apps in each round and for each finished run of one
  bigger project, always over a rule that the example did not reach.
- Proof belongs to each step. A step that made a program, and that only a test of the model proves, makes the run `UNPROVEN`, and the first line names
  the step, unless a later check of the person runs that program. What can still be `SUCCESS` with `(the model thought this up)` under
  `WHAT WAS TESTED`: a step that made no program, a step that `rework` made of your words, and a step whose program a later check of the person
  starts without reaching what that step made: name these as unproven. A step with `WEAK CHECK` would also pass with an empty result.
- The finished program is run again, tried with other input and against the rules of the task only where a check compares it with an example
  (point 2 above). When a command is the only check (`--check COMMAND`), that command is all that was tried, and the report says so:
  `The program was NOT tried with other input`.
- `NOT TESTED, no check makes the program say this` names a message of the program that nobody has seen. Look whether the task asks for it.
- `NOT TRIED: no case could be run for N of the M rules in the task` names rules that only your own check can prove. The run is then `UNPROVEN` (P718): nobody has tried them. Another run does not try them again; look at these rules yourself, and for a task of the line say so with `queue rework ID --accept`.
- `rule-1.sh` with `rule-1.out` is a case that the model thought up and that the program did not pass. Read it: the model can be wrong.
- A check "the model thought up" is weaker than an example of the person. Say so when it is all there is.
- Try the program yourself on another input before you call it good.

## When it failed

1. Read `WHAT WENT WRONG` in the report: the step, the check and what the program printed.
2. See what happened: `untildone log --dir P --last 40`; every prompt and reply: `--full`.
3. Decide whose fault it is: **the check** (could a right program pass it?), **the task** (is a rule missing?), or **the program**.
4. Give it back with words: `untildone rework "the seconds must have two digits" --dir P`. Better, with proof:
   `untildone rework --step 1 --check "COMMAND" --dir P`.
   Give it `--hours` again: it is not remembered, and without it there is no time limit. `--model`, `--url` (on this machine), `--ctx` and
   `--think` are those of the last run in that folder, unless the command line, the environment or a settings file says otherwise.
5. Do not edit the program yourself and then report that untildone did it.

## Verify and bench

- **Verify** is the end of `run`: the examples are run several times and with varied input, and the model goes through the rules of the task
  and the messages that no check has seen. It writes a case for each. A case counts only when two answers that do not know the program agree
  against it, and is then repaired. This takes minutes, and it does not find every mistake.
- **Bench of a project** (planned): the **same finished program** is run many times: on every example and many varied inputs, to see that it
  always gives the right answer, never crashes, and how long it takes. The program is not built again (decided by the owner, 2026-12-29).
- **`untildone bench`** is something else. It measures the model and untildone, not a program: each case is built from the beginning several
  times, because a model answers differently each time, and tried with a hidden check. [BENCH.md](BENCH.md) has the format.

```bash
untildone bench check CASES
untildone bench run CASES --model flint-1.1 --url URL --runs 3 --hours 0.17 --out NAME.jsonl -- --ctx 16384 --think on
untildone bench show NAME.jsonl
```

One run for each case finds faults. It does not measure reliability: for that use `--runs 3` or more, and `bench compare`.
