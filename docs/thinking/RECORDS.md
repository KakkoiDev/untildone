# Where Flint's long thoughts come from, and what to change

Analysis of records only, 3 January 2027. No model was asked and nothing outside this folder was written.

## What was read

- **Hours runs**: 27 finished runs of the short project (`runs.txt`; the run `without-thinks-when-stuck-2` was still going and is left out).
  363 requests for an action, 301 of them with a thought, 189 at the limit. 19 runs had the limit 1,000 and 8 had 2,000, so "at the limit" is the
  measure and not the length. Tokens are about characters / 3.4.
- **73 projects**: `think/all.jsonl`, 3,521 thoughts before an action (the other 1,338 rows are plans, cases and judgements). State comes from the
  row before in the same run and step; there is no prompt and no time in that file.
- **Replay**: 285 replies to 16 recorded moments (12 stuck, 4 control) under 20 settings.
- Each request of a run was matched to its journal turn by time (314 of 332 tools agree; the 18 others are `change_file` logged as `write_file`).

What is weak: the hours runs are one project, most settings have 1 to 3 runs, and a long thought is also a sign of a hard moment. Only the replay
compares the same moment. Every rate below is a count, not a tested difference.

## 1. Where the long thoughts occur

Hours runs, requests with a thought (n = 301):

| State of the run | n | at the limit |
|---|---|---|
| first request of an attempt | 21 | 90 % |
| after a diagnosis ("Now act on that") | 11 | 91 % |
| same content written again, program cannot start | 16 | 94 % |
| after a look, program cannot start | 28 | 79 % |
| program cannot start (a file, module or name is missing), all | 160 | 74 % |
| after its own write, check shows wrong lines (a diff) | 22 | 68 % |
| after its own write, check prints nothing | 17 | 53 % |
| after its own write, check shows a traceback | 23 | 39 % |
| all four program files exist | 56 | 39 % |
| after a write by its own command (heredoc, `sed -i`) | 17 | 35 % |
| same content again, check shows a diff | 15 | 27 % |

- No state "almost never" has a long thought. The lowest are 27 to 39 %: where the check names a fault in a program that is complete.
- **Prompt size says nothing**: under 10,000 characters 72 %, 10 to 15 thousand 62 %, 15 to 20 thousand 49 %, 20 to 25 thousand 68 %.
- Program files shown: none 68 % (n = 153), three 67 % (69), four 39 % (56). Step 1: 70 % (174), step 3: 54 % (109).
- Example files of later steps hidden (`later-examples`, 2 runs) against shown, limit 2,000, steps 1 and 2: 14 of 22 at the limit against 49 of 72. No difference.
- Long thoughts come in rows (73 projects): after none at the limit 24 % (n = 2,488), after one 44 %, after two 62 %, after three 71 %, after four and more 75 %
  (n = 228, 4.4 % pass).
- 73 projects: 60 % of all thoughts (2,096) come after a look that changed nothing, and 74 % of those lead to one more look.

## 2. What a long thought buys

Hours runs, after a write of its own that failed (n = 173):

| Thought | n | changed | check passes | seconds for each pass |
|---|---|---|---|---|
| none | 27 | 81 % | 44 % | 30 |
| under 200 tokens | 25 | 56 % | 24 % | 53 |
| 200 tokens to the limit | 34 | 65 % | 21 % | 140 |
| at the limit | 87 | 70 % | 7 % | 575 |

73 projects, thought tokens for each step that passed:

| State | short thought (< 200 tokens) | at the limit |
|---|---|---|
| work goes on (no turn without change before) | 18 % pass, 636 tokens (n = 139) | 6 % pass, 34,236 tokens (n = 295) |
| first turn of a step | 21 % pass (n = 115) | 11 % pass (n = 169) |
| two and more turns without change | 1 % pass, 14 % change (n = 325) | 7 % pass, 32 % change (n = 485) |

- **Pure loss**: while the work goes on, at the first turn, and while the program cannot start (7 % pass at the limit, 27 % without a thought, n = 118 and 37).
- **It pays** only when stuck, and only by ending in a write instead of a look. After "same content again": 19 of 23 thoughts at the limit changed the file,
  4 of 13 shorter ones did.
- **Same moment, replay**: in the 12 stuck moments 0 of 212 replies got farther, with any setting and any length. In the 4 control moments thoughts that
  ended by themselves got farther in 30 of 52, thoughts at the limit in 8 of 15. So the limit does not cause the failure; the moment causes both.
