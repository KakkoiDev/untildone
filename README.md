# untildone

[![go](https://github.com/KakkoiDev/untildone/actions/workflows/go.yml/badge.svg)](https://github.com/KakkoiDev/untildone/actions/workflows/go.yml)
[![tui](https://github.com/KakkoiDev/untildone/actions/workflows/tui.yml/badge.svg)](https://github.com/KakkoiDev/untildone/actions/workflows/tui.yml)

Keeps a small local model working on a task, unattended, until it is finished. For anyone, on their own machine.

Small models loop, stall, hesitate, or say "done" when nothing is done. untildone gives them one small step at a time, runs a command to see whether the
step is really done, and gets them back on track when they are stuck. It is not as smart as a large cloud model, and it does not make a small model
smarter. It gets the most out of the model you have:

- **Reliable.** Whatever the model, its server or the machine does, the run goes on and ends by itself. Every step is done or given up, never silently dropped.
  One thing it waits for without end, and says so: a model server that does not answer any more. `--hours` is the limit that holds then, too.
- **Honest.** "Done" means that a command said so, not the model. What was not checked, or does not pass, is reported as such.
- **Auditable.** Every prompt, reply, action and rescue is in plain files in your project folder, and your original files are kept.
- **Local.** untildone sends nothing anywhere, except the prompts to the model server that you choose, and, while you plan, the few words of a web search
  that it shows you (`--no-search` switches that off).
- **Small.** One program. macOS and Linux (on Windows: WSL). Any OpenAI-compatible server: Ollama, llama-server, LM Studio.

> **The model runs shell commands without asking, and there is no sandbox.** Work in a folder under version control, and use a container or a VM for
> anything that you do not trust it with (`--shell-prefix` runs its commands in one).

## Install

You need [Go](https://go.dev/dl/) 1.26 or newer (`brew install go`), and a model server. With [Ollama](https://ollama.com):

```bash
ollama pull qwen3:1.7b
```

```bash
go install github.com/KakkoiDev/untildone/cmd/untildone@latest
```

If the shell does not find `untildone` afterwards, add Go's folder for programs to your PATH:

```bash
export PATH="$PATH:$(go env GOPATH)/bin"
```

Update: the same `go install` line again. Remove: delete that one file, `rm "$(go env GOPATH)/bin/untildone"`. What it wrote besides: `.untildone/` in each
project folder, the queue in `~/.untildone/`, your settings in `~/.config/untildone/`, and a small helper for checks in the cache folder of your user
(`~/Library/Caches/untildone` on a Mac, `~/.cache/untildone` on Linux).

## First steps

In an empty folder, one goal and one check. A **check** is a command that ends without an error when the work is right, as you would try it yourself: here the
program is started, and `grep` looks for "hello" in what it prints.

```bash
untildone run "Write hello.py that prints hello" --check "python3 hello.py | grep -q hello" --model qwen3:1.7b
```

## Plan first

A small model does careful work on a clear list, and poor work on a vague wish. So talk the problem through before it starts:

```bash
untildone plan --dir my-project
```

You need no technical words. It asks, the model proposes, and only what you confirm counts:

1. **Problem.** You say what you want to have solved, in your own words.
2. **Understanding.** The model says it back, until you say yes.
3. **Options.** Two or three ways to do it, looked up on the web, each with the programs it needs and whether your machine has them. None fits? `back`.
4. **Checklist.** Small steps that make one file each. Change, move, add and delete them.
5. **Tests.** For each step: this goes in, this must come out. You type the example, or name files, or confirm one that the model proposes.
6. **Approval.** You read the whole plan and say yes, or go back.

`quit` stops at any time, and `untildone plan` goes on there. In the end the folder has

| File | Is |
|---|---|
| `PLAN.md` | the plan for you: what was agreed, who vouches for each test, and what nobody checks |
| `TASK.md` | the same for the model: steps and checks, see below |
| `examples/` | what goes in and what must come out |

and the project waits in the [queue](#many-tasks-one-machine). Plan as many projects as you like, one folder each; the work begins with `untildone queue run`.
The web search is part of the program and on by default: no account, nothing to install. It asks Context7 (documentation), GitHub, Stack Overflow, Hacker News and
Wikipedia at once and makes one list. The words of each search are shown as they are sent. `--no-search` switches it off, in the screen it is a question in the
settings, and who runs a SearXNG can use that (`--search searxng --search-url ADDRESS`). What is sent, what is not, and how a page is read: [docs/SEARCH.md](docs/SEARCH.md).

What the model proposes is checked by the tool before you see it: a link that no search returned is left out, a program that an option needs is looked up on this machine, several steps for one file become one, and a test is run once to see that it fails before the work.

## Steps

Real work is a list of steps, each with a command that proves it. `draft` writes a sample `TASK.md` to edit, or lets the model write one for your goal:

```bash
untildone draft "Write a script that sums sales.csv, and a README"
```

```markdown
# Write a calculator module

## Steps
- [ ] Write calc.py with the functions add, sub and mul
  check: `python3 test_calc.py`
- [ ] Write main.py that prints add(20, 22)
  check: `python3 main.py | grep -q 42`
```

`check` tries every check without doing the work, and warns about those that already pass, cannot run, never end or change files. Then `run` works until
all of them pass:

```bash
untildone check
```

```bash
untildone run TASK.md --model qwen3:1.7b
```

Ctrl-C stops it at any time, and `untildone run` goes on where it was, also after a reboot. There is no time limit unless you give one (`--hours 8`).

**Small steps are where a small model's ability comes from.** One thing per step, said as plainly as a recipe, with a check of its own. An 8B model was
stuck for hours on "for a folder, write a text file next to each picture"; as two steps (a function that reads a folder, then the last lines of the program
that call it) it took four minutes. The plan and what the model built from it: [examples/ocr](examples/ocr).

**The checks are the guarantee.** A weak check lets weak work through: asked for a script that counts lines, a 0.8B model wrote `count=3` and passed a check
that only looked for a 3. Try more than one input. To compare what a program prints with a file, use `diff -w -I '^[[:space:]]*$' - FILE`: spaces and
empty lines do not count, on Linux and on a Mac alike (`diff -wB` means that with GNU diff only). It takes `a b` and `ab` for the same; where the
spaces matter, see the stricter form that untildone writes itself when it finds examples such as `note.png` next to `note.txt`: there every
character that the program prints in a line counts, also a space at its end. A step without a check gets one from the model, and the report says so.

**Something of yours has to prove the work.** A check, an example (`orders.csv` and `orders.out`: this goes in, that comes out) or tests of your own.
When only the tests that the model thought up pass, the run ends as `UNPROVEN`, because who understood the task wrongly writes the wrong test for it too.
So it does when that is true of one step that made a program, while other steps have a check of yours: the first line names the step. A later check of
yours that runs this program proves it too.
The report shows the test, and a command that makes it yours when it is right. In a file from `untildone draft` the checks are the model's until you
have read them and taken out the line that says so.

When all is done, untildone spoils the result in a copy, to see whether your checks notice, and warns about those that do not:

```
done: 3/3 steps, 9 turns, model qwen3:1.7b
  [x] 1. Write names.sh that prints only the names from people.csv  attempts 1, turns 3
        WEAK CHECK: `bash names.sh` prints the same when people.csv is empty, so the answer may be written into the program
```

## Everything in one screen

```bash
untildone ui
```

Hand in tasks, put them in order, watch them work, read the log and the files, and say what is wrong with a result (`r`) to have it repaired. Close it whenever you like: the work goes on without it.

## Many tasks, one machine

```bash
untildone queue add TASK.md --dir my-project
```

```bash
untildone queue run --model qwen3:1.7b
```

Tasks run one after the other, so one model in memory is enough. You can add more while it runs (`--first` jumps the line). A task without an answer after an
hour (`--slice`) goes to the back of the line and continues later, so it cannot block the others. `untildone queue` shows the line, and
`untildone queue run --watch` waits for new tasks. `untildone queue move 5 first` makes task 5 the next one, also while the line runs; `last`, `up`, `down`,
`before 3` and `after 3` work the same way. `untildone queue rework 5 "what is wrong"`
puts a task that is over back in line to be repaired. `queue remove 5` takes a task out, and `queue stop` ends the runner.

## Did it work?

The first line of the report is the answer:

| It says | It means |
|---|---|
| `SUCCESS` | every check passed at the end, and a check, an example or a test of yours is among them. A check of yours counts as you wrote it, also a weak one: read the lines below the first one, and look for `WEAK CHECK`, `NOT TESTED` and `the model thought this up` |
| `UNPROVEN` | it was finished, but something is not proven. The line says what, and what to look at yourself |
| `FAILED` | some check does not pass, or the time was over. The report says which step, and what its check said |

Below it stands what was tested, with which input. Where a check compares what the program prints with an example, untildone tries the
finished program again before it says `SUCCESS`: your example five times more, the
example with other input (empty, a line missing, a line twice), and once with an open keyboard, because a program that waits for somebody to type something
stands still in your terminal. With a context of 16384 tokens or more (`--ctx`), the model also thinks up a case for the rules of your task. When the program gets one
wrong, it is repaired, but never at the cost of your own example. In a smaller window the rules cannot be tried, and such a run ends as `UNPROVEN`, also
when the program is right: the report says so, and how to have them tried. All of this is done only where a check compares with an example. When a command
of yours is the only check (`--check "python3 sum.py a.csv | grep -qx 18"`), that command is all that was tried.

It is not right? Say what is wrong, in your own words. The model writes a test for it first, sees it fail, and then repairs the program:

```bash
untildone rework "a name with a space in it is cut off"
```

## What happened?

```bash
untildone status
```

```bash
untildone log
```

`log --full --last 5` shows the last five prompts and replies, word for word. `status`, `log` and `queue` have `--json` for scripts. All of it is in
`.untildone/` in the project folder:

| File | Holds |
|---|---|
| `journal.jsonl` | one line per event: each action, check result, time and tokens, and each time the harness stepped in, with the reason |
| `transcript.jsonl` | every prompt and the exact reply (rotated at 50 MB). It contains the content of your files |
| `original/files/` | your files as they were before the run |
| `set-aside/` | versions of files that were tried and dropped |

The marks in `status` and in the report:

| Mark | The step |
|---|---|
| `[x]` | is done: its check passes |
| `[~]` | was given up with an answer: the check does not pass, or the model's own check was dropped. The best version was kept |
| `[!]` | was given up without an answer |
| `[-]` | needs no work: it was a step of the model's plan for a file of yours that another step is checked against, such as an example |
| `[ ]` | is open |

| Exit code | Meaning |
|---|---|
| 0 | `SUCCESS`: every check passed, all together, at the end |
| 2 | a mistake in the command line (nothing was done), or `FAILED`: the limit of `--hours` or `--attempts` was reached, not finished |
| 3 | it could not run: wrong address, no key, no such model, or it crashed again and again |
| 4 | `UNPROVEN`: finished, but something is not proven. Nothing tested what some step made, only tests that the model thought up passed, no check compares with your example, the finished program broke on other input that the task speaks of, or the rules of the task were not tried. The first line of the report says which |
| 5 | `FAILED`: finished, but the check of some step does not pass. They are listed, and their best version was kept. Also when the model wrote that check and it was dropped because it never passed |
| 130 | interrupted; run again to continue |

## How reliable is your model?

This runs three small example tasks several times and checks the results with commands that the model never sees ([more](docs/BENCH.md)):

```bash
untildone bench init
```

```bash
untildone bench run bench --model qwen3:1.7b
```

Each rule with which untildone corrects a model has a switch, so that its effect can be measured alone
(`UNTILDONE_WITHOUT=both-ways untildone bench run …`, then `untildone bench compare without.jsonl with.jsonl`). [docs/BENCH.md](docs/BENCH.md) lists them.

## Settings

Options that you always give can stand in `~/.config/untildone/config`: the options of `run`, but for those that belong to one command line
(`--check`, `--dir`, `--fresh`, `--dry-run`), and `search`, `search-url`, `no-search` for `plan`:

```
model = qwen3:1.7b
url = http://127.0.0.1:8080/v1
hours = 8
```

To set the address of your model server once, put the `url` line into that file of yours (this one is llama-server's; leave it out with Ollama).
`run`, `rework`, `draft`, `plan`, `queue run`, `bench` and `ui` then use it, unless `--url` or `UNTILDONE_URL` says otherwise.

- `untildone.conf` in a project folder does the same for that project, except for the address, the key, programs to start and the web search of `plan`: a project may come from
  somebody else. An option on the command line comes before the environment (`UNTILDONE_URL`, `UNTILDONE_MODEL`, `UNTILDONE_SEARCH`, `UNTILDONE_SEARCH_URL`), that before both files.
- Without an address from you, it is Ollama's.
- A server that wants a key: `--api-key-file key.txt` (or `-` for stdin). `UNTILDONE_API_KEY` works too, but every program you start can read it.
- With llama-server, add `--cache-ram 0` to the server. Its prompt cache (8 GB by default) grew one 0.8B server to 9 GB until the system killed it.
- On a Mac it keeps the machine awake while it works. The lid of a laptop must stay open.

## How it works

```mermaid
flowchart TD
    S[Supervisor: restarts a dead or frozen worker, and the model server] --> W
    W[Worker: takes the next open step from state.json] --> C{Check passes?}
    C -- yes --> N[Step done] --> W
    C -- no --> A[Fresh conversation with a brief built from facts]
    A --> T[One turn: the reply is forced to be one tool call]
    T --> R[Run it, then run the check]
    R -- passes --> N
    R -- new result --> T
    R -- nothing new for 4 turns, or 8 turns --> A
    W -- no open steps --> F[Run every check again]
    F -- all pass --> D[Exit 0]
    F -- one broke --> W
```

A supervisor watches a worker, and either can be killed at any moment: the state is on disk, and a conversation with the model is disposable. Each reply is
forced to be one action, so the model cannot hesitate. After each action the check runs, so it stops on the turn that finishes the work.
[docs/GUARDRAILS.md](docs/GUARDRAILS.md) lists what goes wrong with small models and what untildone does about each.

## How well does it work?

With a bigger local model, Flint 1.1 (40B, 3-bit) on a Mac mini with 32 GB: **50 of 50 small Python apps worked** in one round on 1 January 2027, each given as a few
sentences with one example and checked by tests that neither the model nor untildone saw. 47 ended as `SUCCESS`, 3 as `UNPROVEN` although they were right, and none said
`SUCCESS` wrongly. Half of them took less than 7 minutes. One run per app; untildone was improved on these same apps before, so expect less on a task of your own.
Bigger projects with several parts do not work reliably yet. With much smaller models:

Twenty small tasks (1 to 11 steps) on a 4-core CPU without a graphics card, one run each. "Really right" is judged by commands that neither the model nor
untildone ever sees.

| | Qwen3 1.7B | LFM2.5 8B (MoE) |
|---|---|---|
| Finished by itself, every step answered | **20/20** | **20/20** |
| Really right | 15/20 | 16/20 |
| Said "done", but was wrong | 4 | 4 |
| ... of these, warned with `WEAK CHECK` | 4 | 4 |

So it reliably finishes, and it is as right as the model and your checks allow. One run per task is little: a difference of one or two says nothing.
The LFM2.5 column was measured with a slightly older version of untildone than the Qwen3 column.
The warnings were tried on these same results afterwards; 6 of the 31 right results got one too, because their checks are loose as well.
Six small apps that untildone was never tuned on (a table aligner, a CSV to JSON converter, log statistics, a Markdown to HTML converter, Roman
numerals with tests and a README, a finder of duplicate files), each given as a few sentences without checks, so the model also has to say how its
work is checked. FrogNano 4B (4-bit) on the same CPU, 10 minutes per app at most, two runs each:

| | FrogNano 4B |
|---|---|
| Ended by itself, no restart needed | **12/12** |
| Really right | 5/12 |
| Said "done", but was wrong | 2 |
| Said itself that it was not done | 5 |

Ten minutes is little on a CPU: the five that were not done had run out of time. Of the two wrong "done", one passed a check that the model
had written itself and that was too easy, the other printed the one example of the task rightly and other pages wrongly. Checks of your own, and more
than one example of what goes in and what comes out, are what prevents that: see [Plan first](#plan-first).

[docs/RESULTS.md](docs/RESULTS.md) has older measurements: against other harnesses, and with the agent and the model server killed all the time.

## Tests

[SPEC.md](SPEC.md) lists what untildone promises, and `tests/spec` tries those promises on the finished program, from the outside. Each test is one way an
unattended agent fails, against a fake model that fails that way; no model is needed. They run on every push, on Linux and macOS.

```bash
go test ./...
```

```bash
python3 tests/spec/run.py
```

A new kind of failure becomes a test first, then a fix. If you find one, [tell us](https://github.com/KakkoiDev/untildone/issues): `untildone log --full`
shows what was said. It contains the content of your files, so look before you paste.
