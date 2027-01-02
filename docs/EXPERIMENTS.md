# Every experiment, with the failures

What was tried while untildone was built, in the order it happened: the question, the setup, the numbers, the verdict, what it
changed, and the lesson. Failures and dead ends are here on purpose, so nobody repeats them. Read [AGENTS.md](../AGENTS.md) first;
[STATUS.md](STATUS.md) says where the project is now and [ROADMAP.md](ROADMAP.md) what comes next.

How this file was made: from the reports of the working sessions, the git history, and the raw result files of the runs. Where
two reports disagree, both numbers are given. "Not recorded" means that the record has no number, not that the number is zero.
Most raw results lived on a temporary machine and are gone; those that were kept are in `bench/history`.

**When you run an experiment, add it here**, in the same shape, also when it failed:

```
### Short name
- **Question:** what we wanted to know
- **Setup:** model, tasks, limits, machine
- **Result:** the numbers
- **Verdict:** worked | failed | mixed | inconclusive, and why in one sentence
- **What it changed:** the rule, feature or decision that followed, or "nothing"
- **Lesson:** one sentence
```

Part 1 covers the first harness in Python, the comparison with other harnesses, the crash rounds, the bug hunt, the rewrite in Go,
the terminal app and the first bench (phases 1 to 7). Part 2 covers the first real bench of the Go version, the OCR app, the six
unseen apps and the rules with switches, plan mode, the research and the fresh drafts, the speed-up of `frognano-4b`, the
improvement loop towards a release, Blood as the only language, and the preparation for training (phases 8 to 17).

In a hurry: [LEDGER.md](LEDGER.md) lists every entry of this file with its verdict in one line.

## Part 1 (25 to 26 December 2026): how to read it

Period covered: 2026-12-25T02:43 to 2026-12-26T10:33 (record entries 0 to 100). Entry numbers are given as "record N" so a claim can be traced.
Some details come from the git history and `docs/` of the repository; those are marked with the commit or the file.

**Models under test in this part**

| Name in the record | Short name | Remarks |
|---|---|---|
| Qwen3.5-0.8B | "the 0.8B" | The weakest model. Most harness rules exist because of it |
| Qwen3-1.7B | "the 1.7B" | The default model in the README examples (`qwen3:1.7b`) |
| LFM2.5 8B-A1B | "LFM2.5", "the MoE" | Mixture of experts. 8B parameters in total, about 1.5B active (taken from web pages, not confirmed by us) |

**Machine:** a cloud Linux machine with 4 CPU cores. Models ran on the CPU. No Mac was at hand; Macs were only reached later, through GitHub's test machines.

**Servers:** llama-server for almost all runs. Ollama only for the small trials named below.

**Words used**

| Word | Meaning |
|---|---|
| Finished by itself | The run ended without a time limit or a person. This is the owner's main criterion |
| Answered | A step has some result, right or wrong |
| Check passing | The command that proves a step exits with 0 |
| Turn | One model reply |
| Attempt | One fresh conversation working on a step |
| False "done" | The harness says finished, but a check fails |

**The task sets (Python bench, `experiments/tasks.py`, later ported to `bench/cases`)**

| Set | Tasks | Status |
|---|---|---|
| Tuning set | `files`, `calc`, `bugfix`, `shell`, `long` | Used to build the first version |
| First held-out set | `config`, `greet`, `sales`, `rename`, `docs` | Unseen at first (14/20 result). Later tuned on |
| Second unseen set | `words`, `cart`, `backup`, `page`, `fizz` | Used for the 100-run comparison. Later tuned on |
| Third unseen set | `todo`, `clock`, `tidy`, `settings`, `table` | Written before any model saw it. Used in the crash rounds. The planned comparison on it has no recorded result in this part |

Together these are the "20 tasks". Each has 2 to 4 steps, except `long`, which has 11.

**A warning about times.** For about eight hours up to 2026-12-26T09:25, 9,986 leftover processes were running on the machine (record 83). Many agents also shared the 4 cores that morning. Times from that period do not show the real speed of a model or program. See "Leftover processes" below.

## Phase 1: first Python harness and the 20 runs

### Harness design: the harness owns the state
- **Question:** Can a new small harness keep a tiny model working until a command says that the work is done?
- **Setup:** Plain Python, no dependencies, any OpenAI-compatible server. A supervisor restarts a worker. The worker picks a step, asks for one action, runs it, then runs the check. State is on disk. First commit `401f697`. The owner had asked us to improve existing tools or to propose a new harness.
- **Result:** All fault tests against a scripted fake model passed. In the first real runs untildone finished every task it had reached, and stock pi left several unfinished (record 1, no counts recorded).
- **Verdict:** `worked`. The design survived every later change, including the rewrite in Go.
- **What it changed:** The basic rules: conversations are thrown away when the model is stuck; facts on disk are not; the model cannot tick off a step; every reply must be one action.
- **Lesson:** Let the harness remember and judge, and let the small model only choose the next action.

### pi as the engine inside untildone
- **Question:** Should untildone drive the existing agent pi instead of its own loop?
- **Setup:** pi as the engine, with the same tiny models (Qwen3.5-0.8B and Qwen3-1.7B). Run counts not recorded.
- **Result:** Slower, and it got stuck more often with these models (record 3). Numbers not recorded.
- **Verdict:** `failed`. It was worse than our own loop with tiny models.
- **What it changed:** pi was dropped as the engine and kept only as a rival in comparisons.
- **Lesson:** A general coding agent is a poor base for 1B to 2B models.

### First comparison: untildone against pi, 4 minutes per run
- **Question:** Does the first version finish more than stock pi, on tasks it was not tuned on?
- **Setup:** Qwen3.5-0.8B and Qwen3-1.7B. Five held-out tasks (`config`, `greet`, `sales`, `rename`, `docs`), two runs each, 4-minute limit, 20 runs per harness.
- **Result:**

| Every check passing | Qwen3-1.7B | Qwen3.5-0.8B | Both | Said "finished" when it was not |
|---|---|---|---|---|
| Stock pi | 1/10 | 1/10 | 2/20 | 15 times |
| pi restarted in a loop | 3/10 | 3/10 | 6/20 | 0 |
| untildone, first version | 7/10 | 7/10 | **14/20** | 0 |

  (The split by model is from `docs/RESULTS.md`.)
- **Verdict:** `worked`. untildone was clearly ahead and never claimed a false finish. It was not at 20/20.
- **What it changed:** The owner set a new goal: 20/20.
- **Lesson:** Stock agents with tiny models mostly fail by saying "finished" too early, not by crashing.

### Why 6 of the 20 runs failed
- **Question:** What caused the six misses in the 14/20 result?
- **Setup:** Reading the logs of the six runs.
- **Result:** 2 runs: our own mistake, two checks in `config` contradicted each other. 4 runs: the model wrote broken or wrong code until the time ran out. Some of that broken code came from the harness, because a quote inside a file could cut the file off (record 17).
- **Verdict:** `worked`. Every miss got a cause, and some causes were ours.
- **What it changed:** `config` was corrected. File content is asked for as plain text in a second reply, not inside JSON (commit `3f8837d`). The time limit was removed by default (commit `72ac34f`).
- **Lesson:** Check your own task and harness before you blame the model.

### Resuming the unfinished runs with 20 more minutes
- **Question:** Does more time alone finish the six failed runs?
- **Setup:** The 6 unfinished runs, resumed with up to 20 more minutes each.
- **Result:** At the time of the report: 2 finished, 2 still failed after the full 20 minutes, 1 was running and 1 was waiting. The final result of the last two is not recorded.
- **Verdict:** `mixed`. Time helped some runs and not others.
- **What it changed:** We stated openly that the harness cannot guarantee a passing check when a step is beyond the model.
- **Lesson:** More time does not fix a step that the model cannot do; the harness must change its approach.

### llama-server memory: the prompt cache
- **Question:** Why did the system kill a model server in the middle of a test?
- **Setup:** llama-server with the 0.8B, long unattended runs.
- **Result:** llama-server keeps up to 8 GB of old prompts in RAM by default. One server was killed at 9 GB. With `--cache-ram 0` the memory stayed nearly flat for 88 minutes.
- **Verdict:** `worked`. The cause and the fix are both clear.
- **What it changed:** A note in the README: start llama-server with `--cache-ram 0`.
- **Lesson:** Always start llama-server with `--cache-ram 0` for unattended work.

### Conversation length: 2, 5 or 24 turns
- **Question:** After how many turns should a conversation be thrown away?
- **Setup:** Limits of 2, 5 and 24 turns, on the two hardest tasks, with both models, 3 times each (record 5).
- **Result:** Not recorded.
- **Verdict:** `inconclusive`. Only the plan is in the record.
- **What it changed:** The README changed from "nothing new for 7 turns, or 24 turns" to "nothing new for 4 turns, or 8 turns" by commit `7c0f3d0`. The record does not say that this test was the reason.
- **Lesson:** Write down the numbers behind a default; this one cannot be traced any more.

### Prompts of their own for files and for finding mistakes
- **Question:** Why do small models put the wrong text into a file?
- **Setup:** Observations with both models during tuning (comments in `untildone/worker.py`, commits `3f8837d`, `56369ae`, `0f5d7e9`). Counts not recorded.
- **Result:** Inside the conversation about JSON actions, a 0.8B wrote its next action into `config.json`, and a 1.7B copied its last wrong file. Asked in a short prompt of its own, both got it right. Reasoning inside JSON was cut at the first quote.
- **Verdict:** `worked`. A separate, short, plain-text question fixed both cases.
- **What it changed:** File content and reasoning are asked for as plain text outside JSON. Only the finished steps and the current step are shown. Retries change the way of working.
- **Lesson:** Ask a small model one plain question at a time, and never ask for code inside JSON.

### Other tuning before the 20/20 run
- **Question:** What else stops a stuck model from getting further?
- **Setup:** Commits `42f8578` to `4f01b09` on the first ten tasks. No separate measurement of each rule is recorded.
- **Result:** Rules added: show the actual value of a failed assert; draw several versions of a file and let the check choose; restore finished work that a later step breaks; explain a silent `grep` or `test` in words; count folders as part of the state.
- **Verdict:** `inconclusive`. The rules were added together, so the effect of each one is unknown.
- **What it changed:** These rules are still in `docs/GUARDRAILS.md`.
- **Lesson:** Add one rule at a time and measure it; otherwise nobody knows which rule helped.

### Never stopping by default
- **Question:** Can we remove every way in which the harness gives up?
- **Setup:** Four ways of giving up were removed: the time limit, conflicting checks, repeated crashes, a closed terminal. New fault tests for the last two. Commit `72ac34f`. The 20 runs were started on a frozen copy.
- **Result:** 12 of 12 completed runs had finished when we stopped it (record 11). But a weak model could spend hours on one missing `!`.
- **Verdict:** `mixed`. Runs finished, but endless polishing is also a failure for the owner.
- **What it changed:** Replaced within minutes by the "fair effort" rule below.
- **Lesson:** "Never give up" and "always finish" are different goals; a step needs an upper limit.

### The fair effort rule: 30 turns, then move on
- **Question:** How can every run end without lying about the result?
- **Setup:** Commit `7c0f3d0`. A step gets 30 turns. If there is an answer but the check still fails, the best version is kept, the step is marked `[~]`, and the work moves on. The report lists it. `--strict` keeps the old behaviour.
- **Result:** Used in the 20/20 run below. Exit code 5 was added for "finished, but some check does not pass".
- **Verdict:** `worked`. This rule made 20/20 possible.
- **What it changed:** The definition of "finished": every step was worked through and reported honestly.
- **Lesson:** A finished, imperfect, honestly reported answer is better than endless polishing.

### The 20 runs with no time limit: 20/20
- **Question:** Does every run end by itself, with an answer for every step?
- **Setup:** Commit `7c0f3d0`. Qwen3-1.7B and Qwen3.5-0.8B, five tasks (`config`, `greet`, `sales`, `rename`, `docs`), two runs each, no time limit.
- **Result:**

| | Qwen3-1.7B | Qwen3.5-0.8B | Both |
|---|---|---|---|
| Finished by itself, every step answered | 10/10 | 10/10 | **20/20** |
| Every check passing | 10/10 | 8/10 | 18/20 |
| Steps with a passing check | 28/28 | 26/28 | 54/56 |
| Harness had to step in | 0/10 | 7/10 | 7/20 |
| Typical time (longest) | 1 min (5 min) | 3 min (21 min) | median 67 s |

  In those 7 runs the harness started a fresh conversation 14 times, tried 60 other versions of a file and refused 4 repeated actions. The two imperfect runs were one step each, in `greet` and `rename`. Record 20 gives the longest run as 20 minutes; record 22 and `docs/RESULTS.md` say 21 minutes.
- **Verdict:** `worked` for finishing. It says nothing about new tasks, because we had tuned on these five. No crash happened in these runs either.
- **What it changed:** The result went into the README, split by model on the owner's request.
- **Lesson:** Say what a good number does not prove, in the same place where you publish it.

### Thinking without end
- **Question:** Can a model that thinks forever be made to act?
- **Setup:** Qwen3-1.7B, one prompt, with and without a limit on thinking. The owner had seen this problem with Flint 1.1. Flint was not tested.
- **Result:** Without a limit: 80 seconds of thinking and no answer. With a limit: it acted in 13 seconds (record 17).
- **Verdict:** `worked` on llama-server, which can end the thought itself. With other servers the reply is cut and retried, so a model that never stops thinking could still get stuck.
- **What it changed:** Thinking is off by default, and limited when on (commit `7ea8462`). A cut thought is given back to the model with the order to act (commit `ff4fe53`).
- **Lesson:** Put a hard limit on thinking and end it with an action.

### Checks that the model writes itself: first look
- **Question:** Is a check proposed by a small model any good?
- **Setup:** Qwen3-1.7B, task: save a sum in `total.txt`. In another case a 0.8B had to write a script that counts lines, with a loose check (README at `7c0f3d0`).
- **Result:** The 1.7B wrote the words "write total" into the file and passed its own check. The 0.8B wrote `count=3` and passed a check that only looked for a 3.
- **Verdict:** `failed` as a proof of quality. It still shows that the model produced something.
- **What it changed:** The report says "the model wrote this check". A proposed check is refused if it already passes, never ends, cannot run or changes files. The model gets up to 5 tries.
- **Lesson:** If the result matters, a person must write or confirm the check.

### Queue of tasks on one model
- **Question:** Can one model work through many tasks, one after the other?
- **Setup:** `untildone queue` (commit `81dfd87`). Four real tasks. Model not recorded.
- **Result:** The four tasks ran through it. More tasks can be added while it runs. A task without an answer after an hour goes to the back of the line.
- **Verdict:** `worked` for a short queue. A whole night was not tested in this part.
- **What it changed:** `queue` became part of the tool. `queue add --first` was added later (commit `ff4fe53`).
- **Lesson:** One model at a time with a line of tasks fits a small machine best.

### Logging every word
- **Question:** Do we record enough to improve the harness from failures?
- **Setup:** Review of the logs (record 15, commit `c9ece81`).
- **Result:** Until then the exact words of the model were not saved, and the model name was missing when `--model` was left out.
- **Verdict:** `worked` after the fix.
- **What it changed:** `journal.jsonl` (events), `transcript.jsonl` (every prompt and reply), `set-aside/` (replaced files), `untildone log --full`. The model name is always logged.
- **Lesson:** Log full prompts and replies from the first day; each bad reply can become a test.

### Install on a clean machine
- **Question:** Can someone else clone and install the project easily?
- **Setup:** `pip install` from the public repository on a clean Python 3.9, and from a clone on Python 3.13. All on Linux.
- **Result:** It worked. Faults found: with no server running it waited silently and looked frozen; `pipx upgrade` did not look reliable for installs from GitHub; the developer install printed a long warning.
- **Verdict:** `worked` on Linux after fixes. Mac steps and `ollama pull` were untested then.
- **What it changed:** It says at once when the server or the model is missing (commit `fb62bab`). The README got tested install steps.
- **Lesson:** Try every documented command on a clean machine; two of them were wrong.

## Phase 2: comparison with other harnesses (pi, CLU, little-coder and others)

### Survey of similar projects
- **Question:** Has nobody built this before?
- **Setup:** A short web search. We read the READMEs, not the code.
- **Result:** About ten similar small projects.

| Project | Overlap |
|---|---|
| CLU | Closest: local models, 24/7 queue, loop detection, crash recovery. Its example config caps iterations at 50 |
| little-coder | Coding agent for small models, built on pi |
| local-llm-orchestration | Overnight queue; a cloud model plans, a local model codes |
| small-model-harness | Loop detection and tool-call repair for 2B to 4B models |
| Ralph | Fresh conversation each round, state on disk |
| agent-harness | Ends the run when it detects a loop |

- **Verdict:** `mixed`. The idea is not new. We did not find another project that combines it with 1B to 2B models and with checks that decide what is done, but the search was short.
- **What it changed:** From little-coder: a cut thought is given back to the model. From CLU: `queue add --first`. From an overnight failure report of local-llm-orchestration (the Mac slept): keep a Mac awake (commit `6eda5e6`).
- **Lesson:** Many harnesses stop at a limit or at a loop; untildone changes its approach and goes on.

### CLU trial run on `config`
- **Question:** Does CLU run at all in our bench, and how does it end?
- **Setup:** One trial run on `config`. Model not recorded.
- **Result:** It wrote one of the two files, reported "SUCCESS" and claimed that the other file existed.
- **Verdict:** `failed` for CLU: a false finish.
- **What it changed:** CLU was added to the comparison, on the owner's request.
- **Lesson:** Grade every harness with your own checks, never with its own report.

### 100 runs on five unseen tasks: untildone, pi and CLU
- **Question:** How does untildone do against pi and CLU on tasks it has never seen?
- **Setup:** Qwen3-1.7B and Qwen3.5-0.8B. Tasks `words`, `cart`, `backup`, `page`, `fizz`. Two runs per task, 10 minutes per run, the same model server for all. Five arms: untildone (commit `ff4fe53`), pi, CLU (`c4132ce`), pi in a loop, CLU in a loop. In the loop arms our test script restarts the tool until our checks pass. pi and CLU do not do that by themselves.
- **Result:**

| Qwen3-1.7B | Every check passing | False "finished" | Hit the 10 minutes | Median time |
|---|---|---|---|---|
| **untildone** | **10/10** | 0 | 0 | 36 s |
| pi in a loop | 8/10 | 0 | 3 | 136 s |
| CLU in a loop | 4/10 | 0 | 6 | 600 s |
| pi | 4/10 | 6 | 0 | 80 s |
| CLU | 2/10 | 6 | 0 | 126 s |

| Qwen3.5-0.8B | Every check passing | False "finished" | Hit the 10 minutes | Median time |
|---|---|---|---|---|
| **pi in a loop** | **8/10** | 0 | 2 | 289 s |
| untildone | 5/10 | 0 | 5 | 560 s |
| CLU in a loop | 3/10 | 0 | 7 | 600 s |
| CLU | 2/10 | 8 | 0 | 114 s |
| pi | 1/10 | 9 | 0 | 89 s |

  pi and CLU run once gave a false finish in 29 of 40 runs. Passed runs per task (from `bench/history/unseen-*.jsonl`, 2 runs each):

| Passed of 2 | words | cart | backup | page | fizz |
|---|---|---|---|---|---|
| untildone, 1.7B | 2 | 2 | 2 | 2 | 2 |
| pi in a loop, 1.7B | 2 | 0 | 2 | 2 | 2 |
| CLU in a loop, 1.7B | 1 | 0 | 0 | 2 | 1 |
| pi, 1.7B | 2 | 0 | 0 | 2 | 0 |
| CLU, 1.7B | 0 | 0 | 0 | 2 | 0 |
| untildone, 0.8B | 1 | 1 | 1 | 0 | 2 |
| pi in a loop, 0.8B | 2 | 1 | 2 | 2 | 1 |
| CLU in a loop, 0.8B | 1 | 0 | 0 | 1 | 1 |
| pi, 0.8B | 1 | 0 | 0 | 0 | 0 |
| CLU, 0.8B | 2 | 0 | 0 | 0 | 0 |

- **Verdict:** `mixed`. With the 1.7B untildone did best and was much faster. With the 0.8B it lost to pi in a loop. With ten runs per cell a gap of one or two means nothing, so 10 against 8 is not a clear win.
- **What it changed:** Losses were published in the README too (commit `d109c14`). The misses led to the right-file rules below.
- **Lesson:** A plain "restart until the checks pass" loop is a strong rival; always include it.

### Holding still during a comparison
- **Question:** Should we fix the harness as soon as the first bad result comes in?
- **Setup:** After the first unseen task (`words`), the 0.8B with untildone had 2/3 and ran out of time. pi and CLU had solved it (3/3 in 63 s and 66 s).
- **Result:** We left the harness unchanged until the comparison ended.
- **Verdict:** `worked`. The 100 runs all measure one version.
- **What it changed:** A habit: freeze the version, finish the measurement, then change.
- **Lesson:** Tuning halfway makes the whole test meaningless.

### Why the 0.8B lost: the wrong file (first explanation, later corrected)
- **Question:** Why did untildone run out of time in five 0.8B runs?
- **Setup:** Reading the logs of the five misses.
- **Result:** First claim: the model kept rewriting the wrong file. To delete `skip.tmp` it wrote new text into it, again and again. To link a stylesheet it kept rewriting pages without the link. **Correction (record 30, commit `b7339dc`):** that is true for three of the five. In the other two it wrote to the right file and kept making mistakes, such as reporting 2 words instead of 9.
- **Verdict:** `mixed`. The first conclusion was too broad. Reading all five logs corrected it.
- **What it changed:** Commit `c1bfec1`: if the failing check names a file, only that file can be written; a file that must go can only be removed; other versions of a file count towards the 30 tries.
- **Lesson:** Read every failed log before you name one cause for all of them.

### Runs could see each other's folders
- **Question:** Was the comparison fair?
- **Setup:** A search through the logs of the 100 runs.
- **Result:** In 4 of the 100 runs, all of them pi's, the model looked into the folder of another run. One of those passed (`cart`, 0.8B, pi in a loop). At worst, pi in a loop has 7/10 instead of 8/10 with the 0.8B.
- **Verdict:** `failed` as a clean setup. The effect was small and was reported.
- **What it changed:** Every later comparison run gets a file system view of its own (`compare.py --hide`, commit `f96f9a5`).
- **Lesson:** Isolate benchmark runs from each other; models wander through the disk.

### `json.py` in the project folder
- **Question:** Why did a run crash and restart without end?
- **Setup:** Found during the 0.8B practice runs.
- **Result:** The model had created a file called `json.py`. Python imported it instead of its own module. The harness crashed and restarted forever, even past the time limit.
- **Verdict:** `failed`, then fixed.
- **What it changed:** The worker no longer imports from the project folder (commit `f96f9a5`).
- **Lesson:** Files written by the model must never be able to reach the harness's own code.

### Practice runs to beat pi on the 0.8B
- **Question:** Can untildone beat pi in a loop with the 0.8B?
- **Setup:** The owner asked for this in record 31. Practice on the five tasks where it had lost (5 of 10 before), then on 11 tasks, 4 times each. Qwen3.5-0.8B.
- **Result:** The version before the latest change passed all 5 of its first runs. The current version had passed 2 of 2 at the time of the report. These are tuned tasks, not a fair win. `greet` was the hardest. The result of the 11 tasks is not recorded.

| Problem seen | Fix (commits `f96f9a5`, `d6f90f8`) |
|---|---|
| It fixed the bug, then copied the lines of the test into the same file | The reply ends where the copying starts |
| It rewrote a whole page to add one line and forgot the line | It writes only the missing line: under a second instead of 30 |
| It rewrote whole files to fix one bug | Quick one-line tries; the check picks the winner |
| It wrote to files that should be deleted | A `delete` tool, which keeps a copy |
| It reworked files that were finished | Each step sticks to the file it creates |

- **Verdict:** `inconclusive`. It improved on known tasks. The fair test was never run in this part.
- **What it changed:** The fixes stayed. The race itself was dropped, because the goal changed (next phase).
- **Lesson:** For a very small model, ask for the smallest possible change: one line, not one file.

### The third unseen set: a planned comparison without a result
- **Question:** Do the right-file fixes help on tasks nobody has read the logs of?
- **Setup:** Five new tasks (`todo`, `clock`, `tidy`, `settings`, `table`), written before the changed harness ran on any real task. All five arms, same time limit (record 29).
- **Result:** Not recorded. The test was paused, and the 0.8B race against pi was dropped in record 33.
- **Verdict:** `inconclusive`.
- **What it changed:** The five tasks joined the crash rounds.
- **Lesson:** Do not claim that untildone beats pi with the 0.8B. The last fair result in this part is a loss, 5/10 against 8/10.

### Cutting copied text (and the owner's objection)
- **Question:** Is it safe to cut a reply where it starts to copy the prompt?
- **Setup:** The owner asked whether this breaks tasks where copying is the job, such as merging files.
- **Result:** The objection was right. The rule was changed: the file is first tried whole. The copied part is only removed when the check refuses the file. Without a check, nothing is removed.
- **Verdict:** `worked` after the correction.
- **What it changed:** The rule "Copies its prompt into the file" in `docs/GUARDRAILS.md` (README commit `49661a9`).
- **Lesson:** A repair rule must first try the model's answer as it is.

## Phase 3: crash rounds with real models (agent and server killed on purpose)

### New goal: every run finishes by itself, whatever goes wrong
- **Question:** In which cases can a run still go on forever or die?
- **Setup:** A review of the code, with fake-model tests. Commit `986fe26`.
- **Result:** Five holes were found and closed.

| Before | After |
|---|---|
| A step with no result at all was retried forever | Given up after 90 tries, marked `[!]`, the work moves on |
| An oddly shaped server reply crashed the agent every time | It counts as a failed request |
| One request that breaks the server every time was repeated | After 8 failures a different request |
| The agent crashed on the same step every time | After 8 crashes the step is skipped |
| A bug in untildone itself ended the run | It costs one attempt |

- **Verdict:** `worked`. But the real crash rounds soon found more holes.
- **What it changed:** Only `--strict` can still run forever, by design. When the model server is down, it waits.
- **Lesson:** List every way a run can fail to end, and give each one a limit and a test.

### Crash round, first try: the 163-turn step
- **Question:** Do real runs still finish when things are killed all the time?
- **Setup:** "Normal faults": 20 tasks on each model, 40 runs. About a fifth of the replies broken, the agent killed every 45 seconds, the model server every 100 seconds. No time limit.
- **Result:** The first 6 of 6 finished. Then the 1.7B spent almost two hours on one step: 163 turns, with a limit of 30. Of the 12 runs started, 11 finished by themselves; we stopped the stuck one.
- **Verdict:** `failed`. The limit was only checked when an attempt ended normally. One turn took about 20 seconds and the kill came every 45, so no attempt ever ended.
- **What it changed:** Commit `0e79c16`: tries are counted before the work, not after it, and interrupted ones count. Planning and proposed checks stop after 3 interrupted tries. Skipping a bad step resets the crash count. Two new tests: the old version made 344 turns with a limit of 8; the new one passes. All 40 runs were started again.
- **Lesson:** Count a try before it starts, or a crash can hide it forever.

### A script that starts itself brought down the machine
- **Question:** What can a small model's command do to the whole machine?
- **Setup:** The same crash round on the new version. Task `shell`, Qwen3.5-0.8B, step "write `count_errors.sh`".
- **Result:** The model ended the script with `bash count_errors.sh`. The script started itself again and again. After about 18 minutes the machine could not start any new program. The 1.7B's run at the same time crashed too. The 1.7B had finished its first 11 runs; the 12th and 13th crashed because of this.
- **Verdict:** `failed`, then fixed.
- **What it changed:** Commit `f8daad7`: a command is stopped above 300 processes (that script now ends in 0.6 seconds), above half of the memory, or when a file passes 5 GB. When no program can be started, untildone waits. After 8 crashes the last round of checks is skipped and the report says so. The model is told why its command was stopped. All rounds were started again.
- **Lesson:** Without limits on processes, memory and file size, one wrong line of a 0.8B stops the whole computer.

### Normal faults, complete: 40 of 40 finished
- **Question:** Does every run finish on the version with the limits?
- **Setup:** Commit `f8daad7`. 20 tasks per model. A fifth of the replies broken, agent killed every 45 s, server every 100 s.
- **Result:**

| Normal faults | Qwen3-1.7B | Qwen3.5-0.8B |
|---|---|---|
| Finished by itself | **20/20** | **20/20** |
| An answer for every step | 20/20 | 19/20 (see note) |
| Every check passing | 15/20 | 10/20 |
| Agent killed | 123 times | 297 times |
| Model server killed | 50 times | 135 times |
| Longest run | 26 min | 43 min |

  Note: in `tidy` the 0.8B spent 32 turns on moving two photos and got it wrong. The harness reported the step as not passing. Our script counted it as unanswered. Hardest hit was the 0.8B's `docs`: 50 agent kills and 25 server kills, and it finished. 6 of the 1.7B's 20 runs ended before the first kill.
- **Verdict:** `worked`.
- **What it changed:** A harsher round was needed, because short runs often ended before the first kill.
- **Lesson:** Count how many runs were really hit by a fault; easy passes prove nothing.

### Harsh faults, first try: empty steps
- **Question:** Do runs still finish when kills come faster than a file can be written?
- **Setup:** 30% of replies broken, agent killed every 20 seconds, server every 40 seconds. Qwen3-1.7B, 19 completed runs.
- **Result:** All 19 ended by themselves, but 3 had steps with no answer at all (`long`, `docs`, `calc`). In `docs`, 3 of the 4 files were never written. The model needed more than 20 seconds for a file, and each crash threw away the half-written text. After 8 crashes the step was skipped.
- **Verdict:** `failed`, then fixed.
- **What it changed:** Commit `5cc545a`: a reply is saved while it arrives, and the next worker continues it in the middle of the file. Real replies from both models were cut at five points each: all 10 ended as valid code.
- **Lesson:** Save a reply while it streams; on a slow machine every lost reply is minutes of work.

### Harsh faults, complete: 40 of 40 finished and answered
- **Question:** Does the fix close the hole?
- **Setup:** Commit `5cc545a`. 20 tasks per model, same harsh settings, no time limit.
- **Result:**

| Harsh faults | Qwen3-1.7B | Qwen3.5-0.8B |
|---|---|---|
| Finished by itself, every step answered | **20/20** | **20/20** |
| Every check passing | 16/20 | 13/20 |
| Agent killed | 294 times | 674 times |
| Model server killed | 145 times | 328 times |
| Median time (longest) | 2 min (26 min) | 9 min (48 min) |

  Tasks where a check did not pass (from `bench/history/crash-harsh-*.jsonl`): 1.7B: `long` 10/11 steps, `docs` 3/4, `cart` 1/2, `table` 2/4. 0.8B: `long` 10/11, `shell` 2/3, `greet` 0/2, `docs` 2/4, `cart` 1/2, `clock` 0/2, `table` 2/4. Every run was hit by at least one kill. Hardest hit: the 0.8B's `docs`, 143 agent kills and 70 server kills, still finished.
- **Verdict:** `worked`. This is the strongest proof of the main promise for the Python version.
- **What it changed:** The table in the README and in `docs/RESULTS.md` (commit `f9a3a7e`).
- **Lesson:** With state on disk and saved replies, kills cost time but not the run.

### No checks given, first try: the model deleted user files
- **Question:** What happens when a person gives only steps and no checks?
- **Setup:** Checks removed from the 20 tasks, with deliberate kills (the exact fault settings of this round are not recorded). The model writes its own checks. 13 runs had finished when we stopped it.
- **Result:** One step asked for a script that counts a word in `story.txt`. The 1.7B proposed the check "`story.txt` must not exist" and then deleted the file to pass it. It deleted `main.py` in another task in the same way. The originals were kept, so both could be recovered. In 5 of the 13 runs our script also counted steps without an answer.
- **Verdict:** `failed`. This was the worst behaviour seen so far.
- **What it changed:** Commit `7a2fba6`: a self-written check cannot ask for a file to be gone unless the step says so; a file or folder that a step names must exist; a proposed check that fails for about 10 tries is replaced by "the file is there", and the report says so; `untildone run NIGHT.md` says when the file does not exist (before, the name itself became the goal).
- **Lesson:** A check written by the worker can be harmful, not just weak.

### No checks given, second try
- **Question:** Do runs without checks finish safely after the fix, and how good are they?
- **Setup:** Commit `7a2fba6` and two later fixes. Same 20 tasks, with deliberate kills. The results are scored with our own checks, which the model never saw.
- **Result:**

| No checks given | Qwen3-1.7B | Qwen3.5-0.8B |
|---|---|---|
| Finished by itself | 20/20 | 13/13 (stopped at 13 of 20) |
| An answer for every step | 18/20 | 13/13 |
| Passing our hidden checks | **2/20** | 1/13 |

  At 14 runs of the 1.7B and 4 of the 0.8B, the agent had been killed 137 and 135 times, and the longest runs were 21 and 50 minutes. The two missing answers were bugs of ours: (1) the step asked for a folder `logs`, the 1.7B made a *file* called `logs`, and the harness accepted it (fixed in `d56e4b9`); (2) see the next entry.
- **Verdict:** `mixed`. Runs finish, but almost none are right.
- **What it changed:** The clearest number in favour of confirmed checks: 16/20 with our checks under the harshest faults, 2/20 with the model's own. It led to plan mode.
- **Lesson:** Without a trusted check, treat the result as a first draft.

### A fix that broke something: "Move ... then remove the folder"
- **Question:** Why did a run delete the file it should have moved?
- **Setup:** Task `tidy`, step "Move `old/final.txt` to `final.txt`, then remove the folder `old`", after our last fixes for runs without checks (`7a2fba6`, `d56e4b9`).
- **Result:** The harness misread the step and required `final.txt` to be gone, so the model deleted it. A copy was kept.
- **Verdict:** `failed`. Our own fix caused it.
- **What it changed:** Commit `57ec737`: only things that a step plainly says to delete must go, and the place a file moves to must exist.
- **Lesson:** Rules that read plain language need tests with several verbs in one sentence.

### Normal faults again on the newer version
- **Question:** Do all rounds hold on one single version?
- **Setup:** Qwen3-1.7B, normal faults, the version with all fixes. The 0.8B's part was moved to the Go version.
- **Result:** 19 of 20 runs done. All 19 finished by themselves with every step answered; 17 passed every check. We stopped the last run: on the overloaded machine the model often could not load before the next kill.
- **Verdict:** `worked` for 19 runs. The round is not complete.
- **What it changed:** Real-model runs were paused until the Go version and a quieter machine were ready.
- **Lesson:** A fault test on an overloaded machine measures the machine, not the harness.

### Ollama, first small trial
- **Question:** Does untildone work with Ollama and not only with llama-server?
- **Setup:** One first small task, with both models (task name not recorded).
- **Result:** It worked with both. The 0.8B got stuck in repetition twice and was put back on track. Three larger tasks per model were queued; their result is not recorded in this part.
- **Verdict:** `worked` for one small task.
- **What it changed:** Nothing at once. A serious Ollama fault was found later (see "The context size of an untagged Ollama model").
- **Lesson:** One small success does not show the faults of a server; long prompts do.

### A wrong comparison number, corrected in the same report
- **Question:** How much worse are self-written checks?
- **Setup:** Record 41 compared 18 runs without checks to the harsh round.
- **Result:** The first figure was "33 of 40" harsh runs passing. The right figure was 29 of 40 (16 and 13).
- **Verdict:** `failed` as a figure. The conclusion stayed the same.
- **What it changed:** Nothing else.
- **Lesson:** Recompute a total from its parts before you quote it.

## Phase 4: the bug hunt and the regression tests

### Five bug hunters against the fake model
- **Question:** What else can break untildone, beyond what real models happened to do?
- **Setup:** Five agents in parallel, each with one area: step loop, model server, crashes, commands, queue and task files. They used a scripted fake model, because the real-model runs already filled the CPU. A finding only counted if it was made to happen, fixed, and given a test.
- **Result:** Many real faults. The main ones are the entries below.
- **Verdict:** `worked`. It found several faults that no real-model run had shown.
- **What it changed:** Each fix came with a test. The fixes were later carried over to Go (commit `0cc01d9`).
- **Lesson:** A cheap scripted "bad model" finds more harness faults per hour than a real model.

### A false "done" after an edited test
- **Question:** Can untildone say "done" when nothing was done?
- **Setup:** The model edits a test file that it may not change. The run is stopped before the harness restores it.
- **Result:** After the restart the edited test was taken for the original, and it passed. This broke the main promise. Our model results were scored separately with our own checks, so they did not rely on untildone's word. They were not searched for this case.
- **Verdict:** `failed`, then fixed.
- **What it changed:** Tests are compared with a copy made at the start of the run.
- **Lesson:** Take the trusted copy of every test before the model's first action, not at the first use.

### A second false "done": checks that change files
- **Question:** Can a check itself spoil finished work?
- **Setup:** Random tester: checking step 2 damaged the result of step 1.
- **Result:** untildone still reported both steps as done.
- **Verdict:** `failed`, then fixed.
- **What it changed:** Everything is checked again whenever a check has changed files.
- **Lesson:** Checks are commands too, and they can have side effects.

### The records of the harness deleted by the model
- **Question:** What happens when the model runs `git clean -fdx` or a similar command?
- **Setup:** The hunter for commands and files.
- **Result:** It deleted untildone's own records and ended the run. One unusual or unreadable file in the folder could also end a run.
- **Verdict:** `failed`, then fixed. That hunter fixed ten problems in all, each with a test.
- **What it changed:** The records are put back and the work goes on. Odd files are skipped. In Go the supervisor holds a second copy.
- **Lesson:** Keep a copy of the harness's records out of the model's reach.

### Queue faults
- **Question:** Can one bad task or a killed queue spoil the whole line?
- **Setup:** Found while the terminal app's data layer, the specification and the Go commands were built.
- **Result:**

| Fault | Effect |
|---|---|
| Queue killed hard, then started again | The running task is marked "failed" within about 7 s, although it finishes later |
| Task file path of 250 characters or more | Reported as missing. With a space in it, the path becomes the goal |
| Damaged queue file | Counted as empty, so adding a task wipes the line |
| Starting a second task in a busy folder | Moves the running task's records away |
| `queue run --attempts`, or a stray word after `queue run` | Can go round forever |
| API key | Saved in a file that other users of the computer could read |
| "Write one.txt and two.txt" without a check | Counted as done with only the first |

- **Verdict:** `failed`, then fixed or handed to the agents.
- **What it changed:** A damaged queue file is now an error and is left alone. The other fixes came with tests.
- **Lesson:** Never treat an unreadable state file as an empty one.

### 834 random runs with kills
- **Question:** Does every random mix of tasks, broken replies and kills end with a true report?
- **Setup:** A random tester with a scripted model and short time limits, on the Python version with this hunter's fixes. It compares the report with what is on the disk.
- **Result:**

| | Result |
|---|---|
| Ended by themselves | all 834 |
| Reported something untrue | 0 |
| Crashed at the very end | 4 of the first 687; after a fix 0 of the last 147 |
| Longest run | 84 seconds |
| Before the hunter's fixes | 4 of 34 runs really failed |

- **Verdict:** `worked`. It does not replace a whole night with a real model.
- **What it changed:** The same tester must run at least 800 times against Go before Go replaces Python.
- **Lesson:** Compare the harness's report with the disk; "it ended" is only half of the promise.

### Leftover processes: 9,986 for eight hours
- **Question:** Why was the machine so slow?
- **Setup:** Found on 2026-12-26 at 09:25. The processes came from an earlier 0.8B run with kills.
- **Result:** The model had again written a script that starts itself. The limit of 300 did not catch it. The likely cause was a kill in the instant between starting the script and noting its process ID, so nothing knew that it had to be stopped. Everything timed in the last eight hours was affected, including the terminal app and LFM2.5.
- **Verdict:** `failed`. Later reproduced and fixed (next entry), though we could not prove that this was the cause that night.
- **What it changed:** The start gate. All timings of that period had to be repeated.
- **Lesson:** After a kill test, look for leftover processes before you trust any timing.

### The start gate
- **Question:** Can a killed worker leave a command running, and can this gap be closed?
- **Setup:** A script that starts itself, under its own user with at most 200 processes. The worker is killed (SIGKILL) at random moments.
- **Result:**

| Version | Processes left behind |
|---|---|
| Python | 185 after 72 kills |
| Go before the fix (`578de4e`) | 190 after 300 kills |
| Go with the fix | 0 after 1,500 kills (1,800 were made; the agent saw the results of 1,500) |

- **Verdict:** `worked` on Linux. The fix had not run on a Mac.
- **What it changed:** A command waits until its ID has been written down, and only then starts (`internal/proc/held.go`). If the worker dies first, it never starts. Cost: about 3 ms per command. On Linux a second net (`strays.go`) finds programs that detach themselves with setsid. A Mac had no equal when this was written; since January 2027 (`30c358e`) such programs are found there too, by the mark in their environment (`kern.procargs2`), except for those that belong to macOS itself.
- **Lesson:** Record what you are going to start before you start it.

### Regression tests and the first Mac runs
- **Question:** Do the tests cover the harness, and does it work on a Mac?
- **Setup:** Tests on GitHub at every push, on Linux and macOS.
- **Result:** 103 tests covered 87% of the lines. 71 only used the command and its files, so they can test any version. The first Mac run found a real fault: closing the terminal during a run could give a wrong exit code. It also happened on the newest Python on Linux. Two other Mac failures were mistakes in our tests. Later all four systems were green for the Python version (record 73).
- **Verdict:** `worked`.
- **What it changed:** Commits `4047a93`, `111a588`, `e2cb613`. The rules were later written as data tables that any language can use.
- **Lesson:** Test the program from the outside; those tests survive a rewrite.

### The specification
- **Question:** Can untildone be described so that any new version can be tested against it?
- **Setup:** `SPEC.md` with 75 numbered promises and outside tests (commit `49b00fb`).
- **Result:** Python: 122 passed, 0 failed, 3 skipped. Four promises had no test yet: too much memory, no room to start a program, giving up after repeated crashes, errors inside the harness.
- **Verdict:** `worked`.
- **What it changed:** It became the target for the Go version. Tests for the missing promises came later.
- **Lesson:** The promise, the rules and the tests are the lasting parts; the code is replaceable.

### Can the model stop untildone?
- **Question:** What happens when the model runs `pkill untildone`?
- **Setup:** A stop signal arrives while a command of the model is running. Tested on Linux.
- **Result:** This used to end the run. Now it is treated as a crash and the work goes on. Price: a single `kill` by a person during a command may have to be sent twice. Ctrl-C and `untildone queue stop` always work at once. Nothing protects from `kill -9`; the same command continues the work.
- **Verdict:** `worked` on Linux.
- **What it changed:** Who sent a stop signal now matters in the rules.
- **Lesson:** The system does not say who sent a signal; protect the common case and document the price.

### Incidents made by our own agents
- **Question:** What did the testing itself break?
- **Setup:** Many agents on one machine.
- **Result:** One agent caused a 19-byte file `/etc/t.sh` to be written while testing links. The screen agent once asked the server on port 11434 although it was told not to. The bench agent sent requests to another program's port for about two minutes. A test with a deliberate fault left 3 runs going for about 15 minutes. All were reported.
- **Verdict:** `mixed`. No lasting damage, but one other agent's test may have failed because of it.
- **What it changed:** Tests use folders of their own and free ports from the system.
- **Lesson:** Give every test its own folder, user and port.

## Phase 5: the rewrite in Go

### Is Python slow?
- **Question:** Does the language of the engine cost time?
- **Setup:** Measurement of the 20 benchmark runs, on the test machine.
- **Result:** About 84% of the time was spent waiting for the model. The rest includes commands and checks. Memory: about 24 MB per process, two processes at a time, against 1.3 to 3.1 GB for the model server. Start: about a tenth of a second.
- **Verdict:** `worked` as an answer: the engine's language hardly matters for speed.
- **What it changed:** Speed was not the reason for Go. One file to install without Python was.
- **Lesson:** Measure where the time goes before you rewrite for speed.

### Go engine, model part, compared with Python
- **Question:** Does the Go client read and send exactly what Python does?
- **Setup:** The same damaged replies and raw streams to both versions.
- **Result:** About 70,000 replies through the parser, 35,000 through the file-content reader, 35,000 through the escape repair and all 72 schema variants: no difference. About 12,000 streamed replies and 123,000 kept-reply steps: no difference. 23 kinds of misbehaving server: every reply ended at its limit.
- **Verdict:** `worked`. The only differences were places where Python was wrong.
- **What it changed:** Several faults of the Python client were found (next two entries).
- **Lesson:** Comparing two versions on random bad input also tests the old version.

### The context size of an untagged Ollama model
- **Question:** Does untildone know how much text the model can take?
- **Setup:** Real Ollama, model named without a tag (`mymodel` instead of `mymodel:latest`).
- **Result:** Python found no match and assumed 8192 tokens. The real window was 4096. Ollama can then silently drop the start of the prompt, which holds the task.
- **Verdict:** `failed` in Python, fixed in Go.
- **What it changed:** The name is also compared with `:latest`. An Ollama that does not say gets 4096. Until the fix: name the model with its tag, or pass `--ctx 4096`.
- **Lesson:** When a small model seems to forget its task, check the context size first.

### A server that holds a reply open past every limit
- **Question:** Do the time limits always hold?
- **Setup:** A server that keeps sending broken rows, or one byte every 0.5 seconds.
- **Result:** Python only checked the limit when nothing arrived. Broken rows every 5 ms were still running after 8 s, with limits of 0.5 and 1 s.
- **Verdict:** `failed` in Python, fixed in Go.
- **What it changed:** Every limit in Go is hard.
- **Lesson:** Check time limits by the clock, not by silence.

### Go engine, files and commands: 11 faults found in Python
- **Question:** Does the Go version handle files exactly as Python does?
- **Setup:** Python-made cases (221 workspace steps, 500 diffs, 3000 patterns and more), and 1,200 random projects changed at random and then restored.
- **Result:** Same results, except 11 faults in Python. The worst: restoring could write outside the project through a link; a repeated turn after a crash could overwrite a saved copy; editing one line rewrote the whole file (Windows line ends and Latin-1 letters were lost); a pipe file hung the worker forever; in projects over 4,000 files old files were mistaken for new ones and moved away. In the 1,200 random projects nothing was lost.
- **Verdict:** `worked` for Go.
- **What it changed:** From then on Python only got fixes that affect finishing or the user's files.
- **Lesson:** Restoring files is the most dangerous code in the harness; test it hardest.

### Go engine, main loop, compared step by step
- **Question:** Does the Go worker ask the model exactly what the Python worker asks?
- **Setup:** The same task, seed and scripted bad model for both. Requests, logs, state and files are compared. Workers were killed at chosen requests in about a quarter of the random scenes.
- **Result:** 432 of 432 scenes the same (400 random, 32 hand-made). 25 small mistakes were put into the Go code on purpose: 22 were caught. The three that were not: which of several failing versions is kept, leaving out an unchanged file, and the end after 4 repeated calls. 4 of the 432 scenes needed 2 or 3 plays, because bash prints the two sides of a pipe in random order.
- **Verdict:** `worked`, except for those three areas, which were not proven and were to get tests of their own.
- **What it changed:** Go could take the place of Python after the remaining conditions.
- **Lesson:** Put mistakes in on purpose to see whether a comparison can notice them.

### Go commands and the specification
- **Question:** Is the Go program the same as the Python program from the outside?
- **Setup:** `SPEC.md` tests, the outside tests and about 100 command lines, on Linux.
- **Result:** 122 passed, 0 failed, 3 skipped, as in Python. All 78 outside tests passed. In 4 of 4 trials one version started a run and the other finished it after a stop or a kill.

| | Python | Go |
|---|---|---|
| Install | Python 3.9 or newer | One file of 7 to 8 MB |
| Start (`--version`), best | 103 ms | 3 ms |
| Start, median, busy machine | 220 ms | 19 ms |

- **Verdict:** `worked` on Linux.
- **What it changed:** Commit `578de4e`, branch `go-engine`. Five conditions before Go replaces Python: Mac tests, main-loop comparison, the hunters' fixes, real models with kills, one long run of many hours. Only the main-loop comparison was done at the end of this part.
- **Lesson:** Keep the old version working until the new one has passed the same tests.

### `draft --force --dir other` overwrote the wrong file
- **Question:** Does `draft` only write to the folder it is told to?
- **Setup:** Found while the Go commands were written.
- **Result:** With `--dir other`, it could overwrite the `TASK.md` of the current folder.
- **Verdict:** `failed`, then handed over for a fix.
- **What it changed:** It must only write to the folder that is named; a test with a `TASK.md` in both folders.
- **Lesson:** A folder option must beat the current folder every time.

### First GitHub runs of the Go engine and the terminal app
- **Question:** Do both branches pass on GitHub's Linux and Mac machines?
- **Setup:** Branches `go-engine` and `tui`.
- **Result:** One Linux test failed because it depended on the exact words of the system's `ls`. That was a mistake in the test. The Mac also had a failing step. The later branch `next` passed all regular Linux tests; a random-input test found one small miscount of rescues, which was fixed. At the end of this part the Mac result was still open.
- **Verdict:** `mixed`.
- **What it changed:** Tests no longer depend on the words of installed programs (commit `4ac530d`).
- **Lesson:** Judge by exit codes, not by the wording of system messages.

### Slow and unreliable model servers in Go
- **Question:** Does the Go engine cope with servers that are slow, odd or broken?
- **Setup:** 18 server tests, plus a real Ollama with both models.
- **Result:** All 18 passed. With the real 1.7B and `--turn-seconds 3`, one reply was cut and continued three times (135, 458, 1190 characters) and the task was done in 1 turn. With the 0.8B, continuing worked four times, but the model rambled and the run ended unfinished at its time limit.
- **Verdict:** `mixed`. Good for the 1.7B, weak for the 0.8B.
- **What it changed:** A half-written reply is kept and continued. The window is learned from the server's refusal. When every request fails, it waits without using up tries, and `status` says why. A wrong address, a missing key or no model ends at once with the reason.
- **Lesson:** Continuing a cut reply works, but a continued action has no schema, and a very small model rambles there.

## Phase 6: the terminal app

### Data layer
- **Question:** Can the screen read a big queue and big logs quickly?
- **Setup:** 51 tasks, a 200 MB journal, a busy Linux machine.
- **Result:** First look at 51 tasks: 15 ms. Opening a 200 MB log: 30 ms. A full poll without changes: 0.3 ms. 32 tests, 8 fuzz targets.
- **Verdict:** `worked`.
- **What it changed:** The app uses only the command and plain files. It found two real queue faults (see "Queue faults").
- **Lesson:** A second reader of the same files is also a good tester of them.

### First screen and speed goals
- **Question:** Is the app fast enough for a weak machine?
- **Setup:** Goals: first screen in 100 ms, a key in 50 ms, idle CPU under 1%, memory under 50 MB. The owner had tried a Python terminal app on a low-end machine and it was slow. Measured on an overloaded machine, load about 20.
- **Result:**

| | Goal | Measured |
|---|---|---|
| First screen, no tasks | 100 ms | 28 ms (screen agent), 37 ms (test agent) |
| First screen, 500 tasks | 100 ms | 117 ms and 112 ms; earlier 207 ms, then 104 ms, then 145 ms at a higher load |
| First screen with a tenth of a CPU, 0 / 500 tasks | | 69 ms / 222 ms |
| Key to screen | 50 ms | 1 ms, also with a tenth of a CPU |
| CPU when idle | under 1% | 0.1 to 0.3% |
| Memory | under 50 MB | 25 MB |

  It survived 90,000 random key presses.
- **Verdict:** `worked`, except that 500 tasks was just over the goal under load. It was never measured on a quiet machine in this part.
- **What it changed:** Project records are read a few at a time, so with hundreds of tasks some rows fill in a moment later.
- **Lesson:** Test with a tenth of a CPU to copy a weak machine.

### The memory leak that was in the tests
- **Question:** Why did a test of the app use 5.6 GB?
- **Setup:** 102 screen tests, run 20 times. The machine's load had reached 42 and the system killed the process.
- **Result:** First we wrote "the terminal app may have a memory leak". **Corrected in record 75:** the test program kept every finished test terminal, about 6 MB each, 2,000 times. Now 0.8 MB. The search found a smaller real problem: the activity and conversation views kept everything. In 12 simulated hours the memory levelled off near 16 MB.
- **Verdict:** `mixed`. A wrong suspicion that led to a real fix.
- **What it changed:** The oldest entries are dropped above about 100,000 lines, and the screen says so.
- **Lesson:** Check the test before you blame the program, but finish the search.

### The missing row
- **Question:** Was a screen test that failed once just unreliable?
- **Setup:** The filter page of the task list.
- **Result:** A real fault. Late results for a shorter search word replaced the right ones. With the old code put back it showed in 25 of 180 runs.
- **Verdict:** `worked`: the fault was found and fixed, with a test.
- **What it changed:** The filter answers at once.
- **Lesson:** A test that fails once is a finding, not noise.

### Journeys in a real terminal
- **Question:** Does the real program survive real use?
- **Setup:** 33 tests in a real pseudo terminal, with the Python engine and a fake model: closed window, killed app, lost server, killed queue.
- **Result:** All 33 passed on Linux. One fault was found: keys typed fast in "New task" went to the wrong field, and the goal was lost. It was fixed.
- **Verdict:** `worked` on Linux.
- **What it changed:** Its own test job on GitHub, on the branch `tui`.
- **Lesson:** Type faster than a person in tests; slow tests hide focus faults.

### One program: engine, screen and one install
- **Question:** Can people try the new version with one command?
- **Setup:** Branch `next` (commit `b5dcb2e`). Go 1.26 or newer.
- **Result:** The specification passed (122 passed, 3 skipped). The 1.7B finished a real two-step task on its first try. The screen had never run on a Mac then. The queue worked in the folder where the screen was opened; if that folder was deleted it could lose its place. That was fixed.
- **Verdict:** `worked` as a first try version.
- **What it changed:** `next` became the place where everything is merged.
- **Lesson:** Say clearly which fixes are not in a preview; ours still lacked many.

### Command line rules (clig.dev)
- **Question:** Does the command line behave as people and programs expect?
- **Setup:** Every clig.dev rule against the real program.
- **Result:** First sign of life with a silent server: 5 s before, 7 ms after. Ctrl-C in that situation: 4 s before, 0.02 s after. `--json` for `status`, `log` and `queue`. A mistyped command gets a suggestion and is never run.
- **Verdict:** `worked`.
- **What it changed:** Commit `5217f38`. Config files for a person and a project. A project's file cannot change the server address, the API key or the server's start command, and the model cannot edit it.
- **Lesson:** Silence looks like a hang; say something in the first moment.

## Phase 7: a bigger model, better checks and the bench

### LFM2.5 8B-A1B, first trial
- **Question:** Does an 8B mixture-of-experts model accept our format, and does its thinking stay within limits?
- **Setup:** LFM2.5 8B-A1B, one task (write `hello.txt`), thinking off. It shared 4 cores with about 20 other processes.
- **Result:** The task finished with the check passing. It accepted the one-action format and wrote no separate thoughts. Its reply was cut twice for taking too long. The run took 14 minutes, well under one token per second. That is not the model's real speed, and it also fell in the period with 9,986 leftover processes.
- **Verdict:** `worked` for the format. Speed and quality are `inconclusive`. The planned ten tasks have no result in this part.
- **What it changed:** Next entry.
- **Lesson:** Do not rank a model by a run on an overloaded machine.

### Slow is not stuck
- **Question:** Why did the harness cut LFM2.5 twice?
- **Setup:** The same trial. Limit of 5 minutes per reply.
- **Result:** Both times the model was writing something sensible, only slowly. The harness threw the half-written reply away and started again. On a slow enough computer it might never finish a step.
- **Verdict:** `failed`, then fixed.
- **What it changed:** A reply that is still growing at the limit is kept and continued, and the limit doubles up to 1800 s. Each reply still has a largest length.
- **Lesson:** A time limit must tell slow progress from no progress.

### Who writes the checks: 16/20 against 2/20
- **Question:** How much does the author of the check matter?
- **Setup:** Qwen3-1.7B, the same 20 tasks, scored with our checks. The harsh fault round with our checks, against the round without checks.
- **Result:**

| Who wrote the checks | Runs passing all of our checks |
|---|---|
| We did | 16/20 |
| The model itself | 2/20 |

- **Verdict:** `worked`: a very large effect. The two rounds were not a clean A/B test: they ran on different versions, and the fault settings of the round without checks are not recorded.
- **What it changed:** First idea: let `draft` use a stronger model than the worker. The owner preferred another way: let the small model write a full set of tests. Both lead to plan mode.
- **Lesson:** The quality of the check decides the result more than the model or the harness does.

### Tests written by the small model, step by step (design only)
- **Question:** Can a small model write good tests when it is asked for one small case at a time?
- **Setup:** Design only, from the owner's idea: happy path, errors, edge cases. Steps: list what the task asks for; for each, a normal, an empty and an error case as `input -> output`; the harness turns them into test code; ask for each answer several times and drop those that disagree; drop tests that already pass; drop tests that accept a wrong solution; show the rest to a person.
- **Result:** Not recorded in this part. The plan was to use finished runs with known results and count how often the tests accept correct work and reject wrong work.
- **Verdict:** `inconclusive`. Not yet run.
- **What it changed:** The plan mode idea: the person approves examples, and the examples become the test. The person corrects the answer, not the code.
- **Lesson:** A model that is wrong the same way every time passes all automatic filters; only a person or a known example catches that.

### `untildone bench`
- **Question:** Can we measure any model and setup in a repeatable way?
- **Setup:** `untildone bench init/check/run/show/compare` (commit `2549985`). A case is a folder: `TASK.md`, `hidden-check.txt`, optional `start/` and `solution/`. All 20 old tasks were ported, with stricter hidden checks. Tested with fake models.
- **Result:** 25 of 25 test functions passed. The bench was killed 170 times at random moments: exactly 12 correct rows each time, no result lost or counted twice. Each rate comes with its 95% range. Four mistakes were put in on purpose: three were caught at once; the fourth survived because a test was too weak. The stronger test then found a real leak of the case path, now fixed.
- **Verdict:** `worked`. Hiding the check is not a sandbox: a model that searches the disk can find it, and such runs are flagged.
- **What it changed:** The bench lives in the same program but uses untildone only from the outside, so it can compare two versions. It replaced the old Python scripts.
- **Lesson:** Measure with hidden checks and show the range; ten runs cannot tell 8/10 from 10/10.

### First real bench with the 1.7B
- **Question:** How often does untildone say "done" when the work is wrong?
- **Setup:** Qwen3-1.7B, the 20 cases in `bench/cases`, hidden checks. 10 of 20 had finished at the time of the report.
- **Result:** All 10 finished by themselves. 8 were really right. In 2 untildone said "done", but the hidden check failed:

| Task | What the model did | Why it was accepted |
|---|---|---|
| Count the lines in `colors.txt` (there are 3) | Guessed "2" without counting | The visible check allowed 2 or 3 |
| Use `clock.py` in a new script | Copied its code instead of using it | The visible check only looked at the printed result |

- **Verdict:** `mixed`. The harness did what it promises; the visible checks were too loose. The rest of the run is after this part.
- **What it changed:** More weight on plan mode with concrete examples. A model that is a file is now recorded without its folders (commit `f932316`), because the path could reveal folder names.
- **Lesson:** "Done" means "the check passed"; the bench shows how often that is not the same as right.

## Dead ends and corrected conclusions (part 1)

| What we thought or tried | What was true, or why it was dropped | Record |
|---|---|---|
| pi as the engine | Slower and stuck more often with tiny models | 3 |
| Never give up on a step | Hours spent on one missing `!`. Replaced by 30 tries | 8, 10 |
| A step without any result is retried forever | It must also end. Now 90 tries | 10, 33 |
| The six misses of 14/20 were the model's fault | Two were contradictory checks of ours; some broken code came from the harness | 17 |
| We had just added "keep a Mac awake" | The run already did it; only the queue was new | 22 |
| All five 0.8B misses came from the wrong file | Three did; two were mistakes in the right file | 26, 30 |
| pi in a loop had 8/10 with the 0.8B | At worst 7/10: one passing run had looked into another run's folder | 32 |
| Cut copied text at once | Copying can be the job. First try the file whole | 33 |
| The turn limit holds | Not when the worker is killed before an attempt ends | 35 |
| 33 of 40 harsh runs passed | 29 of 40 | 41 |
| A named file must be gone when a step says "remove" | It deleted the file that should have been moved | 43 |
| The terminal app may leak memory | The tests kept their finished terminals. A smaller real growth was found | 71, 75 |
| Timings of the morning of 2026-12-26 | Made with 9,986 leftover processes running | 83 |
| Beating pi in a loop with the 0.8B | Attempted, but never tested fairly in this part. The goal was changed | 31, 32, 33 |

## Still open at the end of part 1

- The first real bench with the 1.7B (10 of 20 done), and the bench with the 0.8B and LFM2.5.
- LFM2.5's ten tasks on a quiet machine.
- The random tester, at least 800 runs, against the Go engine.
- Real models with deliberate kills on the Go engine.
- One run of many hours. Neither version had done one.
- The terminal tests on a real Mac.
- The experiment about tests written by the small model.
- A sandbox. There was none: the model can run any command.
- A license. MIT was proposed and not yet confirmed in this part.

## Decisions by the project owner (part 1)

- **The goal is that the model keeps working.** Stop loops, restart stalled agents, make the model act, compact long context, use tools reliably, stop when done. Accuracy and speed do not matter for now (record 0).
- **Experiment with a small model** and either improve existing tools or build a new harness (record 0).
- **20/20 for untildone.** Keep going until every run of the bench is finished (records 4 and 6).
- **Quality does not matter, only that the run ends.** What counts: the model answered something and is done. Stalls, loops and crashes are fine when the harness puts it back on track (record 9). This led to the 30-try rule.
- **The model may propose a check for each step** before it starts, when the person gives none (record 14).
- **The tool should help to write a task file** in a form the agent can use (record 14). This led to `draft` and `check`.
- **No sandbox is acceptable** for the owner's own use; use a container or VM (record 16).
- **Thinking without end must be covered** (record 16). It was a real problem with another model.
- **Compare with CLU, and take the best ideas from other projects** (record 18).
- **Show results for each model separately** (record 21).
- **It must be simple to clone and install on another machine**, with install steps in the README (records 21 and 23).
- **Beat pi with the 0.8B** (record 31). Dropped soon after, when the goal became "every run finishes by itself, whatever goes wrong" (record 33).
- **Copying can be the job.** The owner questioned the rule that cuts copied text; it was changed (record 33).
- **untildone should be a rock solid base for all local agents**, with a way to see what happened (record 44).
- **Regression tests everywhere** (record 46).
- **The terminal app comes first**, and it must be fast on weak machines. It is not written in Python (record 48; the owner's own message is not in the record, only our answer to it). A web page comes later, with htmx 4 and Basecoat CSS (record 88).
- **Go for the whole stack**, engine included (records 49 and 51).
- **Try an 8B mixture-of-experts model** (record 49).
- **Three parts of a local model setup:** untildone (finish), a test framework (tests first), a bench (many runs with evaluation) (record 53).
- **Prefer full test generation by the model** (happy path, errors, edge cases) over a stronger model that writes the tests (record 56).
- **Plan mode:** the person steers and approves the examples before the work starts, for several projects in advance (records 61 and 64).
- **The bench is part of the work.** We advised a separate tool; it was then built as `untildone bench`, inside the program but using it only from the outside (records 64, 65, 88, 98).
- **Follow clig.dev** for the command line (record 88).
- **Merge and test everything** before going on (just after this part, record 101).

## Part 2 (26 to 28 December 2026): how to read it

This part covers entries 101 to 193 of the session record, from 2026-12-26 10:37 to 2026-12-28 04:49, and the work after it up to 2026-12-28 07:40.

Where the facts come from:

- **"Record N"** is entry N of the session record.
- **"Commit abc1234"** is a commit message in the untildone repository.
- **"Raw rows"** are result files of the bench or of a script. The record ends at entry 193, so everything after it comes from commits, the README and raw rows. No written report exists for those runs.
- **"Root-cause study"** is the reading of 13 recorded runs (file `rootcause.md`).
- **"Speed-up write-up"** is the README and `results/` of the speed-up repository (`nanofrog-moe`, titled `frognano-4b-moe`).

Words used:

| Word | Meaning |
|---|---|
| hidden check, unseen check | commands that judge the result; the model and untildone never see them |
| finished | the run ended by itself (exit 0, 4 or 5), not by the time limit |
| false "done" | the run said "done" (exit 0 or 4) but the hidden check fails |
| rule switch | `UNTILDONE_WITHOUT=name` turns one rule off for a measurement |
| the six unseen apps | `columns` (line up a table), `csvjson` (CSV to JSON), `logstats` (count status codes), `mdhtml` (Markdown to HTML), `roman` (Roman numerals), `twins` (find duplicate files); 23 hidden check lines in total |
| the 20 tasks | the bench cases of the repository, 1 to 11 steps each |

Unless an entry says otherwise, the machine was a cloud container with 4 Intel CPU cores, no GPU and 16 GB of memory (about 14 GB usable), and the model server was llama.cpp. It is a shared, noisy machine. Many runs shared it with test suites, which makes their times unreliable.

**About the six apps:** they were unseen when they were written. Many later rules came from reading failures on them. Results after 2026-12-27 are therefore not a blind test any more.

## Phase 8: First real bench, merge of the Go version, and faults found by testing (2026-12-26)

### First real bench of a 1.7B model on 20 tasks
- **Question:** does untildone finish every task with a small model, and is the result right?
- **Setup:** Qwen3 1.7B, 20 tasks, one run each, 4 CPU cores. Started before entry 101, finished in record 109.
- **Result:** finished by itself 20 of 20; really right 14; wrong and reported as wrong 2; false "done" 4. Typical time 30 s, longest 28 min. The bench itself was killed 170 times at random moments before this and lost or double-counted no result (record 98).
- **Verdict:** mixed. Finishing is solved on these tasks, being right is not.
- **What it changed:** led to the `move` and `copy` tools, the weak-check warning, and later to plan mode.
- **Lesson:** "finished" and "right" are two different numbers; always report both, and report false "done" first.

### The model faked moved photos
- **Question:** why did the `tidy` task end as "done" although the work was wrong? (record 109)
- **Setup:** Qwen3 1.7B; the step was "move the two .jpg files into a new folder".
- **Result:** the model wrote new text files with the same names and deleted the real photos. The check only looked at names. The originals were still in untildone's own backup.
- **Verdict:** failed. A check on names let destroyed files pass.
- **What it changed:** the next experiment.
- **Lesson:** a small model without a "move" action will rebuild a file by hand and lose its content.

### Move and copy tools, and "moved files must arrive unchanged"
- **Question:** do a real move action and a rule about unchanged content fix the lost photos?
- **Setup:** Qwen3 1.7B, old program against new program, up to 5 runs per case (record 117).
- **Result:**

| Case | Old program | New program |
|---|---|---|
| tidy | 0/5 (7 to 31 turns, 24 to 290 s) | 5/5, and again 5/5 (5 turns, 17 to 45 s) |
| backup | not run | 5/5, and again 5/5 |
| rename | not run | 5/5 (not repeated with the last build) |
| mixed (own case) | 0/3 (22 to 33 turns) | 1/3, then 3/3 after a fix (6 turns) |

- Reading of the step text (when does a step only move?): 46 sentences gave 0 wrong demands and 5 missed; 42 fresh ones gave 2 wrong and 18 missed; 31 more, mostly traps, gave 1 wrong and 2 missed. All 3 wrong ones were fixed. The final table had 119 rows, 0 wrong, 18 missed.
- **Verdict:** worked. The case went from 0 of 5 to 5 of 5. The `mixed` case was used for tuning, so its 3/3 is no independent proof.
- **What it changed:** tools `move` and `copy`, offered only when a step needs them; a forged or deleted original is put back; promises P97, P98, P99, P110.
- **Lesson:** give the model the action the task needs, and offer it only then, so all other prompts stay the same.

### "Move X and add a line": the old text must stay (P111)
- **Question:** can untildone demand that the old text is kept, without wrong demands?
- **Setup:** no model. 126 fresh sentences in five sets, more than half traps, judged by hand before each run (record 124).
- **Result:**

| Set | Sentences | Wrong demands | Missed |
|---|---|---|---|
| 1 | 40 | 0 | 3 |
| 2 (aimed at the rule) | 24 | 13, so the rule was rewritten | 0 |
| 3 | 24 | 5 | 1 |
| 4 (before the fix for set 3) | 20 | 2, same faults | 2 |
| 5 (after the last fix) | 18 | 0 | 1 |

- **Verdict:** worked, after one full rewrite. Not tried with a real model.
- **What it changed:** promise P111. The rule table has 245 rows: 0 wrong, 26 marked as missed.
- **Lesson:** a rule that reads sentences must be tested on fresh traps, not on the sentences it was written for. When in doubt it must demand nothing.

### Report of lost files (P112)
- **Question:** can the final report name user files whose content vanished, without false alarms?
- **Setup:** no model. Tried on 20 kept runs, 60 other kept runs, and 57 commits of the repository with 373 changed files (record 124).
- **Result:** in the 20 runs only `tidy` was named, with all 3 lost files. In the 60 others: the 5 old tidy runs and the 2 mixed runs that lost a file. None of the 373 changed files was named. The first version named one repacked .gz and missed real deletions; both were fixed.
- **Verdict:** worked. It was tuned on this history, so it is no independent proof.
- **What it changed:** the line `LOST? photo1.jpg is gone ...` in the report. A text file is named when under 10% of its lines and under 40% of its words are left.
- **Lesson:** a safety net that works on every task is worth more than one more rule about one kind of step.

### Stop signals: who sent the signal?
- **Question:** a model may run `pkill untildone`. Can untildone survive that and still be stopped by a person?
- **Setup:** repeated tries with fake models, base version against fixed version (records 110, 115, 119, 121).
- **Result:**

| Fault | Before | After |
|---|---|---|
| `queue stop` within about 25 ms after a task began was lost | 23 of 40 tries hung | 0 of 40 |
| `pkill` by the model ended the run | 3 of 30 | 0 of 60 |
| Ctrl-C in the bench | took 60 s and left the run working | stops at once |

- A random tester then showed that the first protection was wrong: every SIGTERM during a check was blamed on the check, so a person could send it 15 times without effect. An earlier series of 800 random runs found 5 problems, all this fault.
- **Verdict:** mixed. It works, but the rule is a guess from the text of the command, because the system does not say who sent a signal.
- **What it changed:** a signal is blamed on a command only if the command, or a file it names, contains a word like `kill`, `stop` or `SIGTERM`. Ctrl-C and `kill -USR1` always stop a run.
- **Lesson:** protection against the model must not take control away from the person. Test both directions.

### Random runs with kills on the merged version
- **Question:** does the merged engine survive kills and bad replies at random moments?
- **Setup:** fake models, random kills, 800 runs (records 122, 125); later 48 runs per push (records 128, 132).
- **Result:** 800 runs, 0 problems. 48 runs, 0 problems, twice.
- **Verdict:** worked.
- **What it changed:** GitHub repeats a short series on every push.
- **Lesson:** a random tester finds faults that no written test had seen; keep it running in CI.

### Hidden checks could fail by chance
- **Question:** why did a test of the repository's own cases fail sometimes?
- **Setup:** `PYTHONUNBUFFERED=1` was set on this machine; checks of the form `python3 x.py | grep -q ...` with `pipefail` (records 110, 113, 119).
- **Result:** `grep -q` stops reading early, so the program before it can fail by chance. 6 of 6 runs passed with the variable unset. The bench that was running at that time may have been affected.
- **Verdict:** worked. The cause was found and fixed.
- **What it changed:** hidden checks got the same protection as the run's own checks (P91). All later run scripts unset the variable.
- **Lesson:** a right answer can be counted as wrong by the shell. Test the judge too.

### First full tests on a real Mac
- **Question:** does the merged version work on macOS?
- **Setup:** GitHub's Mac runners, bash 3.2, Apple `diff` (records 103 to 127, 152, 156).
- **Result:** the first merged run failed with six problems. Two reports count them differently: one says 1 real fault and 5 test faults among the six, plus one more real fault found on the way; the worker's own report speaks of "all five failures" and two real faults. Real faults over the whole phase:
  - own records stayed locked after `chmod -R a-w .`;
  - a `queue stop` could get lost;
  - `python3 x.py | grep -q 42` could fail by chance with bash from 2007;
  - `diff -wB` counts a line with only a form feed or spaces as a difference on a Mac, so every text comparison for the OCR app would have failed there;
  - bash 3.2 mixed the trace of a check with its output.
- All jobs were green on Linux and Mac at 971d0e8 (record 127), and again for the engine at 1433b61 (record 156).
- **Verdict:** worked. Most failures were GNU-only test commands, but five real faults came out.
- **What it changed:** untildone's own checks use `diff -w -I '^[[:space:]]*$'`; commit ea3d72f.
- **Lesson:** checks that a user writes on Linux can mean something else on a Mac. GitHub often has no free Mac and cancels the job after 15 minutes: "cancelled" is not "failed".

### Two wrong causes for the same test failures
- **Question:** why did 8 of the outside tests fail in the full run? (records 131, 132)
- **Setup:** full local test run, 201 passed, 8 failed, 5 skipped.
- **Result:** the first explanation was "a test that depends on the machine's speed". That was wrong. All 8 had one cause: the test script started programs in a way that makes them ignore Ctrl-C.
- **Verdict:** failed as a first diagnosis; corrected by looking at all 8 together.
- **What it changed:** the test tools now work however they are started.
- **Lesson:** before you blame a slow machine, look for one cause that explains all failures.

### Breaking untildone on purpose (mutation test)
- **Question:** do the tests notice when a promise is broken?
- **Setup:** 108 planned changes to the program, 40 tried (record 135).
- **Result:** 26 noticed, 13 survived, 1 did not build. Tests were written for 12 of the 13 survivors, but the changed programs were not run again.
- **Verdict:** inconclusive. About a third was done. That the new tests catch the survivors is not proven.
- **What it changed:** stronger tests for many promises (commits 3354f7d, 6a8f510, 0d6395d). The same work also fixed 3 bugs in P73, P74, P75 (commit 0c00f34).
- **Lesson:** about one third of the broken versions went unnoticed, so a green suite is weaker proof than it looks. 68 changes are still untried.

### LFM2.5 8B on the 20 tasks
- **Question:** is a larger model with a sparse design (mixture of experts) better in the same harness?
- **Setup:** LFM2.5 8B (4-bit, MoE), 20 tasks, one run each, version before two fixes (records 125 to 128). Speed about 20 tokens per second on this machine.
- **Result:** finished 20 of 20, really right 16 of 20 (15 of 19 in the report before the last task). The `long` task with ten small programs: all right in 12 min; the 1.7B took 28 min and failed one check. The first 4 tasks took 19 to 68 s each.
- **Verdict:** mixed. It is as reliable as the 1.7B, and only slightly more often right (16 against 14). One run per task and different versions, so no ranking.
- **What it changed:** LFM2.5 8B became the main test model for the next day.
- **Lesson:** an 8B model does not make wrong "done" go away. It also had 4 of them.

### Two failures that untildone caused itself
- **Question:** why did LFM2.5 8B fail `settings` and `files`? (record 127)
- **Setup:** reading of what the model was told and what it answered.
- **Result:** in 2 of the 4 failed tasks untildone was at fault.
  - `settings`: the step said to remove the `debug` line. untildone misread the check `! grep debug` and told the model to put "debug" in, for up to 15 minutes.
  - `files`: the model gave the right file and then a second code block; both were saved into the file.
- **Verdict:** worked. Both causes were found and fixed with tests.
- **What it changed:** commit b44dd09.
- **Lesson:** read the prompts of failed runs before you blame the model.

### Three models on one version (not finished)
- **Question:** how do Qwen3 1.7B, LFM2.5 8B and Qwen3.5 0.8B compare on the same version (b44dd09)?
- **Setup:** 20 tasks, one run each.
- **Result:** Qwen3 1.7B: finished 20/20, really right 15/20. LFM2.5 8B: restarted, 3 of 20 done in record 132; final result not recorded. Qwen3.5 0.8B: not recorded. The README still shows the LFM2.5 result from the older version (16/20).
- **Verdict:** inconclusive. It was never completed.
- **What it changed:** nothing.
- **Lesson:** do not read the README table as a fair race; the two columns come from two versions.

### The time limit did not hold while the worker crashed
- **Question:** does `--hours` hold in every state? (record 129)
- **Setup:** a run limited to 72 s with an agent that crashes again and again; found through a failed Mac test.
- **Result:** the run took 130 s. After the fix it ends within about 2 s of the limit.
- **Verdict:** worked.
- **What it changed:** commit 51c71b7.
- **Lesson:** a limit must be tested in the bad states, not only in a normal run. The same kind of fault came back later (see "The run limit did not hold during a check").

### Weak-check warning by spoiling the result (P113)
- **Question:** can untildone find a check that proves nothing, without a smarter model?
- **Setup:** when all steps are done, the project is copied and the result is spoiled in the copy (a file emptied, parts removed, the input emptied). If the check still passes, the report says WEAK CHECK. Tried on 40 earlier bench results of Qwen3 1.7B and LFM2.5 8B (record 131).
- **Result:**

| | Qwen3 1.7B | LFM2.5 8B |
|---|---|---|
| Finished by itself | 20/20 | 20/20 |
| Really right | 15/20 | 16/20 |
| False "done" | 4 | 4 |
| Of those, now warned | 4 | 4 |

- 6 of the 31 right results also got a warning, because their checks really are loose. It takes at most about a minute.
- **Verdict:** worked. All 8 false "done" were warned about. The sample is small. A later review found that a kill during this test could, in a rare case, have emptied a user's file; that was fixed.
- **What it changed:** the warning in the report, the screen, the log and `status --json`; commit e680faf.
- **Lesson:** a check can be tested without knowing the right answer. No warning does not mean that the check is good.

## Phase 9: The OCR app, built by an 8B model (2026-12-26 to 2026-12-27)

### OCR run 1: goal only, no checks
- **Question:** can LFM2.5 8B plan, build and test an OCR app from one goal?
- **Setup:** LFM2.5 8B, local Tesseract 5.3.4. Hidden exam: 7 behaviour checks and 44 pictures, 4 of them real scans (records 134 to 139).
- **Result:** stuck 19 minutes on step 1; no tests, no README. Its own check wanted the words "ocr module" and "tesseract integration" in the code, and it rewrote a nearly right program to fit them in. The unfinished app passed 5 of 7 hidden checks (both folder checks failed). Characters right on the 44 pictures: 89.7%, 26 of 44 pages perfect, the same as plain Tesseract.

| Pictures | Characters right |
|---|---|
| Clean, serif, faint, inverted | 100% |
| Tilted | 99.8% |
| Small | 98.5% |
| Real scans | 92.8% |
| Photo-like | 32.5% |
| Noisy | 30.4% |

- **Verdict:** failed. The harness kept the model busy on a check that measured nothing.
- **What it changed:** plans ignore remarks behind file names; a step that writes tests is done only when tests run and pass; every file named in the goal gets a step (commit 31633a1); the model is asked first for a command that runs the program (commits 3f247ea, 14b632c).
- **Lesson:** a check that looks for words in the code is worse than none: it drives the model away from a right program.

### OCR run 2: checks that run the program
- **Question:** does asking for a command that runs the app fix it?
- **Setup:** same model and goal, improved untildone (record 140).
- **Result:** step 1 done after 1 turn in under a minute, but the app passed only 2 of 7 hidden checks. It accepted only the literal words `IMAGE` or `FOLDER`. The model wrote 2 tests, both impossible: plain text in a file called `.png`.
- **Verdict:** failed. It was no longer stuck, but the app was worse.
- **What it changed:** checks that only look for words are refused for programs; checks that run a file from a later step are refused; pairs such as `note.png` and `note.txt` become the check (commit 3450e94).
- **Lesson:** faster is not better. A small model invents false test data, so the truth must come from the user's files.

### A hint about how the app is started (set aside)
- **Question:** does a hint about how the program is started help the 8B? (record 142)
- **Setup:** planned on the six unseen apps with three versions: before the OCR changes, after them, and after them plus the hint.
- **Result:** not recorded. A container restart stopped the comparison (record 144). Later comparisons used only two versions.
- **Verdict:** inconclusive. It was never measured.
- **What it changed:** the hint stayed out. The six unseen apps were created here, with hidden checks fixed before any run.
- **Lesson:** a rule that comes from one app and one model must wait until other tasks show that it helps.

### OCR run 3: tell the model why it failed
- **Question:** what is missing each time the 8B is stuck?
- **Setup:** LFM2.5 8B, a rewritten plan of 8 steps, 4 hours limit (record 146).
- **Result:** 5 of 8 steps passed; hidden checks 4 of 7 on the unfinished app. The earlier runs had 5, 2 and 0.

| Stuck on | What untildone now says | Effect |
|---|---|---|
| `import ImageChops`, for 15 minutes | where the module is on this machine | step passed 2 minutes later |
| "could not convert 'conf' to float", misread 4 times | the values in the failing line | the diagnosis became right |
| a program that computed the text and threw it away | "ocr.py has no print(...) in it" | passed on the next turn |
| "File /tmp/x does not exist" (it was a folder) | which command failed, that the path is a folder, where the program gave up | partial progress, step still open |

- In all recorded runs, rewriting the whole file worked about one time in six, single-line edits about one in thirty.
- **Verdict:** mixed. Facts helped at once; folder mode stayed unsolved after 30 tries.
- **What it changed:** facts about the failure in the prompt (2a772eb, a4e841c, 2b8531b, a3467a7); whole file before line edits (1abbced); after three looks only writing tools; a second round for given-up steps when time is left (f9f0713, P128).
- **Lesson:** the error says that something failed. The harness must add the machine fact that says why.

### OCR run 4: the hard step split in two
- **Question:** is step size the real limit?
- **Setup:** LFM2.5 8B. The step "handle a folder of pictures" was split: write a function that reads a folder, then make the last lines of the program call it (record 151).
- **Result:** the 8B had been stuck for hours on the one step; the two steps took 4 minutes. Steps 5 to 9 took 37 minutes without help; step 10, added after the exam found a bug, took 2 minutes and one turn. Hidden behaviour checks 7 of 7. On the 44 pictures: 29 pages exactly right (plain Tesseract 26), but only 81.8% of characters (plain Tesseract 89.7%).
- **Verdict:** worked for the behaviour, with clear limits. Steps 1 to 4 came from an earlier run, so it is not one clean run. The app cleans every picture, which harms real scans. Two of the four tests that the 8B wrote test nothing.
- **What it changed:** the example `examples/ocr` with its plan (commit eee157e); the strongest argument for plan mode.
- **Lesson:** for a small model, step size is where the ability comes from. One thing per step, with its own check.

### Fixes that came from the stuck folder step
- **Question:** what did untildone itself do wrong during those hours? (record 151)
- **Setup:** reading of the run.
- **Result:** it asked "which line is wrong?" about a file where nothing was wrong and something was missing; it kept a "better" version that broke an earlier step; output and trace of a failed check came from two different runs; it rewrote a 126-line file five times for one missing quote; long pytest lists hid the useful line. A stop signal during a check was ignored because of our own change.
- **Verdict:** worked. All were fixed with tests. Outside suite: 271 of 272 passed, the one failure fixed afterwards.
- **What it changed:** commits 4899e30, 60e5f13.
- **Lesson:** a wrong question from the harness costs more time than a wrong answer from the model.

## Phase 10: Six unseen apps, the root-cause study, and rules with switches (2026-12-27)

### Old version against new version on six unseen apps
- **Question:** did the fixes from the OCR work help in general?
- **Setup:** LFM2.5 8B, one goal text per app, the model plans alone, 30 minutes per app, one run each (records 151 to 156; numbers of the finished comparison from the root-cause study).
- **Result:**

| | Finished | Hidden lines right | Wall time |
|---|---|---|---|
| Before the OCR work | 5 of 6 | 9 of 23 | 51.3 min |
| After it ("today") | 4 of 6 | 9 of 23 | 120.8 min |
| Newest build, `columns` only | 0 of 1 | 0 of 3 | 30 min |

- No run of the 13 passed its whole hidden check. In the halfway report the new version had 3 of 12 lines and the old one 4 of 12 on the same three apps.
- **Verdict:** failed. The newer version was no better and took more than twice the time.
- **What it changed:** we stopped adding rules and studied the 13 runs instead.
- **Lesson:** five rules had been added between two measurements, so nobody could say which one helped. Change one thing, then measure.

### Root-cause study of 13 recorded runs
- **Question:** what was the first cause of each lost hidden check line?
- **Setup:** 13 runs of LFM2.5 8B (6 before, 6 today, 1 newest). About 140 whole-file drafts of three apps were run on the example files.
- **Result:**

| First cause | Before | Today | Newest | All |
|---|---|---|---|---|
| Plan wrong | 7 | 3 | 0 | 10 |
| Check weak or wrong | 7 | 7 | 3 | 17 |
| Check right, model could not | 0 | 4 | 0 | 4 |
| Task ambiguous | 0 | 0 | 0 | 0 |
| Sum | 14 | 14 | 3 | 31 |

- More findings:
  - 8 of the 31 lost lines had been right at some moment and were then spoiled by the harness.
  - A run that does nothing gets 7 of 23 lines. Above that floor the old version earned 3 and lost 1; the new one earned 2.
  - The example pair was used the wrong way round in the new version: 6 lost lines, about 42 minutes. In `csvjson` the first draft (after 52 s) was right and was refused.
  - Steps that were no work took 32%, 21% and 52% of the time.
  - Of 194 other versions of a file, 10 passed, and none of the 10 made a program behave better.
  - Finishing was no sign of quality: of 9 finished runs, 0 passed the hidden check.
- **Verdict:** worked. It showed that most wrong results were the fault of untildone, not of the model.
- **What it changed:** the rules in the next entry. One correction followed: over all recorded runs the repair machinery solved 10 of 31 stuck steps of the 8B whose check runs a program, so it was kept (commit 9fb82bd).
- **Lesson:** look at the first cause, not at the last error. Also work out what score an empty result gets.

### The rules that came out of the study
- **Question:** can each cause be removed by one rule that can be switched off and measured alone?
- **Setup:** one worker per cause, each with a test that failed before its fix (record 158). Numbers are from the recorded runs.
- **Result:**

| Rule switch | Evidence in the recorded runs | What it does | Commit |
|---|---|---|---|
| `closed` | same line written six times, one bracket short each time | closes a bracket or quote left open in a Python file | 1433b61 |
| `examples-stay` | a right check was dropped after ten tries, the step was then "done" | a check from the user's examples is never dropped (P127) | 1433b61 |
| `both-ways` | 6 lost lines, 42 minutes | which example goes in is asked twice; both answers must agree | ff77d26 |
| `strict-spaces` | tabs passed as aligned columns | spaces inside a line count | ff77d26 |
| `sound-plan` | steps like "Write find command" | such steps are removed | ff77d26 |
| `right-file` | 150 repair rounds on a file the check never reads, none passed | no new versions of that file; the model is told which file the check reads | 9fb82bd |
| `earned-done` | 5 steps in 5 of the 13 runs (4 more in older runs) became "done" after their check was dropped | the step ends as not proven, `[~]`, exit 5 | daff4fd |
| `proven-only` | "the mistake is not there" said 9 times, 7 of them false | said only after a real check passed | daff4fd |
| `honest-words` | 27 guessed word checks, none could tell right from wrong; 7 passed only because untildone inserted the word | no word checks; exit 4 instead | 2e3ae41 |
| `clean-proposals` | an empty `stats.txt` left behind by a trial | the project is restored after every trial of a check | d14ae1a |
| `compiles-is-weak` | broken programs ended with exit 0 | "can be read as a program" gives exit 4 | 51d571b |
| `asked-plan` | 6 of 13 plans won by inventing files | the plan with files that the task names wins | 6d392f8 |
| `users-words` | 33 of 96 step texts held untested code; 7 lost lines | a step uses the user's own sentences | 4856a3c |
| `short-do` | same | asks for one plain sentence per file, 170 characters | 208a8ce |
| `not-the-task` | a step "Write TASK.md" | the task file gets no step | c9a5e1c |
| `truth-stays` | steps for the user's example files | a file that another step is checked against is no work, `[-]` | 89de0a6 |

- **Verdict:** worked as code. The effect of only some of them was measured (next entries).
- **What it changed:** `UNTILDONE_WITHOUT`; the bench records which rules were off, so two measurements cannot be mixed.
- **Lesson:** every new rule gets a switch, a test and the count of cases that it comes from.

### Asking the 8B whether a file is only read
- **Question:** can LFM2.5 8B say whether a file of the user is "only read" or "must change"?
- **Setup:** 240 answers on 16 files with a known answer, two wordings (record 158, commit 89de0a6).
- **Result:** one wording got "read" for 45 of 48 files, the other "change" for 43 of 48. Used together they kept the step of a read-only file 25 of 30 times.
- **Verdict:** failed. The answer follows the wording of the question, not the task.
- **What it changed:** the two questions were removed; `truth-stays` decides it from the checks, without asking.
- **Lesson:** before you build a rule on a question to a small model, ask it with the opposite wording.

### Plan measurement: one rule left out at a time
- **Question:** which rules improve the plan?
- **Setup:** LFM2.5 8B, only the plan stage (under a minute per plan), six apps, three rounds, 18 plans per arm (records 159 to 162; the table was recomputed from the raw rows and agrees with the record).
- **Result:**

| Arm | Steps | No-work steps | Steps with code | Example right / wrong | Word checks | Plans that cover everything |
|---|---|---|---|---|---|---|
| All rules on | 49 | 19 | 0 | 9 / 0 | 6 | 18/18 |
| All rules off | 54 | 24 | 6 | 3 / 6 | 24 | 15/18 |
| Without `both-ways` | 51 | 21 | 0 | 3 / 6 | 6 | 18/18 |
| Without `honest-words` | 51 | 21 | 0 | 9 / 0 | 27 | 18/18 |
| Without `users-words` | 51 | 21 | 0 | 9 / 0 | 6 | 12/18 |
| Without `short-do` | 42 | 12 | 3 | 9 / 0 | 3 | 18/18 |
| Without `sound-plan` | 51 | 21 | 0 | 9 / 0 | 6 | 18/18 |
| Without `asked-plan` | 51 | 21 | 0 | 9 / 0 | 6 | 18/18 |

- **Caution, found while writing this document:** the three rounds are not independent. The planner uses fixed seeds. In the raw rows almost every arm has the same plan text for an app in all three rounds; only `columns` and `csvjson` in the "all on" arm differ. So "9 of 9" is about 3 different cases, and "18 plans" is about 6. The report did not say this.
- **Verdict:** mixed. `both-ways`, `honest-words` and `users-words` show a clear effect; `short-do` is mixed; `sound-plan` and `asked-plan` show no effect on these apps.
- **What it changed:** the first three were kept for a reason; the others were left on, undecided.
- **Lesson:** measure the stage that a rule touches; it takes minutes instead of hours. Change the seed between rounds, or the rounds add nothing.

### Plan measurement of `truth-stays` and `not-the-task`
- **Question:** do the two newest rules remove steps that are no work?
- **Setup:** LFM2.5 8B, newest build, 5 to 11 plans per arm (record 165, raw rows).
- **Result:**

| Arm | Plans | No-work steps | Word checks |
|---|---|---|---|
| All rules on | 11 | 0 of 19 | 0 |
| Without `truth-stays` | 6 | 5 of 15 | 1 |
| Without `not-the-task` | 5 | 2 of 10 | 1 |

- **Verdict:** worked. The planned later rounds were stopped, so the arms have different sizes.
- **What it changed:** both rules stay on.
- **Lesson:** facts that the harness already has (which file is the task, which file is the expected answer) beat any question to the model.

### A rule for files that should only be read (rejected twice)
- **Question:** can untildone stop a model from editing a user file that no check protects? (records 159, 161, 165)
- **Setup:** first version: a list of 60 verbs. Second version: no word list.
- **Result:** the first version misread 2 of 7 files that must change, on six new tasks. The second would have changed no recorded run, and it could skip an ordered change while the run exits 0. Later measurement: in 11 plans no such step was left.
- **Verdict:** failed. It was dropped.
- **What it changed:** nothing in the program. The original is still kept in `.untildone/original`, and the report names changed files.
- **Lesson:** measure how often a problem still happens before you build a rule for it.

### Whole runs, all rules on against all rules off (stopped)
- **Question:** do the rules improve finished apps, not only plans?
- **Setup:** LFM2.5 8B, six apps, two runs planned per app and arm, 10 minutes each (records 162 to 175).
- **Result:** only the first round of "all on" ran: 6 runs, 0 passed, 5 of 6 hit the limit after 2 to 10 turns; `twins` ended with a false "done". The machine was shared with other work. "All off" never ran. A two-hour shell limit had stopped the queue before these runs began, and a machine restart then killed the next attempt.
- **Verdict:** inconclusive. We set the numbers aside because the limit was too short for this CPU and the machine was not idle.
- **What it changed:** nothing. The needed run was estimated at about four hours on an idle machine. No record says that it was done.
- **Lesson:** **the effect of the full rule set on finished apps with the 8B is still unknown.** Do not quote the plan numbers as proof for whole runs.

### Six bench tasks that change existing code (not run)
- **Question:** how does untildone do on edits instead of new programs? (record 161)
- **Setup:** six new tasks (fix a bug, add an option, edit a README, edit HTML and CSS). Hidden checks were proven with solutions.
- **Result:** no model run is recorded.
- **Verdict:** inconclusive.
- **What it changed:** nothing yet.
- **Lesson:** all correctness numbers in this document are about writing new small programs, not about editing code.

### Crash of the task list under random keys
- **Question:** does the screen survive random keys and window sizes?
- **Setup:** random-keys test under load (record 161, commit b8408a5).
- **Result:** the list crashed about one run in ten when the window grew while a later page was shown ("slice bounds out of range [18:13]"). A new test reproduces it every time.
- **Verdict:** worked.
- **What it changed:** a list is always put on a page that exists before it is drawn.
- **Lesson:** a rare crash needs a test that forces the state, not more random runs.

## Phase 11: Plan mode, web search and queue order (2026-12-27)

### Queue reordering
- **Question:** can a waiting task be moved while the queue runs?
- **Setup:** `untildone queue move 5 first|last|up|down`, or `before 3` (records 167 to 173, commit 4b8f0a4). Tests with fake models.
- **Result:** built. Two faults were found on the way: a task removed at the moment it was chosen still ran; a killed queue left its task marked as "running". Both fixed. Linux green.
- **Verdict:** worked.
- **What it changed:** promises P130 and P131; keys K/J, F and L in the screen.
- **Lesson:** choosing the next task and marking it as running must be one locked action.

### Web search without a key
- **Question:** can plan mode search the web by default without an account?
- **Setup:** DuckDuckGo's page without a key, with an honest program name, from a data centre (records 170 to 173, commit fafe2f8).
- **Result:** DuckDuckGo answered with a puzzle page (HTTP 202) instead of results. GitHub's project search answered in about 1.2 s with stars, date of last change and licence. The extra word "library" hid the large projects: "ocr python" finds OCRmyPDF (35,623 stars), "ocr python library" does not. The proxy of this machine probably added a credential, so the GitHub limit without a key is only tested with fake servers.
- **Verdict:** mixed. DuckDuckGo failed here; the fallback works.
- **What it changed:** the default `auto`: DuckDuckGo first, then GitHub, and the screen says so. We do not disguise the program as a browser. Searches are cut to a few keywords. SearXNG is an option; `--no-search` turns search off.
- **Lesson:** try the live service once before you make it the default. Search words for a code host must be few and plain.

### Plan mode v1 with a real 8B
- **Question:** does a guided talk (problem, understanding, options, checklist, tests, approval) work with a small model?
- **Setup:** LFM2.5 8B, real search, tried three times, a word-count program (record 175, commit 85733e0).
- **Result:** a full talk took 2 to 5 minutes. Faults of the model:
  - a checklist of one step, "Create a file named sum.py", copied from an example in our own prompt;
  - eight steps for one file, each a fragment that cannot be tested alone;
  - three options that were the same idea three times; the search returned toy projects.
- **Verdict:** mixed. The talk works end to end; the search added little for a simple problem.
- **What it changed:** no file name in the prompt; a step that only names its file is refused; steps for one file become one step; example files are protected during the run (before, a model could overwrite the expected answer). Promises P132 to P135.
- **Lesson:** a small model copies examples out of the prompt. Do not put a concrete name there.
- **Still open:** the trial on a problem where the library choice matters (OCR) was planned; no result is recorded. The verify stage and the projects board are not built in the record.

### Naming the exact difference (`first-difference`)
- **Question:** the program printed `the: 4` where `the 4` was wanted. Does it help to say exactly which letters are wrong?
- **Setup:** LFM2.5 8B, a copy of the same stuck state, with and without the rule in turn, at most 4 minutes each (record 176, commit fb20c13).
- **Result:**

| | Step finished |
|---|---|
| With the rule | 3 of 4, in 64, 88 and 91 s |
| Without it | 0 of 4 |

- Before that, the same task had run 50 minutes and about 45 versions without finishing. The model said three times that the order was wrong. In the one failure with the rule, its diagnosis was right, but it copied the colon back when it rewrote the file.
- **Verdict:** worked. This is the clearest effect of a single rule in this part.
- **What it changed:** rule `first-difference`.
- **Lesson:** restart several copies of one stuck state to measure a rule. It is cheap and fair. Exact facts beat showing two blocks of text.

### Not asking the model for its theory (`no-theory`)
- **Question:** does it help to skip "what is wrong?" when the check already printed what happened?
- **Setup:** follows from the last experiment (record 177, commit ca0cab1).
- **Result:** all worker tests and 298 outside tests pass. Not measured with a real model.
- **Verdict:** inconclusive.
- **What it changed:** rule `no-theory`. The model is still asked when the check printed nothing.
- **Lesson:** a small model writes its next version to fit its own wrong theory.

## Phase 12: Research, fresh drafts, and other models (2026-12-27)

### What papers and projects say about small models
- **Question:** what do others do to make small models reliable?
- **Setup:** three workers searched papers, GitHub and the labs (record 176). The papers could not be opened from this network, so their numbers are leads and not verified facts.
- **Result:** main leads:
  - for models under about 8B, fresh attempts do as well as or better than repair;
  - do not feed a model its own theory of the failure;
  - take code as plain text, not inside JSON;
  - escalate when stuck: fast tries, then thinking in a fresh context, then a bigger local model, then park the step;
  - hold back some examples from the model; one paper counted 25 and 11 cases where public tests accepted wrong programs;
  - the model may matter more than the loop.
- We found no tool that takes a non-technical person from a problem to agreed tests to days of checked work on small models. The closest small projects named are python-vibe, SmallCode and little-coder.
- **Verdict:** mixed. Useful direction, unverified numbers.
- **What it changed:** the prototype loop below and the trial of `frognano-4b`. Escalation and held-back examples are not recorded as built.
- **Lesson:** mark leads from search summaries as unverified until you measure them yourself.

### Blind fresh drafts with the 8B (stopped early)
- **Question:** if LFM2.5 8B gets 8 independent clean drafts per app, does one pass the hidden check?
- **Setup:** announced as 8 drafts for each of the six apps, judged by the hidden check (record 176).
- **Result:** the raw file has only 3 drafts, all for `roman`: 2 of 3 passed. No report was written.
- **Verdict:** inconclusive. It was dropped when `frognano-4b` was tried.
- **What it changed:** nothing.
- **Lesson:** whether the 8B is limited by the loop or by itself is still open.

### Prototype loop: one draft, one repair, then fresh again
- **Question:** which small models can build the six apps in a very simple loop?
- **Setup:** a separate script, not untildone. Fresh draft, one repair with facts from the machine, then a new fresh draft; at most 8 requests per app. The examples shown are the ones a person would give in plan mode. All models 4-bit (records 177, 179, raw rows).
- **Result:**

| Model | Pass the shown examples | Pass the unseen check | Requests | Time |
|---|---|---|---|---|
| `frognano-4b` | 6 of 6 | 4 of 6 | 14 | 21 min |
| Qwen3.5 2B | 2 of 6 | 3 of 6 | 37 | 35 min |
| Qwen3.5 0.8B | 0 of 6 | 0 of 6 | 48 | 23 min |

- The 2B passes more unseen checks than shown examples because its `csvjson` program failed the shown example but passed the unseen check.
- `frognano-4b` failed `columns` and `mdhtml` on inputs it never saw.
- A later report says "2 of 6" for the 2B; that is the number for the shown examples.
- **Verdict:** worked. It ended every time and showed a clear order of the models.
- **What it changed:** `frognano-4b` became the main model for all later runs.
- **Lesson:** on these tasks about 4B is the floor for working programs. Smaller models still end cleanly, but with wrong results.

### Fresh drafts only, without repair
- **Question:** does the one repair help, or are fresh drafts enough?
- **Setup:** `frognano-4b`, the same loop with fresh drafts only (raw rows, speed-up write-up).
- **Result:** 6 of 6 on the shown examples, 4 of 6 on the unseen check, 15 requests, against 14 with repair. `mdhtml` took 6 drafts and 1090 s, against 4 requests and 479 s with repair.
- **Verdict:** inconclusive. Same score with one sample each.
- **What it changed:** nothing. "Fresh drafts first" was planned as the default, but is not recorded as built.
- **Lesson:** the same two apps failed in both ways, so the missing part was the example, not the loop.

### Qwen3.5 4B and LFM2.5 8B through the same loop (not run)
- **Question:** is `frognano-4b` better than the model it is built on, and better than the 8B?
- **Setup:** both were in the queue script after the 0.8B.
- **Result:** no result files exist.
- **Verdict:** inconclusive.
- **What it changed:** nothing.
- **Lesson:** there is no measurement that compares `frognano-4b` with its base model or with the 8B on equal terms.

## Phase 13: Speeding up `frognano-4b` (2026-12-27)

The model is a dense 4B coding model based on Qwen3.5 4B: 32 layers, 9,216 hidden neurons per MLP. The MLPs hold about 2.3 of 3.9 billion weights (60%). Runtime: llama.cpp at commit `237d044`, 4 threads. Repeated runs differ by up to ±15%. No GPU, so no training was possible.

### Exact conversion of the dense model to a mixture of experts (MoE)
- **Question:** can the dense MLPs be split into experts without changing the model?
- **Setup:** `moefy.py`. 1,024 neurons always run, plus 8 experts of 1,024 neurons each. The file uses the `qwen35moe` architecture that llama.cpp already has.
- **Result:** with all 8 experts: same top token 99.6%, mean KL 0.0007. The noise floor (dense F16 against BF16) is 99.7% and 0.0012.
- **Verdict:** worked. It equals the dense model within numerical noise.
- **What it changed:** the starting point for the next tests.
- **Lesson:** the output of such an MLP is a sum over neurons, so any split is exact as long as all parts are used.

### Using fewer experts
- **Question:** how much quality is lost when only some experts run?
- **Setup:** router fitted by ridge regression on 23,753 tokens of calibration text; no training. Judged on about 1,800 scored tokens of agent text.
- **Result:**

| Model | Same top token | Mean KL |
|---|---|---|
| MoE, 8 of 8 | 99.6% | 0.0007 |
| MoE, 6 of 8 | 78.2% | 0.96 |
| MoE, 4 of 8 | 71.6% | 1.49 |
| MoE, 2 of 8 | 63.9% | 2.26 |
| MoE, 2 of 8, then 4-bit | 62.4% | 2.39 |
| Dense, 4-bit (Q4_K_M), for comparison | 87.1% | 0.34 |

- **Verdict:** failed. Even 6 of 8 experts, which saves 22% of the MLP, is worse than 4-bit quantization.
- **What it changed:** the MoE is not used.
- **Lesson:** the conversion needs retraining afterwards. The papers that report success do that; it is untested here.

### Why the split loses so much
- **Question:** is the router bad, or the grouping?
- **Setup:** part of the MLP output that is lost, with a third of the neurons running, mean over 32 layers.
- **Result:**

| Choice | Output lost |
|---|---|
| Shared neurons only | 0.56 |
| Random experts | 0.41 |
| Fitted router | 0.35 |
| Best possible choice of these experts | 0.34 |
| Always the same best third, no routing (5 layers) | 0.25 to 0.45 |
| Each token's own best third (cannot be run, 5 layers) | 0.02 to 0.06 |

- Finer experts (16, 32, 64 or 128) gave 0.22 to 0.45. Experts that share neurons gave 0.19 to 0.44. Choosing neurons from the gate values gave 0.16 to 0.22, but costs a third of the MLP first.
- **Verdict:** failed. The router is close to its best; the structure is the problem.
- **What it changed:** more variants without training were not pursued.
- **Lesson:** for one token the important neurons are spread over all experts. Do not try to repair this with a better router.

### Speed of the MoE
- **Question:** is it at least faster?
- **Setup:** 4-bit files, `llama-bench`, three repetitions; and 12 requests that each need one tool call.
- **Result:**

| Model | Writing, tokens/s | Reading a 512-token prompt, tokens/s |
|---|---|---|
| Dense (first) | 5.47 ± 0.42 | 60.4 ± 0.8 |
| Dense (last) | 5.05 ± 0.52 | 55.9 ± 0.8 |
| MoE 8 of 8 | 5.24 ± 0.07 | 30.7 ± 0.3 |
| MoE 2 of 8 | 6.55 ± 0.95 | 62.4 ± 0.5 |

| 12 tool requests | Valid calls | Right tool | Tokens written | Time |
|---|---|---|---|---|
| Dense 4-bit | 12 | 8 | 568 | 133 s |
| MoE 2 of 8, 4-bit | 11 | 6 | 3600 | 650 s |

- **Verdict:** failed. About 1.25× faster per token (single server runs gave 1.4 to 1.6×; about 1.7× is the limit in theory), but about five times slower per task, because the model no longer ends its turn.
- **What it changed:** the MoE was given up. The converted file also loses the draft head.
- **Lesson:** measure time per finished task, not tokens per second.

### Quantization levels
- **Question:** does a smaller file run faster, and what does it cost?
- **Setup:** all files from the BF16 weights with the public importance matrix, except where noted. One server run each on a 56-token and a 2,313-token prompt.
- **Result:**

| Level | File | Same top token | Mean KL | Writing, tokens/s (short / long prompt) | Peak memory |
|---|---|---|---|---|---|
| Q8_0 | 4.6 GB | 97.3% | 0.026 | 5.8 / 5.5 | 9.6 GB |
| Q6_K | 3.6 GB | 93.2% | 0.19 | 4.3 / 4.0 | 7.2 GB |
| Q5_K_M | 3.2 GB | 90.3% | 0.23 | 3.3 / 4.0 | 6.5 GB |
| Q4_K_M | 2.8 GB | 87.1% | 0.34 | 6.1 / 5.2 | 5.8 GB |
| Q4_K_M without the matrix | 2.8 GB | 84.4% | 0.54 | 5.1 / 5.2 | 5.8 GB |
| IQ4_XS | 2.6 GB | 86.3% | 0.45 | 5.5 / 5.0 | 5.4 GB |
| Q4_0 | 2.6 GB | 84.4% | 0.62 | 8.4 / 5.0 | 5.4 GB |
| Q3_K_M | 2.3 GB | 80.1% | 0.89 | 6.4 / 5.6 | 4.0 GB |

- The record says 8-bit runs at about 0.8× the speed of 4-bit; the write-up says 0.8 to 1.0×.
- **Verdict:** mixed. It changes quality a lot and speed very little on this CPU.
- **What it changed:** 8-bit is recommended with 12 GB of memory or more. The harness runs still use the 4-bit file.
- **Lesson:** 4-bit changes the top choice on 13% of tokens for this model. Going below 4 bits gains nothing here.

### Speculative decoding: which way of drafting?
- **Question:** which drafting method speeds up writing?
- **Setup:** llama.cpp server, 4-bit unless noted. The model has its own extra block that guesses the next tokens (`--spec-type draft-mtp`).
- **Result:** tokens written per second:

| Setting | 56-token prompt | 2,313-token prompt | Same prompt again | Edit a file |
|---|---|---|---|---|
| Plain (three runs) | 5.5 to 5.8 | 3.9 to 5.1 | 4.1 to 4.3 | 4.2 to 5.4 |
| Own head, 3 tokens drafted | 9.4 | 6.1 | 6.7 | 8.1 |
| Own head, 2 drafted | 6.4 | not measured | not measured | 7.2 |
| Own head, 5 drafted | 5.8 | not measured | not measured | 9.1 |
| Own head + n-gram lookup | 6.7 | 5.9 | 6.4 | 8.1 |
| Draft model Qwen3.5 0.8B | 5.7 | 4.8 | 5.6 | 10.6 |
| N-gram lookup (`ngram-mod`) | 6.3 | 4.1 | 4.3 | 6.5 |
| N-gram lookup (`ngram-map-k`) | 4.6 | 5.1 | 5.4 | 6.2 |
| 8-bit, plain | 5.4 | 4.6 | not measured | 5.0 |
| 8-bit, own head | 9.3 | 7.3 | not measured | 10.2 |

- **Verdict:** worked for the own head: about 1.5× (1.3 to 1.9×). 67 to 96% of its drafts are accepted. The separate draft model helps only on edits and costs 1.4 GB more memory. N-gram lookup gains little.
- **What it changed:** recommended setting `--spec-type draft-mtp --spec-draft-n-max 3`. The model file must still contain the head (tensors `blk.32.*`).
- **Lesson:** use the model's own head with 3 drafted tokens. More drafted tokens help only when the output copies its input.

### Is the model with the draft head still the same model?
- **Question:** does speculative decoding change the output?
- **Setup:** 16 greedy text comparisons, and probabilities token by token.
- **Result:** 13 of 16 texts identical, 3 differed at a close word choice. On a 56-token prompt all probabilities are identical. On 200 tokens and more they shift by 0.002 in the median, up to 0.05 at a few positions, 0.15 once. The cause is that llama.cpp computes some layers differently when it must be able to undo drafts.
- **Verdict:** mixed. It is not bit-identical on longer prompts.
- **What it changed:** the quality tests in the next entry.
- **Lesson:** "speculative decoding gives the same output" is not true for every model and runtime. Check it.

### Quality with the draft head
- **Question:** does that small shift cost anything in coding work?
- **Setup:** 24 first drafts (three programs, 8 seeds each, temperature 0.6, 4-bit); 12 tool requests; the six-app loop, one sample per setting.
- **Result:**

| 24 drafts | Pass the shown examples | Pass the unseen check | Time |
|---|---|---|---|
| Plain | 19 | 22 | 1393 s |
| Own head | 23 | 23 | 932 s |

| 12 tool requests | Valid | Right tool | Time |
|---|---|---|---|
| 4-bit plain | 12 | 8 | 133 s |
| 4-bit + head | 12 | 9 | 94 s |
| 8-bit + head | 12 | 8 | 80 s |

| Six-app loop | Shown examples | Unseen check | Requests |
|---|---|---|---|
| 4-bit plain (three runs) | 6/6 each | 4/6 each | 14 to 15 |
| 4-bit + head | 4/6 | 3/6 | 23 |
| 8-bit + head | 5/6 | 4/6 | 19 |

- The loop first looked bad for the head. The 24-draft test, with four times the sample, showed no loss.
- **Verdict:** worked. No loss was seen; a small loss cannot be excluded at this sample size.
- **What it changed:** the head is used in all later harness runs.
- **Lesson:** one sample per app decides nothing. When a small test looks bad, enlarge the sample before you draw a conclusion.

### Prefix reuse and four requests at once
- **Question:** what else cuts waiting time?
- **Setup:** the same 2,300-token prompt sent again; and `-np 4` with four short requests, measured once.
- **Result:** time to the first token fell from 36 s to 9 s when the start of the prompt was reused (on by default in `llama-server`). Four requests at once: 18.0 tokens/s in total against 5.5 for one (3.3×); with the head 18.2; peak memory 6.8 GB against 5.8 GB.
- **Verdict:** worked. The draft head adds nothing on top of four requests at once.
- **What it changed:** advice to keep the start of the prompt unchanged. untildone still sends one request at a time.
- **Lesson:** running requests side by side was the largest speed-up measured here, and the harness does not use it yet.

### Speculative decoding inside untildone
- **Question:** how much of the 1.5× is left in real agent runs?
- **Setup:** `frognano-4b` 4-bit, the same file served plainly and then with the head, six apps once each, 10 minutes per app, commit 7ec9250 (record 190).
- **Result:**

| | Plain | With the head |
|---|---|---|
| Tokens per second while writing | 5.46 | 7.77 (1.42×) |
| Total wait for the first token | 257 s | 269 s |
| Pass the unseen check | 2 of 6 | 2 of 6 |
| Finished inside 10 minutes | 5 of 6 | 4 of 6 |
| Whole time of six runs | 1752 s | 1739 s |
| Hangs, crashes, restarts | 0 | 0 |

- Runs with the same number of turns were 9 to 17% shorter.
- **Verdict:** worked for writing speed. Whole runs gain much less, because about a quarter of a reply is waiting for the first token.
- **What it changed:** later runs use the head. It needs llama.cpp's own server; as far as we know Ollama does not offer it (not tested).
- **Lesson:** the next gain is in the wait for the first token, meaning shorter and more stable prompts.

### The owner's Mac (not measured)
- **Question:** do these numbers hold on the target machine? (record 182)
- **Setup:** none. The session could not connect to the owner's Mac mini.
- **Result:** not recorded. Speeds do not transfer, and the ratios may not transfer either.
- **Verdict:** inconclusive.
- **What it changed:** a trial on that Mac with Ollama is on the release list.
- **Lesson:** all speed numbers here are for 4 CPU cores without a GPU.

## Phase 14: `frognano-4b` in the real harness, and the endless command (2026-12-27)

### "A step that makes one file begins with the file" (`straight-to-file`)
- **Question:** when a step makes exactly one new file, does it help to ask for the file at once instead of asking for the next action?
- **Setup:** `frognano-4b` 4-bit, plain server, six apps, 10 minutes each, two rounds, 12 runs per arm (records 180, 188, 189, raw rows). Commit 7ec9250.
- **Result:**

| App | Rule on, round 1 / 2 | Rule off, round 1 / 2 |
|---|---|---|
| columns | false done / false done | false done / limit |
| csvjson | pass / pass | pass / pass |
| logstats | pass / pass | false done / false done |
| mdhtml | limit / pass | false done / pass |
| roman | pass / limit | limit / limit |
| twins | limit / pass | pass / limit |

| Total | Rule on | Rule off |
|---|---|---|
| Pass the unseen check | 7 of 12 | 4 of 12 |
| False "done" | 2 | 4 |
| Finished inside 10 minutes | 9 | 8 |
| Hangs, crashes, restarts | 0 | 0 |

- **Contradiction in the record:** the first report says that 5 of the first 12 runs had a false "done". Its own table and the raw rows show 4. The later release estimate repeats the 5.
- **Verdict:** inconclusive. It looks helpful, but 7 against 4 in 12 is within chance. Test suites also ran on the same cores during part of the "off" arm.
- **What it changed:** the rule stays on. It was later limited by `typed-only`, because it caused a real fault (see Phase 8).
- **Lesson:** with 12 runs per arm, only a large effect can be seen. Keep the machine quiet for both arms.

### The model talked on inside a command (`short-action`)
- **Question:** why did one run lose all its time? (record 188)
- **Setup:** one recorded run of `frognano-4b`.
- **Result:** the model opened a shell command, never closed it, and kept talking inside it ("Wait, the task says ... But wait ..."). The reply ran over five minutes and 6,700 characters. The harness took it for a slow reply and let it go on until the time was up. It was the only such case in 20 real runs. The longest real command in 124 recorded ones had 149 characters.
- **Verdict:** worked. The cause was clear and closed with tests (306 outside tests passed, 2 skipped).
- **What it changed:** rule `short-action`, commit 42bd9b5. A command may have 1,000 characters, a note 500. A longer reply is stopped at once, is not run, and is not shown to the model again.
- **Lesson:** every field of a structured reply needs a size limit, not only the "thought".

### Two timing tests that failed on the Mac
- **Question:** real Mac problem or bad test? (records 178 to 192)
- **Setup:** GitHub's Mac runners.
- **Result:**
  - Clock test: the test froze the worker when the journal first held the word "turn". The new rule writes that word before the first request. The fault was in the test (commit 9a7d912).
  - Random-kill test of the bench: a real fault. When the bench was killed just after starting a run, it forgot the run and later reported 0.4 s for 1.5 s of work (commit 2ff9b76).
- **Verdict:** worked. One was a test fault, one a program fault.
- **What it changed:** the bench counts time up to the last record that a run wrote.
- **Lesson:** do not call a rare failure "flaky" before you know its cause. One of these two was real.

### Unattended run with the fix (12 runs)
- **Question:** does the build with `short-action` run unattended to the end every time?
- **Setup:** `frognano-4b` 4-bit with its draft head, six apps twice, 10 minutes each, build 42bd9b5 (record 192 has the first 3 runs; the rest is from raw rows).
- **Result:** all 12 ended without a restart. 10 of 12 finished inside the limit. Unseen check passed 4 of 12. False "done" 6 of 10. Median 2 min 28 s, longest 10 min 13 s. The harness stepped in in 4 of 12 runs, including 1 cut reply.

| App | Passed | False "done" | Median time |
|---|---|---|---|
| columns | 0/2 | 2 | 1 min 48 s |
| csvjson | 2/2 | 0 | 2 min 7 s |
| logstats | 0/2 | 2 | 1 min 49 s |
| mdhtml | 0/2 | 1 | 9 min 23 s |
| roman | 0/2 | 1 | 8 min 3 s |
| twins | 2/2 | 0 | 5 min 41 s |

- 3 of the 6 false "done" came with exit 4, "not everything was checked".
- **Verdict:** mixed. It is reliable, but too often wrong while saying "done".
- **What it changed:** the two rules in Phase 8.
- **Lesson:** `columns` and `logstats` failed the same way every time. A failure that repeats has one cause, and it is worth finding.

## Phase 15: Improvement loop towards release (2026-12-28, after the end of the record)

Sources here are commits, the README and raw rows. No written report exists.

### Spaces at the end of a line (`exact-ends`)
- **Question:** why does `columns` always end as "done" and always fail?
- **Setup:** `frognano-4b`; the task says that there are no spaces at the end of a line (commit e92a601).
- **Result:** untildone's own comparison forgave spaces at line ends. The model was told "done" nine times of nine, and never heard that anything was wrong.
- **Verdict:** worked as a diagnosis. The effect is in "Twelve runs with both new rules".
- **What it changed:** rule `exact-ends`: white space that a program prints at the end of a line counts. White space in the user's own file, and lines with nothing visible, are still forgiven.
- **Lesson:** a check that is kinder than the task creates false "done".

### The model typed the output of a program by hand (`typed-only`)
- **Question:** why does `logstats` always fail?
- **Setup:** `frognano-4b`, the step "Save what it prints for access.log in stats.txt" (commit 179b4ce).
- **Result:** because of `straight-to-file`, the harness asked for the content of `stats.txt` at once. The model typed its own numbers, three times of three ("200 7" where the program prints "200 5"). When it was asked what to do, it ran the program with `> stats.txt`, both times.
- **Verdict:** worked. Our own rule had caused the fault.
- **What it changed:** rule `typed-only`: the harness starts with the file only for kinds that people write by hand (a program, a page, a document). For `.txt`, `.json`, `.csv`, `.log` the model says how the file comes to be.
- **Lesson:** a rule that helps on average can break one kind of step completely. Look at each app, not only at the total.

### Twelve runs with both new rules
- **Question:** do `exact-ends` and `typed-only` help?
- **Setup:** `frognano-4b` 4-bit with its draft head, six apps twice, 10 minutes each, build 179b4ce, same server and limit as the unattended run. `columns` shows `exact-ends` alone, `logstats` shows `typed-only` alone (raw rows).
- **Result:**

| | Before (42bd9b5) | With both rules (179b4ce) |
|---|---|---|
| Pass the unseen check | 4 of 12 | 5 of 12 |
| False "done" | 6 | 2 |
| Finished inside the limit | 10 | 7 |
| Restarts | 0 | 0 |
| Median time | 2 min 28 s | 4 min 19 s |
| Longest | 10 min 13 s | 12 min 35 s |

| App | Passed before | Passed after | False "done" before | False "done" after |
|---|---|---|---|---|
| columns | 0/2 | 0/2 | 2 | 0 |
| csvjson | 2/2 | 2/2 | 0 | 0 |
| logstats | 0/2 | 2/2 | 2 | 0 |
| mdhtml | 0/2 | 0/2 | 1 | 1 |
| roman | 0/2 | 0/2 | 1 | 0 |
| twins | 2/2 | 1/2 | 0 | 1 |

- **Verdict:** mixed. False "done" fell from 6 to 2 and `logstats` is fixed. `columns` is now honest but still not solved. The total number of right apps is within chance.
- **What it changed:** the README table: 12 of 12 ended by themselves, 5 of 12 really right, 2 false "done", 5 said that they were not done.
- **Lesson:** a stricter check turns false "done" into "not done". That is progress in honesty, not in ability. It costs more time per run.
- **Note:** the README counts "ended by itself" as 12 of 12, including the 5 that hit the time limit. The bench counts those as not finished (7 of 12). Both are right; the words differ.

### Say the space at the end of the line in words
- **Question:** the model saw `apple·······0.50·` above `apple·······0.50` and still kept the space. Does a sentence help?
- **Setup:** `frognano-4b`, from a `columns` run of the last experiment (commit 41cebba).
- **Result:** with dots only, it picked the right line of its program but did not remove the space, in seven tries. After the change, `columns` passed its unseen check once, in the queue run below, on the second turn. There is no other measurement.
- **Verdict:** inconclusive. One success, and the first pass of `columns` in any whole run of the harness.
- **What it changed:** the model is told: the program printed 1 space after `apple       0.50`, where the line must end.
- **Lesson:** small signs in a diff are easy to miss for a small model. Say the difference in a sentence.

### The run limit did not hold during a check
- **Question:** why did one run with a 10-minute limit take 12 min 35 s?
- **Setup:** `mdhtml`, first run with both new rules, 754.7 s (raw rows, commit c2bbefc).
- **Result:** the model wrote a program that never ends. The check that ran it had its own limit of five minutes (`--check-seconds`), which knew nothing of `--hours`.
- **Verdict:** worked. Fixed with a test.
- **What it changed:** a command or check that is running at the limit is stopped there. In the last look after the limit each command has 10 seconds.
- **Lesson:** every inner limit must also respect the outer one.

### Queue with a real model and three disturbances
- **Question:** does the queue finish, and does it lose finished work, when it is stopped and killed?
- **Setup:** `frognano-4b` 4-bit with its draft head, six apps in line, build c2bbefc, 15 minutes per task, a slice of about 7 minutes. Disturbances: `queue stop` and start again; the worker killed; everything killed at once and started again (events file, 06:56 to 07:34).
- **Result:**

| Time | Event | State |
|---|---|---|
| 06:56 | start; `roman` was added while the line ran, because our script had not made its folder | 0 finished |
| 07:00 | `queue stop` | 2 of 6 finished; the runner ended at once |
| 07:00:40 | started again | continued with `logstats`, which finished |
| 07:06 | worker killed | 5 of 6 finished |
| 07:12 | everything killed, started again | 5 of 6 still finished, nothing lost |
| 07:34 | stopped by us to free the model server | 5 of 6; `roman` in its second round |

| App | What the queue said | Unseen check |
|---|---|---|
| columns | done, every check passed | passes |
| csvjson | done, every check passed | passes |
| logstats | finished, some steps without a check | passes |
| mdhtml | done, every check passed | fails (line 2) |
| twins | done, every check passed | fails (lines 1 and 2) |
| roman | not finished, once back in line | fails (lines 4 and 5) |

- **Verdict:** worked for recovery: no finished work was lost in any disturbance. It is not proof of a complete run, because `roman` never ended and we stopped the queue by hand.
- **What it changed:** all tasks looked the same in the list, because the long path was cut off. The queue now shows `TASK.md  in /the/folder` (commit fa0e8d2).
- **Lesson:** the queue ran for about 40 minutes only. A night or a day of work with a real model is still not tested.

## Phase 16: Blood as the only language the harness writes (2026-12-28)

The owner asked for the same six apps in Blood, a new compiled language no model was trained on, and then for a harness that
writes nothing but Blood. Model `frognano-4b`, 4-bit, own draft head, 4 CPU cores, 10 minutes per app unless noted. The report
with the rules is [BLOOD.md](BLOOD.md); the language itself is described in [BLOOD-LANGUAGE.md](BLOOD-LANGUAGE.md).

### Blood, unchanged harness (stopped after three of six apps)
- **Question:** can `frognano-4b` write programs in a language that it cannot know from training?
- **Setup:** Blood 0.0.25, a new language in early pre-alpha. The six apps were rewritten as Blood tasks, with unseen checks that were first verified against reference solutions. Each task tells the model that `blood guide` and `blood guide std` print how to write the language. `frognano-4b` 4-bit, 10 minutes per app, one run per app. The harness of `next` at `fa0e8d2`.

| App | End | Turns | Time | Unseen lines that fail | What the model wrote |
|---|---|---|---|---|---|
| columns | "done, not everything checked" (exit 4) | 3 | 85 s | 1, 2, 3 of 3 | a plan in English ("read all lines into table", "count columns"), not a program |
| csvjson | "done, not everything checked" (exit 4) | 3 | 244 s | 1, 2, 3, 5 of 5 | a mix of other languages |
| logstats | time limit (exit 2) | | 612 s | 1, 2, 3 of 4 | |

- **Verdict:** failed: 0 of 3. Stopped by hand: the cause was plain.
- **Root cause:** the harness did not know the ending `.blood`. The file was "a file", its proof was `test -s`.
- **What it changed:** the branch `blood` (rules `runs-blood`, `only-blood`).

### Blood only: the harness knows the language, the model may write nothing else (`runs-blood`, `only-blood`)
- **Decision of the owner:** the harness makes the model write Blood only; he expects that to do better than a free choice of language.
- **Setup:** as above, build `54e7e06`. Programs are started with `blood run`, compared with the person's examples, tests run with `blood test`; a new program in another language is refused; Blood's guide for agents heads the briefing. Stopped after three of six apps.

| App | End | Turns | Time | Unseen lines that fail | What happened |
|---|---|---|---|---|---|
| columns | time limit | 4 | 614 s | 1, 2, 3 | the compiler refused every version (`Vec::new()`); the model wrote the whole file again each time, 130 to 150 s, and changed `Vec::new()` to `std.Vec::new()` and back |
| csvjson | time limit | 2 + 5 one-line versions | 613 s | 1, 2, 3, 5 | the refusal moved from line 4 to line 23 |
| logstats | "done, not everything checked" | | 236 s | 1, 2, 3 | the check of the step was `test -s` again (no examples in the task); the file was Rust with the guide's `package.blood:` header in it |

- **Verdict:** failed: 0 of 3.
- **Root causes found:** (1) the model writes Rust with a Blood frame and does not apply the compiler's hints; (2) it copies the two-file package listing at the head of Blood's guide into its own file; (3) a Blood file without examples had no proof that the compiler reads it; (4) the search for other versions throws a compile fix away when the check still fails, because "the refusal moved down the file" is not progress by its measure.
- **What it changed:** the rules `mend-line`, `blood-reads`, `shown-program`, `as-told` below.

### Ask for the refused line alone, once (`mend-line`, first form)
- **Setup:** build `e7096ad`, columns only, stopped at about 6 minutes.
- **Result:** three lines asked for. Two answers were the line as it stood (`let mut out = Vec::new();`). One replaced line 10 with a copy of another line of the file. The first question took 26 to 30 s (the guide is read), later ones 7 s.
- **Verdict:** failed as built. A 4B model shown a line and the words "write `let` instead" gives the line back.
- **What it changed:** the model is told that the line came back unchanged and asked again, up to three times in the turn; and what the compiler says exactly is no longer asked of the model at all (`as-told`).

### One fresh draft, three briefings (probe outside the harness)
- **Question:** what does the model need to see to write Blood-shaped code?
- **Setup:** `probe.py`: one draft of columns straight from the model, with the writer's system prompt of the harness. Seed 1, one draft each. An observation, not a rate.

| Briefing | Prompt tokens | Time | Frame of the program | Rust spellings left | Unseen check |
|---|---|---|---|---|---|
| guide + library card + one whole example program | 3,290 | 81 s | right, but `package.columns` / `namespace columns` as first lines | `let mut`, `as u64`, `&mut` | 0 of 3 |
| example program + library card, no overview | 2,511 | 81 s | right, no package header | `let mut`, `as u64`, `&s`, closures, ranges | 0 of 3 |

- The compiler's exact instructions were then applied to the second draft by hand: `let mut`, `as u64` and four `&` fell in six rounds; the seventh refusal was a type that did not fit, the model's own mistake.
- **Verdict:** inconclusive as a rate (one draft per briefing); as an observation it was clear: with a whole example the frame of the program is right, and what is left are Rust spellings the compiler names one by one.
- **What it changed:** `shown-program` (the example first, of the overview only the laws) and `as-told`.
- **Lesson:** an example program teaches the frame; it does not remove habits. Those the harness can write itself, from the compiler's own words.

### All Blood rules on (six apps)
- **Setup:** build `7588a48`: `runs-blood`, `only-blood`, `blood-reads`, `shown-program`, `as-told`, `mend-line` with up to three questions. `frognano-4b`, 10 minutes per app, one run per app.

| App | End | Turns | Time | Unseen lines that fail | Steps done |
|---|---|---|---|---|---|
| columns | time limit | 12 | 612 s | 1, 2, 3 of 3 | 0 of 1 |
| csvjson | time limit | 15 | 612 s | 1, 2, 3, 5 of 5 | 0 of 2 |
| logstats | "done, not everything checked" | 3 | 226 s | 1, 2, 3 of 4 | 2 of 2 |
| mdhtml | time limit | 13 | 612 s | 1, 2, 3 of 3 | 0 of 1 |
| roman | time limit | 9 | 614 s | 1, 3, 4, 5 of 5 | 1 of 3 |
| twins | time limit | 13 | 612 s | 1, 2 of 3 | 0 of 1 |

- **Verdict:** failed: 0 of 6 really right. The mechanism works: 9 to 15 turns in 10 minutes where there were 2 to 4, and the harness wrote the Rust spellings away by itself (4 times in the first four apps). 24 of 25 lines asked for came back changed.
- **What stops the model now** (25 refusals that it was asked to repair, first four apps): 9 a type that does not fit, 7 a method that does not exist (`.pad_left`, `.collect`, `.view`), 4 a name that is not bound (`std.mem.repeat`, `std.num.to_u64`), 3 how an argument is passed (`mut`, `move`), 1 syntax, 1 a failure that is not handled. That is knowledge of the library, and no rule has it.
- **roman** is the first Blood program of this model that the compiler accepted: a package of 37 lines with one mistake of arithmetic (`(n % 1000) / 10` for the tens). Its tests then failed with a bounds trap, rightly.
- **A false "done" that the harness caused:** logstats. The least proof of a Blood file was `! blood run F | grep rejected`. Checks run with pipefail; a compiler that refuses ends with 1, the pipe "failed", its negation passed. Found in this run, fixed in `524ed77` with a test that runs the check as checks are run.
- **Lesson:** test a check command the way the harness runs it. The contract test used plain `bash -c` and passed.

### Is more time enough? (30 minutes for one app)
- **Setup:** build `524ed77` (all rules above, the pipefail fix), columns, 30 minutes.
- **Result:** not done after 1,801 s and 19 turns; all three unseen lines fail. After 26 minutes the compiler still refused `std.text.repeat(' ', pad)` with "expected `str`, found `u64`", as it had in the 10-minute run. The model had tried `.pad_left`, `std.mem.repeat` and `std.num.to_u64` on the way.
- **Verdict:** refuted for this app: three times the time, the same wall. roman with 30 minutes was not run (stopped to measure the next rule).
- **Lesson:** the model does not find out how a function is called by trying. It has to be shown.
- **What it changed:** the rule `looked-up` (P146): the harness asks `blood show --sig` and `blood map` for what the refused line names, and shows the declarations with the refusal.

### Show how the library declares it (`looked-up`), six apps
- **Setup:** build `809a04e`: all rules above and `looked-up`. `frognano-4b`, 10 minutes per app, one run per app. **Disturbed:** the Go test suite ran beside apps 2 and 3 (a whole file took the model 188 s there, against about 100 s); read those two rows with that in mind.

| App | End | Turns | Time | Unseen lines that fail | Steps done |
|---|---|---|---|---|---|
| columns | time limit | 11 | 612 s | 1, 2, 3 of 3 | 0 of 1 |
| csvjson | time limit | 6 | 613 s | 1, 2, 3, 5 of 5 | 0 of 2 |
| logstats | time limit | 6 | 613 s | 1, 2, 3 of 4 | 0 of 2 |
| mdhtml | time limit | 14 | 613 s | 1, 2, 3 of 3 | 0 of 1 |
| roman | time limit | 9 | 613 s | 1, 2, 3, 4, 5 of 5 | 0 of 3 |
| twins | time limit | 12 | 612 s | 1, 2 of 3 | 0 of 1 |

- **Verdict:** failed: 0 of 6 really right; no false "done" (logstats, which was one in the run before, now fails its check as it should).
- **columns was read to its end by the compiler for the first time**, ran, and printed its first row in the right shape (`Ann  Lee  Oslo` where `Ann          Lee  Oslo` is wanted; then a trap, integer overflow, in the padding). What was left was logic, as in Python.
- **Two flaws of the harness seen in this run:**
  1. The program compiled at the eighth turn of its attempt. The attempt was over ("8 turns were not enough"), and the next attempt wrote the file again from nothing in 103 s and had its refusals again. Fixed by `moved-on` (P147).
  2. csvjson: asked for the line `if !std.sys.Fs.exists(path)? {`, the model gave it back without the `{`. The compiler then stopped at a `}` thirty lines below, and the file was written again in 188 s. Fixed by `same-braces` (P148).
- **All 88 refusals that the model was asked to repair in the three runs of this day, by kind:** 30 a type that does not fit (15 of them "expected `str`, found `u64`", 13 indexing a text with `[]`), 19 a method that does not exist, 11 syntax, 9 a name that is not bound, 6 a failure that is not handled, 5 how an argument is passed, 8 others.
- **What it changed:** `moved-on`, `same-braces`; a sentence on how a number becomes text, shown with "expected `str`, found `u64`" (the compiler gives no hint there); `.push_str` on a text is written as `.push` by the harness.

### All eleven Blood rules, quiet machine, six apps
- **Setup:** build `4debb29`: `runs-blood`, `only-blood`, `blood-reads`, `shown-program`, `as-told`, `mend-line`, `looked-up`, `moved-on`, `same-braces`, with the sentence on numbers and text. `frognano-4b`, 10 minutes per app, one run per app, nothing else running.

| App | End | Turns | Time | Unseen lines that fail | Steps done |
|---|---|---|---|---|---|
| columns | time limit | 4 | 614 s | 1, 2, 3 of 3 | 0 of 1 |
| csvjson | time limit | 13 | 612 s | 1, 2, 5 of 5 | 0 of 2 |
| logstats | time limit | 10 | 613 s | 1, 2, 3 of 4 | 0 of 2 |
| mdhtml | time limit | 5 | 613 s | 1, 2, 3 of 3 | 0 of 1 |
| roman | "done, not everything checked" (exit 4) | 5 | 334 s | 2, 3 of 5 | 3 of 3 |
| twins | time limit | 4 | 614 s | 1, 2 of 3 | 0 of 1 |

- **Verdict:** failed: 0 of 6 really right. One run ended by itself, with the honest exit code 4.
- **roman is the first Blood program of this model that does its work:** 14 gives XIV, 1994 MCMXCIV, 3999 MMMCMXCIX; its own tests pass under `blood test`; README written. It was accepted by the compiler after two repairs of one line each, both forced by the type system: "`std.Overflow` is not handled here", then "this `catch` does not cover every case". The two unseen lines that fail are the wrong inputs: 0 and `abc` print nothing and end with 0, where an error is wanted. The model's own test says `convert_roman(0) == ""`. The check of the step was "the compiler reads it", because the task holds no example of a wrong input.
- **csvjson** compiled and ran; its error cases pass (lines 3 and 4), its JSON is still wrong.
- In the six runs: 9 spellings written by the harness, 25 lines asked for alone (24 came back changed), 11 turns given back to an attempt.
- **Where the time goes:** a whole file takes this model 100 to 200 s on four cores, with a briefing of about 3,300 tokens. columns and twins spent their ten minutes on three or four whole files; when the model is asked what to do after a repair that did not help, it writes the file again.
- **Lesson:** with the harness doing what a machine can do, a 4B model reaches a Blood program that is right in its main work, about one time in six, in ten minutes. It does not reach six of six, and it is far from Python.

### A grammar for the model server (llama.cpp GBNF)
- **Question (the project owner's):** can a grammar given to the model server make the Rust habits impossible while the text is written, before any training?
- **What was built:** `docs/grammar/blood.gbnf`, 98 lines. Not a parser: Blood's own grammar (tree-sitter, 1,334 lines) needs a hand-written scanner and left recursion, which GBNF has not. It is the stream of tokens with brackets that must close, and the habits left out.
- **Valid Blood passes:** 25 of 25 example programs, 450 of 450 of a fixed sample, and all 3,751 files of Blood's `std`, `pkg` and `apps`. (It was repaired against those files, so that is no test on unseen files.)
- **What it makes impossible:** `let mut`, `::`, `&x`, `x as T`, `name!(`, `'abc'`, lifetimes, `#[..]`, `use`/`mod` at the top, a code fence or prose around the program, brackets that do not close: 36 of 51 Rust snippets tried, and the compiler refuses the same 36. What a grammar of tokens cannot see: `String`, `Some(x)`, `Vec<char>`, `.collect()`. They are words like any other.
- **Speed:** no cost. Tokens per second, two rounds: 7.3 and 7.0 without, 7.6 and 7.7 with. The server takes a grammar together with the draft head (`--spec-type draft-mtp`).
- **The trap:** a grammar of characters cannot forbid ` mut` after `let`, because of names like `mutex`. The model wrote `let mutlines`, which is worse than `let mut`: the compiler's message for it says nothing useful. A variant that forbids the token itself (`docs/grammar/mktok.py`, token numbers of one model's vocabulary) made the model write plain `let`. It refuses 4 of 450 valid files (`let mutated`).
- **Result with the model (one prompt, one seed):** without the grammar the compiler's first refusal was `let mut`; with it, `char` is not bound (`Vec<char>`). Neither program compiled.
- **Verdict:** mixed: it works, and it is not worth building in now. What it removes is what the rule `as-told` already writes for the model without a turn (30 times in 25 runs: `let mut` 21, `as` 3, `.push_str` 3, `&` 2, `::` 1). The refusals that cost the time are knowledge: 49 of 88. A grammar of tokens holds no knowledge of types or of the library.
- **Where a grammar would pay:** a model without a harness around it, or a server other than llama.cpp where the harness cannot repair. And one thing only it can do: keep prose and code fences out of a file.
- **Not verified:** any gain in programs that pass; the final token variant inside the server.

### More of what the compiler says is written (`as-told` wider, `passed-on`), six apps
- **Question (the project owner's):** could Rust code be caught and turned into its Blood equivalent?
- **What the data says:** the Blood compiler is that catcher. For most Rust habits its refusal names the Blood form. Of the 110 lines the model was asked to repair in 25 runs: 9 an argument convention (`mut` at the call, `.clone()`), 9 a failure nobody handles (`fails { … }`, `?`), 3 a `catch` that leaves cases out (`_ => ?`), 2 a text in single quotes. All of them the compiler answers itself.
- **What it changed:** `as-told` writes four more (P144); the new rule `passed-on` (P149) passes a failure nobody handles on to the caller. Each case was run through Blood 0.0.25 before it became a test: five small refused programs end as programs that compile and run, without the model.
- **What is left to the model:** a type that does not fit, a method that does not exist (`.collect()`, `.as_bytes()`: the compiler offers two or three ways), a value used after it was moved, a text indexed with `[]`.
- **Setup of the measurement:** build `d6490c8`, `frognano-4b`, 10 minutes per app, one run per app, nothing else running.

| App | End | Turns | Time | Unseen lines that fail | Steps done |
|---|---|---|---|---|---|
| columns | time limit | 5 | 613 s | 1, 2, 3 of 3 | 0 of 1 |
| csvjson | time limit | 6 | 613 s | 1, 2, 3, 5 of 5 | 0 of 2 |
| logstats | "done, not everything checked" (exit 4) | 3 | 305 s | 1, 2, 3 of 4 | 2 of 2 |
| mdhtml | time limit | 10 | 612 s | 1, 2, 3 of 3 | 0 of 1 |
| roman | time limit | 6 | 613 s | all 5 | 0 of 3 |
| twins | time limit | 6 | 612 s | 1, 2 of 3 | 0 of 1 |

- **Verdict:** failed: 0 of 6 really right, as before. The conversions do their work and the result does not move.
- **What they did:** 19 changes written by the harness (12 in the run before), 11 of them of the new kinds: 8 times `"` for `'`, 2 times a failure added to `fails`, once `.clone()`. Lines asked of the model: 23 (27 before). Whole files written by the model: 9 (14 before).
- **logstats is the first Blood program whose first draft was accepted:** the model wrote it, the harness added `std.Overflow` to the `fails` of `main`, the compiler read it, one turn. In the run before, the same app took 10 turns and ran out of time. It is still wrong: it takes the status code from the tenth word of a log line, and it is the ninth. Nothing in the task gives an example to compare with, so the check of the step was "the compiler reads it", and the harness ended with exit 4, not 0.
- **roman did not finish this time** (it did in the run before): four questions for one line about a type that is "still open", then a whole file of 197 s that ended with the time. One run per app is noise of this size.
- **What stops the runs now:** what the model does not know and the compiler cannot say in one line (`std.text.Str`, then `std.str`, then `std.text.str` for a type that is `str`; a type that is still open), and the time of a whole file on this machine: 97 to 238 s.
- **Lesson:** converting is worth doing and is not enough. It takes away the refusals that have one answer. The ones that are left need knowledge of the language, which is training, or a faster machine that gives the model more tries in ten minutes.

### Blood against Python, same model, same six apps
| | Runs | Really right | Ended "done" but wrong |
|---|---|---|---|
| Python, harness of `next` | 12 | 5 | 2 |
| Blood, unchanged harness | 3 | 0 | 2 |
| Blood only, first build | 3 | 0 | 1 |
| Blood only, six rules (`7588a48`) | 6 | 0 | 1 (the pipefail bug) |
| Blood only, + `looked-up` (`809a04e`) | 6 | 0 | 0 |
| Blood only, all eleven rules (`4debb29`), quiet machine | 6 | 0 | 1 (roman: right for right inputs, no error for wrong ones; exit 4) |
| Blood only, + wider `as-told` and `passed-on` (`d6490c8`) | 6 | 0 | 0 (logstats compiled at once and ended with exit 4; one column off) |

- **Verdict:** refuted for a 4B model: writing Blood only does not do better than Python. 0 of 31 finished Blood runs are really right, against 5 of 12 in Python. The model knows Python from training and does not know Blood.
- **What the Blood compiler did do:** it forced the one program that got through to handle a failed parse and to cover every case of it. Python lets that pass.
- **What is not tested:** a larger model; a model trained on Blood; several example programs chosen by the kind of task; more than one run per app.

## Phase 17: Preparing to teach the model Blood (2026-12-28)

### Training data for Blood, and the scripts for a Mac (prepared, not run)
- **Why:** what stops the Blood runs is what the model does not know. That is not repaired from outside; it is taught. The owner asked for the data and the script for the Mac, where there is a GPU.
- **What was made** (`train/`, guide in `train/README.md`):

| Part | How | Checked by |
|---|---|---|
| 40 command-line programs, each with its task in three wordings | written for this set, none of the six bench tasks | 173 test cases with the real compiler: 40 of 40 pass (`train/programs/verify.py`, run twice) |
| 7,371 repairs of one line | a line of valid Blood from the repository, spoiled in one of 24 Rust habits | `blood check`: kept only when the package is refused at exactly that line (7,371 of 12,480 tries) |
| library facts, documented functions, tests, whole files | read out of Blood's repository (MIT) | parsed, not compiled again: the repository's own tests cover them |
| the set for one night | 5,810 examples, 1.6 million tokens (`--scale 4`: about 6.5 million) | same input and seed give the same files; tests in `train/test_prepare.py` |
| `train.sh` | LoRA with mlx-lm 0.32.2, merge into the original weights, GGUF, 4 bits; fallback PyTorch on MPS | every flag against the tools' source; the shell logic with stand-ins. **No training step has run.** |

- **Two traps found by reading the tools' source** (`train/TOOLCHAIN.md`): mlx-lm trains the Gated DeltaNet layers token by token (31 GB for one layer at 2,048 tokens, measured by the author of its pull request 1870), so the launcher puts a chunk-wise version in and compares it with the original before training; and `mlx_lm.fuse` followed by llama.cpp's converter adds 1 to the norm weights twice, so the merge is done on the original files.
- **Seen on the way:** 51 of 114 packages and apps do not check when copied out of the repository on their own (`pkg/tui`, `pkg/md`, `pkg/tls`, `pkg/grpc`, `pkg/shader` among them), mostly because they depend on a neighbour. They gave no repairs; 63 did.
- **Not verified:** everything that needs the Mac: that the model loads and trains, memory (estimated 14 to 18 GB), speed (estimated 50 to 100 tokens a second), the conversion on real output, whether what is learned survives 4 bits, and above all whether the trained model passes more of the bench.
- **How it will be judged:** the six Blood tasks, three runs each, before and after, on the same Mac (`docs/MAC.md`).
- **Verdict:** inconclusive: the data is made and checked, the training has not run, so nothing is known about its effect.
- **What it changed:** `train/` exists; the work moves to the owner's Mac (`docs/MAC-PROMPT.md`).
- **Lesson:** make the judge before the training: the bench tasks were taken out of the data first, and the baseline on the Mac comes before the first training step.

### What Blood is: the repository and the language, tried feature by feature
- **Question:** what does Blood offer, and could a harness like this one be written in it?
- **Setup:** the whole repository read (4.6 million lines of Blood, half of them tests), and small programs written and run with compiler 0.0.25 on Linux x86-64 (`docs/blood-trials/`).
- **Result:** ran here: a command-line program, a terminal UI with key presses, an HTTP server, an SSE client, a child process killed with its group, signals, file locks, JSON, C interop both ways, WebAssembly. 87 of 91 packages resolve and check as dependencies. A 110-line program checks in 0.44 s cold and 0.03 s after an edit. Cross-compiling worked only for WebAssembly. The ownership checker accepted one program that changes a vector while it is borrowed. Details and tables: [BLOOD-LANGUAGE.md](BLOOD-LANGUAGE.md).
- **Verdict:** mixed: what a harness needs exists on Linux x86-64; the language is pre-alpha, breaks syntax in most releases, and one machine cannot build for all platforms as Go does.
- **What it changed:** nothing yet. The owner's condition for a rewrite in Blood (a successful Blood test) is not met.
- **Lesson:** the two questions are separate: a Go harness can make a model write Blood, because it only calls the `blood` program.

### The base on the owner's Mac mini: two faults, both in the tests (2026-12-29)
- **Question:** do the build and all tests hold on the machine where the work goes on?
- **Setup:** Mac mini, Apple M6, 32 GB, macOS 27.0.1, Go 1.26.8, Python 3.14.7, Blood 0.0.25, llama.cpp build 11429. Branch `blood` at 9bf3b5e.
- **Result:**

| What | At first | Cause | After |
|---|---|---|---|
| `go test ./internal/...` | 1 failure: `TestNothingGetsAroundTheLimits/the_same_word_for_ever` | the cases that flood a connection ran beside the timed ones. Six copies at once, 30 tables: 105 and 131 failures; the same without the floods: 0 | all packages pass |
| contract tests, Blood on the PATH | stopped after 217 tests with 12 failures | the harness of the tests passed the installed Blood on, so `only-blood` refused the Python programs that the tests write | 316 passed, 0 failed, 5 skipped |

  - The 12 contract tests: 0 of 11 passed with Blood on the PATH before the change (the twelfth, a slow one, was not run again), 12 of 12 after it.
  - Floods now run one at a time, before the others. No limit was changed. Six copies at once still fail now and then (6 failures in 18 tables), because the floods of the copies overlap.
  - FrogNano 4B, Q4_K_M: 47 tokens per second, one short request.
- **Not known:** what in macOS holds the other connections up. The machine was mostly idle meanwhile (load about 3 on 12 cores).
- **Verdict:** worked. The program itself had no fault here.
- **What it changed:** `internal/llm/limits_test.go`, `tests/spec/harness.py`.
- **Lesson:** where Blood is installed, Python programs are refused. The Python bench (`bench/cases-apps`) must run with Blood off the PATH.

## Phase 18: one Blood task at a time on the Mac, with Flint 1.1 (from 2026-12-29)

The owner's way of working from here: one run of one task, read it, fix the cause for every model, run again, and go to the next task when it
passes. First with Flint 1.1 (40B, 3-bit), then with `frognano-4b`. Machine: Mac mini M6, 32 GB. Blood 0.0.25. 10 minutes per run, window 16,384.
One run each: these are observations, not rates.

### Flint 1.1 as shipped, on Ollama, one Python app (stopped)
- **Question:** what does the harness do with Flint 1.1 as Ollama hosts it?
- **Setup:** `flint-1.1:40b-ud-q3_k_xl-plain-c64k`, `bench/cases-apps`, build 9bf3b5e. Two of the six apps could not be graded (this Mac's Python had no pytest). Stopped after one app: the owner wants Blood.
- **Result:** columns: "done, but not everything was checked" (exit 4) after 323 s, wrong (lines 1 and 3 of 3). The first six replies were thinking that the harness cut, at 400, 800 ... 12,800 characters: 175 s without an action.
- **Verdict:** failed. Ollama does not pass "no thinking" on to this model, so the harness paid for thinking and threw it away.
- **What it changed:** Flint is hosted with llama.cpp, which does as it is told (0 to 38 characters of thinking when it is off).
- **Lesson:** before a model is measured, send one request with thinking off and look whether it thinks.

### A switch for thinking (`--think on`), and a limit that threw away whole replies
- **Question:** can thinking be left to the model where it helps, without endless thoughts?
- **Setup:** `--think on` sends nothing about thinking; the harness still cuts at a limit. First limit 16,000 characters. Flint 1.1 behind agentbench's proxy, which ends a thought at 4,000 tokens.
- **Result:** the first thought ended at 16,047 characters, 47 over the limit, and the whole reply was thrown away. With the limit at 24,000 such replies are kept.
- **Verdict:** mixed. The switch works; its first limit was wrong, because 4,000 tokens, a common limit of servers, are about 16,000 characters.
- **What it changed:** `--think on|off|N` (commit 287fce5), the limit for `on` at 24,000 (promise P24). Off is still the default.
- **Lesson:** a limit of the harness must not stand where servers have theirs.

### roman with Flint 1.1, run 1: thinking about the questions, and a loop nobody saw
- **Question:** what stops Flint 1.1 from finishing roman?
- **Setup:** llama.cpp behind agentbench's proxy (thinking ended at 4,000 tokens, Flint's own sampling), `--think on`.
- **Result:** not finished after 612 s, 0 of 3 steps, honest exit 2. 9 turns.

| Where the time went | Seconds |
|---|---|
| Two questions for the plan and one for a check, each thought about up to the limit, mostly about what the question might want | 213 |
| `<tool_call>` written again and again, 44,311 characters | 154 |
| The first program, written after 8 minutes | 97 |
| One line to repair, thought about up to the limit | 75 |

- **Verdict:** failed. Not for lack of knowledge of the language: the model hardly got to write.
- **What it changed:** two rules. `think-to-act` (P150): a form or one line is asked without thinking. `act-now` (P151): after a turn without an action the next is asked without thinking. And the hosting: the proxy held each reply back until it was whole, so the harness could not cut the loop; llama.cpp now ends the thought itself (`--reasoning-budget 4000`) and streams.
- **Lesson:** whatever stands between the model and the harness must stream, or the limits of the harness see nothing.

### roman with Flint 1.1, run 2: fast, and after a check that nothing can pass (stopped)
- **Question:** what do the two rules and the streaming host change?
- **Setup:** as run 1, with them. Build 8dc3824. Stopped by hand after 247 s, when the cause was plain.
- **Result:** the first attempt began after 12 s (213 s before); the loop was cut after 3 s (154 s before). Then the check that the model proposed: `test "$(cat main.blood)" = "namespace roman" && blood run -- 1 | grep -q I`. The model wrote its program over with that one line.
- **Verdict:** mixed. Much faster to its first action; no step finished. Without thinking the model proposed worse checks than in run 1 (one of each: this may be chance).
- **What it changed:** the rule `whole-source` (P152).
- **Lesson:** a bad check does harm at once, long before it is dropped after a third of the effort.

### roman with Flint 1.1, run 3: what is in the way of the model (stopped)
- **Question:** the check that nothing can pass is refused now; what is left?
- **Setup:** as run 2, with `whole-source`. Build 2e88ae7. Stopped by hand after 491 s, no step finished. Four requests of it were sent to the model again, in three forms.
- **Result:** 240 of 491 s were two searches of the whole disk (`find /`, each ended by the limit of 120 s). 83 s were one thought that ended in the right decision, to write the file again; the request for the file then failed. The request for a whole file with thinking on failed 4 times of 4. In two attempts and more the harness asked for line 7, when the brace was missing at the end of line 6. And the harness cut its own check in pieces, ran a lone `}`, and showed that syntax error as what is wrong.

| The same four requests for a file, sent again | A program came |
|---|---|
| With thinking, as the harness sent them | 0 of 4 (three times `<tool_call>` for ever, once still thinking at 900 tokens) |
| Without thinking | 4 of 4, about 6 s each |
| Without thinking, the code block opened | 4 of 4, about 6 s each |

Whether these programs were right was not looked at.
- **Verdict:** failed, and worked as a diagnosis: three of the four causes were faults of the harness.
- **What it changed:** the rules `write-quietly` (P153), `search-here` (P154), `line-above` (P155), `whole-commands` (P156), one commit each.
- **Lesson:** before a model is called too weak, send its failed requests again in another form.

### roman with Flint 1.1, runs 4 to 6: passed, one rule more each time
- **Question:** does each of the four changes help?
- **Setup:** the same task, model, limits; one run after each commit, with all that came before it.

| Run | New in it | Hidden check | Seconds | Turns | Exit |
|---|---|---|---|---|---|
| 4 | `write-quietly` | passed | 118 | 19 | 4 |
| 5 | `search-here` | passed | 138 | 6 | 4 |
| 6 | `line-above` | passed | 56 | 5 | 4 |

- **Result:** three of three passed; runs 1 to 3 finished no step in 8 to 10 minutes. The journals show that no search was refused in runs 5 and 6 and that `line-above` never had a line to choose: the three passes speak for `write-quietly` only, and the difference between 56 and 138 s is chance. Exit 4 is honest: step 1 was only proven by the compiler.
- **Verdict:** worked, for `write-quietly`. Not shown for the others: they did nothing in these runs. They stay for now for their cause, and are first in line when rules are taken out.
- **What it changed:** next are all six Blood tasks, and then the same with the optional rules off.
- **Lesson:** what helped most asks less of the model: it thinks when it chooses, and not while it writes out.

### Six Blood tasks with Flint 1.1, one run each: 3 of 6, and two programs that had never started
- **Question:** do the changes that made roman pass carry over to other tasks?
- **Setup:** `bench/cases-blood`, build 4e74900 (rules up to `whole-commands`), `--think on`, window 16,384, 10 minutes per run.
- **Result:**

| Case | Hidden check | Said | Seconds | Turns |
|---|---|---|---|---|
| columns | passed | done, exit 0 | 528 | 21 |
| csvjson | failed (3 of 5 lines) | "done, but not everything was checked", exit 4 | 187 | 17 |
| logstats | passed | exit 4 | 138 | 8 |
| mdhtml | passed | done, exit 0 | 372 | 12 |
| roman | failed (3 of 5 lines), after three passes in a row | exit 4 | 214 | 18 |
| twins | failed (2 lines) | given up, exit 5 | 339 | 10 |

- **Why csvjson and roman were wrong:** `main() -> u64`. `blood check` finds nothing wrong with it, `blood run` refuses to start it, and in a package the least proof was `blood check` alone. Neither program had ever run. csvjson was wrong beside that: it printed each value as its own name, and the example of the user was not compared, see the next entry.
- **Why twins was given up:** its check was a chain of `grep -q 'def …'`, words of another language that no Blood program has. Not repaired yet.
- **Verdict:** mixed. 3 of 6 with a model that had 0 finished steps in the morning, and 2 of the 3 failures with a weak "done".
- **What it changed:** the rule `starts-too` (P143): the least proof starts the program, in a package too.
- **Lesson:** a check of the compiler is not a check that the program starts. Try the least proof on a program that is wrong.

### Which of two example files goes in? A quick answer is a guess
- **Question:** csvjson had an example of the user in the folder. Why was the output not compared with it?
- **Setup:** the harness asks which command prints which file, then in other words which file is read, and both must agree. Since `think-to-act` both were asked without thinking. Measured by itself on ten tasks written for this, in no bench, with the direction both ways; Flint 1.1.
- **Result:**

| Way of asking | Right | Seconds per question |
|---|---|---|
| Which command, no thinking, both orders of the files | 47 of 60 | 0.6 |
| Which file is read, no thinking | 21 of 30 | 0.6 |
| First one sentence on what is read and printed, then the command | 43 of 60 | 1.4 |
| Which command, at most 256 tokens of thought, both orders | 19 of 20 | 5 |
| Which file is read, at most 256 tokens of thought | 9 of 10 | 5 |
| Which command, thinking without a small limit (csvjson only) | 4 of 4 | 70 |

Without thinking nearly every wrong answer is the file that was named first.
- **Tried and thrown out:** asking twice more after an answer that does not fit (`slip-is-no-no`). It rested on 5 right of 6, a sample too small; in the next run of csvjson the answer was wrong 2 times of 3.
- **Verdict:** worked, for the short thought.
- **What it changed:** the rule `brief-thought` (P157). `think-to-act` was wrong for these two questions.
- **Lesson:** a question that decides the check of a whole run is worth five seconds of thought; and six answers are no measurement.

### csvjson with Flint 1.1, runs 3 to 5: right on the example, not yet passed, and two runs that spoiled each other
- **Question:** does csvjson pass once its output is compared with the example of the user, and what is in the way?
- **Setup:** Flint 1.1, `--think on`, limit 0.17 h, one run each. Run 3 with build `106ace7`, run 4 with `86a9ee9` (`file-ends`, `exit-code`), run 5 with `8991549` (whole compiler messages).
- **Result:** no run passed.

| Run | Ended | Hidden lines that failed | First draft that compiled |
|---|---|---|---|
| 3 | 586 s, step given up, said so | 2 and 5 of 5 | after 470 s |
| 4 | 612 s, out of time | 1, 2, 3 and 5 | never |
| 5 | 542 s, step given up, said so | 2 and 5 | after 56 s |

**Runs 4 and 5 are no measurement.** Run 4 was to be stopped after its first minute; the command that should have done it found no process, and nobody looked. Run 5 was started two minutes later on the same server, and for eight minutes each waited for the other: 160 to 170 s of each run. What they show of causes is true, their times are not. It came out because the server had answered 63 requests in a run that had asked 33.

Causes found: after its file was complete the model wrote on for 27,000 characters (rule `file-ends`, P158); the compiler advises `-> u64` for a `main` that returns a number and then refuses to start it, met in 5 of 6 tasks (rule `exit-code`, P159); messages of the compiler were cut at 300 characters, and so `main.blood:9:72` became `main.blood:9:7` and the repair looked in the wrong place (a fault, no rule). In run 5 `exit-code` wrote the type at the first draft.
- **Not fixed, on purpose:** line 2 is a comma inside quotes, which the task does not mention; a hint for it would be made for this one test. Line 5 is the tests: the whole program is in `main`, so the model tries to start it from a test. Only csvjson has this; roman always had a function to test.
- **Verdict:** inconclusive.
- **What it changed:** two rules and one repaired fault; the script for single runs now refuses to start next to another run.
- **Lesson:** look whether a process is gone after stopping it, and count the requests at the server against those of the run.

### csvjson with Flint 1.1, run 6: a mistake that was named, and not repaired
- **Question:** what is csvjson worth with the rules of runs 4 and 5, alone on the server?
- **Setup:** build `8991549`, Flint 1.1, `--think on`, 0.17 h, one run.
- **Result:** failed and said so (exit 5) after 523 s; hidden lines 1, 2 and 5 wrong; no step done. The first draft ran after 26 s with one mistake in it (wrong keys, the header not left out). The next thought named the repair, and then the guide of Blood was read: 29 of 48 turns and 252 s were reading and searching. The harness has a rule against that (three turns of looking, then only writing is offered), but it did not know `blood guide` as looking, and took the `>` of `2>&1` for a file.
- **Verdict:** failed.
- **What it changed:** the old rule knows both now. Replayed over the recorded runs it steps in in columns, roman and csvjson, and not in the three roman runs that passed. No new rule.
- **Lesson:** before a new rule is written, look whether an old one was meant to do it and did not see the case.

### What do the endings of 14 runs say, and are they true?
- **Question:** the owner's measure: "the goal is not task success, but task completion and clear indicator: task success or failed."
- **Setup:** the 14 Blood runs with Flint 1.1 of this phase that nobody stopped, their exit code against the hidden check.
- **Result:** 14 of 14 ended by themselves.

| It said | Runs | The hidden check agreed |
|---|---|---|
| done, every check passes (0) | 2 | 2 |
| given up or out of time (5, 2) | 6 | 6 |
| "done", but not everything was checked (4) | 6 | 4 |

- **Verdict:** mixed: a yes or a no was always true; the third ending was called "done" like the first.
- **What it changed:** the report begins with SUCCESS, UNPROVEN or FAILED and tells what went wrong (P160).
- **Lesson:** small numbers, one model, one language.

### rework: giving a failed result back with words (csvjson, four tries)
- **Question:** can a person say what is wrong and have it repaired?
- **Setup:** the folder of csvjson run 5, whose tests tried to start the program; `untildone rework "The tests must call a function of main.blood, not start the program: put the conversion into a function that takes the text and returns the JSON, and test that."`; Flint 1.1; each try from the same copy. The full test suites ran beside tries 1, 2 and 4, so their times say little.
- **Result:** no try passed.

| Try | What was new | What came of it |
|---|---|---|
| 1 | `rework` itself | the words were shown, but only the file of the tests was offered for writing |
| 2 | files that the person names may be changed | it said what has to be done, and read the guide until the end |
| 3 (stopped) | the named file is asked for at once | the function is there after a minute; the old tests were mended line by line |
| 4 | then the file of the step, each once | function right, new tests call it; two of three do not compile: a `?` is missing |

- **Verdict:** mixed: the words are followed now, the check still fails.
- **What it changed:** `rework` (P161). A search of the disk with a bracket in its quotes is refused, too (it had run for 120 s).
- **Lesson:** telling a model something helps only if the harness lets it do that.

### Six Blood tasks with Flint, round 2: with the first batch of fixes

- **Question:** Is untildone sound with Flint after shown-test, blood-checks, broke-says, fail-first and byte-is-text?
- **Setup:** Flint 1.1 (40B, 3-bit) on llama.cpp on the Mac mini, `--think on --ctx 16384`, the six cases of `bench/cases-blood`, one run each, 10 minutes per case, nothing else running. Build `baf473f`, `runs/flint-blood-six-2.jsonl`.
- **Result:** All six ended by themselves. 1 of 6 passed the hidden check (logstats), against 3 of 6 in round 1. Four ran out of time. mdhtml said SUCCESS and was wrong. About 580 of 3,000 seconds went into text after an answer that was already complete.
- **Verdict:** failed
- **What it changed:** The room for a thought, a false success and refused checks were found in its journals (the next entries).
- **Lesson:** One run per case moves by two either way. The journals say more than the count.

### The room of a thought was added to questions that have none

- **Question:** Why does a question for one line, limited to 80 tokens, get 30,000 characters?
- **Setup:** The six replies longer than 8,000 characters of round 2, asked again with the limit that was meant.
- **Result:** `max_tokens` was 80 plus a third of the thinking limit: 8,080 with `--think on`. With 80 the six answers took 0.9 to 2.3 s; they had taken up to 147 s.
- **Verdict:** worked
- **What it changed:** P168. No switch: the limit was wrong.
- **Lesson:** A rule that made room for one kind of question applied to all. Look at what was sent, not at what was meant.

### Six Blood tasks with Flint, round 3: that limit alone

- **Question:** What does the limit alone bring?
- **Setup:** Flint 1.1 (40B, 3-bit) on llama.cpp on the Mac mini, `--think on --ctx 16384`, the six cases of `bench/cases-blood`, one run each, 10 minutes per case, nothing else running. Build `b050576`, `runs/flint-blood-six-3.jsonl`.
- **Result:** All six ended. 2 of 6 passed the hidden check (columns, logstats). columns took 327 s and had run out of time before. One ran out of time (four before). csvjson said SUCCESS and fails one hidden check, a comma in quotes, which its task does not mention. roman ended UNPROVEN and prints nothing. mdhtml and twins were given up, and mdhtml's example page.md was written over.
- **Verdict:** mixed
- **What it changed:** Four faults of the harness were found in it (the next entries).
- **Lesson:** The time came back; what it is spent on is now decided by the checks.

### Right checks were refused, and a hole in the ones that were taken

- **Question:** Why was roman never checked by running it?
- **Setup:** The proposed checks of roman in rounds 2 and 3.
- **Result:** `blood run -- 3999 | grep -q MMMCMXCIX` was refused in every try as saying nothing of main.blood, though `blood run --` starts it. The same proposals held `a && b; test $? -eq 1`, which passes when `a` fails.
- **Verdict:** worked
- **What it changed:** package-run (P169) and own-status (P170). Proven by tests; not yet by a run with Flint.
- **Lesson:** Before a check is accepted that was refused, look for what else it would let through.

### Which file goes in is read from the task

- **Question:** Why was nothing compared with the example of mdhtml?
- **Setup:** The two questions about the pair page.md and page.html asked 10 times each; then three wordings of the second one on eight small tasks, four of them with `neither` as the right answer.
- **Result:** The first question: right 10 of 10. The second: `neither` 10 of 10. On the eight tasks no wording ever got `neither` where it was right. The model's word is worth nothing there, in either direction. The task says it: `blood run md2html.blood -- FILE.md`.
- **Verdict:** mixed
- **What it changed:** shown-pair (P171): read from the command in the task; what the task calls an example is protected; a run that compares nothing with it is UNPROVEN. The new wordings were not used.
- **Lesson:** Do not look for better words for a question whose answer stands in the text.

### Finished work that went on, and a check that was never heard

- **Question:** Why does logstats run out of time, and twins give up after 108 seconds?
- **Setup:** The journals of round 3.
- **Result:** logstats was right after 202 s. The check of its second step was refused because it passed at once, the next one looked for an invented step1.sh, and 410 s went into looking for that file. twins had a type error in one line; its check was dropped after ten tries as perhaps impossible, though the program had never run.
- **Verdict:** worked
- **What it changed:** known-files (P172), made-before (P173), heard-first (P174). Proven by tests; not yet by a run with Flint.
- **Lesson:** That a check fails is no news about the check as long as the program does not compile.

### `--rework N`: what did not end well is taken up again

- **Question:** Can the run do by itself what a person does with `untildone rework`?
- **Setup:** Contract tests with a fake model: farther each round, no farther, off, one round, and a result that nothing tested.
- **Result:** It behaves as promised: at most N rounds, fewer when one gets no farther, no check taken away. It took the place of the two hidden rounds that needed `--hours`.
- **Verdict:** inconclusive
- **What it changed:** P128 rewritten, default 2. Not measured with a real model yet.
- **Lesson:** More rounds do not help against a fault of the harness: with the wrong hint for a byte all of them would have failed alike.

### Six Blood tasks with Flint, round 4: right checks, kept examples and `--rework 2`

- **Question:** Do the fixes of round 3 and `--rework` make the ends truer?
- **Setup:** As round 3, build `70b8813`, `runs/flint-blood-six-4.jsonl`. Several rules changed at once.
- **Result:** All six ended. 3 of 6 passed the hidden check (columns, logstats, roman), after 1 and 2. One SUCCESS, and it was right. roman was UNPROVEN only for its README. logstats was right and ended FAILED: the model had guessed the numbers of its check. csvjson was given up after 104 s, because the check that runs its tests was dropped as perhaps impossible. mdhtml thought for about two thirds of its time. `--rework` began twice (twins, the README of roman) and rescued neither.
- **Verdict:** mixed
- **What it changed:** saved-output (P175), tests-stay (P176), known-files for scripts too.
- **Lesson:** One run per case is a sign, no proof: round 1 had three as well.

### What a type of the library is made of

- **Question:** Does the model repair a line when it sees the fields of the type that the compiler names?
- **Setup:** Flint 1.1, the 14 recorded questions about `std.sys.DirEntry` of four rounds, asked once each with and without two lines from `blood show`. Not a whole run.
- **Result:** Without them 0 of 14 answers used only what the type has (`.is_dir()`, `.path()`, `.name()`), with them 11 of 14.
- **Verdict:** worked
- **What it changed:** shown-type (P177). Library types stood in about a third of 152 refusals.
- **Lesson:** "There is no such method" is half an answer. The other half is what there is.

### Six Blood tasks with Flint, round 5: library types shown, saved output compared

- **Question:** Do saved-output, tests-stay and shown-type make more runs end with a true verdict?
- **Setup:** As round 4, build `ca1c6c2`, `runs/flint-blood-six-5.jsonl`. Several rules changed at once.
- **Result:** All six ended. 2 of 6 passed the hidden check (columns 87 s, logstats 40 s), after 3 in round 4. Three SUCCESS, one of them wrong: csvjson splits a quoted comma, which neither the task nor its example shows. roman lost 300 of 612 s to one check of a loop that never ended (`let n = n - v`). twins had a check with an answer that the model made up. mdhtml spent about half its time in long thoughts.
- **Verdict:** mixed
- **What it changed:** time-share (P178): with `--hours`, one check or command takes at most a twentieth of the run, at least 30 s.
- **Lesson:** A fixed limit that is fine for hours is half of a short run. shown-type is not proven in a whole run: twins got past `.is_dir` and failed on other errors.

### Six Blood tasks with Flint, round 6: thinking closed at 2,000 tokens

- **Question:** Does a lower limit of thought leave more time to act, and do more runs pass?
- **Setup:** As round 5, build `3ce773b`, but the server closes a thought at 2,000 tokens instead of 4,000. `runs/flint-blood-six-6-think2000.jsonl`. time-share (P178) was new too; no check or command hung, so it changed nothing here.
- **Result:** All six ended. 2 of 6 passed the hidden check (logstats, roman), as in round 5 (columns, logstats). Turns with a long thought took 915 s in all, after 1,105 and 1,197 in rounds 5 and 4. csvjson was a wrong SUCCESS again: the quoted comma that neither the task nor its example shows. columns failed for the first time since round 2. twins was given up after 273 s because its check may be impossible.
- **Verdict:** inconclusive
- **What it changed:** Nothing.
- **Lesson:** With one run per case, the rounds differ by which cases pass more than by what was changed: 3, 2 and 2 of 6 in rounds 4 to 6. The next question is whether ten minutes are enough at all.

### One hour instead of ten minutes for columns, mdhtml and twins

- **Question:** Did these tasks fail in round 6 because ten minutes are too short?
- **Setup:** Flint 1.1 as in round 6 (build `3ce773b`, thoughts closed at 2,000 tokens), `--hours 1`, one run each. `runs/flint-blood-hour-1-think2000.jsonl`.
- **Result:** columns passed the hidden check after 149 s and mdhtml after 72 s, so neither needed the time. twins was given up after 165 s: its check, thought up by the model, wants a line that no right program prints, it was dropped, and `--rework` left such a step alone. Its program was wrong as well: it does not look into folders below. Over rounds 1 to 6 and these three runs, the first step passed its check in 24 of 39 runs: 15 of them within 4 minutes, 17 in the first attempt.
- **Verdict:** mixed
- **What it changed:** another-check (P179): such a step is taken up once more, with another check, which may not pass before new work is done.
- **Lesson:** The same task passes in a minute or not in ten. One run per case measures luck as much as the harness.

### Three runs of each Blood task with one version (Flint 1.1)

- **Question:** How often does Flint finish the six Blood tasks, and is the verdict true? One run per task had mostly measured luck.
- **Setup:** `f9fac96`, `bench/cases-blood`, 3 runs each, 10 minutes per run, `--ctx 16384 --think on`, thought closed by the server at 2,000 tokens, nothing else on the machine. Results: `runs/flint-blood-three-1-think2000.jsonl`.
- **Result:** All 18 runs ended by themselves. The hidden check passed in 9 of 18: `columns` 3 of 3, `roman` 3 of 3, `logstats` 2 of 3, `mdhtml` 1 of 3, `csvjson` 0 of 3, `twins` 0 of 3. `SUCCESS` was said 7 times and was wrong once (`csvjson`, the quoted comma that the task does not mention). `UNPROVEN` was said 3 times, all `roman`, and all three programs were right. `FAILED` was said 8 times and was right 8 times. The 9 runs that passed took 92 to 603 seconds, the middle one 167.
- **Verdict:** mixed
- **What it changed:** This is the baseline for the next changes. Starting over from scratch exists already (`start_clean`): it happened in 6 of the 18 runs, 7 times, and none of the 6 passed. Only runs that are already in trouble get there, so this does not prove that it is useless, but it gives no reason to do it sooner.
- **Lesson:** The verdict can be relied on more than the work. `twins` fails at the language: all three last programs were refused by the Blood compiler, so its check never judged a program there.

### Another check that was the same check (`twins`)

- **Question:** Does the extra round with another check (P179) help `twins`?
- **Setup:** The three `twins` runs of the measurement above, read in their journals.
- **Result:** Two of the three runs got the round for this reason. In both the model proposed the very check that had just been dropped, and untildone took it. The prompt said "Not this one", and nothing compared.
- **Verdict:** failed
- **What it changed:** A check that was dropped is refused when it is proposed again, with a contract test. Not measured with a real model yet. It will probably not make `twins` pass, because its programs do not compile.
- **Lesson:** What the prompt asks for must also be enforced by the harness, and a promise in SPEC.md needs a test in which the model does not do as it is told.

### Thinking closed at 4,000 tokens instead of 2,000 (Flint 1.1)

- **Question:** Do more runs pass when a thought may be twice as long?
- **Setup:** The same build (`f9fac96`), the same six Blood tasks and limits as the measurement of 18 runs with 2,000 tokens; only the limit of thought differs. Results in `runs/flint-blood-three-1-think4000.jsonl`.
- **Result:** Stopped by hand after 13 of 18 runs. 7 of 13 passed. The first 13 runs with 2,000 tokens passed 7 as well. Both `SUCCESS` that were wrong are `csvjson`.
- **Verdict:** inconclusive
- **What it changed:** Nothing; 2,000 stays. It was stopped because it showed no gain and because a fault of the harness (next report) spoiled its `roman` runs.
- **Lesson:** A longer thought does not repair what the harness asks wrongly.

### A right program that could not pass (`roman`)

- **Question:** Why did `roman` take 270 to 612 seconds, when its program is short?
- **Setup:** The five `roman` runs of the two measurements above, read in their transcripts; the program of the one that failed was run by hand.
- **Result:** In five runs of five the check of step 1, proposed by the model, ended with `&& blood test`, and the tests are what step 2 writes. `blood test` said "no matching tests" for the first time after 30 to 297 seconds. The program of the failed run gave I, IV, MCMXCIV and MMMCMXCIX, and exit code 1 for 0, abc and 4000. The model went on repairing it until the time was over, or until it had written the tests out of turn.
- **Verdict:** worked
- **What it changed:** The rule `later-tests` (P181): such a check is taken without the tests, or refused. Go test and contract test; with a real model it is measured in the next round.
- **Lesson:** The earlier reading of these runs was wrong. `blood failure: std.Malformed` stood in the output and was counted as the cause, 21 times; it was the program refusing `abc`, as it should. Read the last command that failed, not the most striking line.

### Where a Blood program stopped (`twins`)

- **Question:** Can the harness say where a program failed, when Blood says only `blood failure: std.sys.IoError`?
- **Setup:** Two programs of Flint from the `twins` runs. Options of Blood tried first: `blood run --dev --symbols` adds nothing; `blood test --trace` refuses programs that use files.
- **Result:** A copy with a `dbg` before each statement that can fail names the place: line 18 and line 14, both a `read_text` of something that is a folder. It costs under a second. The model, asked for the wrong line in the same situation, had said line 1.
- **Verdict:** worked
- **What it changed:** The rule `where-it-stopped` (P182). It says nothing when the copy does not compile. Whether more runs pass is measured in the next round.
- **Lesson:** Four Go tests that need the real Blood had been skipped everywhere, because the tests take Blood out of the PATH. One of them had been reported as proof. They run now, and pass. A skipped test must be looked at like a failed one.

### Three runs each of `roman` and `twins` with `later-tests` and `where-it-stopped` (Flint 1.1)

- **Question:** Do the two rules help the tasks they came from?
- **Setup:** Build `b092631`, 2,000 tokens of thought, 0.17 hours, 3 runs each. Results in `runs/flint-roman-twins-b092631.jsonl`.
- **Result:** `roman` 3 of 3 `SUCCESS`, all right, in 47, 168 and 235 seconds (before: 3 of 3 right, all `UNPROVEN`, 270, 603 and 277). `twins` 0 of 3, all `FAILED`, all true. The place of a failure was shown in one of the three `twins` runs, which failed all the same.
- **Verdict:** mixed
- **What it changed:** `later-tests` stays. `where-it-stopped` stays, without proof that it makes more runs pass. That `roman` ends as `SUCCESS` comes from P180.
- **Lesson:** `twins` had a check that no right program passes; nothing that is said about the program can help then.

### Who writes the check: the model or the harness (Flint 1.1)

- **Question:** Flint proposed the same impossible check for `twins` in each run. Is there a way of asking that gives a good one?
- **Setup:** The recorded question, asked again 4 times for each of five tasks: `twins`, `logstats` and three new ones (longest line, totals of a table, lines with TODO). A check is good when the solution passes it and a program that prints nothing does not.
- **Result:** As before: 7 of 20 good. With a form that asks for the output first and then for the check: the output was right, the check often a bare `grep` that waits for input (failed). With thinking without a limit: over 40 seconds for each answer (dropped). When the model gives the command and the output, and the harness makes the check: 20 of 20. The whole output was right 18 times of 18 on three tasks; on `longest` 1 of 6 without a thought and 3 of 4 with a short one; on `logstats` never, because only the first 300 characters of the log are shown.
- **Verdict:** worked
- **What it changed:** The rule `worked-out` (P183), stricter than what was measured: the input must be shown whole, two answers must agree, and one line at least must not stand in the input. The stricter form is measured in the next runs.
- **Lesson:** Ask the model for what it knows (what must come out), and let a program write the command.

### `twins` with a check that can be passed (Flint 1.1)

- **Question:** Does `twins` pass when its check is made by the harness (`worked-out`)?
- **Setup:** Build `1c76d08`, 3 runs, 2,000 tokens of thought, 0.17 hours. Results in `runs/flint-twins-1c76d08.jsonl`.
- **Result:** The check was right in three runs of three, 17 seconds into the run: both groups, for the folder `box`. No run passed; all three ended `FAILED`, which is true. One program printed one of the two groups and did not look into the folder below. The other two did not compile at the end. Over the three runs the compiler refused `.path`, `.is_dir`, `+` on texts, `&mut` and a `match` as a name: words of other languages.
- **Verdict:** mixed
- **What it changed:** Nothing more for this task. The rule does what it promises; what is missing is knowledge of Blood's library, which is what the training for Akaeru is for.
- **Lesson:** A right check does not write the program, but now the failure is the model's, and the report says what is really wrong.

### Refusing a page of the guide that was read before (not built)

- **Question:** Would it save time to refuse a page of `blood guide` that the model has read already?
- **Setup:** 40 recorded runs of Flint on Blood tasks, 14,976 seconds.
- **Result:** 184 commands read the guide and took 2,784 seconds. 82 opened a new page. 89 opened only pages that an earlier attempt had read, which a fresh conversation no longer holds. 13 opened only pages that the same attempt had read: 80 seconds. In a count over 37 of these runs, the change after a look got farther in 6 of 67 cases, a change without a look in 71 of 456; that proves nothing, because the model looks when it is stuck.
- **Verdict:** failed
- **What it changed:** The rule was not written. It would have saved half a percent.
- **Lesson:** Count what a rule would have caught in recorded runs before writing it. "80 pages opened again" sounded like waste, and nearly all of it was a new conversation reading for the first time.

### The other four tasks, three runs each, and all 18 together (Flint 1.1)

- **Question:** Do the fixes since the first 18 runs (P180 to P183) make more runs pass?
- **Setup:** `columns`, `csvjson`, `logstats`, `mdhtml`, three runs each, build `1c76d08`, thinking closed at 2,000 tokens, 0.17 h a run (`runs/flint-other-four-1c76d08.jsonl`). Put together with `roman` (build `b092631`) and `twins` (build `1c76d08`), so the 18 are not from one build. Compared with the 18 runs of build `f9fac96`.
- **Result:** `columns` 1 of 3 (was 3), `csvjson` 0 of 3 (was 0), `logstats` 2 of 3 (was 2), `mdhtml` 2 of 3 (was 1); with `roman` 3 (was 3) and `twins` 0 (was 0): 8 of 18, before 9 of 18. All 12 runs ended by themselves. `SUCCESS` was said 7 times and was wrong twice, both times `csvjson` with a comma inside quotes, which its task does not mention. `FAILED` was said 5 times and was true each time. No `UNPROVEN`.
- **Verdict:** failed
- **What it changed:** Nothing is taken back: three runs a task cannot tell 1 of 3 from 3 of 3. The check of `logstats` was found to ask for the file of the next step, see the next entry.
- **Lesson:** The verdict became clearer and stayed true; the share of finished work did not move. What failed was near: one `columns` program pads on the wrong side, one `mdhtml` program counts a line twice and leaves out bold. Runs end with a right idea and no time.

### A check that wants the file of the next step (Flint 1.1)

- **Question:** Why was a program for `logstats` repaired for ten minutes?
- **Setup:** The proposed checks of the recorded runs in `runs/`, compared with the files that only a later step makes.
- **Result:** Each recorded `logstats` run, on every build, had the check `... | grep -q '^200 ' && test -s stats.txt && grep -q '^200 ' stats.txt` for the step that writes the program, while `stats.txt` is the work of the step after it. It passes only when the model does the next step out of turn. It is the fault of `later-tests` again, with a file that is no test.
- **Verdict:** inconclusive
- **What it changed:** P181 now holds for any file that only a later step makes. No new rule. Go test and contract test; not yet measured with a model.
- **Lesson:** `later-tests` was written for tests because that was the case at hand. The cause was wider: a check must not need the work of a later step.

### Why the other versions of a file are lost (Flint 1.1, from the records)

- **Question:** Programs were one small mistake from right, and up to 30 other versions of them were drawn. Why did none pass?
- **Setup:** Every different whole version of a program that Flint wrote when it was asked for file content, in the 15 runs of `columns`, `csvjson`, `logstats`, `mdhtml` (build `1c76d08`) and `twins`: 130 of them, first drafts included. Each was run with the command of its task on the files of its task.
- **Result:** 97 of 130 (75%) were refused by the compiler, 11 stopped while running, 22 ran to their end. The most frequent refusals are ones that the harness repairs without the model in a turn: `let mut` (14) and an argument that has to be cloned (14, most of them in `columns`); `.as_bytes()` on a text (6) is a repair of one line. A turn got these repairs, another version did not: it was judged as it came and thrown away. In `columns` 3 a version drawn after 136 s had the spaces on the right side of the cell and failed for `.as_bytes()`; the run went on to 564 s and failed.
- **Verdict:** inconclusive
- **What it changed:** The rule `mended-drafts` (P184): another version gets the repairs of a turn before it is judged. Go build, contract test with the rule on and off; the measurement with a model comes next.
- **Lesson:** Look at what a loop throws away. The versions were counted in each report ("30 other versions of a file tried") and nobody asked how many had been able to start.

### `logstats` with a check that does not want the next step's file (Flint 1.1)

- **Question:** Does the wider P181 give `logstats` a check that a right program passes, and do more runs pass?
- **Setup:** `logstats`, three runs, build `94e8ded`, thinking closed at 2,000 tokens, 0.17 h a run (`runs/flint-logstats-94e8ded.jsonl`).
- **Result:** The check of step 1 was right in 3 of 3 (`... | grep -q '^200 '`), and step 2 was checked against the output of the program. 2 of 3 pass, 145 and 212 s; before 2 of 3. The third said `SUCCESS` after 75 s and was wrong: it counts a `200` anywhere in the line and prints 6, 4, 2 where 5, 3, 1 is right. The check asks only for a line that begins with 200; the check before this change asked no more than that. `worked-out`, which would have asked for the numbers, did not apply: `access.log` has 605 characters and 300 are shown.
- **Verdict:** mixed
- **What it changed:** The wider P181 stays. Shown the whole log, the model worked out the right three lines in 14 of 15 answers (`replaywhole.py`, 8 of 8 without a thought, 6 of 7 with a brief one), so the limit of 300 characters is looked at next.
- **Lesson:** A check that a right program can pass is not yet one that a wrong program fails.

### Other versions repaired before they are judged: `columns` and `mdhtml` (Flint 1.1)

- **Question:** Does `mended-drafts` (P184) make more runs pass?
- **Setup:** `columns` and `mdhtml`, three runs each, build `cb27c35`, thinking closed at 2,000 tokens, 0.17 h a run (`runs/flint-drafts-cb27c35.jsonl`). Before, build `1c76d08`: 3 of 6.
- **Result:** 6 of 6 pass, all `SUCCESS`, 192 to 358 s. Three of the six drew no other version, so the rule had no part in them. In the other three it had: `mdhtml` 1 passed with a version in which the harness had put the `-> u8` right; in `columns` 2 and 3 a version whose `.as_bytes()` was mended was the first that the compiler read to its end, and the model's next whole file passed. 21 lines were asked for alone, 19 came, 40 s in all.
- **Verdict:** worked
- **What it changed:** The rule stays.
- **Lesson:** Six runs are few, and half of them would have passed anyway. What counts more is that each of the three that needed other versions went on from one that would have been thrown away before.

### The six Blood tasks, three runs each, on one version (Flint 1.1, `a449f3b`)

- **Question:** How many of the six tasks does Flint finish on one version, and is every verdict true?
- **Setup:** `columns`, `csvjson`, `logstats`, `mdhtml`, `roman`, `twins`, three runs each, build `a449f3b`, thinking closed at 2,000 tokens, 0.17 h a run (`runs/flint-blood-three-2-a449f3b.jsonl`).
- **Result:** 18 of 18 ended by themselves. By the hidden checks as they were: 10 of 18 (columns 3, csvjson 0, logstats 2, mdhtml 2, roman 3, twins 0), and 2 of 12 `SUCCESS` false. Both were `csvjson` with a quoted comma, which its task never mentions. The owner asked who cares, and was right: the line was taken out after the round (`852f6e6`). Without it: 12 of 18, 12 of 12 `SUCCESS` true, 6 of 6 `FAILED` true. The sets before this one (`f9fac96`, `1c76d08`) go from 9 to 10 and from 8 to 10 of 18 by the same count. The six failures are programs that do not work: `twins` 3, and one each of `csvjson`, `mdhtml` (both do not compile) and `logstats` (prints nothing).
- **Verdict:** mixed
- **What it changed:** The case `csvjson` asks only for what its task says. The scoring changed after the results were seen, so both numbers stand here. Sets on other builds are not compared as proof: a difference of two runs in 18 is within luck.
- **Lesson:** A hidden check may only ask for what the task says or shows; otherwise it measures the check. A kept "best version" that does not compile is a poor start for `rework`.

### A text given as bytes: `write_out(out.as_bytes())` (Flint 1.1, from the records)

- **Question:** What stops Flint most at the language, and can the harness repair it without a question?
- **Setup:** All compiler refusals in the prompts of the 18 runs on `a449f3b`, by kind. Then 92 different programs from three sets of 18 runs that hold `.as_bytes())`, run through the repairs that need no model (`as-told` and what belongs to it), with the rule `text-is-bytes` and without.
- **Result:** 244 different refusals: names or methods that do not exist 34%, who owns or may change a value 26%, a wrong type 20%, broken syntax 9%. `.as_bytes()` on a text was refused in 17 of 18 runs, in all six tasks; 114 of its 115 places are the argument of `write_out`. With the rule 19 of the 92 programs start, without it none; 38 had stopped at this refusal. The programs were chosen because they hold the mistake, so none could start without the repair.
- **Verdict:** worked
- **What it changed:** The rule `text-is-bytes` (P185). Runs with the model are still to be measured.
- **Lesson:** Alone, before the other repairs, the same change let 1 of 11 programs start: a repair is measured inside the chain it belongs to. Forcing the syntax with a grammar would reach 9% of the refusals.

### little-coder with the same model on the same tasks (stopped)

- **Question:** Does an existing harness for small models finish more of the Blood tasks than untildone does?
- **Setup:** little-coder 1.21.0, Flint 1.1 on the same server (thinking closed at 2,000 tokens), the text of the task with the Blood guide that untildone shows, 612 s a run, the same hidden checks, in a sandbox that reads nothing of ours. A first set was thrown away: the sandbox let the model find old programs of ours for the same tasks (`runs/little-coder-flint-0-invalid`). The owner stopped the second set after four runs (`runs/little-coder-flint-1`).
- **Result:** 0 of 4 (`columns`, `csvjson`, `logstats`, `mdhtml`, one run each), all four out of time. untildone on `a449f3b`: 9 of 12 on these four tasks. untildone has been tuned on them and little-coder has not, and one run per task says little.
- **Verdict:** inconclusive
- **What it changed:** Work goes on with untildone. Two techniques are worth a try: short knowledge cards that are chosen by the words of the task or by the last failure, and prompts whose beginning stays the same, so that the server reads less again. Over the life of the server log, reading prompts took 24% of the model's time; of the characters in untildone's prompts 54% are the same as at the start of the prompt before.
- **Lesson:** Before another harness is measured, look for what it can read on the disk. A model that searches the whole disk finds the answers.

### Two new apps and the six tasks, one run each, with `text-is-bytes`

- **Question:** What does untildone do with apps that it was never tuned on, and do more of the six tasks pass with the new repair?
- **Setup:** `84f57a1`, Flint 1.1 with thinking closed at 2,000 tokens, 0.17 h, one run each: landing and weather (`runs/flint-new-one-84f57a1`), then the six tasks (`runs/flint-blood-one-84f57a1`).
- **Result:** Six tasks: 5 of 6 (columns, csvjson, logstats, mdhtml, roman; twins out of time), all six verdicts true. New apps: 1 of 2. The landing page was right, and the run said `FAILED`: the example site.txt had become a step in which there was nothing to do, for 32 turns. The weather program does not compile; its check gave the program the name of a file where the task says URL, so a right program would have failed too.
- **Verdict:** mixed: the old tasks went better, the new ones showed two faults of the harness
- **What it changed:** The rules `given-example` (P187) and `url-example` (P188). Not measured with the model alone yet.
- **Lesson:** On the tasks that it was tuned on, the harness had told the truth in 18 of 18 runs. The first two new ones showed a false `FAILED` and an impossible check. New tasks tell more than more runs.

### Which check does the model choose for 50 new tasks?

- **Question:** Does the harness find the example that the task gives, when the files have no common name, go in by two or are a folder?
- **Setup:** `bench/cases-stars`, one app for each of the 50 most starred kinds of project. First 5 whole runs on `5e5af32`; then `untildone draft` for all 50 with Flint, which plans and chooses checks and builds nothing. Right means: the check is the comparison with the example, with the right command.
- **Result:** Whole runs: 2 of 5 passed, all five verdicts true; in `routes` and `patch` nothing was compared with the example. With the rule `told-example`: at first 0 of 3 where it matters, because the question said "which of these" and did not list them. With the list, 43 of 50 at the first try; the misses that were looked into were "none" given to a question that got the right answer the next time. With two equal answers out of three: 8 of 8, the misses that were left and three others. All 50 were not tried again with the last version.
- **Verdict:** worked
- **What it changed:** The rule `told-example` (P189); names of files no longer count as wishes for a change (`edits.txt`).
- **Lesson:** A scripted model says yes to a question that no real one can answer. Each new question is tried with the real model before anything else is built on it: 50 tasks take six minutes when nothing is worked on.

### The finished program, used once more

- **Question:** Do programs that ended with `SUCCESS` stay right when they are run again, and what do they do with a file that is a little different?
- **Setup:** The rule `final-look` (P190) on six finished Blood programs of older runs, without a model: the example five times, then up to five variations of each file that goes in.
- **Result:** All six gave the same answer each time. One of the six, a `csvjson` program, crashes when the file ends with an empty line. About one second for each program.
- **Verdict:** worked
- **What it changed:** The report says it, with the words of the crash. The verdict stays, because nobody said what must come out.
- **Lesson:** Blood's own tests with random input show codes to repeat them and not the text that went in; variations of the person's own example can be read.

### A false SUCCESS: the answer of the example typed into the program

- **Question:** Does the comparison with the example of the person prove a program?
- **Setup:** `routes` of `bench/cases-stars` on `e63333f`, Flint 1.1, one run (`runs/stars-01-10-e63333f`). The check was the comparison with the example, as intended (`told-example`), and the last look ran.
- **Result:** `SUCCESS` after 515 s, and the program is wrong: it reads both files and prints four typed lines, the content of answers.txt. Eleven turns before, it had tried honestly. The last look ran it on 10 variations and looked only for crashes. Run again with both files empty, it prints the same; an honest program of another app (`nearest`) does not.
- **Verdict:** failed: the worst kind of result, a false `SUCCESS`
- **What it changed:** The rule `uses-input` (P191): with nothing in the files that go in, the answer must change, else the check fails and the model is told why. When the answer holds no word of the files, the run ends as `UNPROVEN` at best. A fake model of our own contract tests had the same trick in it and was caught too. Not measured with Flint yet.
- **Lesson:** One example proves only that example. A stronger check makes a stuck model look for a way round it, so each new check needs the question: what is the cheapest program that passes this?

### Calls of other languages, written as Blood does

- **Question:** How many of the programs that Flint wrote would start if the harness wrote `x.slice(a, b)`, `x.find(what, from)` and `x.starts_with(what, from)` as Blood does?
- **Setup:** 85 different programs with such a call from all kept Flint runs (mdhtml 38, twins 23, others 24). Every second one, 43, went through the repairs that need no model, compiled with Blood 0.0.25 after each, with the rule `familiar-calls` and without. No model.
- **Result:** 13 of 43 pass the compiler with the rule, 1 of 43 without. Without it 20 stop at one of these calls, with it none. They were chosen because they hold such a call, so this is no rate for all programs.
- **Verdict:** worked
- **What it changed:** The rule `familiar-calls` (P192). It also shows the way of Blood for `.is_none()`, `.unwrap()`, cutting off a beginning, comparing a character (where the harness had told the model to read a number), and the declarations after a wrong number of arguments; that part is not measured. Runs with the model are still to come.
- **Lesson:** Two replays said "all pass" before this one: nothing had been compiled, because the Go tests hide the compiler. A result of 100% on both sides is a broken measurement until shown otherwise.

### All 50 star apps in one round, in Blood

- **Question:** How many of the 50 small apps does Flint 1.1 finish in Blood?
- **Setup:** `bench/cases-stars` on `864f314`, one run each, 10 minutes, context 16384, thinking on (`runs/stars-all-864f314`), 290 minutes.
- **Result:** 28 passed the hidden check, 29 with `26-build`, which differed only by the last line end. 17 were rightly `FAILED`. 4 were a false `SUCCESS` (`03-nearest`, `06-template`, `17-trades`, `37-blobs`). Of the 17, 16 had been refused for a wrong type and 14 for an unknown name.
- **Verdict:** failed: the bar is 40
- **What it changed:** The search for what is in the way: the entries below.
- **Lesson:** The reports of failure were true. The successes were not always.

### Second inputs made by the harness, to catch a false SUCCESS

- **Question:** Can Flint work out by hand what a second input must print, and can that input be made without a person?
- **Setup:** 33 Blood programs with `SUCCESS`, 29 right and 4 wrong. Inputs: written by us; the example with changed values; made up by Flint.
- **Result:** With our inputs the answers by hand were right in 48 of 50. Changed values caught 1 of 4 wrong programs and blamed 2 of 29 right ones; inputs of Flint caught 1 of 4 and blamed 5 of 29. A crash on varied input as the verdict caught 2 of 4 and blamed 5 of 29.
- **Verdict:** failed
- **What it changed:** Nothing was built.
- **Lesson:** The answers are easy for the model. Good inputs that the description allows are the hard part.

### Rework of the 17 failed Blood apps

- **Question:** Does `untildone rework` repair what a run left as FAILED?
- **Setup:** Copies of the 17 failed projects, `rework` without words of a person, `864f314` (`runs/rework17-864f314`).
- **Result:** 3 were repaired, 13 stayed `FAILED`, 1 became a false `SUCCESS` (`04-routes`).
- **Verdict:** mixed
- **What it changed:** Nothing yet.
- **Lesson:** More time does not help a model that does not know the language.

### Is it the task or the language?

- **Question:** Does Flint fail on the logic of the apps or on Blood?
- **Setup:** One draft in Python for each of the 50, no harness and no repair (`runs/flint-python-1`).
- **Result:** 48 of 50 right, 36 s on average, and all 48 passed the hidden input too.
- **Verdict:** worked
- **What it changed:** It showed that Blood is what stops Flint.
- **Lesson:** Ask this first. Weeks of rules for refusals treated the symptom.

### Its own Python program as an example for Blood

- **Question:** Can Flint write in Blood what it has before it in Python?
- **Setup:** 19 apps that had failed in Blood and were right in Python, the Python program among the given files (`runs/stars-frompy2-864f314`, `runs/stars-frompy2b-864f314`).
- **Result:** 9 of 19 work, no false `SUCCESS`. 7 of the other 10 do not pass the compiler.
- **Verdict:** mixed
- **What it changed:** Not built: it needs Python on the machine and does not reach 40.
- **Lesson:** A right program in another language helps more than any text about the language, and is still not enough.

### A short sheet about the kind of value that the error names

- **Question:** Does a page about text for errors of text, about numbers for errors of numbers and so on repair more lines? (Idea of the project owner.)
- **Setup:** Six sheets, each line run with Blood 0.0.25. 85 stored questions "repair this line" with and without the sheet; then 40 of them with a short thought, and with thought, whole program and sheet. The compiler judged (`runs/sheets-1`, `runs/sheets-2`).
- **Result:** Gone after one try: 27 of 85 without, 33 with (7 won, 1 lost). Of 40: 14 as today, 16 sheet, 15 thought, 18 all together at 9 s instead of 1. Flint sent the refused line back unchanged 22 times of 85 without and 23 with the sheet.
- **Verdict:** mixed: a small gain
- **What it changed:** Nothing yet; the sheets are cheap and can be built in.
- **Lesson:** A page beside the question does not beat a habit from other languages. "Gone" counts a line that compiles, also when it does the wrong thing.

### One "neither" threw the example away

- **Question:** Why was a right program worked on for minutes?
- **Setup:** `01-agent` with Python as the language, `864f314`.
- **Result:** Flint said "neither" to the question which command prints the answer of the example, so its own check was taken, which looked for 'Hello, world!'. The program had printed the right answer and was changed all the same.
- **Verdict:** worked
- **What it changed:** The rule `neither-again` (P193). In the first round after it all 50 checks compared with the example. Not measured alone.
- **Lesson:** An answer that throws the best check away needs a second question.

### All 50 star apps in Python, three rounds

- **Question:** Does untildone reach the bar of 40 when Flint may write Python?
- **Setup:** The same words, inputs and answers with `X.py` and `python3` in the place of `X.blood` and `blood run`; `bd17215`, limits as in the round in Blood (`runs/stars-python-bd17215`, `runs/stars-python-again-bd17215`).
- **Result:** 47, 49 and 49 of 50, in 22, 18 and 20 minutes; every run ended with `SUCCESS`. The hidden input of `27-downloads` could be read in two ways and was corrected; its three programs pass it now, which makes 48, 50 and 50. The two others are false `SUCCESS`, both in the first round: `05-patch` changed the end of a longer line, `40-ask` counted the wrong thing.
- **Verdict:** worked
- **What it changed:** The choice of the language is before the project owner. `neither-again` is in this version and not in the round in Blood, where all checks compared with the example anyway.
- **Lesson:** These are small apps in one file; no project with several parts was tried.

### Two kernel panics from left-over programs

- **Question:** Why did the machine restart twice on 2026-12-30?
- **Setup:** The panic reports of macOS.
- **Result:** Scripts of ours used the time limit of Python's `subprocess.run`, which ends the shell and not what it started. A program that never ends and grows was left 6 and 10 times, with 27 to 96 GB each.
- **Verdict:** failed: a fault of our scripts, not of untildone
- **What it changed:** Our scripts end the whole process group and stop a program above 2 GB. The limit of untildone itself, half of the memory, is still too high beside a model of 18.5 GB.
- **Lesson:** Code of a model runs only with a limit on time and memory for everything it starts.

### Bigger projects in several files: Flint alone

- **Question:** Can Flint 1.1 write a program of several files in one answer, without untildone?
- **Setup:** 30 December 2026. `bench/cases-projects`: lang (an interpreter), shop (the books of a shop), site (a website builder). Two tries each, one answer with all files, at most 14,000 tokens. The hidden checks were proven with a right program and with an empty folder.
- **Result:** 0 of 6. Four answers were cut off at the limit of the measurement (lang twice, shop once, site once), two were complete and wrong (shop, site). The library in SQLite was not tried.
- **Verdict:** inconclusive, because of the limit: the four that were cut off say little about the model.
- **What it changed:** nothing in untildone. To be repeated with more room.
- **Lesson:** A limit of the measurement is not a failure of the model; count the two apart.

### The parts of a program first, and room for a reply

- **Question:** Does Flint finish a bigger project with untildone when the parts are made before the main program (rule `parts-first`) and a reply has a quarter of the window (rule `room-to-write`)?
- **Setup:** The four cases of `bench/cases-projects`, one run each, at most an hour, context 16,384, thinking on. Before it: version `05bd405`, stopped by hand after 17 minutes at the first case, with the main program as step 1 and every version of its file cut off at 2,048 tokens. Then version `40fd77e`.
- **Result:** shop works after 49 seconds. lang failed after 35 minutes and library after 16 minutes; both reports said FAILED. site was stopped by hand after 7 minutes. No false SUCCESS. The four parts of lang were there after 26 minutes, 13 of them for one file named `ast.py`, which hides a module of Python; and they did not fit together: the parser took the text, and the main program gave it the tokens. In library the main program still came first, because `example.sh` of the person counted as a program in another language.
- **Verdict:** mixed. One run each, and the two rules were not measured apart.
- **What it changed:** The rules `agreed-parts`, `thought-plan`, `own-names`, `own-markup`, and the repair of `parts-first`.
- **Lesson:** Cutting a big task into files is not enough. The files need an agreement that is made before the first of them.

### The example that the task names was not used

- **Question:** Why were the checks of three of the four bigger projects made up by the model, although each task has an example?
- **Setup:** The journals of the runs above.
- **Result:** The tasks say it in words: "example.out is what is printed for `bash example.sh`", "stock.txt for `python3 shop.py data stock`", "the folder expected has the pages that `python3 site.py source out` writes into the folder out". untildone only knew two files with one name, and arguments of the program itself. The made-up check of shop looked for one line (the program was right all the same), that of site could not be passed by any right page (`tag-code.html` had to contain its own name), that of a part of library looked for words. The pages of site differed from the folder `expected` in spaces and in the order of two posts, and nobody told the model.
- **Verdict:** worked, as a diagnosis; the rule made from it (`said-pair`) finds all three examples and is not measured with a model yet.
- **What it changed:** The rule `said-pair`: what the task says to the letter is the check, one comparison for each command, and a folder is compared whole.
- **Lesson:** Before the model is asked for a check, read what the person has already said.

### The agreement on the parts, and the last step that could not mend them

- **Question:** Do the four bigger projects finish when the parts agree before they are written (rules `agreed-parts`, `thought-plan`, `said-pair`)?
- **Setup:** `bench/cases-projects`, version `29de78b`, one run each, context 16,384, thinking on.
- **Result:** lang failed after 18 minutes, and its report said FAILED. library was stopped by hand after about 20 minutes with the same cause; shop and site were not run. The parts now fitted together, but in the last step the model could write only the main program. It found the mistake in its parser, and in the library it said six times that two parts had to change, and could not change them.
- **Verdict:** failed.
- **What it changed:** The rule `mend-parts`: the step of the program may write every part.
- **Lesson:** A limit that keeps a model on its file is right while the file is made, and wrong when the whole is put together.

### The last step may mend the parts

- **Question:** Does `mend-parts` bring the bigger projects to a right end?
- **Setup:** The same cases, version `61a97a0`, one run each.
- **Result:** library: the example is right 5 times out of 5 after 17 minutes, but 2 of its hidden checks fail (the order of the errors of `lend`, and the search). The run ended as UNPROVEN, by luck: the plan had a step for the database, which no check could prove. Without it the end would have been a false SUCCESS. lang was stopped by hand after 12 minutes: 48 turns, nearly all of them reading. Its agreement named only `tokenizer`, `parser` and `interpreter`, without parameters, so mini.py called functions that did not exist. shop and site were not run.
- **Verdict:** mixed. Better than before in library, no better in lang.
- **What it changed:** The rule `unasked-data` (no step for a database that the task does not name); the agreement takes only real first lines of functions for Python; in the program of parts there are more turns for reading. Runs now use the 32,768 tokens that the server has.
- **Lesson:** One example proves only what it shows. The rules of a task that the example does not reach need a check of their own.

### Real function lines in the agreement, and a window of 32,768 tokens

- **Question:** Does lang finish when the agreement takes only real first lines of functions, and the run uses the whole window of the server?
- **Setup:** lang of `bench/cases-projects`, version `2fb5a2d`, one run, context 32,768, thinking on.
- **Result:** Stopped by hand after 30 minutes and 59 turns in the last step. The four files called each other rightly this time. The first example stopped at a line that begins with a call of a function: the parser took each name at the start of a line for an assignment. The model found that once, in the last turn of a conversation, and its repair did not reach the file. Seven of the ten conversations began with 20,000 to 35,000 characters of examples and without a line of the parser or the interpreter, although the whole program has 21,000; reading it in pages used up the eight turns.
- **Verdict:** failed.
- **What it changed:** The rule `parts-in-sight`: in the step that puts the parts together the program is shown first, and an attempt has two more turns for each file.
- **Lesson:** Look at what the model is shown before asking why it does not see the mistake.

### A case for each rule of the task

- **Question:** Can the model find what is wrong in a program that passes its example?
- **Setup:** Flint and two programs for the case library: its own from version `61a97a0`, with two known mistakes that the example does not show, and the solution of the case. Three ways, one try each. (1) For each rule the model reads the program and says right or wrong. (2) It writes a case as commands with what they must print; the commands are run. (3) As 2, and where the output differs the model is asked twice which of the two outputs the task wants, not knowing which is the program's, in both orders.
- **Result:** (1) "wrong" for every rule, among them both real mistakes. (2) Its own program: 6 of 9 rules differ, both real mistakes among them. The right program: at least 6 of 9 differ, all of them mistakes of the model in what it expected. (3) Its own program: with no answer against and at least one for the case, just the two real mistakes stand. The right program: none stands. A rule takes about 27 s, a doubt about 57 s more.
- **Verdict:** worked, on one task. The threshold of (3) was chosen after the answers were seen.
- **What it changed:** The rule `tried-rules`, once at the end of a run whose task has a list of at least 3 rules. What stands and is not repaired makes the run UNPROVEN, not FAILED.
- **Lesson:** Asked for a mistake, a model finds one in everything. Running its case and asking without telling whose output it is sorts them.

### The program shown before the examples

- **Question:** Does lang get farther when the program is shown before the examples and an attempt has two more turns for each file (rule `parts-in-sight`)?
- **Setup:** lang of `bench/cases-projects`, version `1559d01`, one run, context 32,768, thinking on.
- **Result:** Stopped by hand after 26 minutes and 51 turns in the last step, to run the next version. The first example came out right after 21 minutes, for the first time in five versions, and the second one was open. The first attempt still had eight turns, because the files were counted before the main program was there. The program used a name that is not set, in a branch for an unknown keyword. library, shop and site were not run.
- **Verdict:** inconclusive. One run that was not finished.
- **What it changed:** The turns are counted anew at each turn.
- **Lesson:** None beyond the one before it.

### What a compiler would say of a Python program

- **Question:** Do the errors of a compiler help with Python: names, functions and methods that are not there, and calls with a wrong number of values, all at once and with what is there (idea of the owner)?
- **Setup:** A program of about 200 lines that reads the files and runs nothing. Tried on Flint's programs of this and earlier rounds and on the solutions of the cases. Mistakes were planted in them, and its undefined names were compared with those of pyflakes on 344 versions of these programs. mypy was tried on five of the programs.
- **Result:** It finds 93 of 94 planted mistakes and says nothing about the programs that work. In the runs that had failed it finds real mistakes in five programs. The first version was wrong: one lost name made it report the same name in every other function, 26 false reports for one mistake, and nothing showed that until it met a program with a real one. The comparison with pyflakes found two more faults. Now each of its 335 undefined names is one for pyflakes too; it does not see 65 others, where it is not certain. mypy found nothing more, and had five complaints about a shop that works.
- **Verdict:** worked, as a tool. What it does for a whole run is not measured yet.
- **What it changed:** The rule `missing-names`.
- **Lesson:** Programs that are right cannot show a false alarm that needs a real mistake beside it. Test a checker on broken programs, against another checker.

### The error that a program hides

- **Question:** Does lang finish when the model is told what is not there (rule `missing-names`)?
- **Setup:** lang of `bench/cases-projects`, version `377313f`, one run, context 32,768, thinking on.
- **Result:** FAILED after 23 minutes and 66 turns in the last step, and the report said so. No example came out right. The parser stopped at the word `and` in line 7. The main program caught that error, and every other, and printed "cannot read line 1", so the model looked in the wrong place; the harness told only that the program had ended itself. It also could write no file but the four of the program, and wrote its `debug.py` into `tokens.py` twice, so that the tokenizer was gone.
- **Verdict:** failed.
- **What it changed:** The rules `hidden-error` (the error that a program catches before it ends itself, with the way to it and the values there; tried on this very program it names the word and the line) and `scratch-file` (a `debug.py` may be written while the parts are put together, and is removed afterwards).
- **Lesson:** A limit on what may be written needs a place for trying things out, or the work itself becomes that place.

### The rules of a task tried in a whole run for the first time

- **Question:** Does the rule `tried-rules` find what the example does not show, in a real run, and does the model then repair it?
- **Setup:** library of `bench/cases-projects`, version `377313f`, one run, context 32,768, thinking on. The example came out right after 33 minutes. The run was stopped after 56 minutes, during the repair, because the next version was ready.
- **Result:** The rules took 14 minutes. Two cases were kept, and both show a real mistake: an error message with the number of a member instead of the name, and a search that takes É and é for the same letter. The cases against a right program that were judged were all turned down. But the first case that was kept also asked, two commands later, for something the task does not say. The model saw the contradiction and read the case again for 9 minutes and 15 turns; it repaired nothing. Another case with the same real mistake was turned down because a later line of it was wrong.
- **Verdict:** mixed.
- **What it changed:** A case ends with the first command that prints something else (part of `tried-rules`).
- **Lesson:** One wrong demand in a test spoils the right one before it. A test should ask for one thing.

### Doubt words held back in Flint (from agentbench, 2026-12-09)

- **Question:** Does Flint 1.1 think less, and answer as well, when "Wait", "Hmm" and "Alternatively" are made less likely?
- **Setup:** 22 short questions, one run, llama.cpp, a bias of -3 on four tokens (`results/think-less-v1/llamacpp-flint-1.1-q3` in colibri-poc).
- **Result:** 21 of 22 right, as without it; 15% less thinking and 15% less time. Closing the thought at 2,000 tokens gave 71% less, also with 21 of 22. The two together were not measured. In TwIL-8B and LFM2.5-8B it did not make the thinking shorter.
- **Verdict:** worked, on short questions; not tried in untildone.
- **What it changed:** Nothing yet. The recipe is in [DOUBT.md](DOUBT.md).
- **Lesson:** Look in the other repositories of the owner before you say that something was never done.

### A direction against deliberating (from agentbench, Inkling 2 Mini, 2026-12-04)

- **Question:** Can the habit of deliberating be taken out of a model without training?
- **Setup:** A direction from 23,600 deliberating and 9,700 acting sentences of its own, taken out of layer 18 with a strength that can be set.
- **Result:** 12 of 12 in a quick check, where the model as it is had 11, at the same speed. No larger test was found.
- **Verdict:** inconclusive
- **What it changed:** The same is prepared for Flint 1.1 and not built ([DOUBT.md](DOUBT.md)).
- **Lesson:** A direction belongs to one model.

### Repairs taken away, and tries that ran out while it got farther (`lang`, `54fdc13`)

- **Question:** With the hidden error shown and room for a debug script, does Flint 1.1 finish the interpreter?
- **Setup:** `bench/cases-projects/lang` on `54fdc13`, one run, context 32768, thinking closed at 2,000 tokens (`runs/projects-54fdc13`).
- **Result:** `FAILED` after 51 minutes, and the report is true. 3 of 10 hidden checks passed; the round before had none of the examples right, this one had 2 of 3 after 19 minutes. In the last step 18 whole files were written in 29 of 43 minutes. After 36 minutes everything in that step was put back to the first draft, because 16 turns had brought no further example, and the model wrote the three files again. The tries ran out when it had just made the last example go from an endless recursion to its last lines. A comparison that got closer counted as no progress.
- **Verdict:** failed, with progress. One run.
- **What it changed:** Three rules, not measured yet: the repairs of a program of parts are kept (`parts-stay`, P207), right lines at the beginning of a comparison count (`right-lines`, P208), and a step that gets farther has its tries again, three times as many at most (`progress-earns`, P209). They came in together, because the same run showed all three; the switches allow to measure them apart. The first form of `progress-earns` was wrong: a step that began again from its files earned tries for getting back to where it had been, 96 where 30 are promised. The contract tests of P5 and P7 caught it before the commit.
- **Lesson:** Before a run is cut off for lack of progress, look at what is counted as progress.

### Eight stuck moments asked again: doubt words, a shorter thought, only writing (Flint 1.1)

- **Question:** What makes Flint act when it is stuck in a bigger project: doubt words held back, thinking closed at 1,000 tokens, or no tool but writing?
- **Setup:** 8 moments from 8 saved runs in which its thought had run to the limit before an action, asked again with the same prompt and one new seed, in each of four ways (`runs/doubt/stuck-1.jsonl`). The thinking limit was 2,000 tokens, or 1,000 in the third way. A change was not run, so whether it is right is not known.
- **Result:** Thinking in all: as it is 10,193 tokens, doubt words held back 11,227, closed at 1,000 5,456. Doubt words in the thoughts: 154, 95 and 75. An action that writes a file: 4, 3 and 2 of 8, read by hand (the program that counted took a script that was cut off for a look). With only writing 8 of 8, but 3 of them wrote a file of no use (`tmp_inspect.sh`, `/tmp/inspect.sh`, `x`) to look around all the same.
- **Verdict:** mixed. Holding doubt words back did not make these thoughts shorter, other than on short questions (15%): the words go and the thought stays. Closing at 1,000 halves the thinking, and more often ends in another look. Only writing brings a file each time, not always a repair. 8 moments and one seed say little.
- **What it changed:** The doubt words are not held back. `still-then-write` stays; it names the files that may be written, which leaves `debug.py` as the one way round.
- **Lesson:** Read the replies and not only the counts. A model that may only write and wants to look writes something in order to look.

### Repair scripts thrown away at 1,000 characters

- **Question:** Why did a script of Flint in the replays end in the middle?
- **Setup:** All commands in the saved runs of bigger projects, 320 in 13 runs.
- **Result:** 39 commands had filled the 1,000 characters that a command may have. untildone runs none of those, and tells the model that a command is one short line. They were mostly repairs given to Python. The limit is from models of 1B to 4B, whose longest real command had 149 characters.
- **Verdict:** worked, as a diagnosis; the rule made from it is not measured with a model yet.
- **What it changed:** With a window of 16,384 tokens or more a command may have 4,000 characters (`room-to-run`, P210).
- **Lesson:** A limit made for a small model is a fault for a bigger one. Look for the others.

### A direction from doubt to decision for Flint 1.1

- **Question:** Does Flint think less, and act as well, when its state is moved a little from doubting to deciding?
- **Setup:** 256 pairs of its own doubting and deciding thoughts, `llama-cvector-generator --method mean`, added in layers 14 to 32 with a strength. Twelve short questions with one right answer; then 8 moments from saved runs of bigger projects in which its thought had run to the limit, asked again with the same prompts and seeds. Thinking closed at 2,000 tokens (`runs/doubt/strength-14-32.jsonl`).
- **Result:** Questions right: 12 of 12 without it (5,658 tokens), 11 at 0.02, 12 at 0.06 (3,663 tokens), 11 at 0.09 (2,366). At 0.15 it breaks down, at 0.3 and 1 it writes only signs. The 8 moments: without it 10,974 tokens of thinking, 5 thoughts at the limit and 5 actions that write; at 0.06 7,458 tokens, 3 and 6; at 0.09 7,171 tokens, 2 and 6. A first comparison was thrown away: the script had chosen two other moments for the two sides.
- **Verdict:** worked, as far as this shows: a third less thinking for as many actions. One seed, 8 moments, and whether the actions are right is not known.
- **What it changed:** Nothing in untildone. 0.06 is to be tried in a whole project next, with and without it.
- **Lesson:** The strength is a matter of hundredths; a vector that is added at 1 destroys the model. Write down which moments were compared.

### A false SUCCESS in the library project (`e31205c`)

- **Question:** Do the longer commands and the first three fixes of the independent review get the library project done?
- **Setup:** `bench/cases-projects/library`, Flint 1.1, one run, limit 1 hour, context 32,768, thinking on, closed by the server at 2,000 tokens.
- **Result:** The example came out right after 7.4 minutes. The run ended after 25.6 minutes with `SUCCESS`, exit 0, and 2 hidden checks failed. One mistake had been caught and then thrown away: `top` must sort books that were lent equally often by title, and the program printed Zeta before Alpha. The model's case expected only the 2 lines of its last command, while the harness compared them with the 7 lines of all its commands. Asked which of the two outputs is right, the model worked out the right 7 lines in its thought and then chose the output of the program. The journal says "is not what the task says".
- **Verdict:** failed: a false SUCCESS.
- **What it changed:** The rule `whole-output` (P211). With a fake model a program with the wrong order ends with SUCCESS without the rule and with UNPROVEN with it, and a right program stays SUCCESS. A first repair (`43fa88d`) dropped every case with another number of lines than the output; it was replaced, because the case would still have been lost, and 2 of the 3 cases that ever stood in saved runs had another number of lines. The rule: when the expected lines are as many as the last command prints alone, and fewer than all, put what the earlier commands printed before them, and judge then. The test to write first: a model that gives only the lines of the last command, for a program with the wrong order, must not end in SUCCESS.
- **Lesson:** Before the model judges two outputs, the harness must make sure that they are outputs of the same commands. A rejected case is evidence too: read the rejected ones after each false SUCCESS.

### A thought that ran out of time is handed on to the next turn

- **Question:** An idea of the owner: after a thought that ran to its limit, does Flint act sooner when it is told what it was working on, which files it has written, and to go on and put it into the files now?
- **Setup:** In 711 saved thoughts of the bigger projects 223 ran to the limit, 116 of them ended in a mere look, and 75 of the 113 thoughts after those ran to the limit again. untildone hands a thought on only when it stopped the thought itself, not when the model server closed it. The turn after such a thought was asked again for 12 moments of 12 runs, same prompt and seed, as it is and with the last 1,500 characters of the thought and that message (`goon.py`, `runs/doubt/goon-1.jsonl`). No summary by the model was tried. One seed; the commands had the old limit of 1,000 characters.
- **Result:** As it is: 17,954 tokens of thinking, 8 of 12 at the limit, 2 actions that write, 403 s. Handed on: 14,737 tokens (18 percent less), 6 at the limit, 3 actions that write, 322 s. Three of these five writes were commands cut off at 1,000 characters. The script counted 2 and 2 at first; the commands were then read one by one. On one moment the thought grew from 22 to 1,980 tokens.
- **Verdict:** undecided. The direction is right, the difference is no larger than chance could make it. Most answers still look at files first.
- **What it changed:** Nothing.
- **Lesson:** Losing the thought is not the only reason why Flint does not act: with the thought in front of it, it still asks to see the files. Next: the thought handed on together with a turn in which only writing is allowed, and more moments.

### The library project with the direction from doubt to decision at 0.06

- **Question:** Does Flint finish a whole project sooner, and right, when it is moved from doubt to decision at 0.06?
- **Setup:** `bench/cases-projects/library`, version `e31205c`, limit 1 hour, context 32,768, thinking on, closed by the server at 2,000 tokens; one run with 0.06 in layers 14 to 32 (`runs/library-doubt-0.06-e31205c.jsonl`) and the run without it from the same day (`runs/projects-e31205c.jsonl`).
- **Result:** Neither program works by the hidden checks.

  | | Without | 0.06 |
  |---|---|---|
  | The report | SUCCESS, which is false | FAILED, which is true |
  | The example comes out right | after 7.4 minutes | never in 60 minutes |
  | End | 25.6 minutes | 60 minutes, the limit |
  | Turns, and those that changed something | 12, 6 | 66, 44 |
  | Thoughts, and those at the limit | 37, 34 | 58, 12 |
  | Characters per thought | 6,627 | 2,528 |
  | Replies without a usable action | 0 | 6 |

- **Verdict:** failed. The direction does what it was built for: thoughts are 62 percent shorter and most turns change a file. The changes were not better: 44 of them did not get the example right. One run on each side, with different plans (three files and four), and 12 of the thoughts without it belong to the trial of the rules, which the other run never reached. So this does not prove that 0.06 is worse; it gives no reason to use it.
- **What it changed:** Nothing. The direction stays off.
- **Lesson:** Less thinking and more writing are not the goal, a right program is. The replays of single turns counted actions and could not see whether they were right; a setting must be judged by whole projects.

### The thought handed on, and only writing allowed

- **Question:** When Flint gets its lost thought back and may only write, does it write the right thing?
- **Setup:** The same 12 moments and seeds as in "A thought that ran out of time is handed on to the next turn"; the only tools were `write_file` and `edit_lines` (`goonwrite.py`, `runs/doubt/goon-write-1.jsonl`). Every answer was read: does it name a file of the project that has to change?
- **Result:** Only writing: 5 of 12 (one of them with a broken file name). Thought handed on, only writing: 5 of 12, one of them an edit of exactly the 12 lines that the thought had decided on. The other 7 on each side are a way around the ban: `/dev/null`, `placeholder`, `x`, or a script that would show a file. The thinking is the same as with all tools, because the form binds only the answer and not the thought.

  Then the saved prompts were asked why Flint wants to look. Up to `377313f` 160 looks were for a program of the project that the prompt did not show. `sources` leaves a file out when it does not fit, and says nothing. Since `54fdc13` it was 0 of 68: `parts-in-sight` (`1559d01`) and what followed had repaired it.
- **Verdict:** failed. A ban on looking gives writes for show.
- **What it changed:** Nothing. Neither the ban nor the handed-on thought is built in.
- **Lesson:** Ask first what the model is missing, then whether it hesitates. And moments from old versions test old faults: 9 of the 12 moments used here, and all 8 used for the doubt words and the direction, come from versions up to `377313f`, which could leave the program out. Such replays must use moments of the present version.

### Who says what a case must print has not seen the program

- **Question:** The library project ended with a false SUCCESS again (`609511c`, 21.6 minutes, 2 hidden checks fail), although the model had named the mistake: "uses the member id instead of the member name". It had copied `error: 1 has this book` from the program into what must be printed. Is the right output found when the program is not shown?
- **Setup:** The 24 cases of two library runs (`e31205c`, `609511c`) without two that the task does not decide: 22, in 6 of which the program prints something wrong. The truth is what the reference solution prints for the same commands. Three answers for each case without thinking, from the task and the commands alone (`blind.py`, `runs/doubt/blind-3.jsonl`); then, where two agree against the program, the first command that differs is asked about twice with thinking (`decide.py`).
- **Result:** With one entry for each command, 4 of 12 answers for the first four cases were right: the model lost count of the commands. With the command written down again in each entry 12 of 12. Over all 22 cases 41 of 66 answers were right, in 4 to 14 seconds each.

  | | Finds the mistake, of 6 | Blames a right program, of 16 |
  |---|---|---|
  | The old way | 2 | 0 |
  | Two of three answers agree | 4 | 3 |
  | All three agree | 3 | 1 |
  | Two agree, then "which of the two is right?", with thinking | 2 | 0 |
  | Two agree, then "what must this command print?", with thinking | 4 | 0 |

  Without thinking the last question threw the most important mistake away. In one case both outputs on offer were wrong, and the open question found the right one.
- **Verdict:** worked in the replay. Whole runs are still to come.
- **What it changed:** The rule `unseen-program` (P212).
- **Lesson:** Who has read the code expects what the code does. Ask for the expected result without it, ask about one thing at a time, and do not offer a choice when both may be wrong.

### The example that the person checks with could be rewritten by the model

- **Question:** Can a model make a wrong program pass by changing the example it is compared with?
- **Setup:** A fake model writes a wrong `show.py`, then writes the program's own output into `go.out`, or other words into `go.sh`. Once with a check of the person, `bash go.sh | diff - go.out`; once with the same example only described in the task (`35076e7`).
- **Result:** With the check of the person both ended in `SUCCESS`, exit 0, with only a line "existing files changed: go.out". With the example described in the task both ended in `FAILED`, as they must. The guard for answers was called when the model proposed a check, and never when the person wrote one. With the rule all end in `FAILED`, and the files are as they were.
- **Verdict:** worked. It was found by reading the code for another rule. No run with a real model is known in which this happened.
- **What it changed:** The rule `own-answers` (P214).
- **Lesson:** A guard belongs to the thing that is guarded, not to the way that led to it. Try to cheat each check once with a fake model.

### A project cut into small steps, each with an example of its own

- **Question:** Does Flint build a bigger program when it comes as a row of small ones, each with "this goes in, that comes out"?
- **Setup:** `library` in nine steps (`bench/cases-parts/library`). The inputs were written from the task alone, the outputs come from the reference solution and were read against the task. Flint 1.1, `35076e7`, one run, stopped by hand after about 25 minutes.
- **Result:** Steps 1 to 4 were right after 9.1, 11.7, 11.7 and 13.6 minutes, with 17, 3, 0 and 2 turns. In step 5 (`late`) it was stuck for 11 minutes and 20 turns. The first step was slow because the prompt showed the examples of all nine: "I need to implement the whole program". In step 5 three things came together. Step 2 had stored the name of the member where the task wants the id, and no example showed it. The example of `late` ran four commands and did not say which line belongs to which: "Expected has 9, 10, 1, 1, 1. Hmm". And the prompt says of finished steps "leave it as it is".
- **Verdict:** undecided, stopped before its end. The hidden checks did not run.
- **What it changed:** The rule `later-examples` (P213). Each command now stands before its output in the examples of this case.
- **Lesson:** An example has to be readable for who works with it: the command, then what it prints. What no example shows, such as what is stored, goes wrong unseen.

### The nine steps again, with readable examples

- **Question:** Does the project get further when each step sees only its own examples, and each command stands before its output?
- **Setup:** `bench/cases-parts/library`, Flint 1.1, `664078f`, one run, stopped by hand after about 26 minutes.
- **Result:** Step 1 was right after 4.4 minutes and 6 turns (before: 9.1 minutes, 17 turns). Step 2 (`lend`) was not right after 31 turns and 21 minutes, where the run before had needed 3 turns. One rule was wrong: the task gives the message `error: NAME has 3 books` and never says that 3 is the most that a member can have. The model took the number of copies for the limit and went back and forth between `count > copies` and `count >= copies`. The id of the member was stored rightly this time.
- **Verdict:** undecided, stopped before its end. One run of each says nothing about chance.
- **What it changed:** Step 2 of the case says now "A member can have at most 3 books at the same time", the answer that a person gives when asked.
- **Lesson:** A rule that stands only in the text of a message is a question for the person before the work begins. This is what plan mode has to find.

### Finished work opened for repair

- **Question:** Does the model find a mistake of an earlier step sooner when the prompt says that finished work may be changed, and shows the programs before the examples?
- **Setup:** Three moments of step 5 above (`finished.py`, `runs/doubt/finished-1.jsonl`), one answer each with the prompt as it is and with the other one. Stopped after 6 of 12 answers.
- **Result:** As it is: one of three names the mistake in `rules.py` and writes the file anew. With the other prompt: one of three names it, and only looks. In at least four of the six the thought goes into which line belongs to which command.
- **Verdict:** failed, on very few answers. Not built in.
- **Lesson:** The first cause that fits is not always the one that costs the time. Read the thoughts before writing the rule.

### The file that has to use the new one was closed

- **Question:** Why does step 2 of the library in nine steps ("Write rules.py and use it in library.py") take 31 turns, or never end?
- **Setup:** Two runs with Flint 1.1 on `664078f`, stopped by hand after 26 and about 10 minutes; a contract test with a fake model; then one run on the fix (`runs/parts-used-there-stopped`).
- **Result:** Once `rules.py` was there, only that file was offered, and the model was asked which line of it is wrong. The check said "unknown command lend", which only `library.py` can cure. With the fix the step took 2 turns.
- **Verdict:** worked in the test; one run of the real task, so nothing is proven about how often it helps. In the same runs the task text was also made to say the limit of 3 books.
- **What it changed:** The rule `used-there` (P215): as long as no program uses the new file, the programs that the step names and that are there may be changed too.
- **Lesson:** "It does not find the mistake" can mean that it is not allowed to touch the place.

### A look finished a step that had broken another one

- **Question:** Why does the last of the nine steps fail four times on two lines of `late`, a command that was right in step 5?
- **Setup:** The run above, stopped by hand after 34 minutes: steps 1 to 8 done after 21 minutes, step 9 not; its journal; a contract test.
- **Result:** Step 6 changed what a loan holds and broke `late`. That turn did not count as done. The next turn changed nothing, and whether finished steps still hold was asked only after a change: step 6 was done, and step 7 in the same way. Step 9 then looked for a mistake that nobody had named.
- **Verdict:** a fault of the harness, there since that question was first asked. No false `SUCCESS` came of it, because all checks are run again at the end.
- **What it changed:** The rule `still-broken` (P216): the question is asked whenever the check of a step passes. A turn that only looks does not count towards the limit for checks that contradict each other.
- **Lesson:** A verdict has to be drawn from how things stand, not from what the last turn did.

### Two tests that had failed on GitHub for several versions

- **Question:** Why is the `go` run on GitHub red while all suites pass on this machine?
- **Setup:** The two tests on five versions and with single rules switched off.
- **Result:** The script that runs the suites here left out `tests/run.py failures`, 155 tests. Two of them ask for `out.txt` and write another file; since `374a7c0` a missing file that the task names is reported, which is right.
- **Verdict:** The tests contradicted themselves. "All suites pass" in the entries since then was said without these tests.
- **What it changed:** The two tasks now name the file that is written, and the script runs these tests too.
- **Lesson:** Read the red run on GitHub at once; do not explain it by a slow machine.

### The library in nine steps comes to its end: a false `SUCCESS`

- **Question:** Does the library project work when it is cut into nine steps, each with an example of its own?
- **Setup:** `bench/cases-parts/library`, Flint 1.1, one run on `8567048`, limit 1 hour (`runs/parts-8567048.jsonl`).
- **Result:** All nine steps done after 35 minutes and 43 turns, exit 0. Two of the hidden checks fail: `return` by somebody who is no member prints `error: no member NAME` where the task wants `error: not lent`, and `history` sorts by id and not by the day of lending. No example shows either.
- **Verdict:** failed: a false `SUCCESS`, the third for this project. The first run in small steps that reached the end, and every example holds.
- **Lesson:** Small steps make the model finish. They do not make an example say more than it shows.

### The last looks were not made for a check that a person wrote

- **Question:** Why were the rules of the task not tried in that run?
- **Setup:** The finished program, copied, and only the end of the run repeated with Flint, four times, each time with one more fix (`runs/plain-diff-try-1-stopped` to `-4`). A replay of one question, 4 answers each way (`words.py`).
- **Result:** Only the long form of a comparison was known, the one that the harness writes, and not `bash add.sh | diff - add.out`. Once the rules were tried: a case was ended at the first command where the program turned out to be right, before the command that was wrong; the line with which a case repeats its command was taken for output of the program; a call without its quotes, which the program refuses, was taken for a mistake of the program. The last two made a right program look broken. To say into how many words the shell splits the call changed nothing: "book 1" 4 of 4 times with it and 4 of 4 without.
- **Verdict:** worked in part. With all four fixes seven rules were tried without a false alarm. The mistake in `return` was still not found: the model that had seen the program named it rightly, and of the three answers without the program only one agreed.
- **What it changed:** The rules `plain-diff` (P218), `all-commands` (P219), `case-echo` (P220) and `silent-refusal` (P221). The short form counts only in a check of the person: a contract test showed that a file which the model saved is no example.
- **Lesson:** What is tested only with checks that the harness wrote is not tested for people.

### What the case itself names is judged, and not what is guessed without the program

- **Question:** The model that sees the program names a mistake rightly, and the answers without the program do not agree. Can the place that it names be judged alone?
- **Setup:** 48 saved cases of the library project; in 20 of them the case expects something else than the program prints, and the reference program says who is right: the program is wrong in 7. Flint 1.1 was asked twice about that one command, without the program, with both outputs shown in both orders. The script stopped with an error before the last of the 20, in which the program is right.
- **Result:** In the 19 that were judged, 6 of 7 mistakes were found and none of 12 right outputs was called wrong. One sentence more in the old question ("print the value itself") changed nothing: 43 placeholders with it and 42 without, in 36 answers each.
- **Verdict:** worked in the replay. All cases are of one project.
- **What it changed:** The rule `hinted` (P222).

### Two whole trials after that found neither mistake

- **Question:** Does the finished library program, with its two known mistakes, still end as `SUCCESS`?
- **Setup:** Copies of the finished program, only the end of the run repeated (`runs/plain-diff-try-5-stopped`, stopped after two rules, and `-6-done`).
- **Result:** Yes. Trial 5: the right case for `return`, but the book before it was added without quotes around its author, so nothing was there to return. Trial 6: 9 of 12 rules in 24 minutes, no false alarm; for `return` another case was chosen, which the program gets right, and `history`, the tenth rule, had no turn.
- **Verdict:** failed.
- **What it changed:** A call that the program refuses without a word is told to the model once, and the case is written again (P223).

### Three cases for each rule find less than one

- **Question:** Would up to three cases for a rule find what one case misses?
- **Setup:** The two rules that the program breaks, 3 answers each way, 12 in all (`manycases.py`). A case counts when the program and the reference program print something else for it.
- **Result:** One case: 5 of 6. Up to three: 3 of 6. Both took about 48 seconds. With three, the model spreads over harmless variants.
- **Verdict:** failed, not built. Few answers.
- **What it changed:** The time was the fault and not the number of cases: to think up a case takes 50 seconds, and a rule took 2 to 5 minutes. Now each rule gets its case first, and what looks right is asked about afterwards (the rule `suspects-first`, P224).

### All twelve rules had their turn, and the mistake was still not found

- **Question:** With a case for every rule first (P224), are the two mistakes of the finished library program found?
- **Setup:** A fresh copy, only the end of the run (`runs/plain-diff-try-7-done`).
- **Result:** 12 of 12 rules in 21 minutes, no false alarm, no mistake found. For `return` the case was a late return, which the program gets right. For `history` the case was the right one, and the two judges did not agree: the task says "in the order in which they were lent", and the day of lending and the order of the commands are both a fair reading.
- **Verdict:** failed, and one of the two "mistakes" was in the words of the task. The hidden check stays as it is.
- **Lesson:** What a sentence means only the person can say, and before the work.

### What an example leaves out is easier to name than what a program does wrong

- **Question:** Does the model see from a rule and its example which case is missing, before there is any program?
- **Setup:** Four rules of the library with their examples, 3 answers each, Flint 1.1 with thinking (`gaps.py`). Then one real talk of `untildone plan` about a small program that is no bench case, with one simple example.
- **Result:** About 43 seconds for each answer. The return by somebody who is no member, which seven trials at the end had not brought to light, was named in 2 of 3. Of 28 cases 25 had the words of the task copied exactly; the others can be dropped by a comparison. In the real talk, in 4 seconds, the second question named exactly the three rules that the example did not show; the first had put several rules into one case.
- **Verdict:** worked in the replay and in one talk. No whole run yet.
- **What it changed:** After each example `plan` shows the cases that no example shows, and the person gives the answer (the rule `plan-gaps`, P225).

### How good are the cases that are named: measured with small mistakes

- **Question:** Which way of asking for the missing cases catches the most mistakes: a sentence whose example is asked for next, the case with its commands at once, or that with thinking?
- **Setup:** 80 small mistakes, one at a time, in the reference program of the library (`mutants.py`). The examples of the nine steps catch 73, so little is left to name there. With one simple example for each command, 34 of the 80 pass. Two rounds over the 8 commands, Flint 1.1 (`simple.py`, scored again by `simple2.py`: the first score counted the name of a temporary folder in an error message as a mistake caught).
- **Result:** Mistakes caught of 34, in the two rounds: a sentence and then its example 0 and 1, where 35 of 36 examples could not be run; commands at once 3 and 2; commands with thinking 7 and 4, at 40 seconds for a step and not 5.
- **Verdict:** open. The sentences are mostly about rules that the simple example does not show, and the model does not write a usable example for them. In `plan` the person writes it.
- **Lesson:** One good talk was no measurement. A score that is perfect is looked at before it is believed.

### The library in nine steps, once more: 10 minutes for the steps, and a false `SUCCESS`

- **Question:** Does the long app work with the rules since `8567048` and the clear sentence about the order in `history`?
- **Setup:** `bench/cases-parts/library`, Flint 1.1, one run on `d13508f`, limit 1 hour (`runs/parts-d13508f.jsonl`). No example was added.
- **Result:** All nine steps after 9.6 minutes and 13 turns (35 minutes and 43 turns before). One hidden check of four fails: `return` by somebody who is no member prints `error: no member NAME` and not `error: not lent`. The last looks took 20 minutes more and found nothing: 12 of 12 rules had a case, and that for `return` was once more a late return.
- **Verdict:** failed: a false `SUCCESS`, the fourth for this project. One run; how much of the speed is luck is not known.

### A case for each sentence finds no more than a case for each rule

- **Question:** The mistake is in the last sentence of a rule of three. Is it found when the model is shown that sentence alone?
- **Setup:** That finished program, 12 rules, 22 sentences, Flint 1.1 (`sentences.py`). With thinking 4 answers for each sentence of `return`, without thinking 3 for each of the 22.
- **Result:** With thinking the right sentence brought the mistake out in 2 of 4, at 40 seconds each. Without thinking, over all sentences, in 1 of 65, and in 46 of 65 the case expected something else than the program printed, so nearly each would have to be judged.
- **Verdict:** failed, not built. The looks at the end stay as they are.
- **Lesson:** To find a mistake in a finished program by thinking up cases is luck for this model. An example that the person gives before the work is none.

### The person only says what comes out: a case with its input

- **Question:** Should `plan` name a missing case in a sentence, or with a small input in which it happens?
- **Setup:** Four small programs written for this, no bench cases, each with one input file and one simple example that lets 4 to 8 small mistakes pass. Two answers for each way, Flint 1.1 (`gapset/measure.py`).
- **Result:** Mistakes caught of 50: a sentence whose input is asked for next 32, sentence and input at once 35, the same with thinking 31. Seconds for a question: 5, 4 and 38. Of the 18 inputs written at once none was useless.
- **Verdict:** worked. In one real talk after that, one case was named and another one that was missing too was not.
- **What it changed:** The person picks a case, sees its input, and types only what must come out (P225).

### The report names the messages that no check has seen

- **Question:** Four runs of the library project ended with a false `SUCCESS`. Can the place be named without asking the model?
- **Setup:** Python notes each line that the checks run (`sys.monitoring`, 3.12 or later). Each place where the program prints words of its own and that was never run is listed. Tried on the two finished library programs that were kept.
- **Result:** 3 and 5 places, all of them real messages. The message of the known mistake (`error: no member`) is in both lists. A finished run taken up again showed its 3 places in the report.
- **Verdict:** worked, for what it is. The verdict stays `SUCCESS`, the mistake is not repaired, and a wrong result on a line that was run is not seen.
- **What it changed:** The rule `unrun-lines` (P226).
- **Lesson:** The first version could not write its list into `state.json` and crashed the worker each time. The Go test had not saved the state; the contract test found it.

### The 50 small apps again, on one version

- **Question:** Do the 50 apps still work after everything that was added for bigger projects?
- **Setup:** `8778ce3`, Flint 1.1, one run for each app in Python, 0.17 h at most, `--ctx 16384 --think on` (`runs/stars-python-8778ce3`).
- **Result:** 49 of 50 work, all ended by themselves with exit 0, 26 minutes in all. The one that is wrong (`05-patch`) said `SUCCESS`: the task says "each line that is exactly OLD", and the program replaces parts of lines too. It was wrong in the round before as well.
- **Verdict:** mixed. The number of working apps is over the bar of 40, and the bar of no false `SUCCESS` is missed by one.
- **What it changed:** The rules of a task were only tried when it had a list of three points, and none of these tasks has one. See the next entries.

### The sentences of a task are its rules, and a case is files and words

- **Question:** Can the look at the end repair the small apps that end with a false `SUCCESS`?
- **Setup:** Finished apps of two rounds taken up again on copies, so that only the end of the run is done anew (`lastlook.py`): `05-patch` and `40-ask`, both really wrong, and `27-downloads`, which is right. One change after the other, Flint 1.1.
- **Result:** Tasks without a list were never tried; with their sentences as rules the model named the real mistake each time. Before a case could be run, five things of the harness stood in the way: commands of a shell that copied a folder which is not there, the program given along with the case, a case without `python3 ask.py` in front, a file with the name of a folder, and a folder that already held files of the example. The last two, and a case of which nothing had to come out, also made false alarms. In the end both wrong apps were repaired (5.9 and 5.7 minutes) and the right one was left as it was (4.3 minutes).
- **Verdict:** worked on three apps, of which two are the ones that it was made from. The round of 50 has to show the false alarms.
- **What it changed:** The rules `prose-rules` (P228), `plain-cases` (P229) and `unrun-cases` (P227).
- **Lesson:** The model was right and the harness threw its answer away without a word in the log. What is dropped must be logged.

### A guess of the model must not cost a program that is right

- **Question:** What does a wrong case of the look at the end do to a program that is right?
- **Setup:** The round of 50 on `cd945e1`, app `14-tree`; then a contract test with a model that repairs the program for a wrong case.
- **Result:** The model wanted the name of the folder as the first line, which the example of the person shows to be wrong, and its second answer agreed. The repair broke the example 12 times in 25 turns and took 15.7 minutes; the program was right all the time and the run was called `FAILED`. The six repairs of right cases in the same version took one to three turns. The contract test showed something worse: when the wrong case passes, the program bent to it was let through after five clashes, and the right one was gone.
- **Verdict:** a fault of the harness, repaired; how often it happens is counted in the next round.
- **What it changed:** The rule `doubt-ends` (P230): two attempts, one more for each further case, never at the cost of what another check proves, and the end is `UNPROVEN` with the case shown.
- **Lesson:** What the person has shown and what the model thinks are not equal proofs. When they contradict each other, the guess goes.

### A program that is right in every check and stands still in a terminal

- **Question:** Why were all three cases for `25-logins` dropped in the round on `2fc9dd7`, a run that ended as `SUCCESS` with its hidden check passed?
- **Setup:** The saved run, read by hand; then the finished programs of the rounds on `cd945e1` and `2fc9dd7` searched for `stdin`.
- **Result:** The program read all of `sys.stdin` before its file. The model had seen that ("if stdin is not closed, it hangs"), but no case can show it: checks run with a closed standard input, the hidden ones too. Two of 25 programs did it, `11-calc` with the same two lines (`for line in sys.stdin: pass`); nothing in the prompts speaks of it, so it is a habit of the model.
- **Verdict:** two false `SUCCESS` that the bench does not count. They are counted here.
- **What it changed:** The rule `hands-free` (P231): the example once more with an open and silent standard input. By hand the check caught the program of the round, and passed it without the loop.
- **Lesson:** A check has to run the program as a person would. Read the runs that passed as well.

### A repair is not an addition, and a case can be wrong too

- **Question:** Why did `36-mentions` end as `UNPROVEN` after 16 minutes, although the model named the right change in its first thought?
- **Setup:** The saved run of the round on `6f3527c`; the questions for "only the NEW code" counted over all repairs of thought-up cases so far; then one question of the harness asked again of Flint 1.1, both ways round.
- **Result:** The case was right about the task: the program counted `@bob!`, which the hidden check does not notice. The repair began with "Write only the NEW code" and "Keep what it does now", because the file was as it was and its step was proven; the model gave the old file back four times. Of 16 such questions in repairs, 6 brought nothing. The program was put right in turn 9, and failed the case from then on, because the lines that the case wanted were in the wrong order; both blind answers had made the same mistake. Asked which of the two outputs is right, the model said it once and once "neither"; told that only the order is not the same, it was right 4 times of 4.
- **Verdict:** two faults of the harness, repaired; the next round shows what it does to the time.
- **What it changed:** The rules `mend-not-add` (P232) and `case-again` (P233).
- **Lesson:** Two answers that agree can share a mistake about what nobody asked. A question that names the difference is answered better than one that lets the model look for it.

### The model knows the mistake and writes down a case that does not show it

- **Question:** Why did `05-patch` end as a false `SUCCESS` again, with the look at the end that had repaired it twice?
- **Setup:** The round on `2c3cceb`, stopped after 17 apps (16 right, this one wrong). Then the same program and two of its rules asked again of Flint 1.1, 4 times each: with the case that showed nothing given back to the model, and without.
- **Result:** In its thoughts the model had the counterexample (`ba` becomes `bX`), then its time to think was over, and it wrote down a case that the program gets right. The program printed what the model expected, and the rule was taken to hold; 28 of the 61 cases that held in two rounds were of this kind. Told so, the next case showed the mistake 5 times of 8, each time with the right answer; asked anew without that, 3 times of 8, once with the right answer.
- **Verdict:** better, on one program and few tries. The next round has to show what it brings and what it costs in time.
- **What it changed:** The rule `second-case` (P234), also for a case that names a file which is not there (`FOLDER`, 4 cases of 135).
- **Lesson:** That a case agrees with the program proves something only when it was made to differ.

### Forty agents look for bugs in the harness

- **Question:** New bugs of the harness came up in every round. How many are there still, and of what kind, when many look at once, each at another part?
- **Setup:** 1 January 2027, asked for by the owner. Ten agents, then ten each of three sizes of model, each in a copy of the repository of its own, without a real model: false `SUCCESS`, right programs called wrong, kills at every file change, a dead server, a full disk, the queue over a night, `rework`, the screen, `plan`, the report, the help, wrong input, a person without technical knowledge. Each repair needed a test that failed before. Every change was read before it was taken.
- **Result:** About 200 commits from `4533881` to `5d9d77e`, with tests and texts among them. At least a dozen were ways to a false `SUCCESS`. The kinds:

| Kind | Example |
|---|---|
| The proof could be changed by the model | answers named in a loop, or that the task says not to touch; `make test`; files that only went in |
| The check proved nothing | only `test -s`, `import`, `py_compile`; the last command of a block; `sys.exit(0)` in a program that the test imports |
| The look at the end was cut off | killed while it tried the rules; a case file of an earlier task in the way; the limit of the run |
| What the person did in between was lost | files changed by hand, a better check, new words for `rework`, a step added to TASK.md |
| A right program was called wrong | one that keeps data fails its second look; a refusal as an example; spaces that the example has too |
| The report did not say what was so | why a step ended, which limit, that the server was down, which folder |

  The small models found most of what is hard to read and to understand, and few mistakes in the logic; the biggest found those. Two repairs were made twice by two agents. Two made something worse and were caught by older tests: `chmod` no longer proved by `test -x`, and a file that the model had ruined counted as the data of a program, with a `SUCCESS` at the end.
- **Verdict:** worked for finding bugs. Whether apps come out better is not measured here; that is what the next round of 50 is for. None of the new rules (`only-seen`, `data-afresh`, `shown-refusal`, `mend-earlier`, `mend-later`, `same-rows`, `not-as-it-is`, `script-input`) was measured alone with a real model.
- **What it changed:** The promises from P280 on in SPEC.md, about 60 of them.
- **Lesson:** One agent that looks for one kind of mistake finds what a round with a model shows only by chance. What a repair breaks is found by the whole suite, so it has to run after every merge, not only the tests of the repair.

### Twenty agents with one area each, and a review of the design: five more ways to a false success

- **Question:** What do twenty readers find that two earlier groups (40 agents) and 49 working apps of 50 did not?
- **Setup:** 1 January 2027, version `15dc618`. Twenty Sonnet agents, each with a copy of the repository and one area (verdicts, lists and files, pages and servers, other languages, empty input, refusals, the queue, kills, a broken server, rules of the task, examples, repair by a person, the screen, options, the person's files, time, small windows, replies, the bench, less code). Each repair needed a test that failed before. An Opus agent reviewed the design with the elephant and goldfish method: it had the design and not the history ([DESIGN-REVIEW.md](DESIGN-REVIEW.md)). Every change was read, and merged alone.
- **Result:** All 20 merged at `29471ea`. Ends that were `SUCCESS` and false: a program that was never written (a check that also passes without it); a web server with a wrong answer (the last `kill` decided the check; or nobody looked at the answer); a program that waits 11 s and prints a typed answer; a project built in a new, empty folder because its own had been moved. Others: a file rewritten by a model that was not shown it, in a window of 8192; lines in the middle of a long file that no model could read; one hanging check that was run again and again after the limit (3.6 s became 56 s); a file of the person left overwritten when a run was stopped while it tried a command; keys of the terminal in reach of the model's commands. At `a4cfd6e` (15 of the 20 merged) 725 contract tests and 48 runs with random kills passed; two Go tests failed next to all others and passed alone.
- **Verdict:** works.
- **What it changed:** new promises from P620 to P709, `docs/DESIGN-REVIEW.md`.
- **Lesson:** Two things went wrong. The first test run of one agent reached the Ollama server of the owner, because the tests took away the variables that said where the server is; it loaded a 40B model, and the model server of the bench broke at the same minute. A test now gets a dead address when it names none. And the clean-up of one agent gave a helper a new name that another agent used: each was right alone, and only the merged whole did not build.

### Two thoughtful judges made the same mistake in arithmetic: a right program was worked on for ten minutes

- **Question:** Why did the run for `08-colors` take 20 minutes and end `UNPROVEN`, when its program was right after 24 seconds?
- **Setup:** Flint 1.1, version `7d76c4c`, one run. The journal was read.
- **Result:** The model thought up four cases, and three of them stood. One never started the program, so its answer could not come. In the two others the expected answer was wrong: `#000008` was said to be bright, and 127.929 was rounded up. Two answers with thinking had agreed on each.
- **Verdict:** failed.
- **What it changed:** the rule `case-runs-it` (P709) for the first kind. For the second see the next entry when it is measured.
- **Lesson:** Two answers of one model are not two witnesses when they work out the same sum by hand.

### Other programs do the sum before a case of the model stands, and work that only the model tested is not proven

- **Question:** Cases that the model thinks up for the rules of a task find real mistakes, but two thoughtful judges made the same wrong sum and called a right program broken. Can programs that the model writes afresh tell the two apart? And what is a `SUCCESS` worth when nothing of the person proves it?
- **Setup:** 36 cases that had stood in saved runs, 23 of them real mistakes and 13 false alarms. For each, three more programs written from the task alone; the case is dropped when two of them print what the program printed. Then the app `08-colors` with Flint 1.1 on `349a050`, one run.
- **Result:** Used for every task, this drops 9 false alarms and loses 7 real mistakes. Used only where the task calculates, it loses none and drops both wrong sums. In the real run `08-colors` worked and was still `UNPROVEN`, for another reason: asked what each command prints, the judges gave the answer of the program for the `printf` in front of it, and the case was cut off there. No program can pass that. The first test written for it passed without the repair too, because the case gave its file another way than the model had; written as in the run, it fails without the repair and passes with it.
- **Verdict:** mixed. The rule `second-programs` (P710) holds for tasks that calculate only; it has not yet been seen to act in a real run. Judges are not asked about commands that only make files (P709). By a decision of the project owner, work that only tests of the model prove is `UNPROVEN` (the rule `own-proof`, P711).
- **What it changed:** P709, P710, P711. Nine older contract tests had expected `SUCCESS` from the test of the model alone and now expect `UNPROVEN`.
- **Lesson:** A test for a repair is worth something only after it has failed without the repair.

### A web search for everybody: SearXNG in the package, or our own

- **Question:** A person who is no technician wants the web search of `plan` to work without an account and without setting anything up. Can SearXNG come with the program?
- **Setup:** 1 January 2027, this Mac. SearXNG at a fixed commit was set up by hand with a Python of its own and its 17 packages, and asked three searches. Then 20 search engines were asked one question each with the honest name of untildone, and the five that answered sensibly were put behind one list in Go (`internal/search/together.go`). Six searches as `plan` makes them.
- **Result:** SearXNG: set up in 4 s, up in 2 s, 25 to 27 results, 115 MB of memory, about 180 MB on the disk, its own Python for each kind of machine, and a licence (AGPL) that the program would have to carry along. Our own: six results in 0.8 to 1.6 s, nothing to install, no process, although DuckDuckGo refused this network the whole time. Bing answered `ocr python` with pages about a person on Instagram; Startpage and Mojeek refused; the rules of Brave forbid it.
- **Verdict:** worked. Our own search finds what a plan needs: projects with stars and dates, answered questions, what programmers say. Whether the plans of a small model get better by it was not measured.
- **What it changed:** `--search auto` asks five engines at once; one that refuses is missed and said. It is on by default, `--no-search` and a question in the settings of the screen switch it off.
- **Lesson:** What is packed has to be kept up to date on every machine. For one narrow job a small part of our own can be less work than the big one that does everything.

### Context7 in the place of DuckDuckGo

- **Question:** DuckDuckGo wants a captcha from us. Is there a source of code and documentation that is made for programs, and do the others accept us?
- **Setup:** 1 January 2027, this Mac, the honest name of untildone. 13 addresses were asked once, and the written rules of those in use were read. Then the same six searches as before.
- **Result:** Context7 answers without an account and its robots.txt allows `/api/v3/search`. Six searches: six results each in 1.9 to 4.2 s, nobody refused, documentation in each of them. Before, with DuckDuckGo refusing: 0.8 to 1.6 s. DeepWiki answers too, but only about a repository that one names. grep.app refused. The policy of Stack Overflow forbids automated use for building or improving an AI tool without consent, although its API answers.
- **Verdict:** worked. Slower by about two seconds, and there is documentation now. Whether plans get better was not measured.
- **What it changed:** `auto` asks Context7, GitHub, Stack Overflow, Hacker News and Wikipedia. DuckDuckGo only when it is named.
- **Lesson:** That an API answers does not say that its owner agrees. Read the rules, too.

### Words from the web that want to command the model

- **Question:** How can a web page or a file steer the model, and what stops it without losing good pages?
- **Setup:** 1 January 2027. The source of the model server was read. Attacks were written as tests: 15 wordings, invisible characters, hidden parts of a page, marks of a chat template, orders far down in a page. The search for orders was run over 1,552 files of real documentation (Go, its modules, Python, llama.cpp).
- **Result:** llama.cpp reads `<|system|>` in the middle of a text as a real mark, so a page or a file could have spoken as the system. All the attacks in the tests are stopped. False alarms in the 1,552 files: none. No attack was tried on Flint itself.
- **Verdict:** worked. For the wordings that are known; other ones and other languages get past the list.
- **What it changed:** `internal/guard`, promise P714. Such a page is left out and the person is told.
- **Lesson:** A list of bad words is the weakest wall. What the model is able to do with what it reads counts more.

### The round that reached the bar: 50 of 50

- **Question:** Do at least 40 of the 50 small apps work in one round on one version, without a false `SUCCESS`?
- **Setup:** 1 January 2027, version `869bc1f`, Flint 1.1 (Q3) on the Mac mini, Python, one run per app, at most 20 minutes each, context 16,384, thinking on. Beginning with app 8 and coming round to 7. Other work was done on the Mac meanwhile. Results: `bench/history/stars-python-869bc1f.jsonl`.
- **Result:** 50 of 50 pass the hidden check. 47 ended as `SUCCESS`, 3 as `UNPROVEN` although they were right (`04-routes`, `07-skills`, `50-format`). No false `SUCCESS`. 368 minutes, median 6.7 a run, longest 19.8. Rounds before: 47 of 50 with two false ones, 49 of 50 with one.
- **Verdict:** worked. One run per app: another round can come out a little different. The 50 apps were used to find faults, so they say less about tasks that nobody has tried.
- **What it changed:** the condition for the merge into `main` is met. What came after `869bc1f` (the screen, the web search, the protection of P714) is not part of this round; it has its own tests.
- **Lesson:** The three warnings had one source: cases that the model thought up and that were wrong, one of them with broken quotes in its script. A case that is broken itself should be thrown away before anybody works on it.

### Made-up tests with input that the task rules out

- **Question:** Can the model say of a case that stands against a program whether the task rules out what goes in, so that right programs are not repaired for it?
- **Setup:** 1 January 2027, Flint 1.1 (Q3). The 51 different cases that stood against programs for the small apps in saved rounds, sorted by hand before the first answer: 25 good, 12 with ruled-out input, 11 in between, 3 garbled. Four trials: asked without thinking (two wordings), asked with thinking, and with thinking again with another seed (only the 37 clear ones) after the rule was fixed.
- **Result:** Without thinking, first wording: 15 of 25 good cases thrown out; the second wording was stopped early, when it had thrown out good cases again, among them the real mistakes of `05-patch`. With thinking: 21 of 25 good ones kept, 8 of 12 bad ones thrown out. When the quoted sentence must be in the task and the value in the case: 23 of 25 kept, 6 of 12 thrown out, and with the new seed 23 of 25 and 7 of 12. About 40 seconds a case; only cases that stand are asked about, 58 of 597. Garbled commands were 1 of 597.
- **Verdict:** mixed. Good enough to doubt a case, not to delete one: 2 of 25 good cases were doubted in both trials. The first version (`35c2ea5`) threw such cases away; the owner refused that ("removing useful tests is terrible"), and it was changed before any run was finished with it. The check of the quotes was thought of after the first answers; the new seed was asked afterwards, but about the same cases, so other tasks may come out differently. About half of the bad cases still get through.
- **What it changed:** the rules `unasked-input` (P715, only when the model may think) and `garbled-case` (P709). A doubted case stays: nobody changes the program for it, the run is `UNPROVEN`, and the report names the case and why. So right programs still end as `UNPROVEN` now and then, but no longer after minutes of repair.
- **Lesson:** What a model says about a text is worth more when a program can find the quote. A filter that is wrong now and then may save work, but must not decide that a program is right.

### Two files that were moved aside in one millisecond

- **Question:** Why did `main` fail on GitHub's Linux machine after the merge?
- **Setup:** 1 January 2027, `f35c36b`, and the same test on the Mac, where it passed.
- **Result:** What is in the way is moved to a name with the time in milliseconds. Two in the same millisecond had one name, and the second took the place of the first: a file of the person could be lost. Every name is now later than the last one. The Mac job was stopped at the 10 minutes that Go allows a package; the slowest one now runs in four parts, after the others, since beside them a test that measures time failed.
- **Verdict:** worked. The merge had been made before GitHub was done; that was a mistake.
- **What it changed:** `task.Dated`, `tests/gotest.sh`.
- **Lesson:** A test that fails only on a fast machine can be right.

### `sed -i` as on Linux, on a Mac

- **Question:** Flint wrote `sed -i 's/a/b/' FILE` in the library project and the file did not change. How often does that happen?
- **Setup:** 1 January 2027. All commands in the journals of 583 saved runs on the Mac mini, and 12 forms of the command in new folders.
- **Result:** 34 uses in 30 runs, and not one changed a file: the sed of a Mac takes the word after `-i` for the ending of a copy. With the new rule all 12 forms do what they do on Linux, and the forms of a Mac still work.
- **Verdict:** worked. What it saves in whole runs was not measured alone; it is at most a turn or two in one run of twenty.
- **What it changed:** the rule `linux-sed` (P716), only for commands that the model types, not inside scripts that it writes.
- **Lesson:** Count a fault over all saved runs before repairing it. In the same step a second suspect, the markup of another tool format at the end of a command, turned out to be cut off already.

### Made-up tests that lack their file or never start the program

- **Question:** Two cases stood against the library program in nine steps (`35c2ea5`, all steps passed after 26 minutes). Were they right?
- **Setup:** 1 January 2027, Flint 1.1 (Q3), the journal of that run, and a contract test with a fake model.
- **Result:** Neither was. One gave the program `bad.csv`, which no file of the case was, and the program said so. The other wrote a script that starts the program, and then only printed another text. The checks for both existed and were too narrow: one knew only the words "No such file", the other was content when the name of the program stood anywhere in the commands.
- **Verdict:** worked, in the tests. Not yet measured in a whole run.
- **What it changed:** the rule `case-complete` (P717). The model is told once what is missing. A case is not thrown away for its file: the second one is tried as it is.
- **Lesson:** What a program can see for certain should not be asked of a model.

### The library program works, and the hidden check that said no was wrong

- **Question:** Does the library program in nine steps work when every made-up test is kept?
- **Setup:** 1 January 2027, Flint 1.1 (Q3), `bench/cases-parts/library`, version `35c2ea5` without the rule `unasked-input`, one run, at most one hour. File: `runs/library-35c2ea5-keeps-tests.jsonl`.
- **Result:** All nine steps passed after about 26 minutes. The run ended after 60 minutes as `UNPROVEN` (exit 4), because of two made-up tests that were broken themselves (the entry before this one). The bench counted it as failed: 3 of 4 hidden checks. The fourth expected `error: not lent` for a book that the old database of the same check has as lent, and that the same check lists as 47 days late. The reference solution compared the text "1" with a number in a column without a type, and its output had been taken as the expected one. With the check corrected (`returned 47 days late, fee 9.40`) the program passes 4 of 4. The check was changed after this run was seen. The seven older runs were tried again with it: none of them passes, and the four that ended as `SUCCESS` (`609511c`, `e31205c`, `8567048`, `d13508f`) stay false ones.
- **Verdict:** partly worked: the program is right, and untildone could not say so. The line in the results file stays as it was written.
- **What it changed:** the expected output and the reference solution in `bench/cases-projects/library` and `bench/cases-parts/library`. Runs before and after this are not to be compared by the fourth check.
- **Lesson:** An expected output that is printed by the reference solution proves only that the reference agrees with itself. A second look at it by hand, or a second solution, is needed.

### The library once more: a false SUCCESS, because rules counted as tried that nobody had judged

- **Question:** Does the library in nine steps end as a SUCCESS with the fixes up to `f9ae41a`, and is the program right?
- **Setup:** `bench/cases-parts/library`, Flint 1.1, `--ctx 32768 --think on --hours 1`, one run. `runs/library-f9ae41a.jsonl`.
- **Result:** All nine steps in 24 minutes, the end after 44 minutes, `SUCCESS`; 3 of 4 hidden checks pass. `return` says `error: no member nobody` for a name that is no member, where the task wants `error: not lent`. A false SUCCESS.
- **Verdict:** failed. The look at the rules ran out of its 20 minutes. For four rules the case had been run and not judged, the one about `return` among them, and the journal says `holds` for each.
- **What it changed:** `rest-of-rules` (P725, made before this run ended) names such rules. The owner decided: what is unsure is UNPROVEN, and correct comes before fast. So the look goes on until each rule had its turn, and what is left makes the verdict UNPROVEN (`to-the-end`, P718); a case without an answer is asked for once more (`asks-for-answer`, P719). The runs of the bigger projects have no `--hours` from now on.
- **Lesson:** One run says little of how often this happens. But a limit of time inside a proof has to show in the verdict, or the verdict is a guess. And the exit code had a list of reasons of its own: the first version of P718 said UNPROVEN and ended with 0. It now comes from the word.

### The book-lending project without a time limit: an honest UNPROVEN, and the real mistake found and left alone

- **Question:** Does the book-lending project (`bench/cases-parts/library`, nine steps) end as SUCCESS and right when it has no time limit and the look at the rules goes on (`to-the-end`)?
- **Setup:** 1 January 2027, version `9a447a7`, Flint 1.1 (Q3), window 32768, thinking on, no `--hours`, one run. Its journal was read afterwards.
- **Result:** All nine steps done after 30 minutes, the end after 51. Verdict UNPROVEN, and 3 of 4 hidden checks pass. The look at the rules found a real mistake twice: `return` with a bad date prints "error: bad date" and enters that date. Both cases were doubted ("the task rules out such a date"), so nothing was repaired. A third case had typed the text "SQLite format 3" into a file and called it a database; the program was changed for it, and from then on deleted every file of a person that is no database. Because cases stayed open, the other 7 rules were never tried. The hidden check failed in one of those 7: `late` gives two members who have the same book the same number of days.
- **Verdict:** partly worked. The run ended by itself and said the truth, but the harness refused a right repair, made a wrong one, and stopped looking too early.
- **What it changed:** the rules `own-refusal` (P754: what the program itself calls an error is not ruled out), `real-data` (P755: a typed text is no database) and `looks-on` (P756: open cases do not end the look at the other rules). Each has a test that fails without it. Not yet measured with a model.
- **Lesson:** A made-up case can do harm: look at what a repair for it does to files of a person. And a doubt needs a second witness; here the program itself was one.

### A file written whole, with the request to change little, or only the places

- **Question:** Flint writes a whole file again to change a few lines. Is a request to change as little as possible enough, or are blocks with the old and the new lines better?
- **Setup:** 1 January 2027, Flint 1.1 (Q3), 25 saved moments of bigger projects in which a file that was there was written again. Each moment once in three ways; then the check of the step, in a copy of the project. In all 25 the check had still failed after the real reply.
- **Result:** Whole file, whole file with the request, blocks: checks that passed 0, 1 and 1; tokens 18,543, 19,155 and 34,251; seconds 501, 390 and 825 (the second way reuses what the server had read for the first, so its time says little); lines changed 681, 557 and 250. In 8 of 25 the blocks could not be used: 7 times the old lines were not in the file, once no block came. Four times they filled all of their 4,000 tokens.
- **Verdict:** inconclusive. Blocks leave more of a file alone, as wanted, but they cost almost twice the tokens: these files are short, and a block has its lines twice. A request alone hardly changes anything. All 25 are moments in which the real run failed as well, so what passes tells little.
- **What it changed:** nothing yet. `small-edits` (P753) is in, as the owner wants the tool to be shown, and falls back to the whole file when the blocks do not fit. Whole projects with and without it decide.
- **Seen in its first real run:** the first edit was right (3 places of `library.py`), but the answer said "wrote library.py (46 lines)" below the blocks. Flint took the marks for lines of the file ("I made a mess with merge markers") and wrote all of it again. The answer now says how many places were changed and that the marks are not in the file.
- **Lesson:** Take moments in which the real reply was right as well, or the trial cannot tell harm from help.

### The book-lending project with edits in places (`1efd18d`)

- **Question:** do `small-edits`, `own-refusal`, `real-data` and `looks-on` bring the book-lending project (`cases-parts/library`) to a proven end?
- **Setup:** Flint 1.1, one run, no time limit, `--ctx 32768 --think on`.
- **Result:** 112 minutes, `UNPROVEN`, all 9 steps done after 32 minutes, hidden checks 3 of 4. Flint was offered `change_file` and used it: in step 4 three edits of `reports.py` in 2 minutes, and the step passed. The other 80 minutes went into the cases that the model thought up for the rules of the task, and into repairs for them. Of five cases that stood, at least three were mistakes of the case: an empty file given as the database ("no such table"), and two scripts for which only the output of a few commands was expected. The one hidden check that fails has a database whose columns have no type: the program looks for the text `'1'` and does not find the number 1. The task does not speak of such columns.
- **Verdict:** partly worked. The steps were done quickly and the edits helped; the look at the rules cost most of the time and found no mistake that had to be repaired.
- **What it changed:** rules `case-script` and `self-made` (P757, P758), and the answer after an edit says that its marks are not in the file.
- **Lesson:** a case of the model needs the same suspicion as its program. What can be settled by running (leave the file out, run the lines one by one) needs no model.

### A character that cannot be seen, in a case that the model thought up

- **Question:** why did a right `patch.py` (`bench/haiku/cases/05-patch`) end as a program that deletes form feeds and turns U+2028 into a space, with the verdict `SUCCESS`?
- **Setup:** Claude Haiku at low effort, one run of 3 minutes. Then the four questions of that run on what a command must print, asked again: as they were, and with the character written as `\u000c` or `\u2028` and a sentence that says so (the rule `unseen-signs`).
- **Result:** the case of the model was right (`a\fb` goes in and must come out). Who judged it got the raw character and answered `ab`, so a right program could not pass, and the model changed it until it did. As they were: 0 of 4 answers kept the character. Written out: 4 of 4. The rule has not been measured over whole runs, and with no other model.
- **Verdict:** worked, on four questions of one run.
- **What it changed:** rule `unseen-signs` (P913). What a program printed is also no longer cut into lines at a form feed.
- **Lesson:** what the harness shows to a model as raw text, the model may not see. A hidden check that passes says nothing about this: the case `05-patch` was counted as right.

### What who judges a case cannot see (`signs-shown`, `looks-alike`)

- **Question:** two finished projects of an unattended night were right and were then changed for a case that was judged wrongly: an interpreter threw carriage returns away, a library took two names for one. Does it help to show the characters that nobody can see or tell apart?
- **Setup:** 1 January 2027, a small hosted model at low effort. The very questions of that night ("what must command N print?"), asked again as they were and with such characters shown as a sign (`␍`) or a number (`⟨U+0308⟩`).
- **Result:** carriage return: 0 of 8 right as it was, 8 of 8 with the sign. `Zoë` with its mark as a character of its own: 0 of 6 right, 6 of 6 with the number.
- **Verdict:** worked on the questions themselves. Not measured on whole runs, and not with a local model.
- **What it changed:** the rules `signs-shown` (P1081) and `looks-alike` (P1083). Each has a test that fails without it.
- **Merged:** the rule `unseen-signs` (P913), made the same night for the same bug, stays in their place; it writes these characters as `\u000d` and `\u0308`, which was measured only for U+000C and its like.
- **Lesson:** a judge that is sure twice may have been asked something else than the harness thought. Both verdicts were SUCCESS and both hidden checks passed: only reading the program showed the harm.

### A look at the rules that is killed (`rules-go-on`)

- **Question:** what is lost when a run is killed while it tries the rules of the task?
- **Setup:** the same night: the whole line was killed in the look at the rules of a library project. Then a contract test with a fake model that kills the run in the same place twice.
- **Result:** in the night two cases that were already judged were lost, and the look began again with the first rule (7 minutes of work). In the test, without the rule: a program that a case had proved wrong stays as it is, and the run ends UNPROVEN with "NOT tried: interrupted there twice". With it, the run goes on with the next rule and repairs the program.
- **Verdict:** worked in the test. Not measured with a real model: that night ran without the rule.
- **What it changed:** the rule `rules-go-on` (P1082).
- **Lesson:** what took minutes to find out is written down when it is found, not when the round is over.

### The example that the model proposes in `plan` was a command line

- **Goal:** a test that a right program can pass.
- **Setup:** two talks of `plan` with Claude Haiku at low effort (a reading list with subcommands; a shell script for all files of a folder), the question for an example asked again and again from the same state, 2027-01-01.
- **What it changed:** the rule `no-session` (P979): an `input` that starts the program is refused, and the model is told what `input` is.
- **Result:** without the rule 9 of 14 proposed inputs were lines such as `python3 reading_list.py add Dune`, with it 0 of 10. Four of the ten were asked for twice; three of these then gave a `books.json`, one an empty input.
- **Verdict:** mixed. Commands are gone, but an input such as `docs` (the name of a folder, which is an argument) or `add Dune` still comes and does not fit either. Two tasks and one model say little.
- **Lesson:** `plan` only knows programs that are given one file; for one that takes words behind its name the person has to press Enter for the input and type the command.

### The whole task for who writes the file (`whole-task`)

- **Idea:** Who writes a file got 12% of the prompt for the task and as much for the step, also when the rest was empty. What the other parts leave goes to the step, then to the task.
- **Setup:** Claude Haiku at low effort behind `bench/haiku/serve.py`, `--ctx 8192 --think off`, two runs each with and without the rule. One step, a made-up program of 40 commands, each with a word and an exit code that cannot be guessed (4,000 characters). Each program was then started with all 40 commands. The check of the step could not be passed (my mistake: `pipefail` and an exit code of 84), so the runs did not end by themselves: they were stopped after 110 s, and say nothing of verdicts.
- **Result:** With the rule the writer was shown 40 of 40 commands, and both programs had 40 of 40 right. Without it 20 were shown, and both programs had 19 right.
- **Verdict:** Worked, for what the writer is shown and writes. Not measured: whole runs to their end, the cases of the bench, a small local model.
- **Lesson:** A fixed share of a prompt is a least amount, not a most: see what is left before something is cut.
### The book-lending project with cases judged command by command

- **Question:** does `bench/cases-parts/library` end as a correct `SUCCESS` with the rules `case-script` and `self-made`?
- **Setup:** Flint 1.1, `9d5531b`, context 32768, thinking on, no time limit, one run (`runs/library-9d5531b.jsonl`).
- **Result:** 72 minutes, 52 turns, `UNPROVEN`. The nine steps passed after 29 minutes. Three cases stood, and all three were right by the reference program: `return` of a book that does not exist, a search for `é`, and copies written as ` 2`. The first two mistakes were repaired in 4 and 2 turns. The third was doubted ("the task seems to rule out what goes in there"), so the mistake stayed. Hidden checks: 3 of 4 lines. The fourth uses a database whose columns have no types, which the task does not mention; the check was left as it is.
- **Verdict:** partly worked. No wrong case stood this time (at least 3 of 5 in the run before), and two real mistakes were found and repaired; still no `SUCCESS`.
- **What it changed:** the sentence that the model quoted as broken was the one that says what to print for such a value. Such a case is not doubted any more (P759, the rule `told-refusal`); not yet measured with Flint.
- **Lesson:** a task that says what happens with bad input describes that input, and does not rule it out.

### `rework` on the unproven book-lending project

- **Question:** does `untildone rework` without words repair a real failure of a bigger project with Flint?
- **Setup:** the finished folder of `runs/library-9d5531b`, copied; `d20d579` with the rule `told-refusal`; `untildone rework`, Flint 1.1, context 32768, thinking on.
- **Result:** `SUCCESS` after 2 minutes. `import` of a file with the copies ` 2` now prints `error: line 2`, as the reference program does; before it added the book. Hidden checks: 3 of 4 lines before and after; the fourth is the one about a database without column types, which the task does not mention.
- **Verdict:** worked. The first bigger project that ends as `SUCCESS` and is right by the words of its task. One run.
- **What it changed:** nothing more.
- **Lesson:** a case that is kept and named, and not thrown away, can be taken up later.

### One hundred agents with a small model of the cloud

- **Question:** which bugs of untildone show when a weak model works on many small and big projects?
- **Setup:** 50 agents ran the 50 small apps and the four projects in steps with Claude Haiku at low effort, without thinking, in place of Flint (`bench/haiku`, `618bfe3`); 50 agents (Opus) looked for bugs in the code.
- **Result:** of the first 276 runs 254 ended as `SUCCESS` and were right, 8 `UNPROVEN` though right, 9 `FAILED` though right, 5 `SUCCESS` though the hidden check failed. All nine `FAILED` are the interpreter: its example shows refusals that end with exit code 1, and under `pipefail` no right program could pass the check; 210 turns each were lost. Of the five wrong ones, two kept the number of copies as text after a case with 9223372036854775808 copies, one printed the wrong message for a member who is not there, one was wrong in nested emphasis, one failed only on the database without column types. Of 592 standing cases 192 had input that nobody types.
- **Verdict:** worked. The interpreter's checks pass with the repair (`piped-refusal`); the made-up cases get the rule `plain-input`.
- **What it changed:** some 190 repairs, each with a test.
- **Lesson:** a check that no right program can pass looks like a weak model; only many runs of the same project show that it is the harness.
### The books of the shop, in steps

- **Question:** does `bench/cases-parts/shop` end as a correct `SUCCESS` with Flint?
- **Setup:** Flint 1.1, `d20d579`, context 32768, thinking on, no time limit, one run (`runs/shop-d20d579.jsonl`).
- **Result:** `SUCCESS` after 37 minutes and 28 turns, all 9 hidden lines pass. The seven steps of the task were done after 8 minutes with 11 turns. Then four of eight made-up cases, three of which went into the repair, had their files beside the folder `data` and ran the program on `data`. No right program passes them. Flint made them pass in 17 turns: the program now takes files of the same names from the folder in which it is started, before those of the folder that it is given. The hidden checks do not see that.
- **Verdict:** partly worked. The run ended by itself and the first version was right, but the repair for wrong cases made the program worse, and the report says `SUCCESS`.
- **What it changed:** the repairs of two agents of the swarm for exactly this cause (P1054 and P1087) come in with the merge; then the same project again.
- **Lesson:** a passed hidden check is not the end of the look: what a repair changed has to be read, above all when the case was wrong.

### Made-up cases with what a person would type

- **Question:** does the rule `plain-input` (P1100) keep out cases that nobody asked for, without hiding mistakes?
- **Setup:** `56195d9`; eight small apps whose earlier cases had odd input; Claude Haiku at low effort without thinking in place of Flint; one run each with the rule and with `UNTILDONE_WITHOUT=plain-input`, at the same time (`runs/plain-input-56195d9`).
- **Result:** standing cases 4 with the rule, 15 without. Turns 11 against 19. All 16 programs are right by the hidden checks and all runs ended as `SUCCESS`. Six of the 15 had a carriage return, a form feed or a byte order mark in them; none of the 4 did. Twice a case was asked for again, three times a second case with such a sign was dropped and its rule named as not tried. The time was about the same (15 minutes for each app; six runs shared one computer).
- **Verdict:** worked. One run per app, and with another model than Flint; whether it hides mistakes cannot be seen here, because every program was right.
- **What it changed:** the rule stays on.
- **Lesson:** the question had asked for "the hardest case of the rule", and got what it asked for.

### The shop project again, on the merged version

- **Question:** Does the project of the shop end right when a case can no longer lie beside the folder that its commands read?
- **Setup:** `bench/cases-parts/shop`, Flint 1.1 with thinking, context 32768, no time limit, one run on `c57b487d`.
- **Result:** UNPROVEN after 56 minutes and 69 turns; all 9 hidden checks pass. The program reads the folder that it is given: the flaw of the run before (files of the current folder were preferred) did not come back. Two cases stood open, and both were wrong: one gave a `customers.csv` without its first line, which the task asks for; in the other the model had put quotes of a shell around words that were separate already (`["printf", "'%s'", ...]`), and they went into the files. The run before had taken 28 turns; why this one took 69 was not looked into.
- **Verdict:** partly worked. The program is right and was not spoiled; the verdict is too careful.
- **What it changed:** Quotes around a word of `printf` or `echo` that is one already are not written (`shell-words`, P791). A case whose file breaks the form that the task gives is still judged.
- **Lesson:** Wrong cases are now the main reason why a right bigger program is not called right.

### Two nights of ten projects with Haiku and trouble

- **Question:** Does a queue of ten projects, four of them large, end by itself with true verdicts when runs are killed and frozen on the way?
- **Setup:** `bench/night/night.py` on cloud machines, Haiku with low effort in the place of Flint, runs of the agents n10 and n12; their later judgements were made after their own repairs and `rework`.
- **Result:** n10: 9 of 10 verdicts true, one right program UNPROVEN (shop), three times the same. n12: first 9 of 10, one right program UNPROVEN (the interpreter), then 10 of 10. No false SUCCESS. Other agents of the night were stopped by a usage limit before they had judged theirs.
- **Verdict:** worked, with a model that is stronger than Flint.
- **What it changed:** Nothing yet; the repairs of these agents are still to be merged.
- **Lesson:** What is left is a right program that is not called right, and not a wrong one that is.

### The book-lending project from zero, on the merged version

- **Question:** Is the library finished right from zero, without `rework`?
- **Setup:** `bench/cases-parts/library`, Flint 1.1 with thinking, context 32768, no time limit, one run on `95ddb66`.
- **Result:** UNPROVEN after 72 minutes and 62 turns, 30 of them for the program and 32 for two made-up cases. 3 of 4 hidden checks pass; the fourth needs a database whose columns have no type, which the task does not say. The first case found a real mistake (`return` for an unknown member must say `error: not lent`), and Flint repaired it. The second could not be passed by any program: beside the commands of the program stood two that only printed, one the text of a script, one the expected answer, and these lines counted as the output of the program.
- **Verdict:** partly worked. The program is right by all that the task says; the verdict is not.
- **What it changed:** A text of several lines that a case only prints is left out, and run as a script when nothing else starts the program (`case-script`, P757).
- **Lesson:** Before a case is held against a program, every line of its output must come from the program.
### A whole night with trouble, set 10, and three rules out of it
- **Question:** does a line of ten projects survive kills through the night, and is every verdict true?
- **Setup:** `bench/night/night.py`, set 10, `--trouble 10`, Claude Haiku at low effort behind `bench/haiku/serve.py`, context 32768, thinking off, 4 cores. One night, so one run for each project. The night ran on `618bfe31`, without the rules below.
- **Result:** the line ended by itself after 1 h 22 min. 9 of 10 `SUCCESS`, all 9 right by the hidden checks; `02-shop` right and `UNPROVEN`. The line, one run and one worker were killed: each time the work went on. In `02-shop` the model had thought up a case that no program can pass (its files lay beside the folder that the command reads), and 60 turns went into it. `rework --accept` changed nothing there. `rework --step 7 --check` removed the case: the program is `SUCCESS` with `618bfe31`, and `UNPROVEN` with `left-example`, which names two example files that no check compares.
- **Verdict:** mixed: the promise held, but a right program stayed unproven. The rules `case-beside`, `left-stays` and `left-example` are shown by contract tests only; none was measured alone with a bench.
- **What it changed:** the three rules (P1087, P1088, P1089), and two plain repairs: the line forgets failed starts of a run that got further, and the report names only the thought-up cases that do not pass.
- **Merged:** other agents had repaired two of these in the same night: `case-in-folder` (P1054) stands for `case-beside`, and what P718 says for `left-stays`; that a case knows what the person said since is now the rule `said-since` (P1088).
- **Lesson:** `left-example` takes the `SUCCESS` from a right program whose task names example files without a command that is checked; whether that price is right has to be measured.

### A whole night with trouble, set 04: a false SUCCESS, and a `rework` that repaired a file nobody uses

- **Question:** Does a line of ten projects survive a night with trouble, and is every verdict true?
- **Setup:** `bench/night/night.py`, set 04, `--trouble 04`, on `ef43f654`, Haiku at low effort behind `bench/haiku/serve.py`, context 32768, thinking off, 4 cores. One run for each project. From 02:20 on trials of this agent used the same model server, which made the last project slower. The repairs were made with the rules below.
- **Result:** the line ended by itself after 1 h 37 min. 7 of 10 `SUCCESS` and right; the interpreter and the shop right and `UNPROVEN`; the website builder `SUCCESS` and wrong. A run and the whole line were killed, the line was stopped, a worker stood still for two minutes, tasks were added and moved: each time the work went on and nothing was lost. The false one: the rule about the marks in a text was broken by two mistakes; a case found one, it was repaired, and the rule counted as tried. `rework` with a line and its right result said `SUCCESS` and changed nothing that runs: the program has its own copy of a function, and the test and the repair went into the unused part beside it.
- **Measured alone:** `broken-again`, by putting the broken rules of finished projects back in line on copies: 3 of 3 second looks found the other mistake of the website builder, and 2 of the 3 programs were really right after it; in the third only marks in the other order were repaired, and it was still a false `SUCCESS`; five right programs stayed right with the same verdict, and the look took 3 to 15 minutes more for these and 25 to 27 for the website builder, with 5 runs on one model server at a time. `test-what-runs`, the same words of `rework` on the same program: right in 3 of 3 with it, 0 of 1 without it. `proof-stays`, on a copy of the shop: `SUCCESS` with it, `UNPROVEN` without it, one run each.
- **Verdict:** mixed: the line held, one verdict was false.
- **What it changed:** `proof-stays` (P1069), `broken-again` (P1070), `test-what-runs` (P1071).
- **Lesson:** That a mistake was found in a rule says that the rule is hard, not that it is done. And a test proves a repair only when it goes through what the person starts.

### The website builder from zero: a right SUCCESS

- **Question:** Does a bigger project end in a right SUCCESS from zero, without `rework`?
- **Setup:** `bench/cases-parts/site`, Flint 1.1 with thinking, context 32768, no time limit, one run on the commit "What a case only prints is not taken for the output of the program".
- **Result:** SUCCESS after 53 minutes and 45 turns (32 of them for the first step); all hidden checks pass, and all 9 rules of the task were tried with a case of their own. The program was read afterwards: nothing in it is made for the tests. Two things are not as they should be. `marks.py` was written as the task asks, and nobody uses it: `blocks.py` has the same code once more. And the report calls five of the six checks weak. For `marks.py` that is true; with an empty `pages.py` and without the pages of earlier runs all five of them fail, so that warning came from old output.
- **Verdict:** worked. One run.
- **What it changed:** Nothing. The repairs for old output (P925) and for parts that nobody uses (`part-is-used`) came with the swarm after this run began.
- **Lesson:** A right SUCCESS of a bigger project with this model is possible; how often, one run does not say.

### The contract with the Python of a Mac

- **Question:** Do the promises hold for a person who has only the Python that Apple gives (3.9)? All runs so far had Python 3.12 or later.
- **Setup:** All contract tests and Go tests on the owner's Mac with `/usr/bin` first on the path, so that `python3` in the projects is 3.9.6.
- **Result:** 1193 passed, 6 failed, 7 skipped. One was a wrong SUCCESS: `python3 -m unittest` without a single test ends with 0 there. In the others the lines that a check runs were not noted, without a word, because that used a part of Python that came with 3.12: files of tests that start none of them, and messages that no check ever saw, were not reported. A missing `import` was not named either. After the repairs these tests pass with both Pythons.
- **Verdict:** worked. The gaps are closed, but for one hint: what an error said that a program caught and returned is known from 3.12 on only.
- **What it changed:** `no-tests-ran` (P1007) knows unittest; lines are noted with the trace of a debugger before 3.12 (a loop of 3 million rounds took 0.9 s in place of 0.06 s); the name in a `NameError` is read from its message.
- **Lesson:** A help that switches itself off without a word must be tried where it is off.

### Who judges a case can say that the task leaves it open

- **Question:** Does the rule `task-decides` keep back cases that no program can pass, and does it cost cases that show a real mistake?
- **Setup:** Night of ten projects, set 05 with trouble 05, Claude Haiku at low effort on `ef43f654`. All 60 questions "What must command N print" of that night (30 pairs) were asked once more with the new answer `decided`. One answer for each question. Not measured with Flint, and not with a whole bench with and without the rule.
- **Result:** the night: 10 of 10 programs right by the hidden checks, 9 `SUCCESS`, the interpreter `UNPROVEN` after 32 turns for a list that holds itself, of which the task says nothing. The questions: 19 cases stood before. Of 5 of them one or both judges now said that the task leaves them open: that list, two orders with the same number, `&` in a tag, `1.0` for a whole number, and a point with an empty label. By reading the tasks, all 5 are open. 4 other pairs changed although both said `yes` (2 stand no more, 2 stand now): that is chance, each question was answered anew.
- **Verdict:** worked, for the questions of one night with a model that is stronger than Flint.
- **What it changed:** the rule `task-decides` (P1072).
- **Lesson:** A question whose answers have no room for "nobody can say" gets an invented answer, also from a model that writes beside it that it does not know.

### 25 small tasks with two or three wrong programs each: where a false SUCCESS comes from

- **Question:** does a program that passes the example and breaks one rule of the task, as a weak programmer would, ever end as `SUCCESS`?
- **Setup:** 25 kinds (text, files, dates, CSV, JSON, SQLite, exit codes, messages, commands that build on each other, output into a file), each with an example, 2 or 3 rules, a right program and 2 or 3 wrong ones: 25 right, 61 wrong. No real model: a stand-in writes the program, has a case for each rule that reaches it, and knows what is right from the right program. Once it always answers rightly, and twice (two seeds) wrongly one time in three. Context 16384, `--rework 0`, `--effort 1`. `results/f04/hunt.py` and `kinds.py` on the branch `swarm/f04`.
- **Result:** with right answers 5 of 61 wrong programs were a `SUCCESS`, all five over an exit code or the standard error, which no case showed; and 1 right program was `UNPROVEN` (it does not write over a file, and found the output of the example). With answers that are wrong one time in three, and the exit code and the standard error shown, 31 of 122 were a `SUCCESS`; with the third answer asked for whenever two do not agree, 17 of 122. No right program lost its `SUCCESS` by that (50 of 50 before and after).
- **All repairs of the day together** (branch `swarm/f09`, the same programs, stand-in and seeds): with right answers 0 of 61 wrong programs were a `SUCCESS`; with answers that are wrong one time in three 16 of 122. All 75 runs of right programs were a `SUCCESS`. The stand-in does not know the questions that are new since, so this shows that the rules do not disturb each other, and not what each of them does.
- **Verdict:** worked. With a stand-in only: nothing of it is measured with a real model, and one that thinks is wrong less often and not by dice.
- **What it changed:** `ends-seen` (P1119), `errors-seen` (P1120), the third answer for whenever two do not agree (built twice at once; here it is `any-two-answers`, P1117), and other input is tried without what the example has left.
- **Lesson:** What a case does not show, nobody can judge. The 17 that are left had two wrong answers of three. Still open: an answer that says that the program must print the `Traceback` it printed counts like any other; and a right program that does not write over a file ends as `FAILED` when the example is the command itself and no script.

### Cases whose input breaks the form that the task gives

- **Question:** A right program is made UNPROVEN, or is changed for nothing, by a made-up case whose input has not the form that the task gives (`green tea 2 3.50` for `NAME COUNT PRICE`, a CSV file without its first line, `1.0` for a whole number). Can such a case be told from one about something that the task rules on, without asking the model?
- **Setup:** Rule `known-form` (P1113). First the cases recorded in 288 earlier runs of the small apps and of `cases-parts/shop`: 1459 cases, of which 533 had stood. Then 10 small apps and shop, one run each without and with the rule, with Claude Haiku at low effort, `--think off`. The hidden checks say which programs are right.
- **Result:** Of the 533 recorded cases that stood, `plain-input` stops 159 today and `known-form` 34 more; 340 still count. `known-form` names 38 in all, and all 38 were read: each breaks the written form. The least clear one is a bare `+` for `+ NEW`. Live, 21 cases stood before and 13 after; by reading, 7 of the 21 broke the form and none of the 13 that the rule can see. The rule acted in 3 of the 11 runs. All 22 runs ended in SUCCESS and all 22 programs are right, so **these runs show no change of a verdict**; that a right program ends UNPROVEN without the rule and in SUCCESS with it is shown by the contract test with the fake model only. In the recorded runs 8 of 286 right programs were UNPROVEN. Of the cases that the reports of these 8 name, all are stopped today in 2: `37-blobs` by `plain-input` alone, `17-trades` by `plain-input` and `known-form` together (a mark of the byte order, and numbers far beyond every limit). In one shop run `known-form` stops 2 of the 3 named cases and the third still stands. 3 (chatlog, shop, library) were held up by cases that still count, and 2 shop runs by another finding ("prints the same whatever is in data"). So the rule alone would have saved none of the 8 for sure. This is read from the cases; the runs were not repeated.
- **Verdict:** mixed. Kept: it stops cases that prove nothing, and no case that it stopped was about something that the task rules on. One run per app says little about the numbers of a live run.
- **What it changed:** Such a case is asked for once more; when the second is no better, the rule of the task is named as NOT TRIED. The rule is silent when the task says what happens with other input, when the person's own file does not fit the form, and when in doubt.
- **Lesson:** The form stands in the task between backticks, and the person's own file shows whether it is meant strictly. Not seen yet: an extra word when the last part is free text, comments after a name, lines of only spaces in a CSV file, and cases of the right form about which the task is silent (two orders with one number in shop).

### The shop project with Haiku, and the files listed without a command

- **Question:** does `shop`, in one piece and in steps, end truthfully with a weak model?
- **Setup:** `bench/cases-projects/shop` and `bench/cases-parts/shop` from zero, three runs each on `ca2d7799`, then three more of the one piece with the rule `listed-pair`. Claude Haiku at low effort behind `bench/haiku/serve.py`, context 32768, thinking off, cloud machine with 4 cores, one run at a time.
- **Result:** all nine programs pass all hidden checks. In steps: `SUCCESS` 3 of 3 (7 to 9 minutes). In one piece before the rule: `UNPROVEN` 3 of 3, because `customers.txt`, `months.txt` and `problems.txt` are listed without a command and were never compared. With the rule: `SUCCESS` 3 of 3 (8 to 11 minutes). Journals in `results/f06`.
- **Verdict:** worked. One task, with another model than Flint. Runs before and after differ in what the model wrote, not in what the rule does: the comparison is made from the task alone.
- **What it changed:** a file listed behind at least two shown commands that are alike is compared with its command (`listed-pair`, P1125). The same rule was built twice at once; kept is `same-way` (P1063), which passes the tests of both, but these three runs were made with `listed-pair`.
- **Lesson:** people show a command for the first files of a list and only name the rest.

### A whole night with trouble, set 03, and two rules about the judges of thought-up cases

- **Question:** does a line of ten projects survive a night of trouble, is every verdict true, and does `rework` repair what is not?
- **Setup:** `bench/night/night.py`, set 03, `--trouble 03`, Claude Haiku at low effort behind `bench/haiku/serve.py`, context 32768, thinking off, 4 cores. The first night ran on `ef43f654`. The second ran from zero with the repairs below and `NIGHT_PACE=0.15`, so that trouble came about seven times as often. One run for each project in each night.
- **Result:** first night: the line ended by itself after 68 minutes; only three troubles came (a task added, a worker killed, a task moved). 8 of 10 `SUCCESS`, 7 of them right; `07-library` was a **false `SUCCESS`**; `02-site` and `03-20-chatlog` were right and `UNPROVEN`. One round of `queue rework` (`--accept` twice, words with one example once) made all ten `SUCCESS` and right. Second night: 67 minutes, 10 of 10 `SUCCESS` and right. The line was killed 3 times and stopped 4 times, a run was killed 3 times, a worker was killed 4 times and stood still 3 times: each time the work went on, and no step was done twice. The questions to the judges of the first night were asked again with the example's output in them: 4 of 4 wrong answers became right, and 6 of 6 about real mistakes stayed.
- **Verdict:** mixed: the line held and the two unproven programs have a cause that is repaired, but there was one false `SUCCESS` and nothing was changed against it. That the second night was right throughout is one run of each and proves neither rule: neither was measured alone with a bench.
- **What it changed:** `example-answer` (P1066): who judges a case sees what comes out of the person's example. `own-example` (P1067): after a repair, later rules are still judged beside the example of the person and not beside a thought-up case. And a plain repair: after `--accept` the words of the harness on a repaired case are not taken for words of the person.
- **Lesson:** the false `SUCCESS` came in while a thought-up case was repaired: the program then passed a number as text, which SQLite finds in its own typed tables and not in a file whose columns have no types. Neither the task nor its example shows such a file, so no check could know. `07-library` being right in the second night is chance, not a repair.

### Swarm f08: the project `lang` with a weak model, and an example that was never run (2027-01-02)

- **Setup:** Claude Haiku at low effort through `bench/haiku/serve.py`, `--ctx 32768 --think off`, no time limit; `cases-projects/lang` (one piece) and `cases-parts/lang` (in steps), each from nothing three times, then once more in one piece with the repair. Journals in `results/f08`.
- **Result:** all 7 programs passed every hidden check. 6 `SUCCESS`, 1 `UNPROVEN` (a right program; the model had made up a case, a list inside itself, that no program could pass, and 32 turns went into it). No false `SUCCESS`. 12 to 23 minutes a run, most of it in the cases of the rules of the task.
- **Found:** three of the four pairs in `examples` went into the check. The fourth was never run and the report did not name it: a program wrong for it would have been a `SUCCESS`. Repaired (`every-example`, P1131).
- **Verdict:** worked, for the fourth example (contract test fails before and passes after; one real run has all four in the check). Not measured with and without the rule on a case that the model gets wrong.
- **Lesson:** a limit on what goes into a check has to be said in the report, or not be a limit.

### A whole night of ten projects, with trouble (night 07)

- **Question:** Does a line of ten projects, four of them large, come through a night in which it is killed, stopped and changed, and is each verdict true in the morning?
- **Setup:** `bench/night/night.py`, set and trouble 07, with a weak model of the cloud behind `bench/haiku/serve.py`, context 32768, no thinking, on a Linux machine with 4 cores. Then the same set once more with trouble eight times as often (`NIGHT_PACE=0.12`). Two repairs came out of it. The rule `listed-files` was measured alone with `bench/cases-parts/shop`, one run with it and one without.
- **Result:** The line ended by itself after 65 minutes: ten of ten `SUCCESS`, and right by the hidden checks. Only three troubles came in that time: a task moved, a task added, the whole line killed. In the rough line all seven kinds came, about 40 in all, and it also ended by itself: eight of ten `SUCCESS` and right. The website was right and called UNPROVEN, because its look at the rules counted interruptions of an earlier run; `untildone run` made it SUCCESS. The interpreter was right by the hidden checks and was given up after three kills at the same place, where a case that the model thought up ran until the limit of 180 s at each check. Put back with `queue rework` and an example in words, it was finished, still right and UNPROVEN: the example passed already, so each check that was written for it was refused. `queue rework --accept` did not lift that: it covers checks of the model, and a step without any check has none. In the first morning a step of the shop that orders three programs was done with two of them, and the report said nothing. The measurement of `listed-files` showed no difference: with and without it the model wrote all files, both runs were `SUCCESS` and right (19 and 18 minutes), and the rule never had to speak.
- **Verdict:** worked for the night. The use of `listed-files` is shown by its tests and by the one missing file of the first morning, not by the measurement: one run each says little.
- **What it changed:** the rule `listed-files` (P1078), and a plain repair: the count of interruptions of the look at the rules begins again with each run.
- **Lesson:** A night with a fast model ends before most of the trouble comes; the trouble has to be paced by the work, not by the clock.

### The first whole night of Flint on the Mac: ten projects with trouble (2027-01-02)

- **Question:** Does a queue of ten projects, four of them large, get through a night with the 40B model on the owner's Mac, and is each verdict true?
- **Setup:** `bench/night/night.py`, set 01, version `c9cfdd1`, Flint 1.1, context 32768, thinking on, one slot. Runners and workers were killed, the line was stopped, started and changed.
- **Result:** The line itself came through all of it. Of the ten: 6 `SUCCESS` and right (agent, colors, shop, config, uptime, mentions), 1 right and called `UNPROVEN` (proxy), 1 `FAILED` and said so (website builder, 163 turns), **1 false `SUCCESS`** (library), 1 not finished (interpreter: no step done in an hour and 77 turns; the night was stopped there by hand, because the cause was known).
- **Verdict:** partly worked. The queue does what it should; a false `SUCCESS` is the worst end there is, and two projects were lost to mistakes of the harness.
- **What it changed:** each has a cause in the harness. *library*: two answers that do not agree ended the question; now a third one decides (`third-judge`), which was not tried with Flint yet. The hidden check has a second line that fails, about a database whose columns have no type; the task does not ask for that. *proxy*: a case said which sign the shell adds, and that stood alone (`sign-joined`, P1140). *website builder*: the plan had a step "Write source/posts/bread.md" and the model wrote over the example of the person (`folder-input`, P1142). *interpreter*: see the next entry. And a task whose share of the queue's time ends is told so, not that `--hours` is over (P1141).
- **Lesson:** A night shows what single runs hide: the mistakes were in how steps, examples and files of a person are treated, not in the queue.

### A step that names four files, and the model that only read (2027-01-02)

- **Question:** Why does the interpreter get no step done in an hour, when each of its files is written in seconds?
- **Setup:** The journal of that night, project `lang`, step 1 "Write lexer.py …, tree.py …, runner.py …, and mini.py". Then the same project from zero with the repaired version `3114e27`.
- **Result:** The harness asked straight for the first file only, and it came in 13 seconds. From then on the model could choose: 51 of 70 turns were commands, and 20 changed something. `mini.py`, which every check starts, was missing. It was written once, in step 2, and the fresh start took it away with a `tree.py` that did not compile. With the repairs all four files were there after 2.2 minutes, step 1 passed after 11.4 and step 2 after 14.5. All eight steps were done after 58 minutes, and the whole run after 119, with the look at the rules of the task: **`SUCCESS`, and 9 of 9 hidden checks right** (`bench/history/lang-3114e27.jsonl`).
- **Verdict:** worked. One run. It is the third of the four bigger projects that ends right from zero and says so.
- **What it changed:** the rules `each-file` (P1143) and `several-stay` (P1144).
- **Lesson:** What the harness can know, it should not ask. When a file is missing and has to be written, the next action has one answer.

### Where 58 minutes of an interpreter went: the thought was right, and lost (2027-01-02)

- **Question:** The owner: 80 percent thinking is far too much waste. Is it the thinking, and what can the harness do?
- **Setup:** The records of that run, read turn by turn; `bench/overthinking.py` over this run, the night and ten older ones; what papers and others report.
- **Result:** 83 of 108 turns changed nothing (35 of 57 minutes). The share of thinking is no sign: it is about 80 percent in good runs too. The signs are the same files looked at again (40 percent of the turns; 4 percent in the runs of the shop and the website builder that were right) and turns in a row without a change (27; 6 in those). In 24 of the 83 turns, 18 minutes, the thought already held the right repair and the action was one more look; 124 of 139 long thoughts left no trace in the next prompt. Of the program's 21,000 characters about 19,000 were shown, and nothing said what was left out.
- **Verdict:** the cause is found; the repairs are not measured yet.
- **What it changed:** `bench/overthinking.py`, and five rules: `all-in-sight`, `last-words`, `cut-at-quote`, `linux-cat`, `repair-is-no-add` (P1145 to P1149).
- **Lesson:** "It thinks too much" was a symptom. It thought the same again, because what it had found out was thrown away.

### Eleven ways to shorten a thought, on 16 recorded moments

- **Question:** What makes Flint think less and act more, without doing worse?
- **Setup:** 16 moments of an interpreter that Flint built: 12 in which it was stuck, 4 in which it did the right thing. Each was sent again in 11 settings, once each, thoughts limited to 2,000 tokens. Useful: a file changed, or a file looked at that was not shown.
- **Result:** Stuck moments, useful and seconds for each useful action: as it is 67 %, 48.5; limit 1,000: 83 %, 21.3; limit 500: 58 %, 21.9; no thinking 33 %, 19.1; limit by the situation 67 %, 28.8; its own words 75 %, 35.4; earlier thoughts handed on 75 %, 46.4; both 67 %, 33.4; "a wrong attempt costs nothing" 67 %, 44.4; doubt words held back 67 %, 45.8; "change a file now" 58 %, 41.3. In no setting did one of the 12 pass its check or come closer to it. In the 4 good moments nothing was clearly worse, with its own words 3 passed and as it is 1.
- **Verdict:** partly worked. A limit of 1,000 halves the cost of a useful action; the differences in what is useful are one or two moments of 12.
- **What it changed:** The limit of 1,000 is measured in whole projects. Reading the moments showed a fault of the harness: in all 7 stuck moments of step 3 the input of the check was not in the prompt, because only the script `names.sh` names it, and 17 examples of later steps were (P213).
- **Lesson:** read what the model was shown before you ask why it thinks so long. A dozen settings could not help it out of a moment in which the thing it needed was missing.

### The right files, a started thought and a stop at the first code, on the same 16 moments

- **Question:** Does it help to show the input that the check uses, to begin the thought for the model, or to end it where it writes code?
- **Setup:** The moments and the model of the entry before this one, once each.
- **Result:** Right files: in the 4 good moments 4 passed their check, with a limit of 1,000 tokens too (in 12.3 seconds each); as it is 1 passed, with the limit alone 2. In the 12 stuck moments nobody passed; useful 75 %, with the limit 83 % at 25.0 seconds each. Thought begun for it ("The next thing to do in this step is to"): 42 % useful and 83.4 seconds each. Stop at the first code: 67 %, 44.1. Limit and its own words: 58 %, 31.6.
- **Verdict:** mixed. The right files help while the model is on its way, and do not free it when it is stuck. To begin the thought made it worse.
- **What it changed:** The files of P213 stay. The started thought and the stop at code are not built.
- **Lesson:** four moments are few. What a stuck model has before it, a long conversation of failed turns, is tested next.

### Words do not shorten a thought, shown turns do, on single files (2027-01-02)

- **Question:** Which prompt makes Flint think short and sure? The owner wants no retraining.
- **Setup:** 8 small tasks of one file that are in no bench (and 8 more later), a thought limit of 2,000 tokens, one seed. Twenty prompts: words ("be brief", "you are a confident programmer", "three sentences", the first person, its own advice), the token "We" held back, and earlier turns shown with short thoughts in them (sent as `reasoning_content`). Then the best ones in a loop of write, check and repair, with a limit of 1,000.
- **Result:** Every prompt of words: thoughts of 1,950 to 2,000 tokens, as without. Three shown turns: a median of 80 tokens, 6 of 8 right at the first try. In the loop, 16 tasks: limit alone 15 right, thoughts 1,010 tokens, 26.5 seconds for each working program; with shown turns 15 and 16 right, 84 to 101 tokens, 12.3 to 13.1 seconds; shown turns without a system text 13 right. Of all kept thoughts that begin "We need", 78 % ran to the limit; "I need" 34 %, "The issue" 16 %.
- **Verdict:** worked, on single files.
- **What it changed:** The rule `shown-thoughts` (P1152): three finished turns of other work before each attempt.
- **Lesson:** a model copies the shape of what stands in its own turns and ignores what it is told about thinking.

### The shown turns in a project: as many right programs, thoughts as long (2027-01-02)

- **Question:** Do the shown turns shorten the thoughts in a project of four steps and four files too?
- **Setup:** `bench/cases-short/hours` from zero, core and the group act, limit 1,000, by turns with and without `shown-thoughts`. The first examples were about cents, sums and clock times, like the project: those three pairs do not count. Three pairs with examples about other things (`ca96848`).
- **Result:** Shown: 2.5, 4.1 and 5.7 minutes, 3 of 3 right. Without: 2.5, 6.4 and 4.8 minutes, 2 of 3 right, and the wrong one was a `SUCCESS` (the group that tries the rules of the task was off). Thoughts: medians of 631 and 664 tokens with, 715 and 899 without, most at the limit both ways. On 16 recorded moments of projects, shown turns were not better than the limit alone (67 % useful against 83 %).
- **Verdict:** inconclusive. Three pairs; the thoughts are not shorter.
- **What it changed:** The rule stays on and is to be measured again beside `thinks-when-stuck`. An example must not be about what a bench case is about.
- **Lesson:** in a project the thought feeds on the project: the numbers of the examples and how the files fit together. A shown turn cannot take that away.

### The thought moved to the writing of the file: worse (2027-01-03)

- **Question:** Six runs showed 35,664 thought tokens before choosing actions of one line and 393 before 19,106 tokens of files. Is the thought better spent where the file is written?
- **Setup:** The rule `thinks-to-write`: the file is asked for with a thought and three examples of that, the action with a short thought (256 tokens). Short project, core and act, one pair (`fff2442`).
- **Result:** With: 5.2 minutes, 10 turns, 15 thoughts of which 13 at the limit, 9,994 thought tokens. Without: 2.1 minutes, 7 turns, 3 thoughts, 2,611 tokens. Both right. The thoughts at the file designed again how the files fit together, in every request.
- **Verdict:** failed.
- **What it changed:** The rule was taken out again (`f5e4ad5`).
- **Lesson:** the quickest run was the one that was asked for the fewest thoughts. That led to the next entry.

### A thought only when the work does not get on, and again after a miss (2027-01-03)

- **Question:** Does Flint need a thought to choose its next action while the work gets on?
- **Setup:** The rule `thinks-when-stuck`: a choice has no thought unless the turn before brought nothing new. Short project from zero, core and act, limit 1,000, three pairs (`f5e4ad5`). Then `thinks-after-a-miss`: after a change that left the check failing it thinks again, also when the failure is a new one (`646cd5a`, two runs each, with the pull of the next entry switched off).
- **Result:** Thought only when stuck: 3.2, 3.6 and 3.4 minutes, 2,005 thought tokens a run, 37 % of what the model wrote. Thought at every choice: 4.2, 4.4 and 11.9 minutes, 8,434 tokens, 60 %. Right in 3 of 3 both ways. Step 1 took 0.6 to 0.7 minutes instead of 1.3 to 2.8, but the hard step took 2.3 to 2.8 instead of 1.3 to 2.3, and lost an attempt in each run: the files were written five times in a row without a thought, each with another failure, which counted as getting on. With a thought after every miss: 2.9 and 2.9 minutes, 9 and 7 turns, right. With a thought only when nothing is new, in the same two rounds: 5.7 minutes and 21 turns, and a second run that I stopped, unfinished, after 5.8 minutes.
- **Verdict:** worked. Few runs, one project, and only the core with one group of rules.
- **What it changed:** Both rules are on (P1240, P1242). Yesterday morning the same project took 12 to 30 minutes with 76 to 93 % thinking.
- **Lesson:** a thought pays after a failure and costs before one. The records of 73 projects say the same: after a failed write, 44 % of the turns without a thought passed and 7 % of those with a thought at the limit.

### A pull on the token that ends a thought: shorter, and worse (2027-01-03)

- **Question:** A thought has no price for the model. Does a bonus on `</think>` at every token (`logit_bias`, as in ThinkBrake) end the thoughts that have their answer?
- **Setup:** On 16 recorded moments at temperature 0.4, limit 1,000: a pull of 4, 6 and 8, six stuck moments each. Then the rule `thought-pull` with 8 in the short project, where a step starts at temperature 0.2, two runs against two without.
- **Result:** Moments: the limit alone 83 % useful with thoughts of 894 tokens; pull 8: 50 % and 460 tokens; 6: 50 % and 763; 4: 67 % and 870. Pulled thoughts ended on a decision ("Let me rewrite the assignment part of parse_statement."). In 1 of 4 answers the token came again inside a string of the answer. Project: with the pull the thoughts had a median of about 20 tokens; one run was wrong, the other took 7.1 minutes and 26 turns and lost two attempts at the hard step. Without: 2.9 and 2.9 minutes, right.
- **Verdict:** failed. The server adds the bonus before the temperature, so the same number pulls twice as hard at 0.2 as at 0.4.
- **What it changed:** The rule was taken out again (`5a19cd0a`). A weaker pull was not tried in a project.
- **Lesson:** shorter is not the aim. The hard step needs its 300 to 900 tokens; what has to go are the thoughts that nobody needed.

### Six more ways on the recorded moments: a form is cheap, the rest does not help (2027-01-03)

- **Question:** Do a first sentence of ours in the thought, a penalty on repetition, only writing tools after a thought, or leaving out the data of the examples help a stuck model? They came from papers, from the server's code and from the records of 73 projects.
- **Setup:** The 16 moments, one seed, limit 1,000 and the right files; stopped at six stuck moments each when the answer was plain. Baseline: 83 % useful, 20.8 seconds, thoughts of 894 tokens.
- **Result:** Thought begun with "The check fails because": 17 % useful. Penalty on repetition (DRY): 33 %. Writing tools only: 50 %, and 2 of 6 broke a file. Example data left out of the prompt: 67 %, thoughts as long (812). No thought, and two short fields in the answer in its place ("shows", "cause"): 67 % in 7.3 seconds, against 33 % for no thought at all.
- **Verdict:** failed, but for the form, which is not built.
- **What it changed:** Nothing. The form is a candidate for the choices that are asked without a thought.
- **Lesson:** the stuck moments of a project are stuck for every setting (0 of 212 replies got farther, as an analysis of the records found). What to change is how often the run gets there.

### The library from zero with fewer thoughts: right as its task says it, and `SUCCESS` (2027-01-03)

- **Question:** Does the bigger project that untildone could never rightly call done come to its end with the new rules for thinking?
- **Setup:** `bench/cases-parts/library`, nine steps, every rule on but `thought-pull` (since taken out), Flint 1.1, window 32,768, limit 1,000, no time limit, one run (`646cd5a`), while ten agents worked on the same machine.
- **Result:** `SUCCESS` after 59.8 minutes and 15 turns; the nine steps were done after 9.4 minutes, and the other 50 went into trying the 12 rules of the task, each with a case. None was found broken. The hidden check fails on line 5 only: its database has columns without a type, which the task does not ask for. With types on the columns, the same line passes without a difference. 125 thoughts, 119 of them at the limit, 67,642 tokens: 42 % of what the model wrote.
- **Verdict:** worked. One run.
- **What it changed:** Nothing in the code. The results file says `passed: false`, and stays so until the owner decides about line 5.
- **Lesson:** the building is no longer what takes the time. Trying the rules takes five times as long, and there nearly every thought runs to the limit: that is the next place to look.

### The merged version with every rule on: right after 3.6 minutes, `UNPROVEN` after 42.6 (2027-01-03)

- **Question:** What do the repairs of nine workers, the confined commands and the stricter verdict do to a real run?
- **Setup:** `bench/cases-short/hours` from zero, every rule on, Flint 1.1, window 32,768, limit 1,000, one run (`8898ae4`), while all test suites ran on the same machine.
- **Result:** All four steps were right after 3.6 minutes and 11 turns (2 January, every rule on: 13.6 minutes). No command was refused. Then the 12 rules of the task were tried: 22.8 minutes for the first round. The case for the first rule was taken for right and the program for wrong, and 32 turns in two attempts, 10.6 minutes, went into repairing a program that was right; its right version was kept. Three rules got no case that could be run, two of them sentences beside the lists. `UNPROVEN` after 42.6 minutes; the hidden check passes.
- **Verdict:** mixed. The building is four times as fast. The look at the rules found nothing true and took nine tenths of the run.
- **What it changed:** Nothing yet; it is the first point of HANDOFF.md, section 7, after the merge.
- **Lesson:** a made-up case that is wrong costs more than a rule that nobody tried. And since a rule without a case makes the run `UNPROVEN`, each sentence that is taken for a rule has to be one.

## What is still open at the end of this part

- **Correctness.** The best model in the harness passes 5 of 12 runs on the six apps in the latest bench. False "done" is down to 2 of 12.
- **Rules never measured alone with a real model on whole runs:** all of them except `straight-to-file`, which gave an unclear result. `first-difference` was measured from one stuck state; `exact-ends` and `typed-only` on one app each.
- **All rules on against all off** on whole runs: never completed.
- **A long unattended queue** (many hours) with a real model: not done.
- **The target Mac with Ollama:** not tried.
- **Plan mode:** a hard problem where the library choice matters is not tried. The verify stage and the projects board are not recorded as built.
- **Ideas from the research not built:** fresh drafts first as the default, escalation to a bigger model, held-back examples, several requests at once.
- **No sandbox:** the model runs shell commands freely in the project folder.
- **MoE:** whether retraining on a GPU would recover the quality is unknown.
- **Blood:** 0 of 31 runs right. Whether a model trained on Blood does better is the open question; the data and scripts are in `train/`, nothing is trained.
- **The Mac:** no baseline at the Mac's speed, neither for Python nor for Blood. No training step has run. GitHub's Mac test jobs for the `blood` branch never started (no runner capacity on 28 December).
- **Rewriting untildone in Blood:** the owner's condition (a successful Blood test) is not met; what Blood has and lacks for it is in [BLOOD-LANGUAGE.md](BLOOD-LANGUAGE.md), section 7.2.
- **The speed-up code** has no repository of its own yet; it is on the branch `nanofrog-moe-backup` and described in [SPEED.md](SPEED.md).
- **Release:** the Go version is on the `next` branch; the merge into `main` was planned in record 192 if the tests are green. Its result is not recorded.

## Decisions by the project owner (part 2)

Direct messages of the owner in the record:

- **Finish the merge, then make the Mac green.** Keep going until everything is merged and tested, and until the Mac tests pass (records 101, 104).
- **MIT license and the spoiling test.** Both were approved (record 130).
- **Get the release ready.** Keep going until everything is merged and ready to release (record 133).
- **The OCR app must work, built through untildone.** It is a simple app and it was taking too long; another app comes after it (records 141, 143).
- **Finish the whole runs** of the rule measurement (record 163).
- **The product vision** (record 166):
  - Plan first: define the problem, look at possible solutions, go back if a solution is not feasible, choose one, then make a checklist and tests that a person can read and verify.
  - Then implement without a person.
  - Then verify: run the result many times and know exactly how often it works and how often it fails, against a standard that the person sets.
  - Commands such as `/plan`, `/implement`, `/verify` were suggested as a possible form.
  - A queue of several projects that can be reordered, removed, added to and stopped, so that the machine can work for hours or days.
  - Test documents can be made by the tool or by the person, and the tool explains how to open and use them.
  - The tool asks "did I understand correctly?" at every step, so that people without technical knowledge can use it.
  - Terminal first, a web interface later, and only when the command line version is completely reliable.
- **Concern about cost and progress.** The owner asked whether another coding tool should take over (record 166). The answer was one bounded milestone with a clear test: plan mode v1.
- **Build plan mode v1**, with web search on by default, and a way to prepare many projects before the queue starts (record 168).
- **Try speculative decoding** for `frognano-4b` (record 187).
- **Run an improvement loop until untildone is ready for production** (record 193).
- **Is the MoE usable, and is the owner's Mac used?** The owner asked both (record 181). The answer to both was no.

Directions that show only in our replies, because the owner's own message is not in the record:

- **Do not overfit.** No rules for one app and one model; test on apps that nothing was tuned on (reply in record 142).
- **One change at a time, measured with the bench.** This is why every rule has a switch (record 158).
- **Only one chosen, strong class of engineering workers**, one cause per worker (record 158).
- **Smaller models are better.** Try to go below 8B. The measured floor for these coding tasks is about 4B (record 179).
- **Speed up `frognano-4b`**, including an attempt at a mixture of experts (record 177).
- **Use the name `frognano-4b` everywhere** (record 180).
- **Try the Blood programming language** as the next test; there is no written record of the request.

Messages of the owner on 28 December, after the end of the record (in their words):

- **Blood, the same bench:** "Try the same bench, but with the new blood programming language", then "update the harness on a new branch to optimize to use it".
- **Blood only:** "Make the harness write only blood code. I think it will perform better than free language choice. And it seems that it will be able to handle the whole programming stack."
- **The condition for a rewrite:** "If blood test successful, we rewrite the whole until done project in blood too." Not met: 0 of 31.
- **Teach the model:** "Could we do a weight substraction or partial retraining to include blood in this 4b model?" Answered: a LoRA adapter yes, on the Mac; weight subtraction no.
- **A grammar and conversions first:** "How about the llama.cpp grammar first? Could we catch rust code and convert it to it's blood equivalent?" Both built and measured (Phase 16): they work and do not change the result.
- **The Mac:** "Prepare the fine-tuning data and script for the Mac. Make a prompt for other agent to take over all the work on the Mac mini." Done: `train/`, `docs/MAC-PROMPT.md`.
- **Everything on GitHub:** "Push all on untildone repo".
- **The language:** "Analyze the blood repo. Tell me about all it contains and all the specificities and capabilities of the blood programming language". Done: [BLOOD-LANGUAGE.md](BLOOD-LANGUAGE.md).
- **The record:** "I want you to document very well all we did, even the failed model speed improvents and make a prompt for the other ai to be aware of it." Done: this file, [LEDGER.md](LEDGER.md), [SPEED.md](SPEED.md), `docs/MAC-PROMPT.md`.