- Where the time went (hours runs, 10,251 seconds of asked turns): thought then a change that failed 50 %, thought then a look 19 % (79 turns), thought
  then the same content again 12 %, thought then pass 9 %, no thought 6 % (62 turns, 15 passes).
- In the 73 projects 63 % of the thoughts (54 % of their characters, about 11 of 21 hours) were followed by a look that changed nothing.
- A write after a thought at the limit passes in 9 % (n = 125), after no thought in 31 % (n = 45); 20 % of both write the same content again.

## 3. What the long thoughts feed on

40 thoughts at the limit, read one by one (`sample.json`, spread over states and 21 runs). Main subject of each:

| Feeds on | main | occurs in |
|---|---|---|
| Expected numbers of the examples, worked out by hand from the input data | 16 | 28 |
| of these, examples of later steps | 8 | 16 |
| How the files fit together (which function in which file, what it returns) | 12 | 21 |
| The file itself, drafted in the head before it is asked for | 4 | 16 |
| A line of the harness taken as a riddle ("defines f, and nothing calls it", "ALREADY FINISHED", "only name it") | 3 | 6 |
| Its own earlier wrong or damaged file | 3 | 6 |
| The text of the task and the step, quoted again | 2 | 9 |
| Doubt that what is shown is what is on disk | 0 | 2 |

Counted by program over all 189 thoughts at the limit, against the 112 that ended by themselves:

| | at the limit | ended by itself |
|---|---|---|
| calculates (six and more sums) | 87 % | 39 % |
| quotes the prompt word for word (two and more passages) | 85 % | 29 % |
| designs functions across files | 65 % | 18 % |
| copies three and more lines of the input data | 58 % | 10 % |
| drafts code | 42 % | 14 % |

- In steps 1 and 2, 96 % of the thoughts at the limit speak of the command of step 3 and 83 % calculate with its numbers (n = 128). With the later example
  files hidden it is still 92 % and 64 % (n = 14, 2 runs): the text of the task names every command.
- Numbers that were worked out already and stand in the conversation do not stop it: 79 % calculate again (n = 73), 83 % without them (n = 36).
- The same in the 73 projects: calculates 50 % against 13 %, designs 46 % against 14 %, drafts code 22 % against 4 %.

One cause under all three: **the model runs the examples in its head before there is a program to run them**, and it does so again in every request,
because nothing of the thought reaches the next one but one line of 240 characters.

## 4. Changes, most promising first

### 1. A thought is only bought for a change

- **Cause**: a thought that ends in a look is paid twice: the look needed no thought, and the next request thinks again.
- **Change**: in `attempt.go`, a request that thinks (`thinks-when-stuck`, a turn without anything new before it) is offered only the tools that write.
  Looks stay in the requests without a thought, where they cost 2 to 5 seconds. This takes the place of the counter `lookedEnough` (3 + N looks).
- **Evidence**: 63 % of 3,521 thoughts were followed by a look (54 % of all thought characters); after a look 74 % look again (n = 2,096). Hours runs: 79 of
  301 thoughts, 19 % of the seconds; 23 of those looks read example or data files that stand whole in the prompt, 22 read TASK.md. When stuck, a thought
  at the limit changes a file in 32 to 39 % and a short one in 14 to 16 %: what the long thought buys is the write.
- **Could go wrong**: a write without the fact that the look would have brought: the same content again (11 % of the requests now), or a damaged file
  (two of the 40 thoughts repair a file that it overwrote itself). The two replay moments after "you have looked enough" got 0 of 34 farther.
- **Test**: a replay setting "limit 1,000, writes only" on the 16 moments and on `moments-hours.json` (39 moments, by state). Count at the limit, changes,
  farther, broke, against `limit-1000`. Then three runs of the short project each way.

### 2. Think without the material

- **Cause**: shown the input and the expected output, the model checks the program-to-be against them by hand, which the check does in a tenth of a second.
- **Change**: in the request that thinks, the example and data files are listed by name and size and their content is left out. The step, the output of the
  check and the program files stay. The request that writes the file keeps everything.
