# For agents and people who work on untildone

Read this first. It says what the project is for, how the repository is laid out, how a change is made, and what not to do.
Then read [docs/HANDOFF.md](docs/HANDOFF.md) (what the last agent left, and what is next), [docs/STATUS.md](docs/STATUS.md) (where we are), [docs/ROADMAP.md](docs/ROADMAP.md) (what comes next) and
[docs/AGENT-GUIDE.md](docs/AGENT-GUIDE.md) (how to use untildone and read its results) and
[docs/EXPERIMENTS.md](docs/EXPERIMENTS.md) (everything that was tried, with the failures; [docs/LEDGER.md](docs/LEDGER.md) is its index, one line per experiment, made by `python3 docs/ledger.py`).

## What untildone is

A harness for small local language models (0.8B to 8B, on a CPU if need be). You give it a task; it keeps the model working, unattended,
until the task is finished, and then it stops and says honestly how it ended.

The one promise: **a run ends by itself, and its report is true.** How good the work is depends on the model and on the checks. That the
run ends, and that "done" is only said when the checks pass, is the job of the harness.

What it must do, in the owner's words: stop loops and make the agent continue; restart agents after they stall; make the agent act
(small models think and hesitate); compact long context cheaply; use tools reliably; stop when the task is complete.

## Principles (decisions of the project owner; do not undo them without asking)

1. **Finishing comes before quality.** A run that ends with "this step was given up, here is the best version" is a success of the
   harness. A run that hangs, loops or crashes is a failure of the harness, whatever the model did.
2. **Honest ends.** Never report "done" for work that no check has proven. A weak check is said to be weak. A false "done" is the
   worst result there is, worse than "not done".
3. **Local, auditable, for anyone.** Everything a run did is in files in `.untildone/` in the project folder. No service, no account.
4. **Small models and slow machines are the target.** A fix that needs a bigger model or a longer context is no fix.
5. **Understand the structure; do not overfit.** A rule must come from a cause that would also occur in other tasks. A rule that
   only makes one test app pass is refused. The test apps are trials, not the goal.
6. **One change at a time.** Each rule has a switch and is measured alone (see "How a change is made"). Five rules were once added
   between two measurements and nobody could say which helped.
7. **One Go binary for the whole stack.** A Python TUI was too slow on a low-end machine. The terminal UI (Bubble Tea) comes first
   and must be solid; a web front end comes later, with htmx 4 and Basecoat CSS.
