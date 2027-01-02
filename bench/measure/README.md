# The scripts that made the numbers of January 2027

They are copies of the scripts in `~/.local/share/untildone-bench` on the owner's Mac mini, as they were used; they are no part of the product and have no tests.
The paths in them are those of that machine: `B=~/.local/share/untildone-bench` holds one binary for each measured version (`untildone-VERSION`, made with
`go build -o $B/untildone-$(git rev-parse --short=7 HEAD) ./cmd/untildone`), the work folders (`groups-work/`) and the logs. The model server is Flint 1.1 at
`http://127.0.0.1:8099/v1`. `SRC` names the repository when it is not `/Users/kakkoidev/Code/untildone`. Results go to `runs/` in the repository, which git
ignores; nothing there is ever deleted.

| Script | What it does |
|---|---|
| `rule-ab.sh VERSION RULE FIRST LAST` | the short project `bench/cases-short/hours` from zero with the core and the group `act`, by turns with one rule of `act` and without it. One line for each run |
| `all-ab.sh VERSION RULE FIRST LAST [PID]` | the same with every rule on; written, never run |
| `abc.sh VERSION FIRST LAST` | three settings by turns (as it was used for `thought-pull` and `thinks-after-a-miss`); change the three `UNTILDONE_WITHOUT` lines for another question |
| `groups-sweep.sh VERSION CASE N` | all rules, the bare core, and the core with one group at a time |
| `groups-table.py FILE...` | one line for a results file: right or wrong, verdict, minutes, turns, false `SUCCESS` |
| `groups-keep.py` | the table over everything in `runs/groups`: runs, right, false `SUCCESS`, minutes, turns, share of idle turns |
| `thoughts.py FOLDER...` | for each run below the folders: how many thoughts, their median and longest length, how many reached the limit, all together |
| `steps.py [MINUTE]` | the newest project that a bench is working on: its steps and turns, from the journal |
| `part-nolimit.sh COMMIT NAME` | one project of `bench/cases-parts` without a time limit |
| `suites.sh FOLDER` | every test suite of a working copy, one after the other, at low priority (20 to 25 minutes) |

Compare only runs that were made by turns in the same hour: with other work on the machine the minutes of a run move by a third.
`bench/overthinking.py` (one folder up) needs no model: it reads the records of finished runs.
