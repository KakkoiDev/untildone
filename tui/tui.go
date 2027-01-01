// Package tui is the screen of untildone: untildone ui.
package tui

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	tea "charm.land/bubbletea/v2"
	"github.com/KakkoiDev/untildone/tui/internal/engine"
	"github.com/KakkoiDev/untildone/tui/internal/ui"
	"github.com/charmbracelet/x/term"
)

const usage = `A screen to hand in tasks, watch the work and read what happened.

EXAMPLES
  untildone ui

USAGE
  untildone ui [options]

  The work is done by other processes, not by this screen: you may close it at
  any time. Press ? inside for help, q to leave.

OPTIONS
  -h, --help    show this help
  --no-color    no colours (also: NO_COLOR=1)

  It needs a terminal. In scripts use the other commands: untildone --help
`

// Run opens the screen. program is the untildone that does the work, normally this same file; user gives what is in the settings
// file of the user, as options of `untildone run`.
func Run(program string, args []string, user func() ([]string, error)) int {
	for _, arg := range args {
		switch arg {
		case "--no-color":
			os.Setenv("NO_COLOR", "1")
			continue
		case "--help", "-h", "help":
			fmt.Print(usage)
			return 0
		}
		fmt.Fprintf(os.Stderr, "untildone ui: it takes no %q\nMore: untildone ui --help\n", arg)
		return 2
	}
	if !term.IsTerminal(os.Stdin.Fd()) || !term.IsTerminal(os.Stdout.Fd()) || os.Getenv("TERM") == "dumb" {
		fmt.Fprintln(os.Stderr, "untildone ui needs a terminal window. In scripts, use the command untildone instead, for example: untildone queue")
		return 1
	}
	if _, err := user(); err != nil {
		fmt.Fprintln(os.Stderr, strings.TrimSpace(err.Error()))
		return 2
	}
	home, _ := os.UserHomeDir()
	here, _ := os.Getwd()
	app := ui.New(engine.NewLocal(program, user), ui.Options{Home: home, Dir: here})
	open, stop := signal.NotifyContext(context.Background(), syscall.SIGHUP) // the window is closed
	defer stop()
	_, err := tea.NewProgram(app, tea.WithContext(open)).Run()
	app.Close()
	if err != nil {
		fmt.Fprintln(os.Stderr, "untildone ui stopped:", err)
		fmt.Fprintln(os.Stderr, "The work of the queue is not touched by this. Open the screen again with: untildone ui")
		return 1
	}
	if s := app.Farewell(); s != "" {
		fmt.Println(s)
	}
	return 0
}
