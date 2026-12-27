# untildone ui

The screen for untildone: hand in work, watch it, read afterwards what happened. For people who have never seen an agent before.

**It never does the work itself.** It reads the files that the engine writes and starts the `untildone` command. So it may be closed, crash or be
killed at any moment without the work noticing, and the engine may be rewritten in another language without the screen noticing.

## Screens

1. **Tasks** (home). The queue: a mark, the goal, folder, progress "2/4 steps", what it is doing now in plain words, how long. Above it one line:
   model, server up or not, queue running or stopped. Empty: says in two sentences what to do first.
2. **New task.** What do you want (text area), in which folder (with a file picker), then either "let the model draft the steps" (`untildone draft`, takes a
   while: spinner, can be cancelled) or write them. Then the draft in an editor, with each check tried (`untildone check`); then put it in line, optionally first.
3. **Task.** Tabs: *Steps* (mark, text, check, who wrote the check, last output of a failing check), *Activity* (the journal in plain words, live, follows the end until
   you scroll up; times the harness stepped in stand out), *Conversation* (transcript: prompt, reply; searchable), *Result* (report, changed files, where the originals are).
4. **Settings.** Server address, model (picked from the server's list), hours per turn in line, server command. Tests the connection.

Keys: arrows / j k, enter opens, esc back, n new, s start or stop the queue, x remove (asks), K J move up and down, F L first and last, / filter, tab next tab, ? help, q quit. Stopping never loses work, and the
screen says so. Quitting leaves the queue running, and the screen says so.

Marks: `✓` done, `~` finished but a check does not pass, `!` given up or could not run, `▶` working, `·` waiting. Never colour alone. Works at 80x24, shrinks sensibly to
40x12, and in NO_COLOR, light and dark terminals. Text from models is untrusted: strip control and escape sequences before showing it. Never show `api_key`.

## Parts

| Folder | Owner | |
|---|---|---|
| `internal/engine` | data agent | reads files, runs commands. No Bubble Tea. `types.go` is the agreed interface |
| `internal/ui`, `cmd/untildone-tui` | screen agent | Bubble Tea v2 with Bubbles, Lip Gloss, Huh, Glamour. Uses only the `engine.Engine` interface; `engine.Fake` in its tests |
| `e2e`, `Makefile`, CI | test agent | the real program in a real pseudo terminal, with the real `untildone` and a fake model server |
