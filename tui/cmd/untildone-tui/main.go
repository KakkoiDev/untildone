// untildone-tui is the screen of untildone.
package main

import (
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"
	"github.com/KakkoiDev/untildone/tui/internal/engine"
	"github.com/KakkoiDev/untildone/tui/internal/ui"
	"github.com/charmbracelet/x/term"
)

const version = "0.1.0"

const usage = `untildone-tui: hand in tasks for a small local model, watch the work, read what happened.

  untildone-tui             open the screen
  untildone-tui --version
  untildone-tui --help

The work is done by the command untildone, not by this screen: you may close it at any time.
Press ? inside for help.
`

func main() { os.Exit(run(os.Args[1:])) }

func run(args []string) int {
	if len(args) > 0 {
		switch args[0] {
		case "--version", "-v", "version":
			fmt.Println("untildone-tui " + version)
			return 0
		case "--help", "-h", "help":
			fmt.Print(usage)
			return 0
		}
		fmt.Fprintf(os.Stderr, "untildone-tui does not know %q.\n\n%s", args[0], usage)
		return 2
	}
	if !term.IsTerminal(os.Stdin.Fd()) || !term.IsTerminal(os.Stdout.Fd()) || os.Getenv("TERM") == "dumb" {
		fmt.Fprintln(os.Stderr, "untildone-tui needs a terminal window. In scripts, use the command untildone instead, for example: untildone queue")
		return 1
	}
	home, _ := os.UserHomeDir()
	here, _ := os.Getwd()
	app := ui.New(engine.NewLocal(), ui.Options{Home: home, Dir: here})
	if _, err := tea.NewProgram(app).Run(); err != nil {
		fmt.Fprintln(os.Stderr, "untildone-tui stopped:", err)
		fmt.Fprintln(os.Stderr, "The work of the queue is not touched by this. Open the screen again with: untildone-tui")
		return 1
	}
	if s := app.Farewell(); s != "" {
		fmt.Println(s)
	}
	return 0
}
