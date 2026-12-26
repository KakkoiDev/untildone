// Package cli holds the commands of untildone.
package cli

import (
	"errors"
	"io"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/KakkoiDev/untildone/internal/bench"
	"github.com/KakkoiDev/untildone/internal/proc"
	"github.com/KakkoiDev/untildone/internal/task"
)

// Main runs one command and returns its exit code.
func Main(argv []string) int {
	if len(argv) > 0 && argv[0] == "bench" {
		return bench.Main(argv[1:])
	}
	proc.Warm()
	log.SetOutput(io.Discard)                 // net/http tells the terminal about strange servers
	if len(argv) == 3 && argv[0] == "_work" { // from the supervisor, which says who it is
		supervisor, _ := strconv.Atoi(argv[2])
		return work(argv[1], supervisor)
	}
	a, rest, err := parse(argv)
	if err == nil && len(rest) > 0 {
		if a.Cmd == "queue" && a.Action == "run" {
			a.Hours, err = checkRunOptions(rest)
		} else {
			err = &usageError{"top", "untildone", "unknown: " + strings.Join(rest, " ")}
		}
	}
	var text shown
	if errors.As(err, &text) {
		os.Stdout.WriteString(string(text))
		return 0
	}
	if err != nil {
		os.Stderr.WriteString(err.Error())
		return 2
	}
	switch a.Cmd {
	case "queue":
		return lineUp(a, rest)
	case "_work":
		return work(a.Dir, os.Getppid())
	}
	root := resolve(a.Dir)
	switch a.Cmd {
	case "status":
		if exists(filepath.Join(root, ".untildone", "state.json")) {
			if store, err := task.Open(root); err == nil && store.State != nil {
				say(report(store))
				return 0
			}
		}
		say("nothing has run here")
		return 1
	case "log":
		return story(root, a.Full, a.Last)
	case "draft", "check":
		return prepare(a, root)
	}
	return run(a, root)
}

// checkRunOptions reads what `queue run` hands to every run: a typing mistake shows now, not in the night. Returns its --hours.
func checkRunOptions(options []string) (float64, error) {
	given, unknown, err := parse(append([]string{"run"}, options...))
	switch {
	case err != nil:
		return 0, err
	case len(unknown) > 0:
		return 0, &usageError{"top", "untildone", "unrecognized arguments: " + strings.Join(unknown, " ")}
	case given.HasTask || given.Check != "" || given.Dir != ".":
		return 0, &usageError{"top", "untildone", "`queue run` takes no task, --check or --dir; put a task in line with: untildone queue add"}
	}
	return given.Hours, nil
}
