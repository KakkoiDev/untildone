# Everything tried, in one line each

Made by `python3 docs/ledger.py` from [EXPERIMENTS.md](EXPERIMENTS.md); do not edit by hand. Each line links to the full entry
with its setup and numbers.

**207 experiments:** 86 worked, 51 failed or were refuted, 44 mixed, 26 inconclusive.

## What failed or was refuted

Read this before proposing something: it may be here. A failure is no ban; it says what a new attempt must do differently.

| Tried | Why it failed | Lesson |
|---|---|---|
| [pi as the engine inside untildone](EXPERIMENTS.md#pi-as-the-engine-inside-untildone) | It was worse than our own loop with tiny models. | A general coding agent is a poor base for 1B to 2B models. |
| [Checks that the model writes itself: first look](EXPERIMENTS.md#checks-that-the-model-writes-itself-first-look) | As a proof of quality. It still shows that the model produced something. | If the result matters, a person must write or confirm the check. |
| [CLU trial run on `config`](EXPERIMENTS.md#clu-trial-run-on-config) | For CLU: a false finish. | Grade every harness with your own checks, never with its own report. |
| [Runs could see each other's folders](EXPERIMENTS.md#runs-could-see-each-others-folders) | As a clean setup. The effect was small and was reported. | Isolate benchmark runs from each other; models wander through the disk. |
| [`json.py` in the project folder](EXPERIMENTS.md#jsonpy-in-the-project-folder) | Then fixed. | Files written by the model must never be able to reach the harness's own code. |
| [Crash round, first try: the 163-turn step](EXPERIMENTS.md#crash-round-first-try-the-163-turn-step) | The limit was only checked when an attempt ended normally. One turn took about 20 seconds and the kill came every 45, so no attempt ever ended. | Count a try before it starts, or a crash can hide it forever. |
| [A script that starts itself brought down the machine](EXPERIMENTS.md#a-script-that-starts-itself-brought-down-the-machine) | Then fixed. | Without limits on processes, memory and file size, one wrong line of a 0.8B stops the whole computer. |
| [Harsh faults, first try: empty steps](EXPERIMENTS.md#harsh-faults-first-try-empty-steps) | Then fixed. | Save a reply while it streams; on a slow machine every lost reply is minutes of work. |
| [No checks given, first try: the model deleted user files](EXPERIMENTS.md#no-checks-given-first-try-the-model-deleted-user-files) | This was the worst behaviour seen so far. | A check written by the worker can be harmful, not just weak. |
| [A fix that broke something: "Move ... then remove the folder"](EXPERIMENTS.md#a-fix-that-broke-something-move--then-remove-the-folder) | Our own fix caused it. | Rules that read plain language need tests with several verbs in one sentence. |
| [A wrong comparison number, corrected in the same report](EXPERIMENTS.md#a-wrong-comparison-number-corrected-in-the-same-report) | As a figure. The conclusion stayed the same. | Recompute a total from its parts before you quote it. |
| [A false "done" after an edited test](EXPERIMENTS.md#a-false-done-after-an-edited-test) | Then fixed. | Take the trusted copy of every test before the model's first action, not at the first use. |
| [A second false "done": checks that change files](EXPERIMENTS.md#a-second-false-done-checks-that-change-files) | Then fixed. | Checks are commands too, and they can have side effects. |
| [The records of the harness deleted by the model](EXPERIMENTS.md#the-records-of-the-harness-deleted-by-the-model) | Then fixed. That hunter fixed ten problems in all, each with a test. | Keep a copy of the harness's records out of the model's reach. |
| [Queue faults](EXPERIMENTS.md#queue-faults) | Then fixed or handed to the agents. | Never treat an unreadable state file as an empty one. |
| [Leftover processes: 9,986 for eight hours](EXPERIMENTS.md#leftover-processes-9986-for-eight-hours) | Later reproduced and fixed (next entry), though we could not prove that this was the cause that night. | After a kill test, look for leftover processes before you trust any timing. |
| [The context size of an untagged Ollama model](EXPERIMENTS.md#the-context-size-of-an-untagged-ollama-model) | In Python, fixed in Go. | When a small model seems to forget its task, check the context size first. |
| [A server that holds a reply open past every limit](EXPERIMENTS.md#a-server-that-holds-a-reply-open-past-every-limit) | In Python, fixed in Go. | Check time limits by the clock, not by silence. |
| [`draft --force --dir other` overwrote the wrong file](EXPERIMENTS.md#draft---force---dir-other-overwrote-the-wrong-file) | Then handed over for a fix. | A folder option must beat the current folder every time. |
| [Slow is not stuck](EXPERIMENTS.md#slow-is-not-stuck) | Then fixed. | A time limit must tell slow progress from no progress. |
| [The model faked moved photos](EXPERIMENTS.md#the-model-faked-moved-photos) | A check on names let destroyed files pass. | a small model without a "move" action will rebuild a file by hand and lose its content. |
| [Two wrong causes for the same test failures](EXPERIMENTS.md#two-wrong-causes-for-the-same-test-failures) | As a first diagnosis; corrected by looking at all 8 together. | before you blame a slow machine, look for one cause that explains all failures. |
| [OCR run 1: goal only, no checks](EXPERIMENTS.md#ocr-run-1-goal-only-no-checks) | The harness kept the model busy on a check that measured nothing. | a check that looks for words in the code is worse than none: it drives the model away from a right program. |
| [OCR run 2: checks that run the program](EXPERIMENTS.md#ocr-run-2-checks-that-run-the-program) | It was no longer stuck, but the app was worse. | faster is not better. A small model invents false test data, so the truth must come from the user's files. |
| [Old version against new version on six unseen apps](EXPERIMENTS.md#old-version-against-new-version-on-six-unseen-apps) | The newer version was no better and took more than twice the time. | five rules had been added between two measurements, so nobody could say which one helped. Change one thing, then measure. |
| [Asking the 8B whether a file is only read](EXPERIMENTS.md#asking-the-8b-whether-a-file-is-only-read) | The answer follows the wording of the question, not the task. | before you build a rule on a question to a small model, ask it with the opposite wording. |
| [A rule for files that should only be read (rejected twice)](EXPERIMENTS.md#a-rule-for-files-that-should-only-be-read-rejected-twice) | It was dropped. | measure how often a problem still happens before you build a rule for it. |
| [Using fewer experts](EXPERIMENTS.md#using-fewer-experts) | Even 6 of 8 experts, which saves 22% of the MLP, is worse than 4-bit quantization. | the conversion needs retraining afterwards. The papers that report success do that; it is untested here. |
| [Why the split loses so much](EXPERIMENTS.md#why-the-split-loses-so-much) | The router is close to its best; the structure is the problem. | for one token the important neurons are spread over all experts. Do not try to repair this with a better router. |
| [Speed of the MoE](EXPERIMENTS.md#speed-of-the-moe) | About 1.25× faster per token (single server runs gave 1.4 to 1.6×; about 1.7× is the limit in theory), but about five times slower per task, because the model no longer ends its turn. | measure time per finished task, not tokens per second. |
| [Blood, unchanged harness (stopped after three of six apps)](EXPERIMENTS.md#blood-unchanged-harness-stopped-after-three-of-six-apps) | 0 of 3. Stopped by hand: the cause was plain. |  |
| [Blood only: the harness knows the language, the model may write nothing else (`runs-blood`, `only-blood`)](EXPERIMENTS.md#blood-only-the-harness-knows-the-language-the-model-may-write-nothing-else-runs-blood-only-blood) | 0 of 3. |  |
| [Ask for the refused line alone, once (`mend-line`, first form)](EXPERIMENTS.md#ask-for-the-refused-line-alone-once-mend-line-first-form) | As built. A 4B model shown a line and the words "write `let` instead" gives the line back. |  |
| [All Blood rules on (six apps)](EXPERIMENTS.md#all-blood-rules-on-six-apps) | 0 of 6 really right. The mechanism works: 9 to 15 turns in 10 minutes where there were 2 to 4, and the harness wrote the Rust spellings away by itself (4 times in the first four apps). 24 of 25 lines asked for came back changed. | test a check command the way the harness runs it. The contract test used plain `bash -c` and passed. |
| [Is more time enough? (30 minutes for one app)](EXPERIMENTS.md#is-more-time-enough-30-minutes-for-one-app) | For this app: three times the time, the same wall. roman with 30 minutes was not run (stopped to measure the next rule). | the model does not find out how a function is called by trying. It has to be shown. |
| [Show how the library declares it (`looked-up`), six apps](EXPERIMENTS.md#show-how-the-library-declares-it-looked-up-six-apps) | 0 of 6 really right; no false "done" (logstats, which was one in the run before, now fails its check as it should). |  |
| [All eleven Blood rules, quiet machine, six apps](EXPERIMENTS.md#all-eleven-blood-rules-quiet-machine-six-apps) | 0 of 6 really right. One run ended by itself, with the honest exit code 4. | with the harness doing what a machine can do, a 4B model reaches a Blood program that is right in its main work, about one time in six, in ten minutes. It does not reach six of six, and it is far from Python. |
| [More of what the compiler says is written (`as-told` wider, `passed-on`), six apps](EXPERIMENTS.md#more-of-what-the-compiler-says-is-written-as-told-wider-passed-on-six-apps) | 0 of 6 really right, as before. The conversions do their work and the result does not move. | converting is worth doing and is not enough. It takes away the refusals that have one answer. The ones that are left need knowledge of the language, which is training, or a faster machine that gives the model more tries in ten minutes. |
| [Blood against Python, same model, same six apps](EXPERIMENTS.md#blood-against-python-same-model-same-six-apps) | For a 4B model: writing Blood only does not do better than Python. 0 of 31 finished Blood runs are really right, against 5 of 12 in Python. The model knows Python from training and does not know Blood. |  |
| [Flint 1.1 as shipped, on Ollama, one Python app (stopped)](EXPERIMENTS.md#flint-11-as-shipped-on-ollama-one-python-app-stopped) | Ollama does not pass "no thinking" on to this model, so the harness paid for thinking and threw it away. | before a model is measured, send one request with thinking off and look whether it thinks. |
| [roman with Flint 1.1, run 1: thinking about the questions, and a loop nobody saw](EXPERIMENTS.md#roman-with-flint-11-run-1-thinking-about-the-questions-and-a-loop-nobody-saw) | Not for lack of knowledge of the language: the model hardly got to write. | whatever stands between the model and the harness must stream, or the limits of the harness see nothing. |
| [roman with Flint 1.1, run 3: what is in the way of the model (stopped)](EXPERIMENTS.md#roman-with-flint-11-run-3-what-is-in-the-way-of-the-model-stopped) | And worked as a diagnosis: three of the four causes were faults of the harness. | before a model is called too weak, send its failed requests again in another form. |
| [csvjson with Flint 1.1, run 6: a mistake that was named, and not repaired](EXPERIMENTS.md#csvjson-with-flint-11-run-6-a-mistake-that-was-named-and-not-repaired) |  | before a new rule is written, look whether an old one was meant to do it and did not see the case. |
| [Six Blood tasks with Flint, round 2: with the first batch of fixes](EXPERIMENTS.md#six-blood-tasks-with-flint-round-2-with-the-first-batch-of-fixes) |  | One run per case moves by two either way. The journals say more than the count. |
| [Another check that was the same check (`twins`)](EXPERIMENTS.md#another-check-that-was-the-same-check-twins) |  | What the prompt asks for must also be enforced by the harness, and a promise in SPEC.md needs a test in which the model does not do as it is told. |
| [Refusing a page of the guide that was read before (not built)](EXPERIMENTS.md#refusing-a-page-of-the-guide-that-was-read-before-not-built) |  | Count what a rule would have caught in recorded runs before writing it. "80 pages opened again" sounded like waste, and nearly all of it was a new conversation reading for the first time. |
| [The other four tasks, three runs each, and all 18 together (Flint 1.1)](EXPERIMENTS.md#the-other-four-tasks-three-runs-each-and-all-18-together-flint-11) |  | The verdict became clearer and stayed true; the share of finished work did not move. What failed was near: one `columns` program pads on the wrong side, one `mdhtml` program counts a line twice and leaves out bold. Runs end with a right idea and no time. |
| [A false SUCCESS: the answer of the example typed into the program](EXPERIMENTS.md#a-false-success-the-answer-of-the-example-typed-into-the-program) | The worst kind of result, a false `SUCCESS` | One example proves only that example. A stronger check makes a stuck model look for a way round it, so each new check needs the question: what is the cheapest program that passes this? |
| [All 50 star apps in one round, in Blood](EXPERIMENTS.md#all-50-star-apps-in-one-round-in-blood) | The bar is 40 | The reports of failure were true. The successes were not always. |
| [Second inputs made by the harness, to catch a false SUCCESS](EXPERIMENTS.md#second-inputs-made-by-the-harness-to-catch-a-false-success) |  | The answers are easy for the model. Good inputs that the description allows are the hard part. |
| [Two kernel panics from left-over programs](EXPERIMENTS.md#two-kernel-panics-from-left-over-programs) | A fault of our scripts, not of untildone | Code of a model runs only with a limit on time and memory for everything it starts. |

## Everything, in the order it happened

### 

| Experiment | Verdict | Lesson |
|---|---|---|
| [Short name](EXPERIMENTS.md#short-name) | **worked** \| failed \| mixed \| inconclusive, and why in one sentence | one sentence |

### Phase 1: first Python harness and the 20 runs

| Experiment | Verdict | Lesson |
|---|---|---|
| [Harness design: the harness owns the state](EXPERIMENTS.md#harness-design-the-harness-owns-the-state) | **worked** The design survived every later change, including the rewrite in Go. | Let the harness remember and judge, and let the small model only choose the next action. |
| [pi as the engine inside untildone](EXPERIMENTS.md#pi-as-the-engine-inside-untildone) | **failed** It was worse than our own loop with tiny models. | A general coding agent is a poor base for 1B to 2B models. |
| [First comparison: untildone against pi, 4 minutes per run](EXPERIMENTS.md#first-comparison-untildone-against-pi-4-minutes-per-run) | **worked** Untildone was clearly ahead and never claimed a false finish. It was not at 20/20. | Stock agents with tiny models mostly fail by saying "finished" too early, not by crashing. |
| [Why 6 of the 20 runs failed](EXPERIMENTS.md#why-6-of-the-20-runs-failed) | **worked** Every miss got a cause, and some causes were ours. | Check your own task and harness before you blame the model. |
| [Resuming the unfinished runs with 20 more minutes](EXPERIMENTS.md#resuming-the-unfinished-runs-with-20-more-minutes) | **mixed** Time helped some runs and not others. | More time does not fix a step that the model cannot do; the harness must change its approach. |
| [llama-server memory: the prompt cache](EXPERIMENTS.md#llama-server-memory-the-prompt-cache) | **worked** The cause and the fix are both clear. | Always start llama-server with `--cache-ram 0` for unattended work. |
| [Conversation length: 2, 5 or 24 turns](EXPERIMENTS.md#conversation-length-2-5-or-24-turns) | **inconclusive** Only the plan is in the record. | Write down the numbers behind a default; this one cannot be traced any more. |
| [Prompts of their own for files and for finding mistakes](EXPERIMENTS.md#prompts-of-their-own-for-files-and-for-finding-mistakes) | **worked** A separate, short, plain-text question fixed both cases. | Ask a small model one plain question at a time, and never ask for code inside JSON. |
| [Other tuning before the 20/20 run](EXPERIMENTS.md#other-tuning-before-the-2020-run) | **inconclusive** The rules were added together, so the effect of each one is unknown. | Add one rule at a time and measure it; otherwise nobody knows which rule helped. |
| [Never stopping by default](EXPERIMENTS.md#never-stopping-by-default) | **mixed** Runs finished, but endless polishing is also a failure for the owner. | "Never give up" and "always finish" are different goals; a step needs an upper limit. |
| [The fair effort rule: 30 turns, then move on](EXPERIMENTS.md#the-fair-effort-rule-30-turns-then-move-on) | **worked** This rule made 20/20 possible. | A finished, imperfect, honestly reported answer is better than endless polishing. |
| [The 20 runs with no time limit: 20/20](EXPERIMENTS.md#the-20-runs-with-no-time-limit-2020) | **worked** For finishing. It says nothing about new tasks, because we had tuned on these five. No crash happened in these runs either. | Say what a good number does not prove, in the same place where you publish it. |
| [Thinking without end](EXPERIMENTS.md#thinking-without-end) | **worked** On llama-server, which can end the thought itself. With other servers the reply is cut and retried, so a model that never stops thinking could still get stuck. | Put a hard limit on thinking and end it with an action. |
| [Checks that the model writes itself: first look](EXPERIMENTS.md#checks-that-the-model-writes-itself-first-look) | **failed** As a proof of quality. It still shows that the model produced something. | If the result matters, a person must write or confirm the check. |
| [Queue of tasks on one model](EXPERIMENTS.md#queue-of-tasks-on-one-model) | **worked** For a short queue. A whole night was not tested in this part. | One model at a time with a line of tasks fits a small machine best. |
| [Logging every word](EXPERIMENTS.md#logging-every-word) | **worked** After the fix. | Log full prompts and replies from the first day; each bad reply can become a test. |
| [Install on a clean machine](EXPERIMENTS.md#install-on-a-clean-machine) | **worked** On Linux after fixes. Mac steps and `ollama pull` were untested then. | Try every documented command on a clean machine; two of them were wrong. |

### Phase 2: comparison with other harnesses (pi, CLU, little-coder and others)

| Experiment | Verdict | Lesson |
|---|---|---|
| [Survey of similar projects](EXPERIMENTS.md#survey-of-similar-projects) | **mixed** The idea is not new. We did not find another project that combines it with 1B to 2B models and with checks that decide what is done, but the search was short. | Many harnesses stop at a limit or at a loop; untildone changes its approach and goes on. |
| [CLU trial run on `config`](EXPERIMENTS.md#clu-trial-run-on-config) | **failed** For CLU: a false finish. | Grade every harness with your own checks, never with its own report. |
| [100 runs on five unseen tasks: untildone, pi and CLU](EXPERIMENTS.md#100-runs-on-five-unseen-tasks-untildone-pi-and-clu) | **mixed** With the 1.7B untildone did best and was much faster. With the 0.8B it lost to pi in a loop. With ten runs per cell a gap of one or two means nothing, so 10 against 8 is not a clear win. | A plain "restart until the checks pass" loop is a strong rival; always include it. |
| [Holding still during a comparison](EXPERIMENTS.md#holding-still-during-a-comparison) | **worked** The 100 runs all measure one version. | Tuning halfway makes the whole test meaningless. |
| [Why the 0.8B lost: the wrong file (first explanation, later corrected)](EXPERIMENTS.md#why-the-08b-lost-the-wrong-file-first-explanation-later-corrected) | **mixed** The first conclusion was too broad. Reading all five logs corrected it. | Read every failed log before you name one cause for all of them. |
| [Runs could see each other's folders](EXPERIMENTS.md#runs-could-see-each-others-folders) | **failed** As a clean setup. The effect was small and was reported. | Isolate benchmark runs from each other; models wander through the disk. |
| [`json.py` in the project folder](EXPERIMENTS.md#jsonpy-in-the-project-folder) | **failed** Then fixed. | Files written by the model must never be able to reach the harness's own code. |
| [Practice runs to beat pi on the 0.8B](EXPERIMENTS.md#practice-runs-to-beat-pi-on-the-08b) | **inconclusive** It improved on known tasks. The fair test was never run in this part. | For a very small model, ask for the smallest possible change: one line, not one file. |
| [The third unseen set: a planned comparison without a result](EXPERIMENTS.md#the-third-unseen-set-a-planned-comparison-without-a-result) | **inconclusive**  | Do not claim that untildone beats pi with the 0.8B. The last fair result in this part is a loss, 5/10 against 8/10. |
| [Cutting copied text (and the owner's objection)](EXPERIMENTS.md#cutting-copied-text-and-the-owners-objection) | **worked** After the correction. | A repair rule must first try the model's answer as it is. |

### Phase 3: crash rounds with real models (agent and server killed on purpose)

| Experiment | Verdict | Lesson |
|---|---|---|
| [New goal: every run finishes by itself, whatever goes wrong](EXPERIMENTS.md#new-goal-every-run-finishes-by-itself-whatever-goes-wrong) | **worked** But the real crash rounds soon found more holes. | List every way a run can fail to end, and give each one a limit and a test. |
| [Crash round, first try: the 163-turn step](EXPERIMENTS.md#crash-round-first-try-the-163-turn-step) | **failed** The limit was only checked when an attempt ended normally. One turn took about 20 seconds and the kill came every 45, so no attempt ever ended. | Count a try before it starts, or a crash can hide it forever. |
| [A script that starts itself brought down the machine](EXPERIMENTS.md#a-script-that-starts-itself-brought-down-the-machine) | **failed** Then fixed. | Without limits on processes, memory and file size, one wrong line of a 0.8B stops the whole computer. |
| [Normal faults, complete: 40 of 40 finished](EXPERIMENTS.md#normal-faults-complete-40-of-40-finished) | **worked**  | Count how many runs were really hit by a fault; easy passes prove nothing. |
| [Harsh faults, first try: empty steps](EXPERIMENTS.md#harsh-faults-first-try-empty-steps) | **failed** Then fixed. | Save a reply while it streams; on a slow machine every lost reply is minutes of work. |
| [Harsh faults, complete: 40 of 40 finished and answered](EXPERIMENTS.md#harsh-faults-complete-40-of-40-finished-and-answered) | **worked** This is the strongest proof of the main promise for the Python version. | With state on disk and saved replies, kills cost time but not the run. |
| [No checks given, first try: the model deleted user files](EXPERIMENTS.md#no-checks-given-first-try-the-model-deleted-user-files) | **failed** This was the worst behaviour seen so far. | A check written by the worker can be harmful, not just weak. |
| [No checks given, second try](EXPERIMENTS.md#no-checks-given-second-try) | **mixed** Runs finish, but almost none are right. | Without a trusted check, treat the result as a first draft. |
| [A fix that broke something: "Move ... then remove the folder"](EXPERIMENTS.md#a-fix-that-broke-something-move--then-remove-the-folder) | **failed** Our own fix caused it. | Rules that read plain language need tests with several verbs in one sentence. |
| [Normal faults again on the newer version](EXPERIMENTS.md#normal-faults-again-on-the-newer-version) | **worked** For 19 runs. The round is not complete. | A fault test on an overloaded machine measures the machine, not the harness. |
| [Ollama, first small trial](EXPERIMENTS.md#ollama-first-small-trial) | **worked** For one small task. | One small success does not show the faults of a server; long prompts do. |
| [A wrong comparison number, corrected in the same report](EXPERIMENTS.md#a-wrong-comparison-number-corrected-in-the-same-report) | **failed** As a figure. The conclusion stayed the same. | Recompute a total from its parts before you quote it. |

### Phase 4: the bug hunt and the regression tests

| Experiment | Verdict | Lesson |
|---|---|---|
| [Five bug hunters against the fake model](EXPERIMENTS.md#five-bug-hunters-against-the-fake-model) | **worked** It found several faults that no real-model run had shown. | A cheap scripted "bad model" finds more harness faults per hour than a real model. |
| [A false "done" after an edited test](EXPERIMENTS.md#a-false-done-after-an-edited-test) | **failed** Then fixed. | Take the trusted copy of every test before the model's first action, not at the first use. |
| [A second false "done": checks that change files](EXPERIMENTS.md#a-second-false-done-checks-that-change-files) | **failed** Then fixed. | Checks are commands too, and they can have side effects. |
| [The records of the harness deleted by the model](EXPERIMENTS.md#the-records-of-the-harness-deleted-by-the-model) | **failed** Then fixed. That hunter fixed ten problems in all, each with a test. | Keep a copy of the harness's records out of the model's reach. |
| [Queue faults](EXPERIMENTS.md#queue-faults) | **failed** Then fixed or handed to the agents. | Never treat an unreadable state file as an empty one. |
| [834 random runs with kills](EXPERIMENTS.md#834-random-runs-with-kills) | **worked** It does not replace a whole night with a real model. | Compare the harness's report with the disk; "it ended" is only half of the promise. |
| [Leftover processes: 9,986 for eight hours](EXPERIMENTS.md#leftover-processes-9986-for-eight-hours) | **failed** Later reproduced and fixed (next entry), though we could not prove that this was the cause that night. | After a kill test, look for leftover processes before you trust any timing. |
| [The start gate](EXPERIMENTS.md#the-start-gate) | **worked** On Linux. The fix had not run on a Mac. | Record what you are going to start before you start it. |
| [Regression tests and the first Mac runs](EXPERIMENTS.md#regression-tests-and-the-first-mac-runs) | **worked**  | Test the program from the outside; those tests survive a rewrite. |
| [The specification](EXPERIMENTS.md#the-specification) | **worked**  | The promise, the rules and the tests are the lasting parts; the code is replaceable. |
| [Can the model stop untildone?](EXPERIMENTS.md#can-the-model-stop-untildone) | **worked** On Linux. | The system does not say who sent a signal; protect the common case and document the price. |
| [Incidents made by our own agents](EXPERIMENTS.md#incidents-made-by-our-own-agents) | **mixed** No lasting damage, but one other agent's test may have failed because of it. | Give every test its own folder, user and port. |

### Phase 5: the rewrite in Go

| Experiment | Verdict | Lesson |
|---|---|---|
| [Is Python slow?](EXPERIMENTS.md#is-python-slow) | **worked** As an answer: the engine's language hardly matters for speed. | Measure where the time goes before you rewrite for speed. |
| [Go engine, model part, compared with Python](EXPERIMENTS.md#go-engine-model-part-compared-with-python) | **worked** The only differences were places where Python was wrong. | Comparing two versions on random bad input also tests the old version. |
| [The context size of an untagged Ollama model](EXPERIMENTS.md#the-context-size-of-an-untagged-ollama-model) | **failed** In Python, fixed in Go. | When a small model seems to forget its task, check the context size first. |
| [A server that holds a reply open past every limit](EXPERIMENTS.md#a-server-that-holds-a-reply-open-past-every-limit) | **failed** In Python, fixed in Go. | Check time limits by the clock, not by silence. |
| [Go engine, files and commands: 11 faults found in Python](EXPERIMENTS.md#go-engine-files-and-commands-11-faults-found-in-python) | **worked** For Go. | Restoring files is the most dangerous code in the harness; test it hardest. |
| [Go engine, main loop, compared step by step](EXPERIMENTS.md#go-engine-main-loop-compared-step-by-step) | **worked** Except for those three areas, which were not proven and were to get tests of their own. | Put mistakes in on purpose to see whether a comparison can notice them. |
| [Go commands and the specification](EXPERIMENTS.md#go-commands-and-the-specification) | **worked** On Linux. | Keep the old version working until the new one has passed the same tests. |
| [`draft --force --dir other` overwrote the wrong file](EXPERIMENTS.md#draft---force---dir-other-overwrote-the-wrong-file) | **failed** Then handed over for a fix. | A folder option must beat the current folder every time. |
| [First GitHub runs of the Go engine and the terminal app](EXPERIMENTS.md#first-github-runs-of-the-go-engine-and-the-terminal-app) | **mixed**  | Judge by exit codes, not by the wording of system messages. |
| [Slow and unreliable model servers in Go](EXPERIMENTS.md#slow-and-unreliable-model-servers-in-go) | **mixed** Good for the 1.7B, weak for the 0.8B. | Continuing a cut reply works, but a continued action has no schema, and a very small model rambles there. |

### Phase 6: the terminal app

| Experiment | Verdict | Lesson |
|---|---|---|
| [Data layer](EXPERIMENTS.md#data-layer) | **worked**  | A second reader of the same files is also a good tester of them. |
| [First screen and speed goals](EXPERIMENTS.md#first-screen-and-speed-goals) | **worked** Except that 500 tasks was just over the goal under load. It was never measured on a quiet machine in this part. | Test with a tenth of a CPU to copy a weak machine. |
| [The memory leak that was in the tests](EXPERIMENTS.md#the-memory-leak-that-was-in-the-tests) | **mixed** A wrong suspicion that led to a real fix. | Check the test before you blame the program, but finish the search. |
| [The missing row](EXPERIMENTS.md#the-missing-row) | **worked** The fault was found and fixed, with a test. | A test that fails once is a finding, not noise. |
| [Journeys in a real terminal](EXPERIMENTS.md#journeys-in-a-real-terminal) | **worked** On Linux. | Type faster than a person in tests; slow tests hide focus faults. |
| [One program: engine, screen and one install](EXPERIMENTS.md#one-program-engine-screen-and-one-install) | **worked** As a first try version. | Say clearly which fixes are not in a preview; ours still lacked many. |
| [Command line rules (clig.dev)](EXPERIMENTS.md#command-line-rules-cligdev) | **worked**  | Silence looks like a hang; say something in the first moment. |

### Phase 7: a bigger model, better checks and the bench

| Experiment | Verdict | Lesson |
|---|---|---|
| [LFM2.5 8B-A1B, first trial](EXPERIMENTS.md#lfm25-8b-a1b-first-trial) | **worked** For the format. Speed and quality are `inconclusive`. The planned ten tasks have no result in this part. | Do not rank a model by a run on an overloaded machine. |
| [Slow is not stuck](EXPERIMENTS.md#slow-is-not-stuck) | **failed** Then fixed. | A time limit must tell slow progress from no progress. |
| [Who writes the checks: 16/20 against 2/20](EXPERIMENTS.md#who-writes-the-checks-1620-against-220) | **worked** A very large effect. The two rounds were not a clean A/B test: they ran on different versions, and the fault settings of the round without checks are not recorded. | The quality of the check decides the result more than the model or the harness does. |
| [Tests written by the small model, step by step (design only)](EXPERIMENTS.md#tests-written-by-the-small-model-step-by-step-design-only) | **inconclusive** Not yet run. | A model that is wrong the same way every time passes all automatic filters; only a person or a known example catches that. |
| [`untildone bench`](EXPERIMENTS.md#untildone-bench) | **worked** Hiding the check is not a sandbox: a model that searches the disk can find it, and such runs are flagged. | Measure with hidden checks and show the range; ten runs cannot tell 8/10 from 10/10. |
| [First real bench with the 1.7B](EXPERIMENTS.md#first-real-bench-with-the-17b) | **mixed** The harness did what it promises; the visible checks were too loose. The rest of the run is after this part. | "Done" means "the check passed"; the bench shows how often that is not the same as right. |

### Phase 8: First real bench, merge of the Go version, and faults found by testing (2026-12-26)

| Experiment | Verdict | Lesson |
|---|---|---|
| [First real bench of a 1.7B model on 20 tasks](EXPERIMENTS.md#first-real-bench-of-a-17b-model-on-20-tasks) | **mixed** Finishing is solved on these tasks, being right is not. | "finished" and "right" are two different numbers; always report both, and report false "done" first. |
| [The model faked moved photos](EXPERIMENTS.md#the-model-faked-moved-photos) | **failed** A check on names let destroyed files pass. | a small model without a "move" action will rebuild a file by hand and lose its content. |
| [Move and copy tools, and "moved files must arrive unchanged"](EXPERIMENTS.md#move-and-copy-tools-and-moved-files-must-arrive-unchanged) | **worked** The case went from 0 of 5 to 5 of 5. The `mixed` case was used for tuning, so its 3/3 is no independent proof. | give the model the action the task needs, and offer it only then, so all other prompts stay the same. |
| ["Move X and add a line": the old text must stay (P111)](EXPERIMENTS.md#move-x-and-add-a-line-the-old-text-must-stay-p111) | **worked** After one full rewrite. Not tried with a real model. | a rule that reads sentences must be tested on fresh traps, not on the sentences it was written for. When in doubt it must demand nothing. |
| [Report of lost files (P112)](EXPERIMENTS.md#report-of-lost-files-p112) | **worked** It was tuned on this history, so it is no independent proof. | a safety net that works on every task is worth more than one more rule about one kind of step. |
| [Stop signals: who sent the signal?](EXPERIMENTS.md#stop-signals-who-sent-the-signal) | **mixed** It works, but the rule is a guess from the text of the command, because the system does not say who sent a signal. | protection against the model must not take control away from the person. Test both directions. |
| [Random runs with kills on the merged version](EXPERIMENTS.md#random-runs-with-kills-on-the-merged-version) | **worked**  | a random tester finds faults that no written test had seen; keep it running in CI. |
| [Hidden checks could fail by chance](EXPERIMENTS.md#hidden-checks-could-fail-by-chance) | **worked** The cause was found and fixed. | a right answer can be counted as wrong by the shell. Test the judge too. |
| [First full tests on a real Mac](EXPERIMENTS.md#first-full-tests-on-a-real-mac) | **worked** Most failures were GNU-only test commands, but five real faults came out. | checks that a user writes on Linux can mean something else on a Mac. GitHub often has no free Mac and cancels the job after 15 minutes: "cancelled" is not "failed". |
| [Two wrong causes for the same test failures](EXPERIMENTS.md#two-wrong-causes-for-the-same-test-failures) | **failed** As a first diagnosis; corrected by looking at all 8 together. | before you blame a slow machine, look for one cause that explains all failures. |
| [Breaking untildone on purpose (mutation test)](EXPERIMENTS.md#breaking-untildone-on-purpose-mutation-test) | **inconclusive** About a third was done. That the new tests catch the survivors is not proven. | about one third of the broken versions went unnoticed, so a green suite is weaker proof than it looks. 68 changes are still untried. |
| [LFM2.5 8B on the 20 tasks](EXPERIMENTS.md#lfm25-8b-on-the-20-tasks) | **mixed** It is as reliable as the 1.7B, and only slightly more often right (16 against 14). One run per task and different versions, so no ranking. | an 8B model does not make wrong "done" go away. It also had 4 of them. |
| [Two failures that untildone caused itself](EXPERIMENTS.md#two-failures-that-untildone-caused-itself) | **worked** Both causes were found and fixed with tests. | read the prompts of failed runs before you blame the model. |
| [Three models on one version (not finished)](EXPERIMENTS.md#three-models-on-one-version-not-finished) | **inconclusive** It was never completed. | do not read the README table as a fair race; the two columns come from two versions. |
| [The time limit did not hold while the worker crashed](EXPERIMENTS.md#the-time-limit-did-not-hold-while-the-worker-crashed) | **worked**  | a limit must be tested in the bad states, not only in a normal run. The same kind of fault came back later (see "The run limit did not hold during a check"). |
| [Weak-check warning by spoiling the result (P113)](EXPERIMENTS.md#weak-check-warning-by-spoiling-the-result-p113) | **worked** All 8 false "done" were warned about. The sample is small. A later review found that a kill during this test could, in a rare case, have emptied a user's file; that was fixed. | a check can be tested without knowing the right answer. No warning does not mean that the check is good. |

### Phase 9: The OCR app, built by an 8B model (2026-12-26 to 2026-12-27)

| Experiment | Verdict | Lesson |
|---|---|---|
| [OCR run 1: goal only, no checks](EXPERIMENTS.md#ocr-run-1-goal-only-no-checks) | **failed** The harness kept the model busy on a check that measured nothing. | a check that looks for words in the code is worse than none: it drives the model away from a right program. |
| [OCR run 2: checks that run the program](EXPERIMENTS.md#ocr-run-2-checks-that-run-the-program) | **failed** It was no longer stuck, but the app was worse. | faster is not better. A small model invents false test data, so the truth must come from the user's files. |
| [A hint about how the app is started (set aside)](EXPERIMENTS.md#a-hint-about-how-the-app-is-started-set-aside) | **inconclusive** It was never measured. | a rule that comes from one app and one model must wait until other tasks show that it helps. |
| [OCR run 3: tell the model why it failed](EXPERIMENTS.md#ocr-run-3-tell-the-model-why-it-failed) | **mixed** Facts helped at once; folder mode stayed unsolved after 30 tries. | the error says that something failed. The harness must add the machine fact that says why. |
| [OCR run 4: the hard step split in two](EXPERIMENTS.md#ocr-run-4-the-hard-step-split-in-two) | **worked** For the behaviour, with clear limits. Steps 1 to 4 came from an earlier run, so it is not one clean run. The app cleans every picture, which harms real scans. Two of the four tests that the 8B wrote test nothing. | for a small model, step size is where the ability comes from. One thing per step, with its own check. |
| [Fixes that came from the stuck folder step](EXPERIMENTS.md#fixes-that-came-from-the-stuck-folder-step) | **worked** All were fixed with tests. Outside suite: 271 of 272 passed, the one failure fixed afterwards. | a wrong question from the harness costs more time than a wrong answer from the model. |

### Phase 10: Six unseen apps, the root-cause study, and rules with switches (2026-12-27)

| Experiment | Verdict | Lesson |
|---|---|---|
| [Old version against new version on six unseen apps](EXPERIMENTS.md#old-version-against-new-version-on-six-unseen-apps) | **failed** The newer version was no better and took more than twice the time. | five rules had been added between two measurements, so nobody could say which one helped. Change one thing, then measure. |
| [Root-cause study of 13 recorded runs](EXPERIMENTS.md#root-cause-study-of-13-recorded-runs) | **worked** It showed that most wrong results were the fault of untildone, not of the model. | look at the first cause, not at the last error. Also work out what score an empty result gets. |
| [The rules that came out of the study](EXPERIMENTS.md#the-rules-that-came-out-of-the-study) | **worked** As code. The effect of only some of them was measured (next entries). | every new rule gets a switch, a test and the count of cases that it comes from. |
| [Asking the 8B whether a file is only read](EXPERIMENTS.md#asking-the-8b-whether-a-file-is-only-read) | **failed** The answer follows the wording of the question, not the task. | before you build a rule on a question to a small model, ask it with the opposite wording. |
| [Plan measurement: one rule left out at a time](EXPERIMENTS.md#plan-measurement-one-rule-left-out-at-a-time) | **mixed** `both-ways`, `honest-words` and `users-words` show a clear effect; `short-do` is mixed; `sound-plan` and `asked-plan` show no effect on these apps. | measure the stage that a rule touches; it takes minutes instead of hours. Change the seed between rounds, or the rounds add nothing. |
| [Plan measurement of `truth-stays` and `not-the-task`](EXPERIMENTS.md#plan-measurement-of-truth-stays-and-not-the-task) | **worked** The planned later rounds were stopped, so the arms have different sizes. | facts that the harness already has (which file is the task, which file is the expected answer) beat any question to the model. |
| [A rule for files that should only be read (rejected twice)](EXPERIMENTS.md#a-rule-for-files-that-should-only-be-read-rejected-twice) | **failed** It was dropped. | measure how often a problem still happens before you build a rule for it. |
| [Whole runs, all rules on against all rules off (stopped)](EXPERIMENTS.md#whole-runs-all-rules-on-against-all-rules-off-stopped) | **inconclusive** We set the numbers aside because the limit was too short for this CPU and the machine was not idle. | **the effect of the full rule set on finished apps with the 8B is still unknown.** Do not quote the plan numbers as proof for whole runs. |
| [Six bench tasks that change existing code (not run)](EXPERIMENTS.md#six-bench-tasks-that-change-existing-code-not-run) | **inconclusive**  | all correctness numbers in this document are about writing new small programs, not about editing code. |
| [Crash of the task list under random keys](EXPERIMENTS.md#crash-of-the-task-list-under-random-keys) | **worked**  | a rare crash needs a test that forces the state, not more random runs. |

### Phase 11: Plan mode, web search and queue order (2026-12-27)

| Experiment | Verdict | Lesson |
|---|---|---|
| [Queue reordering](EXPERIMENTS.md#queue-reordering) | **worked**  | choosing the next task and marking it as running must be one locked action. |
| [Web search without a key](EXPERIMENTS.md#web-search-without-a-key) | **mixed** DuckDuckGo failed here; the fallback works. | try the live service once before you make it the default. Search words for a code host must be few and plain. |
| [Plan mode v1 with a real 8B](EXPERIMENTS.md#plan-mode-v1-with-a-real-8b) | **mixed** The talk works end to end; the search added little for a simple problem. | a small model copies examples out of the prompt. Do not put a concrete name there. |
| [Naming the exact difference (`first-difference`)](EXPERIMENTS.md#naming-the-exact-difference-first-difference) | **worked** This is the clearest effect of a single rule in this part. | restart several copies of one stuck state to measure a rule. It is cheap and fair. Exact facts beat showing two blocks of text. |
| [Not asking the model for its theory (`no-theory`)](EXPERIMENTS.md#not-asking-the-model-for-its-theory-no-theory) | **inconclusive**  | a small model writes its next version to fit its own wrong theory. |

### Phase 12: Research, fresh drafts, and other models (2026-12-27)

| Experiment | Verdict | Lesson |
|---|---|---|
| [What papers and projects say about small models](EXPERIMENTS.md#what-papers-and-projects-say-about-small-models) | **mixed** Useful direction, unverified numbers. | mark leads from search summaries as unverified until you measure them yourself. |
| [Blind fresh drafts with the 8B (stopped early)](EXPERIMENTS.md#blind-fresh-drafts-with-the-8b-stopped-early) | **inconclusive** It was dropped when `frognano-4b` was tried. | whether the 8B is limited by the loop or by itself is still open. |
| [Prototype loop: one draft, one repair, then fresh again](EXPERIMENTS.md#prototype-loop-one-draft-one-repair-then-fresh-again) | **worked** It ended every time and showed a clear order of the models. | on these tasks about 4B is the floor for working programs. Smaller models still end cleanly, but with wrong results. |
| [Fresh drafts only, without repair](EXPERIMENTS.md#fresh-drafts-only-without-repair) | **inconclusive** Same score with one sample each. | the same two apps failed in both ways, so the missing part was the example, not the loop. |
| [Qwen3.5 4B and LFM2.5 8B through the same loop (not run)](EXPERIMENTS.md#qwen35-4b-and-lfm25-8b-through-the-same-loop-not-run) | **inconclusive**  | there is no measurement that compares `frognano-4b` with its base model or with the 8B on equal terms. |

### Phase 13: Speeding up `frognano-4b` (2026-12-27)

| Experiment | Verdict | Lesson |
|---|---|---|
| [Exact conversion of the dense model to a mixture of experts (MoE)](EXPERIMENTS.md#exact-conversion-of-the-dense-model-to-a-mixture-of-experts-moe) | **worked** It equals the dense model within numerical noise. | the output of such an MLP is a sum over neurons, so any split is exact as long as all parts are used. |
| [Using fewer experts](EXPERIMENTS.md#using-fewer-experts) | **failed** Even 6 of 8 experts, which saves 22% of the MLP, is worse than 4-bit quantization. | the conversion needs retraining afterwards. The papers that report success do that; it is untested here. |
| [Why the split loses so much](EXPERIMENTS.md#why-the-split-loses-so-much) | **failed** The router is close to its best; the structure is the problem. | for one token the important neurons are spread over all experts. Do not try to repair this with a better router. |
| [Speed of the MoE](EXPERIMENTS.md#speed-of-the-moe) | **failed** About 1.25× faster per token (single server runs gave 1.4 to 1.6×; about 1.7× is the limit in theory), but about five times slower per task, because the model no longer ends its turn. | measure time per finished task, not tokens per second. |
| [Quantization levels](EXPERIMENTS.md#quantization-levels) | **mixed** It changes quality a lot and speed very little on this CPU. | 4-bit changes the top choice on 13% of tokens for this model. Going below 4 bits gains nothing here. |
| [Speculative decoding: which way of drafting?](EXPERIMENTS.md#speculative-decoding-which-way-of-drafting) | **worked** For the own head: about 1.5× (1.3 to 1.9×). 67 to 96% of its drafts are accepted. The separate draft model helps only on edits and costs 1.4 GB more memory. N-gram lookup gains little. | use the model's own head with 3 drafted tokens. More drafted tokens help only when the output copies its input. |
| [Is the model with the draft head still the same model?](EXPERIMENTS.md#is-the-model-with-the-draft-head-still-the-same-model) | **mixed** It is not bit-identical on longer prompts. | "speculative decoding gives the same output" is not true for every model and runtime. Check it. |
| [Quality with the draft head](EXPERIMENTS.md#quality-with-the-draft-head) | **worked** No loss was seen; a small loss cannot be excluded at this sample size. | one sample per app decides nothing. When a small test looks bad, enlarge the sample before you draw a conclusion. |
| [Prefix reuse and four requests at once](EXPERIMENTS.md#prefix-reuse-and-four-requests-at-once) | **worked** The draft head adds nothing on top of four requests at once. | running requests side by side was the largest speed-up measured here, and the harness does not use it yet. |
| [Speculative decoding inside untildone](EXPERIMENTS.md#speculative-decoding-inside-untildone) | **worked** For writing speed. Whole runs gain much less, because about a quarter of a reply is waiting for the first token. | the next gain is in the wait for the first token, meaning shorter and more stable prompts. |
| [The owner's Mac (not measured)](EXPERIMENTS.md#the-owners-mac-not-measured) | **inconclusive**  | all speed numbers here are for 4 CPU cores without a GPU. |

### Phase 14: `frognano-4b` in the real harness, and the endless command (2026-12-27)

| Experiment | Verdict | Lesson |
|---|---|---|
| ["A step that makes one file begins with the file" (`straight-to-file`)](EXPERIMENTS.md#a-step-that-makes-one-file-begins-with-the-file-straight-to-file) | **inconclusive** It looks helpful, but 7 against 4 in 12 is within chance. Test suites also ran on the same cores during part of the "off" arm. | with 12 runs per arm, only a large effect can be seen. Keep the machine quiet for both arms. |
| [The model talked on inside a command (`short-action`)](EXPERIMENTS.md#the-model-talked-on-inside-a-command-short-action) | **worked** The cause was clear and closed with tests (306 outside tests passed, 2 skipped). | every field of a structured reply needs a size limit, not only the "thought". |
| [Two timing tests that failed on the Mac](EXPERIMENTS.md#two-timing-tests-that-failed-on-the-mac) | **worked** One was a test fault, one a program fault. | do not call a rare failure "flaky" before you know its cause. One of these two was real. |
| [Unattended run with the fix (12 runs)](EXPERIMENTS.md#unattended-run-with-the-fix-12-runs) | **mixed** It is reliable, but too often wrong while saying "done". | `columns` and `logstats` failed the same way every time. A failure that repeats has one cause, and it is worth finding. |

### Phase 15: Improvement loop towards release (2026-12-28, after the end of the record)

| Experiment | Verdict | Lesson |
|---|---|---|
| [Spaces at the end of a line (`exact-ends`)](EXPERIMENTS.md#spaces-at-the-end-of-a-line-exact-ends) | **worked** As a diagnosis. The effect is in "Twelve runs with both new rules". | a check that is kinder than the task creates false "done". |
| [The model typed the output of a program by hand (`typed-only`)](EXPERIMENTS.md#the-model-typed-the-output-of-a-program-by-hand-typed-only) | **worked** Our own rule had caused the fault. | a rule that helps on average can break one kind of step completely. Look at each app, not only at the total. |
| [Twelve runs with both new rules](EXPERIMENTS.md#twelve-runs-with-both-new-rules) | **mixed** False "done" fell from 6 to 2 and `logstats` is fixed. `columns` is now honest but still not solved. The total number of right apps is within chance. | a stricter check turns false "done" into "not done". That is progress in honesty, not in ability. It costs more time per run. |
| [Say the space at the end of the line in words](EXPERIMENTS.md#say-the-space-at-the-end-of-the-line-in-words) | **inconclusive** One success, and the first pass of `columns` in any whole run of the harness. | small signs in a diff are easy to miss for a small model. Say the difference in a sentence. |
| [The run limit did not hold during a check](EXPERIMENTS.md#the-run-limit-did-not-hold-during-a-check) | **worked** Fixed with a test. | every inner limit must also respect the outer one. |
| [Queue with a real model and three disturbances](EXPERIMENTS.md#queue-with-a-real-model-and-three-disturbances) | **worked** For recovery: no finished work was lost in any disturbance. It is not proof of a complete run, because `roman` never ended and we stopped the queue by hand. | the queue ran for about 40 minutes only. A night or a day of work with a real model is still not tested. |

### Phase 16: Blood as the only language the harness writes (2026-12-28)

| Experiment | Verdict | Lesson |
|---|---|---|
| [Blood, unchanged harness (stopped after three of six apps)](EXPERIMENTS.md#blood-unchanged-harness-stopped-after-three-of-six-apps) | **failed** 0 of 3. Stopped by hand: the cause was plain. |  |
| [Blood only: the harness knows the language, the model may write nothing else (`runs-blood`, `only-blood`)](EXPERIMENTS.md#blood-only-the-harness-knows-the-language-the-model-may-write-nothing-else-runs-blood-only-blood) | **failed** 0 of 3. |  |
| [Ask for the refused line alone, once (`mend-line`, first form)](EXPERIMENTS.md#ask-for-the-refused-line-alone-once-mend-line-first-form) | **failed** As built. A 4B model shown a line and the words "write `let` instead" gives the line back. |  |
| [One fresh draft, three briefings (probe outside the harness)](EXPERIMENTS.md#one-fresh-draft-three-briefings-probe-outside-the-harness) | **inconclusive** As a rate (one draft per briefing); as an observation it was clear: with a whole example the frame of the program is right, and what is left are Rust spellings the compiler names one by one. | an example program teaches the frame; it does not remove habits. Those the harness can write itself, from the compiler's own words. |
| [All Blood rules on (six apps)](EXPERIMENTS.md#all-blood-rules-on-six-apps) | **failed** 0 of 6 really right. The mechanism works: 9 to 15 turns in 10 minutes where there were 2 to 4, and the harness wrote the Rust spellings away by itself (4 times in the first four apps). 24 of 25 lines asked for came back changed. | test a check command the way the harness runs it. The contract test used plain `bash -c` and passed. |
| [Is more time enough? (30 minutes for one app)](EXPERIMENTS.md#is-more-time-enough-30-minutes-for-one-app) | **refuted** For this app: three times the time, the same wall. roman with 30 minutes was not run (stopped to measure the next rule). | the model does not find out how a function is called by trying. It has to be shown. |
| [Show how the library declares it (`looked-up`), six apps](EXPERIMENTS.md#show-how-the-library-declares-it-looked-up-six-apps) | **failed** 0 of 6 really right; no false "done" (logstats, which was one in the run before, now fails its check as it should). |  |
| [All eleven Blood rules, quiet machine, six apps](EXPERIMENTS.md#all-eleven-blood-rules-quiet-machine-six-apps) | **failed** 0 of 6 really right. One run ended by itself, with the honest exit code 4. | with the harness doing what a machine can do, a 4B model reaches a Blood program that is right in its main work, about one time in six, in ten minutes. It does not reach six of six, and it is far from Python. |
| [A grammar for the model server (llama.cpp GBNF)](EXPERIMENTS.md#a-grammar-for-the-model-server-llamacpp-gbnf) | **mixed** It works, and it is not worth building in now. What it removes is what the rule `as-told` already writes for the model without a turn (30 times in 25 runs: `let mut` 21, `as` 3, `.push_str` 3, `&` 2, `::` 1). The refusals that cost the time are knowledge: 49 of 88. A grammar of tokens holds no knowledge of types or of the library. |  |
| [More of what the compiler says is written (`as-told` wider, `passed-on`), six apps](EXPERIMENTS.md#more-of-what-the-compiler-says-is-written-as-told-wider-passed-on-six-apps) | **failed** 0 of 6 really right, as before. The conversions do their work and the result does not move. | converting is worth doing and is not enough. It takes away the refusals that have one answer. The ones that are left need knowledge of the language, which is training, or a faster machine that gives the model more tries in ten minutes. |
| [Blood against Python, same model, same six apps](EXPERIMENTS.md#blood-against-python-same-model-same-six-apps) | **refuted** For a 4B model: writing Blood only does not do better than Python. 0 of 31 finished Blood runs are really right, against 5 of 12 in Python. The model knows Python from training and does not know Blood. |  |

### Phase 17: Preparing to teach the model Blood (2026-12-28)

| Experiment | Verdict | Lesson |
|---|---|---|
| [Training data for Blood, and the scripts for a Mac (prepared, not run)](EXPERIMENTS.md#training-data-for-blood-and-the-scripts-for-a-mac-prepared-not-run) | **inconclusive** The data is made and checked, the training has not run, so nothing is known about its effect. | make the judge before the training: the bench tasks were taken out of the data first, and the baseline on the Mac comes before the first training step. |
| [What Blood is: the repository and the language, tried feature by feature](EXPERIMENTS.md#what-blood-is-the-repository-and-the-language-tried-feature-by-feature) | **mixed** What a harness needs exists on Linux x86-64; the language is pre-alpha, breaks syntax in most releases, and one machine cannot build for all platforms as Go does. | the two questions are separate: a Go harness can make a model write Blood, because it only calls the `blood` program. |
| [The base on the owner's Mac mini: two faults, both in the tests (2026-12-29)](EXPERIMENTS.md#the-base-on-the-owners-mac-mini-two-faults-both-in-the-tests-2026-12-29) | **worked** The program itself had no fault here. | where Blood is installed, Python programs are refused. The Python bench (`bench/cases-apps`) must run with Blood off the PATH. |

### Phase 18: one Blood task at a time on the Mac, with Flint 1.1 (from 2026-12-29)

| Experiment | Verdict | Lesson |
|---|---|---|
| [Flint 1.1 as shipped, on Ollama, one Python app (stopped)](EXPERIMENTS.md#flint-11-as-shipped-on-ollama-one-python-app-stopped) | **failed** Ollama does not pass "no thinking" on to this model, so the harness paid for thinking and threw it away. | before a model is measured, send one request with thinking off and look whether it thinks. |
| [A switch for thinking (`--think on`), and a limit that threw away whole replies](EXPERIMENTS.md#a-switch-for-thinking---think-on-and-a-limit-that-threw-away-whole-replies) | **mixed** The switch works; its first limit was wrong, because 4,000 tokens, a common limit of servers, are about 16,000 characters. | a limit of the harness must not stand where servers have theirs. |
| [roman with Flint 1.1, run 1: thinking about the questions, and a loop nobody saw](EXPERIMENTS.md#roman-with-flint-11-run-1-thinking-about-the-questions-and-a-loop-nobody-saw) | **failed** Not for lack of knowledge of the language: the model hardly got to write. | whatever stands between the model and the harness must stream, or the limits of the harness see nothing. |
| [roman with Flint 1.1, run 2: fast, and after a check that nothing can pass (stopped)](EXPERIMENTS.md#roman-with-flint-11-run-2-fast-and-after-a-check-that-nothing-can-pass-stopped) | **mixed** Much faster to its first action; no step finished. Without thinking the model proposed worse checks than in run 1 (one of each: this may be chance). | a bad check does harm at once, long before it is dropped after a third of the effort. |
| [roman with Flint 1.1, run 3: what is in the way of the model (stopped)](EXPERIMENTS.md#roman-with-flint-11-run-3-what-is-in-the-way-of-the-model-stopped) | **failed** And worked as a diagnosis: three of the four causes were faults of the harness. | before a model is called too weak, send its failed requests again in another form. |
| [roman with Flint 1.1, runs 4 to 6: passed, one rule more each time](EXPERIMENTS.md#roman-with-flint-11-runs-4-to-6-passed-one-rule-more-each-time) | **worked** For `write-quietly`. Not shown for the others: they did nothing in these runs. They stay for now for their cause, and are first in line when rules are taken out. | what helped most asks less of the model: it thinks when it chooses, and not while it writes out. |
| [Six Blood tasks with Flint 1.1, one run each: 3 of 6, and two programs that had never started](EXPERIMENTS.md#six-blood-tasks-with-flint-11-one-run-each-3-of-6-and-two-programs-that-had-never-started) | **mixed** 3 of 6 with a model that had 0 finished steps in the morning, and 2 of the 3 failures with a weak "done". | a check of the compiler is not a check that the program starts. Try the least proof on a program that is wrong. |
| [Which of two example files goes in? A quick answer is a guess](EXPERIMENTS.md#which-of-two-example-files-goes-in-a-quick-answer-is-a-guess) | **worked** For the short thought. | a question that decides the check of a whole run is worth five seconds of thought; and six answers are no measurement. |
| [csvjson with Flint 1.1, runs 3 to 5: right on the example, not yet passed, and two runs that spoiled each other](EXPERIMENTS.md#csvjson-with-flint-11-runs-3-to-5-right-on-the-example-not-yet-passed-and-two-runs-that-spoiled-each-other) | **inconclusive**  | look whether a process is gone after stopping it, and count the requests at the server against those of the run. |
| [csvjson with Flint 1.1, run 6: a mistake that was named, and not repaired](EXPERIMENTS.md#csvjson-with-flint-11-run-6-a-mistake-that-was-named-and-not-repaired) | **failed**  | before a new rule is written, look whether an old one was meant to do it and did not see the case. |
| [What do the endings of 14 runs say, and are they true?](EXPERIMENTS.md#what-do-the-endings-of-14-runs-say-and-are-they-true) | **mixed** A yes or a no was always true; the third ending was called "done" like the first. | small numbers, one model, one language. |
| [rework: giving a failed result back with words (csvjson, four tries)](EXPERIMENTS.md#rework-giving-a-failed-result-back-with-words-csvjson-four-tries) | **mixed** The words are followed now, the check still fails. | telling a model something helps only if the harness lets it do that. |
| [Six Blood tasks with Flint, round 2: with the first batch of fixes](EXPERIMENTS.md#six-blood-tasks-with-flint-round-2-with-the-first-batch-of-fixes) | **failed**  | One run per case moves by two either way. The journals say more than the count. |
| [The room of a thought was added to questions that have none](EXPERIMENTS.md#the-room-of-a-thought-was-added-to-questions-that-have-none) | **worked**  | A rule that made room for one kind of question applied to all. Look at what was sent, not at what was meant. |
| [Six Blood tasks with Flint, round 3: that limit alone](EXPERIMENTS.md#six-blood-tasks-with-flint-round-3-that-limit-alone) | **mixed**  | The time came back; what it is spent on is now decided by the checks. |
| [Right checks were refused, and a hole in the ones that were taken](EXPERIMENTS.md#right-checks-were-refused-and-a-hole-in-the-ones-that-were-taken) | **worked**  | Before a check is accepted that was refused, look for what else it would let through. |
| [Which file goes in is read from the task](EXPERIMENTS.md#which-file-goes-in-is-read-from-the-task) | **mixed**  | Do not look for better words for a question whose answer stands in the text. |
| [Finished work that went on, and a check that was never heard](EXPERIMENTS.md#finished-work-that-went-on-and-a-check-that-was-never-heard) | **worked**  | That a check fails is no news about the check as long as the program does not compile. |
| [`--rework N`: what did not end well is taken up again](EXPERIMENTS.md#--rework-n-what-did-not-end-well-is-taken-up-again) | **inconclusive**  | More rounds do not help against a fault of the harness: with the wrong hint for a byte all of them would have failed alike. |
| [Six Blood tasks with Flint, round 4: right checks, kept examples and `--rework 2`](EXPERIMENTS.md#six-blood-tasks-with-flint-round-4-right-checks-kept-examples-and---rework-2) | **mixed**  | One run per case is a sign, no proof: round 1 had three as well. |
| [What a type of the library is made of](EXPERIMENTS.md#what-a-type-of-the-library-is-made-of) | **worked**  | "There is no such method" is half an answer. The other half is what there is. |
| [Six Blood tasks with Flint, round 5: library types shown, saved output compared](EXPERIMENTS.md#six-blood-tasks-with-flint-round-5-library-types-shown-saved-output-compared) | **mixed**  | A fixed limit that is fine for hours is half of a short run. shown-type is not proven in a whole run: twins got past `.is_dir` and failed on other errors. |
| [Six Blood tasks with Flint, round 6: thinking closed at 2,000 tokens](EXPERIMENTS.md#six-blood-tasks-with-flint-round-6-thinking-closed-at-2000-tokens) | **inconclusive**  | With one run per case, the rounds differ by which cases pass more than by what was changed: 3, 2 and 2 of 6 in rounds 4 to 6. The next question is whether ten minutes are enough at all. |
| [One hour instead of ten minutes for columns, mdhtml and twins](EXPERIMENTS.md#one-hour-instead-of-ten-minutes-for-columns-mdhtml-and-twins) | **mixed**  | The same task passes in a minute or not in ten. One run per case measures luck as much as the harness. |
| [Three runs of each Blood task with one version (Flint 1.1)](EXPERIMENTS.md#three-runs-of-each-blood-task-with-one-version-flint-11) | **mixed**  | The verdict can be relied on more than the work. `twins` fails at the language: all three last programs were refused by the Blood compiler, so its check never judged a program there. |
| [Another check that was the same check (`twins`)](EXPERIMENTS.md#another-check-that-was-the-same-check-twins) | **failed**  | What the prompt asks for must also be enforced by the harness, and a promise in SPEC.md needs a test in which the model does not do as it is told. |
| [Thinking closed at 4,000 tokens instead of 2,000 (Flint 1.1)](EXPERIMENTS.md#thinking-closed-at-4000-tokens-instead-of-2000-flint-11) | **inconclusive**  | A longer thought does not repair what the harness asks wrongly. |
| [A right program that could not pass (`roman`)](EXPERIMENTS.md#a-right-program-that-could-not-pass-roman) | **worked**  | The earlier reading of these runs was wrong. `blood failure: std.Malformed` stood in the output and was counted as the cause, 21 times; it was the program refusing `abc`, as it should. Read the last command that failed, not the most striking line. |
| [Where a Blood program stopped (`twins`)](EXPERIMENTS.md#where-a-blood-program-stopped-twins) | **worked**  | Four Go tests that need the real Blood had been skipped everywhere, because the tests take Blood out of the PATH. One of them had been reported as proof. They run now, and pass. A skipped test must be looked at like a failed one. |
| [Three runs each of `roman` and `twins` with `later-tests` and `where-it-stopped` (Flint 1.1)](EXPERIMENTS.md#three-runs-each-of-roman-and-twins-with-later-tests-and-where-it-stopped-flint-11) | **mixed**  | `twins` had a check that no right program passes; nothing that is said about the program can help then. |
| [Who writes the check: the model or the harness (Flint 1.1)](EXPERIMENTS.md#who-writes-the-check-the-model-or-the-harness-flint-11) | **worked**  | Ask the model for what it knows (what must come out), and let a program write the command. |
| [`twins` with a check that can be passed (Flint 1.1)](EXPERIMENTS.md#twins-with-a-check-that-can-be-passed-flint-11) | **mixed**  | A right check does not write the program, but now the failure is the model's, and the report says what is really wrong. |
| [Refusing a page of the guide that was read before (not built)](EXPERIMENTS.md#refusing-a-page-of-the-guide-that-was-read-before-not-built) | **failed**  | Count what a rule would have caught in recorded runs before writing it. "80 pages opened again" sounded like waste, and nearly all of it was a new conversation reading for the first time. |
| [The other four tasks, three runs each, and all 18 together (Flint 1.1)](EXPERIMENTS.md#the-other-four-tasks-three-runs-each-and-all-18-together-flint-11) | **failed**  | The verdict became clearer and stayed true; the share of finished work did not move. What failed was near: one `columns` program pads on the wrong side, one `mdhtml` program counts a line twice and leaves out bold. Runs end with a right idea and no time. |
| [A check that wants the file of the next step (Flint 1.1)](EXPERIMENTS.md#a-check-that-wants-the-file-of-the-next-step-flint-11) | **inconclusive**  | `later-tests` was written for tests because that was the case at hand. The cause was wider: a check must not need the work of a later step. |
| [Why the other versions of a file are lost (Flint 1.1, from the records)](EXPERIMENTS.md#why-the-other-versions-of-a-file-are-lost-flint-11-from-the-records) | **inconclusive**  | Look at what a loop throws away. The versions were counted in each report ("30 other versions of a file tried") and nobody asked how many had been able to start. |
| [`logstats` with a check that does not want the next step's file (Flint 1.1)](EXPERIMENTS.md#logstats-with-a-check-that-does-not-want-the-next-steps-file-flint-11) | **mixed**  | A check that a right program can pass is not yet one that a wrong program fails. |
| [Other versions repaired before they are judged: `columns` and `mdhtml` (Flint 1.1)](EXPERIMENTS.md#other-versions-repaired-before-they-are-judged-columns-and-mdhtml-flint-11) | **worked**  | Six runs are few, and half of them would have passed anyway. What counts more is that each of the three that needed other versions went on from one that would have been thrown away before. |
| [The six Blood tasks, three runs each, on one version (Flint 1.1, `a449f3b`)](EXPERIMENTS.md#the-six-blood-tasks-three-runs-each-on-one-version-flint-11-a449f3b) | **mixed**  | A hidden check may only ask for what the task says or shows; otherwise it measures the check. A kept "best version" that does not compile is a poor start for `rework`. |
| [A text given as bytes: `write_out(out.as_bytes())` (Flint 1.1, from the records)](EXPERIMENTS.md#a-text-given-as-bytes-write_outoutas_bytes-flint-11-from-the-records) | **worked**  | Alone, before the other repairs, the same change let 1 of 11 programs start: a repair is measured inside the chain it belongs to. Forcing the syntax with a grammar would reach 9% of the refusals. |
| [little-coder with the same model on the same tasks (stopped)](EXPERIMENTS.md#little-coder-with-the-same-model-on-the-same-tasks-stopped) | **inconclusive**  | Before another harness is measured, look for what it can read on the disk. A model that searches the whole disk finds the answers. |
| [Two new apps and the six tasks, one run each, with `text-is-bytes`](EXPERIMENTS.md#two-new-apps-and-the-six-tasks-one-run-each-with-text-is-bytes) | **mixed** The old tasks went better, the new ones showed two faults of the harness | On the tasks that it was tuned on, the harness had told the truth in 18 of 18 runs. The first two new ones showed a false `FAILED` and an impossible check. New tasks tell more than more runs. |
| [Which check does the model choose for 50 new tasks?](EXPERIMENTS.md#which-check-does-the-model-choose-for-50-new-tasks) | **worked**  | A scripted model says yes to a question that no real one can answer. Each new question is tried with the real model before anything else is built on it: 50 tasks take six minutes when nothing is worked on. |
| [The finished program, used once more](EXPERIMENTS.md#the-finished-program-used-once-more) | **worked**  | Blood's own tests with random input show codes to repeat them and not the text that went in; variations of the person's own example can be read. |
| [A false SUCCESS: the answer of the example typed into the program](EXPERIMENTS.md#a-false-success-the-answer-of-the-example-typed-into-the-program) | **failed** The worst kind of result, a false `SUCCESS` | One example proves only that example. A stronger check makes a stuck model look for a way round it, so each new check needs the question: what is the cheapest program that passes this? |
| [Calls of other languages, written as Blood does](EXPERIMENTS.md#calls-of-other-languages-written-as-blood-does) | **worked**  | Two replays said "all pass" before this one: nothing had been compiled, because the Go tests hide the compiler. A result of 100% on both sides is a broken measurement until shown otherwise. |
| [All 50 star apps in one round, in Blood](EXPERIMENTS.md#all-50-star-apps-in-one-round-in-blood) | **failed** The bar is 40 | The reports of failure were true. The successes were not always. |
| [Second inputs made by the harness, to catch a false SUCCESS](EXPERIMENTS.md#second-inputs-made-by-the-harness-to-catch-a-false-success) | **failed**  | The answers are easy for the model. Good inputs that the description allows are the hard part. |
| [Rework of the 17 failed Blood apps](EXPERIMENTS.md#rework-of-the-17-failed-blood-apps) | **mixed**  | More time does not help a model that does not know the language. |
| [Is it the task or the language?](EXPERIMENTS.md#is-it-the-task-or-the-language) | **worked**  | Ask this first. Weeks of rules for refusals treated the symptom. |
| [Its own Python program as an example for Blood](EXPERIMENTS.md#its-own-python-program-as-an-example-for-blood) | **mixed**  | A right program in another language helps more than any text about the language, and is still not enough. |
| [A short sheet about the kind of value that the error names](EXPERIMENTS.md#a-short-sheet-about-the-kind-of-value-that-the-error-names) | **mixed** A small gain | A page beside the question does not beat a habit from other languages. "Gone" counts a line that compiles, also when it does the wrong thing. |
| [One "neither" threw the example away](EXPERIMENTS.md#one-neither-threw-the-example-away) | **worked**  | An answer that throws the best check away needs a second question. |
| [All 50 star apps in Python, three rounds](EXPERIMENTS.md#all-50-star-apps-in-python-three-rounds) | **worked**  | These are small apps in one file; no project with several parts was tried. |
| [Two kernel panics from left-over programs](EXPERIMENTS.md#two-kernel-panics-from-left-over-programs) | **failed** A fault of our scripts, not of untildone | Code of a model runs only with a limit on time and memory for everything it starts. |
