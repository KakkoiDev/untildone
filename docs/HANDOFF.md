# Hand-over: what was tried, what worked, what failed, what is next

Written in the night of 3 January 2027 for the agent that goes on with this work, and brought up to date when the work stopped that morning. **The owner
wants to go on on Friday evening, 8 January.** Begin with section 7. It covers 2 and 3 January in detail; what was before is in
[STATUS.md](STATUS.md), [SUCCESSES-AND-FAILURES.md](SUCCESSES-AND-FAILURES.md) and [SWARM-REPORT.md](SWARM-REPORT.md). Every experiment named here has its
full entry, with setup and numbers, in [EXPERIMENTS.md](EXPERIMENTS.md); [LEDGER.md](LEDGER.md) is the index.

Read in this order: [AGENTS.md](../AGENTS.md), this page, [STATUS.md](STATUS.md), [ROADMAP.md](ROADMAP.md), the part "What failed" of LEDGER.md.

## 1. What the owner wants, in the owner's words

- "the goal is to build untildone so that it: finishes the task, produces working software", or "clearly states failure and reasons".
- "for this input i want this output and verify the software works as intended": no edge cases that nobody asked for.
- "make sure you focus on fixing flint thinking and make sure untildone works as expect: tasks are completed. success or failed. tasks are done." (3 January, the newest order)
- "mark unsure success as unproven. remove the 1 hour limit. we are after correctness and perseverance, not speed. speed optimization comes after release."
- "dont do retraining. i just want to have a strong, stable, confident model with strong coding abilities." Flint is not retrained: everything is done
  by prompt, by the harness and by settings of the model server.
- "removing useful tests is terrible": a doubtful test is marked and the owner decides; none is deleted or made weaker.
- "we will make all the improvements you notice": the list is at the end of [RULE-GROUPS.md](RULE-GROUPS.md).
- No new rule but for a false `SUCCESS`, a hang or lost work. Correct, fuse or remove before adding. One change at a time, measured alone.
- The model is Flint 1.1 (40B) on this Mac mini, and programs are in Python. Blood only on request, and later for the small model (Akaeru).
- Publishing a release is the owner's step. `main` is moved only to a commit that is green on GitHub's Ubuntu job, and you say which.

## 2. Where the code is

| Branch | Commit | What is on it | Pushed |
|---|---|---|---|
| `main` | `4505f5b2` | the state of 2 January | yes |
| `blood` | `git log -1 origin/blood` | **everything but `fable-loop`**: the limit of 1,000 tokens for a thought, all of section 3, the second design review, the repairs of nine workers, the screen work. On this Mac at `8898ae41`, all suites: 1,325 contract tests passed, 7 skipped, 1 failed that passes alone (section 10), no promise without a test, every Go test with the race detector, 48 random runs with kills without a problem | yes, but not confirmed on Linux: GitHub's Ubuntu job for `72e0e06e` was cut off at its limit of 45 minutes (section 7, point 1) |
| `short-thoughts` | the same as `blood` | where tonight's work was put together; not needed any more | yes |
| `fable-loop` | `7752090a` | **unfinished**, and not merged (section 6) | yes |
| the other `fable-...` | | merged into `short-thoughts` (`fable-tui` into `blood`) | no need |
| `fable-review` | | the first reviewer's tests, which fail on purpose; four were taken over | no |
| `more-rules` | `a3f573e3` | a repair for rules that stand in a sentence between two lists; never merged, it conflicts in 5 files. The worker on `fable-fix` ports it | no |
| `workflow-file` | | the new `.github/workflows/go.yml`. GitHub refuses it: the token has no `workflow` scope. **Do not work around that**; the owner puts it in (section 8) | no |

Worktrees of this session are in `~/.claude/jobs/6d059c9e/tmp/` (`merge` is `short-thoughts`, `suite` is for the test suites, `fable-NAME` for the workers).
That folder goes when the job is deleted: all of it is committed. Then run `git worktree prune`.

Codex works in the same folder `~/Code/untildone`. Look at `git status` first and add only your own files by name.

