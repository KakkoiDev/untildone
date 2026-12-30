Make a small build tool like make. `python3 build.py FILE [TARGET]` reads the rules in FILE and builds TARGET, or the target of the first rule when none is given. Split it into files: one reads the rules, one decides what has to be done, one runs the commands.

FILE looks like this:
- `# ...` is a comment, when `#` is the first character of the line. Empty lines mean nothing.
- `NAME = VALUE` sets a variable. `$(NAME)` stands for its value, in rules, commands and values. A variable is used as it is at the end of the file, so it may be set after its use. One that is not set is empty.
- `TARGET: DEP DEP ...` begins a rule; there may be no DEP at all.
- Lines that begin with a space or a tab are the commands of the rule above them. In a command, `$@` is the target, `$<` the first DEP and `$^` all of them with a space between.

To build a target, first its DEPs are built, from left to right, each at most once in a run. Then its commands are run, one after the other in the shell, when the target is not there as a file, or a DEP is newer than the target, or a DEP was built in this run. Each command is printed before it runs, with a `$ ` in front, and what it prints comes right after it. A name without a rule is fine when a file of that name is there.

When nothing at all had to be run, it prints `TARGET is up to date`.

What can go wrong; each prints one line and ends with exit code 1:
- `nothing makes NAME`: no rule and no file of that name;
- `circle: A -> B -> A`: a target needs itself. It begins with the target that is met for the second time;
- `TARGET failed with N`: a command ended with exit code N. No other command runs after it;
- `line N cannot be read`: a line of FILE that is none of the above, or a command before the first rule.
The first two are found before any command runs. When FILE is not there it prints `no file FILE`, also with exit code 1.

example.out shows the output of the script example.sh, which uses site.build.
