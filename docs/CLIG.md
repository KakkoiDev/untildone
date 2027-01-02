# untildone and the Command Line Interface Guidelines

Every section of [clig.dev](https://clig.dev), tried with the real program (`u` below) on Linux. *Before* is commit `4ac530d`, *now* is the version after it: **ok** follows,
**no** breaks, **part** in between. The tests are in `tests/spec/test_people.py`; the 22 written for this passed none with the program as it was before.

## What applies

| Rule | Before | Now | Tried, and what it printed |
|---|---|---|---|
| **Basics.** An argument library | part | part | Our own parser (`args.go`), which reads as Python's argparse did: 107 lines of `internal/cli/testdata/args.json.bz2`. Kept for that reason |
| Exit code 0 only on success | ok | ok | `u status` in an empty folder: 1; `u bogus`: 2; `u run NO.md`: 3 |
| Result on stdout, messages on stderr | no | ok | `u status 2>/dev/null` in an empty folder: before `nothing has run here`, now nothing |
| **Help.** `-h`, `--help` everywhere, also behind mistakes | part | ok | `u run x --hours y -h`: before `invalid float value`, now the help |
| `help`, `help COMMAND` | no | ok | `u help queue add`: before `invalid choice: 'help'`, now its help |
| Short help when run alone | no | ok | `u`: before `the following arguments are required: cmd`, now two examples and `All commands: untildone --help` (exit 2, as SPEC.md says) |
| Examples first, common options first | no | ok | `u run -h`: before 15 lines of `usage: ... [--ctx CTX]`, now `EXAMPLES` in line 3 |
| Headings that stand out, no escapes in a pipe | no | ok | at a terminal `ESC[1mEXAMPLES`; `u status -h \| cat`: plain |
| Link to documentation and support | no | ok | `u --help` ends with the address of the README and of the issues |
| Suggest, do not do | no | ok | `u statsu`: `there is no command 'statsu'. Did you mean: untildone status`; `u run make x`: `A goal of more than one word needs quotes` |
| Do not hang on a terminal as stdin | - | ok | `u run -` at a terminal: `nothing is connected: untildone run - < TASK.md` |
| **Documentation** on the web and in the terminal | ok | ok | README.md, SPEC.md; `u help` |
| Man pages | no | no | There are none; `u help COMMAND` has the same text. Left |
| **Output** for people first, plain in a pipe | ok | ok | `u log \| head -1`: one line per event |
| `--json` | no | ok | `u status --json`, `u log --json`, `u queue --json`: before `unknown: --json`. The form is in SPEC.md, section 2 |
| `--plain` | - | - | Nothing is split over lines for people; `--json` is for scripts |
| Say what was changed | part | ok | `u queue remove 1`: before nothing, now `task 1 (..., in ...) is out of the line. Its folder is as it was`; a new task says where the old records are |
| Show the state, suggest the next command | part | ok | at a terminal, after `u status`: `Not finished. Go on with: untildone run` |
| Only expected files and servers | ok | ok | `internal/llm` talks to `--url`, and `plan` to the search engine, which it says before it does. Written: the project folder, `~/.untildone/` for the queue, and `untildone/` in the cache folder of the user (`~/Library/Caches`, `~/.cache`): a helper that checks get in front of `PYTHONPATH`, and the folders in which `bench` lets its runs work |
| Colour with a meaning; none in a pipe, with NO_COLOR, TERM=dumb, --no-color | - | ok | There was none. Now `[x]` green, `[~]` yellow, `[!]` and PROBLEM red; each of the four switches gives text without `ESC` |
| No animation without a terminal | - | ok | `u run ... \| cat`: only the report |
| Not for the makers only | part | part | The report is plain; the last line ("the harness stepped in: ...") needs the README |
| No log levels on stderr | ok | ok | seen in all outputs above |
| Pager for long text | no | ok | `u log`, 40 events, 24 lines: `less -FIRX` or `$PAGER`; not with 60 lines, in a pipe or with `--no-input` |
| **Errors** for people, with a way out | part | ok | `u run`: `nothing to continue here; give a task, for example: untildone run "make hello.txt"`; `[Errno 2]` is gone |
| Unexpected errors: trace and where to report | no | part | Asks for a report at the issues page. Proven inside only (`TestAMistakeOfOurOwnIsExplained`), and a mistake in a second goroutine still shows a bare trace |
| **Arguments.** Long names for all, letters for few | ok | ok | `-h -f -n -q` |
| At most one kind of argument | ok | ok | `run [TASK]`, `queue remove ID`; `queue move ID PLACE [ID]` has two, because it reads as a sentence: `queue move 5 before 3`. `queue rework ID [WORDS]` has two as well: which task, and what is wrong with it |
| Standard names | part | ok | new: `-f`, `-n --dry-run`, `-q`, `--json`, `--no-input`, `--no-color`; `status` takes `--dir` like the others |
| Defaults for most people | ok | ok | `u run TASK.md` alone uses Ollama's address and the server's first model |
| Never need a prompt; ask only at a terminal; `--no-input` | ok | ok | `echo y \| u draft` with a TASK.md there: exit 3, no question |
| Confirm before danger, `--force`, dry run | part | ok | `u draft`: `TASK.md exists. Replace it? [y/N]`; `u queue remove 1` asks, too. In a script `queue remove` does it unasked, because SPEC.md promises it |
| `-` for stdin and stdout | no | ok | `u draft --out - \| u check -`: `2 steps, ready to run`. Before, `u run -` made the goal "-" |
| Order does not matter | part | ok | `u --json queue` is `u queue --json` |
| No secrets in options | part | ok | There is no option with the key itself. New: `--api-key-file FILE` or `-`; `ps` shows only the name of the file |
| No secrets in the environment | no | part | `UNTILDONE_API_KEY` still works, because it is promised |
| **Interactivity.** Let the user out | ok | ok | `Ctrl-C stops it` is in the first line of a run |
| **Subcommands** consistent, not alike | ok | ok | `queue add, run, stop, move, remove`; `status` and `log` differ |
| **Robustness.** Check input early | ok | ok | `u queue run --hours x`: 2 at once, not in the night |
| Something within 100 ms | no | ok | `u run` with a server that accepts and says nothing: before the first word after 5.0 s, now after 7 ms |
| Progress | no | ok | `step 1 of 1, turn 1: the model writes | make out.txt say ok 1s`, once a second. No estimate of the rest: nobody knows it |
| Timeouts, with options | ok | ok | `--first-token-seconds`, `--idle-seconds`, `--turn-seconds`; P21, P22 |
| Same command goes on; crash-only | ok | ok | Ctrl-C, then `u run`: `[x] 1. ...  attempts 2`; P10, P13 |
| Misuse: twice at the same time, closed pipes | ok | ok | second run: `already running in this folder. See how far it is: untildone status ...`; P11, P25 |
| **Future.** Additive changes | ok | ok | New options are not found by their beginning, so `--no` is still `--no-constrain` |
| No catch-all, no shortened commands | ok | ok | `u TASK.md` and `u stat`: 2, with a suggestion |
| Shortened options | part | part | `--hou 2` works, as in the Python version. Kept, not in the help |
| No time bomb | ok | ok | One program; talks only to your model server, and `plan` to a search engine: without one it says so and goes on |
| **Signals.** Ctrl-C at once, also in the clean-up | no | ok | Server silent: before 4.0 s, now 0.02 s; with `--server-cmd` before 8 s, now 0.02 s. `check` left its command running (`sleep 47`), now it ends too |
| **Configuration.** Options, environment, project, user | no | ok | Before there was no file. `u run x --dry-run` with a different `model` in each shows the first of the four |
| XDG | - | part | `~/.config/untildone/config`, or below `XDG_CONFIG_HOME`. The queue stays in `~/.untildone/`: SPEC.md names it, both versions share it, and moving it would lose lines. `UNTILDONE_QUEUE` puts it elsewhere |
| Ask before changing others' configuration | - | - | It changes none |
| **Environment.** Own names, one line | ok | ok | `UNTILDONE_...` |
| NO_COLOR, TERM, PAGER, HOME, TMPDIR, size of the terminal | part | ok | see above; a stopped `u draft` leaves nothing in `TMPDIR` |
| HTTP_PROXY | partly | partly | Ignored on purpose for the model server: the prompts go to the server you named, and to nobody else. Used by the web search of `plan`, which goes out of the machine anyway ([SEARCH.md](SEARCH.md)) |
| FORCE_COLOR | no | ok | `FORCE_COLOR=1 u status \| cat` has colours; `NO_COLOR` comes first |
| DEBUG | no | no | `.untildone/worker.log` and `u log --full` have everything. Left |
| `.env` | no | no | Left: the model can write in the folder. For the same reason `untildone.conf` cannot set address, key or programs |
| **Naming** | ok | ok | one word, lowercase |
| **Distribution.** One program | ok | ok | `go build`: one file |
| Easy to uninstall | part | ok | README.md, "Install": one file to remove, and where the rest is |
| **Analytics.** None | ok | ok | none |

One more, not in the guidelines: at a terminal control characters in what a model wrote are shown as `�`, so that a log cannot steer the terminal.

## `untildone bench` and `untildone ui`

They came later and read their own words. *Before* is commit `7465d6d`. Tests: `internal/bench/people_test.go`, and the two in `test_people.py`.

| Rule | Before | Now | Tried, and what it printed |
|---|---|---|---|
| In the help of the whole, `help COMMAND`, suggestions | no | ok | `u --help` lists both; `u help bench run`, `u help ui`; `u benhc`: `Did you mean: untildone bench`; `u tui`: `Did you mean: untildone ui` |
| Examples first, at most 80 columns, every option | part | ok | `u bench run -h`: before lines of 146 letters, now `EXAMPLES` in line 4 |
| Suggest, do not do | part | ok | `u bench run --modle x`: before `unknown option --modle`, now also `did you mean: --model` |
| Result on stdout, messages on stderr | ok | ok | `u bench run ... 2>/dev/null`: only the report |
| `--json` | part | ok | It was there for `run`, `check`, `show` and `compare`; now docs/BENCH.md has its form |
| Colour, control characters | part | ok | The bench has no colours; what a server says is shown without control characters. `u ui --no-color`: before a mistake, now no colour codes |
| Something within 100 ms, progress | part | ok | Server silent: the first word after 50 ms. `[1/1] bad, sum, try 2: 0/2 steps, 6 turns, 4.0 s`, once a second, only at a terminal that is not dumb |
| Ctrl-C at once | no | ok | While a command of the model ran: before 60 s, and the run went on without the bench; now about 1 s. Server silent: before 10 s, now at once |
| Wrong or missing key | no | ok | Before it waited for ever; now `the server at ... wants a key: give a file that holds it with --api-key-file` (3) |
| No secrets in options | part | ok | `u bench run --api-key-file FILE` or `-` |
| Configuration | no | ok | Your own file counts, is read once and is in the results: `From your settings file: --effort=3`, `options: --effort=3`. See docs/BENCH.md |
| Confirm before danger | ok | ok | `u bench init` twice: `bench/cases is there already, and nothing is overwritten` (3) |
| Pager | no | part | `u bench show`, 10 lines: as for `u log`; not in a pipe, with `--json` or `--no-input`. `run` and `compare` print as they are |
| `ui` without a terminal | ok | ok | `u ui \| cat`: 1, `needs a terminal window. In scripts, use the command untildone instead` |

## `untildone queue rework`

It came on 1 January 2027, and every rule of clig.dev was gone through again. Tests: `tests/spec/test_line.py` (P713), `test_people.py`.

| Rule | Now | Tried, and what it printed |
|---|---|---|
| Help by `-h`, by `help queue rework`, and short when an argument is missing | ok | `u queue rework`: `ID is missing`, then two examples (2) |
| Suggest, do not do | ok | `u queue rewrok 1`, `u queue retry 1`, `u queue repair 1`: `Did you mean: untildone queue rework`; `--acept`: `Did you mean: --accept` |
| Words without quotes | ok | `u queue rework 1 a b`: `'b' is one word too many. What is wrong needs quotes: ...` |
| Check input early | ok | `--step x`, `--check ""`, a task that waits or runs: 2, and nothing is changed |
| Say what was changed, suggest the next command | ok | `task 1 is in line again`; at a terminal: `Work through the line with: untildone queue run` |
| Never need a prompt | ok | It never asks. Nothing is lost by it: the files stay as they are |
| A process that nobody can end | ok | `u queue stop` also ends a task whose queue was killed, and says so |

## `untildone plan`

It came later. Tests: `tests/spec/test_plan.py`, and the two in `test_people.py`.

| Rule | Now | Tried, and what it printed |
|---|---|---|
| The problem as an argument | ok | `u plan "sum sales.csv by month"` begins with it; without quotes: 2, and how to write it |
| Never need a prompt | part | It is a talk, so it needs one. A script gives `--answers FILE` or `-`; without a terminal and without that, or with `--no-input`: 2, with that option named |
| Let the user out | ok | `quit`, Ctrl-D and Ctrl-C: `Your answers are kept. Go on with: untildone plan` (130) |
| Same command goes on | ok | `Going on with the plan of ..., where you stopped`, at the same question |
| Confirm before danger | ok | `TASK.md is there already. Replace it? yes / no` |
| Only expected servers | ok | `Searching the web with ... for: ...` before each search; `--no-search`; the file of a project cannot choose the search engine |
| Suggest the next command | ok | `untildone queue`, `untildone queue run`, each on a line of its own |

## What does not apply

Passwords typed at a prompt, options with an optional value, `EDITOR`, `SHELL`, progress of parallel work, asking for consent to usage data.
