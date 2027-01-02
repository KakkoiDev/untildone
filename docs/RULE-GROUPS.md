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
