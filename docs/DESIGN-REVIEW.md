# Design review of untildone by a fresh reader

1 January 2027. Method: Elephant-Goldfish, one reviewer, documents first, code second, history last. "Shown" means that I ran it with a scripted fake model; "read" means that I saw it in the code. No real model was used.

Reviewed was commit `602fdd0`. Nothing in here is decided by being written down: what is done about it stands in ROADMAP.md.

## Verdict

**Sound with reservations.** The basic design is right: a program that is not a model decides when work is done, and the work survives crashes. I would not rebuild it. Two things hold it back: `SUCCESS` is still said when only the model vouches for the result, and nobody can say which of the many rules carry the system.

## What is good and should stay

1. **The model never decides that it is finished.** A command does, and all checks run again at the end.
2. **Two processes and one state file.** One works, one watches. The watcher has no task logic, so little in it can fail.
3. **The person's example beats everything else.** It is protected from the model, run five more times, and tried with other input.
4. **Three verdicts, not two.** `UNPROVEN` is an honest word that most tools lack.
5. **The report says what was tested**, and the files hold every prompt and reply.
6. **Every promise has a test**: 284 of 287 from the outside, the other three from the inside.

## Findings

### Blocker (before a release)

**1. `SUCCESS` when the model is the only witness.** Shown: the task asks for a median, and the program prints the average. The model's own test, "1 2 3 gives 2", fits both. Result: `SUCCESS: every check passes`, exit 0. Further down stands "the model thought this up", but the first line does not say so.
It gets worse with `untildone draft`. The model writes the test into TASK.md, `run` takes it for the person's, and that remark disappears too (shown).
- *For a user:* the worst result by your own measure, in the easiest way to use the tool: a goal without an example.
- *Do:* keep `SUCCESS` for work that something from the person proves: an example, a test, a check, or a confirmation in `plan`. Otherwise say `UNPROVEN: only the model's own test passes`. Let `draft` mark its checks as the model's.
- *Price:* more right programs will be called `UNPROVEN`. Count them in your saved runs first. Your 50 apps should hardly change: in one round all 50 checks compared with an example.
- *Size:* small to medium.

### Major

**2. The best search for mistakes is skipped in silence.** Trying each rule of the task found real mistakes in `library`. It runs only with a context of 16,384 tokens, and only when all programs together have at most about 19,000 characters. Shown: with 8,192 tokens, or with 25 KB of other code in the project, no rule is tried and the report does not say so. So it is missing on small machines and in bigger projects. *Do:* always write "the rules of the task were not tried, because ..."; then try large projects file by file. *Size:* small for the line, medium for the rest.

**3. The first line leaves out what the run itself saw.** Shown: the task says "an empty file prints `none`", the program crashes on an empty file, the report lists the crash, and the first line says `SUCCESS: every check passes`. Also shown: a check that passes even when the program is an empty file ends as `SUCCESS`, with `WEAK CHECK` below. *Do:* name crashes in the first line. Make "passes with an empty program" `UNPROVEN`. *Size:* small.

**4. The model's commands see the keys set in your terminal, and can write in your home folder.** Only untildone's own key is hidden from them. Shown: a made-up `GITHUB_TOKEN` went into the prompt and into the transcript, and a command overwrote a file in the home folder. The report did not mention it. The README warns that there is no sandbox; a person without technical knowledge cannot act on that. *Do:* give commands a short list of harmless variables. Then limit writing to the project folder where the system offers it, switched on by default. *Size:* small, then medium.

**5. 125 rules, almost none measured alone.** (I was told about 190; the list has 125.) Your notes say that only one was measured alone on whole runs, without a clear result; "all on against all off" was never completed. They also record two rules that were right alone and wrong together. Most rules live in one package of 13,800 lines, where one object has about 280 functions and a step has 60 remembered values. *For a user:* each repair can break something far away. *Do:* steps 4 and 5 below. *Size:* medium to measure, large to tidy.

