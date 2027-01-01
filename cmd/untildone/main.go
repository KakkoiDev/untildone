// Untildone keeps a small local model working on a task until executable checks pass.
package main

import (
	"os"

	"github.com/KakkoiDev/untildone/internal/cli"
	"github.com/KakkoiDev/untildone/tui"
)

func main() {
	cli.UI = func(args []string) int {
		self, _ := os.Executable()
		return tui.Run(self, args, cli.ScreenOptions)
	}
	if len(os.Args) > 1 && os.Args[1] == "ui" {
		os.Exit(cli.UI(os.Args[2:]))
	}
	os.Exit(cli.Main(os.Args[1:]))
}