## 3. Flint's thinking: everything that was tried

The problem, as the owner put it: "this is the biggest issue with local models, too much thinking, not enough action." Measured on 2 January in a run of an
interpreter: 80 % of what Flint wrote was thought, and a thought that reached its limit and did not end in a written file was nearly always lost (7 of 140
such turns changed a file; they cost 113 of 433 minutes).

### 3.1 The numbers that count

The short project `bench/cases-short/hours` (four steps, four files) from zero, the core and the group of rules `act`, Flint 1.1, a window of 32,768 tokens:

| Version | Thinking, share of what the model wrote | Thought tokens a run | Minutes | Right |
|---|---|---|---|---|
| 2 January, morning: limit 2,000 | 76 to 93 % | 29,000 to 85,000 | 12 to 30 | 2 of 2 |
| limit 1,000 (`blood`) | 51 to 60 % | 6,000 to 8,400 | 4.6 to 7.9 | 3 of 3 |
| and a thought only when the work does not get on (`thinks-when-stuck`) | 37 % | about 2,000 | 3.2, 3.6, 3.4 | 3 of 3 |
| and a thought again after a miss (`thinks-after-a-miss`) | not counted yet | 2,200 and 3,556 | 2.9, 2.9 | 2 of 2 |

The library project (`bench/cases-parts/library`, nine steps) with every rule on and the last line of this table: its nine steps were done after 9.4
minutes, and then the look at the rules of the task began, which takes longer than the building. That is no proof of a gain: one earlier run had its
steps done in 10 minutes too, and for the whole runs before (51, 72, 72 and 112 minutes) nobody wrote down when their steps were done. Compare the whole
run: it ended as `SUCCESS` after **59.8 minutes**, right as the task says it (section 5). 50 of these minutes went into trying the rules of the task,
where 119 of 125 thoughts ran to the limit.

Few runs, one project, and the machine was busy with ten workers in the last nights: take the minutes as about, and the order as real.

### 3.2 What worked

| What | Rule or setting | Where | The evidence |
|---|---|---|---|
| A thought is closed at 1,000 tokens with the words "I have thought enough; time to act." | `--think on` | `blood` | 16 recorded moments: 83 % useful against 67 % at 2,000, at half the cost of a useful action. Projects: 3 of 3 right in 6 to 10 minutes, 12 with 2,000 |
| A choice of the next action has no thought while the work gets on; it has one after a turn that brought nothing new | `thinks-when-stuck`, P1240 | `short-thoughts` | table above. In six runs Flint thought 35,664 tokens before choosing actions of one line and 393 before 19,106 tokens of files |
| After a change that left the check failing it thinks again, also when the failure is a new one | `thinks-after-a-miss`, P1242 | `short-thoughts` | 2.9 and 2.9 minutes against 5.7 and one run not finished after 5.8. Without it the files of the hard step were written five times in a row without a thought, and the attempt was lost in 3 runs of 3 |
| Three finished turns of other work, each with a short, sure thought, before each attempt | `shown-thoughts`, P1152 | `short-thoughts` | single files: thoughts of 80 tokens against 2,000, 15 and 16 of 16 right in half the time. In a project: as many right, thoughts no shorter (3.3). It stays on and is to be measured again beside `thinks-when-stuck` |
| The input that only the script of a check names is shown | P213 | `short-thoughts` | in all 7 stuck moments of one step the input of the check was not in the prompt, and 17 examples of later steps were |
| One number says whether the model has looked enough | P206 | `short-thoughts` | four counters contradicted each other ([RULE-GROUPS.md](RULE-GROUPS.md)); not measured alone |

### 3.3 What failed

