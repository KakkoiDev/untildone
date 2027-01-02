# What worked and what failed

A summary, as of 2026-12-31, with the first three days of January added at the end of each part ([HANDOFF.md](HANDOFF.md) has them in detail). Each line can be looked up with its setup and numbers in [EXPERIMENTS.md](EXPERIMENTS.md); [LEDGER.md](LEDGER.md) lists all of
them: 127 worked, 70 failed, 57 were mixed and 31 settled nothing. **The goal: untildone finishes the task and hands over working software, or
says truly that it did not, and why.**

## Where we are

| Work | Model | Result |
|---|---|---|
| 50 small apps in one file, Python | Flint 1.1 | **works: 48 to 50 of 50** in each of three rounds, about 20 minutes a round |
| The same 50 in Blood | Flint 1.1 | not good enough: 28 of 50; the bar is 40 |
| Six harder tasks in Blood, three runs each | Flint 1.1 | 12 of 18, all 18 reports true, counted without a line that the task never asked for |
| Programs of several files, Python | Flint 1.1 | December: `shop` works (once, 49 s); `library` and `site` not yet; `lang` failed three times. **3 January: `site`, `shop` and `lang` right from zero in 6 to 9 steps and said so; `library` right as its task says it, and said so for the first time** |
| A short project of four steps, from zero | Flint 1.1 | 12 to 30 minutes on 2 January, about 3 on 3 January, right each time: the model is asked for a thought only when it is stuck |
| The same without untildone | Flint 1.1 | 0 of 6, four of them cut off by our limit |
| Programs in Blood | FrogNano, 4B | 0 of 31 |

## What worked

- **A run ends by itself.** It survives killed workers, frozen servers and full disks. This is the oldest promise, and it holds.
- **The report is true.** `SUCCESS`, `UNPROVEN` or `FAILED`, with the reason. Four false `SUCCESS` for the library project, a program of several files.
- **Python instead of Blood** for Flint: from 28 to about 49 of 50, and 14 times faster ([PYTHON-OR-BLOOD.md](PYTHON-OR-BLOOD.md)).
- **What the person has said is the check.** An example with its output beats every check that a model thinks up.
- **Closing the thought at 2,000 tokens**: 71% less thinking, as many right answers ([DOUBT.md](DOUBT.md)).
- **No search of the whole disk.** Two of them had taken half of a run.
- **An agreement on the parts before they are written.** Since the real function lines are in it, the files call each other rightly.
- **Errors said as a compiler says them**: what is not there, on which line, and what is there instead.
- **The error that a program hides.** With it `lang` had two of three examples right after 19 minutes. Before, none in 23. One run each.
- **Trying each rule of the task** once the example is right. It found two real mistakes in `library` that would have been a false `SUCCESS`.

- **Forty agents looking for bugs**, each at one part and with a test for each repair: about 200 commits, at least a dozen of them against a false `SUCCESS`.
- **Closing the thought at 1,000 tokens** (January): half the cost of a useful action against 2,000, and as many right.
- **Asking for a thought only when the work does not get on, and again after a miss** (January): thinking fell from 80 % of what the model wrote to 37 %, and a project of four steps from 12 to 30 minutes to about 3.
- **Small steps, each with its own example** (January): three of four bigger projects were built right from zero.
- **Reviewers that know nothing of the history**: three of them found at least five kinds of false `SUCCESS` and two mistakes of our own from the same week.

## What failed, and what we learned

| What failed | Lesson |
|---|---|
| Blood with a model that does not know it. Guides, sheets and more time helped little | More text does not replace training |
| One example as the only proof: programs with the answer typed in, or with rules broken that the example does not reach | An example proves what it shows, no more |
| Checks that the model makes up: some that no program could pass | Read first what the person said. A test asks for one thing |
| A test that contradicted itself: 9 minutes of reading and no change | One wrong demand spoils the right one before it |
| Letting the model look for as long as it likes: after 7 turns without a change none ever came | After 6 it is only offered to write |
| Allowing it to write only its own file, then only the files of its program: the repair was impossible, or its debug script overwrote the tokenizer | A limit on writing needs a place for trying things out |
| Showing 30,000 characters of examples and not the program that was to be repaired | Look at what the model is shown before you ask why it does not see the mistake |
| Second inputs made up to catch a false `SUCCESS`: caught 1 of 4, and blamed right programs | Good inputs that the task allows are the hard part |
| Asking Flint to be concise: two answers fewer right, for 15% less thinking | Do not ask for less thinking; close it |
| `rework` on Blood apps: 3 of 17 repaired, one became a false `SUCCESS` | More time does not help a model that does not know the language |
| Twenty prompts that tell Flint to think short or to be sure, and a talk with it about its doubt (January) | A model copies the shape of its own turns and ignores what it is told about thinking |
| A bonus on the token that ends a thought: thoughts of 20 tokens, a wrong program, twice the time (January) | Shorter is not the aim. A hard step needs its 300 to 900 tokens |
| The thought moved to where the file is written; the first words of the thought written for the model; a penalty on repetition; only writing tools after a thought (January) | Each was worse than leaving the thought alone. What helps is to ask for fewer thoughts |
| The direction from doubt to decision taken out of the weights: thoughts 62 % shorter, the project no better | The long thoughts are programs and sums worked out in the head, not doubt |

## What we did wrong ourselves

- **Two kernel panics** of the owner's Mac. Our own scripts left programs of the model running, with up to 96 GB each. They now run with a limit.
- **Hidden checks that asked for more than the task did**, such as a quoted comma. The owner said "who cares", and was right.
- **Fixing small things too long** before a program of several files was tried at all.
- **The setting against doubt was promised on 2026-12-28 and not built.** Nor did we look at first what agentbench had already measured about it.
- **Many results are from one run.** One run says little. Where it matters, this page says so.
- **Several rules went into one version of the bigger projects**, so nobody can say which of them helped.
- **A test of ours reached the Ollama server of the owner** and made it load a 40B model; the model server of the bench broke in the same minute. A test that names no server now gets a dead address.
- **Two of the repairs made something worse**, one of them a false `SUCCESS`. Older tests caught both before they were used.
- **Rules went from 76 to 263 in four days** (January), most with one run behind them. They are sorted into 13 groups now; half of the groups are measured.
- **A push made the branch red on GitHub** (January): the recorded scenes lacked a line of a request that had changed. Repaired in the next commit.
- **Examples that were shown to the model were about the same things as the test project** (January). Three pairs of runs had to be thrown away.

## Tried and put aside

- **little-coder**, another harness for small models: 0 of 4 on tasks that untildone had been tuned on. It says little about either.
- **A type checker for Python** (mypy): found nothing more than ours, and had five complaints about a program that works.
- **Rewriting untildone in Blood**: only after a successful test with Blood, and there is none.

## What comes next

As of 3 January 2027; the order with its commands is in [HANDOFF.md](HANDOFF.md), section 7.

1. The branch `fable-loop` is tested, repaired and merged; the merged version is tried with Flint.
2. Fewer thoughts while the rules of the task are tried: 50 of the 60 minutes of the library went there. Then a night with a queue without a false `SUCCESS`.
3. The thinking: two short fields in the answer in place of a thought, a limit that halves after it was hit, a warmer thought. One at a time.
4. The 50 small apps once more on the version to be released, then the four projects that were never run.
5. A finished program packed into one file. FrogNano: faster, then trained on Blood (Akaeru).
