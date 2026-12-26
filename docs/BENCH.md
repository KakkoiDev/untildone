# untildone bench

How reliable is this model, with this setup, at tasks like mine? The bench gives a model the same tasks many times, each time in a fresh folder, and
checks what it left behind with commands that it never saw.

```bash
untildone bench init                                    # three small example cases, in the folder bench
untildone bench run bench --model qwen3:1.7b            # every case three times, then the report
untildone bench run bench --model qwen3:1.7b --runs 10  # the seven that are missing, and the report again
untildone bench compare small.jsonl large.jsonl         # is one better, or is it chance?
```

Ctrl-C, a crash or a reboot cost nothing: the same command goes on where it was.

## A case

```
sum/
  TASK.md            the task, as for `untildone run`; the model sees it
  hidden-check.txt   one command per line; the model never sees it
  start/             optional: the files that are there at the beginning
  solution/          optional: the whole folder as it could be at the end
```

```bash
# hidden-check.txt. Lines run one after the other, and all must exit with 0.
grep -qx 50 result.txt
# Other numbers: a script that only prints 50 fails here.
printf '1\n2\n4\n' > numbers.txt && python3 sum.py | grep -qx 7
```

Before, after, and how to tell: more is not needed, and all of it can be written by hand.

- **One command per line, and not a script**, because in a script only the last line would count, and `set -e` passes over `! grep`. Each line stands
  alone (`cd` and variables do not last). For more, put a program into the case: `python3 "$CASE/test.py"`. `$CASE` is the folder of the case.
- The lines run in a copy of the finished folder, so they may change files. That is the way to find out whether a program really reads its input.
- **Ask only what TASK.md asks.** A hidden check that wants more measures your wording, not the model.
- **Write a solution.** Without one nobody knows whether the check can pass at all. `cp -r start solution`, then do the work yourself.

`untildone bench check` tries the cases without a model. A case is *broken* when its hidden check passes before any work, cannot run, does not end, or
does not accept its own solution. `run` looks at that too, and a broken case is reported and counts for no model. `bench/cases` has 20 examples.

## Reading the result

| | |
|---|---|
| Finished by itself | it came to an end without a limit or a breakdown (exit 0, 4 or 5) |
| Every step answered | and no step was left without any answer, right or wrong |
| Hidden check passed | the work is right, as far as your check can tell |
| Said "done", but the hidden check fails | **the number to look at first**: how often you would have been told that it is fine when it is not. Of the runs that said "done" |
| The harness had to step in | loops, useless replies, dead servers: how much help this model needs, and why |
| Time | of the work alone; waiting for the server before a run is not in it, and nor is the hidden check |

"17/20, 85%, 64 to 95%" means: 17 of 20 went well, and the true rate is probably (95%) between 64 and 95%. This is a Wilson interval. With 3 runs it is so
wide that it says nearly nothing. `compare` names a winner only when the range of the difference leaves out zero (Newcombe's interval, on the cases that
both have, each as often on both sides). Otherwise it says about how many runs it would take.

## What it does not tell

- **How it is on other tasks.** The ranges are about these cases. Ten runs of three cases are thirty runs, but still only three tasks. More cases help more
  than more runs.
- **Whether the work is good.** Only whether your commands accept it.
- **That a model could not cheat.** The run works far from the cases, and nothing it is given names them. But there is no sandbox: a model that searches the
  whole disk can find them. Runs where the check, or its place, was in what the model read are reported and do not count as passed. To be sure, put
  the runs in a container with `-- --shell-prefix`.
- **Speed in general.** Times are about this machine, with what else it was doing. `--jobs` changes them, too.

## The files

`bench-results.jsonl` (`--out`) gets one line per finished run and is never rewritten. A file holds one setup: the same untildone, server and options; the
bench refuses to mix. More models, cases and runs can be added. A changed case is a new case, and its old runs are left out. A line holds what is needed
to repeat the run: version and hash of the program, model, server address without password, options, a hash of the case, cores and memory. Your name,
your home folder, the name of the machine and keys are taken out. (If `--bin` is a script around another program, the hash is that of the script.)

`bench-results.runs/` has the folder of every run, for `untildone log --dir`, with the failed lines in `.untildone/hidden-check.log`. It holds every word
of the model and your files: look before you share it. You can delete it; the results stay.

Untildone itself is only used from the outside: the program, its exit codes and the files of [SPEC.md](../SPEC.md). So `--bin PATH` can measure another
version, and two files then say whether a change made it better. If untildone breaks down, that is written in the report, and is not blamed on the model.

Exit codes: 0 all runs are done, however good; 1 done, but a case is broken or a run could not run; 2 a typing mistake; 3 it could not run; 130 interrupted.
