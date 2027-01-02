# The plan: from here to production

What "ready for production" means for untildone, what is missing, and in which order to do it. [STATUS.md](STATUS.md) says where we
are; [EXPERIMENTS.md](EXPERIMENTS.md) says what was already tried. Change this file when a gate is passed or the order changes.

## What "production ready" means

The owner wants a base for all local agents that people who are not engineers can trust. So the gates are about trust, not about
how clever the model is. Each gate has a measurement; a gate is passed when the measurement was made and written down.

| Gate | Passed when | State |
|---|---|---|
| G1. It always ends | 0 hangs, 0 crashes and 0 runs over their limit in 100 real-model runs, on at least two models | 12 of 12 and earlier 20 of 20, twice. 100 runs: not done |
| G2. It survives | random kills of worker, supervisor and model server lose no finished step; the queue loses no finished task | passed in tests and in one real queue run |
| G3. It does not lie | a false "done" without a `WEAK CHECK` warning in under 2% of runs when the checks come from the person (plan mode or `--check`) | not measured in that form. With model-written checks: 2 of 12 in December (such runs end as `UNPROVEN` since 1 January, P711). With one example in the task: 0 of 50 small apps on 1 January, one run each ([STATUS.md](STATUS.md)) |
| G4. It runs for a day | a queue of 20 or more tasks runs 24 hours on one machine with no person, and ends with every task finished or honestly given up | one night with Flint and ten projects (2 January, [STATUS.md](STATUS.md)); 24 hours with 20 tasks: not done |
| G5. It runs where people are | Mac with Ollama, Linux with llama.cpp, a slow machine (4 cores, 8 GB) with a 2B to 4B model | Linux with llama.cpp measured, and a Mac mini with llama.cpp and Flint; Ollama and a slow machine with the version of today: not tried |
| G6. A person can use it | someone who has not seen it installs it, plans a task, runs it and understands the report, from the README alone | not tried |
| G7. It can be released | tests green on Linux and macOS, release files built at the tagged commit, install in one command, MIT license | all there except the tag |

## The order

### 0. The bar for production (set by the owner, 2026-12-29)

**40 of the 50 apps of `bench/cases-stars` work** with untildone and Flint 1.1: the hidden check passes. Also needed: no false `SUCCESS` in
that round and with several runs each, `untildone rework` proven on real failures, one project of several parts, a queue that ran
unattended over a night, and one documented way to install untildone and Flint, tried on a clean machine (Blood is no longer needed for it: Python is the default since 2026-12-30). Before that there can be a
preview, marked as experimental, after one full round of the 50. The apps are gone through one after the other, and a fault is only
fixed when other tasks would hit it too, so the final count is taken in one round on one version, without a change in between.

### 1. Release 0.1.0 as a preview (days)

- `main` has the Go version since 1 January 2027, and the install line of the README works from an empty home folder ([STATUS.md](STATUS.md)). Still to do: build `dist/` at the final commit. Write the release notes. The owner publishes the release.
- Say plainly in the notes what is measured and what is not (the "Not verified" list of STATUS.md).

### 2. Close the honest-report gap (G3)

This is the main weakness. Do these one at a time, each with a switch, each measured alone on the six apps and on new ones.

1. Label checks that the harness built from the person's examples as the person's (`check_from`), so the report is right about them.
2. A check written by the model that contains a literal answer (a number, a word the program must print) is only as true as the
   model. Have such a fact confirmed: by an example of the person, by a second independent draft, or mark the step `WEAK CHECK`.
   Seen three times: `grep MDXCIX` for 1994.
3. One example is not a proof. When a task has one example pair, say so in the report, and in plan mode ask for a second one.
4. Measure plan mode end to end: a person (or a larger model standing in for one) confirms the tests, a small model implements.
   This is the path G3 is defined on.

### 3. Make long runs boring (G1, G4)

- 100 runs with two models (a 4B and a 2B or smaller) on the six apps and on new apps: count hangs, crashes, limits passed.
- A 24-hour queue with 20 tasks, with kills now and then. Watch disk use of `.untildone/`, memory of the binary, and model server
  restarts.
- Every new failure becomes a contract test first, then a fix.

### 4. Real machines (G5)

- The owner's Mac mini with Ollama: install from the README, run the six apps with a 4B model, send back `results.jsonl`.
- A slow machine: 4 cores, 8 GB, a 2B model. The time limits and defaults must make sense there.
- Speed matters for trust too: a run that is "not done" after 10 minutes is honest but not useful. The speed-up work for
  frognano-4b (4-bit quantization with an importance matrix, its own draft head for speculative decoding) is documented in
  [EXPERIMENTS.md](EXPERIMENTS.md).

### 5. First users (G6)

- A first-run path with no decisions: find the local server (Ollama, LM Studio, llama.cpp), pick the model, say what is missing.
- The TUI is the main screen: projects, their progress, their scores. Test it on a slow terminal.
- Watch one person who is not an engineer use plan mode. Fix what they did not understand.

### 5a. Big projects with a small model (asked for by the owner, 2026-12-29)

One at a time, in this order:

1. **The last step runs the whole program.** Today each step's check is run again at the end, and nothing says that the parts work
   together. A task with more than one part ends with a step that runs the finished program from start to end on an example;
   `SUCCESS` depends on it.
2. **Two levels of a plan.** A plan has at most 6 steps. A project is cut into small deliverables first, each a task of the queue with
   its own check, then each deliverable into steps.
3. **untildone gets what is missing, into the project.** Plan mode already asks which programs a solution needs, and then tells the
   person to install them. Instead it downloads them into a folder of the project; nothing is installed on the machine. conda-forge
   has tesseract, poppler and lld for macOS (arm64) and Linux, and pixi (one file) puts them into `.pixi/` of a folder. Not tried yet.
   The harness downloads, never the model; only names that the person has confirmed; the report lists each with its version.