8. **The command line follows [clig.dev](https://clig.dev)** ([docs/CLIG.md](docs/CLIG.md)).
9. **The engine must be replaceable.** [SPEC.md](SPEC.md) is the contract and `tests/spec` tests it from the outside, against the
   finished program. That is what would let the engine be rewritten in Rust, Blood or anything else: the same tests must pass.

## The product, as the owner sees it

Open the console and go through steps: **plan** (state the problem, find solutions, choose an implementation, write the tests and have
the person confirm them; go back when something is not feasible), then **implement** (autonomous, for hours or days), then **verify**
(bench the result). Several projects wait in a **queue** that can be reordered, paused and added to while it runs. The person who is
not technical should still get engineering discipline: tests first, checks that prove the work, an honest report.

Today: `untildone plan`, `untildone draft`, `untildone check`, `untildone run`, `untildone rework`, `untildone queue ...`, `untildone bench ...`, `untildone status|log`, and the TUI (`untildone ui`).

## Layout

| Path | What is there |
|---|---|
| `cmd/untildone` | `main`, nothing else |
| `internal/cli` | commands, flags, help, the queue runner, output for people and for programs (`--json`) |
| `internal/supervisor` | starts the worker, restarts it when it dies or freezes, restarts the model server, holds the time limit |
| `internal/worker` | the loop: plan, attempt, turn, checks, rules. Most rules live here. `without.go` lists the rule switches |
| `internal/task` | `TASK.md`, the state (`state.json`), steps, the queue file |
| `internal/workspace` | the project folder: files, running commands and checks with limits |
| `internal/actions` | the tools the model may call, and the JSON schema that forces one tool call per reply |
| `internal/llm` | the client for an OpenAI-compatible server (llama.cpp, Ollama, LM Studio) |
| `internal/guard` | words from outside that try to command the model: made harmless or left out (P714) |
| `internal/plan` | plan mode (`untildone plan`): the talk that ends in a `TASK.md` with tests the person confirmed |
| `internal/search` | web search for plan mode: five search engines at once, in one list ([docs/SEARCH.md](docs/SEARCH.md)) |
| `internal/bench` | `untildone bench`: cases, runs, hidden checks, results |
| `internal/py`, `internal/proc`, `internal/tables`, `internal/meant` | helpers (regular expressions as in the first Python version, processes, tables, "did you mean") |
| `tui/` | the terminal UI (Bubble Tea), with its own tests (`tui/e2e`) |
| `tests/spec` | **the contract tests**: Python, drive the built binary against a fake model server, one promise of SPEC.md each |
| `tests/spec/test_verdicts.py` | the behaviour that all is for, as a table of kinds of programs: a right one is `SUCCESS`, a wrong one never, `rework` repairs it. A new kind of task is one more entry; add one when a kind was judged wrongly |
| `tests/run.py`, `tests/fuzz.py` | older outside tests, and random runs with kills |
| `bench/overthinking.py` | how much a model thinks and looks and how little it does, from the records of a run, without a model ([docs/DOUBT.md](docs/DOUBT.md)) |
| `bench/cases` | bench cases that ship with the repository |
| `bench/cases-apps` | six small apps with hidden checks, for whole runs with a real model (the numbers in `docs/EXPERIMENTS.md`) |
| `bench/cases-blood` | the same six, to be written in Blood (branch `blood`) |
| `bench/cases-new` | a landing page and a weather app in Blood |
| `bench/cases-projects` | four bigger projects in Python with several files each: the books of a shop, a website builder, an interpreter, a library in SQLite. Never train on them either |
| `bench/cases-parts` | the four of `cases-projects` cut into 6 to 9 steps, each with an example of its own (this goes in, that comes out), as a person would confirm them in plan mode; `shop`, `site` and `lang` are made by its `make.py`. The hidden checks are the same. Never train on them |
| `bench/cases-short` | one project of four steps and several files, small enough to compare groups of rules on it in minutes. Two rules of its task are not shown in its examples. Never train on it |
| `bench/cases-validate` | four more projects like those, made after the rules for bigger projects and before they were run once: a spreadsheet, a backup, a build tool, a web service. They tell whether a rule holds for work that it was not made from: do not look into their runs to make a rule and then count them again |
| `bench/cases-stars` | 50 small apps, one for each of the most starred kinds of project on GitHub; made by its `make.py`. Never train on any case, and never write a rule or a card for one |
| `docs/BLOOD-LANGUAGE.md`, `docs/blood-trials/` | a reference of the Blood language and repository, and the small programs that proved its claims (branch `blood`) |
| `train/` | training data and scripts that teach a model Blood on a Mac (branch `blood`; `train/README.md`) |
| `docs/AGENT-GUIDE.md` | for agents: write a task that can be proven, run it, read the verdict, have it repaired, bench it |
| `docs/HANDOFF.md` | **for the agent that takes the work over**: what was tried on 2 and 3 January 2027, what worked, what failed, what is next with the commands, what waits for the owner |
| `docs/thinking/` | three studies of why a 40B model thinks long and what a server can do about it: the records of 73 projects, published work, the llama.cpp server |
| `bench/measure/` | the scripts that made the numbers of January 2027, as they were used on the owner's Mac |
| `docs/HANDOFF-REVIEW.md` | for an agent that checks untildone independently: where the bugs are likely, which tests not to trust, what to hand back |
| `docs/DESIGN-REVIEW.md` | what a reader without any history found sound and unsound in the design (2027-01-01) |
| `docs/SUCCESSES-AND-FAILURES.md` | the short version of all experiments: what worked, what failed, what we did wrong |
| `docs/SWARM-REPORT.md` | what the swarms of agents fixed on 1 and 2 January 2027, and what they left behind |
| `docs/RULE-GROUPS.md` | the 13 groups of rules, how they are measured and fused, and where rules repeat or contradict each other |
| `docs/PYTHON-OR-BLOOD.md`, `docs/DOUBT.md` | which language to choose, with the numbers; the recipe against useless doubt in a model |
| `docs/` | BENCH, GUARDRAILS, CLIG, SEARCH, RESULTS, STATUS, ROADMAP, EXPERIMENTS, LEDGER (index of the experiments), SPEED (the model speed-up, with its failures) |

Branches: `main` is the Go version since 1 January 2027, when a round of the 50 small apps passed without a false `SUCCESS`; it gets what has been
tested. **`blood` is where all work happens**: the same, and what is new, with support for the Blood programming language ([docs/BLOOD.md](docs/BLOOD.md)).
`next` is an older state of the Go version. The first version, written in Python, is in the history of `main`, up to `7c73fa8`.
`go-engine`, `tui`, `mac-try` are old working branches.

## Build and test

```bash
go build -o untildone ./cmd/untildone
```

On the owner's Mac `~/.local/bin/untildone` is a link to that file, so `untildone` in any folder is the last build of this repository.
Build it after every commit. Elsewhere, once: `ln -s "$PWD/untildone" ~/.local/bin/untildone`.

```bash
go test ./internal/... -count=1
```

The contract tests need a build with short waits and low limits:

```bash
go build -ldflags "-X github.com/KakkoiDev/untildone/internal/cli.forTests=yes" -o /tmp/untildone-test ./cmd/untildone
```

```bash
cd tests/spec && UNTILDONE_BIN=/tmp/untildone-test python3 run.py
```

`python3 run.py Queue Line Plan` runs only those test classes. The whole suite takes several minutes; 1258 tests passed, none failed and 7 were skipped at `96a4f5af` on the Mac. `PART=1/2` and `PART=2/2` run half of it each.
CI (`.github/workflows/go.yml`, `tui.yml`) runs build, vet, gofmt, `go test -race`, the outside tests, the contract and the random
runs, on Linux and macOS, on every push.

Recorded scenes: `go test ./internal/worker -run TestRecorded` replays whole runs against recorded model replies and compares every
prompt. When a rule changes a prompt on purpose: first check that with the new rule switched off the old recording still matches,
then record again with `-record`.

## How a change is made (the improvement loop)

1. **Measure with a real model.** `untildone bench run CASES --model NAME --runs N --hours H --url URL --out FILE`
   ([docs/BENCH.md](docs/BENCH.md)). The hidden check of a case is never shown to the model or to the harness.
2. **Find one failure and read its journal** (`.untildone/journal.jsonl`, `untildone log --full`). Ask what the harness did, not what
   the model did. Sort the failure: false "done", ran out of time, hung, looped, crashed, wrong report.
3. **Find the root cause.** It must be a cause that other tasks would also hit. Write it down in one sentence.
4. **Fix it as a rule with its own switch**: a name in `Rules` in `internal/worker/without.go`, `if ruleOff("name")` around the old
   behaviour. Add a Go test, a contract test in `tests/spec` with `@proves("Pnnn")`, and the promise `Pnnn` in SPEC.md.
5. **Measure that rule alone**: the same cases, the same model, the same limits, once with `UNTILDONE_WITHOUT=name` and once without.
   Report both numbers. One run per case says little; say so.
6. **Commit** it as one commit. The title is a sentence that states the promise ("No command and no check outlasts the run").
   Keep or drop the rule by the measurement, and write the result into docs/EXPERIMENTS.md, also when it failed. Then run `python3 docs/ledger.py`.

## Things that are easy to get wrong

- **A model-written check is not a proof.** The harness records who wrote a check (`check_from`) and says so in the report.
- **Do not make a check looser to make a run pass.** Forgiving white space in a comparison caused 9 false "done" out of 9 (rule `exact-ends`).
- **Time limits must hold everywhere.** A check had 300 s of its own and a run overran its limit by 143 s. Every command and check now
  ends at the run's limit (`internal/workspace/run.go`).
- **Do not ask the model for a fact when a program can print it.** Asked for the content of a statistics file, the model typed
  numbers instead of running its program (rule `typed-only`).
- **Random names hide loops.** Temporary file names differ on every turn; compare what was done without them (`unsteady` in `rules.go`).
- **Prompts are part of the contract.** Their texts are in the appendix of SPEC.md and in the recorded scenes.
- **Model servers hang.** The supervisor restarts them; never wait on a server without a limit.
- **Commands are confined to the project folder** (`internal/workspace/confine.go`), but the folders for temporary files are open to them, and
  every test has its project there. A test that must see a write refused needs a folder of its own elsewhere, as `tests/spec/test_confined.py` has.
- **On a small machine run one model server at a time**, and do not run the Go tests at full speed next to a measurement (`nice`).
- The model named FrogNano / nanofrog in older notes is written `frognano-4b` in results and file names.

## A model server for measuring

llama.cpp, one slot, the context the target machines can afford:

```bash
llama-server -m MODEL.gguf --alias NAME --port 8152 -t 4 -c 8192 -np 1 --jinja --cache-ram 0 --reasoning-budget 0
```

Then `--url http://127.0.0.1:8152/v1 --model NAME`. Ollama and LM Studio work through the same kind of URL.

## Do not

- Do not publish a release, a package or a container; the owner does that.
- Do not put keys or tokens into files, prompts, journals or commits. The API key travels in the environment (`UNTILDONE_API_KEY`).
- Do not add a dependency for something small. The binary must stay one file that starts fast on a slow machine.
- Do not delete results of measurements; move them to `bench/history` or name them in docs/EXPERIMENTS.md.
- Do not hide a failure. A measurement that got worse is written down like one that got better.
