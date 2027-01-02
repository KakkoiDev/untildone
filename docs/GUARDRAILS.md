# What can go wrong, and what untildone does about it

Every line here was seen in a real run, or made to happen on purpose, and has a test.

| Problem | What stops it |
|---|---|
| Repeats an action | Same call with no file change since: refused with the earlier result, and the tool is removed from the next turn |
| Goes round in circles | Progress is a workspace state or check output never seen before. Four turns without any: a fresh conversation, warmer sampling, and a list of what failed |
| Works on the wrong file | When the check says which file lacks what, only that file can be written, or one line added to it. For a file that must be gone there is a `delete` tool, which moves it to `set-aside/` |
| Writes a file that the check never opens | When the check only looks into files that it names (`grep -q x a.txt`), no other version is drawn of any other file, and nobody asks what is wrong with it. The model hears that the check does not read what it wrote, and which file is not there |
| "Moves" a picture by writing a new file with that name and deleting the real one | There is a `move` tool. What a step moves, renames or copies is compared with the file from the start of the step; when it is something else, the real one is put back and the step goes on. "Move a.txt to b.txt and add a line": the old text must still be there |
| Copies its prompt into the file | The file is first tried as it is, because copying can be the job. When the check refuses it, it is tried without the copied part |
| Its files break the harness | A `json.py` in the project folder is not what the worker imports. Pipes, sockets, unreadable files and names that are not UTF-8 are passed over |
| A command writes over a file in your home folder | Commands can write only in the project folder, in the folders for temporary files and in the folder of your caches: under `sandbox-exec` on macOS, under Landlock on Linux (6.2 or newer). Reading is free. A refused write says why, and that the file belongs in the project. Where it cannot be done (another system, an older kernel, a `--shell-prefix` of yours), the report says in one line that commands were NOT kept inside the project folder |
| A command deletes or changes `.untildone` (`git clean -fdx`, `sed -i` on every file) | The folder is made again. The supervisor holds a second copy of your original files and of the tests, out of reach, and puts it back |
| Tries the same way again | Attempts take turns: the files the step names, a shell command only, then anything. When a file fails the old way, other versions of it are drawn and the check chooses |
| Loses good work | How far the check got is measured. The version that got farthest is kept, and the next attempt starts from it. Finished steps that a later step breaks are restored |
| Starts on a later step | Only finished steps and the current one are shown |
| Cannot read the failure | A failed `assert` also shows the actual value and what differs; a silent `grep` or `test` is explained in words; a `diff` is said in words ("NOTHING was printed") |
| The error does not say why | The harness adds what the machine knows and the message leaves out: the values of the names in the line that failed; where a missing module is installed (`from PIL import ImageChops`); what a command that the program started said before it failed; the line where the program ended itself with `sys.exit`, and its values; which command of the check failed and what it was given ("is a FOLDER, in it: ..."); files that appeared while the check ran; that a program which must print has no `print` in it |
| Repairs the wrong thing | The question of what is wrong says which files are not the place to look, and what was answered before without help. Only a file that passed a check of yours that runs something, your examples or tests is named so: a program that was only there (`test -s`), or could be read (`bash -n`), was once called right, and the mistake was in it. The model's answer goes to the request that writes the file |
| Writes the same wrong file again | A write that changes nothing is answered with "it FAILS the check: a different content is needed", and other versions are drawn at once: a whole one first, every second one from an empty page, and changed lines that aim at the line the error names |
| Looks around instead of writing | After three turns that only looked (`ls`, `cat`, `which`, `read_file`), a step that names a file to create is offered only the tools that write; otherwise the look is refused |
| The failure looks new each time | A temporary name or a number in the output is not progress: a failure that looks new is measured twice, and only what both outputs share counts |
| Gives the file back as it was | A file of finished work that a step has to change, and that is still exactly as before, has no wrong line: nothing asks which line is wrong or what the mistake is. The model is told that the file does not do this yet, with the step last, and is first asked for the new part alone, where there is nothing to copy. |
| Writes a function and does not call it | When a check fails, the functions that the step's Python files define and nothing uses are named. |
| Repairs one case and breaks the other | When a change makes the check fail before the command at which it failed until then, that command is named again, with what its arguments are: both must work in the same program. |
| Facts that do not fit together | The output of a check and the commands that ran come from one run: a name the check made up (mktemp) is the same everywhere. The sentence about a comparison is said only when that comparison is the command that failed. |
| A worse version taken for a better one | A version that breaks finished work is never kept as the better one, however far the check of the step then runs. |
| Writes a long file again for one wrong line | When the error names a line, that line is asked for with the lines around it, however long the file is; when the file cannot run at all, before the whole page is written again. |
| Plans a step for what is no work | A thing that is no file ("output file", "find command") is left out of the plan. The journal has it as `not_a_file`. |
| Plans to write your examples | "Write data/orders.csv: Create a sample CSV file", for the file that shows what goes in. Asked whether the task only reads such a file, an 8B model answers by the words of the question. So it is not asked: when the check of the program compares with that file, the step has nothing to do and nobody works on it. The journal has it as `no_work`. |
| Proposes a check that writes files | Trying a proposal leaves the project as it was: what it wrote is moved to `set-aside/`, what it changed or removed comes back. An empty `stats.txt` had stayed behind; the next proposal then "already passed", and the model took the file for its own work. The journal has it as `proposal_undone` |
| Writes the program in its plan | A plan is written in one go and nothing in it has ever run, but the worker copies what its step says. The plan is asked for one plain sentence for each file, of at most 170 characters. When the task names the file of a step, the step has what the task says of it, whatever the model wrote. |
| Plans files that nobody asked for | Two plans are drawn. The one with more of the files that the task speaks of is taken, and of two with as many the one with less besides, not the one with more files. |
| A wrong result that passes | An example of the user is compared so that everything a person can see counts: a program that lined up columns with tabs in place of spaces had passed a comparison that ignored all white space. The model is shown the two lines with `·` for a space and `→` for a tab. |
| Writes a check for itself that never passes | After a third of the tries it is dropped, so that a check that nothing can pass does not hold up the run. The step is not done by that: it is reported as `[~]` with the dropped check and its last output (`DROPPED CHECK`, exit 5). A program that failed the comparison with its example eight times had become "done" because its file was there. |
| Guesses which words a file will hold | The plan of a small model says that `stats.txt` will hold "access.log", or `total.txt` "total". Such a guess is no check: a right file failed it, and untildone put the word in until it passed. A new text is only looked for, and the exit code is 4. A line for a missing word is asked for and put in only when a check of yours looks for that word |
| Writes a program for which no check is known | The least is asked: the file is there and can be read as a program (`python3 -m py_compile`, `bash -n`). That is the harness's own rule and says nothing about what the program does, so the run ends with exit code 4, "nobody checked the content", not with 0 |
| Leaves a bracket or a quote open | Small models do not count brackets. When a Python file cannot be read because a line left a bracket or a quote open, or has no colon after `def`, untildone closes it, asks the compiler whether the file can be read now, and tells the model what the line is. The journal has it as `closed`. |
| Test functions with arguments nobody gives | pytest's lists of what it knows are left out of the output, and one sentence says what a test gets and that it makes the rest itself. |
| Repeats text for ever | Detected while it streams; the connection is cut |
| Thinks and does not act | Each reply is constrained to one tool call by a JSON schema. Thinking is off by default. `--think on` leaves it to the model and its server, and an endless thought is still cut. With `--think N`, llama-server ends the thought at the limit and the model must answer; with other servers the turn is cut, and the limit doubles each time so that a slow thinker still gets to act. `done` is not offered when there is a check, and `note` only after progress |
| Model or server stalls | Limits on the first token, on silence and on the whole reply. They double for a server that is only slow, and a long reply goes on where it was cut. The server is restarted when it dies or keeps failing (`--server-cmd`) |
| The server does not take the request | An unknown field, a schema or a system message it refuses is left out. A context window that is smaller than expected is learned from the refusal |
| The server answers, but fails every request | That uses up no tries: the harness waits, up to 5 minutes at a time, and `status` says why |
| Worker crashes or freezes, the terminal is closed | It promises when it will next show life. A broken promise means kill and replace; the new one continues from `state.json` |
| One step or request breaks it every time | A request that fails 8 times on a server that still does the smallest one counts as an empty reply, so the next one differs. A step on which the worker crashes 8 times in a row is given up. An error inside the harness costs one attempt |
| Killed before any attempt ends | Tries are counted before the work, not after it, for steps, plans and proposed checks alike |
| A crash in the middle of a reply | The text is saved while it arrives; the next worker continues it instead of starting again |
| A command hangs | No stdin, a time limit, and the whole process group is killed; also a daemon that has left the group (on macOS not one of the system's own programs) |
| A command runs away | Stopped when it has more than 300 processes (a script that starts itself) or half of the memory, and no file it writes may pass 5 GB |
| The machine is full | If no program can be started, it waits and tries again |
| Broken tool calls | The schema prevents most. File content and reasoning are asked for as plain text outside the JSON, where a quote cannot cut them off. Otherwise the parser accepts the usual other shapes, and keeps the complete lines of a file that was cut off |
| Long context | Messages only grow, so the server's cache stays valid. When full, they are rebuilt from facts: goal, step, check output, notes, changed files, one line per action, latest turns. No model call |
| Stops too early | Only the check ends a step. All checks run again at the end, and a step that broke is reopened |
| Never stops | The check runs after every change, so it stops on the turn that finishes the work |
| Edits the test to pass | Test files used by a check are restored before it runs, also after a crash (`--protect` for others) |
| One impossible step | After 30 tries its best version is kept and the work moves on; without any result, after 90. After 16 turns without getting farther it starts again from the original files. When all other steps have ended (and, with `--hours`, time is left), it is taken up again, in at most `--rework` rounds (2) |

## When is a step finished?

When its check passes. If it still does not after 30 tries (`--effort`; a turn is a try, and so is another version of a file) and the model has
produced something (a step whose check gets farther has its tries again, at most three times as many), the best version is kept, reported as not passing (`[~]`), and the work moves on. A step without any result gets 90 tries, is
reported as given up (`[!]`), and the work moves on too. So every run ends by itself. With `--strict` it never moves on before the check passes, which
can take for ever.

## Weak checks

A check that cannot fail proves nothing. When all is done, the project is copied to `.untildone/spoiled`, and there, for each file that a step made: does
its check still pass when the file is empty? When a part of it is missing? Does a program print the same when its input is empty? What passes anyway is
reported as `WEAK CHECK`, with the reason. Your files and the exit code stay as they are. It takes at most a minute, and leaves out slow checks (over 5 s) and
large projects (over 1000 files or 50 MB). It cannot find everything: no warning does not mean that a check is good.

## Steps without a check

For a new text, a page or a table nothing is asked: that the file is there, with something in it, is all that can be known. Otherwise the model proposes a check, and it is tried in the project, which is then as it was before. It is rejected if it changes files, already passes, never ends, cannot run, or wants a file gone that the step does not ask to remove. A file
or new folder that the step plainly says to make must exist in any case, and one that it says to delete must be gone. If the model's own check has not
passed after a third of the tries (10), it is dropped: the model is asked for another one, or the step ends as not passing (`[~]`), and the report shows the check that was dropped. The report says which it was: "the model wrote this check", "checked only that the file or folder is there, or gone",
or "only the model's word". Such checks are weak: write your own where the result matters.

## Your files

The files as they were before the run stay in `.untildone/original/files`, and the report names those that were changed. A line with `LOST?` names a file
of whose content most is nowhere in the folder any more although no step said so, and where its copy is. Not copied: what goes beyond 200 MB or 20,000
files in all (the report warns when such a large file was changed), and folders like `node_modules`, `venv`, `build` and `dist`.
