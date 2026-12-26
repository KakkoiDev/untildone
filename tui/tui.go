// Package tui is the screen of untildone: untildone ui.
package tui

import (
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"
	"github.com/KakkoiDev/untildone/tui/internal/engine"
	"github.com/KakkoiDev/untildone/tui/internal/ui"
	"github.com/charmbracelet/x/term"
)

const usage = `untildone ui: hand in tasks for a small local model, watch the work, read what happened.

  untildone ui             open the screen
  untildone ui --help

The work is done by other processes, not by this screen: you may close it at any time.
Press ? inside for help.
`

// Run opens the screen. program is the untildone that does the work, normally this same file.
func Run(program string, args []string) int {
	if len(args) > 0 {
		switch args[0] {
		case "--help", "-h", "help":
			fmt.Print(usage)
			return 0
		}
		fmt.Fprintf(os.Stderr, "untildone ui does not know %q.\n\n%s", args[0], usage)
		return 2
	}
	if !term.IsTerminal(os.Stdin.Fd()) || !term.IsTerminal(os.Stdout.Fd()) || os.Getenv("TERM") == "dumb" {
		fmt.Fprintln(os.Stderr, "untildone ui needs a terminal window. In scripts, use the command untildone instead, for example: untildone queue")
		return 1
	}
	home, _ := os.UserHomeDir()
	here, _ := os.Getwd()
	app := ui.New(engine.NewLocal(program), ui.Options{Home: home, Dir: here})
	if _, err := tea.NewProgram(app).Run(); err != nil {
		fmt.Fprintln(os.Stderr, "untildone ui stopped:", err)
		fmt.Fprintln(os.Stderr, "The work of the queue is not touched by this. Open the screen again with: untildone ui")
		return 1
	}
	if s := app.Farewell(); s != "" {
		fmt.Println(s)
	}
	return 0
}
