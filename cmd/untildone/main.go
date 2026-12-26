// Untildone keeps a small local model working on a task until executable checks pass.
package main

import (
	"os"

	"github.com/KakkoiDev/untildone/internal/cli"
	"github.com/KakkoiDev/untildone/tui"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "ui" {
		self, _ := os.Executable()
		os.Exit(tui.Run(self, os.Args[2:]))
	}
	os.Exit(cli.Main(os.Args[1:]))
}