**6. The target has moved, and the principles have not.** The principle is: models of 0.8B to 8B on slow machines. The release model is Flint, 40B, on a 32 GB Mac. The 4B model got 5 of 12 in Python. Notes in the worker mention a 40B model 74 times and a 4B model 15 times. **This questions a principle, so it is yours to decide:** either name two targets, each with its own measured number, or change the sentence. *Size:* small to decide, large to live up to.

**7. Honesty depends on the language of the task.** Shown: the same task with the same wrong program is `UNPROVEN` in English and `SUCCESS` in Japanese, because the files count as "an example" only when the English word stands there. Steps do understand Japanese. *Do:* when two files of the person belong together by name and nothing compares them, say `UNPROVEN` in any language. *Size:* small.

### Minor

**8. A program that kills itself hard passes the person's test** (`os._exit(0)` while it is imported; shown). The ordinary form is caught. Probably rare (not verified). *Small.*

**9. "Ends by itself" has no number.** Without `--hours` and without a model server, it waits for ever, and says so (seen for 40 seconds, and read). By my calculation one step can take up to 270 tries; at a minute each that is 4.5 hours. *Do:* say so at the start, and suggest a limit. *Small.*

**10. The contract has become a diary.** Number P253 is there twice. The explanation of exit code 4 is out of date. About 20 promises are for one programming language. The guide for agents says in one place that options are remembered and in another that they are not. *Medium.*

## Is it over-engineered?

**Yes in the middle, no at the edges.** Watching, saving, protecting and reporting are large because the promise is large. The excess is in helping the model write and in making up tests afterwards. The tests it makes up cannot prove anything, only raise doubt. They have found real mistakes, so keep them, but as one closed part.

**Too little was built in three places:** who vouches for a check, protection of the computer, and a plain first line.

The simplest system with the same promises: watcher, steps with checks, short attempts, best version kept, files protected, one final judge. The rules are helpers around it, and should look like that.

## Recommended order

1. `SUCCESS` only with proof from the person; `draft` marks its checks (1).
2. One place that decides the verdict and the first line, with crashes, empty programs and skipped searches in it (2, 3, 7).
3. Hide the person's keys from commands (4, first half).
4. Count from saved runs how often each rule acted. Then run the 50 apps with everything on and with only the core.
5. Sort the rules into core, helpers, Blood and trial; switch off what shows no use.
6. Decide the target models (6), and measure one small one in the same round.
7. Limit writing to the project folder (4, second half), then release.

**What I would not do:** rewrite it in another language, split the worker before step 4, add rules for single failures, build the web front end, or measure 125 rules one by one.

## What could be taken away without loss

| What | How to prove it |
|---|---|
| Blood, out of the normal program into a switchable part: about 19 rules and 20 promises. Python is the default, and the 4B model got 0 of 31 in Blood | Contract tests for Python and the 50 apps give the same results without it |
| Rules that never acted in any saved run, with the 4B and the 40B model | Count them in the journals. Where a rule leaves no trace, add one first |
| Helpers that do not change the result as a group | All on against core only, three rounds. Remove a group only when neither finished work nor false `SUCCESS` gets worse |
| The old behaviour behind switches such as `truth-stays` and `honest-words` | The normal prompts stay the same, letter by letter |
| The details of prompts in SPEC.md, into a second document | The contract tests pass unchanged |

I have not proven that any of these is useless.

## What I could not check

- How often finding 1 happens with a real model. Your roadmap says 2 of 12 for tests made by the model.
- Whether any single rule helps.
- The screen (`ui`), `plan` with a person, the queue over a night, Linux, a full disk, and the bench cases.

---

# Appendix for developers

The experiments E1 to E9 were ten small runs against a scripted fake model. They are not kept; what each one did stands in the findings.

