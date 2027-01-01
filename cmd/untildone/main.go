// Untildone keeps a small local model working on a task until executable checks pass.
package main

import (
	"os"
	"strings"

	"github.com/KakkoiDev/untildone/internal/cli"
	"github.com/KakkoiDev/untildone/tui"
)

func main() {
	// From an env file with the line ends of Windows it comes as "sk-...\r", and no request can be made with that.
	if key := os.Getenv("UNTILDONE_API_KEY"); key != strings.TrimSpace(key) {
		os.Setenv("UNTILDONE_API_KEY", strings.TrimSpace(key))
	}
	cli.UI = func(args []string) int {
		self, _ := os.Executable()
		return tui.Run(self, args, cli.ScreenOptions)
	}
	if len(os.Args) > 1 && os.Args[1] == "ui" {
		os.Exit(cli.UI(os.Args[2:]))
	}
	os.Exit(cli.Main(os.Args[1:]))
}