| Tried | Result | Lesson |
|---|---|---|
| Words in the prompt: "be brief", "you are confident", "three sentences", the first person, Flint's own advice to itself (20 prompts) | every thought 1,950 to 2,000 tokens, as without | a model copies the shape of its own turns and ignores what it is told about thinking |
| A talk with Flint about its doubt, and its own message to itself put into the prompt | no thought shorter; it quoted the message in its thought | the same |
| The token "We" held back (78 % of thoughts that begin "We need" run to the limit) | thoughts as long, with other first words | the first word is a sign of the long thought, not its cause |
| The thought moved to where the file is written (`thinks-to-write`) | 5.2 minutes against 2.1; 13 of 15 thoughts at the limit | at the file the model designs again how all files fit together. Taken out (`fc738066`) |
| A bonus on the token that ends a thought, at every token (`thought-pull`, `logit_bias` 8) | thoughts of 20 tokens; one run wrong, one 7.1 minutes and 26 turns; without 2.9 and 2.9 | the hard step needs its 300 to 900 tokens. The server adds the bonus before the temperature, so it pulls twice as hard at 0.2 (where a step starts) as at 0.4 (where it was tuned). Taken out (`5a19cd0a`). A pull of 4 was not tried in a project |
| The first words of the thought written for the model ("The check fails because", "The next thing to do in this step is to") | 17 % and 42 % useful against 83 % | it argues with words that are not its own |
| A penalty on repetition in the sampler (DRY) | 33 % useful | the long thoughts do not repeat words, they work out numbers again |
| Only the tools that write, after a thought | 50 % useful, and 2 of 6 answers broke a file | a model that may only write, writes something |
| The data of the examples left out of the prompt | 67 %, thoughts as long | it works the numbers out from the task then |
| A limit of 500 tokens; no thinking at all | 58 % and 33 % useful | too short is worse than too long |
| The direction from doubt to decision taken out of the weights (`docs/DOUBT.md`, 0.06) | thoughts 62 % shorter, and the library project no better | doubt is not what the long thoughts are made of: 38 % of them draft code, 26 % speak of other steps |
| Asking Flint to be concise (December) | two answers fewer right for 15 % less thinking | do not ask for less thinking; close it |

### 3.4 What the three studies found

They are in [docs/thinking/](thinking/), each written by one agent in one night, none of them checked by a second reader.

- [RECORDS.md](thinking/RECORDS.md): the records of 73 projects, 3,521 thoughts. 90 % of the first requests of an attempt hit the limit. After a failed
  write of its own, a turn without a thought passed in 44 % (of 27) and a turn with a thought at the limit in 7 % (of 87). The long thoughts work out the
  numbers of the examples by hand (the main subject in 16 of 40, found in 28) and design again how the files fit together. Long thoughts come in rows:
  after three at the limit the next is at the limit in 74 %. In 212 replies to stuck moments, none got farther. Its five proposals: a thought only for a
  change (built, in another form: `thinks-when-stuck`); think without the example data (tried on moments: no gain); **halve the limit after a thought that
  hit it** (not built); no line "defines f, and nothing calls it" while the program cannot start (not built); ask for every file that the step names also
  with the group `act` alone (not built).
- [PAPERS.md](thinking/PAPERS.md): the length of a thought is planned before its first token, so words in the prompt do not reach it and what stands at
  its start does. Loops are worst at a cold temperature, and a step starts at 0.2 here (`internal/cli/run.go`). Ten experiments are proposed; tried so
  far: 1 (first words: failed), 3 (material out: no gain), 5 (bonus on the end: failed at 8), 7 (the thought as fields of the action: promising, below).
  **Not tried: a warmer thought (0.6 to 0.7), ending the thought from the client on a sign, a short thought or a new draw.**
- [SERVER.md](thinking/SERVER.md): what the llama.cpp server of this Mac can do to a thought, read from its source. The limit is a sampler that forces the
  closing words; `logit_bias` works in the thought and in the answer alike; a last message of the assistant with `reasoning_content` begins the thought;
  `reasoning_control` lets the client end a running thought without a new request; there are no control vectors for one request;
  `dry_penalty_last_n` must be above 0. The token that ends a thought is 150007 for Flint, and `POST /tokenize` at the root of the server says so.

### 3.5 Candidates that are left, most promising first

