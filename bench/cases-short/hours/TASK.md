Build a program that reports working hours. `python3 hours.py FOLDER COMMAND` reads the files in FOLDER and prints what COMMAND asks for. Give each part a file of its own: reading the files, the sums, and the program.

The files in FOLDER:
- people.csv: a first line `name,rate`, then one person on each line. The rate is what one hour costs, in whole euros.
- log.txt: one piece of work on each line, as `DATE NAME START-END PROJECT`, with DATE as YYYY-MM-DD and the times as HH:MM. Empty lines and lines that begin with `#` mean nothing.

When END is earlier than START, the work went on past midnight and ended on the next day. It counts for the day on which it began. A line with a name that is not in people.csv counts nowhere, only `problems` speaks of it.

The commands:
- `people`: for each person with work `NAME H:MM`, the most time first, equal ones by name.
- `days`: for each day with work `DATE H:MM`, the earliest first.
- `cost`: for each project `PROJECT AMOUNT`, by name, with the time of each person times their rate. The amount has two decimals, rounded to whole cents, half a cent up.
- `problems`: `line N: unknown NAME` for each line with a name that is not in people.csv, in the order of the file. The lines are counted from 1, and every line of the file counts.

The folder small is an example. NAME.sh shows how a command is used, and NAME.out is what is printed for `bash NAME.sh`.

## Steps

1. Write reading.py, which reads the two files of FOLDER, sums.py, which adds up the time, and hours.py with the command `people`.
   check: `bash people.sh | diff - people.out`
2. Add the command `days` to sums.py and hours.py.
   check: `bash days.sh | diff - days.out`
3. Write money.py, which works out what a piece of work costs, and use it in hours.py: the command `cost`.
   check: `bash cost.sh | diff - cost.out`
4. Add the command `problems` to reading.py and hours.py.
   check: `bash problems.sh | diff - problems.out`
