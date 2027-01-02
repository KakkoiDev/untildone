# The groups of rules, and how they are made fewer

untildone had 76 rules on 31 December 2026 and 254 two days later: one for nearly each failure. They repeat and contradict each other, and nobody can
keep them in mind. The order of the owner: sort them into about ten groups by purpose, make each as simple as possible, and keep what a measurement shows to help.

The groups and what each is for are in `internal/worker/groups.go` and in [BENCH.md](BENCH.md).

## How a group is decided

1. The short project `bench/cases-short/hours` with every rule, with the bare core (`UNTILDONE_WITHOUT=all`), and with the core and one group (`all,+act`).
2. At least three runs for each side before anything is kept or dropped. All logs are kept.
3. A group that helps is fused: one mechanism, one switch, no exceptions that no run needed. The same runs again; the fused one stays when it is at least as good.
4. The groups that help are put together, and that set does a full project.

No new rule meanwhile, but for a false `SUCCESS`, a hang or lost work.

## Where rules repeat or contradict each other (audit of 2 January 2027)

- **"It only looks" is counted four times**, all near the fourth turn: `onlyLooked` and `looks` in `turn.go`, `idle` and `mustWrite` in `attempt.go`. One grants a program
  of several parts 3 + N looks, another refuses each look after the third, so the turns between can only be refused. One counter would do. (group `act`)
- **"Is this file to go?" has four answers** with different lists of verbs: `carriesOff`, `takingVerbs`, `toDelete`, `takesAway`. After "Merge draft.py into final.py" one
  rule accepts that draft.py is gone, and two others miss it. (groups `guard`, `plan`)
- **"Which file is missing?" has eight functions** over the same three inputs: `missing`, `stillToCome`, `listed`, `notMade`, `stillToWrite`, `leftOut`, `missed`, `notStarted`.
  (groups `act`, `plan`, `guard`)
- `said-names` and `real-names` say the same thing in two ways. (group `plan`)

## Improvements noticed on the way

The owner, 2 January 2027: all improvements that are noticed get made. In the groups that are there, by correcting, fusing or removing; each is measured on the
short project before and after.

| Noticed in | What | Group | State |
|---|---|---|---|
| `hours`, all rules, round 1, step 1 | The model read the example outputs of later steps one after the other (`cost.out`, `days.out`, `problems.out`); only `people.out` belongs to the step. The attempt ran out of turns, the next one needed two. | `sight`, `act` | open |
| the same | Asked for a file it had just written, the model wrote the same content again: 50 seconds and no change | `act` | open |
| audit | Four counters for "it only looks" that contradict each other | `act` | one number (P206), branch `fuse-looking`; to be measured |
| audit | Four lists of verbs for "this file is to go" | `guard`, `plan` | open |
| audit | Eight functions for "which file is missing" | `act`, `plan`, `guard` | open |
| audit | `said-names` and `real-names` are the same rule twice | `plan` | open |
| audit | The answer of the third judge is not checked for being complete, as the first two are | `rules` | open |
| interpreter, second run, step 2 | Eight turns in a row without a change, also with the five rules against lost thoughts | `act`, `sight` | open, the replay test is ready for it |
| interpreter | Trying the rules of the task took an hour after the program was right | `rules` | open |
| `hours`, all rules, round 1 | The program was right after 13.6 minutes. The look at the rules took the other 16.4, up to the limit, found no mistake, and the run ended as `UNPROVEN` for cases that the model had made up and nobody could judge | `rules` | open |
| the same | "When END is earlier than START, the work went on past midnight" got no case: only the points of the lists were tried, and this rule stands in a sentence between them | `rules` | repaired by `beside-lists` (P726), ported from `a3f573e3` of the local branch `more-rules`: the sentences beside the lists are rules too. Proven with the fake model of the contract tests only; not measured with a real model yet |
| the same | The same case was judged again and again: eight answers were left open, for about a minute each | `rules` | open |
| `hours`, bare core, round 1 | Right and `SUCCESS` after 26.2 minutes, 9 turns. One file was written at a time and nobody asked for the two others, so `reading.py` was written and "repaired" for 24 minutes while `hours.py` did not exist; then one command wrote all | `act` (`each-file` is the remedy) | open |
| the same | `money.py`, which step 3 orders, was never made, and the step passed "without any work": the report does not say so | `plan` (`required-files`) | open |
| the same | 91 percent of what was written was thought; twice 2,083 tokens of thought ended in `echo ok` | `act` | open |
| `hours`, core and `act`, round 1 | Right and `SUCCESS` after 12.1 minutes. Step 1 took 11.3 of them: `sums.py` was there, `hours.py` was not, and the attempt went back to `reading.py` | `act`, `sight` | open |
| 15 kept runs, 739 turns | **A thought that reaches its limit (2,000 tokens, about 40 seconds) and ends in an action other than writing a file is nearly always lost:** 7 of 140 such turns changed a file (other turns: 287 of 599). They cost 113 of 433 minutes. Some ended in `true`, `echo ok` or `printf x` | `act` | open, first in line; the replay test compares the remedies |
| `hours`, core and `sight`, round 1 | Right and `SUCCESS` after 23.6 minutes. The model said five times that `hours.py` is missing; nothing in the core asks for a missing file | core: `each-file` and `required-files` belong into it | open |
| `hours`, core and `slips`, round 1 | `FAILED` after 30 minutes, nothing done. After 15.7 minutes the model named the mistake exactly (`parts[4]` must be `parts[3]` in `reading.py`), and said it four times; the harness went on drawing other versions of `sums.py` and `hours.py` | core: the file that the diagnosis names is the one to repair | open |
| 1,114 kept runs with Flint | **Other versions of a file are drawn blindly: 2,802 of them, 30 passed (1 percent), 213 minutes.** The switch `no-blind-draws` stops it for programs in several files only, and stands in the wrong group (`guard`). For small models one whole version in six passed once | core: to be dropped for Flint, kept behind an option for small models, when a measurement agrees | open |
| branches of the swarm (`495e86a2`) | For a step about `calc.go` the model is shown Python commands as examples of a check, which can never pass there | `proof` | open |
| branches of the swarm (`daacbf68`) | `--protect` given to a run that goes on is not read, and nothing says so | core | open |
| replay of 16 moments, interpreter | The input of the check was not shown when only its script names it (`names.sh` runs `small/names.mini`): all 7 stuck moments of step 3. In the library, the shop and the website builder no input was missing | `sight` | corrected (P213), to be measured |
| `hours`, core and `act`, thoughts up to 1,000 tokens | Right and `SUCCESS` three times of three, in 6.2, 7.0 and 10.4 minutes; with 2,000 once in 12.1. Control runs follow | `act` | measuring |
