# n05: night 05, trouble 05

- `judged-1.json`: first morning (build ef43f654). `judged.json`: after `queue rework 9 --accept`, 48 s.
- `night2/`: an extra night, same projects, NIGHT_PACE=0.15, build with the rule `task-decides` (P1072).
  `judged-1.json` is its honest result: `02-library` was SUCCESS and wrong, a false SUCCESS.
- **`night2/judged-after-void-rework.json` does not count.** The words of that rework contained the line
  `CREATE TABLE loans(...)` exactly as it stands in the hidden `old.sql`. That was not allowed: it says nothing about
  whether a person could have had this repaired by rework. The files in `night2/02-library` are those after that rework.
- Contract suite with both repairs: 1204 passed, 1 failed, 2 skipped. The one (`Kept.test_what_has_no_copy_is_said_to_have_none`)
  fails on the original build too: it needs a file that cannot be read, and root can read every file.
