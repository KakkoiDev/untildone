# untildone

[![tests](https://github.com/KakkoiDev/untildone/actions/workflows/tests.yml/badge.svg)](https://github.com/KakkoiDev/untildone/actions/workflows/tests.yml)

Keeps a small local model working on a task, unattended, until it is finished. For anyone, on their own machine.

It is not as smart as a large cloud model, and it does not make a small model smarter. It gets the most out of the model you have:

- **Reliable.** Whatever the model, the model server or the machine does (loop, stall, hesitate, crash), the run goes on and ends by
  itself. Every step is either done or given up, never silently dropped.
- **Honest.** "Done" means that a command said so, not the model. What was not checked, or does not pass, is reported as such.
- **Auditable.** Every prompt, reply, action and rescue is in plain files in your project folder, and your original files are kept.
- **Local.** untildone sends nothing anywhere, except the prompts to the model server that you choose. (There is no sandbox: a command
  that the model runs can still use the network.)
- **Simple.** Python and nothing else. Small enough to read in an afternoon.

By default there is no time limit; Ctrl-C stops it, and the same command goes on later. With `--hours` it stops at the limit, says
"not finished" and shows what is left.

Python 3.9+, standard library only. Works with any OpenAI-compatible server: Ollama, llama-server, LM Studio.

## Try the new version

This branch holds the next version: one program in Go, with a screen, and no Python needed. It is not finished; the version of the
main branch is the tested one. You need [Go](https://go.dev/dl/) 1.26 or newer (`brew install go`) and a model server such as Ollama.

```bash
go install github.com/KakkoiDev/untildone/cmd/untildone@next
```

```bash
untildone ui
```

How reliable is your model? This runs three small example tasks several times and checks the results with commands that the model
never sees ([more](docs/BENCH.md)):

```bash
untildone bench init && untildone bench run bench --model qwen3:1.7b
```

If the shell does not find it, call it by its place: `$(go env GOPATH)/bin/untildone ui`. It uses the same files as the Python version,
and has the same name: when both are installed, `which untildone` shows the one you get.

Options that you always give can stand in a file, `~/.config/untildone/config`, for every option of `run`:

```
model = qwen3:1.7b
hours = 8
```

`untildone.conf` in a project folder does the same for that project, except for the address, the key and programs to start: a
project may come from somebody else. An option on the command line comes before the environment, that before both files.

A server that wants a key: `--api-key-file key.txt` (or `-` for stdin). `UNTILDONE_API_KEY` works too, but every program you start can read it.

`untildone run TASK.md --dry-run` shows what would be done. `status`, `log` and `queue` have `--json` for scripts; the form is in [SPEC.md](SPEC.md).

Update: the same `go install` line again. Remove: the program is one file.

```bash
rm "$(go env GOPATH)/bin/untildone"
```

What it wrote stays until you delete it: `.untildone/` in each project folder, the queue in `~/.untildone/` (the Python version uses these
two as well), your settings in `~/.config/untildone/`, and what a stopped bench keeps, in `~/.cache/untildone/` (on a Mac `~/Library/Caches/untildone/`).

## Install

You need Python 3.9 or newer, `bash` and `git`. macOS and Linux; on Windows use WSL. There are no other dependencies.

1. Get a model server. With [Ollama](https://ollama.com) installed and running:

   ```bash
   ollama pull qwen3:1.7b
   ```

2. Install untildone:

   ```bash
   pipx install git+https://github.com/KakkoiDev/untildone
   ```

   Without pipx, `uv tool install` or `pip install` with the same address does the same. Homebrew's Python refuses plain
   `pip install`; use one of the other two there.

3. Try it in an empty folder. `draft` writes a sample `TASK.md`, `check` tries its checks, `run` does the work:

   ```bash
   mkdir try-untildone && cd try-untildone
   ```

   ```bash
   untildone draft
   ```

   ```bash
   untildone check
   ```

   ```bash
   untildone run TASK.md --model qwen3:1.7b
   ```

If the shell does not find `untildone` afterwards, run `pipx ensurepath` and open a new terminal.

Update:

```bash
pipx install --force git+https://github.com/KakkoiDev/untildone
```

Remove: `pipx uninstall untildone`.

To change the code:

```bash
git clone https://github.com/KakkoiDev/untildone && cd untildone
```

```bash
python3 -m venv .venv && .venv/bin/pip install -e .
```

## Use

```bash
untildone run TASK.md --model qwen3:1.7b
```

The address is Ollama's unless you give `--url` (llama-server: `http://127.0.0.1:8080/v1`). `UNTILDONE_URL` and
`UNTILDONE_MODEL` set both for good.

`TASK.md` holds the goal, and steps with a check each:

```markdown
# Write a calculator module

## Steps
- [ ] Write calc.py with the functions add, sub and mul
  check: `python3 test_calc.py`
- [ ] Write main.py that prints add(20, 22)
  check: `python3 main.py | grep -q 42`
```

A step can have more than one `check:` line; all of them must pass. `- [ ]` items are steps wherever they are in the file, and a list
with checks is one even without the heading. A step that you tick (`- [x]`) before the task begins counts as done if it has no check; with a check,
the check decides. `untildone check` shows what was understood.

One goal, one check: `untildone run "make hello.txt" --check "grep -q hello hello.txt"`.
Continue after an interruption or a reboot: `untildone run`. Progress: `untildone status`.

### Help with TASK.md

```bash
untildone draft "Write a script that sums sales.csv, and a README"
```

The model writes a `TASK.md` with steps and checks for you to edit. Without a goal you get a template.

```bash
untildone check
```

This tries every check without doing the work, and reports those that already pass, cannot run, never end or change files.

### Many tasks, one machine

```bash
untildone queue add TASK.md --dir my-project
```

```bash
untildone queue run --url http://127.0.0.1:11434/v1 --model qwen3:1.7b
```

Tasks run one after the other, so one model in memory is enough. You can add more while it runs (`--first` jumps the line).
A queued task works in the folder of its `TASK.md` unless you give `--dir`; `untildone run other/TASK.md` works in the current folder unless you give `--dir`.
A task without an answer
after an hour (`--slice`) goes to the back of the line and later continues where it was, so it cannot block the others.
A task that cannot run, or stops before its time, is given up after three times. `untildone queue` shows the line; `untildone queue run --watch` waits for new tasks.

| Exit code | Meaning |
|---|---|
| 0 | every check passed, all together, at the end |
| 2 | only with `--hours` or `--attempts`: the limit was reached, not finished |
| 3 | the harness could not run (wrong address, no key, no such model), or crashed again and again before its first turn |
| 5 | finished: every step was worked on, but the check of some does not pass. They are listed, and their best version was kept |
| 4 | finished, but for some step nobody checked the content: only that the file is there (or gone), or not even that |
| 130 | interrupted; run again to continue |

**The checks are the guarantee.** A weak check lets weak work through: asked for a script that counts lines, a 0.8B model
wrote `count=3` and passed a check that only looked for a 3. Try more than one input, or check how it was done.

**When is a step finished?** When its check passes. If it still does not after 30 tries (`--effort`; a turn
is a try, and so is another version of a file) and the model has
produced something, the best version is kept, reported as not passing (`[~]`), and the work moves on. A step without any
result gets 90 tries, is reported as given up (`[!]`), and the work moves on too. So every run ends by itself. With
`--strict` it never moves on before the check passes, which can take for ever.

**Steps without a check.** The model proposes one. It is rejected if it already passes, never ends, cannot run, or wants a file
gone that the step does not ask to remove. A file or new folder that the step plainly says to make must exist in any case, and one that it says to delete must be gone. If the
model's own check fails for a whole round, only that remains. The report says which it was: "the model wrote this check",
"checked only that the file or folder is there, or gone", or "only the model's word". Such checks are weak: write your own where the result matters.

**On a Mac** it keeps the machine awake while it works (`caffeinate`; not yet tried on a real Mac). The lid of a laptop must stay open.

**With llama-server, add `--cache-ram 0`.** Its prompt cache (8 GB by default) grew one 0.8B server to 9 GB of memory
until the system killed it. Without that cache the same server stayed flat for 88 minutes.

**The model runs shell commands without asking.** There is no sandbox here. Use a container or VM, or pass one with
`--shell-prefix`. File tools stay inside the workspace; shell commands do not.
The files as they were before the run stay in `.untildone/original/files`, and the report names those that were changed. A line
with `LOST?` names a file of whose content most is nowhere in the folder any more although no step said so, and where its copy is.
Not copied: what goes beyond 200 MB or 20,000 files in all (the report warns when such a large file was changed), and folders
like `node_modules`, `venv`, `build` and `dist`.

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

The harness owns the state; a conversation is disposable. This is the "durable controller, disposable conversations"
direction from agentbox's reliability review.

| Problem | What stops it |
|---|---|
| Repeats an action | Same call with no file change since: refused with the earlier result, and the tool is removed from the next turn |
| Goes round in circles | Progress is a workspace state or check output never seen before. Four turns without any: a fresh conversation, warmer sampling, and a list of what failed |
| Works on the wrong file | When the check says which file lacks what, only that file can be written, or one line added to it. For a file that must be gone there is a `delete` tool, which moves it to `set-aside/` |
| "Moves" a picture by writing a new file with that name and deleting the real one | There is a `move` tool. What a step moves, renames or copies is compared with the file from the start of the step; when it is something else, the real one is put back and the step goes on. "Move a.txt to b.txt and add a line": the old text must still be there |
| Copies its prompt into the file | The file is first tried as it is, because copying can be the job. When the check refuses it, it is tried without the copied part |
| Its files break the harness | A `json.py` in the project folder is not what the worker imports. Pipes, sockets, unreadable files and names that are not UTF-8 are passed over |
| A command deletes or changes `.untildone` (`git clean -fdx`, `sed -i` on every file) | The folder is made again. The supervisor holds a second copy of your original files and of the tests, out of reach, and puts it back |
| Tries the same way again | Attempts take turns: the files the step names, a shell command only, then anything. When a file fails the old way, other versions of it are drawn and the check chooses |
| Loses good work | How far the check got is measured. The version that got farthest is kept, and the next attempt starts from it. Finished steps that a later step breaks are restored |
| Starts on a later step | Only finished steps and the current one are shown |
| Cannot read the failure | A failed `assert` also shows the actual value and what differs; a silent `grep` or `test` is explained in words |
| Repeats text for ever | Detected while it streams; the connection is cut |
| Thinks and does not act | Each reply is constrained to one tool call by a JSON schema. Thinking is off by default. When on (`--think`), llama-server ends the thought at the limit and the model must answer; with other servers the turn is cut, and the limit doubles each time so that a slow thinker still gets to act. `done` is not offered when there is a check, and `note` only after progress |
| Model or server stalls | Limits on the first token, on silence and on the whole reply. They double for a server that is only slow, and a long reply goes on where it was cut. The server is restarted when it dies or keeps failing (`--server-cmd`) |
| The server does not take the request | An unknown field, a schema or a system message it refuses is left out. A context window that is smaller than expected is learned from the refusal |
| The server answers, but fails every request | That uses up no tries: the harness waits, up to 5 minutes at a time, and `status` says why |
| Worker crashes or freezes, the terminal is closed | It promises when it will next show life. A broken promise means kill and replace; the new one continues from `state.json` |
| One step or request breaks it every time | A request that fails 8 times on a server that still does the smallest one counts as an empty reply, so the next one differs. A step on which the worker crashes 8 times in a row is given up. An error inside the harness costs one attempt |
| Killed before any attempt ends | Tries are counted before the work, not after it, for steps, plans and proposed checks alike |
| A crash in the middle of a reply | The text is saved while it arrives; the next worker continues it instead of starting again |
| A command hangs | No stdin, a time limit, and the whole process group is killed; on Linux also a daemon that has left the group |
| A command runs away | Stopped when it has more than 300 processes (a script that starts itself) or half of the memory, and no file it writes may pass 5 GB |
| The machine is full | If no program can be started, it waits and tries again |
| Broken tool calls | The schema prevents most. File content and reasoning are asked for as plain text outside the JSON, where a quote cannot cut them off. Otherwise the parser accepts the usual other shapes, and keeps the complete lines of a file that was cut off |
| Long context | Messages only grow, so the server's cache stays valid. When full, they are rebuilt from facts: goal, step, check output, notes, changed files, one line per action, latest turns. No model call |
| Stops too early | Only the check ends a step. All checks run again at the end, and a step that broke is reopened |
| Never stops | The check runs after every change, so it stops on the turn that finishes the work |
| Edits the test to pass | Test files used by a check are restored before it runs, also after a crash (`--protect` for others) |
| One impossible step | After 30 tries its best version is kept and the work moves on; without any result, after 90. After 16 turns without getting farther it starts again from the original files |

## Logs

Everything stays in `.untildone/` in the project folder:

| File | Holds |
|---|---|
| `journal.jsonl` | one line per event: each action, check result, time and tokens, and each time the harness stepped in, with the reason |
| `transcript.jsonl` | every prompt and the exact reply (rotated at 50 MB). It contains the content of your files |
| `set-aside/` | versions of files that were tried and dropped |

`untildone log` shows the journal, `untildone log --full --last 5` the last five exchanges. A new kind of failure becomes a
test: put the reply that caused it into a script for `tests/bad_model.py`, then fix the harness.

## Tests

```bash
python3 tests/run.py
```

`SPEC.md` says what untildone promises, without a word about the language it is written in. `tests/spec` tries those promises on any program
(`UNTILDONE_BIN=/path/to/untildone python3 tests/spec/run.py`), and `tests/cases` holds the rules as tables, so that it can be rewritten safely.

Each test is one way an unattended agent fails, run against a fake model that fails that way; no model is needed. Every failure seen in
a real run becomes one. They run on every push, on Linux and macOS, with the oldest and the newest Python (`.github/workflows/tests.yml`).
`experiments/` compares it with stock pi on real models (`compare.py`) and breaks a real run on purpose (`chaos.py`).

## Results so far

Five small tasks (2 to 4 steps), Qwen3.5-0.8B and Qwen3-1.7B on a 4-core CPU, two runs each: 20 runs.

| Commit `7c0f3d0`, no time limit | Qwen3-1.7B | Qwen3.5-0.8B | Both |
|---|---|---|---|
| Finished by itself, every step answered | **10/10** | **10/10** | **20/20** |
| Every check passing | 10/10 | 8/10 | 18/20 |
| Steps with a passing check | 28/28 | 26/28 | 54/56 |
| Needed the harness to step in | 0/10 | 7/10 | 7/20 |
| Median time (longest) | 1 min (5 min) | 3 min (21 min) | 67 s |

The 1.7B model needed no help on these tasks. The 0.8B model did: it failed one step in two of its runs (`greet`, `rename`).
After 30 turns its best version was kept, and the report says that the check does not pass. The harness was improved on these
same five tasks, so this shows that it finishes, not how it does on new work.

The first version, with 4 minutes per run, against [pi](https://pi.dev) on the same tasks:

| Every check passing | Qwen3-1.7B | Qwen3.5-0.8B | Both | Ended as if finished, with work left |
|---|---|---|---|---|
| stock pi | 1/10 | 1/10 | 2/20 | 15 |
| pi restarted in a loop | 3/10 | 3/10 | 6/20 | 0 |
| untildone, first version | 7/10 | 7/10 | 14/20 | 0 |

One of these tasks (`config`) then had two checks that contradicted each other, for all three; it has been corrected since.

### Against pi and CLU, on tasks it had never seen

Five other tasks (`words`, `cart`, `backup`, `page`, `fizz`), written before untildone was run on them. Two runs each, at most
10 minutes per run, the same model server for everyone: 100 runs, untildone at commit `ff4fe53`,
[CLU](https://github.com/Continuous-Learning-Utility/clu) at `c4132ce`.

| Qwen3-1.7B | Every check passing | Said it was finished, but checks fail | Hit the 10 minutes | Median time |
|---|---|---|---|---|
| **untildone** | **10/10** | 0 | 0 | 36 s |
| pi in a loop | 8/10 | 0 | 3 | 136 s |
| CLU in a loop | 4/10 | 0 | 6 | 600 s |
| pi | 4/10 | 6 | 0 | 80 s |
| CLU | 2/10 | 6 | 0 | 126 s |

| Qwen3.5-0.8B | Every check passing | Said it was finished, but checks fail | Hit the 10 minutes | Median time |
|---|---|---|---|---|
| pi in a loop | **8/10** | 0 | 2 | 289 s |
| **untildone** | 5/10 | 0 | 5 | 560 s |
| CLU in a loop | 3/10 | 0 | 7 | 600 s |
| CLU | 2/10 | 8 | 0 | 114 s |
| pi | 1/10 | 9 | 0 | 89 s |

- With the 1.7B model untildone did best and was fastest. **With the 0.8B model it lost to pi in a loop.** In all five
  misses the time ran out before untildone moved on. In three of them the model kept rewriting the wrong file; in two it
  kept making mistakes in the right one. It never said that it was finished.
- "In a loop" is not how pi and CLU work by themselves: the test script starts them again until the checks of the task pass.
- The runs were not sealed off from each other. In 4 of the 100, all pi's, the model looked into the folder of another run; one
  of those four passed (`cart` with the 0.8B, pi in a loop). `compare.py --hide` now gives every run a file system view of its own.
- Ten runs per cell are few: a difference of one or two says nothing.

### When things break on purpose

Twenty tasks per model, untildone at commit `5cc545a`, no time limit. Three of ten replies were broken (dropped, cut, silent, repeated, prose,
error 500), the agent was killed every 20 seconds and the model server every 40 seconds, until the task ended.

| | Qwen3-1.7B | Qwen3.5-0.8B |
|---|---|---|
| Finished by itself, every step answered | **20/20** | **20/20** |
| Every check passing | 16/20 | 13/20 |
| Agent killed | 294 times | 674 times |
| Model server killed | 145 times | 328 times |
| Median time (longest) | 2 min (26 min) | 9 min (48 min) |

Not tested: a real Mac, tasks that take a whole night. The rows are in `experiments/results/`; `experiments/summary.py` makes the tables of the
comparison, `experiments/chaos.py` breaks things.
