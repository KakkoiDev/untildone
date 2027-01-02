# The contract of untildone

What untildone does, seen from the outside: commands, files, requests to the model server. The first version was a Python program (its last
commit is `bfac128`); this describes the one in Go that took its place.

- **MUST** is used only for what a test can see from the outside. The promises (section 10) are all MUST.
- `tests/spec/` tries the promises: `python3 tests/spec/run.py` builds the program of this folder, `UNTILDONE_BIN=/path/to/untildone` takes another one.
- `tests/cases/*.json` holds the pure rules as tables of input and output (section 9). A row with `"odd": true` is what the code does today
  although it looks like an accident.
- What is called *private* here may change at any time. Nothing else may read it.

## 1. Words

- **Step**: a piece of the work, with a **check**: a shell command that exits 0 when the step is done.
- **Attempt**: one conversation with the model about one step. **Turn**: one usable or useless reply to "what is your next action"; the first one of an attempt can begin without that question (8.3).
- **Tries** of a step: the larger of its attempts and (its turns + its draws). A **draw** is another version of a file tried by the harness (8.6):
  a whole file counts 1, a changed line 0.25.
- **Project folder**: where the work happens. **Records**: the folder `.untildone/` in it.

## 2. Commands

`untildone --version` prints `untildone X.Y.Z`. An unknown command or option exits with 2 before anything is done or written.

| Command | Does | Exit codes |
|---|---|---|
| `run [TASK] [options]` | Works on a task until it ends. TASK is the name of a file, or the goal itself. Without TASK: continue what the folder was doing | below |
| `rework [WHAT IS WRONG] [--step N] [--check CMD] [options of run]` | Has what failed, or what the person says is wrong, repaired (P161) | as `run`; 3: nothing to repair, or no such step |
| `draft [GOAL] [--out TASK.md] [--force] [--dir] [--url] [--model]` | Asks the model for steps and checks and writes them as a TASK.md. Without GOAL: a template | 0; 3: the file exists (and no `--force`), no server, or (with GOAL) a run works in the folder |
| `plan [PROBLEM] [--dir] [--search auto] [--search-url] [--no-search] [--answers FILE] [--url] [--model]` | A talk with a person that ends in PLAN.md and TASK.md, and in the line if they want; below | 0: approved and written; 2: a mistake, or nobody can answer; 3: no server; 130: stopped, everything is kept |
| `check [TASK.md] [--dir]` | Tries every check on the files as they are, 60 s each | 0; 1: some check has a problem; 3: no such file, or a run works in the folder now |
| `queue` | Shows the line | 0 |
| `queue add TASK [--dir] [--check] [--first]` | Puts a task in line | 0; 3: no such file, or home folder |
| `queue run [--slice 1] [--watch] [options of run]` | Works through the line | 0: all finished, none `FAILED`; 1: some failed (P712); 3: a runner exists; 130: stopped |
| `queue stop` | Ends the runner, from anywhere; also a task that works on after its runner was killed | 0: none runs now; 1: it did not stop within 60 s |
| `queue remove ID` | Takes a task out | 0; 1: no such ID |
| `queue rework ID [WORDS] [--step N] [--check COMMAND] [--accept]` | Puts a task that is over back in line: what `rework` does, when its turn comes (P713) | 0; 2: no such ID, or it is not over; 3: nothing to repair |
| `queue move ID PLACE` | Gives a waiting task another place: `first`, `last`, `up`, `down`, `before ID`, `after ID` | 0, also when it is there already; 2: no such ID, or it cannot be moved |
| `log [--dir] [--full] [--last N]` | The journal, one event per line; `--full`: the transcript | 0; 1: nothing has run here |
| `status [DIR]` | The report | 0; 1: nothing has run here |
| `ui` | The screen in the terminal | 0; 1: there is no terminal |
| `bench init\|check\|run\|show\|compare` | Measures a model: `docs/BENCH.md` | named there |

**Exit codes of `run`.** 0: every check passed, all together, at the end. 4: it is there, but not proven: for some step only a file was looked for, or nothing at all, or no check compares the
result with the example, or the last look found a reason to doubt (`UNPROVEN` in the report). 5: finished, but some step was given up, or its check never passed and was dropped (P54). 2: the limit of `--hours` or `--attempts` was reached. 3: it could not run. 130: interrupted.

| Option of `run` | Default | |
|---|---|---|
| `--check CMD` | | the check for a goal; for a file, the check of its last step; a mistake (3) when that has another one (P344) |
| `--dir` | `.` | project folder; it is created. Not the home folder, not `/` |
| `--url` | `$UNTILDONE_URL`, else `http://127.0.0.1:11434/v1` | |
| `--model` | `$UNTILDONE_MODEL`, else the first of the server | |
| `--server-cmd` | | start and restart this model server |
| `--hours` | 0 = none | counted from the start of this command |
| `--attempts` | 0 = none | per open step |
| `--effort` | 30 | tries for one step |
| `--rework` | 2 | rounds in which it takes up again by itself what did not end well (P128); 0: none |
| `--strict` | off | the same as `--effort 0`: no step is given up for lack of success |
| `--protect PATTERN` | | repeatable; `*` also matches `/`; a folder means all that is in it. Seen from the project folder, or from the current one when it is there. It stays with the task, also when it goes on or its steps are changed; what is given later comes to it |
| `--ctx` | the server's, at most 16384 | tokens |
| `--shell-prefix` | | words put in front of `bash` for every command and check |
| `--turns`, `--stall-turns` | 8, 4 | turns of one attempt; turns in a row without anything new |
| `--command-seconds`, `--check-seconds` | 120, 300 | with `--hours` less in a short run (P178) |
| `--first-token-seconds`, `--idle-seconds`, `--turn-seconds` | 180, 45, 300 | the first and the last double when a slow server hits them |
| `--think on\|off\|N` | off | `on`: the model thinks, up to 1,000 tokens where its server can end a thought; `N`: characters of thought per turn; `off` is 0 |
| `--no-constrain` | off | send no schemas |
| `--quiet` | off | print nothing, except why it could not run |
| `--fresh` | off | begin the same task anew; needs TASK, not for `queue run` |

**`plan`** has six stages (`PROBLEM` in the command is the answer to the first question of a new plan): PROBLEM, UNDERSTANDING, OPTIONS, CHECKLIST, TESTS, APPROVAL. The program asks the questions, the model only proposes, and nothing
is part of the plan or a test before the person has said yes. `back` goes one stage back, `quit` or the end of the input stops, `?` explains the stage. For the
options the web is searched unless `--no-search`, `--search none` or the settings say otherwise: the words of each search are shown as they are sent.
`--search` is `auto` (Context7, GitHub, Stack Overflow, Hacker News and Wikipedia at the same time, in one list; one that refuses is missed), `duckduckgo`, `github`, `searxng` or `none`; `searxng` needs `--search-url`. A search has at most 4 words. What an option needs is looked for on this machine and not run; an address that was not found by the search is left out.
Tests are `examples/stepN-K.in` and `.out`, or files that the person names; their comparison is tried at once and must fail then.
`--answers FILE` takes the answers from a file, one per line (an answer that may have many lines ends with an empty one); `-` is stdin. The work never begins by itself.

**Environment.** `UNTILDONE_URL`, `UNTILDONE_MODEL`; `UNTILDONE_SEARCH`, `UNTILDONE_SEARCH_URL`: as the options of `plan`; `UNTILDONE_API_KEY`: sent as `Authorization: Bearer ...`; `UNTILDONE_QUEUE`: the queue file.

**TASK is a file** when a file with that name exists, looked for from the current folder. A TASK that ends in `.md`, has no space in it and does not
exist is an error, not a goal; `.markdown`, `.txt` and the name of a folder, too. `check` looks in the current folder first, then in `--dir`. `draft` with `--dir` writes only in that folder: a TASK.md
in the current one is neither changed nor counted as "already there". The project folder of `run` is the current one; `queue add` takes the folder of
the file.

**Same task or another?** The task is the same when goal, steps and the user's checks are; then the work continues. Otherwise, or with `--fresh`, `state.json`,
`journal.jsonl` and `original/` move to `previous-<unix time>/` and it starts anew; when only the steps were changed, those that are finished stay finished (P371). When a run is continued, all options are those of the new
command line, but what was given up stays given up.

**The report** (`run` prints it at the end, `status` at any time, `report.txt` holds the last one). When the run has ended, it begins with the verdict (P160). Then:
`<status>: <done>/<all> steps, <n> turns, model <name>` (`stopped` for a `running` that nobody works on, `done, not proven` for a `done` below `UNPROVEN`). Then one line per step, `  [x] 1. <first line of the step, 90 characters>  attempts <n>, turns <n>`:
`[x]` done, `[~]` given up with an answer, `[!]` given up without one, `[ ]` open. Where the user gave no check it ends in
` (the model wrote this check)`, ` (checked only that the file or folder is there, or gone)` or ` (no check: only the model's word)`.
A step that is done after 0 attempts and 0 turns says that its check passed without any work.
`[-]` is a step of a plan for which there is nothing to do (P129): ` (nothing to do: data/orders.csv is what step 1 is checked against)`. It counts as done, and not in the exit code.
A line `DROPPED CHECK:` below a step has the check of the model that never passed and was dropped (P54).
Then the names of the user's files that changed, of the new files, and what the harness had to do.

### For people and for other programs

Only the version in Go does what this part and the promises P100 to P109 say; `docs/CLIG.md` has the reasons. A program SHOULD read `--json` or the
files of sections 4 and 5; the texts for people may change.

- **stdout** has the result: the report, the log, the line, the findings of `check`, help that was asked for. Everything else is on **stderr**.
- `status --json`: an object with `status` `goal` `model` `turns` `created` `ended` `why` `trouble` as in `state.json` (`""` or 0 when not there), `active` (true: a run works
  here now), `folder` (full path), `changed` (the user's files that are different or gone
  now, and have a copy in `original/files`), `verdict` (P160), `read` (the documents that a person has to read, P180), `unconfined` (only when the commands of the last run could write outside of the project folder: why, P1162), `no_copy` (the same, without a copy), `lost` (the files that the report names with `LOST?`: `name`, `gone`: deleted or not, `copy`: where it still is), and `steps`, each with `id` `text` `check` `check_from` `status` `empty` `ticked` `weak` `no_work` (`""` or why there is nothing to do for it) `attempts` `turns` `last_check`.
- `log --json`: the lines of `journal.jsonl` (section 6), one object per line; with `--full` those of `transcript.jsonl` (section 5). `--last` counts as always.
- `queue --json`: the list of section 4 in the order in which the tasks run, `[]` when it is empty.
- When there is nothing to show, stdout is empty and the exit code says why. New fields may be added; none is renamed or taken away.
- `--no-color` and `--no-input` go with every command (`ui` takes only `--no-color`). `-f` is `--force`, `-n` `--dry-run`, `-q` `--quiet`. The options named in this part are not found by
  their beginning, so that the beginnings of the older ones keep their meaning.
- `run -` and `check -` read the task from stdin, `draft --out -` writes to stdout.
- `--api-key-file FILE` (`run`, `draft`, `plan`): the key is the content of the file, `-` is stdin. It comes before `UNTILDONE_API_KEY`.
- **Settings.** `$XDG_CONFIG_HOME/untildone/config` (else `~/.config/untildone/config`) is for the user (`UNTILDONE_CONFIG` names another file; empty: none), `untildone.conf` in the project folder for the project. One
  `name = value` per line, `#` begins a comment line; the names are the long options of `run` without `--`; an option without a value is `yes` or `no`. `draft` and `plan` take from them what
  they know; `search`, `search-url` and `no-search` are for `plan` alone. The option comes first, then the environment, the project, the user; `protect` adds up. The project file cannot set `url`, `api-key-file`,
  `server-cmd`, `shell-prefix`, `search`, `search-url` or `no-search`, neither file `check` or `dir`. A mistake in a file exits with 2. `untildone.conf` is protected like TASK.md (8.5); after a run that was killed it is read when it is as the user left it.
  In `ui` what the user chose on its page Settings counts as an option.

## 3. TASK.md

- Nothing a person sees in the file may get lost: what is no step belongs to the goal, or to the step it follows.
- A line that begins with `#`s and a space is a heading. `Steps`, `手順` or `ステップ` (any case, any level, more words may follow), or a line of its own
  `Steps:`, begins the steps. Another heading ends them if it is of the same level or higher; its text, without the `#`s, is goal.
- In the steps each item (`-`, `*`, `+`, `1.`, `1)`, with or without `[ ]` or `[x]`) is a step. An item with a box is a step
  anywhere. Without a `Steps` heading and without boxes, the items of the kind (`-` or `1.`) that has the first `check:` below it are the steps.
- A step that the user ticked (`[x]`) and that has no check counts as done and is left alone: `status` is `done`, `check_from` is `none`, `ticked` is true,
  and the report ends its line in ` (ticked by you, not checked)`. With a check, the check decides, whatever is ticked. Only the ticks at the beginning
  of a task count. One that is changed later does not, because a model can write it too; `run TASK.md` then says so and goes on.
- After a step, a line indented by 2 spaces or a tab, also an item (2 more than the item of the step), and a line right below it, is more text of that step.
  `check: command` (any case, also as an item, also in bold as `**Check:** command`) is its check; backquotes around the command are dropped, and a full stop behind them; several commands in backquotes on one line with nothing but `,` `;` `&&` `+` `and` `then` between them are all checks. The command may
  also be on the next line or in a code block, and it may go on below its line: until the backquote that opens it is closed, or after a `\`, a `|` or a `&&` at its end. Further commands in backquotes, each alone on the next line, are checks too, and so is every line below a `check:` without a command that is moved in further than it. All checks of a step must pass: they are joined with ` && `, in brackets where needed.
- In a code block (closed by the same marks) no line is a heading, an item or a check, and none tells what the steps are. The same holds between a line that begins with `<!--` and the `-->` that closes it on a later line.
- A goal without any list, with a line "check: `command`", is one step. The command may also be on the next line, in backquotes, or in a code block.
  A line "check:" inside a code block is none.
- The file may begin with a byte order mark or be UTF-16; bytes that are not UTF-8 are replaced.
- `tests/cases/task_md.json` has the exact results, `tests/cases/task_files.json` what `check` must show for files as people write them.

The file is protected (8.5) when it lies in the project folder.

## 4. The queue

The file is `$UNTILDONE_QUEUE`, else `~/.untildone/queue.json`: a JSON list, in the order of adding, except for tasks that were moved.

| Field | Type | |
|---|---|---|
| `id` | number | the highest there is + 1 |
| `added` | number | Unix time. With `id` it names a task: after a `remove` a number can come again, and the result of the old one is not for the new one. Missing in old files |
| `task` | text | the full path of a file, or a goal |
| `dir`, `check` | text | |
| `status` | text | `waiting`, `running`, `finished`, `failed` |
| `rounds` | number | how often it went back in line |
| `errors` | number | how often in a row it could not run, without getting further |
| `result` | text | for people |
| `first` | true/false | |
| `place` | number | below 0: the order that somebody made with `queue move`; 0: none. Missing in old files |
| `begun` | true/false | a runner has taken it at least once. Missing in old files |
| `record` | number | `created` of the `state.json` that its last run wrote: tasks may share a folder, and only this one says how the task ended. 0: none yet. Missing in old files |

All fields may be read by other programs. A program that writes MUST hold an exclusive `flock` on the same path with the suffix `.lock`, read the
file, and replace it whole (write another file, then rename). The runner holds a `flock` on the suffix `.running` as long as it lives; that file
holds its process id, and SIGTERM ends it (not when a command of the model may have sent it: 8.1). (`queue.json` → `queue.lock`, `queue.running`.)

Every change also writes the same list to the suffix `.last`. When the file cannot be read, a command waits about 2 s, because an editor may still be
writing. After that it keeps the damaged file under the suffix `.damaged-<number>`, puts the line back as it was last seen, and says so. Without
such a list nothing is written, and the command ends with 3. A running queue also goes on when the file is deleted.

The next task is the one with the smallest (`place`, `rounds`, not `first`, `id`) among those waiting or running, but of each `dir` only the one that
stands first in the file. `queue move` puts the tasks that are not over into the new order in the file, and gives them the `place` -n to -1. So a task that is
added later comes behind them; one with `--first` goes before all that are not urgent, too. A task that goes back in line gets `place` 0. `queue` and `queue --json` show the
tasks that are not over in the order in which they run. The next task gets `run <options> --dir DIR --hours <slice> TASK`; an `--hours` among the options is the slice; a task, `--check` or `--dir` among them is a mistake (2).
While another run holds the lock of DIR (that of a runner that was killed works on), the runner waits for it, at most one slice, and then starts its own,
which finds the work done. Exit codes 0, 4 and 5 finish the task. 2 puts it back in line if it used its time (90% of the slice). 130 ends the runner
and the task waits. Anything else, also 2 before its time, is an error: back in line, and `failed` at the third in a row, with the reason in `result`. A run
that got further (a turn, a plan, a step, a look at the rules) before something killed it or it could not go on begins the count anew; one that ended with 2 before its time does not.

## 5. The records: `.untildone/`

Text is UTF-8, times are Unix seconds. JSON files are replaced whole, so a reader never sees half of one. Readers MUST ignore fields and events they
do not know.

| File | Who may read it | |
|---|---|---|
| `state.json` | everybody | what is true now; below |
| `journal.jsonl` | everybody | one JSON object per line, only added to; section 6. The last line may be cut off |
| `transcript.jsonl` | everybody | one line per reply of the model; below. Above 50,000,000 bytes it becomes `transcript.old.jsonl` |
| `heartbeat.json` | everybody | is it alive; below |
| `report.txt` | everybody | the report at the end of the last run |
| `original/files/` | everybody | the files as they were before the task, up to 200 MB and 20,000 files in all, without links and folders that are skipped (8.5) |
| `original/list.json` | everybody | `{"files": {name: true if kept}, "folders": [name], "without": {name: [bytes, time in ns]}}`; `without`: the files that were not copied. Written last |
| `set-aside/` | everybody | what was replaced, undone or deleted, in one folder per time, named by the clock of the person (`changed-2027-01-01-08.15.02.417/`) or by the step and the turn; and in `before-TIME/` what was new or changed since `original/` when a later run began |
| `plan.json` | everybody | the plan as far as it is: `stage`, `ask` (the open question), what was said and proposed, every search. `plan-<unix time>.json`: an earlier one |
| `plan.jsonl` | everybody | one line each, with `time` (ISO 8601), `event` and `stage`: `question` (`name` `notes` `show` `ask`), `answer` and `proposal` (`to` `text`), `search` (`with` `query` `results` `error`), `page` (`url` `text` `error`), `test` (`step` `check` `by`), `written` (`files`) |
| `plan-dropped/` | everybody | examples that were typed for a test that does not count any more |
| `previous-*/` | everybody | records of earlier tasks |
| `worker.log`, `server.log` | people | output of the worker and of `--server-cmd`; after 50 MB `server.log` starts again, and `server.old.log` has the end of what it was |
| `lock` | everybody | `flock`ed while a run is active |
| `.gitignore` | git | `*` |
| `replies.json`, `ended.json`, `server.json`, `server.old.log`, `protected/`, `snapshot/`, `spoiled/`, `reached`, `skip`, `plan.lock`, `*.tmp` | private | |

**`state.json`**

| Field | Type | |
|---|---|---|
| `status` | text | `running`, `done` (exit 0 or 4), `finished` (5; 4 when all that is not done is the repair of cases that the model thought up, P201), `incomplete` (2), `not started` (something only a person can repair: address, key, model). It stays `running` after an interruption and a crash: see `heartbeat.json` |
| `goal` | text | |
| `created`, `ended` | number | `ended`: of the last end, also while the work goes on again |
| `run_began`, `worked` | number | when the run of now, or the last one, began; and the seconds of all runs before it. The pauses between them are no work. Missing in old files |
| `model` | text | after the first contact with the server |
| `turns` | number | all steps together |
| `notes` | list of text | the last 30 |
| `why` | text, optional | needs a person: checks that contradict each other, or why the run is `not started` |
| `trouble` | text, optional | what the worker waits for: a server that is gone, says nothing, or fails every request |
| `steps` | list | empty until there is a plan |
| `steps[].id` | number | 1, 2, 3 ... |
| `steps[].text`, `.check`, `.last_check` | text | the last check: `exit N`, line break, output |
| `steps[].check_from` | text | `user`, `model`, `file` (only that a file is there, or gone), `none`, or empty: not decided |
| `steps[].status` | text | `todo`, `active`, `done`, `settled` (given up) |
| `steps[].empty` | true/false | with `settled`: there is no answer at all |
| `steps[].weak` | list | how the result could be wrong without the check noticing; not there: nothing was found, or it was not tried |
| `steps[].no_work` | text, optional | with `done`: nobody worked on it, and why there is nothing to do |
| `steps[].ticked` | true, optional | ticked by the user, no check: 3 |
| `steps[].attempts`, `.turns` | number | |

Everything else in it (`config`, `seed`, `protect`, `plans`, `score` and so on) is private. No file holds the API key.

**`heartbeat.json`**: `due` (number: the time before which it promises to write again), `note` (`start`, `wait` for the server, `model`, `tool`, `sick`: the
server keeps failing, `failing`: also the smallest request), `pid` (of the worker; missing until it has started), `child` (process group of the running command, or null), `in` (seconds: how long
the promise was for, when it was made), `commands`
(list of [text, when it ended or null]: the one that runs, and those that ended just before).
Nobody works here when `lock` is free, or when `due` + 20 s has passed.

**`transcript.jsonl`**: `t`, `kept` (how many messages at the start are the same as in the line before), `new` (the other messages, `role` and
`content`), `reply`, `thinking`, `cut`, `model`, `temperature`, `seed`.

## 6. The journal

Every line has `t` and `event`. `?`: not always there. All of it may be read; the texts in `why`, `how`, `error`, `problem`, `rejected` are for people.

| Event | Fields | When |
|---|---|---|
| `worker_start` | `model` `url` `ctx` `think` `version` `without`? (the rules that are switched off for a measurement) | a worker begins, the first one and every new one |
| `confined` | `how` `places`? `why`? | a run begins, and its commands can write only in `places`, the project folder first (`how`: `sandbox-exec` or `landlock`, P1160); with an empty `how` they are not confined, and `why` (P1162). Not there with the rule `confined` switched off |
| `plan` | `steps` `fallback` | the goal was split into these texts; `fallback`: it was not, the goal is the step |
| `input_file` | `path` | the plan had a step for a file that is only read: the model said so twice. Only with the rule `truth-stays` switched off |
| `no_work` | `step` `files` `held_by` | the step is not worked on: all that it names are these files of the user, and the check of the step `held_by` is measured with them (P129), or, with 0, the task calls them examples (P187) |
| `goal_instead` | `step` | every step of the plan was a file that the person gave, so the task itself became this step (P345) |
| `agreed` | `parts`, `text` | the model was asked how the parts of the program fit together, and this is what it said; an empty text when it did not say it for every part |
| `rule_tried` | `rule`, `case`, `commands`, `must`, `got`, `stands`, `why` | a case that the model thought up for a rule of the task was run; `stands` when the program breaks the rule by it, else `why` not |
| `case_refused` | `rule`, `command` | the program ended with an error and printed nothing for a command of such a case; the model writes the case once more |
| `unrun` | `places` | everything passed, and so many places where a Python program says something were run by no check; the report names them |
| `hands_free` | `step`, `waits` | the program was checked with an open and silent standard input; `waits` when it is only right after that has ended (P231) |
| `case_again` | `step`, `script`, `must`, `got`, `right` | the program prints something new for a case and still fails it, so the case was judged again; `right` when the program is, and the case was corrected (P233) |
| `second_programs` | `programs`, `same` | how many other programs for the same task were written, and how many of them print for a case what the finished one prints (P710) |
| `case_open` | `rule`, `script` | three answers to what the program must print in this case were no majority: it stays, and the program is not changed for it (P1101) |
| `no_answer` | `command` | no answer that could be used came to what this command of a case, or all of them, must print, also when it was asked for again (P1116) |
| `third_judge` | `command`, `one`, `other`, `says` | two answers did not agree what the command must print: `one`, which is what the program printed when one of them said that, or `other`; a third one says this (P1101, P1117) |
| `case_doubted` | `rule`, `script`, `value`, `says` | the task seems to rule out what goes into the case: it stays, and the program is not changed for it (P715) |
| `case_self_made` | `rule`, `script`, `said` | a case gave the program a file that it makes itself; it is tried without that file |
| `case_again_written` | `rule`, `case`, `commands`, `why` | a case showed nothing, or could not be run, so the model writes another (P234) |
| `left_open` | `command`, `because` | who was asked what this command of a case must print said that the task does not decide it (P1072) |
| `cases_parted` | `step`, `done` | the repair of thought-up cases ended, and some of them pass: they are in the step `done` now (P230) |
| `rules_tried` | `rules`, `tried`, `broken`, `untried` | after the last checks passed, the rules of the task were tried; `untried`: how many of them had no case that could be run; `left`: how many were not tried to the end (P725) |
| `scratch_removed` | `name` `kept_in` | the file for trying things out was moved out of the project when the work on the step ended; `kept_in` is its place in `set-aside/` |
| `small_edit` | `step` `attempt` `turn` `path` `places` `lines` `tokens` `s` `problem` | a file was changed in places (P753); `problem`: why the places could not be used, and the file was asked for whole |
| `unplanned` | `name` | the plan had no step for a program that the task shows a command for; it got one (P772) |
| `not_asked` | `name` | the plan had a step for a database that the task does not name; the program makes it |
| `part_apart` | `step`, `program`, `apart` | when all was there, the program did not use this part, nor did anything that it uses (P922); `apart` false: now it does |
| `renamed` | `from`, `to` | a planned file had the name of a module of Python and got another one, or it got the name that the task has for it (P924) |
| `not_loaded` | `step` `unused` | `unused` true: the check of this step only looks whether its program is there, and no later check that tests something runs or loads that program, so the step is not proven (P1172); false: one does now |
| `not_a_file` | `name` | the plan had a step for something that is no file to write: words and no name, or the file that holds the task |
| `check_proposed` | `step` `check` `rejected` | the model proposed a check; `rejected`: why not, empty when taken |
| `proposal_undone` | `check` `files` `lost` `kept_in` | trying a proposed check, or one in a plan, had changed files; they are as before again. `lost`: those that could not be put back. What it wrote is in `kept_in` |
| `attempt` | `step` `n` | a new conversation |
| `diagnosis` | `step` `text` `cut` `s` | the model said what is wrong |
| `new_part` | `step` `path` `lines` `cut` `s` | the model wrote only what is new for a file that is still as it was before the step |
| `closed` | `step` `path` `lines` | a Python file that the model wrote could not be read because a line left a bracket or a quote open, or had no colon after `def`; it was closed, and `lines` are those lines as they are now |
| `straight_to_file` | `step` `attempt` `turn` `path` | the harness chose the action of this turn, not the model: to write this file, the only one that the step makes (8.3). In the conversation it stands as if the model had said it |
| `other_language` | `step` `path` | a write to a new program in another language was refused: only Blood is written (P141, branch `blood`) |
| `mend_line` | `step` `attempt` `turn` `path` `line` `says` `s` `tokens` `asked` `came` | the harness chose the action of this turn: the one line that the language of the file refused; `came` is false when the model gave no repair (P142, branch `blood`) |
| `mend_draft` | `step` `path` `line` `says` `s` `came` | in another version of a file, the one line that its language refused was asked for alone; `came` is false when the model gave no repair (P184) |
| `as_told` | `step` `path` `line` `what` | the harness wrote what the Blood compiler said exactly, for example `` `let` for `let mut` (3) ``; no turn (P144, branch `blood`) |
| `spared` | `step` `attempt` `turn` `from` `to` | the turn got the language farther through the file and is not taken from the attempt (P147, branch `blood`) |
| `turn` | `step` `attempt` `turn` `tool` `call` `ok` `changed` `check` `partial` `s` `first_s` `tokens` `prompt` `cut` | an action was done. `changed`: the files are different; `check`: true, false, or null when it did not run; `s`, `first_s`: seconds, to the first token; `tokens`, `prompt`: as the server counts, or null |
| `no_action` | `step` `attempt` `turn` `problem` `text` `thinking`? `s` `first_s` `tokens` `prompt` `cut` | a reply that could not be used. `thinking`: characters |
| `failing_test` | `step` `path` `shows` `says` | a test for what a person says is wrong was written and run (P165); `shows`: it runs, and fails at what it asserts |
| `prove` | `steps` | these steps were finished and unproven; a test is to be written for each (P166) |
| `changed_between` | `files` `steps` | a person changed these files since the last run (P430); `steps` go on from them as they are |
| `best_kept` | `step` `kept_in` | the step goes on from the files of the person; its best version until then is in the folder `kept_in` |
| `yes_over` | `to` | the program has changed since the person said that it is right (P1075): that says nothing any more of the examples `to` |
| `rework` | `steps` `said` | a person gave the result back (P161): the steps that are worked on again or that came with it, and their words |
| `command_cut` | `step` `command` | a command that had been cut at a double quote was not run (P1147) |
| `search_refused` | `step` `command` | a search of the whole disk or home folder was not run (P154) |
| `repeat_refused` | `step` `call` `strikes` | the same action again |
| `unseen_write_refused` | `step` `path` | a file too long to be shown to its writer was not written whole (P883) |
| `protected_restored` | `files` `kept_in` | files of the check had been changed; `kept_in`: the changed versions, each with its whole name in the project |
| `data_afresh` | `step` `without` `as_before` `passes` | the check of an example failed and was run again on the data of the beginning, without these files and with those as they were (P410) |
| `from_before` | `step` `without` `died` `once` | a check passed although a program died in it, and fails in a copy without these files, which earlier runs of programs had left (P973); `once`: only the folders of the first run make it die |
| `typed_in` | `step` `files` | the program prints the answer of the example without using what goes in (P191) |
| `old_output` | `step` `files` | the check passed only because of files that an earlier version of the program wrote (P925) |
| `given_restored` | | `state.json` said another goal, setting, or text, check or tick of a step than the person had given, and was repaired (P868) |
| `copies_restored` | `files` | a command had changed the records, and they were repaired from the second copy (8.5); `files`: how many |
| `copies_not_restored`, `copies_not_kept`, `no_second_copy` | `error` | that failed; the work goes on |
| `put_back` | `step` `files` `kept_in` | the model had put something else in the place of these files, or deleted them, where they were to be moved: 8.11 |
| `content_may_change` | `step` `files` | the same, but the check wants another content than these files have: they are left as the model made them |
| `farther` | `step` `score` | the check got farther than ever before |
| `version` | `step` `n` `path` `check` `s` | another version of a file was tried; `n`: 1 to 3, or `"line"` |
| `beside_the_check` | `step` `path` `missing` | the model wrote a file that the failing check does not look into, so no other version of it was drawn (8.6); `missing`: the files that the check looks into and that are not there, or null |
| `copied_part_left_out` | `step` `path` `check` `kept` | a file was tried without what was copied from the prompt |
| `broke` | `step` `broken` | the step broke these finished steps |
| `compact` | `step`? `before` `after` `kept_turns` `ms` | the conversation was shortened, in characters |
| `overflow` | `error` `ctx` `was` | the server refused the prompt as too long, or came back with a smaller window (P652); the window is now taken for `ctx` instead of `was`; the same number: the window is right, and the text has more tokens than was thought |
| `attempt_over` | `step` `n` `why` | |
| `interrupted_attempt` | `step` `n` | the attempt before had been cut off by a crash or a stop |
| `finished_work_restored` | `step` `files` `kept_in` | what was there is in the folder `kept_in` |
| `once_more` | `round` `steps` `untested` | steps that were given up, or that nothing tested, are taken up again (P128) |
| `back_to_best` | `step` `files` `score` `was` `kept_in` | as above |
| `start_clean` | `step` `files` `kept_in` | the step starts again from the files as they were |
| `step_done` | `step` `how` `attempts` `turns` | |
| `settled` | `step` `why` `empty` | given up |
| `weak_check` | `step` `why` | the ways in which a wrong result would pass this check (P113) |
| `final_look` | `steady` `saw` | the finished program was tried again on the example and on variations of it (P190) |
| `regressed` | `step` | a finished step is open again |
| `contradiction` | `why` | |
| `harness_error` | `step` `error` | a mistake in the harness; costs one attempt |
| `server_error` | `n` `error` | `n`: failures in a row |
| `no_first_token` | `n` `next_wait_s` | |
| `request_given_up` | `n` | counts as an empty reply |
| `server_fails` | `n` `wait_s` `error` | the server fails the smallest request too; a long wait begins |
| `server_works` | | the first reply after `trouble` in `state.json` |
| `reply_reused`, `reply_continued` | `chars` | a reply that an earlier worker or connection got |
| `server_start` | `again` | `--server-cmd` was started |
| `worker_restart` | `why` `n` | |
| `no_room` | `error` `wait_s` | the machine cannot start another program |
| `gave_up` | `why` | the run ends with 3 |
| `interrupted` | | the run ends with 130 |
| `end` | `status` `why`? | the run ends with 0, 4, 5 or 2 |

## 7. The model server

`URL` is the address with its path (`.../v1`), `HOST` the same without it. Every request carries the key, if there is one.

| Request | Expected |
|---|---|
| `GET URL/models` | any answer except 502, 503 and 504 means healthy; 401 and 403: it wants a key. `data[].id` are the names; the first without `embed` or `rerank` in it is the default |
| `GET HOST/props` | llama-server: `default_generation_settings.n_ctx` is the window. 401 and 403: it wants a key |
| `GET HOST/api/v0/models` | LM Studio, asked when `/props` says nothing: `data[]` with this `id`; `loaded_context_length` when its `state` is `loaded`, else `max_context_length`, at most 8192 |
| `POST HOST/api/generate` `{"model"}`, then `GET HOST/api/ps` | Ollama, asked when neither says anything: `models[]` with the same `name` or `model`, `context_length`. A list without it: 4096. No list: 8192 |
| `POST URL/chat/completions` with `max_tokens: 1` and the message `hi` | for a `--model` that is not in the list (nor with `:latest` added), and when there is no list: 404 means that it does not exist, 501 and any other 3xx or 4xx except 408 and 429 that this is no model server. Also after 8 failures in a row, to tell a bad prompt from a bad server |
| `POST URL/chat/completions` | everything else |

A chat request:

```
{"model", "messages": [{"role", "content"}...], "stream": true, "stream_options": {"include_usage": true},
 "max_tokens": a quarter of the window, at most 8192 (with room to think at most half of it), "temperature", "seed",
 "reasoning_budget_tokens": THINK / 5,                                                                   1000 with --think on
 "reasoning_budget_message": "\n\nI have thought enough; time to act.\n",                                only when it may think
 "chat_template_kwargs": {"enable_thinking": false}, "reasoning_effort": "none",                          only without --think
 "response_format": {"type": "json_schema", "json_schema": {"name": "action", "strict": true, "schema"}}}  only where a form is wanted, never with --no-constrain
