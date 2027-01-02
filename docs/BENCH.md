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

A model may stop everything with the name untildone (`pkill untildone`), and the system does not say who sent a signal. So a SIGTERM that comes while a
command of a model runs does not stop the bench; it says so, and the next one does. Ctrl-C always stops it. `pkill -9` cannot be survived: the same
command goes on.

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
  alone (`cd` and variables do not last). As in a run, the pipe into `grep` and `head` is read to its end, so `program | grep -q x` does not fail by
  chance because `grep` was through first. For more, put a program into the case: `python3 "$CASE/test.py"`. `$CASE` is the folder of the case.
- The lines run in a copy of the finished folder, so they may change files. That is the way to find out whether a program really reads its input.
  A line that starts more than 300 processes or takes more than half of the memory is ended and has failed, as in a run.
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
  the runs in a container with `-- --shell-prefix`. With `--jobs` above 1 other runs are at work while a hidden check runs: its text is in no list of
  processes, but the programs that it starts are, and the folders of the other runs lie beside the one of a run.
- **Speed in general.** Times are about this machine, with what else it was doing. `--jobs` changes them, too.

## One rule at a time

Every rule of untildone is there because a run went wrong without it. Whether it helps on the whole is another question, and only a
measurement answers it. Change one thing, measure, then change the next: five rules were once added between two measurements, the second
was no better than the first, and nobody could say which rule had helped and which had done harm.

A new rule gets a switch, and `UNTILDONE_WITHOUT` turns rules off for a measurement:

    untildone bench run cases --runs 5 --out with.jsonl
    UNTILDONE_WITHOUT=sound-plan untildone bench run cases --runs 5 --out without.jsonl

Each rule is in one group with one purpose (`internal/worker/groups.go`). A group is switched like a rule, `all` is every group, and what has a `+`
before it stays on:

    UNTILDONE_WITHOUT=all untildone bench run cases --runs 2 --out core.jsonl
    UNTILDONE_WITHOUT=all,+act untildone bench run cases --runs 2 --out core-act.jsonl

| Group | What it does |
|---|---|
| `guard` | What is the person's, and what was finished, stays as it was |
| `plan` | The task is cut into steps that fit it, and a big program into parts |
| `sight` | The model is shown what it needs: the whole task, the program it works on, its own last words |
| `act` | The model writes instead of looking and thinking |
| `slips` | Small slips in a command or a file are mended or said, without a turn |
| `explain` | A failing check says what is wrong |
| `persist` | Work goes on as long as it gets farther, and nothing that is good is thrown away |
| `example` | The example of the person is the check |
| `proof` | A check that proves nothing does not count |
| `inputs` | The finished program is tried with other input than the example |
| `rules` | Each rule of the task is tried with a case |
| `rework` | What a person says of the finished work is repaired and kept |
| `blood` | Programs in the Blood language |

    untildone bench compare without.jsonl with.jsonl

