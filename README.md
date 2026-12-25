# untildone

Keeps a small local model working on a task, unattended, until executable checks pass.

It does not make the model smarter. It makes sure that the model keeps acting, that nothing can hang or loop for ever,
and that "finished" means a command said so. If the time runs out first, it says "not finished" and shows what is left.

Python 3.9+, standard library only. Works with any OpenAI-compatible server: Ollama, llama-server, LM Studio.

## Use

```bash
pip install -e .
```

```bash
untildone run TASK.md --url http://127.0.0.1:11434/v1 --model qwen3:1.7b
```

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

| Exit code | Meaning |
|---|---|
| 0 | every check passed, all together, at the end |
| 2 | out of time (`--hours`) or attempts (`--attempts`): not finished |
| 3 | the harness could not run |
| 4 | finished, but some step has no check, so only the model says so |
| 130 | interrupted; run again to continue |

**The checks are the guarantee.** A weak check lets weak work through. Without checks the model proposes its own; one
that already passes, never ends or cannot run is rejected, and the report marks the rest as "the model wrote this check".

**The model runs shell commands without asking.** There is no sandbox here. Use a container or VM, or pass one with
`--shell-prefix`. File tools stay inside the workspace; shell commands do not.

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
    R -- nothing new for 7 turns, or 24 turns --> A
    W -- no open steps --> F[Run every check again]
    F -- all pass --> D[Exit 0]
    F -- one broke --> W
```

The harness owns the state; a conversation is disposable. This is the "durable controller, disposable conversations"
direction from agentbox's reliability review.

| Problem | What stops it |
|---|---|
| Repeats an action | Same call with no file change since: refused with the earlier result, and the tool is removed from the next turn |
| Goes round in circles | Progress is a workspace state or check output never seen before. Seven turns without any: a fresh conversation, warmer sampling, and a list of what failed |
| Repeats text for ever | Detected while it streams; the connection is cut |
| Thinks and does not act | Each reply is constrained to one tool call by a JSON schema. Thinking is off by default, and capped when on. `done` is not offered when there is a check, and `note` only after progress |
| Model or server stalls | Limits on the first token, on silence and on the whole reply. The server is restarted when it dies or keeps failing (`--server-cmd`) |
| Worker crashes or freezes, the terminal is closed | It promises when it will next show life. A broken promise means kill and replace; the new one continues from `state.json` |
| A command hangs | No stdin, a time limit, and the whole process group is killed |
| Broken tool calls | The schema prevents most. Otherwise the parser accepts the usual other shapes, and keeps the complete lines of a file that was cut off |
| Long context | Messages only grow, so the server's cache stays valid. When full, they are rebuilt from facts: goal, step, check output, notes, changed files, one line per action, latest turns. No model call |
| Stops too early | Only the check ends a step. All checks run again at the end, and a step that broke is reopened |
| Never stops | The check runs after every change, so it stops on the turn that finishes the work |
| Edits the test to pass | Test files used by a check are restored before it runs (`--protect` for others) |
| One impossible step | After 30 turns the other steps get their turn. After 16 turns without success it starts again from the original files |

Everything that happened is in `.untildone/journal.jsonl`.

## Tests

```bash
python3 -m unittest discover -s tests
```

Each test is one way an unattended agent fails, run against a fake model that fails that way.
`experiments/` compares it with stock pi on real models (`compare.py`) and breaks a real run on purpose (`chaos.py`).
Results: [RESULTS.md](RESULTS.md).
