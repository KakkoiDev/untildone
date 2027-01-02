# Second design review of untildone by a fresh reader

3 January 2027. Method: Elephant-Goldfish, one reviewer, in three passes: the documents alone, then the program and its code, and the history last.
"Shown" means that I ran it with a scripted fake model; "read" means that I saw it in the code or in a document. No real model was used, and the
two public write-ups of the method were not read: the order of the passes is all that was taken from it.

Reviewed was commit `f5e4ad55` (branch `short-thoughts`). The first review, of `602fdd0` two days earlier, is [DESIGN-REVIEW.md](DESIGN-REVIEW.md).
Nothing in here is decided by being written down.

## Verdict

**Sound at the edges, with one reservation that is larger than two days ago.** What ends a run, keeps the work and decides the verdict is
well built, and most of what the first review found about the first line of the report is closed. But `SUCCESS` still does not mean the same
thing for every kind of task, and the number of rules has doubled while nobody could measure them.

## What is good and should stay

1. **A command decides, never the model.** Shown: a model that writes the wrong file for ever ends as `FAILED` with exit code 5 after its tries,
   with the check and what it said in the report.
2. **Crash-only.** A save that fails stops the worker, and the supervisor starts another (read: `worker.go` `save`, `supervisor.go` `watch`).
   I found no path on which a worker that could not save its end leaves with exit code 0.
3. **What the person said is out of reach.** The supervisor holds goal, steps, checks and settings in memory and puts them back
   (read: `internal/supervisor/given.go`). "Nobody but the person makes a check theirs" is in the code, with the run that taught it.
4. **One place makes the word.** `verdict()` in `internal/cli/verdict.go` makes the first line; the exit code 4 is taken from that word
   (read: `cli/run.go`), `status --json` uses the same function, and the screen reads the first line of `report.txt`. The first review asked for this.
5. **The report says what it did not do.** "Nothing else was tried", `NOT TESTED`, `WEAK CHECK`, "the model thought this up" (shown in every run).
6. **Messages of the command line.** In an empty folder `status`, `log`, `run`, `rework` and `check` each say what to type next (shown).
   `plan` with a model that answers nonsense keeps asking the person and loses nothing (shown).
7. **The key of the server and the keys of the terminal stay away from the model** (shown, finding 4 of the first review).
8. **Every promise names a test**: 467 promises, none without one, none twice (counted by script).

## Findings

### Blocker (before a release)

**1. A project from `untildone plan` without an example for its program ended as `SUCCESS`, whatever the program was. Fixed in `4c0d3ca8`.**
Shown: in the tests stage the person chooses "nothing to compare" for `sum.py` and for `README.md`. PLAN.md says honestly "not checked: only that
`sum.py` is there". TASK.md gets `check: test -s sum.py` and `check: test -s README.md`. The run ended `SUCCESS: every check passes`, exit 0.
- *Cause (read):* a check in TASK.md counts as the person's. A bare look at a program is `UNPROVEN` (the rule `only-seen`), unless "a later
  step tests something" (P340). The look for the README counted as that test (`provenElsewhere` in `internal/worker/onlyseen.go`).
- *Now:* a later step that only looks whether files are there, or looks at nothing (`true`), proves no part. The same project is
  `UNPROVEN: everything was made, but nothing tested what step 1 made`, exit 4 (shown).
- This changes one verdict from `SUCCESS` to `UNPROVEN`. P8 and P340 already promised it, so I took it for a bug and not for a new rule. It is one
  commit: drop it if you disagree.

**2. `SUCCESS` when the model is the only witness of one step.** Shown: TASK.md has two steps. Step 1, `out.txt`, has a check of the person.
Step 2 is the program, "prints the median", without a check. The model proposes `python3 median.py n.txt | grep -qx 2` and writes the average.
Result: `SUCCESS: every check passes`, exit 0. "(the model wrote this check)" stands three lines below.
This is the first finding of the first review, and it is closed only for a run in which nothing at all is the person's.
- *Cause (read):* `onlyOwnTests` in `internal/worker/ownproof.go` returns at the first step that the person proves. P711 says it the same way
  ("no finished step has a check of the person"), so the code keeps the promise; the promise is too weak.
