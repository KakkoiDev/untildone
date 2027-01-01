# What worked and what failed

A summary, as of 2026-12-31. Each line can be looked up with its setup and numbers in [EXPERIMENTS.md](EXPERIMENTS.md); [LEDGER.md](LEDGER.md) lists all of
them: 90 worked, 54 failed, 47 were mixed and 29 settled nothing. **The goal: untildone finishes the task and hands over working software, or
says truly that it did not, and why.**

## Where we are

| Work | Model | Result |
|---|---|---|
| 50 small apps in one file, Python | Flint 1.1 | **works: 48 to 50 of 50** in each of three rounds, about 20 minutes a round |
| The same 50 in Blood | Flint 1.1 | not good enough: 28 of 50; the bar is 40 |
| Six harder tasks in Blood, three runs each | Flint 1.1 | 12 of 18, all 18 reports true, counted without a line that the task never asked for |
| Programs of several files, Python | Flint 1.1 | **the open problem**: `shop` works (once, 49 s); `library` and `site` not yet; `lang` failed three times |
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

## What we did wrong ourselves

- **Two kernel panics** of the owner's Mac. Our own scripts left programs of the model running, with up to 96 GB each. They now run with a limit.
- **Hidden checks that asked for more than the task did**, such as a quoted comma. The owner said "who cares", and was right.
- **Fixing small things too long** before a program of several files was tried at all.
- **The setting against doubt was promised on 2026-12-28 and not built.** Nor did we look at first what agentbench had already measured about it.
- **Many results are from one run.** One run says little. Where it matters, this page says so.
- **Several rules went into one version of the bigger projects**, so nobody can say which of them helped.
- **A test of ours reached the Ollama server of the owner** and made it load a 40B model; the model server of the bench broke in the same minute. A test that names no server now gets a dead address.
- **Two of the repairs made something worse**, one of them a false `SUCCESS`. Older tests caught both before they were used.

## Tried and put aside

- **little-coder**, another harness for small models: 0 of 4 on tasks that untildone had been tuned on. It says little about either.
- **A type checker for Python** (mypy): found nothing more than ours, and had five complaints about a program that works.
- **Rewriting untildone in Blood**: only after a successful test with Blood, and there is none.

## What comes next

1. Programs of several files finish: `lang`, `library`, `shop`, `site`. Then four others that were never run, to see whether the fixes hold.
2. The setting against doubt for Flint, kept only if more work gets finished with it.
3. A finished program packed into one file.
4. FrogNano: faster, then trained on Blood (Akaeru).