```

The answer is a stream of `data: {"choices": [{"delta": {"content", "reasoning_content" or "reasoning"}, "finish_reason"}], "usage"}` lines and
`data: [DONE]`. `<think>...</think>` at the start of the content counts as reasoning. An answer that is not like this, has an `error` in it, or ends
without `[DONE]` or a `finish_reason`, is a failure of the server. The whole reply at once, as one line of JSON with `message` instead of `delta`, is
taken too, and so is `error: {...}` in the stream. The `finish_reason` `error` or `abort` is a failure too. After any other `finish_reason` the harness waits 5 s for the rest, not longer.

An error, as a status or in the stream, that speaks of the context, or of a prompt or input that is too long, means: too long (not with 401, 403, 404,
429). The number in it is the new window; without one it is 70% of the old, at least 1024. When it is the window that was known already, the window stays and the text is taken to have more tokens (up to three times, each time 70% of the characters per token). Any other 400 or 422, or an error that names a grammar,
schema, format, template or role, means that the server does not take this form. Then the request is sent again at once: without `reasoning_*`,
`chat_template_kwargs`, `stream_options` and `seed`; without `response_format`; without system message and without a last message of the assistant
(their text goes into the user's); without all of these. What helped is remembered, except for the schema.

**What a request asks for** can be told from the schema. A test server MUST be able to rely on these forms (`required` in this order):

| Form | Asked |
|---|---|
| `{"anyOf": [one object per tool offered]}` | the next action (8.3). Each: `thought` (at most 240 characters), `tool` (`const`), then the fields of the tool; `command` has at most 1000 characters (4000 with a window of at least 16384 tokens, P210) and the `text` of a note at most 500 (the rule `short-action`) |
| `{"steps": [{"asked", "file", "do", "contains"}]}` | the plan, 1 to 6 steps |
| `{"answer": "change" or "read"}` | is this existing file changed, or only read? Asked only with the rule `truth-stays` switched off |
| `{"file", "contains": [1 or 2 words]}` | words that will be in the file when the step is done; asked only with the rule `honest-words` switched off |
| `{"file", "check"}` | a command as a check |
| `{"line": number}`, `{"after": number}` | which line is wrong; where the missing line goes |
| no schema | plain text: a file, a line, or what is wrong |

If the last message has the role `assistant`, it is the beginning of the reply, and the model is to go on from there. A server that starts from the
beginning instead is understood too.

| Tool | Fields | Does | Also accepted from servers without schemas |
|---|---|---|---|
| `run` | `command` | a shell command | |
| `read_file` | `path`, with long files `from_line` | shows a file; one above 5000 characters in numbered pages of 4000 | |
| `write_file` | `path` | writes a whole file | `content` |
| `change_file` | `path` | changes the named places of a file that is there (P753) | places |
| `edit_lines` | `path` `first` `last` | replaces lines; `last` = `first` - 1 inserts | `content` |
| `append_file` | `path` | adds at the end | `content` |
| `move` `copy` | `path` `to` | brings a file or folder there as it is: makes the folders it needs; a folder as `to` (also one that ends in `/`, or the plain word `photos` for `a.jpg`) means into it; `*` in `path`, or several names with commas, means all of them; a file with other content in its place goes to `set-aside/`. Refused for files of the check, links, and places outside of the project | `rename` `mv` `cp`; `from` `source` `src`, `dest` `destination` `target` `new_name` |
| `delete` | `path` | moves it to `set-aside/` | |
| `note` | `text` | remembers a fact (200 characters) | |
| `done` | | the step is finished | |

## 8. How a run goes

8.1 **Processes.** The command supervises a worker, a process of its own that does all the work and keeps everything it needs in `state.json`. It looks after it every second.
A worker that ended without a result, or has not kept the promise in `heartbeat.json` for 20 s (measured from when it was seen, not with the clock on the wall, and not while the machine or the supervisor stood still), is killed with its command and replaced after
0.5 × 2^n seconds (at most 300), n being the crashes in a row without progress. Progress is a turn, a planned or ended step, or a longer piece of a reply.
At the 8th such crash the step is given up; at the 17th, or the 9th when no worker ever got as far as a step, the run ends with 3.
`--hours` is the time that passes, also while the machine sleeps; setting the clock changes nothing.
SIGTERM ends the run, but not when a command may have sent it (`pkill untildone`): one runs, or ended up to 1 s ago, and it or a file of the project holds
a word like `kill`, `stop` or `SIGTERM`. Then the command is ended, the user is told, and the run goes on; only a command that does it each time counts as
a crash. Any other SIGTERM ends the
run, also a second one within 10 s when the word is only in a file that the command does not name. SIGINT and SIGUSR1 always do. (SIGKILL cannot be refused: the
same command continues the run.)

8.2 **Which step.** An open step (not `done`, not `settled`) with the smallest (turns / 30 rounded down, id). It is done as soon as its check passes, also before
any work. If it has no check: 8.8. If its tries are used up, it is given up. When no step is open, all checks run once more: a failing one is opened
again, for the 4th time it is given up instead; one that was given up and passes now is done.

8.3 **An attempt** begins a new conversation: the system message and the *brief* (appendix), which is built from facts: goal, finished steps with what they
printed, the step, its check and output now, missing files, notes, the list of files, their contents as far as there is room, the last 4 attempts.
From the second attempt on, the model is first asked in plain text what is wrong (not when the check says so itself, nor after a crash). Up to `--turns` turns follow. After each action that changed files, a `run` that succeeded or `done`,
the check runs. The message after an action begins with `RESULT: `, and with a failing check goes on with `CHECK STILL FAILS (`; when the check passes and finished work is broken, with `The check of this step PASSES now`. The attempt ends when the check passes; after `--stall-turns`
turns in a row without a state of the files or an output of the check that is new (numbers of time aside); after 4 useless replies in a row; at the 4th refusal; or after 6 prompts that did not fit.

- *Tools offered*: all, except `done` with a check or before anything was done; `note` unless the last turn brought something new; `edit_lines` unless there is a file of more than 5000 bytes; `change_file` unless there is a file that it can change (P753); `delete`
  unless the check wants a file gone that exists, and then only `run` and `delete`, next time only `delete`; `move` when the step says move, rename or tidy, or the check wants a file gone that the step does not say to delete, then also beside `delete` and, while a file has to be moved that did not arrive (8.11), instead of it; `copy` when it says copy or back up; no tool that writes while 8.11 waits for files and the step names no others; the tool of a refused action (`run` only from the second refusal). When it has looked enough (P206), only the tools that change something.
  When it has looked enough (P206): when the step names a file to create, only tools that write are offered until a file has changed; otherwise `read_file` is not offered and a command that can only look is refused with `REFUSED: you have looked enough`. A `run` only looks when it has nothing but commands such as `ls`, `cat`, `which`, `echo`, `blood guide`, without a `>` that writes a file; `2>&1` and `>/dev/null` write none.
- *Straight to the file*: in the first turn of an attempt that may write only the files that the step names, when that is exactly one file, of a kind that people write by hand (P139), which was not there when the step began and does not have to be moved or copied there (8.11), the model is not asked for an action. The turn goes on as if it had answered `write_file` with that path and an empty thought: the first request is the one for the content (8.4), and the journal says `straight_to_file`. All other turns ask. Off with the rule `straight-to-file` switched off.
- *The way*: attempts take turns. Twice only the files that the step names (the missing ones first) may be written, then only `run`, then everything. If the check says which file lacks a text, only that file.
- *Temperature*: 0.2 + 0.2 for each attempt before (0 to 4, then again 0), + 0.25 per useless reply in a row, + 0.1 per idle turn (up to 4); at most 1.2. The seed is different in every run and turn, and the same when a turn is repeated after a crash.

8.4 **Files are written in two replies.** The action names the file (in the first turn it can be the harness that names it: 8.3). Then a request without a schema asks for the content; its last message is the opening of the code block. A bare ``` with an empty line after it ends the file: what follows is a second answer (`tests/cases/file_content.json`).
For `write_file` it is a conversation of its own with only the job, for the other two it goes on in the same one. The reply ends early where it copies the prompt:
at once at the harness' own words, or when it is longer than all there was to copy. If the check refuses a file with a copied part, it is tried without it.

8.5 **Files.** Skipped everywhere (not listed, not saved, changes not noticed): links and `.git .untildone node_modules __pycache__ .pytest_cache .venv venv .mypy_cache .ruff_cache target dist build .DS_Store *.egg-info *.pyc`,
and pipes, sockets and what cannot be read. A path in such a folder counts when a step or its check names it (`dist/app.js`, `dist/`), but never in `.git` and `.untildone`.
A file, not a folder, with one of these names (a script called `build`) is not listed either, but it is copied with the originals and before each step, so that it can be had back and its loss is told (but for `.git` and `.DS_Store`).
What a command does to `.untildone` is repaired: the folder is made again, and the supervisor holds a second copy of `original/`, of the protected files and of the `set-aside/before-TIME/` folders (P260), out of reach, which it puts back before each worker and at the end.
Protected are TASK.md, what matches `--protect`, and the files with a test-like name (`test`, `tests`, `spec`, `check`, `verify` at the start of a part of the path, or `_test`, `_spec`, `-test`, `.test`, `.spec` before the ending, or in a folder `__tests__`) that a check of the user names, or all of
these when it calls a test runner (pytest, unittest, npm/pnpm/yarn/bun/cargo/go test, node --test). They are read when a worker starts and restored before every check.
`untildone.conf` in the project folder is for the user's settings. When it is there it is protected too. When it is not there, the tools refuse to make it, and one that a command makes during a run goes to `set-aside/` before the next check, at the latest at the end of the run
(`protected_restored`, and a line in the report). One that is made between two runs is the user's.

8.6 **Versions.** When a file that was just written fails the check in a way seen before, other versions are drawn at once, each tried with the check:
with a file of 2 to 80 lines, 12 times one changed line (the model names the line, or each gets its turn); if the check says which text is missing, 4 times one added line; then 3 whole files
at the temperatures 0.4, 0.8, 0.6. The one that gets farthest stays. *How far* a check got: commands of it that ran, then tests passed (`N passed`), then the line of the protected test script where it stopped.
No version is drawn of a file that cannot change what the check says. That is certain only for a check that does nothing but look into files that it names (`grep`, `test`, `cat`, `diff`, `ls` and their like, `py_compile`, `bash -n`), when neither it nor its output
names the file, by any path or link, or a folder that it is in. The model is told that the check does not read this file, and which file the check reads that is not there. The round that is left out counts as one draw. A check that runs a program may open any file: there the versions are drawn.
When the output of such a check says that a file it reads is not there, the model is not asked what is wrong: it is told that.

8.7 **Undoing.** Before a step begins, the files are saved. The version that got farthest is saved too, and the next attempt starts from it if the last one ended worse. If finished steps are broken at the end of an attempt, what was there comes back
and new files stay. After 16 turns without getting farther, everything goes back to the beginning of the step (P207 says when not). What another step has made since then stays: when another step has ended, both copies are taken anew. What is put back has the time of that moment, if it is text: `make` must not take what was built from the undone version for newer. A file above 5 MB is not in these copies; it comes back from `original/` when it is there as it was. When a step is given up and nothing got as far as what was there before the first attempt, that comes back. What is undone goes to `set-aside/`.

8.7a **Weak checks.** After the last look at all checks, for each step that is `done` by a check of the user or the model (none that takes longer than 5 s, or has `..` as a part of a path): the project (at most 1000 files, 50 MB) is copied to `.untildone/spoiled/`, and the check must pass there, else nothing is said. Then, for at most 4 files that the step made or changed (not: only moved, protected, over 200 KB): the file empty; and without each of its up to 6 parts (weak when more than half are not noticed). What the check itself makes again does not count. For each other file that the step names, what the check pipes into `grep` is run with that file empty: the same output is weak. The checks run with `GIT_CEILING_DIRECTORIES` and without `GIT_DIR` and its like, so git does not find the repository from there. A check that can reach the real files is not tried: when it, a file of the project or a variable of the environment (except `PATH`) names the project by its full path or by one like `~/project`. A link is never written to. 60 s for all steps together, and never past `--hours`.

8.8 **Plans and checks.** A goal without steps is planned with two questions; the plan with more new files that the goal speaks of counts (it has their name, or the words that the plan gives for the thing), of two with as many the one with fewer other steps, else the first; when the goal names no file to write, the one with more new files. A step for an existing file stays, unless there is nothing to do for it (P129); the model is not asked whether the file is only read (with the rule `truth-stays` switched off it is asked twice, and the step goes if it says so both times). When the plan has a program, the steps for two files that belong together (P127) come last. A step becomes `Write <file>: <do>`. When the goal names the file, the text is what the goal says of it instead of `<do>`: the sentences that name it (not those that only order another file), and those after them that name no file, up to 500 characters, the ones that name it first. Of a sentence with several orders it is the order for this file. Where that alone would order no file, or another one, `Write <file>` stands before it. What the plan says will be in the file (`contains`) is a guess and makes no check: a step for a new file that is no program is done when the file is there with something in it (`file`; `test -e` when the step speaks of an empty one). A remark behind a name (`ocr.py (new file)`) is not part of it. A step that writes tests (`test_*.py`, `*_test.py`) comes after the programs, and its check runs them (pytest if it is installed, else unittest); none at all is a failure. Each file that a sentence of the goal plainly says to write and that no step has gets a step with that sentence. For a program the model is asked for a command that runs it, which must name the program and no file that only another step makes. Without a usable one, the check is that the file is there and can be read as a program.
A step without a check gets one. When it plainly says to write a new file and the first such file is no program, nothing is asked: that all of them are there is the check (`file`), and a test file must also be readable as a program. Else there are up to 4 questions for a command, and none for words. A proposal is refused if it already passes, does not end in 30 s, cannot run, changes files, wants a file gone that the step does not ask to remove, or looks at TASK.md.
Whatever the model proposes, every new file that the step plainly says to write must be there, a file or folder that it says to delete must be gone, a folder that it makes must be there. A rule that is missing does little harm, a wrong one much: `tests/cases/step_rules.json` has steps with what is there before and what must be there and gone after, and no rule may contradict that; if there is no usable proposal, only that is checked (`file`).
With the rule `honest-words` switched off, the words of the plan make the check (`check_from_words`), and up to 2 questions ask for words.
A check of the model that still fails after a third of `--effort` is dropped: it is replaced, or reduced to that rule. That ends the work on the step, it proves nothing.
When only that rule or the model's word is left, the step is not `done` but `settled`, with the dropped check and what it said last (P54).

8.9 **Commands** run as `<shell-prefix> bash -o pipefail -c <command>` in the project folder, in a process group of their own, with `CI=1 PAGER=cat GIT_PAGER=cat GIT_TERMINAL_PROMPT=0 TERM=dumb PYTHONDONTWRITEBYTECODE=1 DEBIAN_FRONTEND=noninteractive`.
Without a shell prefix, `bash` is begun by what keeps it from writing outside of the project folder: `/usr/bin/sandbox-exec` on macOS, `untildone _confine` on Linux (P1160 to P1163).
The model sees `exit N` and the output: the first and last 20,000 bytes, shortened to fit, without the path of the project folder. 124: too slow, 125: ran away or printed more than 50 MB, 126: could not start.
A command begins only after its process group is in `heartbeat.json`, and the model server only after it is in `server.json`: else a kill in between leaves them running for ever. Its environment holds `UNTILDONE_WORKS_IN=<project folder>`: this also finds, counts and ends what has left the group (on macOS not the programs of the system itself, such as `sleep`: it does not show their environment). On Linux it also finds what has written over its environment, as redis, postgres and nginx do in the background: what loses its parent becomes a child of the worker.
In a check the pipe into `grep`, `egrep`, `fgrep`, `sed` and `head` is read to its end (at most 50 MB) in the background unless they have a file or search a folder (then the pipe is that of a loop around them, and stays as it is), else `program | grep -q x` fails by chance: grep ends at the first match, the program dies of the closed pipe.
A check also gets the folder `internal/workspace/probe` (the program carries it with it) in front of `PYTHONPATH`: it makes Python print the actual value of a failed `assert`;
for another error that nothing caught, `VALUES at FILE line N:` with up to 5 names of the innermost line of a file of the project and what they held; for a module or name
that is not there, `WHERE IT IS:` with the installed package that holds it. Into `.untildone/said` (the harness reads it, nothing the program prints changes) it notes a command that the program started with `subprocess`, that
failed and whose output the program caught, and where the program called `sys.exit` with an error code (file, line, function, up to 5 values). To the output of a failing check the harness adds: for a check that pipes into `diff`, `In words:` what was
printed (`NOTHING was printed`, and `FILE has no print(...) in it` when that is so; `lines are missing` when what was printed is right); for a check with `&&` that printed something, the last 5 commands that ran with their values, the one that failed at the end and without the `sed` and `echo` that the harness puts around a comparison, and for an absolute path in the last one whether it is a folder (with up to 8 names in it) or a file;
`A command that the program started failed:` and `The program ended itself:` from the notes; `While the check ran, new files appeared here:` with their names.
A failure that looks new is measured a second time when the check takes less than 10 seconds: only what both outputs have in common names the failure, and a second measurement that passes ends the step.
A step that was given up is taken up again when there is no time limit, or it leaves room (P128). If a check fails without output, `set -x` shows the command that failed, explained in words.

8.10 **The window.** A prompt has (window − reply − 256) tokens, at first at 3 characters each, then as the server counts (1.2 to 4.5). Messages are only added. When they do not fit, the newest turns stay (30% of the room) and the rest becomes one line each in a new brief.

8.11 **What is moved stays what it is.** `test -s photos/a.jpg` passes with any text, so files are compared with those from the beginning of the step (byte by byte), at every check.
A step that only moves, renames or copies files (one, several, all `.txt` files, a folder) is not done while something else is at the place where a file has to arrive, or while the file is gone or overwritten and its content is nowhere. Then what the model wrote goes to `set-aside/`, the real file is put back,
and the message says so, with the action to take, before the output of the check. After that the step is not done before the file has arrived, whatever the check says; the tries count as always, and in the end the step is given up as always.
The same holds, at most 3 times in a step, for a file that is gone while a new one with its name and other content is elsewhere, unless the step speaks of deleting or changing, or the new one has half of its words.
When the step also adds something ("and add the line: buy tea"), the old text must still be in the new file: every old line, or every old word as often as before. With anything that is no UTF-8 text, or larger than 5 MB, that is not looked at.
No such demand is made when any part of the step may change the file otherwise ("and shorten it", "convert"), when a part of the step is not understood (`tests/cases/carry_rules.json`; "do not include the password" and "keep it short" are changes, "do not delete the original" is none), or when the check gets less far with the real file in that place.

8.12 **What is lost is named.** The report compares the files with `original/`, without any demand on the model. A file is named when it is gone or has another content, the old content is in no file (byte by byte), less than a tenth of its lines are in the file itself, less than half of them in new or changed files, less than nine tenths in the other files,
and less than 40% of its words are in the file itself and less than half of them in one new file. Of a file with one or two different words only the lines count, and it is not named when it was changed in its place. What is no text is named when it is gone, or begins with other 4 bytes than before and less than a tenth of its 16-byte blocks are where they were.
Not named: what a step plainly says to delete (the file, its folder, its ending) unless a step moves it, and what a step says to rewrite, translate, convert, shorten, empty or replace as a whole, unless it is gone. When a new packed file is there, files that are gone are not named.
A file that lost only a part is not named, and one without a copy has its own line. One line each, in the order of the names, at most ten.

## 9. Rules in tables

Each file in `tests/cases/` is `{"about", "cases": [{"name"?, "odd"?, "in", "out"}]}`; `about` says the rule in words.

| File | Rule |
|---|---|
| `read_action`, `cut_action` | what a reply means: one action, or what was wrong |
| `file_content`, `cut_content`, `code_block_opening` | the file inside a plain text reply |
| `double_escaped` | `\n` written as two characters. For `.py` files it needs a Python that compiles |
| `repetition` | is this text a loop? |
| `task_md` | goal and steps of TASK.md |
| `explain_check`, `piped_into_grep` | a check that failed in silence, in words |
| `check_from_words` | the check made from a file and words |
| `path`, `workspace_folder` | which file is meant, and which names are refused |
| `task_files` | a plain list of `why`, `file`, `encoding`, `steps`: first line and check of each step |
| `step_rules` | a plain list of `step`, `files_there`, `must_exist`, `must_be_gone`: what is there before and after, 8.8 |
| `carry_rules` | `step`, `files_there`, `must_arrive`: pairs of a file and its new place, 8.11; `must_keep`: the same, but something is added to it. `missed`: the demand would be right, but need not be made |

## 10. The promises

Each is tried by the tests in `tests/spec/` with its number.

**P1** A step is done on the turn that passes its check: no further request is made for it. A check that passes at once needs no request at all. When all pass, exit 0.

**P2** The model's word never finishes a step that has a check, neither as `done` nor as prose.

**P3** Before a run ends, all checks run once more. A step that fails then is opened again, at most 3 times; after that it is given up, so checks that contradict each other come to an end too.

**P4** `--hours` and `--attempts` end the run with exit 2 and the status `incomplete`, also while it waits for a server, and also while a command or a check runs that does not end: at the limit of `--hours` it is stopped, whatever `--command-seconds` and `--check-seconds` say. When the checks are looked at once more after the limit, to report what is done, each command has 10 seconds.

**P5** A step with an answer whose check still fails is given up after `--effort` tries (30), counted when an attempt is over. Its best version stays, it is reported as `[~]`, the other steps go on, and the run ends with 5.

**P6** With `--strict` no step is given up for lack of success, except when the check that the model wrote was dropped (P54). A step that has had 30 turns lets the others have theirs. Checks that keep breaking each other (5 times) are reported once, and the work goes on.

**P7** A step without any answer, or with a file missing that it says to write, is given up after 3 x `--effort` tries, and the other steps go on. A passing check cannot mark the step done while a file is missing that the step plainly says to make; what it says to delete or to move away, or what a later step was told to delete, move or rename after this one had made it, is not asked for (the rule `required-files`). It is reported as `[!]`, or as `[~]` if some of its files are there.

**P8** If nobody checked the content of some step, the exit code is 4 instead of 0, and the report says which step.

**P9** With exit 3, and without asking the model for anything: a task file that does not exist or is empty, nothing to continue, the home folder or `/`, a model that the server does not have, a server that wants a key, an address where no model server is. A model that is not listed but works is used.

**P10** SIGINT and SIGTERM end the run and its worker with 130 (SIGTERM that a command may have sent: 8.1). `run` without a task goes on: finished steps and counted turns stay.

**P11** A closed terminal (SIGHUP, output that nobody reads) does not stop a run.

**P12** The same task again continues. Another task in the same folder begins anew, and the old records are kept in `previous-*`.

**P13** A worker that dies is replaced, and the work goes on where it was.

**P14** A worker that is alive but does nothing is replaced 20 s after the time in its `heartbeat.json`.

**P15** A step on which the worker dies 8 times in a row without progress is given up, and the other steps go on.

**P16** Tries are counted before the work: steps, plans and proposed checks end at their limits although the worker is killed in the middle of every attempt.

**P17** A plain text reply is kept while it arrives. When the worker or the connection dies, the next request goes on after it, so a file is written although nothing lives long enough to write it at once. Calls to a server that is not there or still loads (502, 503, 504) do not count as tries to go on.

**P18** A server that is not there, drops the connection or answers with errors or nonsense is waited for: 2, 4, 8, 16, then 30 s.

**P19** A request that fails 8 times on a server that still does the smallest request counts as an empty reply, and the next one is another one.

**P20** `--server-cmd` is started when no server answers, again when it dies or fails 3 times in a row (at most once a minute), and stopped at the end. A server that already answers is left alone, also when the command started it and has ended itself (`docker run -d`): that one is not stopped at the end. When the command ends without an answer of the server, the next start is 2, 4, 8, 16, then 32 s later, and the run says so with the end of `server.log`; after 8 times in a row, if the server never answered, the run ends (3).

**P21** If nothing arrives within `--first-token-seconds`, the request is sent again, with twice the time. When replies come again, the time is the one of the option, or twice the longest that a first word has taken.

**P22** A reply is cut after `--idle-seconds` of silence, `--turn-seconds` after its first word (P83), and at the time limit of the run.

**P23** A reply that repeats itself is cut while it arrives, and is never taken as an action.

**P24** Thinking without an answer is cut at 400 characters (or `--think N`; 24,000 with `--think on`, so that a server which ends the thought itself comes first), at twice as many each next time (up to 16,000), and the end of the thought is given back to the model, also when the time of a turn or the room of a reply ended it. So a model that always thinks long still gets to act.

**P25** There is only one run per folder: a second one exits with 3.

**P26** Files in the project folder do not change the worker, whatever their names (`json.py`).

**P27** A chat request has the form of section 7. The seeds differ from run to run.

**P28** The tools offered follow 8.3.

**P29** The same action without a change of the files since is refused, and its tool is not offered in the next turn (`run`: from the second refusal on).

**P30** An attempt ends after `--stall-turns` (4) turns without anything new, or `--turns` (8) in all. Going back and forth between two versions is nothing new.

**P31** 4 replies in a row that are no action end the attempt. The model is told what was wrong, but not shown its bad reply.

**P32** The content of a file is asked for as plain text, never inside JSON.

**P33** Attempts take turns: the files that the step names, twice; only `run`; then anything.

**P34** A new conversation is told the goal, the step, the check and its output, the files, earlier attempts, and the results and wishes of the other steps; but never the steps that come later, unless they are about the same file.

**P35** Prompts are kept inside the window. Goal, step, check and notes survive every shortening. When the server refuses a prompt as too long, the window is taken for what it says, the prompt is made smaller and asked again.

**P36** Address, model and key come from the options or the environment; the window from `/props`, else `/api/v0/models`, else `/api/ps`, else 8192, at most 16384; the model from the list of the server.

**P37** When a new version of a file fails in a known way, others are drawn, and the check chooses. None is drawn of a file that a check which only looks into other files cannot see; the model is told so (8.6).

**P38** If the check says which file lacks which text, only that file can be written, and first a line with this text is added to it.

**P39** A file can be repaired by changing a single line.

**P40** What the model copies from its prompt behind a file is left out if the check refuses the file with it. Without a refusal it stays.

**P41** File tools work only inside the project folder, not through links, and not in `.untildone/`. `/workspace` means the project folder. A `run` command that starts with `cd` to a missing folder followed by `|| cd ~` or `|| cd /` stays in the project folder; when the first folder exists, the command uses it.

**P42** A command ends after `--command-seconds`; whatever it started ends with it, also in the background.

**P43** A command is stopped when it has more than 300 processes or 50 MB of output. All that it started is ended with it, also what goes on multiplying while it is being stopped. No file it writes can be larger than 5 GB.

**P44** A command has no input and the environment of 8.9; a failure anywhere in a pipe counts.

**P45** The test files of the user's checks, TASK.md and what `--protect` names are put back before a check runs. A test is free when the very step that it proves orders it to be changed ("Add a case for zero to tests/check.sh"), unless `--protect` names it; that another step orders it is not enough; "make tests/check.sh pass" orders no change of it. A test that a person wrote or changed between two runs, or names with `rework --check`, is theirs like one from before the task.

**P46** The files as they were before the task stay in `original/files/` (up to 200 MB in all), and the report names those that were changed, also those without a copy.

**P47** What the tool `delete` removes is in `set-aside/`.

**P48** The version that got farthest is kept: the next attempt starts from it, and it is what stays when the step is given up.

**P49** Finished work that a later step destroys comes back when its attempt ends. That also means a file that the finished step had to make (P7) and that its check does not look at.

**P50** After 16 turns without getting farther a step starts again from the files as they were when it began (not the step that puts the parts of a program together: P207).

**P51** A goal without steps is split into 1 to 6 steps, one per file; a thing that is no file ("output file") gets none, and a step for what another step is checked against is not worked on (P129). Without a usable plan the goal is the step.

**P52** A check of the model is taken only if it runs, fails now, ends within 30 s, changes nothing, does not want a file gone that the step does not ask to remove, and does not look at TASK.md. Trying it, here and in `draft` and `check`, leaves the project as it was, however it ends, also when it is stopped: nothing new, changed or gone. What it wrote is kept in `set-aside/` (for `draft` and `check`: with the temporary files). Named as not put back: files above 200 MB or 20,000 files in all, and folders that are skipped (8.5). What is inside such a folder, or in `.untildone/`, is not looked at.

**P53** A step without a check of the user is not done before every new file that it plainly says to write is there, what it says to delete is gone, and a new folder that it names is there, with something in it if something is to be put there.

**P54** A check of the model that fails for a third of `--effort` is dropped, because it may ask for what no result can be. The model is asked for another one, or only the files that the step names are looked for. When that is all that is left, or the model's word, the step ends at that moment, but it is not done: it is given up (`[~]`, exit 5), the report shows the check that was dropped and what it said last, and it is taken up again only as P179 says. The last look (P3) runs the dropped check once more; if it passes then, the step is done. Another check of the model that passes makes the step done, but not in place of tests that failed.

**P55** `draft` writes a TASK.md with steps and only usable checks, does nothing of the work, leaves no records, and never replaces a file without `--force`.

**P56** `check` finds the checks that already pass, cannot run, never end or change files, and names those that are missing or weak.

**P57** `status` prints the same report as `run`; `log` prints one line per event, `log --full` every word.

**P58** The queue works in the order of 4: urgent ones first, a task without an answer after `--slice` hours lets the others go first and continues later, one that is finished but had too little of its time left for the look at the finished program or at the rules of the task does so too and goes on with that look, as long as each share leaves less of it than the one before, tasks of one folder never overtake each other, unless a person moves them (P130).

**P59** Tasks can be added while the queue runs; `--watch` waits for more. There is one runner, and every change of the queue file waits for its lock. When the runner is stopped (SIGINT, SIGTERM, `queue stop`) its task waits and loses nothing.

**P76** With `draft --dir`, only the TASK.md of that folder counts and only that one is written.

**P77** A queue file that is damaged, half written or deleted while the queue runs ends nothing: the running task is finished, no task is lost, the damaged text is kept, and the user is told.

**P78** A command that sends SIGTERM to the run, its worker or the queue does not end them. A SIGTERM from somebody else, `queue stop` and Ctrl-C do.

**P79** Protected files, TASK.md too, are as the user left them after a stop, and at the next start after everything was killed; the changed version is in `set-aside`. What the user changed in between counts.

**P80** When `--hours` are over before a server answered, the run ends with 2 and the state is `incomplete`.

**P81** A clock that is set forward or back neither ends a run nor hides a frozen worker.

**P82** A server that answers but fails every request, the smallest too, costs no tries, because the model never had a chance. The harness waits 30, 60, 120, 240, then 300 s between requests (at most 60 with `--server-cmd`) and says so, on the terminal and in `status`. `--hours` ends it.

**P83** A reply that is still growing at `--turn-seconds` is not thrown away: the next request goes on after it, up to 5 times the length of a reply. The limit doubles, up to 1800 s.

**P84** A server that does not take a field, a schema, a system message or a begun answer gets the request without it.

**P60** A task that cannot run is tried 3 times and then left as `failed`; the others go on, and the runner ends with 1.

**P61** A mistake in the options, also in those that `queue run` passes on, is an error (2) before any work.

**P62** `transcript.jsonl` holds every message to the model and every reply. It does not grow beyond 50 MB, twice.

**P63** `journal.jsonl` holds the events of section 6 with these fields; a line cut off by a crash does no harm.

**P64** `state.json` is complete at every moment.

**P65** `report.txt` holds the report, also with `--quiet`.

**P66** A failed Python `assert` shows the actual value, the expected one and the difference. A `grep` or `test` that fails in silence is explained in words (for `! grep` too: the text must NOT be in the file), and what a command printed into `grep` is shown.

**P67** Commands and checks run through `--shell-prefix`.

**P68** From one request of a conversation to the next, messages are only added at the end, until it has to be shortened. (The server's cache lives from that.)

**P69** `.untildone/` stays out of git. After a run its owner can write and delete it, whatever a command did to its rights.

**P70** `--version` prints `untildone X.Y.Z`.

**P71** On a Mac the machine is kept awake while it works (`caffeinate -i -s -w <pid>`).

**P72** A command that uses more than half of the memory of the machine is stopped. On Linux, memory that several of its programs share counts once.

**P73** When the machine has no room to start a program, it waits 1, 2, 4 ... 30 s and tries again: for the worker without a limit, for a command 8 times.

**P74** If no worker can start (9 crashes), or 17 crashes in a row bring no progress, the run ends with 3 instead of trying for ever. The same command then goes on with all steps that were open.

**P75** An error inside the harness costs one attempt, not the run.

**P90** A ticked step without a check is left alone and reported as ticked, not as checked (exit 4); a ticked step with a check is done only when the check passes; a tick that is written while the task runs counts for nothing.

**P91** A check whose program prints much into `grep -q` or `head` does not fail because these ended first, and a program that holds the pipe open is not waited for.

**P92** `check` shows every step and every check that a person sees in the file, however the file was saved.

**P93** A task that ends at once without an answer, each time, is given up after three times with the reason; it does not go round for ever.

**P94** A task that still runs after its runner was killed is waited for, not started twice and not counted as an error.

**P95** The result of a task that was removed while it ran is not given to a new task with the same number.

**P96** Closing the terminal does not end the queue.

**P97** Files and folders are moved, renamed and copied with their content; a file that was in the way is kept in `set-aside/`; the protections are those of the other tools; and only steps that can need these tools see them.

**P98** A step that says to move, rename or copy a file is not done with a new text in its place: the real file is put back, the model is told, and the step ends as always.

**P99** No such demand is made when the step or its check wants the content changed.

**P100** `--help` and `-h` behind any command, whatever else is on the line, and `help COMMAND`, print its help on stdout, with an example first, and exit with 0. `untildone` alone says briefly on stderr how to begin (2).

**P101** A mistake on the command line is explained on stderr, with what was probably meant. It is never done instead. Options may stand before the command.

**P102** stdout has only the result; what goes on, why it could not run and what to do next is on stderr.

**P103** `--json` of `status`, `log` and `queue` has the form of section 2.

**P104** Colours, a moving line, hints, questions and a pager appear only at a terminal (the questions of `plan` also with `--answers`); colours not with `NO_COLOR`, `TERM=dumb` or `--no-color`, and with `FORCE_COLOR` in a pipe, too. Control characters in a text are not sent to a terminal.

**P105** At a terminal `run` and `draft` show at once that they work. Ctrl-C ends every command at once, also while a server does not answer, together with what it started.

**P106** At a terminal, without `--force` or `--no-input`, `draft` asks before it replaces a file and `queue remove` before it takes a task out. Elsewhere nobody is asked: `draft` refuses (3), `queue remove` does it.

**P107** `run --dry-run` and `queue remove --dry-run` say what would be done, and write nothing and ask no server. `queue run` refuses it (2).

**P108** Settings are taken from the option, else the environment, else the file of the project, else the file of the user. The file of a project cannot choose the server, the key, a program to start, or whether and where `plan` searches, and the model cannot change it.

**P109** The key can come from a file or stdin, the task from stdin, and a draft can go to stdout.

**P115** A run does not wait in silence. When the server has failed 3 times in a row, or said nothing twice within `--first-token-seconds` or once for 60 s (longer when it was as slow before and worked), the run says so, also in `status` (`trouble`), and says when it works again. A run whose time is over while it waits says in its report what it waited for, also when no server was there at all. `draft` ends then (3).

**P114** The API key goes to the model server and nowhere else: it is in no file of `.untildone/` (a key of 12 characters or more that a command or the server prints becomes `***`; only what the server itself writes into `server.log` is as it is), in no message, in no list of processes, and the commands of the model do not get it. A name and a password in the address of the server (`http://NAME:PASSWORD@HOST`), and what stands behind a `?` there, are not used, and are in no record either.

**P110** A file that the step does not say to delete is not lost because the model wrote a new one with its name elsewhere.

**P111** A step that says to move, rename or copy a file and to add something to it is not done while the old text is missing in the new file.

**P112** The report names, at most ten, the files from before the run whose content is, for the most part, nowhere in the folder any more, unless a step plainly said so, and where their copy is. It is silent about edited, moved, split, merged, converted and packed files.

**P126** A plan of the model is made sound: a remark behind a file name is dropped, a step that writes tests comes after the programs and is done when at least one test runs and all pass, a file that a sentence of the goal plainly says to write has a step, and the check of a program runs it, or, without a usable proposal, reads it as a program; it never looks for words in its text. Which words the model expects in a file is never a check, for a text neither: a new text is only looked for, and the exit code says so (P8). A text that a check of the user looks for in a file is asked for as a line and put in; for a check that the model wrote that is never done.

**P127** Two files of the user in one folder with the same name but for the ending (`note.png`, `note.txt`), that the goal names or whose folder it names, are an example: if the model says that the program prints the second when it gets the first, that is the check, for up to three such pairs (more of one folder: P1131). When each of the two is a text and the endings do not tell which goes in (`.in`, `.input`) or comes out (`.txt`, `.out`, `.expected`), as with `orders.csv` and `orders.json`, the model is asked which way round it is. What a person cannot see in the answer does not count in the comparison: white space at the end of its lines, a carriage return, lines with nothing but white space, a last line without its end; nor do lines that the program prints with nothing but white space in them. What a person can see does: one space or two, a tab or spaces. And so does what the program prints at the end of a line that has something in it (P138). A program that writes over an answer fails. Such a check is not given up as a check that the model made up is: it stays until the step ends. A later step that writes tests is told of them.

**P129** A step of a plan is not worked on when all that it names are files of the user that the check of another step is measured with: the two files of an example (P127), or a protected file (P45) that the check names. That is seen as soon as that check is made, before the model is asked anything about the step. The files stay as they are, the report says what they are for (`nothing to do`), and the exit code is that of the other steps. `draft` leaves such a step out of the TASK.md and says so. The step is worked on as any other when it has a check of its own, also makes a new file, or when a sentence of the goal plainly says to write one of the files. That a check only reads a file is not enough.

**P1142** The same counts for a text in a folder that the command of the example gets (the rule `folder-input`): for `python3 site.py source out`, whose result is in the folder expected, a step "Write source/posts/bread.md" has nothing to do. Such a step wrote another post there, the example could not come out right any more, and the run was `FAILED`. Not a program in that folder, and not what a sentence of the goal says to write.

**P128** With `--rework N` (2 unless told otherwise, 0 for never), when every step has ended and 2 minutes or more are left of `--hours`, or there is no limit, what did not end well is taken up again by itself, in at most N rounds of the run (`once_more` in the journal). A step that was given up after its tries is worked on again with all its tries, from its best version, in a new conversation that names what was tried; when the round before got its check no farther, it is not. A step that nothing tested has a test written for it, once, as in P166. No check is taken away or changed by this, but for P179. A step that was given up because the worker crashed on it, or because other steps keep breaking it, is not taken up. The report says how often it was done, and when the last round got no farther. `untildone rework` gives the run its rounds back.

**P113** When all is done, the result is spoiled in a copy, to see whether the checks notice. The report and `status --json` say `WEAK CHECK` for a step whose check also passes when a file that the step made is empty, or when most of its parts are missing one at a time, and when a program prints the same although the file that the step names as its input is empty, or the files that only the check gives to it. The same for a check that starts a Python file with tests and runs none of them (known from Python 3.12 on). Neither the files of the user, nor the status, nor the exit code change; it takes at most about a minute, and a run that dies there twice ends without it.

**P120** A server without any model, one without the model that was asked for, an address that lacks its `/v1` and a text that is no address are told apart by `run` and `draft`, with the command or the address that helps (3).

**P121** A wrong command line, a missing task, a folder that is not there or is a file, and the home folder are explained with what to do instead, and nothing new is left in the folder. The commands that `draft` names at its end work as they are.

**P122** The report names the new files, and the steps whose check passed without any work. `status` says `stopped` when nobody works on a task that has no end yet, and why a run could not start.

**P123** `run TASK --fresh` begins the same task anew: files stay as they are, the old records go to `previous-<unix time>/`.

**P712** `queue run` ends with exit code 1 when a task of the line could not run, or ended `FAILED` and was not repaired since with `rework`; a task that is `UNPROVEN` is no failure. The tasks behind a failed one are worked on all the same.

**P713** `queue rework ID` puts a task that is over back in line, with the same number. What did not pass is taken up again, and the words, the step and the check of the person count as for `rework` (P161, P165, P166). A task that could not run is tried again. A task that runs is left alone, and so is one that waits when nothing is said (2); one that has begun and waits takes the words and keeps its place. It goes behind a later task that has begun in the same folder and whose record is there, so that this one does not begin again. A task whose own record is in the folder goes before those that wait for the same folder: else the first of them would put it away, with the words in it. When all that is missing is the look at the finished program or at the rules of the task (`look_skipped`, `unsure`), it goes back without words as well, and that look is made up for. When everything else passed and nothing is said, or a later task has worked in the folder and something is said, nothing is changed and the reason is given (3). `--accept`: the person has looked at the result and says that it is right. The checks that the model wrote are theirs from then on, the line of `untildone draft` is taken out of the TASK.md, and the checks run once more; it goes with no words, step or check, and without such a check nothing is changed (3).

**P124** The line says why a task could not run, and has `[~]` in front of one that ended with a check that does not pass. A task that is added twice is noted.

**P130** `queue move` puts a waiting task first, last, one place up or down, or right before or behind another one, and says which place it has then. First means before all that wait, also before urgent ones. A move that changes nothing says so (0). Refused with the reason, and without any change, are (2): a task that is not in the line, that runs now or that is over, a place before the one that runs or beside one that is over, and a place before a task that has begun in the same folder, because that one would have to start again.

**P131** Tasks can be moved while the queue runs. The task that runs is not interrupted; the next one is taken in the new order. The order survives a stop of the runner, and the task that was stopped goes on first. Moves at the same time wait for each other, and none loses a task, also when it is killed.

**P125** `draft` ends (3) with what the server said when it fails every request; at a terminal `run` shows it while it waits.

**P132** A talk of `plan` ends, after the yes of the person, in PLAN.md (the problem word for word, what was understood, the options with what is found and missing on this machine, the checklist, and for each step who vouches for its tests, or that nobody checks it), in a TASK.md that `check` finds ready to run, in the files of the examples, and, if the person wants, in one waiting task in the line. The work is not begun. When it is, the model cannot change the files in `examples/` that a check compares with or puts in, unless a step names them.

**P133** `plan` stops at any question, also with Ctrl-C, and the same command goes on at that question; what the model and the web had said is not asked again. Every question, answer, proposal and search is in `plan.jsonl`. A PLAN.md or TASK.md that is there is replaced only after a yes.

**P134** With `--no-search`, `--search none` or `UNTILDONE_SEARCH=none`, `plan` asks no server but that of the model. A search that fails, or is switched off, is said, also in PLAN.md, and the talk goes on. The text of web pages is given to the model only when it proposes options, between marks and named as text of strangers; nothing in it is done.

**P714** Words from outside cannot take over. (1) What looks like a mark between the speakers of a talk (`<|system|>`, `<|im_end|>`, `<think>`, `[INST]`) goes to the model with a space after its first character, in every question of `plan` and of `run`, because a model server reads such marks also in the middle of a text. (2) Characters that cannot be seen, and parts of a web page that the page hides, are not read. (3) A page or a search result that gives orders to the model that reads it ("ignore your previous instructions") is left out as a whole, also as a source; the person is told, with the words, and `plan.jsonl` has a row `left_out`. (4) A way whose text has a command that runs what it has just fetched, deletes folders or becomes root is not offered, and that is said. No list of such words is complete: P134 holds as well.

**P135** `plan` without a person at a terminal and without `--answers`, or with `--no-input` alone, exits with 2; without a model server with 3. Then nothing is written. The search is chosen by the option, else the environment, else the file of the user, never by the file of the project.

**P136** When a step has exactly one file to make, of a kind that people write by hand (P139), an attempt that writes the files that the step names begins with the request for the content of that file, and the journal says that the harness chose this (`straight_to_file`). In every other turn, and for every other step, the model is asked for an action first (8.3).

**P1143** When a step makes several programs, each one that is missing is asked for directly, one after the other in the order of the step, once in each attempt that may write files, and these turns are not taken from those of the attempt (the rule `each-file`; `straight_to_file` in the journal). The same counts for a program that the check of this step starts, that is not there, and that a step before was to make (`can't open file 'mini.py'`). A module that a later step makes may be written early (P1010), and is not ordered. Asked what to do, a model that had written the first of four files read the task for 77 turns.

**P1144** A step that names several programs does not start again from the files as they were (`start_clean`), just as a program of several parts does not (the rule `several-stay`). What ended worse than the best version still goes back to that one.

**P1145** The prompt of a step of a person about a program that steps before have made has half of its room for the files, as in P202: first all files of the program, then examples in what is left, and it names the files for which there was no room (the rule `all-in-sight`).

**P1146** What the model said last in an attempt, when no change followed it, is told to the next attempt as its own words that nobody has proven, in at most 300 characters (state: `last_said`). Only for a model that thinks before it acts (`--think`); the guess of another one competes with the facts (the rule `last-words`).

**P1147** A command that ends with a blank was cut at a double quote that should have been escaped in the JSON. It is not run, and the answer says so (the rule `cut-at-quote`; journal: `command_cut`).

**P1148** On a Mac, `cat -A` shows hidden signs as on Linux when the model types it (the rule `linux-cat`), as P716 does for `sed -i`.

**P1149** A step that orders to repair, fix, correct or debug something is not told that something has to be added to a file (the rule `mend-not-add`, P232).

**P137** An action has a largest size, since the content of a file is never part of it: the form limits its command to 1000 characters and the text of a note to 500. A reply to the question for an action that is longer than 1640 characters is stopped at once (`cut`: `long`), and a command of 1000 characters or more is not run: its end is missing. The model is told so, and the turn is a useless reply like any other (`no_action`).

**P138** In the comparison with an example, white space that the program prints at the end of a line with something in it is a difference, also a carriage return, whatever the answer has there (the rule `exact-ends`). The model is shown the line as it printed it and as it must be, with the white space made visible, and is told in words what is at the end ("1 space", "3 spaces", "a carriage return").

**P139** A file is of a kind that people write by hand when it is a program (`.py`, `.sh`, `.js`, `.rb`, `.pl`, `.php`, `.c`, `.h`, `.cpp`, `.go`, `.rs`, `.java`, `.ts`, `.tsx`, `.jsx`, `.sql`), a page or a document (`.md`, `.html`, `.htm`, `.css`), a `.toml`, `.yaml` or `.yml`, a `Makefile` or a `Dockerfile`. Every other file (`.txt`, `.json`, `.csv`, `.log`, no ending) can be what a program printed, so for a step that makes one the model is asked for an action first: it can run the program (the rule `typed-only`).

**P140** (branch `blood`) A file that ends in `.blood` is a program of the Blood language (the rule `runs-blood`). It is started with `blood run FILE`, with ` -- ` before its arguments; a comparison with an example is written and read with that command. A file `*_test.blood` or `*_tests.blood` holds tests, and its check is `grep -q '^test ' FILE && blood test`, run in the folder of the file. The least that a Blood file must be is that it is there and not empty, and that its language can read it (P143). A step that makes a Blood program is asked for a command that runs it, like a step that makes a Python program. With the rule switched off, a Blood file is a file like any other.

**P141** (branch `blood`) Where the tools of Blood are installed and the person asks for Blood (P194), programs are written in Blood only (the rule `only-blood`). The briefing of a step that speaks of a Blood file begins, after the task, with what `blood guide` and `blood guide std` print, without the blocks `std.bytes.Bytes`, `std.json`, `std.path`, `tests:` and the lines on `OrderedMap`, in at most 0.4 of the briefing; the other parts get the rest. A write to a file that is not there and ends in `.py`, `.js`, `.mjs`, `.ts`, `.rb`, `.pl`, `.php`, `.lua`, `.go`, `.rs`, `.c`, `.cpp`, `.java` or `.sh` writes nothing; the model is told to write the same name with `.blood`, and the journal has `other_language` (`step`, `path`). The example in the instructions names `hello.blood`. A file that exists already may be changed. Without the tools of Blood on the PATH nothing of this happens.

**P142** (branch `blood`) When the check of a step fails because the language of a file could not read it, and names the line (the rule `mend-line`), the next turn asks for that line only. That is so when the output of the check, before the list of its commands, has a line with `rejected WORD:`, `syntax error` or `: error: expected` and `FILE:LINE` in it (Blood, Go, C), or a line that begins with `SyntaxError: `, `IndentationError: ` or `TabError: ` at most six lines after `File "FILE", line LINE` (Python); when the file may be written in this attempt and has that line; and when the files are as they were when the check failed. The model is shown the three lines before and after it with their numbers, the line of the language with up to two lines `hint:`, `help:` or `note:` that follow it, and for a Blood file the guide of P141 first; it is not shown what the program should have printed. Its answer, of one to six lines, replaces the line: without line numbers that it copied, and with the indentation of the old line when it has none. An answer that is the line as it was, empty, or longer is no repair: the model is told so with the words of the language once more, and asked again, up to three times in the turn. The turn is counted once, and the journal has `mend_line` (`step`, `attempt`, `turn`, `path`, `line`, `says`, `s`, `tokens`, `asked`, `came`). When no repair came, the model is asked what to do, as in every other turn. The same line with the same words of the language is asked for once in an attempt. A program that ran and fell (a traceback of Python) is not repaired this way.

**P143** (branch `blood`) The least proof of a Blood file, where no better check is known, is `test -s FILE && if test -e package.blood; then blood check; fi && ! { blood run FILE < /dev/null 2>&1 || true; } | grep -E -A6 '^(error: )?\[[a-z]+\] rejected '`, run in the folder of the file (the rules `blood-reads` and `starts-too`). The file is run with nothing to read, in a package too, and only a refusal of the compiler fails the check, with its lines printed; what the program does then, and how it ends, does not count. Without `starts-too` a package is only checked and not run; without `blood-reads` a file alone is only looked for.

**P144** (branch `blood`) When the check of a step fails with a refusal of the Blood compiler that says exactly what to write, the harness writes it and runs the check again, up to 40 times for one check, until the check passes or the compiler says something else (the rule `as-told`). These are: ``rejected old_syntax: `A` was removed; write `B` instead`` (every `A` that stands as a word becomes `B`); ``rejected syntax_error: a path uses dots`` (every `::` that no `<` follows becomes `.`); ``has no `as` cast operator; use `.to_T()` instead`` (every ` as TYPE` after a name, a `)` or a `]` becomes `.to_TYPE()`); ``has no `&`: pass`` (the one `&` at the place that is named is left out); ``rejected dot_call: no method `.to_T` on `T` `` with the same type twice (the first `.to_T()` of the line that is named is left out); ``no method `.push_str` on `str` `` with the hint ``on `str` use `s.push(more)` `` (the first `.push_str(` of the line that is named becomes `.push(`); ``rejected syntax_error: a string takes double quotes`` (the text in single quotes at the place that is named gets double quotes, when it holds none); ``rejected type_mismatch: expected `str`, found `u64` `` at one character in single quotes (it gets double quotes); ``takes argument N by `mut`, but this argument is `view`; the callee writes it: write `mut` at the call`` (`mut ` is put before the argument at the place that is named, when a name begins there); ``mutability goes before the parameter name: write `mut x: T` instead of `x: mut T` `` (when the line that is named holds one `NAME: mut `, it becomes `mut NAME: `); ``takes argument N by `move`, but this argument is `view` `` with ``or `.clone()` it`` (the argument at the place that is named gets `.clone()`, when it is a name, a path of names, or one of them with `[…]`). Nothing inside a string or after `//` is changed, and only a Blood file that may be written. Each change is in the journal as `as_told` (`step`, `path`, `line`, `what`), and the model is told what was done with the result of its action; the conversation shows the file as it is now. No turn is counted for it. A refusal in other words is left to the model.

**P145** (branch `blood`) The guide of P141 begins with one complete program in Blood (the rule `shown-program`): a counter of words that reads a file or the standard input, with its lists, loops and its exit code, under the line `A COMPLETE PROGRAM IN BLOOD, for how the language is written (it is not your task):`. Of what `blood guide` prints, only the part from `5 core laws:` on follows, without the lines that begin with `CLI:`, `Run:`, `Stdlib:` and `Verbs`; then the standard library as in P141. The program is run once with the installed `blood` before it is shown, with `a b a` as its input: when it does not print `a 2` and `b 1`, the guide is as in P141.

**P146** (branch `blood`) When the Blood compiler refuses a line, the harness looks up in the library of Blood what the refusal and the line name, and shows it with the refusal (the rule `looked-up`): in the question of P142, after `CHECK STILL FAILS` in the result of an action, and after `Now it fails` at the start of an attempt. The names are: every `std.A.B…` in the first line of the refusal before `did you mean`, the first two after it, every `std.A.B…` in the code of the refused line (not in a string or a comment), and for ``no method `.M` on `T` `` the name `HOME.M`, where HOME is `std.text` for `str`, `std.T` for a number type, `Vec`, `Map` and `Set`, and T itself without its `<…>` when it begins with `std.`; at most six. They are asked for with `blood show --sig NAMES` in an empty package. What is shown begins with ``The library of Blood declares (`blood show --sig NAME` prints this):``, then for each name that does not exist ``There is no `NAME` in Blood.``, then, when anything near was found, `What there is:` and the declarations of up to three names that `blood show` calls near in the same namespace, or else of up to three functions that `blood map "HOME.*WORD*" --limit 4` lists directly in HOME for the first word of the name (of three letters or more) that finds any; then the declarations of the names that exist. At most eight lines. Before all that stands one sentence on how Blood does it, when the refusal is ``expected `str`, found `NUMBER TYPE` `` (a number becomes text inside a string, `"${n}"`) or ``expected `INTEGER TYPE`, found `str` `` (`std.num.parse_u64(s)?`, whose declaration is then among those shown). Nothing is shown when there is neither a name nor such a sentence.

**P147** (branch `blood`) A turn after which a language stops farther down the same file than before it, or no longer refuses the file, is not taken from the turns of the attempt (`--turns`), up to twice that number in one attempt (the rule `moved-on`). "Stops" is the place that P142 finds in what the check printed. Such a turn is in the journal as `spared` (`step`, `attempt`, `turn`, `from`, `to`: the lines, `to` 0 when the file is read to its end). The turn still counts in the turns of the step and of the run.

**P148** (branch `blood`) A line that comes as the answer of P142 is not written when it opens or closes another number of `{` `}` than the line in its place (counted outside strings and `//` comments), unless what the language says speaks of a delimiter or a brace (the rule `same-braces`). The model is told that with the line as it is, and asked again, within the three questions of P142.

**P149** (branch `blood`) A failure that nobody handles is passed on to the caller (the rule `passed-on`), in the way and under the limits of P144, and written to the journal as `as_told` too. ``rejected unhandled_failure: `F` is not handled here — add `F` to this function's `fails { ... }` clause``: `F` is added to the `fails { … }` of the nearest line above that begins with `fn NAME` or `pub fn NAME`, or ` fails { F }` is put before the `{` that ends that line when it has no `fails`; nothing is changed when that line does not end with `{`, when it holds the word `needs` and no `fails`, or when `F` is in it. ``rejected unhandled_failure: `NAME` raises `F` ``: a `?` is put behind the call that begins at the place that is named, when a name with `(` begins there, its bracket closes on that line, and neither `?` nor `.` follows. ``rejected non_exhaustive_match: this `catch` does not cover every case of `F` — handle the remaining cases, or add `_ => ?` ``: `_ => ?` is added as the last arm of the first `catch { … }` from the place that is named on, on a line of its own when the closing bracket stands alone on its line, and behind a comma otherwise; nothing is changed when an arm `_ =>` is there. With `UNTILDONE_WITHOUT=passed-on` none of the three is written.

**P150** With `--think on` or `--think N` a question that wants a form filled in or one line (the plan, a check, a line to add, the wrong line, its new text, the line of P142) is asked without thinking, as with `--think off` (the rule `think-to-act`). An action is asked with it; for the content of a file see P153.

**P151** After a turn without an action the next action of the attempt is asked without thinking, until one comes (the rule `act-now`). So a thought that goes round and leads to nothing is followed by an action, not by the same thought.

**P152** A check of the model that compares everything in the program of the step with a text (`test "$(cat F)" = "…"`) is not taken: no program that also does its work can be that text (the rule `whole-source`).

**P153** With `--think on` or `--think N` the content of a file is asked without thinking and with its code block opened, as with `--think off` (the rule `write-quietly`). The model thinks when it chooses the action; what it chose is then written out.

**P154** A command of the model that searches a folder with all that is below it (`find`, `grep -r`, `ls -R`, `rg`, `tree`, `du`) is not run when the project folder is itself below that folder (`/`, `~`, `..`), unless `find` is given `-maxdepth` or the task names the folder (the rule `search-here`). The model is told why, and how to list the files of the project.

**P155** When the language of a file says in a syntax error that it expected something and found the first word of a line instead (`syntax_error: expected X, found Y`, `error: expected X before Y`, with the column of that word), the line that P142 asks for is the last line of code above it, and the question says that what was expected is missing at its end (the rule `line-above`).

**P156** When a silent check is explained by running again what it pipes into `grep`, only a piece that `bash -n` can read is run, without a `then`, `else`, `do`, `if` or `while` before it; a piece that is cut out of `{ …; }` or a loop is taken longer, or left out (the rule `whole-commands`). The model is never shown a syntax error that the harness made.

**P157** Two files of the user that belong together become the check of a program only when the model says which command prints one of them, and, where the names do not tell, also which of the two is read. Where the model may think (`--think on`, `--think N`), these two questions are asked with a thought of at most 256 tokens (`reasoning_budget_tokens`), and not without one as those of P150 (the rule `brief-thought`).

**P158** When the code block of a file, opened by the harness, is closed and an empty line follows, the reply ends there and is whole, if no other code block stands in the file before (the rule `file-ends`). What a model writes after its file is not waited for.

**P159** (branch `blood`) When the Blood compiler refuses a whole number that `main` returns, because `main` has no return type (``expected `()`, found `u64` ``), the harness writes `-> u8` at `fn main()`, in the way and under the limits of P144 (the rule `exit-code`).

**P160** The report of a run that has ended begins with a verdict, one word and why: `SUCCESS` (exit code 0), `UNPROVEN` (4: finished, but something is not proven, and the line says what: nothing tested what some step made, but for a document (P180), and the steps are named; or no check compares with the example of the person (P171, P708), the answer is the same whatever goes in (P191), the program breaks off on an empty file that the task speaks of (P707), the look at the finished program was skipped (P190), only tests of the model prove the work (P711) or a step of it that made a program (P1170), the rules of the task were not tried to the end (P718), or only cases that the model thought up do not pass (P201)) or `FAILED` (5 and 2; the steps are named). After `FAILED` the part `WHAT WENT WRONG` tells for every step that is not done: the step, whether it was given up, cut off or never begun, its check, and what the check printed last, in whole lines, at most 10; and it says so when the model thought up the check, which may then be what is wrong. The part `WHAT YOU CAN DO` names the commands that go on from there. `status --json` has the word as `verdict`, `""` while there is none.

**P161** `rework [WHAT IS WRONG]` gives a result back to be repaired. The files stay as they are. Without `--step` every step that is not done is taken up again, with all its tries; the words of the person stand in every briefing of the step, as `THE PERSON LOOKED AT THE RESULT AND SAYS`. Words that no attempt was made with yet, because no server answered or the run was stopped before its first turn, are not replaced by the next ones: both are said. Files that they name may be changed too. When they name one that is there, the files that they name and then those of the step are asked for at once, each once, at most 4, if they are such as people type. A check that the model thought up is replaced by another; one that compares with an example of the user, or runs the tests, stays; `--check` puts the check of the person in its place. When nothing failed, or the named step is done, the words become a new step at the end; without words nothing is done and it exits with 3, if no step is unproven (P166). The task is still the same one: `run TASK.md` afterwards goes on with it.

**P162** (branch `blood`) A step whose check runs `blood test` is shown two tests in Blood that work (the rule `shown-test`): one that calls a function of the program, and one that reads files, under the line `HOW TESTS ARE WRITTEN IN BLOOD (an example, not your task).` They are run once before they are shown; a compiler that does not pass them shows nothing.

**P163** (branch `blood`) When the goal or the step names a file in Blood, the question for a command that proves the step has examples in Blood, not in Python (the rule `blood-checks`): `blood run -- in.txt | grep -qi hello`, `blood test`, `test ! -e old.txt`.

**P164** When a change breaks a finished step, the model is told what the check of that step said, not only that it fails (the rule `broke-says`).

**P165** When a person gives back a result that passed all its checks, without a check of their own, the mistake is first caught in a test (the rule `fail-first`): a new file next to the program (`test_rework_N.py`, `rework_N_tests.blood`) that runs and FAILS on the program as it is. One that cannot run, or that passes already, is not taken; the model gets four tries, and hears what happened. A file of that name that is there already is left alone, and the test gets the next free name (`test_rework_N_2.py`). The test is then protected, and the step is done when the tests pass; it is not given up for another check, as other checks of the model are. When no such test comes, its file is removed and the step gets a check as any other.

**P166** `rework` on a result that is `UNPROVEN` has a test written for each step that nothing tested, as in P165 and under the same rule, about what the step says. The program may be right: this test may pass at once, and the step is proven. When it fails at what it asserts, the program is repaired until it passes. A test that calls no function of the program, or that cannot run, is not taken. When no test comes, for a text for example, the step stays finished and unproven, and nothing is changed; the report does not offer a test when no such step names a program that one can be written for. While nothing of the person proves any part of the work, the whole stays `UNPROVEN` (P711). It also stays so while this test is all that proves a step that made a program (P1170): the report then shows how the person accepts the test.

**P167** (branch `blood`) When a text is wanted and a `u8` was found, the hint of P146 says that it is a byte of a text and how it is appended (`push_byte`, `std.bytes.Bytes`), not how a number is written (the rule `byte-is-text`).

**P168** The room that a thought needs is added to `max_tokens` only for a question that may be answered with a thought. A question asked without thinking (P27, P150, P151, P153) gets the room of its answer, 80 tokens for one line, unless the model has thought for more than 400 characters although it was asked not to.

**P169** (branch `blood`) A check of the model that starts the package (`blood run -- 14`, without a file) is a check of `main.blood`, and of the file with `fn main`, when `package.blood` stands beside it (the rule `package-run`).

**P170** In a check of the model `test $?` looks at the command before it only: `a && b; test $? -eq 1` is taken as `a && { b; test $? -eq 1; }`, so that it does not pass because `a` failed (the rule `own-status`).

**P171** When a sentence of the task names two files of the person with the same name but for the ending and says that they are an example or show something (the rule `shown-pair`): both are protected; a command in the task that starts a program with a file of the kind of one of them, and none with the other's, says which one goes in, and the model is not asked for it a second time; and a run whose checks all pass, but none compares that particular input and answer pair, is `UNPROVEN` (4). Each example pair is accounted for separately, even when another pair was compared or the person supplied an unrelated check.

**P172** A check of the model is refused when it looks (`ls`, `cat`, `test -e` and their like) at a file, or starts a script, that is not there and that neither the task nor a step names (the rule `known-files`).

**P173** When all files that a step says to make are there and were made in this run, by an earlier step, a check that names one of them is taken although it passes at once, and without such a check it is looked for whether they are there; so nothing is done twice (the rule `made-before`).

**P174** Tries in which the language of a file could not read it (P142) do not count toward dropping the check of the model (P54): it has said nothing yet. They count toward `--effort` (the rule `heard-first`).

**P175** The check of a step that saves what a program prints in a file ("save what it prints for access.log in stats.txt") runs the program and compares, when the task shows one whole command for it whose files are there: `COMMAND > /dev/null && COMMAND | diff - stats.txt`. The model is not asked (the rule `saved-output`).

**P176** The check that runs the tests which a step has to write is not dropped (P54): it is made by the harness and can be passed (the rule `tests-stay`).

**P177** (branch `blood`) When a refusal names a type of the library in its first line, the declarations of P146 are followed by what the type is made of, from `blood show`: the public fields of a struct and how one is written, the names of an enum; also for the types of its fields, three types in all (the rule `shown-type`).

**P178** With `--hours`, one command or check that the person gave no limit of its own takes at most a twentieth of the run, but not less than 30 seconds, and never more than the default (the rule `time-share`).

**P179** A step that was given up because a check that the model thought up never passed (P54) is taken up again by `--rework` once, with another check of the model; the dropped one is refused when the model proposes it again, and stays in the report, and a check that passes before any new work is refused in this round. A check of the person, one that compares with the person's files and one that runs tests are never replaced (the rule `another-check`).

**P180** The report of a run that has ended lists under `WHAT WAS TESTED`, for each step that is done, what its check tried, in words where there are words for it: the command and the file that its output is the same as, the names of the tests that pass, else the check itself; it names what was not tested, and says that nothing else was tried. A document alone does not make the work `UNPROVEN`: a step that made only files named as documents are (README, CHANGELOG, LICENSE, CONTRIBUTING and the like), checked for being there, leaves the verdict `SUCCESS` (0) when another step was tested, and the first line names the document as not tested, to be read by the person (`read` in `status --json`). No test is written for it. Any other file counts as before, also a text, because it can be what a program printed.

**P181** While the tests of a project are still to be written by a later step, a check that the model proposes for an earlier step does not run them: a test command (`blood test`, `pytest`, `python3 -m unittest`) that is joined to the rest with `&&` is left out, and a check from which it cannot be taken out is refused (the rule `later-tests`). The step that writes the tests runs them. The same holds for any other file that only a later step makes and that is not there yet: the parts of the check that look into it are left out, unless the check writes that file itself or the step names it.

**P182** When a check of a Blood program ends with a failure that names no place (`blood failure: std.sys.IoError`, or a test that "returned error"), the check runs once more on a copy of the project in which each statement that can fail first prints its place, and what the model and the report are told names the file, the line and its text (the rule `where-it-stopped`). The files of the project are not changed. When the copy does not compile or prints no place, nothing is added.

**P183** For a step that makes a program, when the example files are shown to the model whole, it is asked which command runs the program on one of them and what a right program prints then, twice, with a short thought at most. The harness makes the check: the command, and a search for each line that is in both answers (4 at most, those that are not in the input first). There is no such check when the answers do not agree, when each line stands in the input too, when the command is more than one plain command, or when it is given the project folder itself; then the model is asked for a check as before (the rule `worked-out`). Of each example file 300 characters are shown; a longer one is shown whole when it fits into what the others leave free of 1200 characters (the rule `whole-examples`).

**P184** When a written file fails its check and other whole versions of it are drawn, a version that its language refuses is repaired before it is judged, as a written file is (the rule `mended-drafts`): first what the compiler says word for word (P144), then the line that it names is asked for alone (P142), up to 6 lines for one version, until the check passes, the language reads the file, no repair comes, or the same line is refused in the same words. The version that is judged, kept and shown is the repaired one. No turn is counted; each line is in the journal as `mend_draft` and counts as a quarter of a version.

**P185** (branch `blood`) A text is written as it is (the rule `text-is-bytes`). When the compiler says ``rejected dot_call: no method `.as_bytes` on `str` ``, the `.as_bytes()` that ends the argument list of a `write_out(…)` or `write_text(…)` on the line that is named is left out, every one of that line, as P144 does it: no turn is counted, the journal has `as_told`, and the model is told. Anywhere else the bytes may be wanted, and the line is left to the model.

**P186** (branch `blood`) Behind the guide of P141 stand at most two small whole programs in Blood for the kind of job that the words of the task name (the rule `job-cards`): files in a folder and below it, JSON read, another program started, counts sorted, a text gone through by character, lines of names and values, a message with exit code 1. Each stands under a line that begins with `HOW IT IS DONE IN BLOOD:`. They take only the room that the guide leaves of its share, so with a small context there may be none, and they are shown only when the first example of the guide runs with the compiler that is installed. The choice depends on the task alone and stays the same for the whole run.

**P187** A step of a plan is not worked on either when each file that it names is there, the task calls it an example in a sentence that names it, and the task asks nothing for it (the rule `given-example`): no sentence says to write it, and neither a sentence that names it nor the one after that speaks of a change. The report says `nothing to do: FILE is an example that you gave`, and in the event `no_work` the field `held_by` is 0. As in P129, a step with a check of its own is worked on. For one of two files that belong together (P127) this is decided after the checks of the other steps, so that P129 comes first.

**P188** When the task shows the program in backticks with the word `URL` where its input goes, a check that is made from an example gives the program the URL of the example file, `"file://$PWD/FILE"`, and not its name (the rule `url-example`).

**P189** The files of an example need no common name (the rule `told-example`). When the task shows in backticks how the program is started with more than one thing going in, or with a file or folder of the person to the letter, or when no two files belong together by their names (P127), the commands that the task can mean are put together from what it shows and from the files and folders of the person that it names: `prog ROUTES REQUESTS` with routes.txt and requests.txt. The model says which of these commands prints what is in which file, or none. It is asked two or three times, with the lines in another order each time, and what it says twice counts; then the check of the program is that comparison. At most 12 are offered; when there would be more, none is. The same is asked for a pair of P127 when the two answers about it do not agree.

**P190** At the end of a run in which every step is done, the finished program is used as a person would use it (the rule `final-look`), when a check compares what it prints with an example (P127, P189) and at least 90 seconds are left. The program is not made again. It runs on the example five times more; when it is wrong once, its step is open again, and the work goes on as after any check that fails at the end: the model is asked for a repair although the check may pass now, and after three times the step is given up (P3). Then it runs, in a copy of the project, on variations of each text of the example that goes in: empty, only the first line, an empty line at the end, the last line twice, a last line that ends too early; of a text of more than 200 000 bytes only the first two. What was seen stands in the report under `WHAT WAS TESTED` and in the state (`looked`): a crash with its words, or a run that did not end in 10 seconds, with the variation, else that there was no crash. A command that stands in a loop of its check (`for c in sum max; do ...`) gets the first value of the loop; when it gets a value there in another way, the report says that it was not tried. Nobody said what comes out for a variation, so that does not change the verdict; a message of the program itself and an exit code are no crash. If that look is skipped for lack of time, a compared program is reported as `UNPROVEN` rather than `SUCCESS`.

**P191** A program that has the answer of the example typed into it does not pass (the rule `uses-input`). When a check passes that compares what a program prints with an example (P127, P189), and words of at least two letters or digits stand both in the answer and in the texts that go in, and not in the task (then they may be words that the task gives the program), the program runs once more in a copy of the project with those texts empty. When it still prints the same, the check counts as failed, and the model is told that the answer is typed in and must be worked out from the files. When no such word is there, "ok" and "404" may be the words of the program: then the last look (P190) decides nothing by itself, but when the program prints the same for every variation, the run ends as `UNPROVEN` with exit code 4 (state: `same_always`) and never as `SUCCESS`. Of a folder that goes in all texts are emptied, when there are at most 20 (P342).

**P192** (branch `blood`) A call that Blood writes in another form is written in that form (the rule `familiar-calls`), as P144 does it: no turn is counted, the journal has `as_told`, and the model is told. When the compiler says ``no method `.slice` on `str` `` (or `.substring`), `x.slice(a, b)` on that line becomes `x[a..b]`; when it says `expected 2 arguments, got 3`, `x.find(what, from)` becomes `x.find_from(what, from)` and `x.starts_with(what, from)` becomes `x[from..x.len()].starts_with(what)`. A number that counts from the end, a call that does not end on its line and a function of that name in the program itself are left to the model. Where the way is a choice it is shown with the refusal (P146): for `.is_none()`, `.unwrap()` and the like, for cutting off a beginning or an end, and for comparing or appending a character. For a wrong number of arguments the declarations of the methods in the line are shown.

**P193** One "neither" does not throw the example of the person away (the rule `neither-again`). When the model answers "neither" to the question which command prints what is in the answer of an example (P127), and the task shows in backticks how the program is started, the commands that the task can mean are asked about by their names, as in P189: what is said twice counts, up to three times. Only then is there no check from the example.

**P194** (branch `blood`) Programs are written in Python unless the person asks for something else (the rule `python-first`). Blood is asked for when the task, a step or its check names a `.blood` file, a command `blood run`, `blood test`, `blood check` or `blood build` (in backticks, or in a check), the "Blood language" or "in Blood", or when the project has a `.blood` file; only then P141 holds. The word blood alone does not count. When the task names no language and no file of a program or a page, and the project has no program, the questions for a plan say that a program is written in Python with only its standard library.

**P195** The parts of a program are made before the program (the rule `parts-first`). When a plan has one program that the task starts with a command in backticks, and other programs of the same language that are no tests, that program comes behind the others. The step of a part says so (`part_of` in the state); its check is that the file is there and that its language can read it. The step of the program has the check it would have without parts, and in it a part may be changed. Once the program is there and its check fails, a write may name every part and the program, no other versions of a file are drawn, and an attempt may look around for one turn more for each of these files; the names that were agreed on are then no longer looked for, and no test of its own is written for a part (the rule `mend-parts`). The prompts of all these steps have a list `THE PARTS OF THE PROGRAM` with each part, and whether it `is there`, is made `NOW` or `comes later`. A part whose program passed a check that looks at the result counts as proven (P160).

**P196** One reply may have a quarter of the context window, at most 8192 tokens (the rule `room-to-write`; without it at most 2048).

**P197** With a context window of at least 16384 tokens, the model is asked once, before the parts of a program are written, how they fit together (the rule `agreed-parts`): what the data looks like, and for each part the line that begins each function that others use, what it takes and what it gives. Every step of the program has this in its prompts, and the check of a Python part also looks whether the names are defined. An answer that leaves out a part is not used. The questions for the plan are asked with a short thought where the model may think (the rule `thought-plan`).

**P198** What the task says to the letter about its example is the check of the program, and nobody is asked (the rule `said-pair`): "FILE is what is printed for `COMMAND`", "FILE for `COMMAND`" in a paragraph about what is printed, "`COMMAND` prints what is in FILE", at most 8 of them; and one sentence that calls a folder an example and shows the command that writes such a folder, which is then compared whole. The command starts the program, itself or through a script of the person, and names nothing outside the project; it may end with ` < FILE`. These files are protected.

**P199** A planned Python part with the name of a module of Python gets another name, unless the task says the name (the rule `own-names`). The rest of a tool call in the form that a model was trained on, `</arg_value>` and what follows, is taken off the values of an action, but never off the content of a file (the rule `own-markup`).

**P200** When a plan has a program that the task starts with a command in backticks, a step for a database (`.db`, `.db3`, `.sqlite`, `.sqlite3`) whose name is not in the task is left out (the rule `unasked-data`).

**P201** When every check passes and one of them compares the program with an example, each point of a list in the task (at least 3, at most 12 are tried; what stands beside the lists: P726) is tried once in a run with a context window of at least 16384 tokens (the rule `tried-rules`). The model writes a case as commands with what they must print; the commands are run; when the output is another one, the model is asked twice which of the two outputs the task wants, without being told which is the program's. When both outputs have as many lines, the case ends with the first command that prints something else: what it asks for after that would be tried by nobody. A case stands when at least one answer is for it and none against it. At most 3 cases that stand are kept in the project as `rule-N.sh` and `rule-N.out`, which nobody may change, and a step repairs the program. When only that step is not done at the end, the verdict is UNPROVEN (exit code 4) and names the scripts: what a model suspects is no proof.

**P202** In the step that puts the parts of a program together, the prompt shows the files of the program before all others, the one that a traceback names first, and examples only in the room that is left; an attempt has two more turns for each of these files (the rule `parts-in-sight`).

**P203** When a check fails, the Python files of the project are read without running them, and the model is told what is certainly not there: a name that is not defined, a function or class that another file of the project does not have, a method that a class without a base does not have, and a call with too many, too few or unknown values; each with its line and with what is there, at most 5 (the rule `missing-names`).

**P730** When a check fails, the Python files of the project are read without running them, and the model is told of a name that is read in a later loop or comprehension of the same function and that only an earlier, finished loop sets: it still has the value of that loop's last round. It is told with the file, the line that reads it, the line of the loop and both of their texts, at most 5. Nothing is said when the name is set anywhere else too (also as a parameter or with `global`), when the earlier loop can end at a `break`, when the program reads the name between the two loops or in what the later loop goes through, and when the two loops are on ways of which only one is taken (the rule `stale-name`).

**P204** When a Python program of the project ends itself with `sys.exit` and an error code while it handles an error, a failing check tells the error (with Python 3.12 or later also the last error that the project caught before that, and says so), the lines of the project on the way to it and what the names held in the last two (the rule `hidden-error`). An object without a text of its own is shown with what it holds.

**P205** While the parts of a program are put together, the model may also write `debug.py` (or the ending of the program's language) to try things out, unless the person has a file of that name; it is moved to `set-aside/` when the work on the step ends, so a file added by the person during the run is not lost (the rule `scratch-file`).

**P206** One number says whether the model has looked enough: a turn in a row without a change that only looked counts 1, any other turn without a change (a program that it tried out) counts a half, and a file that was changed or written sets it to 0. At 3, and one more for each further file of a program in several files (three at most, P720), the tools that only look are not offered and such a command is refused, until a file has changed; a step that names files is then offered only the tools that write. So who only looks has three turns, and who tries things out has six.

**P207** The step that puts the parts of a program together is never put back to its beginning (the rule `parts-stay`); its best version comes back as after any attempt.

**P208** When a check ends with a comparison (`diff`), the lines at the beginning that are right already count as well for how far it got, after the commands, the tests and the line of a script that were reached (the rule `right-lines`).

**P209** When a step gets farther than ever before, its tries (`--effort`) are counted from there, up to three times as many in all (the rule `progress-earns`). Its first answer does not count, nor does getting back to where it was before it began again. Progress never extends the three-times allowance for a step without an answer (P7).

**P210** With a context window of at least 16384 tokens a command may have 4000 characters instead of 1000, and the reply 4640 instead of 1640 (the rule `room-to-run`; P137 for the rest).

**P211** When what a case of P201 must print has as many lines as its last command prints alone, and does not begin like the output of all its commands, it is taken for the output of the last command: what the earlier commands print is put in front of it before the outputs are compared and judged (the rule `whole-output`).

**P212** What a case of P201 must print is not taken from the model that saw the program. The task, the example and the commands alone are given to the model three times without thinking, and it says for each command what it prints. At the first command where two of the three expect something else than the program printed, that command is asked about twice more, with both outputs in sight. The case stands, up to that command, when both answers are the same lines and not those of the program (the rule `unseen-program`; without it, and when the commands print something else each time, P201 and P211 hold).

**P913** A character that cannot be seen or looks like another (a form feed, U+2028, a zero-width space, a carriage return in the middle of a line, a mark of its own after a letter, a space that is not the plain one) is not lost when a case is judged: in the questions on what a program must print it stands as `\u000c`, with the sentence that says so, and it is read back in the answer. What a program printed is cut into lines only where a line ends. With such an answer the check of the case has the last word on what was really printed, and an answer with such white space at the end of a line counts for nothing, for no check looks there. A right program is not repaired until it deletes such characters (the rule `unseen-signs`).

**P213** A file of the user that the check of a later step names, and neither the task nor this step or its check, is not shown with its content in the prompt of this step. One line names such files as not needed now (the rule `later-examples`). The names that stand in a script which a check runs (`bash names.sh`) count as named by that check: its inputs are shown before other files, and those of later steps wait.

**P214** What a check of the user compares with (`diff`, `cmp`), also in a loop (`for c in a b; do ... | diff - expected/$c.txt`), is protected from the first turn on like a test of the user, and so is the script that the check runs when it starts a program of the task, also when the check is nothing but that script (then not when the person speaks of it). A run whose program prints something else does not end with 0 because the model changed one of them. A file that the task orders to be written is not protected, nor a script that is itself the work (the rule `own-answers`).

**P215** In a step that names a new program and one that is there ("Write rules.py and use it in library.py"), the one that is there may be written too as long as nothing calls what is in the new one, and after it was changed. Until then no other versions of the new file are drawn (the rule `used-there`).

**P216** A step whose check passes is not done while a finished step is broken, also when the last turn changed nothing (the rule `still-broken`; the limit of 8.7 for checks that contradict each other stays).

**P217** When the check runs more programs after the one that ended itself, the model is told that this end may be right, and no line is named as the wrong one because of it (the rule `exit-meant`).

**P218** A check in the form `COMMAND | diff - FILE`, as a person writes it, is a comparison with an example like the longer form that the harness writes: the program is tried again and with other input (P190) for it too, and the rules of the task are tried with the last example (the rule `plain-diff`). So it is when the command says where its messages for standard error go (`2>&1`, `2>/dev/null`), and with `/dev/stdin` for `-`.

**P219** When the program turns out to be right at that command of P212, the commands after it are looked at in the same way, up to three commands of one case (the rule `all-commands`).

**P220** A first line that only repeats the command of the case after `> `, `$ ` or `+ ` is printed by the case: it is not compared, neither with what is expected nor with what the program prints (the rule `case-echo`).

**P221** A case in which the program ends with an error and prints nothing at all, where something else is expected, is dropped: it is taken for a call that the case wrote wrongly (the rule `silent-refusal`).

**P222** Where the case of P201 itself expects something else of a command than the program printed, the first such command is asked about as in P212, twice, without the program, and that decides the case; the three answers without thinking are asked only when there is no such command (the rule `hinted`).

**P223** When the program ends with an error and prints nothing for a command of a case of P201, the model is told so once, with the command, and writes the case again before anything is judged (the rule `silent-refusal`).

**P224** Every rule of the task gets its case of P201 before any time is spent on a case of which the program printed what the case expects. Those are asked about as in P212 afterwards, while there is time (the rule `suspects-first`).

**P225** After each example in `plan` the model is asked which cases the person spoke of and no example of the step shows (the rule `plan-gaps`). At most three are shown, each with the words of the person; one whose words the person never said is left out. The person types its number to give an example for it, or goes on without. When the examples have an input, the model has written one for the case, and the person is asked only what must come out for it; `none` lets them give another input. What must come out is said or confirmed by the person, never taken from the model alone.

**P979** What goes into an example of `plan` is never the command that starts the program (the rule `no-session`). When the input that the model proposes has a line that starts the program of the step (`$ ./convert.sh docs`, `python3 list.py add Dune`), the example is not shown to the person, and the model is asked again and told why. Such an input of a case that no example shows (P225) is left out, and the person gives their own. What the person types is not judged.

**P226** When everything passes, the checks of the finished steps are run once more, and Python (3.12 or later) notes the lines that it runs. Each place where the program prints words of its own, directly or through a function of the project that hands them on, and that no check has run, is named in the report with file, line and text: `NOT TESTED, no check makes the program say this`, and the first line says how many there are. Tests and files that no check runs at all are left out. The verdict stays what it is. Where the lines cannot be noted, nothing is said (the rule `unrun-lines`).

**P227** For at most four of the places of P226 the model is asked for commands that make the program run that line, given as lists of words, and for the words of the task that say what must come out then. Without such words, copied exactly, or when Python does not see the line run, there is no case. Else the model is asked twice, without the program, what the last command must print. Only when both answers are the same and not what was printed is the case kept as `rule-N.sh` and `rule-N.out`, and repaired as in P201; when the repair does not come, the work is unproven (the rule `unrun-cases`).

**P1122** A program of several files mostly hands its messages back and prints them in one place. A `return` or `raise` of a file of the project whose words the task quotes counts as a place of P226, and comes before the others: of the parts of the message that are written in the program, not the values that are put in, every one with letters stands in the task or in what the person has said since, and one has more than a word. It is named in the report and may get a case (P227) like a `print` (the rule `returned-messages`).

**P228** A task whose lists have fewer than three points has its sentences tried as rules in P201, those of at least five words that do not only say which file is an example (the rule `prose-rules`).

**P229** The model gives the cases of P201 and P227 as files with their content and commands as lists of words. Files are only written into the copy in which a case runs (without a folder for it nothing runs, and a link that leads out of it is a copy there of what it leads to, up to 1000 files and 50 MB), and a folder of which the case brings files holds only those, a program that is there already is left as it is, and a case with a file outside of the copy is not tried. A case of which nothing at all must be printed does not stand. A command that begins with no program gets the start of the program from the example put in front of it (the rule `plain-cases`).

**P230** The repair of cases that the model thought up (P201, P227) gets two attempts, and one more for each further case; it ends sooner when three times the cases passed and a check of another step did not. A repair with which such a check fails is never kept. Then the program that passes the checks of the other steps stays, `--rework` does not take the repair up again, and the run ends as `UNPROVEN` with the scripts of the cases. It ends so as well when the time or the attempts are over during the repair and every other check passes (the rule `doubt-ends`). Then the advice of the report is about these cases, whatever else was left open. The cases that do pass when the repair ends become a finished step of their own, so the report names only those that do not.

**P231** Before the end, each finished step whose program is compared with an example is checked once more with a standard input that is open and silent. When it is only right after that input has ended, there is one step more, which repairs it: in a terminal the program would stand still. This is left out when the task speaks of the standard input, the keyboard or typing, and when a program of the project asks whether its input is a terminal (the rule `hands-free`).

**P232** A step that repairs cases of the model, or a program that waits for typing, asks for the whole program with the mistake taken out, not for the new code only (the rule `mend-not-add`).

**P233** When a repair has changed what the program prints for a case of the model, and the case still fails, the model is asked which of the two outputs the TASK says, twice and with the two the other way round; when only the order of the lines is not the same, the question says so. When both times it is that of the program, this is from then on what the case must print (the rule `case-again`).

**P234** When the program prints for a case of the model just what the model says it must print, or when a file that the case names is not there, the model is told so and writes one other case for the same rule (the rule `second-case`). The case that shows nothing is still judged by who has not seen the program, after one case of every rule and while there is time; when that finds a mistake, it is repaired like any other.

**P260** What the person made or changed between two runs of a task is not lost when the model writes over it: a run that is not the first copies the files that are new or changed since `original/` to `set-aside/before-TIME/` (one folder for each start, up to 200 MB of it and 1 GB in all, small files first, each content once). And what stands in a protected file when it is put back is kept in `set-aside/changed-TIME/`.

**P250** When the check of a step is a code block and every line of it is a command of its own, all of them must pass, not only the last one; lines that begin with `#` do not count. A block with a command over several lines (a loop, a condition, a text, a line that ends in `\` or `|`) or with `$?` stays one script, and its own exit code counts; so does one with `set -e` and a line of several commands. A plain `mkdir` or `rm` before the last line may fail: the folder is there when the check runs again.

**P251** The items of a list right below a line `check:` are checks of that step, each without the mark of its item, and all of them must pass.

**P252** The full path of a `.md`, `.markdown` or `.txt` file that is not there is a mistake (3), not a goal, also when there are spaces in it; so is such a name in a folder that is there. A task in the line whose file is gone is left as in P60, and the model is not asked.

**P253** What stands in the place of a protected file when it is put back during a run is kept in `set-aside/` (the same content once), and the report and the journal name the files that were changed and put back, each with its copy: it may have been the person, who added a step to TASK.md. What the person changed between two runs: P260. The cases that untildone wrote itself are not named. What an earlier run put back, and that run ended, is not said again of a later one.

**P300** A step with a check that makes no new file may also write the programs in the language of the files it names that finished steps of this run made or changed ("Try the whole program site.py, and repair what is not right"), besides the files that it names (the rule `mend-earlier`). They come behind the files of the step, tests and files that the person had before are not among them, and what a finished step needs is watched as ever (P216).

**P301** Every program that a step names and that is not there may be written in it, also when the step plainly orders only the first ("Write posts.py, which reads the posts, blocks.py, which turns text into HTML, and site.py"), unless another step makes it or the step deletes or moves something.

**P270** Lines that stand below each other and are the same, such as the cells of a board or the rows of a grid of zeros, are taken for a loop (P23) only after 20 copies, or when they fill the last 1600 characters (the rule `same-rows`; without it after 5 copies and 240 characters).

**P320** When all that is open are cases that the model thought up (P230), the words of `rework` are no part of their repair, whose check knows nothing of them: they become a step of their own, as when nothing failed (P161). `rework` without words, or with `--step`, has the cases repaired.

**P330** A rule of the task counts as tried in the report only when a case for it was run (P201). When the model wrote no case for a rule, or one that could not be run, the report says `NOT TRIED: no case could be run for N of the M rules in the task`, with the words of these rules. The verdict is then `UNPROVEN` (P718).

**P291** A worker that is killed while the rules of the task are tried (P201, P227) does not end the look at them: the files of cases that no check uses yet are taken away, and all rules are tried again, once. When that is interrupted too, the report says that the rules were not tried. The count begins again with each run that a person starts: who stopped the look twice gets it in the next run.

**P1082** What a round of the look at the rules (P291) has found is written down after each rule and each case (`rules.json`, gone when the round is over). A worker that is killed there does not cost it: the next one goes on behind the last rule that had its turn, and the cases that stood stay, as long as the programs and the rules are the same. "Once" in P291 counts only the interruptions between which no rule had its turn (the rule `rules-go-on`).

**P292** A check that the person gives with `--step N --check` takes the place of the cases: when it does not pass, the run has failed, and is not unproven.

**P293** An example that a script of the person shows (`example.out` is what is printed for `bash example.sh`) is tried with other input as well (P190, P191): what goes in are the texts that the script names and that were there when the task began. A text that the script itself writes anew or takes away counts for nothing, and words that stand in the script are not words from those texts (the rule `script-input`).

**P500** `queue` does not show a task as running when no runner works on the line and no run works in its folder (the runner was killed, the machine went off). It shows it as waiting and says that `queue run` goes on with it. The file is not changed.

**P501** `queue remove` of the task that the runner works on says that this run goes on to its end, and how to end it now.

**P502** At a terminal, when a finished task has a check that does not pass or is not proven, the line names the command that shows what it still needs: `untildone status FOLDER`.

**P420** At a terminal, a text that is pasted into an answer of `plan` is one piece of that answer, with its empty lines and lines of any length, also when it is pasted before the question is there; only Enter answers. Where one line is asked for, the pasted lines are joined with spaces. Backspace and the arrows left and right move by whole letters, however many bytes or columns these have. When `plan` ends, also by Ctrl-C, `kill` or a mistake in it, the terminal is as it was before. Without a terminal, with `--answers` or with `TERM=dumb`, answers are read line by line.

**P510** What `run` says after Ctrl-C goes on with the work when it is typed: "run the same command again", and after `run --fresh` or `rework`, where the same command would begin anew or say the words once more, `untildone run` with the options that are needed.

**P511** The moving line at a terminal says only what is so: "waiting for the model's answer" while the model reads, thinks or writes (or nothing comes); the step by its number also while its check runs before the work; and "last checks" when every step has ended.

**P512** The moving line is cut by the columns that it takes, also with letters that take two, so that it never wraps.

**P514** Of a check that printed nothing, the line of the report names the command that failed.

**P513** A command to go on that has no time limit, after a run that had one, says so.

**P515** At a terminal the first run of a task in a folder that has files says that they are copied to `.untildone/original/files`.

**P490** In `plan`, an answer of one short word or number to "Did I understand correctly?" that is neither yes nor no (`yess`, `Yes!`, `1`) is not taken as what is wrong: it is said so, and the question stays. The model is not asked again, and nothing of it is in PLAN.md or TASK.md.

**P491** In `plan`, "Another example for this step?" is answered by y or yes, by n, no or an empty line. After anything else the question comes again. A `no` to "Is this how the program is started?" is answered with how to type the command.

**P492** The question for what must come out says what the comparison does: empty lines do not count, spaces do, also one that the program prints at the end of a line (P138).

**P493** In `plan`, an answer that says only that the person does not know (`I do not know`, `no idea`, `not sure` and a few more) is not kept: not as what goes in or comes out of an example, not as words of a file, not as a correction. It is answered with what is asked and how to go on. An example that really holds such words is given as a file.

**P494** In `plan`, a new sentence for a step of the checklist that names no file is refused at once, with the form to write it. The step, and its examples, stay as they were.

**P495** In `plan`, the words that are offered for the checklist fit the list: no `move` and no number above 1 for one step. A number alone is `edit` of that step.

**P496** In `plan`, when an example has no input, the question for what must come out says that nothing goes in, and how to begin the example again.

**P497** In `plan`, the command that is shown to start the program is taken with yes or with Enter alone, and the question says so.

**P498** When a talk of `plan` ends, it says that nothing is built yet, which command starts the work, and that the queue is the list of projects that wait.

**P400** When the step names a file that a finished step made, or is to repair one, the brief does not say of the finished steps "leave it as it is", but that they have to stay right and that the file may be changed as far as the step says (the rule `not-as-it-is`).

**P450** A report says why. After `FAILED` for a run that ended before its work, the reason names the limit: the time (`--hours`) or the tries (`--attempts`), and says so when the model server was not working at the end; what the server did is told as what was so when it ended, not as something that is waited for. In `WHAT WENT WRONG` a step that was given up has the reason for which the work on it ended. Below `UNPROVEN` the line with the counts begins `done, not proven`.

**P430** What a person changed between two runs of a task is not undone with the work of the model. When a run ends, `ended.json` says what the files hold; when everything was killed at once, what counts is what changed after the last sign of life (P79). If the person changed a file that an unfinished step makes, changes or names, or one that was there before the step and that its check looks at, the step goes on from the files as they are: neither its best version, which goes to `set-aside/`, nor the files from before it are put back. Anything else that is new, changed or gone, such as a note or what the program wrote when it was tried by hand, is taken into both copies as it is, and the step keeps its best version. The journal says which files, and which steps began from them (`changed_between`).

**P340** A step that made a program is `UNPROVEN` (P160) when its check says nothing of what the program does: a check that the model proposed and that only looks whether the program is there, can be read, has a word in it or can be imported, or starts it with nobody looking at what it prints; and a check of the person, or of `draft`, that only looks whether it is there or can be read, or for words in its text (P1171). A part is proven by a later step that tests something and names it, and for a check of the person by any later step that tests something and runs or loads the program (P1172); a later step whose check only looks whether a file is there, or looks at nothing (`test -s README.md`, `true`), tests nothing, so a task of `plan` without an example for its program is `UNPROVEN` also when a step for its README follows. The report shows such a check beside `NOT TESTED`. The check of the person is never replaced: they are told how to give another one. `test -x` proves a step that is to make a file executable. For a text the verdict stays, and the report says that only its being there was looked at (the rule `only-seen`).

**P1171** A check of the person that only looks for words in the text of a program, and runs nothing, proves as little as the look whether the program is there (the rule `words-in-source`): `grep [-flags] WORDS FILE` where FILE is a program, alone or joined to looks whether files are there (`test -s`), leaves the step `UNPROVEN` as in P340, with exit code 4, unless a later step proves it as told there. `untildone plan` writes such a check, `grep -qF -- WORDS FILE`, for a step whose program is there already when the person has nothing to compare, and PLAN.md says that only the words are checked; in a TASK.md nobody can tell it from one that a person typed, so both count alike, and only in these shapes. A check that also runs, imports or compiles the program, one with a pipe or a `!`, and one that looks for the words in a text or in what a program wrote, is the proof of the person as before; so is such a look that came with `--check` of `run` or of `rework` (in the record of the step: `typed`, `own_check`), because then it is known that somebody typed it and that no plan wrote it. The report says beside `NOT TESTED` that the check only looks for words in the text of the program and does not run it; `rework` without words says the same, and how another check is given. The check of the person is not replaced.

**P1172** The verdict does not depend on the order of the steps (the rule `loaded-later`; in the record of the step: `unused`): a program that the person only looks for (`test -s words.py`, P340, or the look for words of P1171) is proven by a later step only when the check of that step tests something and runs or loads the program: it names the program, or starts a program, a script or a test that uses it, as in P922 and P1170. A helper that the tested program never loads is a program of its own that nothing tested: the run is `UNPROVEN` with exit code 4, as it is when the same two steps stand the other way round, and the report says beside `NOT TESTED` that no later check that tests something runs or loads this program. Where it cannot be said what a program uses (it loads files by names that it works out), in Blood and in a language that is compiled, the later check counts as before. Without the rule any later step that tests something proves it.

**P856** P340 holds for programs in every language: also in C, C++, Rust, Java, Kotlin, TypeScript and the others that the harness cannot start itself. A check that only compiles (`gcc`, `rustc`, `go build`, `go vet`, `cargo build`, `tsc`, `javac` and the like) only looks whether the program can be read. `go run`, `cargo run` and the like with nobody looking at what is printed prove nothing when the model proposed them. A check that runs tests, or compiles a file of tests, is judged as before (the rule `other-languages`).

**P1007** A check that starts tests with `go test`, `cargo test`, `node --test`, `npm test` or `python3 -m unittest` (before Python 3.12), and passes because there is not one test, proves nothing: the step is `UNPROVEN` as in P340, also when the check is the person's, and the report says `its check runs the tests, and there are none` (the rule `no-tests-ran`; state: `no_tests` of the step). That is so only when what was printed says it, when no test of any package ran, and when nothing else in the check tries the program.

**P341** The files of the person that go into a comparison with an example are protected like the answer (P214), whoever wrote the check, but for a file that the task orders to be written or changed (the rule `own-answers`).

**P342** P190 and P191 hold for a check of the person in each of these forms, and for `cmp` in place of `diff`: `PROGRAM | diff - FILE`, `PROGRAM | diff FILE -`, `diff <(PROGRAM) FILE`, `diff FILE <(PROGRAM)`, `PROGRAM > OTHER && diff OTHER FILE`, `[ "$(PROGRAM)" = "$(cat FILE)" ]`, each also with `cat INPUT |` before it. They hold too when what goes in is a folder with at most 20 texts, and when what comes out is a folder.

**P348** When what goes in is a folder, the last look also puts one more file into it, a copy under another name. A program that lists the names of files is not said to print the same whatever goes in.

**P343** A program that prints nothing, or something else, only for an empty input, and the answer of the example also when nothing but the first of several lines goes in, prints the same whatever goes in: `UNPROVEN`, as in P191.

**P344** `--check` with a file whose last step has another check is a mistake (3), in `run` and in `queue add`. It is not left out in silence.

**P345** When every step of a plan is a file that the person gave (P129), the task itself becomes the step (`goal_instead`). A run in which nothing was made is no `SUCCESS`.

**P346** The tests of the project are protected as in P45 also when the check starts them with `make test`, `make check`, `just test`, jest, vitest, mocha, bats, rspec, phpunit, tox, nox, or the `test` of deno, dotnet, mvn, gradle or blood; and so is a script like `run_tests.sh` that the check names.

**P802** A test of a check of the user is protected as in P45 also when the check does not name it by its whole name from the top of the project: after `cd FOLDER`, as a module (`python3 -m test_app`, `import test_app`), quoted because of a space, with `$PWD/` or the full path of the project before it, or by a pattern for tests (`test_*.py`, `tests/*.sh`), or by a link that leads to a file of the project: that file is protected. A pattern for all files (`*.py`) names none (the rule `named-tests`).

**P347** When a Python check imports a program that then ends everything with exit code 0 (`sys.exit(0)` outside of a function), and something would still have come after the import, the check has failed, and its output says why. A test that catches the exit gets it as it was, and a file that does nothing but import the program is no test.

**P460** A step that was made of the words of an earlier `rework`, and is not done, has a test of those words only, or none. New words that `rework` is given for it (without `--check`) also become a step of their own at the end, with its own test, so that a run cannot end as `SUCCESS` with them left undone. When an open step is already made of the new words, it is taken up, and no second one is made (P636).

**P461** When what passed the check of a step broke a finished one, and was taken back, the report says so under `WHAT WENT WRONG`. Such a step is not reported as one that the model made nothing for, and its check not as one that never passed.

**P462** What was given for the last run in a folder of `--url`, `--model`, `--ctx` and `--think` counts again for `run` and `rework` there, also for another task and with `--fresh`. The command line comes first, then the environment and the settings files, then the last run, then the default. Model, window and thinking belong to their server: with another address they are not taken over. One line says what was taken from the last run. An address that is not on this machine, a `--server-cmd` and a `--shell-prefix` are not taken, because the folder may come from somebody else and the key goes there (as with `untildone.conf`): they are named, and without the address the run does not begin (3). The API key is never kept, and `--hours` is the limit of one run.

**P463** When `TASK.md` was changed after the task began, and says another goal, step or check, the report says that it is not about the new file, and how to work on that one. `rework`, and `run` without a task, keep the task as it began.

**P370** A step that makes a new program may from its second attempt on also write the programs of P300, as soon as its own files are there and something uses them: the mistake can be in what they build on. The first turn of an attempt stays with its own files (the rule `mend-later`).

**P371** When the person changes the steps of TASK.md between two runs and leaves the goal as it is, a step that was done and stands there word for word with the same check stays done, also when it has another number. A step that was done by a tick alone (P90) begins anew when the tick is gone. It is not worked on again; its check runs with all others at the end, and what is known of its files is kept, so that P300 holds. Every other step begins anew. The program says so, and so does `--dry-run`. With another goal or `--fresh` everything begins anew.

**P907** What a person asked for with `rework` is not forgotten when they then change the steps of TASK.md (P371) (the rule `words-stay`). A step that came from their words stays behind the steps of the file, also when nobody has worked on it yet or it did not pass; it begins anew, and the program names it, and so does `--dry-run`. Words about a step of the file that is not done stay with that step, and a check given with `--check` stays in the place of the one in the file as long as that one is the same. Not so with another goal, with `--fresh`, or when no step of before stands in the file word for word; and words that stand there now as a step are not done twice.

**P410** What a program keeps does not fail the next look at its example (the rule `data-afresh`). When a check starts a script (`bash try.sh`) of an example, or is one of the person and starts one, and fails without a crash, it is run once more in a copy of the project with the data of the beginning: without the files that only running programs has made since the task began, and with those of the person as they were then. When it does not pass and folders are left that only programs have made, it is run a second time without these folders too. When it passes there, the check has passed. A file of the person that the model wrote itself, or changed with a command that starts no program of the project, is not such data and stays as it is. The files of the project stay as they are. A program that crashes over the data that it has kept itself stays wrong. When the example is right without what it has left, the cases of P201 and P227 begin without that too: their scripts take it out of the copy in which they run.

**P411** An example can show a refusal (the rule `shown-refusal`). When a line of the answer is, letter by letter, a message in backticks that the task ties to the standard error, both outputs of the command are compared with it; words in capitals in the message stand for anything. When the last line of the answer is a message that the task ties to an exit code other than 0, that exit code is right too, and no other one but 0; where the task joins the two by nothing but "and" (`not JSON` to standard error and ends with 1), 0 is wrong as well, and the output of the check says so; when it is one for the standard error and the task names no code, any code below 100. The tests of `plan` are made in the same way. Any other example needs the normal output and the exit code 0, as before.

**P412** A check of the person that names both files of an example and compares them in any usual form (`diff`, `cmp`, `comm`, `= "$(cat FILE)"`) counts as the comparison of P171.

**P413** Where lines of an example's answer end with spaces, a program that prints them too is as right as one that leaves them out (P127): when the comparison fails, the answer is compared once more as it stands in the file.

**P414** When the example of the person is a script that starts several programs of the plan, it is the check of each of them, not only of the first.

**P380** When the disk is full, the run says so and goes on by itself when there is room again: no step is given up because of it. If that takes too long the run ends (3, or 2 at the time limit), and names the full disk as the reason. A command that waits for room (P73) waits no longer than the run lasts.

**P600** What the verdict is for. For a task with an example or a test of the person, and for every kind of program in `tests/spec/test_verdicts.py` (a file, two files, standard input, a folder, a name with a space, lines of Windows, other letters, JSON, a shell script, data that is kept, a refusal, a test of the person): a program that is right ends as `SUCCESS`, and one that is wrong there, breaks off, or has the answer typed in never does. `rework` of a wrong one, with a model that now writes the right one, ends as `SUCCESS`.

**P660** Every example that the person confirmed in `plan` is in the check of its step, and `run` works with that check: a program that is wrong for one of them does not end as `SUCCESS`. What was typed is in the files of the example as it was typed, also spaces, tabs, other letters and signs of a shell.

**P661** Leaving a talk of `plan` after any answer, going back to an earlier stage and saying yes again, an empty line where something is needed, and answers that end too soon lose nothing that was said or confirmed: the same PLAN.md, TASK.md and files come out.

**P662** What nobody confirmed is no test: a refused example, and whatever a model says that cannot be used, are in no check. A step without a test is named in PLAN.md as not checked.

**P663** Whatever the person writes, long or looking like a TASK.md, TASK.md has the steps and checks of the talk and no others.

**P664** A byte order mark in the answers of `--answers` is no part of an answer.

**P670** A command that the report or a hint after it names can be typed as it stands, in the project folder or, with the `--dir` it names, from outside, once the words in capitals (`N`, `COMMAND`) and the quoted example are filled in. A command that would need the task again is not written out: it says to give the same command with `--fresh`.

**P671** The first line of the report, the exit code, `report.txt`, `status`, `status --json` and the last line of `log` tell the same ending, and the new and changed files that the report names are exactly those.

**P672** The line of the queue says of a finished task what its report says: a step whose check tests nothing is called not tested, not one without a check. `queue`, `queue --json` and the end of `queue run` say it as the report in the folder is now, also after `rework` or `run` by hand, when its record is that of the task; the file of the line is not changed.

**P673** The report has no internal names and no wrong plurals: a reply that took too long is said so in words.

**P635** What `rework` is given in words is not taken as done because the check of an open step passes by itself, for example after the person repaired the file by hand. When no attempt has been made since the words were said, they become a step of their own at the end, as when nothing had failed (P161), with its own test. So do words about a step whose check the person gave with an earlier `rework`; words that came together with the check are proven by it. Words that were said about several open steps and with which one of them was worked on become no step of their own because another one passes by itself.

**P1128** Of the words of `rework` that became a step of their own, a file name that names nothing in the folder is a file that the step has to make only when the words say to make it (the rule `said-names`). An address in a link or the input of a command is no such file: it is not asked for, not written into the folder, and not what the report looks at.

**P636** The same words of `rework --step N` typed again, while the step that was made of them is not done (the server could not be reached, say), take up that step. They do not make a second one.

**P637** When the model server was not working at the end of a run, `WHAT YOU CAN DO` says that the commands need a server that answers, and that `--url ADDRESS` names another one.

**P695** What is said before or after the code block of a file is not part of it: also when the server does not go on in the block that was opened but sends sentences (the last with a colon) and a block of its own, and when a short file is closed and followed by such a sentence and an example.

**P696** When the reply that is asked for the file is the call of the tool once more, for this file and with the content in it, that content is the file.

**P697** An action inside a thought that begins a line of its own and never ends is not done, also when words stand before the thought.

**P698** `null` for a path or a command is a missing argument: the model is told which one, and no file `null` is written. `null` for the content of a file is no content: it is asked for.

**P699** A server that does not hold the model to the format still gets the action done: with words around it, in a code block, as `<tool_call>` with `name` and `arguments`, with the line ends of Windows, or as a `bash` block alone.

**P922** A part of a program (P195) is proven by its program only when the program uses it, or something that it uses does (the rule `part-is-used`). Else it is a program of its own that nothing tested: the run does not end as `SUCCESS` for it, and `--rework` has a test written for it. Where a program loads files by names that it works out (`importlib`, `import *`), and in Blood, every part counts as used.

**P923** A file that the task says to delete or to move is not written by a step of a plan (the rule `ordered-away`). What the task plainly says to delete gets a step `Delete <file>.` behind the others, also when the model left it out of its plan; that step is done when the file is gone, which proves it. Not when the task also says to write the file, or the next sentence to make it again.

**P924** A file of a plan that the task orders, or starts, by a name with its folder or with other capitals has the name that the task has for it (the rule `name-as-told`): for `src/calc.py` in the task and `calc.py` in the plan there is one step and one file. Not when one of the two files is there already, when the task has the planned name too, or when it has two files of that name.

**P630** The `__init__.py` of a package may be empty: where the check of a planned part is that its language can read it (P195), this file only has to be there and readable by Python.

**P705** Commands do not get the keys that are set in the terminal of the person: what they print goes into prompts and transcripts, and the model may write any command. A variable whose name ends in `KEY`, `TOKEN`, `SECRET`, `PASSWORD`, `PASSWD`, `PASSPHRASE`, `PASS`, `_PWD`, `CREDENTIAL(S)` or `PAT`, also with `_ID`, `_VALUE`, `_BASE` or a number behind it, is left out of their environment, unless the task, a step or a check of the person names it. `GIT_CONFIG_KEY_0` and the like stay: they hold the name of a setting, and git does nothing without them.

**P706** When the rules of the task are not tried (P201) because the context window is smaller than 16384, the programs are too long for it, or less than two minutes are left, the report says so and why, under `WHAT WAS TESTED` (the rule `says-untried`).

**P707** When the task speaks of an empty file, and the last look (P190) sees the program break off on an empty one, the run ends as `UNPROVEN` with exit code 4 (the rule `empty-said`; state: `empty_breaks`). A task that says nothing about it has no such case, and its verdict stays.

**P708** That the task calls two files an example is understood in other languages too, among them Japanese, Chinese, Korean, French, German and Spanish: an example that no check compares is `UNPROVEN` there as it is in English.

**P1160** Commands write in the project folder and nowhere else (the rule `confined`), where the system offers a way: under `/usr/bin/sandbox-exec` on macOS, and under Landlock on Linux from its version 3 on (Linux 6.2). That holds for the commands of the model and for the checks, also in a copy of the project that something is tried in. It holds as well for a check that is tried before there is a run (`untildone check`, `untildone plan`, a drafted task): what such a check writes in the project is undone, and outside of it nothing could undo it. There is no report then, and nothing is said where it cannot be done. They may write in the project folder; in the folders for temporary files (`$TMPDIR`, `/tmp`, `/var/tmp`, and `/var/folders`, where the programs of macOS keep theirs); in `/dev` (`/dev/null`, `/dev/tty`); and in the folder for the caches of the person (`~/Library/Caches`, or `$XDG_CACHE_HOME`, else `~/.cache`), which pip and compilers fill and anybody may empty. A cache that the person has put elsewhere is one of them: the folder that a variable of the environment with `CACHE` in its name gives (`GOCACHE`, `PIP_CACHE_DIR`, `npm_config_cache`), when it is there and is not `/`. Reading is free everywhere: a program needs its interpreter and its libraries. On macOS the rights, the times and the name of a file outside cannot be changed either; Landlock knows no way to keep `chmod`, or `touch` of a file that is there, from that. When a run begins it is tried once: a command that may write in one folder has to write there, and has to be refused in the folder beside it. The journal says how commands are confined, and where they may write (`confined`). What ends a command is as ever (P42, P43). On macOS no program that gets rights from its file (setuid) starts there, `sudo`, `at` and `crontab` among them, but for `/bin/ps` and `/usr/bin/top`, which only read.

**P1161** On Linux only the command is confined, never untildone itself: a command begins as `untildone _confine PLACE... -- COMMAND...`, a hidden command that gives up the right to write outside of the places, for itself and for all that it starts, and then becomes the command, in the same process. A command that cannot be confined so does not begin: it ends with 126 and a line that says so. A program that gets rights from its file (`sudo`) does not get them in there: the kernel wants that of whoever gives up a right.

**P1162** When commands cannot be confined they run as ever, and the report says so in one line: `Commands were NOT kept inside the project folder, so they could write wherever you can: ` and why. The system is neither macOS nor Linux; the kernel has no Landlock, has it switched off, or has an older one; the trial of P1160 failed (as it does when untildone itself runs in a sandbox); or the run has a `--shell-prefix`: that is the box of the person, and untildone does not put it into another. `status --json` has the reason as `unconfined`, which is not there when commands were confined, and the journal has it as `why` of `confined`. With the rule `confined` switched off nothing is confined and nothing is said of it.

**P1163** A command that was refused a write outside of the project folder is told why (the rule `outside-said`): `Operation not permitted` alone does not say that a rule of the harness is the reason, and that the same file inside the project would do. Under what the command printed there is `[refused: commands can write only inside the project folder and in /tmp, and NAME is outside. Use a file inside the project folder]`, when a line of it has the words of this system for such a refusal (`Operation not permitted` on macOS, `Permission denied` on Linux) and a full path that is in none of the places of P1160. A name without its folders gets no line: nobody knows where the command was at that moment. Linux has the same words for its own rights, so a file outside of the project that could not be read gets the line too; what it says is true then as well.

**P615** What a program writes into a file is compared with a file of the person when the task says so to the letter: "FILE is what must be in OUT", "FILE is what is written to OUT", "`COMMAND` writes what is in FILE into OUT", where one command of the task starts the program and names OUT (the rule `said-pair`). The check takes OUT away before the program runs, so that neither an old file nor one that was written by hand counts, and compares OUT as P198 compares what is printed. The rules of P190 and P191 hold for it.

**P616** A file that is there before the run under the name of such an OUT is never taken away: then no such check is made.

**P617** When one command writes more than one such file, each is compared.

**P618** What a program writes into a folder is right only when the folder holds what the folder of the person holds (P198), and a program that changes a file in place is not called done when it changes nothing.

**P619** The report says of such a check which file the command writes into and with which file of the person it is compared, and `untildone rework` uses the same check again, also though OUT is there by then.

**P650** A `FAILED` verdict says that the model server was not working whenever it was not when the run ended, also when every step had been given up by then.

**P651** A server that refuses a prompt as too long although the window is taken as small as it gets (1024) is named as not working, with what it said.

**P652** When a reply comes after the server had failed, the window is asked for again (unless `--ctx` gave it). A smaller one counts from then on, and the prompt is made smaller and asked again.

**P653** What a `--server-cmd` that ended has left running is ended before the command is started again.

**P675** An option `--check` or `--dir` with an empty value, or one of only spaces, is a mistake (2): mostly it is a variable without a value. A check of spaces would pass whatever was made, and an empty folder would be the current one.

**P676** Every option that the help of a command names under its options is one of that command, and every option that a help mentions exists.

**P700** Every command that `README.md`, `docs/AGENT-GUIDE.md`, `docs/BENCH.md` and the examples of the help show works as it is written there, with only the words that stand for something of the reader's own filled in.

**P701** `bench run` with a results file that has runs in it does only the runs that are missing and changes none that are there. With another set of rules switched off it refuses the file (3).

**P702** `docs/BENCH.md` lists every rule that has a switch, and no other name.

**P703** The hidden check of a bench case works on a copy: the folder of the run that is kept is as the run left it.

**P655** What the report says of the rules of the task (P201, P330) stays in it when the last look is taken again: after the repair of a case, and when the finished task is run again. Words given with `rework` take it away, because the program that they change is another one. A case that comes out right since then is said to be repaired.

**P710** Where the task calculates something (it has a formula, or speaks of an average, a median or a percentage) and is one program, a case of the model (P201) that the program does not pass stands only when other programs do not agree with the program (the rule `second-programs`): the model writes the program three times more from the task alone, and when two of them print what the program printed, the expected output was wrong, and the case is dropped.

**P711** Work that only the tests of the model itself prove is not proven (the rule `own-proof`, a decision of the project owner; state: `only_own_tests`): when all is done, and no finished step has a check of the person, a check that compares with a file of the person, or tests that were there before the work and are unchanged, the run ends as `UNPROVEN` with exit code 4. The report shows how the person accepts the last of these checks as their own. The checks of a TASK.md from `untildone draft` are the model's until the line that says so is taken out of it. The screen asks before the work whether these checks are right: with "I cannot tell", which is proposed, the line stays in the TASK.md; with "yes" it is taken out. Afterwards the person can say there that the result is right (`queue rework --accept`). For one step beside others that the person proves: P1170.

**P1170** Proof is a matter of each step (the rule `own-step`, a decision of the project owner; state: `only_own_steps`, the numbers of the steps; it is off when `own-proof` is off): when all is done, a finished step of the task that made or changed a program, and whose check is only the model's (not a check of the person, not one that compares with a file of the person, not tests that were there before the work and are unchanged, as in P711 and P1008), makes the run `UNPROVEN` with exit code 4, also when another step has a proof of the person. It does not when a later finished step that the person proves runs that program: its check names the program, or starts a program, a script or a test that uses it, by the names in those files as in P922. As in P340, a later check that only looks whether files are there proves nothing, and an earlier step says nothing of what came after it. A test that the model wrote is no such witness, unless the person's own check starts it. The programs of a step are those that it names or was to make and that are there, and each of them has to be run so; when it names none, they are those that it wrote, and one of them is enough. A test is no program that has to be proven. Where it cannot be said what a program uses, because it loads files by names that it works out, every program counts as used; for a program in Blood or in a language that is compiled, any later check that the person proves and that starts something counts, because the command names no file. A step that made no program is as before, and so is a step that came with the work: the words of a `rework` with the test written from them (P165), cases that the model thought up (P201) and a program that waited for somebody to type (P231). The first line of the report names the steps: `every check passes, but only the model's own test proves what step 2 made`. When nothing at all is the person's, the line is that of P711. The report shows how the person accepts the test of the last such step as their own (`rework --step N --check`), `rework` with words that only approve names the same command, `status` says the same as the report, and `queue rework --accept` takes all of them. Without the rule one proof of the person is enough for the whole work.

**P1008** The tests of the person that P711 speaks of are known in other languages too (the rule `other-tests`): files like `add.test.js`, `add_test.go`, `add_spec.rb` or `tests/add.rs` that were there before the work and are unchanged, when the check starts them by name or with `go test`, `cargo test`, `node --test`, `npm test`, jest, vitest, mocha, rspec or phpunit. With `npm test` the `package.json` must be unchanged too. A proposed check that runs all tests of the project, such as `go test ./...`, is about the program of the step when the person has tests in its language.

**P709** A case that the model thinks up for a rule (P201) and whose commands never start the program is no case (the rule `case-runs-it`): the model is told so once, and when its next one does not start it either, the rule counts as not tried. What such a case expects of a command that only prepares files (`printf`, `mkdir`) is no mistake of the program either. A command of a case that was meant for a shell and was taken apart in the wrong place, so that a sign such as `>` stands at the end of a quoted word, is not tried either (the rule `garbled-case`).

**P715** A case that the model thinks up for a rule (P201) and that stands against the program is doubted when the task seems to rule out what goes in, such as a line with a part too many (the rule `unasked-input`). It is never thrown away: its files stay, the program is not changed for it, and while it does not pass the run ends as `UNPROVEN`, names it and says why. `rework` takes it up when the person finds it right. The model is asked only when it may think, and its answer counts only when the sentence that it quotes is in the task and the value that it names is in the case.

**P716** On a Mac, `sed -i 's/a/b/' FILE` changes the file also when the model writes it as on Linux, without the empty word that the sed of a Mac wants after `-i` (the rule `linux-sed`). This holds for a command that the model gives, not inside a script that it writes: there the person would not have it.

**P835** What a model writes again comes back as it was (the rule `marks-back`): where a mark of P714 went to the model with a space (`< think>`) and the reply has it so, in an action, in the content of a file or in a line of a plan, it is read without the space (`<think>`). Without that a model that read a program with such a mark in it wrote the program with the space, and a run could end with `SUCCESS` over a program that was broken. A mark that stands with a space in a file or in the task stays as it is written. The marks still go to the model with the space.

**P717** A case that the model thinks up for a rule (P201) is complete (the rule `case-complete`): it starts the program itself or through a file that it brings along, and it does not merely write the name of the program into a text; and a file that it gives to the program is there. Otherwise the model is told once what is missing and writes the case again. A case is not thrown away for a file that is not there: when the second one names such a file too, it is tried as it is.
**P790** Who says what a command of a thought-up case must print (P201, P227) can write down all that the program printed for it, and some lines more (the rule `whole-answer`; without it at most 20 lines of 200 characters). Output that the question does not show whole, or with a line of more than 1000, is not judged: the case does not stand, and when nothing else was found with it, its rule counts as not tried.

**P791** What belongs to a shell in the commands of a thought-up case (P229) is not given to the program as its words (the rule `shell-words`): a whole command that starts the program, written as one word and without signs of a shell such as `;` or `>`, is run as it is written; `NAME=value` in front of the program sets that value; a sign such as `>` that is glued to the name of a file stands for itself; `2>&1` at the end is left out, as every case has it; and a word of `printf` or `echo` that stands between single quotes and has none inside is written without them. What stands after the program in any other form is a value.

**P731** A text of one line that goes into a program is its own first line, so for the last look (P190, P191) it is also changed in what it says and in its shape: other digits (or, without digits, other letters), only its last word, twice on its line, without its last character, only its first half, backwards (the rule `one-line`). A program that prints the same for all of these and only another answer for the empty file prints the same whatever is in the file: the run ends as `UNPROVEN` with exit code 4. Not so when the answer is at most three words that all stand in the task, such as `yes`, `ok` or `not valid`: a right program gives such a word for most lines. A crash on one of these made-up lines is not told.

**P725** A rule of the task whose turn in P201 did not come, or whose case was run and not judged (P224), because three cases stood before or the time for it was over, is named in the report, and the line of the verdict says how many there are (the rule `rest-of-rules`; state: `rules_left`). When the repair of what was found broken is done, or when the task is run again, the look goes on with these rules, also more than once. What is left at the end counts for the verdict (P718).

**P726** In a task with a list (P201), each sentence outside of its lists is a rule as well, as in a task without a list (P228): one of at least five words that does not only say which file is an example (the rule `beside-lists`). It has its case after the points of the lists, is counted in the report, and counts for the verdict like a point (P725, P718). What leads to a list (it ends with `:`), a heading, a table and what stands between ``` are none. Only the points were tried before: a program that kept every point and broke a sentence between two lists was a `SUCCESS` with "6 of the 6 rules in the task".
**P781** Before a program is said to print the same whatever is in a text of several lines (P191, P343), that text is changed in what it says: first each word that no program of the project names stands twice in one word, so that what a program looks for, such as `<title>`, stays; then the words that the answer has from it are other words, then all digits, then all digits and letters are others, then each line stands twice on its line, then its last character, then its second half is missing (the rule `other-lines`). When the program prints another answer for one of these, and not nothing (also: no file, when it writes one) and not a crash, it follows what goes in, and the run is not `UNPROVEN` for that.

**P718** A run whose checks all pass is `UNPROVEN` (4), not `SUCCESS`, when rules of the task were not tried to the end, or not at all because the context window or the time was too small, the programs too long, or the look was interrupted twice (the rule `to-the-end`; state: `unsure`, the reason). Before that the look goes on by itself, round after round, as long as each round leaves fewer rules than the one before; only `--hours` ends it sooner. The report says how to have them tried, and the next run does so, also after a look that was interrupted twice, and also when `rework` was given words about something else. A rule for which no case could be written or run (P330) was tried by nobody either: the run is `UNPROVEN` with `every check passes, but no case could be run for N rules of the task, see below`, and the report names these rules (the rule `untried-counts`; without it, and without `to-the-end`, they leave the verdict as it is). Another run does not try these again, so the report does not say to run it: the person looks at the result, or says with `rework` what should be different. The yes of a person who has looked (`queue rework ID --accept`, P1095) answers it: the report then says `You said that the result is right, so this does not count: no case could be run for ...`, and these rules do not stand against a `SUCCESS` any more. When the programs are too long for the window, the report names a larger `--ctx`.

**P1101** When of the two answers to what a command of a case must print (P201) one is what the program printed and the other is what the case expects, the program is not taken to be right for that: a third answer is asked for, which is shown both with their reasons, and it decides (the rule `third-judge`). When it is neither of the two, the case stays with its files, the program is not changed for it, the run ends as `UNPROVEN`, and the report says that the task is not clear there.

**P1119** When a rule of the task speaks of an exit code ("When B is 0, it ends with exit code 2"), the case for it (P201) shows it (the rule `ends-seen`): each command that starts a program of this run by itself, in any language and without a pipe, is run as `COMMAND; echo "exit code $?"`, the model is told that `must_print` has this line too, and it is judged like every other line. Only what a program prints was compared before, so one that printed the right message and ended with 0 passed the case for that very rule, and the run was a `SUCCESS`. An example of the person does not show the exit code, so a case is held against it (P733) without these lines.

**P1120** When a rule of the task speaks of the standard error, the case for it (P201) shows what the program wrote there: after the normal output of each command that starts the program by itself (and after the exit code, P1119) come these lines with `standard error: ` in front (the rule `errors-seen`). The model is told that `must_print` has them so. Both outputs were compared as one, so a program that printed its error message as if it were the answer was a `SUCCESS`.

**P1116** An answer about a case (P201, P212, P222) that does not come does not make the program right: one that was cut off in its middle, that has not the form, or that filled all the room it had (P793). The same question is asked once more. When one of the two answers is missing even then, or none of the three without the program says anything, and the case does not stand for another command, it was not judged (`rule_tried`: `not judged`): its rule is one that was not tried to the end (P725), the look goes on with it, and what is left of these at the end makes the run `UNPROVEN` (P718). Another case of the same rule that was judged is enough (the rule `no-answer`).

**P1117** A third answer (P1101) is asked for whenever the two do not agree, also when neither of them is what the program printed, or one is what nobody had said before. The program is right at this command when two of the three answers say so, and wrong when two of them say the same other thing; else the case stays for the person as in P1101, and the run ends as `UNPROVEN`. That one answer repeats the line with which the case shows its command (P220) is no difference (the rule `any-two-answers`; without it two answers that both speak against the program and differ count for it).

**P1151** The line of a case that only repeats its command (P220) is taken off the third answer as it is off the first two (the rule `any-two-answers`). With that line in it the third answer was neither what the program printed nor what one of the two had said: nobody decided, the program was not repaired, and a right one was `UNPROVEN`.

**P1118** Of a case of P201 each command is asked about as in P212 of which not two of the three answers without the program say what it printed, and at least one says something else: also when these do not agree with each other, also when three commands were asked about before (P219), and also the commands after the one that the case itself names (P222) when the program turns out to be right there. When the time for the look is over and three were asked about, the case was not judged (P725). The rule `every-suspect`; without it two answers must say the same, three commands are the most, and what the case names decides it.

**P1137** A check that the model proposes is not run and not taken when it goes with `cd` or `pushd` into a folder outside of the project, since what it tries there is not what is in the project (the rule `stays-here`). Not so when the command itself has copied or linked something to that folder, when the task names it, or when the command names the project folder or `$OLDPWD`.

**P1138** The test that is to show what a person said with `rework` (or that a step is done) is taken, as far as its names go, also when it calls no function of the program but starts the program file with `subprocess`, `runpy` or `os.system` (the rule `starting-test`). It still has to fail first.

**P1139** Where the check of what a person said with `rework` is a test that the model wrote from those words, the report says so, both where it passed (`WHAT WAS TESTED`) and where it did not (`WHAT WENT WRONG`), and asks for one input and the output that is wanted in case it is not what was meant.

**P719** When the case that the model writes for a rule has nothing that must be printed, or no command, it is asked once more and told why (the rule `asks-for-answer`; event `case_again_written`).

**P782** What the task says to the letter about its example (P198) counts in the other forms too in which people show a command (the rule `said-commands`): what goes in comes through `cat FILE | COMMAND`, which is run as `COMMAND < FILE`; `python` stands for `python3`; the program is started as `./order.sh` or as `python3 -m words`; an argument in quotes has signs of the shell in it, such as `';'`; the name of the answer stands in backticks or quotes; ` 2>&1` behind the command, which is then a part of the check. A program in a language that the harness does not start itself, such as C or Go, is compared when a script of the person, `bash try.sh`, names it and builds and starts it.

**P1006** What starts a program of a language that the harness does not start by itself counts as such a start (the rule `other-starts`): `go run`, `cargo run`, `deno run`, `bun`, `ts-node`, `npx tsx`, `java`, `lua`. A check of the person like `go run sum.go in.txt | diff - in.out` is a comparison with an example (P218), so a program with the typed answer is no `SUCCESS`, also when what goes in is an argument (`go run . 7`, `./square 7`). What the task shows with `go run sum.go in.txt`, `go run . in.txt`, `node sum.mjs in.txt`, `sh sum.sh in.txt` and the like is compared as in P198.

**P732** The check of P615 is made also when the task says it in other plain words (the rule `said-otherwise`): "FILE is what OUT must hold" (or `contain`, `have`, `be`), and "OUT must hold what is in FILE" (also `should`, `has to`; `contain`, `have`, `be the same as`, `get the content of`, or `holds`, `contains`, `gets`), where the sentence ends after the second name. The names may stand in backticks or quotes.
**P749** Words and a check of `rework` that were copied from the report as they stand there (`what should be different`, `...`, `COMMAND`) are refused with 3, and nothing is changed. Words of `rework` that only say that the result is good, such as "that is fine" or "looks good, thanks", change nothing: no step is made or taken up again, no model is asked, the command says so, names what may be typed next (when only the yes of a person is missing, how it is given), and exits with 3 (the rule `fine-is-fine`). Every word has to be one of these or a small word around them: "it is fine but the total is missing" and "make it look good" are work as before. With `--check` it is work too.

**P946** A check of the model whose last alternative only looks at the text of a program, or whether it is there or starts (`python3 calc.py 2 3 | grep -qx 5 || grep -q 'def add' calc.py`), is refused, because it passes whatever the program does (the rule `no-way-around`). An alternative inside of a group, and one that runs the program and looks at what it prints, is taken as before.

**P750** The test that is written of what a person says is wrong (P165) shows the model the other files of the program too, not only the first or the named one, at most 6 files and 6000 characters together, and it may call a function of any of them (the rule `test-of-all`).
**P772** A program that the task shows a command for (`python3 calc.py 2+3`) has a step in a plan of the model, when it is not there and no step of the plan names it (the rule `started-program`). Such a command orders no file by a verb, and a plan of only the parts of the program ended with every step done and no program. Here and in P195 and P734 `python calc.py` is the same as `python3 calc.py`.

**P720** In a step whose program is in more than one file that this run made and that use each other, an attempt goes on for one more turn without anything new for each of them, three at most, than `--stall-turns` says, as long as none of these turns wrote a file (the rule `more-to-read`). So the model hears that it has looked enough before what it has seen is gone. For the parts of a plan (P195) the number of parts counts. `--turns` holds all the same.

**P766** A reply that has a line with only `</think>`, an empty line behind it and no `<think>` before it, is what follows that line (the rule `closing-thought`). A server whose template opens the thought in the prompt sends it so: nothing in the thought is done, and none of it is written into a file. A line `</think>` inside a code block, which ends behind it and did not begin behind it, belongs to the file.

**P721** No other versions (8.6) are drawn of a file that uses, or is used by, another program that this run made and that belongs to the same step or to one before it (the rule `no-blind-draws`): what one of them lacks may be in the other, and the check does not say in which. For a model that thinks none are drawn at all: it repairs the file that it has named.

**P1152** A model that thinks, in a window of at least 16,384 tokens, is shown a few finished turns of other work between the system message and the first message of each attempt (the rule `shown-thoughts`): `internal/worker/shown.json`. They have the shape of its own turns. Each answer is an action with a short, sure thought before it, sent as `reasoning_content`: one program is written, one is repaired whose fault the check names, and one whose fault cannot be seen by reading, so that one command shows it. Programs and outputs in them are real. They count in the size of the prompt, are never compacted, and are not shown for programs in Blood. A server that refuses fields it does not know (8.1) is sent them without the thoughts.

**P1240** A model that thinks is asked for its next action without a thought while the work gets on, and with a thought after a turn that brought nothing new: no new state of the files and no new output of the check (the rule `thinks-when-stuck`). The first choice of an attempt has no thought. The thought has its usual limit (P27). In six runs of one project a 40B model thought 35,664 tokens before choosing actions of one line each and 393 before the 19,106 tokens of its files; with this rule the same project took 3.2, 3.6 and 3.4 minutes and 2,005 thought tokens a run, without it 4.2, 4.4 and 11.9 minutes and 8,434, right in 3 runs of 3 both ways. Test: `test_turns.Requests.test_a_model_that_thinks_is_asked_for_a_thought_only_when_the_work_does_not_get_on`.

**P1242** After a change of this attempt that left the check failing, a model that thinks is asked for its next action with a thought, also when the failure is a new one (the rule `thinks-after-a-miss`): only the first try of an attempt is free. Without a thought a 40B model wrote the files of a hard step five times in a row, each with another failure, and lost that attempt in 3 runs of 3; with this rule a project of four steps took 2.9 and 2.9 minutes, without it 5.7, and a second run was not finished after 5.8. Test: `test_turns.Requests.test_after_a_change_that_left_the_check_failing_a_model_that_thinks_thinks_again`.

**P1220** A server that refuses a thought in an earlier message (`reasoning_content`, P1152) is sent the messages without the thoughts and the rest of the request as it was: `seed`, `stream_options`, `reasoning_*`, `chat_template_kwargs`, the form of the answer and the system message stay. This is the first of the simpler requests of P84 and is tried only when a message has a thought; what helped is remembered.

**P733** A case that the model thinks up for a rule (P201) and that says otherwise than an example of the person is dropped (the rule `case-example`): a case of one command that has the words of the command of the example, where a file of the same contents may have another name, and that expects another output than the file of the person holds. A case that brings other files than the project has, in the folder that the command names or for the program to open by itself, is not that example, and is run.

**P640** A project whose folder is not there when its turn comes is not done in a new, empty one: `queue add` makes a folder that is not there yet and says so, and a task whose folder is gone later is tried three times and failed with that reason.

**P641** The line says which project a task is: before the name of a task file in its project folder stands the first line of the goal in it.

**P685** `--turns`, `--command-seconds` and `--check-seconds` cannot be 0: it is refused (2) before anything begins. `--turns 0` never asked the model, and with `--effort 0` the run never ended; `--command-seconds 0` stopped every command.

**P686** After the limit of `--hours`, a command or check that did not end in the 10 seconds of P4, and whose files are as they were, is not run again: what it said stands. A check whose time ran out is not run a second time to be traced. One hanging check made a run of 4 seconds take almost a minute.

**P687** When the 90 seconds of the last look (P190) were not enough for all runs of the example or all variations, the report says so. For other input there is always time for eight runs of the program, also when those of the example took all of the 90 seconds; only the limit of the run ends that sooner.

**P620** A check of the model that ends with `kill` of what it started (`server & curl URL | grep -q hello; kill $!`) has the status of what it looked at, not that of the `kill`: the `kill` is taken off (the rule `own-status`). What a command starts is ended with it in any case (P42).

**P621** A check of the model that starts a program and asks it with `curl`, with nobody looking at the answer, says nothing of what the program does (P340): the step is `UNPROVEN`.

**P622** Of a server that answers a check wrongly, or not at all, the model is not told that it has no `print` in it: a server answers without one.

**P625** When the task is one step and shows in backticks a command that starts a program (`python3 sum.py FILE`), the step is not done while that program is not there, whatever its check says (the rule `required-files`). A check that also passes without it, as `! python3 sum.py in.txt | grep -q Error` does, ended as `SUCCESS` before anything was made. Not so when the step deletes or moves something.

**P690** A page of a long file that `read_file` gives is as large as the room for the result of an action, so no line is cut out of its middle, whatever the window. A file that is larger than that room is read in pages.

**P691** The request for the whole content of a file shows that file, also when it takes more than the share of the other files (up to 0.7 of the room of the job).

**P753** A file that is there can be changed in places (the rule `small-edits`). `change_file` is offered when one of the files that may be written has 10 lines or more, is no protected one and can be shown whole to the one who changes it; it names only such files. Its request shows the file and asks for blocks: `<<<<<<< OLD`, the lines as they stand, `=======`, the lines that take their place, `>>>>>>> NEW`. The old lines must be whole lines that are in the file exactly once; white space at their ends does not count. All other lines keep their ends, those of Windows too, and a byte order mark stays. Either all places are put in or none: when one does not fit, a mark is missing or there is one too many, the reply was cut off or nothing would change, the whole file is asked for as with `write_file`. All that is done with a written file is done with the changed one. The model is told how many places were changed and that the marks of its reply are not in the file.
**P1030** When a change passes the check of its step and breaks a finished one, the next prompts say so too, and not only the answer to that turn: the request for the content of a file and a new brief name the finished step, its check and what it says now (the rule `broke-stays-said`). "It is right when this command succeeds: ... Now it fails: exit 0" is never said.

**P1031** The task and the step are not cut in a prompt that has room for them (the rule `whole-task`). Their shares are what they have at least: what the other parts leave goes to the step, then to the task, up to the room of the job for who writes a file and up to half of the room in a brief.

**P754** A case is not doubted for what goes in (P715) when the program itself calls that value an error, in a line that names it and that the case expects too: what else the program does with the value is its own work, and it is repaired (the rule `own-refusal`). "error: bad date not-a-date", and the date is entered all the same.

**P759** Nor is it doubted when the sentence that it is said to break is the one that says what is printed for such a value, and the case expects that line and does not get it: the task describes the value then (the rule `told-refusal`). "When a word has capital letters, it prints `error: line N`" does not rule out a word with capital letters. Words in capital letters in the quoted text stand for a value.

**P1100** What goes into a case that the model thinks up (P201) is what a person would type (the rule `plain-input`). A case with a number of 12 digits or more, a sign that cannot be seen, a sign that is a number but none of 0 to 9, or the same sign more than 100 times in a row is not run, unless the task or its example has such a thing or speaks of it (signs: anywhere in the task; size: P1153). The model is told why and writes another one (`case_again_written`); when that has it too, the rule counts as not tried. What comes of such input is no mistake that somebody asked to have repaired.

**P1153** What the rule under trial itself asks for is no input that nobody would type (the rule `asked-size`). When that rule speaks of how large or how long something may be, of digits, or of a limit ("A and B may be very large", "a number of up to 30 digits", "a line of any length"), its case may have a number of any size and the same sign any number of times (P1100), and the model that writes the case is told so, after the words about ordinary input: "But this rule speaks of how large or how long something may be: in that, and only in that, the case goes as far as the rule says." Signs that cannot be seen stay out, and the cases of all other rules stay as plain as before. The case `div.py 99999999999999999999 7` for such a rule was refused twice, the rule counted as one for which no case could be run, and a program that divided as floats was a `SUCCESS`.

**P1113** What goes into a case that the model thinks up (P201) has the form that the task gives for it (the rule `known-form`). The form is known when the task writes it down between backticks, as that of a line (`order NUMBER CUSTOMER DATE`) or of the first line (`name,discount`, `[main]`), and every line of the person's file of that name, or at that place of the command, has it. A case whose file has not that first line, or has a line with a part too many, with a part missing, with another kind of value where the person's lines have only whole numbers, prices, dates or times, or with a space at the edge of a part where the person's lines have none, is not run. The model is told why and writes another one (`case_again_written`); when that breaks the form too, the rule counts as not tried and is named. Nothing is left out where the task says a word about input that is not as it should be, such as an error, a line that is skipped or a part that may be missing: then the case counts, and so does a line that begins with what the task says such a line begins with ("lines that begin with # are comments"), and all that has the form, however rare it is.

**P755** A case that types a text and calls it a database, a picture or another file of a fixed kind is not tried: the library says that the file is not of its kind. The model is told so once and writes the case again; the program is never changed for it (the rule `real-data`).

**P756** When cases that the model thought up stay open, the look at the other rules of the task goes on all the same, and what it finds is repaired (the rule `looks-on`). The run is then still not a `SUCCESS`.

**P940** What a person asks for (`rework` with words or a check) is not refused for a case that the model thought up (P201). When two versions do what they ask, break no other check and fail only such cases, the second one stays; the cases are left open, nobody works on them again in that run, and the run ends as `UNPROVEN` and names them (the rule `asked-over-guess`).

**P757** When the command of a case starts a shell script that came along with the case, the lines of that script are the commands of the case, and each is judged by what it prints (the rule `case-script`). A text of several lines that the case only prints, with `printf` or `echo` and into no file and no program, is left out; when it starts the program and no command of the case does, its lines are the commands. A script that would do something else line by line (`exit`, `set`, `$0`, a text with `<<`) stays as it is.

**P1140** A command of a case that begins with a sign of the shell (`>`, `>>`, `<`, `|`) and comes after another command belongs to that one (the rule `sign-joined`): `["printf", "%s", TEXT]` and `[">", "rules.txt"]` write the file. It was taken for the values of a start of the program, which emptied the input of the case, and a right program was `UNPROVEN`.

**P1141** When the share of a task of the queue is over and its work is not, the report says that the share ran out and that the queue goes on with it, and not that the person allowed too little with `--hours`, which they never gave.

**P758** When the program crashes on a case that gave it an empty file, or a text in place of a file of a fixed kind, and works when that file is left out, then it makes the file itself: the case is tried without it (the rule `self-made`, event `case_self_made`). A file that the program needs stays in the case.

**P883** A file that was there when the step began, is longer than 5000 characters and does not fit in the request for its content is not written whole with `write_file`, nor with a `change_file` that names it from a server without a format, and no content is asked for it: the model is told to change lines of it with `edit_lines` or to add to it with `append_file` (the rule `blind-write`).
**P1054** A case whose files the program never reads is no case (the rule `case-in-folder`): none of its commands names one of them or a folder that they are in, and a command names a folder of the project that has a file of the same name. The model is told so once, and when its next case is the same the rule counts as not tried.

**P645** Wherever a run is stopped or killed (while it plans, writes, draws another version, checks or looks at the finished program, by Ctrl-C, `kill`, `kill -9` of the worker, the supervisor or both, or a closed terminal), the same command goes on, and a right program and a wrong one end as they would have without that. The files of the person stay, and no process of the run is left.
**P734** In a plan of several steps, the last one is not done while a program is not there that the task, or a step of it, shows in backticks as started (`python3 sum.py FILE`), whatever its check says (the rule `last-starts`). Only a program that the task starts was asked for, and only of a task of one step (P625): with a check that also passes without it, every step of a plan was done and the run ended as `SUCCESS` with no program. Not so for a program that a step deletes or moves.
**P735** A program that a step had made when it ended as done is still there at the end, or the step is not done (the rule `made-stays`): also when its check says nothing of that file, or it has no check. Not so when the task names it to be deleted or moved, when another step orders that of it, or when a later step orders something to be taken away and names no file.

**P746** A server of `--server-cmd` that has not answered since it was started is not started again while it still has time to load (the rule `server-loads`): two times the wait for a server (10 minutes), then 20, 40, 80 and from then on 160 minutes. So a large model that loads from a slow disk is not taken for dead, also when its server is started again in the middle of a run, and also when the command ends and leaves the server loading (`docker run -d`). One that still runs and has not answered after that time hangs: it is ended and started again. So does a command that has ended well and left no server that answers in that time; one that ends with an error counts as in P20, however late. When the server never answered in the run, the fourth such start in a row ends it (3).

**P747** When the project folder has a virtual environment of Python in `.venv`, commands and checks get it as a person who has switched it on: `VIRTUAL_ENV`, and its `bin` first in `PATH` (the rule `own-venv`). So `python3` finds the packages of the project; without it a right program failed every check with `ModuleNotFoundError`. Not when `VIRTUAL_ENV` is set already: then the person has chosen one.

**P787** A program that keeps what it was given is not taken for one with the answer typed in (the rule `kept-not-typed`). When the check of P191 sees that a program prints the same with empty files, and running programs have left or changed files since the task began, the program runs twice more, on the data of the beginning (P410): once with what is in the files, and once with them empty. When it prints the answer only the first time, it remembered, and the check has passed. A program that prints its first answer for ever is still seen by the last look (P190).

**P788** "`COMMAND` prints what is in FILE" (P198) and "`COMMAND` writes what is in FILE into OUT" (P615) say what comes out only when nothing follows that changes it (the rule `said-to-its-end`): the end of the sentence, the next command, or words such as "and nothing else", "exactly", "when", "for the input FILE", "to the screen". "prints what is in notes.txt, sorted" says what goes in, so the output is not compared with notes.txt.

**P937** A sentence of the task that says what the example is (P198, P615) may be broken over two lines (the rule `wrapped-lines`): "want.txt is what is printed for" with the command in the next line counts as if it stood in one line, and "`COMMAND` prints what is in notes.txt" with "sorted by name" in the next line says what goes in, as in P788. A line goes on in the next one when it ends with a word that ends no sentence, such as `for`, `is` or `in`, or within backticks, or when the next line begins with a small word and no sign has ended the sentence. A new item, a heading, a block of code and an empty line always begin anew.

**P938** What goes into a program may stand in the words of the task and not in the command (the rule `spoken-input`): "`python3 total.py` prints the sum of the numbers in nums.txt", "It reads nums.txt". Such a file of the person, which was there when the task began and is no answer, is changed in P190 and emptied in P191 like one that the command names, when the command names none itself. When the task shows other ways to start the program, only the sentences that show this one count, so the output of `total.py --help` is not doubted; "as told in rules.txt" says nothing about what goes in. `--file=nums.txt` names nums.txt.

**P939** A check of the person in the form `COMMAND && diff OUT FILE`, where the command names OUT and not FILE, compares what the program writes with an example (the rule `plain-written`), as P615 and P618 do in the form of the harness: also with `;`, `cmp`, the two names the other way round, and `diff -r` for a folder. The looks of P190, P191 and P785 and the rules of the task are tried for it too. When an earlier part of the check has made OUT, and did not take it away after that, it is not such a comparison: OUT then goes in as well.
**P742** A text file of the project that there is no room for in the request for the content of a file (which has no list of the files) is named there with its size, among "These files exist too; there was no room to show them" (the rule `left-out-said`). Up to ten are named, the others counted. Files that are hidden on purpose (the answers of a check, the examples of later steps) and files that are no text are not among them.

**P743** "OTHER WISHES FOR" a file shows six wishes of other steps; when there are more, it says how many are not listed (the rule `wishes-counted`).

**P744** A line that a page of a long file (`read_file`) shows only the first 400 characters of says how many more it has (the rule `long-line-marked`).
**P793** An answer about what a command of a case must print (P212, P222, P227) has room for more lines, and longer ones, than were shown with the question (from 20 lines of 200 characters to 100 of 1000). An answer that fills its room, or that begins and ends like an output that was too long to be shown whole, counts for nothing: it may have been cut, and no program could print just that (the rule `whole-answer`).

**P795** When the case of P201 expects every line that the program printed, and more lines somewhere between or at the end, the program did not print what the case expects, and the model is not told that it did (P234). It is not known which command these lines are missing from, so up to three are asked about as in P212: the last one before them that printed something, the one that printed nothing since then (when there is only one), and the one after them. When none of these is found wrong, the three answers of P212 without the program decide, other than in P222 (the rule `lines-missing`).

**P943** White space that the program prints in front of its first line or at the end of a line stays what it is in a case of P201 and P227: in what is shown to who judges, in the answer that is written down, and in the comparison with it. So a case can be passed by a program whose other commands rightly print `  3 notes` or `note: `. Lines with nothing but white space do not count, as in every check.

**P944** When the case of P201 expects all that the program printed but the lines of its last command that printed something, the model is not told that the program printed what it expects (P234): that command is asked about as in P212, with nothing as the other output. When these lines are of several commands, nobody can say which is meant, and the case is taken as one that says too little (the rule `lines-too-many`).

**P794** Where a command of a case printed nothing, or nothing is expected of it, the question of P212 shows that as `(nothing)`. An answer of just these words then means that nothing must be printed, unless the TASK has them (the rule `nothing-said`).

**P1072** Who is asked what a command of a case must print (P212) can say that the TASK leaves one of its lines open. When both answers say so, or one does and the other is what the program printed, the case does not stand: a program is not worked on for what the task does not decide (the rule `task-decides`). One that says so takes back nothing of what the other says against the program: then the third answer (P1101, P1117) decides, which can say the same, and two of three that do not speak against the program are enough for it. The journal has each as `left_open`.

**P775** A check of the person that starts the same program at least twice (`python3 todo.py add milk && python3 todo.py count | grep -qx 1`) is looked at like a script (P410): when it fails without a crash, it is run once more in a copy of the project with the data of the beginning, and when it passes there, it has passed (the rule `kept-between`). Such a check is right once, and the harness runs it several times. A program that the check starts once has nothing to keep between two starts: when it prints something else the next time, it stays wrong, unless the task says that it keeps something (P931).

**P931** A check that starts a program once is looked at like a script (P410) too when the task says that its answer is right once (the rule `kept-as-told`): a sentence says that something is kept or stored in a file that running programs have left, and that the check does not name ("It keeps the list in todo.json"), or a sentence with the name of the answer speaks of the first time, start or run ("first.out is what is printed the first time"). `added 1: milk` is what `python3 todo.py add milk` prints once: the right program ended as `FAILED`, and a model that was asked to repair it made it say `added 1` for ever.
**P932** A check that the model proposes for a program says something of it also when only what it starts names the program: a script, a test or a Makefile of the person (`bash t.sh 2>&1 | cmp -s - t.out`, where t.sh starts age.py). It is not refused for saying nothing of the program (the rule `their-script`). A script that a step of this run made, or that does not name the program, does not count.
**P880** When the question what is wrong, which is asked before a retry, got nothing usable, the next conversation begins with the brief alone (the rule `answer-came`). The model is not shown a note of the harness in the place of the answer, nor told to act on it. The same holds where other versions of a file are drawn.
**P933** The checks that a person gave to the steps of one list are right one after the other (the rule `checks-in-order`). When a check of the person is looked at on the data of the beginning (P410, P775, P931), the checks of the steps before it run there first, once each: `python3 todo.py add milk` proves the first step, and `python3 todo.py count | grep -qx 1` the second. A check that is a script or starts the program twice may bring its own data, and passes without them too; one that starts it once does not, for with no data at all a wrong answer can look right. When one of the checks before takes 3 seconds or more, a check that starts the program once is not looked at again.

**P1033** A brief that does not fit in the room for the prompt, beside the system message and the turns that stay, is built shorter: each of its parts gets a smaller share, until it fits (the rule `brief-fits`). Together the parts may take all of the room, and the newest turns 30% more; Ollama then cuts off the start, which holds the task, and says nothing. When even a quarter of the shares does not fit, it is sent as it is, and the refusal of the server counts (P35).

**P737** A run whose project folder is deleted or moved away while it works ends with 3 and says so. Nothing is made in that place again, and it is never done. In the line the task is tried again and then failed with that reason (P640) (the rule `same-folder`). When a command of the model took it away (it ran at that moment and deletes or moves something), the folder is made again and its files are put back.

**P738** What was put into `set-aside/` during a run is there at its end, also when a command deleted it (`git clean -fdx`): the supervisor takes it into the second copy (8) as it comes, up to 200 MB, and puts back what is gone, before a worker starts and at the end. What is there is not changed by this. A run that was killed with its supervisor has no second copy (the rule `aside-stays`).

**P973** A check does not pass because of what an earlier run of a program has left (the rule `not-from-before`). When a check passes although a program dies in it (an uncaught error is in what the check prints), it is run once more in a copy of the project without the files that only running programs has made since the task began. When it fails there, with such an error again, it has failed: the step is open, or open again, and the model is told how the program dies and which files were left. When it passes there as soon as the folders that programs have made are gone too, the program dies of what its own first run has made, and that is what the model and the report say. A check that wants a program to die passes there too, and stays passed. Nothing is said when the check does not pass in a copy with those files either, or can reach the real ones.
**P784** A program that ends everything with exit code 0 (`sys.exit(0)`, `exit()` or `quit()`) in a function that a Python test called, while the test still has something to compare or to raise, has failed the check, and its output says so (the rule `exit-in-test`): the test ended there with 0, and its `assert` was never reached. This holds for a test file (`test`, `spec`, `check` or `verif` in its name) and for `python3 -c`. Not when the exit is caught, when nothing is compared after it, or when what called the program is no test: a program of several files ends itself like this after it has said how it is used. Nor is it a test, whatever its name, when the call stands in the body of an `if` (other than `__name__ == "__main__"`) outside of a loop, nothing uses its result, and that body compares and raises nothing after it: that is a command of a program, as the help of a `checklist.py`. `raise SystemExit` and `os._exit` are not seen.

**P785** A program must be right the second time too (the rule `second-start`). Before each look at an example (P190) the input of the person is put back and the old output is taken away, so each was a first start. At the last look the command of each example runs twice in one copy of the project, and nothing is put back in between. It is wrong when a file that goes in is deleted or empty after the first run, unless the task speaks of something like deleting, moving or changing it in place; when the second run crashes (of a script of the person also when a later command of it ends well); and when a file that it writes is not the same after the second run, unless the task speaks of adding, a log or a history. Its step is then open again as in P190, and the model is told which of these it was. That a program prints something else the second time, or refuses in its own words, is not wrong, also when they begin with `Error:`: it may keep data. When such a step is given up, the report says under `WHAT WENT WRONG` what was seen, although the check alone passes.

**P786** What goes into `python3 roman.py 14` is the 14, and no file (the rule `other-arguments`). When all examples of a step have one and the same answer and no file or script of the person goes in, the last look runs the command with other arguments: other numbers for a number (1, 2, 3, 10, and other digits), and for a word what P731 does with a line. A word is changed only when the task has a placeholder there (`NAME`, `<name>`) or the answer holds the word; options, their values and names of files are not changed. A program that prints the same for all of them, and not only a few words of the task, ends as `UNPROVEN` with exit code 4, as in P731.
**P868** The checks of the person stay theirs. `state.json` is within reach of every command, so the supervisor holds the goal, the protected names, the settings (`config`, without the size of the window) and the text, the check and the tick of every step as the run got them, and writes them back before each new worker and at the end, when the file says otherwise (`given_restored`); a step whose check was changed is not done any more, and no other check becomes one of the person (the rule `checks-stay`).

**P929** What goes into the program of a step in a check of the person that looks at what is printed (`python3 total.py in.txt | grep -qx 7`, `[ "$(python3 total.py in.txt)" = 7 ]`) is protected like the input of an example (P341; the rule `program-inputs`): a text of the person that was there before, that the check names nowhere else, that the text of no other step names, and that no sentence of the task or of the step wants written or changed.

**P930** A check of the person in the form `COMMAND | diff - FILE` passes when the lines are the same and the command ends with the exit code that the task ties to the last line of FILE, as in P411 (the rule `piped-refusal`): `bash wrong.sh | diff - wrong.out`, where wrong.out ends with `error on line 3: no variable x` and the task says that the program prints "`error on line N: MESSAGE`" and ends with exit code 1. In a loop that holds for the files that end so. Any other exit code than that one and 0 fails as before, and so does every one but 0 when the last line is no such message.

**P1009** The programs that commands and checks start give their messages in English (`LC_MESSAGES=C`, the rule `plain-messages`) when the person has another language set: `No such file or directory` is read to tell a case that forgot its file from a program that is wrong. Letters and numbers stay those of the person. Not when the task, a step or a check of the person names `LANG`, `LANGUAGE` or an `LC_` variable.

**P1010** A file that another step makes, that is not there yet, and that the program of this step asks for already (`No module named 'pages'`, `Cannot find module './pages'` in the output of the check) may be written now, beside the files that the step names (8.3; the rule `missed-file`).

**P1048** When a check fails without a word, the last command of its pipe found nothing wrong, and a command before it ended with another exit code than 0, then this is what the model and the report are told (the rule `earlier-part`): which command, its code, and that what it printed is right; not that the last command failed. `bash wrong.sh | diff - wrong.out` fails like this when the last program in `wrong.sh` has to end with 1, and the task does not tie that code to the last line (then it passes: P930). The check is not made looser: it does not pass, and the text names the form of a check in which that code does not count.

**P1012** When a check fails only because a command in front of a `|` ends with an error code, and what is printed passes it, the model is told just that, and that such an end is right when the TASK asks for it. `WHAT WENT WRONG` tells the person that a program which is meant to end like that is right and cannot pass this check, and how to write the check (the rule `only-exit`). Checks run with `pipefail` (8.9), so this check still fails and the step is not done. It is tried by running the check once more without `pipefail`, as a proposed check is tried (everything is put back, and nothing is said when it changes files), when every `|` leads into `diff`, `cmp` or `grep`, no line differs, and the check takes less than 5 seconds.

**P925** A check that passes only because of a file that an earlier version of the program wrote has failed (the rule `old-output`). Which files the checks of the steps write is noted (`wrote` in the step), without those of the person. When there are any and a check passes, it is run once more in a copy of the project without them. When it fails there, the checks of the other steps run in that copy, in their order, and it is asked again: one step may make what the next one reads. It has failed when it fails then too, one of these files has not come back, it passes in a copy with them, and it fails in a copy with the data of the beginning. The output names the files that the program does not write, and the journal has `old_output` (`step`, `files`). The look for weak checks takes these files out of its copy as well, before each try.
**P1013** A pipe behind a `!` in a check is judged without `pipefail` (the rule `not-in-pipe`): `! python3 app.py 2>&1 | grep -q Traceback` does not pass for a program that prints a traceback, although the program ends with an error too. This can only make a check stricter. It holds for the commands that are joined with `&&` at the end of the check; not within `if`, brackets or a script, and not when the check has a `||`.

**P1084** A name that only stands for others becomes no file (the rule `real-names`). Of the files that P161 asks for at once, one that is not there is asked for only when the step says to make it: a repair that quotes "for each post NAME.md the page NAME.html" makes neither of them.

**P1085** A check in which a command in front of a `|` ends with an error does not pass (8.9), also when what it compares is right. When nothing else is wrong and nothing was printed, more tries do not help: the step is given up after two attempts and is not taken up again by itself (the rule `only-the-end`). It is not done, the run ends as `FAILED`, and the report says that what the check compares comes out right, and how to write the check when the program is meant to end so.

**P1088** What the person said of the finished work (`rework`) counts when the rules of the task are tried after it (P718): the task in these questions goes on with these words, and says that they count before what stands above (the rule `said-since`). Without them a case wants back what the person had changed.

**P1089** When a passing check compares with a file in a folder of the project, every other file of the person in that folder with the same ending that the task names, and that no passing check names, is an example that nothing was compared with (the rule `left-example`; state: `not_compared`): the run is `UNPROVEN` and the report names it. A check that goes over the folder by itself (`expected/$c.txt`, `diff -r expected out`) looks at all of them, and a folder that also has what goes into a command is left alone.

**P1063** An example whose command the task leaves out is compared too when the others show how (the rule `same-way`): "stock.txt for `python3 shop.py data stock`, best-2.txt for `python3 shop.py data best 2`, and customers.txt" means `python3 shop.py data customers`. That is so when at least two examples of its folder have a command that is said (P198), each of them is called like the last words of its command, and all these commands are the same before those words; when the file is named in the task and has the same ending; and when its name is a command that the task shows in backticks, with as many words (`customers`, `best COUNT`). Else it stays an example that nothing was compared with (P1089).

**P1064** The words of the task that P227 wants may have the values of the case in them (the rule `filled-in`): for a task with `cannot read line N` in backticks, "cannot read line 2" is copied from it. A word in capitals within backticks stands for one to six words; everything else has to be as in the task, and at least two words and eight letters of it. Without that the message counts as one that the task does not speak of, and is not tried.

**P1095** `queue rework ID --accept` (P713) also answers the cases that the model thought up and that the program does not pass (P201), when nothing else is open: the person says that the result is right, so these cases are wrong. They do not count any more, and the report names them (the rule `yes-counts`).

**P1075** `queue rework ID --accept` (P713) also answers "none compares the result with your example" (P1089; state: `yes_to`, `yes_of`, `yes_saw`): the person has looked at what the report asked them to look at (the rule `yes-seen`). The report names these examples as seen by nobody else. The yes is for the program that the person saw: when the program changes after that, also by hand before the next run, or the person says what should be different, it does not count any more.

**P1066** Who says what a case of P201 must print (P212) is shown the whole example: how the program is started, what goes in, and what the person says comes out (the rule `example-answer`). Of a file the first 1500 characters are shown, of a folder 400 of each of its first 8 files, and only files that the person gave. With the input alone, "prints `**ROLE:** CONTENT`" was read as capital letters although the example prints `**user:** Hello!`, and a right program was `UNPROVEN`.

**P1067** The example that stands beside the rules of the task (P201, P212) is always one of the person, also after cases that the model thought up were repaired (the rule `own-example`). Before, the script of the newest of these cases took its place for the rules whose turn came after the repair (P655), and a case that the example refutes could stand.

**P1060** A place in a command of the task is no file to write (the rule `plan-places`). When the task starts a program as `site.py SOURCE TARGET`, a step that the model plans for `TARGET/index.html` or `SOURCE.txt` is left out (`not_a_file` in the journal). It stays when the task orders that file by this name, and when the file, or a folder of that name, is there.

**P1069** `rework --step N --check COMMAND` for a finished step keeps what is proven already (the rule `proof-stays`): while the record names examples that nothing was compared with (`not_compared`), the new check names one of them, and the check of that step compares with files that the new check does not name, the check of the person becomes a step of its own and the old one stays. Else it takes the place of the old one (P161), and the next report would name the examples that had been compared before.

**P1131** The examples of a folder are all compared, not the first three only (the rule `every-example`). When three pairs of a folder go into a check (P127), the other pairs in the same folders with the same two endings go into it too, up to 12 of one kind; a file that the task orders to be written is none. When a passing check compares some pairs of a kind in a folder and does not go over that folder by itself (`for f in examples/*`, in the check or in a script that it starts), each other pair of that kind that no passing check compares is an example that nobody looked at: the run is `UNPROVEN`, and the report names it (P171).

**P1078** A step that orders several programs and says of each what it does (`Write a.py, which reads the file, b.py, which cuts it, and c.py`) is not done while one of them is not there, as in P7 (the rule `listed-files`). Not when another step makes it, when the step takes something away, or when the name belongs to what another file does (`which uses b.py, c.py`).

**P1061** A file that a step made, and that a later step, or the person with `rework`, orders to be deleted, moved or renamed by its name, is not missed when it is gone and that later step has begun (the rule `taken-away`): the check of the harness that the file is there (`test -s b.txt`) is then no broken work, and the file is not put back. Any other file that is gone is.

**P1062** What a step, or the person with `rework`, orders to be deleted by its name has to be gone before the step is done, also when the step has a check that the model wrote, as the test of P165 (the rule `said-gone`). While it is there the check fails and says `old.txt is to be deleted, and it is still there`. A finished step is not looked at again for this: a later one may make a file of that name. An order with a condition or a time ("Remove todo.txt when it is empty", "On exit, delete lock.txt") says what the program does: for that no file has to go. For words that only delete files (`Delete old.txt.`) no test of P165 is asked for: no program is wrong (the rule `only-gone`).

**P1150** Words that only delete files (`Delete old.txt.`, P1062) are proven when the files are gone: a step whose check is that look for each file it names is not `NOT TESTED`, just as the step of a plan that only deletes (P923). Said with `rework` after a `SUCCESS`, it was done, and the run ended as `UNPROVEN` with the advice to say what proves it. A step that says anything else, or whose check does not look at each of the files, is judged as ever (the rule `only-gone`).

**P1070** A rule of the task that a case found broken (P201) is tried once more when that is repaired (the rule `broken-again`; state: `rules_again`, the rules that had it): one rule often asks for several things, and the first mistake hides the next. Each rule gets this once. Until it had it the rule counts as not tried to the end (P718, P725). A rule whose case is still open does not get it.

**P1071** The test that is written for the words of a person (P165) calls what the person starts: a Python file that no started program uses, nor anything that one uses, is not shown to who writes the test, and a test that imports it is not taken (the rule `test-what-runs`). Started is what a check, a shell script of the project or a command in the task starts. A file that the person names is allowed, and so is every file when a program loads others by names that it works out, or when nothing is known to be started.

**P1210** P714 (2) holds for every character that Unicode says is drawn as nothing (its property Default_Ignorable_Code_Point: the soft hyphen, the joiner of graphemes, the fillers of Hangul, the selectors of variations, the tags and the others), and for the marks of a note between the lines: none of them reaches the model from a page or a search result, and none hides an order of P714 (3) by standing in the middle of a word. Only the two that join letters (U+200C, U+200D) stay in the text, because Persian and the scripts of India need them; an order is seen through them.

**P1211** An order of P714 (3) is also seen when it is written with letters of the Cyrillic or the Greek alphabet that are drawn as Latin ones (`іgnоrе`, with three Cyrillic letters), or in the wide forms of East Asia (`ｉｇｎｏｒｅ`): the page or the search result is left out. A page in Russian or in Greek is read as before.

**P1212** While the hidden check of a bench case runs, its text is in no list of processes (`ps`): it goes to its shell through a pipe and not as a word of the command line. With `--jobs` the model of another run is at work at that time, and a model that lists the processes would have read the check. What the check starts is listed under its own name, as any program is.

**P1190** A promise in `heartbeat.json` counts for 20 s after the limit of `--hours` at most, whenever it was given: at the limit a worker ends what it does, and while it looks at the checks once more it says every 15 s that it lives. So a worker that froze is replaced, or the run ended, 40 s after the limit at the latest (the 20 s of P14 after the promise), whatever it had promised. One that froze before it asked whether the server works held a run of 4 seconds for three minutes, and with the usual settings for up to four minutes and a half.

**P1191** The model server that `--server-cmd` started is not left for ever when its run was killed with its supervisor, which alone could stop it (P20). The next run in that folder ends it: one with a `--server-cmd` before it starts its own, and one without, which works with the server that answers (`untildone run` goes on and takes no `--server-cmd` from the project folder), when it ends, and it says so. Only the process that `server.json` names is ended, and only when it is still the one that was started then. The server of a killed run stayed in memory after the run that went on had ended, and no later run knew of it.

**P1200** The snapshots of a step (P48, P49, P50) know as many files as `original/files/` copies: 20,000. Of what comes after the first 4000 they copy what is not as in `original/files/`, which is the work of the model (up to 4000 more files); the rest comes back from there. What a person changed between two runs is seen among as many files. Before, a folder of more than 4000 files of data that came before the program left the program out of every snapshot: the best version was not kept, and finished work that a later step broke did not come back.

**P1201** `.git` is in no copy. When the project had one before the task and it is gone afterwards, the report names it in the line of what is changed or gone without a copy, and `status --json` has it in `no_copy`: a command of the model that deleted it took the history of the project, and nothing said so.

**P1180** Beside a step the report says who wrote what. A check that the model put together and that compares the result with a file of the person (it was there before the work, and no step made it) ends in ` (this check compares the result with your <file>)`; one that runs tests of the person ends in ` (the model chose this check; the tests that it runs are yours)`; only a check that rests on nothing of the person ends in ` (the model wrote this check)`, as section 2 says. `check_from` is `model` for all three, and the verdict is as before: it counted the first two as proof of the person already (P711).

**P1181** The report says so when a finished program was not tried beyond its check: when all is done, a command checks a step that made a program, and no check compares what a program prints with an example, the part `WHAT WAS TESTED` has the line `The program was NOT tried with other input: no check compares what it prints with an example`. Then nothing ran the program again, varied what goes in or tried the rules of the task (P190, P191, P201), as happens for an example. It is a line of the report; verdict and exit code are as before.

**P1182** The line says of no check that it does not pass when there is none. A task that ended `FAILED` and in which no step that is not done has a check (a step without a check that the model never called done, or only the last round that did not come to its end) has the `result` `finished, not done: <the reason of the verdict>` (P160), and no longer `finished, some checks do not pass`. It is a failure of the line as the other is: `[~]` in `queue`, and exit code 1 of `queue run` (P712).

**P1183** What no run can work with is said before anything is done or written (3): a `--shell-prefix` that cannot be split into words, or whose program is not installed. With the first the worker was started 17 times (P74); with the second no command and no check could start, and the model used all its tries. `queue run` looks at its options in the same way before it takes a task: with an address that is none, a key file that cannot be read or such a shell prefix it ends with 3, and the line is as it was. Each task was tried three times before, and all of them stood there as `could not run`.

**P1184** `log --full` in a folder where a run was, but where no prompt was ever sent to a model (no server answered until the limit, or the run was stopped before), prints nothing, says on stderr `No prompt was sent to a model here, so there is no prompt and no reply to show. What happened instead: untildone log`, and ends with 0. It said `nothing has run here` (1), beside a `status` and a `log` that showed the run. Where nothing ran, `log` and `log --full` say that as before (1).

## Appendix: the texts of the prompts

The headings in capitals, `YOUR STEP NOW (<id>)`, `RESULT: `, `Write that one line`, `Line <n> is wrong` and `Reply with that one line only` MUST be as they are here: the tests know a request by them. The rest may be
worded differently, but small models are sensitive to it: every sentence is there because of a failure.

**System message of an attempt** (`{tools}`: one line `- name(fields): what` for each tool that can occur in this attempt)

```
You are a worker that completes a task by acting. Each reply is ONE JSON object: a short thought, then one tool.
Tools:
{tools}
Rules:
- Act now. Never describe what you will do later; do the next small thing.
- The step is finished only when its CHECK command exits 0. It runs automatically after you change something.
- When the check fails, read its output and fix the cause. Do not repeat an action that already failed.
- Paths are relative to the workspace. Commands cannot ask questions and must end by themselves.
- To write a file, only name it: you are asked for its content in the next message.
Example: {"thought":"The script is missing.","tool":"write_file","path":"hello.py"}
```

What the tools do, in the same words:

```
run(command): run a shell command in the current folder
read_file(path): read a file
write_file(path): create a file, or replace the whole file
change_file(path): change some lines of a file that is there; all its other lines stay. Quicker and safer than to write it again
edit_lines(path, first, last): replace lines first..last of a long file (last = first - 1 inserts)
append_file(path): add text to the end of a file
move(path, to): move or rename a file or folder; its content stays as it is
copy(path, to): copy a file or folder as it is
delete(path): remove a file or folder
note(text): remember one fact for later; notes survive when old messages are dropped
done(): say the step is finished; the check decides
```

**The brief** (parts without content are left out; the shares are of the room for the prompt)

```
TASK
<goal, 18%, or more where there is room (P1031)>

ALREADY FINISHED (leave it as it is | it has to stay right: change it only as far as YOUR STEP says, when the step names or repairs a file of a finished one)
[x] <id>. <first line>
    `<command piped into grep>` prints: <output>

YOUR STEP NOW (<id>)
<step, 12%, or more where there is room (P1031)>
CHECK: <check, or: none; use done when finished>

CHECK OUTPUT NOW
exit <n>
<output, 12%>
[But the last change BROKE finished work. Repair that, and keep what is right now.          when the check of the step passes (P1030)
Step <id> (<first line>) is right when this command succeeds: <its check>
Now the check of step <id> fails:
<output, 12%>]

STILL MISSING: <files>

NOTES
- <the last 15, 8%>

FILES
<name> (<n> bytes)          30 files, 7%

CURRENT CONTENT OF THE FILES
--- <name>[ (part of the check: cannot be changed)]
<content>                   26%: written ones first, then those that the step or its check names, then the small ones

EARLIER ATTEMPTS THAT DID NOT WORK
- <the last 4, 8%>

DONE SO FAR IN THIS ATTEMPT
turn <n>: <action> -> <ok or failed>: <result>          only after shortening, 9%

[This time do it with one shell command (cp, mv, mkdir, grep, sed, python3 ...).]

Reply with your next action.
```

**The content of a file** (`write_file`): system message, then the job, then the opening of the code block

```
You write one file at a time. Reply with the complete content of the file you are asked for, in one ``` code block, and nothing else. Keep it as short as the job allows.

TASK
<goal>

NOTES / RESULTS SO FAR      if there are any

FILES
--- <name>
<content>

WHAT TO DO
<step>

OTHER WISHES FOR <file>
- also: <open step about the same file>
- keep: <finished step about it>

It is right when this command succeeds: <check>
Now it fails:
<output>
                            or, when it passes and a finished step is broken (P1030):
This command succeeds now, and has to go on doing so: <check>
But the last change BROKE finished work. ...          as in the brief

Write the complete content of <file>.[ The text <text> is missing in it: put it in, exactly like that.]
```

In the same conversation instead: `Now write the complete content of {path}: the whole file, not only the changed part.` / `Now write only the text to add at the end of {path}.` / `Now write only the new text for lines {first} to {last} of {path}, without line numbers.`, each with ` Reply with one ``` code block and nothing else.` after it.

**What is wrong?** (at most 140 tokens): `You find mistakes. Answer in one or two short plain sentences. No code block, no JSON.`, then the same job with `Which line is wrong or what is missing, and what must it be instead?` as its last sentence.
Before it stands what is known: `<files> passed the checks of finished steps: the mistake is not there. Look for it in <files of this step>.` It is said only of files whose step is done by a check that can tell right from wrong: one of the user that runs something, a comparison with the user's examples, or tests that ran and passed.
Never after a check that only looks (the file is there, it can be read as a program, a word is in it), nor after any other check that the model made up. The second sentence is left out when a program of another ended step has no such proof. The answer, when one came (P880), comes first in the new conversation, then `Now act on that. Reply with one JSON object for one tool.`

**One line** (at most 80 tokens), system message `You edit files one line at a time.`: the test files, `To do: <step>`, `Now this fails: <check and output>`, the file with line numbers, and one of

```
One line of <file> is wrong. Which line number? Reply with {"line": number}.
Line <n> is wrong:
<line>

Write what line <n> must be instead. Reply with that one line only.
One line is missing in <file>: a line that contains <text>. Write that one line and nothing else.          (only for a check of the user)
This will be added:
<line>

After which line number does it belong? Reply with {"after": number}.
```

**After a useless reply** the conversation gets the reply `{"thought":"(stopped)"}` and one of

```
Nothing ran: <what was wrong>. Reply with one JSON object for one tool.
thinking: You were thinking without acting, so the turn was stopped. Take one small action now.
turn-time: Your reply took too long, so it was stopped. Take one smaller action now.
long: Your action was longer than an action can be, so nothing ran. A command is one short line; the content of a file comes after write_file. Take one small action now.
repetition: Your reply repeated the same text over and over, so it was stopped. Do something different and shorter. To produce repetitive content, run a command that generates it.
echo: You copied your instructions instead of writing the file. Write only what belongs in the file.
length: Your reply was too long and was cut off before it was usable. Take a smaller action: write the file in parts with write_file and append_file.
thinking, with the thought: You have thought enough:
<the last 700 characters>

Decide now. Do not think further; reply with the one action that follows from this.
```

**Plans and checks**, system message `You plan work precisely. Reply with JSON only.`: `TASK` with the goal, `STEP` with the step (for a check), `FILES NOW` with the list, and

```
Which files must be written or changed to do this task? Give one step for each file, in the order to make them, as few as possible. `asked` is the thing in the words of the task, `file` is its name, `do` is one plain sentence that says what the file must do or hold, not the text of the file itself, and `contains` is one or two short words that will surely be in the finished file and are not in it now. A file that the task only reads gets no step. No steps for planning.

Go through the task from its first word to its last. For every thing it asks to make or change (a script, a page, a result, a document, a test), give one step: `asked` is that thing in the words of the task, `file` is the file it goes in. A script and the result it saves are two things. `do` is one plain sentence that says what the file must do or hold, not the text of the file itself, and `contains` is one or two short words that will surely be in the finished file and are not in it now. A file that the task only reads gets no step. No steps for planning.

The file <name> exists already. Does the task ask to change what is in <name>, or only to read it and write the result somewhere else? Answer change or read.          (only with the rule truth-stays switched off)

The file <name> exists already. When the task is done, must <name> be different from now (change), or exactly the same as now (read)?          (only with the rule truth-stays switched off)

Which file does this step write or change, and which one or two short words will surely be in it when the step is done, and are not in it now?          (only with the rule honest-words switched off)

Give the shell `command` that runs the program on a file or a folder that FILES NOW names, by that name and not as `.`, and in `prints` exactly what a right program prints for it, worked out from WHAT IS IN THEM. Nothing else in the command: no pipe, no grep, no `test`.          (P183)

Write one shell command that exits 0 only when this step is done, and fails now. Name the main file the step produces or changes. The command must only look at or run the result, never create it. Examples: `grep -q 'def add' calc.py`, `python3 hello.py | grep -qi hello`, `test ! -e old.txt`.

Not this one: <a check that was refused>
```
