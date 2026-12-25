# untildone

Keeps a small local model working on a task, unattended, until executable checks pass.

It does not make the model smarter. It makes sure that the model keeps acting, that nothing can hang or loop for ever,
and that "finished" means a command said so. By default there is no time limit: it works until every step is finished or you
stop it (Ctrl-C). With `--hours` it stops at the limit, says "not finished" and shows what is left.

Python 3.9+, standard library only. Works with any OpenAI-compatible server: Ollama, llama-server, LM Studio.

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

Tasks run one after the other, so one model in memory is enough. You can add more while it runs (`--first` jumps the line). A task without an answer
after an hour (`--slice`) goes to the back of the line and later continues where it was, so it cannot block the others.
`untildone queue` shows the line; `untildone queue run --watch` waits for new tasks.

| Exit code | Meaning |
|---|---|
| 0 | every check passed, all together, at the end |
| 2 | only with `--hours` or `--attempts`: the limit was reached, not finished |
| 3 | the harness could not run, or crashed again and again before its first turn |
| 5 | finished: every step was worked on, but the check of some does not pass. They are listed, and their best version was kept |
| 4 | finished, but some step has no check, so only the model says so |
| 130 | interrupted; run again to continue |

**The checks are the guarantee.** A weak check lets weak work through: asked for a script that counts lines, a 0.8B model
wrote `count=3` and passed a check that only looked for a 3. Try more than one input, or check how it was done.

**When is a step finished?** When its check passes. If it still does not after 30 tries (`--effort`; a turn
is a try, and so is another version of a file) and the model has
produced something, the best version is kept, reported as not passing, and the work moves on. Without any result the
harness keeps going. With `--strict` it never moves on before the check passes, which can take for ever. Without checks the model proposes its own; one
that already passes, never ends or cannot run is rejected, and the report marks the rest as "the model wrote this check".

**On a Mac** it keeps the machine awake while it works (`caffeinate`; not yet tried on a real Mac). The lid of a laptop must stay open.

**With llama-server, add `--cache-ram 0`.** Its prompt cache (8 GB by default) grew one 0.8B server to 9 GB of memory
until the system killed it. Without that cache the same server stayed flat for 88 minutes.

**The model runs shell commands without asking.** There is no sandbox here. Use a container or VM, or pass one with
`--shell-prefix`. File tools stay inside the workspace; shell commands do not.
The files as they were before the run stay in `.untildone/original/files`, and the report names those that were changed.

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
| Works on the wrong file | When the check says which file lacks what, only that file can be written. A file that must be gone can only be removed, not rewritten |
| Tries the same way again | Attempts take turns: the files the step names, a shell command only, then anything. When a file fails the old way, other versions of it are drawn and the check chooses |
| Loses good work | How far the check got is measured. The version that got farthest is kept, and the next attempt starts from it. Finished steps that a later step breaks are restored |
| Starts on a later step | Only finished steps and the current one are shown |
| Cannot read the failure | A failed `assert` also shows the actual value and what differs; a silent `grep` or `test` is explained in words |
| Repeats text for ever | Detected while it streams; the connection is cut |
| Thinks and does not act | Each reply is constrained to one tool call by a JSON schema. Thinking is off by default. When on (`--think`), llama-server ends the thought at the limit and the model must answer; with other servers the turn is cut, and the limit doubles each time so that a slow thinker still gets to act. `done` is not offered when there is a check, and `note` only after progress |
| Model or server stalls | Limits on the first token, on silence and on the whole reply. The server is restarted when it dies or keeps failing (`--server-cmd`) |
| Worker crashes or freezes, the terminal is closed | It promises when it will next show life. A broken promise means kill and replace; the new one continues from `state.json` |
| A command hangs | No stdin, a time limit, and the whole process group is killed |
| Broken tool calls | The schema prevents most. File content and reasoning are asked for as plain text outside the JSON, where a quote cannot cut them off. Otherwise the parser accepts the usual other shapes, and keeps the complete lines of a file that was cut off |
| Long context | Messages only grow, so the server's cache stays valid. When full, they are rebuilt from facts: goal, step, check output, notes, changed files, one line per action, latest turns. No model call |
| Stops too early | Only the check ends a step. All checks run again at the end, and a step that broke is reopened |
| Never stops | The check runs after every change, so it stops on the turn that finishes the work |
| Edits the test to pass | Test files used by a check are restored before it runs (`--protect` for others) |
| One impossible step | After 30 tries its best version is kept and the work moves on. After 16 turns without getting farther it starts again from the original files |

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
python3 -m unittest discover -s tests
```

Each test is one way an unattended agent fails, run against a fake model that fails that way.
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

Running now: tasks that untildone has never seen, against pi and [CLU](https://github.com/Continuous-Learning-Utility/clu)
with the same time limit. Next: runs where the agent and the model server are killed on purpose. Not tested: Ollama, a real
Mac, tasks that take a whole night.