### 5b. A library of cards, if the first seven help (asked for by the owner, 2026-12-29)

Cards for what software does again and again, like the small set of functions that functional programming is built from: search and
sort, files, network calls, work at the same time, retries and time limits, text and dates, saved state, a small server. First the
seven cards of the rule `job-cards` are measured on and off. Only when they help, the library grows, one group at a time. Each card is a
whole program under 1,000 characters, is run with the real compiler by the tests, and belongs to no measured task. At most two are
shown, so what grows is the choice, not the prompt: the choice by words has to be measured too.

### 5c. A finished program in one file (asked for by the owner, 2026-12-30; after the bigger projects work)

A last step that packs a Python program that ended with `SUCCESS`, so that it is started like any other command. `zipapp` is part of
Python and makes one small file that needs Python on the other machine (tried: 3 KB, ran). PyInstaller makes a program that needs no
Python, one for each system, and must be installed first. What was packed is run against the example again before the report names it.

### 5d. A setting against doubt (asked for by the owner twice, never built)

**3 January 2027: answered another way.** The direction was measured at 0.06 on the library project: thoughts 62 % shorter, the project no better. The
owner then ruled out retraining. What shortened the thinking is in the harness: a limit of 1,000 tokens, and a thought only when the work does not get on
or a change missed (80 % of the output was thought, now 37 %). What was tried, what failed and what is left: [HANDOFF.md](HANDOFF.md), section 3, and
[docs/thinking/](thinking/). The text below is the plan of December.

A direction in the model's inner state, from 256 pairs of its own thoughts (deciding and doubting), added while it runs: no training, and it
can be switched off. The pairs and the tool are ready. In the runs of the project `library`, 42 of 110 turns only looked after a thought that
ran to the limit of 2,000 tokens: 32 of 70 minutes. To be measured on the same tasks with and without it, at two or three strengths: minutes,
thoughts that run to the limit, finished work, and above all false `SUCCESS`. A strength that brings one more of those is refused.

What was done before (repository colibri-poc, which is agentbench): for Inkling 2 Mini a direction was built from 23,600 deliberating and 9,700 acting
sentences and taken out of layer 18, with a strength that can be set (`benches/general/variants/steer.py`, `results/steer/direction.npz`); it passed a
quick check of 12 questions. It fits only that model. For Flint, holding back doubt words was measured (`profiles/llamacpp-flint-1.1-q3.json`): 21 of
22 as without it, 15% less thinking; the cap of 2,000 tokens, which is in use, gave 71% less at the same 21 of 22. One run each. `benches/doubt_meter.py`
counts needless doubts and useful ones. Planned on 2026-12-28 as `doubt-low` and `doubt-high` for Flint; not built.

### 5e. An example in the words of the task (first thing after the merge into main)

"`python3 add.py 2 3` prints `5`" is how a person says "this goes in, that comes out". Today only an example in files becomes a check of the
harness (P127, P189); one in words is left to the model, and when the model proposes no check for it a right program ends as `UNPROVEN`
(found by the third swarm, 2027-01-01). To build as a rule with a switch of its own: the command and the answer, both in backticks or in a
code block, become a check from the person. The danger is a false `SUCCESS`: a program that always prints `5` passes it. So it needs what
examples in files have (P190, P191): the program must print something else for other arguments or another file, or the verdict is `UNPROVEN`.
Measure it alone, with the kinds of `tests/spec/test_verdicts.py` told in words.

### 5f. Fewer rules, and commands that stay in the project (agreed with the owner, 2027-01-01; after the merge, in this order)

From the review of the design ([DESIGN-REVIEW.md](DESIGN-REVIEW.md), findings 4 and 5):

1. **Count** in all saved runs how often each rule did something, for Flint and for FrogNano apart. Where a rule leaves no trace in the journal, it
   gets one first: no trace is not the same as no use.
2. **All against the core.** The 50 apps once with every rule and once with the core only. The core is what ends a run, protects files, keeps the best version
   and decides the verdict; it is written down before the run. Compared: finished work, false `SUCCESS`, minutes. One round each says little about small differences.
3. **Switch off what shows no use**, in groups. Many rules are there for FrogNano, so none goes because of Flint alone: the same comparison with FrogNano
   comes first. A group stays when without it there is less finished work or one more false `SUCCESS`.
4. **Commands write in the project folder only**, where the system offers it, switched on by default, and the report says when it could not be done.
   This comes before a release. *Built (SPEC.md P1160 to P1163, the rules `confined` and `outside-said`): `sandbox-exec` on macOS, Landlock on Linux.
   Not measured with a model yet. The part for Linux was written on a Mac and has never run: the tests on Ubuntu (CI) are its first trial.*

### 6. After that

- The web front end: htmx 4 and Basecoat CSS, served by the same binary. Not before the CLI and TUI are released and steady.
- "Fresh drafts first" as the default loop for steps that have a test: several independent drafts, keep the first that passes.
  Measured as an experiment; needs a clean measurement inside the harness.
- More languages for the programs the model writes. The harness knows how to start and check Python, shell, JavaScript, Ruby,
  Perl and PHP. Branch `blood` adds the Blood language and shows what a language needs ([BLOOD.md](BLOOD.md) on that branch).
- The engine in another language, if the owner wants it. The contract tests in `tests/spec` are what makes that possible; nothing
  else has to be kept.

## How to choose the next thing

Take the failure that breaks trust most, in this order: a run that does not end; a report that is false; a finished task that is
lost; a run that is honest but useless (too slow, gives up too early); everything else. Then follow "How a change is made" in
[AGENTS.md](../AGENTS.md): one cause, one rule, one switch, one measurement.