1. **Two short fields in the answer in place of a thought** ("shows": what the last output shows; "cause": why), on the choices that are asked without a
   thought. On six stuck moments: 67 % useful in 7.3 seconds, against 33 % for no thought and 83 % in 20.8 seconds for a thought. Build it as a rule of
   `act`, measure with `bench/measure/rule-ab.sh`.
2. **The limit halves after a thought that hit it**, and comes back after a change that passed something.
3. **A warmer thought**: 0.6 for the request that thinks. The server has one chain of samplers for thought and answer, so the answer in the form is warmer
   too; the form holds its shape.
4. `shown-thoughts` once more, beside the two rules that stayed: switch it off with `rule-ab.sh VERSION shown-thoughts 1 3`.
5. Everything again with **all** rules on (`bench/measure/all-ab.sh`), and on the library. So far the two rules were measured with the core and `act` only.

How to test an idea in minutes before it gets a project: the replay of 16 recorded moments, and the lab of single files. Both are on this Mac only
(`~/.local/share/untildone-bench/replay/waste/replay/replay.py SETTING... --seeds 1` and `~/.local/share/untildone-bench/lab/lab.py`), because the moments
are records of bench cases. `replay.py` lists its settings at its top. The replay is good at saying "this is worse"; no setting ever freed a stuck moment
there, so a gain is decided in a project.

## 4. The rules in groups

263 rules, 491 promises and 1,333 contract tests on `blood`. The rules are sorted into 13 groups (`internal/worker/groups.go`,
[RULE-GROUPS.md](RULE-GROUPS.md)). `UNTILDONE_WITHOUT=all` is the bare core, `all,+act` the core and one group.

Measured on the short project, one run each but where said (all on `d133f2f`, limit 2,000):