- *For a user:* the README says "a step without a check gets one from the model, and the report says so". A TASK.md with one check missing is
  the common case, not a rare one.
- *Do:* count per step. A step that made a program and has only a check of the model makes the run `UNPROVEN`, as in P340 for a bare look.
- *Size:* small. It changes a verdict, so it is yours to decide.

### Major

**3. The ladder of proof is upside down.** Shown, with the same wrong program (the average in place of the median, and a crash on an empty file
although the task says "An empty file prints none"):

| The person gives | Verdict | What was tried |
|---|---|---|
| a command: `--check 'python3 median.py n.txt \| grep -qx 2'` | `SUCCESS`, exit 0 | that command, once |
| an example: `n.txt` and `n.out` | `UNPROVEN`, exit 4, the crash in the first line | the example six times, variations of what goes in (two of them crashed), and a case was asked for each of the three rules |

And shown with a right program from a plan with two confirmed examples, on a server with a window of 8,192 tokens: `UNPROVEN`, because "the
rules of the task were NOT tried: that needs a context window of 16384".
- *Cause (read):* the look at the finished program (P190), the answer typed in (P191) and the rules of the task (P201, P718) begin only when
  a check compares what a program prints with an example (`provenRun` in `triedrules.go`). A command of the person switches none of them on,
  and nothing says so but "Nothing else was tried".
- So the better the proof of the person, the harder `SUCCESS` gets, and on 8,192 tokens a task with an example that also states rules (a list, or a
  few sentences, as every task from `plan` does) cannot have it at all. AGENTS.md names
  `-c 8192` as "the context the target machines can afford", and principle 4 says that a fix which needs a longer context is no fix.
- STATUS.md said "a run says `SUCCESS` only when the rules of the task were tried to the end". That holds for tasks with an example only
  (corrected).
- *Do:* decide what `SUCCESS` means on a small window (question 3). Say in the report of a task with only a command that the program was not
  tried on other input. Both are small; the first changes a verdict.

**4. The rules doubled in two days, and the measurement has not begun to catch up.** Counted: 125 rules at the first review, 254 now; 288
promises then, 467 now; SPEC.md from 160 KB to 250 KB; the worker from 13,800 to 20,668 lines; its object from about 280 to 405 functions;
a step from 60 to 69 remembered values; 751 commits between the two reviews. The first review said "what I would not do: add rules for single failures".
- What was done about it is right: 13 groups, one switch each, `UNTILDONE_WITHOUT=all,+act` (read: `groups.go`, RULE-GROUPS.md).
- What the first rounds say (read: RULE-GROUPS.md), on the short project, one run each: with every rule off the program was right after 26
  minutes, with the core and `act` after 12, with all rules after 14, and then the look at the rules took 16 minutes more, up to the limit,
  found nothing and made it `UNPROVEN`. One run proves nothing. But nothing in the history shows yet that the 254 together are better than the core.
- *Do:* what ROADMAP 5f says, before anything else is added. Question 6.

**5. "It ends by itself" has one exception, and the README denied it.** Shown: without `--hours` and without `--server-cmd`, a run whose
model server goes away waits, and says "Waiting until it works; stop with Ctrl-C". After 100 seconds the journal had seven `server_error`
lines, one about every 30 seconds at the end, and the state said `running`. Nothing that I read ends this wait but `--hours`.
The first review had this as finding 9; since then the owner decided against a default limit ("correct before fast"), which makes it wider.
In the queue the slice ends it. The README now says so (`79dffad4` below). Whether a lone run should give up after some hours is question 5.

