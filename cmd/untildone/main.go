// Untildone keeps a small local model working on a task until executable checks pass.
package main

import (
	"os"

	"github.com/KakkoiDev/untildone/internal/cli"
)

func main() { os.Exit(cli.Main(os.Args[1:])) }