The rules that have a switch: `closed`, `examples-stay`, `sound-plan`, `both-ways`, `strict-spaces`, `right-file`, `earned-done`, `proven-only`, `honest-words`, `clean-proposals`, `compiles-is-weak`, `asked-plan`, `users-words`, `short-do`, `not-the-task`, `truth-stays`, `folder-input`, `first-difference`, `no-theory`, `straight-to-file`, `short-action`, `exact-ends`, `typed-only`, `runs-blood`, `only-blood`, `mend-line`, `blood-reads`, `as-told`, `text-is-bytes`, `job-cards`, `given-example`, `url-example`, `told-example`, `final-look`, `uses-input`, `familiar-calls`, `neither-again`, `python-first`, `parts-first`, `mend-parts`, `mend-earlier`, `mend-later`, `unasked-data`, `tried-rules`, `parts-in-sight`, `missing-names`, `hidden-error`, `scratch-file`, `parts-stay`, `each-file`, `several-stay`, `all-in-sight`, `last-words`, `cut-at-quote`, `linux-cat`, `right-lines`, `progress-earns`, `room-to-run`, `agreed-parts`, `thought-plan`, `own-names`, `said-pair`, `own-markup`, `room-to-write`, `shown-program`, `looked-up`, `moved-on`, `same-braces`, `passed-on`, `think-to-act`, `act-now`, `whole-source`, `write-quietly`, `search-here`, `line-above`, `whole-commands`, `starts-too`, `brief-thought`, `file-ends`, `exit-code`, `shown-test`, `blood-checks`, `broke-says`, `fail-first`, `byte-is-text`, `package-run`, `own-status`, `shown-pair`, `known-files`, `made-before`, `heard-first`, `saved-output`, `tests-stay`, `shown-type`, `time-share`, `another-check`, `later-tests`, `where-it-stopped`, `worked-out`, `mended-drafts`, `whole-examples`, `whole-output`, `required-files`, `unseen-program`, `later-examples`, `own-answers`, `used-there`, `still-broken`, `exit-meant`, `plain-diff`, `all-commands`, `case-echo`, `silent-refusal`, `hinted`, `suspects-first`, `plan-gaps`, `unrun-lines`, `unrun-cases`, `prose-rules`, `plain-cases`, `doubt-ends`, `hands-free`, `mend-not-add`, `case-again`, `second-case`, `script-input`, `same-rows`, `data-afresh`, `shown-refusal`, `says-untried`, `empty-said`, `case-runs-it`, `garbled-case`, `case-complete`, `unasked-input`, `linux-sed`, `second-programs`, `own-proof`, `own-step`, `words-in-source`, `loaded-later`, `only-seen`, `not-as-it-is`, `stale-name`, `server-loads`, `rest-of-rules`, `one-line`, `said-otherwise`, `own-venv`, `test-of-all`, `fine-is-fine`, `no-blind-draws`, `more-to-read`, `words-stay`, `other-languages`, `other-lines`, `said-commands`, `kept-not-typed`, `said-to-its-end`, `named-tests`, `case-example`, `left-out-said`, `wishes-counted`, `long-line-marked`, `started-program`, `whole-answer`, `lines-missing`, `nothing-said`, `answer-came`, `kept-between`, `to-the-end`, `asks-for-answer`, `same-folder`, `aside-stays`, `last-starts`, `made-stays`, `shell-words`, `marks-back`, `exit-in-test`, `second-start`, `other-arguments`, `blind-write`, `small-edits`, `own-refusal`, `real-data`, `looks-on`, `closing-thought`, `checks-stay`, `case-script`, `sign-joined`, `self-made`, `unseen-signs`, `piped-refusal`, `program-inputs`, `kept-as-told`, `their-script`, `wrapped-lines`, `spoken-input`, `asked-over-guess`, `no-way-around`, `not-from-before`, `plain-messages`, `missed-file`, `broke-stays-said`, `whole-task`, `earlier-part`, `checks-in-order`, `plain-written`, `lines-too-many`, `no-session`, `other-starts`, `no-tests-ran`, `other-tests`, `brief-fits`, `told-refusal`, `plain-input`, `only-exit`, `case-in-folder`, `part-is-used`, `ordered-away`, `name-as-told`, `old-output`, `not-in-pipe`, `rules-go-on`, `real-names`, `only-the-end`, `said-since`, `left-example`, `yes-counts`, `third-judge`, `stays-here`, `starting-test`, `same-way`, `filled-in`, `yes-seen`, `own-example`, `example-answer`, `plan-places`, `proof-stays`, `ends-seen`, `known-form`, `errors-seen`, `no-answer`, `any-two-answers`, `every-suspect`, `task-decides`, `every-example`, `listed-files`, `taken-away`, `said-gone`, `only-gone`, `broken-again`, `test-what-runs`, `said-names`, `returned-messages`, `shown-thoughts`, `thinks-when-stuck`, `thinks-after-a-miss`, `beside-lists`, `asked-size`, `untried-counts`, `confined`, `outside-said`. A name that is no rule is refused. The
journal of a run names what was off (`worker_start`, `without`). One run of a case says little: the plan of a small model for the same task
differs from run to run, so take five runs or more, and look at the rule in the part of the work that it touches (a rule about plans: at the
plans) before you look at the end result, which every other part of the run moves too.

## Settings

What you have in `~/.config/untildone/config` counts, because it counts when you work: the bench is about your setup. It is read once at the start,
handed to every run as options, said on stderr and written into each line of the results (`setup.options`). So changing the file in the middle changes no run,
and a later bench with another content does not mix with these results. `UNTILDONE_CONFIG= untildone bench run ...` leaves the file out.

An `untildone.conf` in the folder where you start the bench does not count, because the runs are not there. One in the `start/` of a case belongs to the case,
as its other files do; what is in your own file or after `--` comes before it.

A server that wants a key: `--api-key-file FILE`, or `UNTILDONE_API_KEY`. The key is not kept.

## The files

`bench-results.jsonl` (`--out`) gets one line per finished run and is never rewritten. A file holds one setup: the same untildone, server and options; the
bench refuses to mix. More models, cases and runs can be added. A changed case is a new case, and its old runs are left out. A line holds what is needed
to repeat the run: version and hash of the program, model, server address without password, options, a hash of the case, cores and memory. Your name,
your home folder, the name of the machine and keys are taken out. (If `--bin` is a script around another program, the hash is that of the script.)

`bench-results.runs/` has the folder of every run, for `untildone log --dir`, with the failed lines in `.untildone/hidden-check.log`. It holds every word
of the model and your files: look before you share it. You can delete it; the results stay.

Untildone itself is only used from the outside: the program, its exit codes and the files of [SPEC.md](../SPEC.md). So `--bin PATH` can measure another
version, and two files then say whether a change made it better. If untildone breaks down, that is written in the report, and is not blamed on the model.

## For programs

`--json` puts one JSON value on stdout; messages are on stderr. New fields may be added; none is renamed or taken away.

- `run` and `show`: an object with `models`, `broken_cases` (`case`, `why`), `setup`, `machines`, `rows_of_older_cases`, `unreadable_lines` and perhaps
  `could_not_run`. Each model has `model`, the rates `finished`, `answered`, `passed`, `said_done_but_check_fails` and `harness_stepped_in`, then
  `of_these_with_a_warning`, `stepped_in` (event: how often), `untildone_broke_down`, `saw_the_hidden_check`, `median_seconds`, `longest_seconds` and `cases`.
  A rate is `n`, `of`, `rate`, and its 95% range `low` to `high`.
- `compare`: a list with one object per pair: `a` and `b` (models as above, with the runs that were compared), `cases`, `runs_left_out_a`, `runs_left_out_b`,
  `passed_b_minus_a` (`value`, `low`, `high`), `verdict` (`a`, `b` or `not shown`), `setup_differs`.
- `check`: a list of `case`, `broken` (why; empty when it is fine), `has_solution`.

Exit codes: 0 all runs are done, however good; 1 done, but a case is broken or a run could not run; 2 a typing mistake; 3 it could not run; 130 interrupted.