- **Evidence**: section 3: 87 % calculate, 58 % copy the data, 28 of 40 work out expected outputs. Telling it that the numbers are right did nothing
  (owner's trials), and numbers already worked out do nothing (79 against 83 %).
- **Could go wrong**: **no record has such a prompt: this is a guess from what the thoughts contain.** The thought may turn to the text of the task, as it
  did when the later examples were hidden. A repair that needs the data (an unknown format) gets worse; with change 1 it cannot look either.
- **Test**: a replay setting that cuts those contents out of the brief, on the moments of the states "diff" and "same content again" in
  `moments-hours.json`. Count thoughts that calculate (`auto.py`), tokens, at the limit, and what the judge says.

### 3. The limit shrinks when it was hit

- **Cause**: a thought that ran to the limit says that the next one will too.
- **Change**: after each thought at the limit in a step the limit halves (1,000, 500, 250, none); new output of the check restores it.
- **Evidence**: section 1, rows. After three and more in a row: n = 332, 74 % at the limit again, 4.8 % pass against 8.4 % overall. The owner measured 500 as
  good as 1,000.
- **Could go wrong**: the stuck state is where thinking pays at all (7 % against 1 %); without a thought it looks again. Change 1 covers that.
- **Test**: the records say which requests would have been cut; replay those moments at 500 and 250. Then the short project.

### 4. No line about unused functions while the program cannot start

- **Cause**: a hint that is true of every unfinished program is read as a rule of the check.
- **Change**: the line "X defines f, and nothing calls it" (`nothingCalls`, `files.go`) is left out as long as the check fails for a missing file, module or name.
- **Evidence**: it stood in 80 requests with a thought. 48 % of those thoughts speak of it (9 % of the others); 4 of 80 pass against 34 of 221; 49 % change
  something against 60 %. Three of the 40 thoughts build a "checker that wants every function called". It does not make thoughts longer (68 against 61 %).
- **Could go wrong**: it was added because a model left a part unused; the worse pass rate may only be the state in which the line appears.
- **Test**: replay 12 moments that have the line, with and without it. Count thoughts that speak of it and actions that write the missing file.

### 5. Every file that the step names is asked for, with the act group alone too

- **Cause**: which file comes next has one answer, and the harness asks.
- **Change**: `each-file` gets its list of missing files without the rules of other groups. A file or module that the check names as missing is asked for next.
- **Evidence**: in the 22 runs with the act group alone only the first of the three files of step 1 was asked for at once; then 3 to 23 requests followed
  in step 1, nearly all while the program could not start (197 such requests in all, 118 thoughts at the limit). With all rules on, all three came at
  once. With `thinks-when-stuck` these requests have no thought (step 1 in 36 and 40 seconds), so this now saves about three requests a step.
- **Could go wrong**: little. It is a repair of the measurement of the group more than a new behaviour.
- **Test**: three runs of the short project; count the requests in step 1.

### Not worth trying, by these records

- **Hiding the examples of later steps**: no fewer long thoughts (14 of 22 against 49 of 72). Writing all four commands in step 1 made the quickest runs.
- **Showing worked-out numbers**: it calculates again.
- **A diagnosis without a thought in place of thinking**: after 65 diagnoses (3.6 seconds each) the check passed in the next turn once.
- **Versions of a file without a thought when stuck**: 98 versions and line repairs in the builds `d133f2f`, none passed, 1,444 seconds. Later builds have none.
- `thinks-when-stuck` itself agrees with the 73 projects (table in section 2). Keep it.

## 5. Published work (all three opened)

- **Reasoning Models Can Be Effective Without Thinking** (Ma and others, 2025), https://arxiv.org/abs/2504.09858. Several answers without a thought, and a
  verifier picks one; better than thinking at the same number of tokens. Here the check is the verifier. The 98 versions above are the warning: it did
  not work in a stuck state.
- **Dynamic Early Exit in Reasoning Models** (Yang and others, 2025), https://arxiv.org/abs/2504.15895. At the words where a thought turns ("Wait"), try an answer
  and stop when the model is sure of it; 19 to 80 % shorter thoughts. Needs the stream and the probabilities of the server; the replay settings
  `stop-at-code` and `stop-at-repeat` are near it and did not help.
- **Chain of Draft** (Xu and others, 2025), https://arxiv.org/abs/2502.18600. Thinking as notes of a few words each step. It is an instruction, and instructions did
  not reach Flint's thinking. Its answers do keep a length: 62 diagnoses averaged 230 characters.

## Files in this folder

`load.py`, `features.py` (the table `actions3.json`), `tab.py`, `auto.py` (content counts), `digest.py` and `sample.json` (the 40 thoughts),
`moments-hours.json` (39 moments to replay: run, row of `transcript.jsonl`, state), `all_act.json` (the 3,521 thoughts with their state), `runs.txt`.
