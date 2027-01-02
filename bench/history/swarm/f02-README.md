# f02: cases whose input breaks the form that the task gives

- `before/`, `after/`: journals, reports and programs of 11 live runs each, without and with the rule `known-form`.
- `hidden.txt`: the hidden check of each of these programs, made afresh: all right. It counts, and **not** the field `hidden` in
  `before.jsonl` and `after.jsonl`: the script that wrote it forgot `CASE` at first and later laid the hidden data over those of the run.
- `flags.txt`: the recorded cases of earlier runs that the rule names (`true`: the case had stood).
- `labels.json`: for each recorded run whether its program passes the hidden check, and how the run ended.
- `contract.txt`: the whole contract before the last small change of the rule; `rules4.txt`: the class `Rules` on the final code.
