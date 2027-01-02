# untildone ui

The screen for [untildone](../README.md): hand in tasks, watch the work, read afterwards what happened.

```
 Tasks                                                                untildone
 ▶ Queue running   ✓ Server up   Model fake-small

▌ ▶ Make a page about our tea shop                       1/3 steps          5 s
▌   working: waiting for the model's answer   ~/site

  · Write a script that backs up my notes
    waiting, next in line   ~/backup

  ✓ Sum sales.csv by month, and write a README           2/2 steps          0 s
    done, every check passed   ~/sales

 The queue is running. You may close this screen: the work goes on.

 enter open  n new  s stop  ? help  q quit  x remove  / filter  o settings
```

The screen never does the work itself. It reads the files that untildone writes, and starts the `untildone` command. Close it, kill it or lose the
terminal: the queue goes on, and the next start shows where it is.

## Install

The screen is part of `untildone`: see [how to install it](../README.md#install). macOS and Linux.

```bash
untildone ui
```

If the shell does not find it, add `$(go env GOPATH)/bin` to your `PATH`. Set `UNTILDONE_BIN` to let the screen use another `untildone`.
What you choose on the page Settings is in `~/.untildone/tui.json` and counts like an option on the command line. For the rest the environment comes first
(`UNTILDONE_URL`, `UNTILDONE_MODEL`, `UNTILDONE_API_KEY`), then your settings file, `~/.config/untildone/config` (`url`, `model`, `server-cmd`, `api-key-file`). A project can have its own
model in `untildone.conf`, unless you choose one on the page. The output of the queue is in `~/.untildone/queue.log`.

## Keys

| Where | Key | Does |
|---|---|---|
| Everywhere | `↑` `↓` or `j` `k`, `enter`, `esc` | move, open, back |
| | `?`, `ctrl+g` | help: a menu of topics; `ctrl+g` also while you type, and `f1` |
| | `q`, `ctrl+c` | quit; the queue goes on |
| Tasks | `n` | new task |
| | `s` | start or stop the queue; stopping loses nothing. After a new task, a repair or “it is right” with a stopped queue, the screen asks whether to start: `y` or `s` |
| | `x` | remove a task from the list (asks first); its files stay |
| | `r` | repair: say what is wrong with a task that is over; one that could not run is tried again |
| | `f` | the files in its folder, the newest first; `enter` reads one |
| | `K` `J` or `shift+↑` `shift+↓` | move a waiting task one place up or down |
| | `F`, `L` | make a waiting task the first or the last one |
| | `/` | show only some tasks |
| | `o` | settings: server and model |
| New task | `enter`, `ctrl+s` | next field, go on from the steps |
| | | Instead of a goal you can give the path of a `TASK.md`. “We talk it through first” is `untildone plan`, in the same terminal: the screen steps aside, comes back when the talk is over (or after `quit`), and shows the plan in the list. `I write them myself` opens a page with an example and notes in plain words |
| | `I can't tell` | on the last page, when the model wrote the checks: the work is done, and ends as “not proven” until you have looked and press `a`. `Yes, they are right`: it is a SUCCESS when they pass |
| Repair | `enter`, `shift+tab`, `esc` | next field, back, leave. What is wrong, which step, and a command that proves it; the last two can stay as they are |
| A task | `tab` or `1` to `4` | Steps, Activity, Conversation, Result |
| | `r`, `f`, `x`, `s` | repair, files, remove, start or stop, as in the list |
| | `a` | the result is right: you have looked at it. The checks that the model wrote count as yours, and run once more (in the list, too) |
| | `/`, `n`, `N` | search, next, previous |
| | `g`, `G` | top, end |

Marks: `✓` done, `?` finished but not proven, `~` finished but a check does not pass, `!` given up or could not run, `▶` working, `·` waiting.

## Tests

```bash
make test
```

The end-to-end tests (`e2e/`) start the real program in a real pseudo terminal, press keys and read the screen through a terminal emulator. The engine is
the real `untildone` of this repository, the model is a fake server (`e2e/fakemodel`). They cover what a person does and what goes wrong: the screen
killed, the window closed, the server gone, damaged files, tiny windows, odd terminals. `make e2e` runs only these. On a slow machine give them more time: `E2E_PATIENCE=90 make e2e`.

```bash
make speed
```

prints how fast it is here: first screen, key to screen, CPU, memory.

To try the screen without a model, start the fake one with `make demo` and give its address to the screen in the settings (`o`).