| Finding | Experiment | Place |
|---|---|---|
| 1 | E1, E8 | `internal/worker/tested.go:46` treats `user` and `model` alike; `internal/task/store.go:109` makes every check in TASK.md `user`; the comment in `internal/worker/onlyseen.go:16-18` knows the `draft` case; `internal/cli/verdict.go:65` |
| 2 | E2 (8192 and 16384), E9 | `internal/worker/triedrules.go:95` (`roomToAgree`, also less than 120 s left), `:108` and `:114` (size). The limit: (16384 - 4096 - 1024) * 2.5 - 9000 = 19,160 characters. SPEC P201 names the window, not the size |
| 3 | E2, E3 | `internal/worker/finallook.go` (`Looked`), `internal/worker/weak.go` (says itself that it changes no status), `internal/cli/verdict.go` (reads neither). P113 and P190 promise this, so they have to change too |
| 4 | E4 | `internal/workspace/run.go:62` |
| 5 | | `internal/worker/without.go`; 67 files; `docs/EXPERIMENTS.md`, "What is still open at the end of this part"; `docs/HANDOFF-REVIEW.md`, "Bugs of ours" |
| 6 | | `AGENTS.md`, principle 4; `docs/STATUS.md`, "In one paragraph" and "What does not work well enough yet" |
| 7 | E6 | `internal/worker/shownpair.go:18`; Japanese in `internal/worker/steprules.go:17-86`. In both runs the fake model gave the same answers and matched no command to the pair |
| 8 | E5 | `internal/workspace/probe/sitecustomize.py:360-434` replaces `sys.exit` only |
| 9 | E7 | `internal/worker/run.go` `spent`: 90 tries a round with an answer, times 3 rounds (`--rework 2`). Calculated, not run; an attempt may overshoot |
| 10 | | `SPEC.md:42, 940, 944`; `docs/AGENT-GUIDE.md:38, 72` |

**Where the verdict comes from.** The worker sets the status (`run.go`: `lastLook`, `close`), the supervisor can set `incomplete`, `cli/run.go:672-673` turns 0 or 5 into 4, and `verdict.go` works out the word again from the same fields. The two conditions agree today; nothing forces them to. Proposal: one pure function `Judge(state) -> {word, code, reasons}`, used by run, status, queue and the screen. SPEC section 5 says `finished` means exit 5; with suspected cases it is exit 4.

**Who vouches.** `check_from` has too few words. A comparison that the harness built from the person's example is stored as `model`, so the strongest proof carries the label "the model wrote this check" (shown in E2; known in ROADMAP 2.1). Proposal: `person`, `example`, `confirmed`, `draft`, `model`, `exists`, `none`. Fix this before finding 1, or right runs will lose their `SUCCESS`.

**What a new developer could not change safely.** The progress fields of a step (`Best`, `Score`, `Record`, `Reached`, `Farthest`, `Before`, `Cleaned`, `CheckTurn`): several rules write them and their meaning depends on each other. And the order of the looks inside `lastLook`.

**Structure.** The packages have no cycles and sensible borders. `internal/plan` uses `internal/worker`, only for its comparisons and one switch; that part could be a package of its own. `internal/py` (1,567 lines) imitates Python's regular expressions and JSON. It looks like a leftover, but 109 files import it and its `\w` knows all letters: leave it.

**Ten promises against the code.** P3, P4, P7/P209, P15/P74, P24, P43, P114, P160, P190/P191 and P201 hold in the code as I read it, apart from the size limit above. P196, P199 and P380 have only Go tests.

**Known before, and new.** Known: false results from the model's own checks, the label on example checks, unmeasured rules, no sandbox, the unknown maximum of a run. Partly known: the 16,384 limit (README) and `draft` (a code comment). I found nothing in the project's notes about the rest: the silent size limit, the language gap, the person's keys in the transcript, `os._exit`, and the headline that leaves out a seen crash.

**Crashes.** The contract tests for P13, P14, P16, P64 and P79 (a dead, frozen or always dying worker; a complete state; protected files) ran here: 14 of 14 passed. `go vet ./internal/...` is clean. I did not run the whole suite.