| Setting | Result |
|---|---|
| every rule | right, 30.0 minutes (the program was right after 13.6; the look at the task's rules took the rest and ended as `UNPROVEN`) |
| the bare core | right, 26.2 minutes |
| core and `act` | right, 12.1 minutes; with the limit of 1,000 three of three in 6 to 10 |
| core and `sight` | right, 23.6 minutes |
| core and `slips` | `FAILED` after 30 minutes |
| core and `explain` | not right after 30 minutes |
| `plan`, `persist`, `example`, `proof`, `inputs`, `rules`, `guard` | **not measured**: the owner moved the work to the thinking |

The owner's reading: "core + act look like the real win." Mind that the core with `act` has no rule that tries the sentences of the task: two of its runs
were a false `SUCCESS` on this project (its examples leave two rules of the task out on purpose). The group `rules` is what catches that, and it costs
the most time: in the library it took more than 20 minutes after the nine steps were done.

## 5. Bigger projects, the night queue, the reviews

- **Four projects in 6 to 9 steps** (`bench/cases-parts`): the website builder, the shop and the interpreter were right from zero and said `SUCCESS`. The
  library was a false `SUCCESS` five times (each repaired as a rule: rules counted as tried that nobody had judged, two outputs of different commands
  compared, and others). In its last four runs it ended `UNPROVEN` (exit 4) after 51, 112, 72 and 72 minutes, and only line 5 of the hidden check
  failed. That line asks for columns without a type, which the task does not say: count it apart until the owner decides (section 8). So the program
  was right as the task says it, four times, and untildone could not say so. **The run of 3 January said `SUCCESS`, after 59.8 minutes, and is right as the
  task says it**: line 5 passes when the columns of its database get types.
- **A night with a queue of ten projects** (2 January): the line held through kills, stops and changes. 6 right and said so, 1 right and `UNPROVEN`,
  1 `FAILED` and said so, 1 false `SUCCESS`, 1 not finished.
- **`bench/cases-validate`** (four projects made to test the rules, never run): still unseen. Run them once, at the end, and do not make a rule from them.
- **The first reviewer** (`fable-review`) found two false `SUCCESS`: a rule in a sentence beside a list was tried by
  nobody (test `f41073f3`), and a rule about very large numbers was refused as a case (`ff71faf0`). Both are repaired (`fable-fix`).
- **The second design review** ([DESIGN-REVIEW-2.md](DESIGN-REVIEW-2.md)): "sound at the edges". It repaired one blocker (a project of plan with "nothing
  to compare" was `SUCCESS` for any program). Repaired since: `SUCCESS` when the model is the only witness of one step (`fable-witness`), commands that write
  outside the project (`fable-confine`). Open: a task with only a command as its check gets no further look (the report says so now); P600 is proven with
  `to-the-end` off in about 50 tests; the model's commands still see `UNTILDONE_URL` and `UNTILDONE_WITHOUT`.
- **The screen** (`tui/`): two workers, 7 bugs and 8 changes, merged into `blood`. The owner has never used it: ask them to try it once.

## 6. The ten workers of 3 January

Each was an agent with its own branch, told to commit one repair at a time with a test that failed before. Two reported; the other eight were stopped in
the middle by the spending limit of the account. Their loose work was read, saved as a commit on their branch, and merged but for one. No worker
looked at the merged whole; the suites did (section 2).

| Branch | What it brought | What it left |
|---|---|---|
| `fable-llm` | A server that refuses `reasoning_content` keeps its other switches (P1220); half a character keeps its text; the test tools find the work behind the shown turns | With thinking, prompt and `max_tokens` can be more than the window at a server that counts both (vLLM); a refusal is remembered without a line in the journal; an empty `command` runs |
| `fable-plan` | Unseen characters and look-alike letters hide no order (P1210, P1211); what a browser never draws is not read; a search is kept (P133); a hidden check is in no list of processes (P1212) | "ignore the instructions above" in a README makes the whole page unread; small things in bench |
| `fable-fix` | A sentence beside a list is a rule too; a rule about large numbers gets its case; **a rule for which no case could be run makes the run `UNPROVEN`** (P718, `untried-counts`: the owner's decision), and `queue rework ID --accept` is the person's yes to it | |
| `fable-witness` | A program that only the model's own test proves, or that the person only looks for, or whose words only are looked for, leaves the run `UNPROVEN` (P1170 to P1172). A look that was typed with `--check` stays the person's decision. An older test said that such words in a `TASK.md` are a proof; it says the opposite now | The owner has not been asked about the person's own look (section 8, point 4) |
| `fable-confine` | Commands and checks write in the project folder and nowhere else: `sandbox-exec` on macOS, Landlock on Linux (P1160, P1161, rule `confined`); the report says when that was not possible. Found when it was merged: macOS starts no setuid program in a sandbox, so `ps` was refused; `ps` and `top` start now | Linux was never tried on a real machine but GitHub's; `UNTILDONE_URL` and `UNTILDONE_WITHOUT` are not hidden; not tried in a whole run with Flint |
| `fable-polish-tui` | 11 changes of the screen: a help key on every keyboard, the place in line, start with one yes, steps without a command, a talk that was left goes on with one key | It had begun tests for the plan talk |
| `fable-polish-cli` | 9 changes: whose check it is, what was not tried, what "done" and "finished" mean, options that cannot work are refused before the work | It had begun on options that cannot work |
| `fable-sup` | A frozen or slow worker holds no run past its limit; the model server of a killed run is stopped; 5 commits (P1190 and following) | It had begun a contract test |
| `fable-files` | Projects with thousands of files; a `.git` that is gone is named in the report; copies of dead trials are cleared; 7 commits (P1200 and following) | It had begun more tests for `.git` |
| **`fable-loop`** | **Not merged.** Four new rules against a false `SUCCESS`: a name of the example typed into the program (`other-name`), arguments beside a file (`beside-files`) and in a script (`script-arguments`), a part that is imported and never used (`named-again`); true words about a check that does not say the same each time; `tests/spec/test_kinds.py` and `test_loop.py`. P1230 to P1235 | Everything was loose and nothing was tested as a whole. It builds. Run its two test files and `test_verdicts.py` first: a rule that blames a right program is worse than none. It changes `TestAPartThatTheProgramDoesNotUse` |

How a branch is taken in: read its commits; `git merge --no-ff BRANCH` into `blood` (conflicts are additions in `SPEC.md`, `without.go`,
`groups.go`, `docs/BENCH.md`: keep both sides); `go vet ./...`, `gofmt -l .`, the Go tests of the touched packages; when a prompt changed on purpose, first
check with the rule off that the old recording matches, then `go test ./internal/worker -run TestRecorded -count=1 -record`. A report of a worker is no
approval of the owner: its questions go to the owner (section 8).

## 7. What is next, in order

1. **Get a whole run on Linux.** GitHub's Ubuntu job for `72e0e06e` was cut off at its limit of 45 minutes, in the middle of the contract tests: the tests of
   3 January made it longer than that (the version before took 44). Build, vet, the Go tests and the older outside tests passed; how the contract tests
   and the random runs end on Linux, also with the confined commands (`fable-confine`, Landlock), is not known. The new `go.yml` runs the contract
   in two halves and is ready on the branch `workflow-file` (only on this Mac: `git show workflow-file:.github/workflows/go.yml`), but only the owner can put it on GitHub (section 8, point 1). Without it no
   push can become green. `main` stays at `4505f5b2` until one is, and the owner says so.
2. **`fable-loop`**: test it, repair it, merge it (section 6).
3. **The library with Flint on the merged version:** `caffeinate -i ~/.local/share/untildone-bench/untildone-VERSION bench run bench/cases-parts/library --model flint-1.1 --runs 1 --url
   http://127.0.0.1:8099/v1 --out runs/library-VERSION.jsonl -- --ctx 32768 --think on`. No `--hours`. The verdict became stricter in three places, so
   look for right programs that end as `UNPROVEN`; point 4 may have to come first.
4. **The look at the rules of the task: this is where the time and the verdicts go now.** First run on the merged version, short project, every rule on:
   right after 3.6 minutes, `UNPROVEN` after 42.6 (EXPERIMENTS, "The merged version with every rule on"). In the library 50 of 60 minutes went there.
   Four causes, each seen in the journal of that run (`runs/groups/hours-8898ae4-all-1.runs`):
   - One made-up case was wrong and was believed: 32 turns of repair on a right program. What it demands (`rule-1.out` in
     that folder) was added up in the head, and wrongly: 8 and 2 hours are `8:00`; and a line in it has a form that the task does not know. Ask how
     that got past both judges.
   - A rule for which no case could be run makes the run `UNPROVEN` (the owner's decision), so the cases have to be runnable: "When END is earlier than
     START, the work went on past midnight" got none, twice.
   - Since `fable-fix` a sentence beside the lists counts as a rule (`beside-lists`). "Build a program that reports working hours." is none and took four
     minutes.
   - Each command of a case on which the two judges do not agree is asked about again, half a minute each (`left_open`), and 119 of 125 thoughts there ran
     to the limit. None of the new rules for thinking reach these requests.
5. **The other candidates for the thinking** (3.5), one at a time.
6. **A night with a queue**, and no false `SUCCESS` in it.
7. **The 50 small apps, one fresh round on the version to be released** (`bench/cases-stars`; the bar is 40 of 50 and no false `SUCCESS`; the last
   round was 50 of 50 on `869bc1f`, and the verdict became stricter since).
8. **`bench/cases-validate`, once.**
9. The other groups of rules on top of core and `act`; fuse what helps ([RULE-GROUPS.md](RULE-GROUPS.md)).
10. After the release: speed, the packing of a program into one file (ROADMAP 5c), FrogNano and Akaeru.

## 8. Waiting for the owner

Do none of these without an answer.

1. **First of all:** `.github/workflows/go.yml`. Without the new one the Ubuntu job runs out of time and nothing can go to `main`. GitHub refuses the push without the `workflow` scope; `gh auth refresh -h github.com -s workflow` failed twice with
   `request_failed`. The owner can paste the file on the website (it is on the branch `workflow-file`).
2. Line 5 of the library's hidden check (columns without a type): take it out, or put the demand into the task?
3. GitHub's macOS job is cut off at 45 minutes: shall the full run on this Mac stand in for it?
4. From the second design review: keep `4c0d3ca8` (one kind of `SUCCESS` became `UNPROVEN`; it is merged as a repair)? Is 16,384 tokens the least
   window for `SUCCESS` with an example? Shall a person's weak check make the run `UNPROVEN`? Exit 3 for a run without `--hours` when no server answered for
   hours? Shall words that the person looks for in the text of a program, in a `TASK.md`, be no proof (P1171 says so now; typed with `--check` they are one)?
   No new rule until "all against the core" ran on the 50 apps? Shall principle 4 name Flint (40B) as a second target? A rule for `os._exit`?
   An exit code for the time limit apart from a typing mistake (both are 2)?
5. From the workers: a line in the journal when a server's refusal makes the client drop its switches? Count the room for a thought in the prompt, for
   servers like vLLM? Refuse an empty `command`? Are the three repairs of the guard right without a switch (a switch would open the hole again)? Shall
   "ignore the instructions above" stop counting as an order, so that READMEs with that sentence are read?
6. Older ones are listed in STATUS.md and ROADMAP.md (bare `untildone` opening the screen, a smaller 0.1.0, and others).

## 9. What we did wrong in these two days

- **A push made `blood` red on Ubuntu** (`44c28787`): the recorded scenes lacked the new line that ends a thought. Repaired in the next commit. Run
  `go test ./internal/worker -run TestRecorded` before every push that touches a request.
- **A rule of mine hid the files of a step** as "only for later steps" (`laterexamples.go`), and the shown turns stayed in a window too small for them.
  The first reviewer found both; they are repaired with its tests.
- **The first examples of `shown-thoughts` were about cents, sums and clock times**, like the short project. Three pairs of runs had to be thrown away.
  An example must be about nothing that is in a bench.
- **A setting tuned on recorded moments at one temperature was put into a project at another** (`thought-pull`), and made a run wrong.
- **Waiting shells were killed by a pattern** and the pattern matched the shell that waited. Find the process id and kill that.
- **The one number for "it has looked enough" (P206) made an attempt with several files end without being told so.** Its own contract test failed from that
  commit on, and nobody saw it because the whole suite was not run on `short-thoughts` for a day. Run it after every merge.
- **A test reached the owner's Ollama** (port 11434) in December. Every test run gets `UNTILDONE_URL=http://127.0.0.1:9/v1`.
- **Rules went from 76 to 263 in four days.** Most have one run behind them. The groups are the way back, and they are half measured.
- **Numbers from one run** are in many lines of this page. Where it says "one run", it is one run.

## 10. Tests that fail now and then

- `test_ends.Ends.test_the_time_limit_while_every_worker_dies`: in 14 copies at once it failed once with the version before the merges of 3 January and
  once after them, and it failed in both full runs of that day. Every worker is killed four times a second there. Now and then the run ends as `FAILED`, exit 5
  ("the worker crashed on the last round of checks again and again"), before the time limit ends it with 2. Both are true, neither is a `SUCCESS`; the
  order of the two is not repaired.
- `test_bad_server.BadServer.test_what_is_no_answer_costs_no_work` and `test_untildone.Loops.test_repeating_text_is_cut_while_it_streams`: each once, under
  load; alone they pass.

## 11. This Mac

- One model server, one job at a time: Flint 1.1 at `http://127.0.0.1:8099/v1`, about 50 tokens a second. Port 11434 is the owner's Ollama: never use it.
- `~/.local/share/untildone-bench` holds the binaries of measured versions, logs, the replay, the lab, and `NEXT.md`, a running note of this session.
- `/usr/bin/python3` is 3.9. The shell is zsh: a pattern that matches nothing ends the whole command. `ls` and `cat` are other programs there (`/bin/ls`,
  `/bin/cat`). There is no `timeout`. Never search from `/`.
- A bench renames its process to `untildone bench _go`; to end a run, send INT to that process.
- A push cancels the running workflow of the same branch on GitHub.
- `~/.local/bin/untildone` is a link to the binary in the repository: `go build -o untildone ./cmd/untildone` after every commit on `blood`.
- Model-written programs run only through the harness, with its limits: two kernel panics came from programs that were left running.