**6. The tests of the central promise run without a rule that the program has.** Read: `tests/spec/harness.py` `aside_from`: "the model server of
the tests has a window of 8192, too small to try the rules of a task, so a right program ends as UNPROVEN and not as SUCCESS". About fifty
marks in twenty test files switch `to-the-end` off, among them the whole table of `test_verdicts.py`, which is what P600 ("a program that is
right ends as `SUCCESS`") rests on. The tests are honest about it. But what they prove is a program that nobody runs: with the defaults, on that
server, the same right programs are `UNPROVEN`. *Do:* run the table once with a window of 16,384 and a fake model that answers the cases, so that
P600 is proven for the program as it ships.

**7. The model's commands can write outside the project folder.** Known (ROADMAP 5f, step 4), shown again: a command wrote
`$HOME/outside.txt` and `../outside-sibling.txt`, and the report said nothing. New beside it: the commands see `UNTILDONE_URL` and
`UNTILDONE_WITHOUT` of the run. Harmless as far as I can see; a short list of variables that are passed on would end the question.

**8. The target has moved, and the principles have not.** Known, unchanged: principle 4 says 0.8B to 8B; the first number of the README is
Flint with 40B. Notes in the worker name Flint or 40B on 88 lines and FrogNano or 4B on 14. Finding 3 is where this costs a user something.

### Minor

**9. A program that ends itself hard passes the test of the person.** Shown: `add.py` returns `a - b` and calls `os._exit(0)` when it is
imported; the check `python3 test_add.py` of the person passes; `SUCCESS`, no `WEAK CHECK`. Finding 8 of the first review, unchanged. A real model
will hardly write it. It is a false `SUCCESS`, so a rule for it would be allowed; I did not write one.

**10. A check of the person that looks at nothing is `SUCCESS`.** Shown: `--check true`, `test -f out.txt`, `cat out.txt`, `wc -l out.txt`
with a wrong `out.txt`: `SUCCESS: every check passes`, and `WEAK CHECK: it also passes when out.txt is empty` below. P113 says that a weak check
changes neither verdict nor exit code, so this is as decided. The README said that each check "looked at what the program prints or makes"
(corrected). Question 4.

**11. The label beside the strongest proof is wrong.** Shown: for the comparison with the person's own `n.out` the step line ends in
"(the model wrote this check)". The verdict counts it as the person's (P711). Known as open work 2 in STATUS.md since December.

**12. Exit codes say two things.** 2 is a typing mistake and also `FAILED` by the time limit. "No such task" is 1 for `queue remove` and 2 for
`queue move` and `queue rework` (shown). All of it is in SPEC.md, so a script can live with it; a person cannot guess it.

**13. Four words for an end.** `done` (0 or 4), `finished` (5, or 4), the queue's `finished` (0, 4 or 5) and the queue's `failed` (it could not
run, which is not `FAILED`). Below `FAILED` the report says "finished: 0/1 steps". The help of `status` now explains the words.

**14. The contract is still a diary, and larger.** One number twice is gone. Section 8.9 had two paragraphs twice, one pair contradicting
itself about `sed` (corrected: the code reads the pipe into `sed` to its end). P160 and four other places (README, two help texts, STATUS.md) gave the old, narrow meaning of
exit code 4 (corrected). The fields of `state.json` that decide the verdict (`unsure`, `only_own_tests`, `look_skipped` and so on) are named
in promises but not in the table of section 5, so they are private: another program has to ask `status --json`.

**15. Small things.** `heartbeat.json` carries the 8 KB of shell functions that go in front of every check, at every beat. untildone writes a
helper into the cache folder of the user, which no document named (corrected in README and CLIG). AGENTS.md, "Today:", leaves out `rework`,
`draft` and `check`; I did not touch that file.

## The ten findings of the first review, today

| # | Then | Today | Evidence |
|---|---|---|---|
| 1 | `SUCCESS` when the model is the only witness | **closed for the run, open for the step** | shown: a goal without a check is `UNPROVEN`, 4; a TASK.md of `draft` is `UNPROVEN` until its line is taken out. Open: finding 2 above |
| 2 | The search for mistakes is skipped in silence | **closed**, at a price | shown: the line "The rules of the task were NOT tried: ..." and `UNPROVEN`; read: P706, P718. The price is finding 3 |
| 3 | The first line leaves out what the run saw | **half closed** | shown: "the task speaks of an empty file, and the program breaks off" is the first line now (P707). Open: a weak check of the person is still `SUCCESS` (finding 10) |
| 4 | Commands see the keys, and write in the home folder | **half closed** | shown: a made-up `GITHUB_TOKEN` and `MY_SECRET` did not reach `env` (P705). Open: writing outside (finding 7) |
| 5 | 125 rules, almost none measured alone | **worse, with a remedy begun** | counted: 254. Read: 13 groups, first single runs (finding 4) |
| 6 | The target has moved | **open** | read: AGENTS.md principle 4 is as it was |
| 7 | Honesty depends on the language | **closed** | read and run: P708, `test_an_example_is_an_example_in_other_languages`, Japanese, French and English end alike |
| 8 | `os._exit(0)` passes the person's test | **open** | shown (finding 9) |
| 9 | "Ends by itself" has no number | **open, and decided the other way** | shown (finding 5): no default limit, by order |
| 10 | The contract has become a diary | **partly** | counted: no number twice; the guide agrees with itself. 467 promises now, and the meaning of exit code 4 was out of date again (finding 14) |

From its appendix: "one function that judges" is as good as done (good point 4). "Who vouches has too few words" is open (finding 11).

## What the history explains, and what it does not

**Explained.** Why the rules doubled: forty agents looked for bugs for two days, each repair with a test (SWARM-REPORT.md), and at least a dozen
of them closed a false `SUCCESS`. Why there is no time limit: the owner's order of 1 January. Why a small window means `UNPROVEN`: P718 was chosen
on purpose after a false `SUCCESS` of the library project. Why weak checks stay `SUCCESS`: P113.

**Not explained.** Nothing in STATUS, ROADMAP, EXPERIMENTS or the swarm report knows of: the plan-made project that was `SUCCESS` without any test
(finding 1); the step whose only witness is the model (finding 2: the documents call that finding closed); that a command as the only check gets
no look at all while an example gets every look (finding 3); that P600 is proven with a rule off (finding 6). The first three are the same
gap seen from three sides: **the verdict is worked out from the whole run, and proof is a matter of each step.**

## What I fixed

| Commit | What is true now |
|---|---|
| `4c0d3ca8` | A later step that only looks whether a file is there proves no program before it (finding 1). Go test and contract test, both failed before |
| `79dffad4` | README, the help of `untildone`, `rework` and `status`: exit code 4 is `UNPROVEN` with all its reasons; what `SUCCESS` does and does not say; the one thing a run waits for without end; what is left after removing the program |
| `d54542b9` | SPEC.md: section 8.9 says each thing once; `finished` can be exit code 4; P160 names every reason for `UNPROVEN` |
| `5823a528` | STATUS.md, ROADMAP.md and CLIG.md say what is so on 3 January: `main` has the Go version, a night was run, 1258 tests, what `WEAK CHECK` changes |
| `83e4ee96` | AGENT-GUIDE.md tells an agent what `SUCCESS` leaves open: a command alone, and a step that only the model vouches for |

Tests that ran, all with `nice`, none against a real model:

- Go: the tests of the rule `only-seen` and of the verdict in `internal/worker`, `internal/cli` and `internal/plan` pass; `go test ./internal/cli`
  as a whole passed (126 s).
- Contract: `test_false` 26 of 26, `test_plan_to_work` 19 of 19, 35 chosen tests around P340, the checks of the verdict table and `test_ends`: all
  pass. `test_design_review` 6 of 6.
- The documents: `test_readme` 50 of 51 at first. The one that failed was mine: my first help of `status` was four lines longer, and at a terminal
  of 24 lines it went into the pager. It has its old length now, and that test passes, with the four that run every command of the README, of the
  guide and of the help.
- Not run: the whole contract suite, `go test ./internal/worker` as a whole, the recorded scenes, anything under `tui/`.

## For the owner to decide

Each can be answered with yes or no.

1. Keep `4c0d3ca8`, which turns one kind of `SUCCESS` into `UNPROVEN`?
2. Shall a step that made a program, and that only a check of the model proves, make the whole run `UNPROVEN` (finding 2)?
3. Is a window of 16,384 tokens the least for `SUCCESS` with an example, said so in principle 4 and in the README? (No would mean: on a smaller
   window, a right program with a confirmed example is `SUCCESS`, and the report names the rules as not tried.)
4. Shall a check of the person that also passes with an empty result (`WEAK CHECK`) make the run `UNPROVEN`?
5. Shall a run without `--hours` end with exit code 3 when no model server has answered for some hours?
6. No new rule until "all against the core" has run on the 50 apps, also not from a swarm?
7. Shall principle 4 name Flint (40B) as a second target beside 0.8B to 8B?
8. Shall `os._exit` in a program get a rule (finding 9)?
9. Shall the time limit get an exit code of its own, apart from a typing mistake (finding 12)?

## What I could not check

- Anything that needs a real model: whether finding 2 happens in practice, and how often a command is the only check.
- The screen (`ui`), Linux, a full disk, a queue over hours, `bench compare`.
- The files that other workers were changing (`triedrules.go`, `attempt.go`, `conversation.go`, `shown.go`, `plaininput.go`, `questions.go`,
  `laterexamples.go`, everything under `tui/`): read where a finding led there, not reviewed as a whole.
- Whether each of the 467 tests proves its promise. I read about a dozen and found finding 6.
- `docs/EXPERIMENTS.md` was not changed, so `docs/ledger.py` was not run.

---

# Appendix for developers

The experiments ran against `tests/spec/fake_model.py` with a home folder and a queue of their own. They are not kept.

| Finding | What was run | Place in the code |
|---|---|---|
| 1 | `plan --no-search --answers FILE` with "3" for both steps, then `run TASK.md`; before: `SUCCESS`, 0; after: `UNPROVEN`, 4 | `internal/worker/onlyseen.go` `provenElsewhere`; `internal/plan/tests.go:33` writes `test -s`; `internal/task/store.go` `Begin` makes every check of a TASK.md `user` |
| 2 | TASK.md: `Write out.txt that says ok` with `grep -q ok out.txt`, then `Write median.py: ...` without a check | `internal/worker/ownproof.go:30` |
| 3 | the same goal and program, once with `--check`, once with `n.txt` and `n.out`, window 16,384; the plan-made project with window 8,192 | `internal/worker/triedrules.go` `provenRun`, `tryRules`; `internal/worker/finallook.go`; SPEC P190, P201, P718 |
| 5 | fake server killed 3 s into a run with `--strict`; watched for 100 s; ended with SIGTERM | `internal/supervisor/supervisor.go` `watch` ("Waiting until it works"); `internal/cli/work.go` waits the same way before the first request |
| 6 | read only | `tests/spec/harness.py` `aside_from`; `tests/spec/test_verdicts.py:88` |
| 7 | first action `env \| grep ...; echo hi > "$HOME/outside.txt"; echo hi > ../outside-sibling.txt` | `internal/workspace/run.go` |
| 9 | `add.py` with `os._exit(0)`, check `python3 test_add.py` | `internal/workspace/probe/sitecustomize.py` replaces `sys.exit` only |
| 10 | six checks of the person against `out.txt` with the wrong text | `internal/worker/weak.go`; SPEC P113 |
| 11 | the example run of finding 3 | `internal/cli/report.go:23` `trust` |

**Where a verdict can still differ from the proof.** `verdict()` reads eight fields of the state that different looks write
(`NotCompared`, `SameAlways`, `EmptyBreaks`, `LookSkipped`, `OnlyOwn`, `Unsure`, `RulesLeft`, and `Untested` over the steps). Each answers
"is the run proven". Findings 1, 2 and 3 were all of the form "one of them said yes for the whole, and a step was not covered". One list per
step, "what proves this step: the person's check, the example, a test of the person, the model, a look, nothing", from which the word follows,
would make the three impossible and is what the first review called "who vouches".

**What a new developer could not change safely** is what the first review named, and more of it: the order of the looks in `lastLook`
(`internal/worker/run.go`). After the checks come the parts that are not used, the rounds of `--rework`, the look at the finished program, the
open keyboard and the rules of the task, and each of them can open a step again.
