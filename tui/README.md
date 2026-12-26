# untildone-tui

The screen for [untildone](../README.md): hand in tasks, watch the work, read afterwards what happened.

```
 Tasks                                                                untildone
 ▶ Queue running   ✓ Server up   Model fake-small

▌ ▶ Make a page about our tea shop                       1/3 steps          5 s
▌   working: waiting for the model's answer   ~/site

  · Write a script that backs up my notes
    waiting   ~/backup

  ✓ Sum sales.csv by month, and write a README           2/2 steps          0 s
    done, every check passed   ~/sales

 The queue is running. You may close this screen: the work goes on.

 enter open  n new  s stop  ? help  q quit  x remove  / filter  o settings
```

The screen never does the work itself. It reads the files that untildone writes, and starts the `untildone` command. Close it, kill it or lose the
terminal: the queue goes on, and the next start shows where it is.

## Install

You need `untildone` and a model server ([how](../README.md#install)), and Go. macOS and Linux.

```bash
go install github.com/KakkoiDev/untildone/tui/cmd/untildone-tui@latest
```

```bash
untildone-tui
```

If the shell does not find it, add `$(go env GOPATH)/bin` to your `PATH`. Set `UNTILDONE_BIN` when `untildone` is not in the `PATH`.
The settings are in `~/.untildone/tui.json`; the output of the queue is in `~/.untildone/queue.log`.

## Keys

| Where | Key | Does |
|---|---|---|
| Everywhere | `↑` `↓` or `j` `k`, `enter`, `esc` | move, open, back |
| | `?` | help |
| | `q`, `ctrl+c` | quit; the queue goes on |
| Tasks | `n` | new task |
| | `s` | start or stop the queue; stopping loses nothing |
| | `x` | remove a task from the list (asks first); its files stay |
| | `/` | show only some tasks |
| | `o` | settings: server and model |
| New task | `enter`, `ctrl+s` | next field, go on from the steps |
| A task | `tab` or `1` to `4` | Steps, Activity, Conversation, Result |
| | `/`, `n`, `N` | search, next, previous |
| | `g`, `G` | top, end |

Marks: `✓` done, `~` finished but a check does not pass, `!` given up or could not run, `▶` working, `·` waiting.

## Tests

```bash
make test
```

The end-to-end tests (`e2e/`) start the real program in a real pseudo terminal, press keys and read the screen through a terminal emulator. The engine is
the real `untildone` of this repository (`python3` is needed), the model is a fake server (`e2e/fakemodel`). They cover what a person does and what goes wrong: the screen
killed, the window closed, the server gone, damaged files, tiny windows, odd terminals. `make e2e` runs only these. On a slow machine give them more time: `E2E_PATIENCE=90 make e2e`.

```bash
make speed
```

prints how fast it is here: first screen, key to screen, CPU, memory.

To try the screen without a model, start the fake one with `make demo` and give its address to the screen in the settings (`o`).
