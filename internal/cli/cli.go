// Package cli holds the commands of untildone.
package cli

import (
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"

	"github.com/KakkoiDev/untildone/internal/bench"
	"github.com/KakkoiDev/untildone/internal/proc"
	"github.com/KakkoiDev/untildone/internal/task"
	"github.com/KakkoiDev/untildone/internal/worker"
	"github.com/KakkoiDev/untildone/internal/workspace"
)

// UI opens the screen. The main program sets it, because the screen is a module above this one.
var UI func(args []string) int

// Main runs one command and returns its exit code.
func Main(argv []string) int {
	if len(argv) > 0 && argv[0] == workspace.Helper { // a command of the model begins, on Linux: before all that takes time
		return workspace.Confine(argv[1:])
	}
	if len(argv) > 0 && argv[0] == "bench" {
		return bench.Main(argv[1:], UserOptions, pageForBench)
	}
	settingsForTests()
	proc.Warm()
	log.SetOutput(io.Discard)                 // net/http tells the terminal about strange servers
	if len(argv) == 3 && argv[0] == "_work" { // from the supervisor, which says who it is
		supervisor, _ := strconv.Atoi(argv[2])
		return work(argv[1], supervisor)
	}
	return withoutTrace(func() int { return dispatch(argv) })
}

func pageForBench(text string, ask bool) { page(&Args{NoInput: !ask}, text) }

// withoutTrace tells a person what to do about a mistake in the program itself.
func withoutTrace(work func() int) (code int) {
	defer func() {
		if wrong := recover(); wrong != nil {
			tell(fmt.Sprintf("%s\nThis is a mistake in untildone %s (%s), not in what you did. Nothing that was finished is lost: the same command goes on.\n"+
				"Please report it, with the lines above: https://github.com/KakkoiDev/untildone/issues", debug.Stack(), Version, runtime.GOOS))
			tell(fmt.Sprintf("What went wrong: %v", wrong))
			code = 3
		}
	}()
	return work()
}

func dispatch(argv []string) int {
	a, rest, err := parse(argv)
	if a.NoColor {
		os.Setenv("NO_COLOR", "1") // also for the runs of the queue
	}
	if _, unknown := worker.Without(); err == nil && len(unknown) > 0 {
		tell(fmt.Sprintf("UNTILDONE_WITHOUT names what is no rule: %s. It switches rules off for measuring; their names are in docs/BENCH.md. To go on: unset UNTILDONE_WITHOUT", strings.Join(unknown, ", ")))
		return 2
	}
	switch {
	case err != nil:
	case a.Cmd == "bench":
		return bench.Main(a.Outside, UserOptions, pageForBench)
	case a.Cmd == "ui":
		return UI(a.Outside)
	case a.Cmd == "queue" && a.Action == "run":
		a.Hours, err = checkRunOptions(a, rest)
	case len(rest) > 0:
		err = a.at.unknown(rest, nil)
	case a.JSON && a.Action != "":
		err = a.at.fail("--json shows the line, so it goes with: untildone queue --json")
	case a.Cmd == "run" || a.Cmd == "rework" || a.Cmd == "draft" || a.Cmd == "plan":
		a, err = withSettings(argv, a)
	}
	var text shown
	if errors.As(err, &text) {
		page(a, strings.TrimRight(string(text), "\n"))
		return 0
	}
	if err == errNothing {
		tell(strings.TrimRight(helpText("brief"), "\n"))
		return 2
	}
	if err == nil && (a.Cmd == "run" || a.Cmd == "check" || a.Action == "add") && a.HasTask && strings.TrimSpace(a.Task) == "" { // a variable without a value, mostly
		err = a.at.fail("the task is empty")
	}
	if err == nil && a.empty != "" { // a check of spaces passes whatever was made, and an empty folder is the current one
		err = a.at.fail("%s is empty", a.empty)
	}
	if err == nil && a.Fresh && !a.HasTask {
		err = a.at.fail("--fresh begins a task anew, so name the task: untildone run TASK.md --fresh")
	}
	if err == nil && a.Cmd == "run" && a.Check != "" && !a.HasTask { // it would be left unused: done, and the person's check never ran
		err = a.at.fail("--check goes with the task: untildone run TASK.md --check COMMAND. For a task that has begun: untildone rework --step N --check COMMAND")
	}
	if err == nil && a.Cmd == "plan" {
		err = planWrong(a)
	}
	if wrong := tooSmall(a); err == nil && wrong != "" {
		err = a.at.fail("%s", wrong)
	}
	if err != nil {
		tell(strings.TrimRight(err.Error(), "\n"))
		return 2
	}
	if a.Cmd == "run" || a.Cmd == "rework" || a.Cmd == "draft" || a.Cmd == "plan" {
		if a.APIKey, err = key(a); err != nil {
			return problem("%s", err)
		}
	}
	if (a.Cmd == "run" || a.Cmd == "check") && a.Task == "-" {
		if a.Text, err = stdin("the task", "untildone "+a.Cmd+" - < TASK.md"); err != nil {
			return problem("%s", err)
		}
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
				if a.JSON {
					sayJSON(statusOf(store))
				} else {
					active := !free(root)
					end := patient(comparing)
					text := report(store, active)
					end()
					say(text)
					next(store.State, root, active)
				}
				return 0
			}
		}
		return nothingHere(root)
	case "log":
		return story(a, root)
	case "plan":
		return talk(a, root)
	case "draft", "check":
		return prepare(a, root)
	}
	return run(a, root)
}

// checkRunOptions reads what `queue run` hands to every run: a typing mistake shows now, not in the night. Returns its --hours.
func checkRunOptions(a *Args, options []string) (float64, error) {
	usageOf := func(text string) error { return a.at.fail("%s", text) }
	given, unknown, err := parse(append([]string{"run"}, options...))
	if err == nil {
		_, err = UserOptions()
	}
	switch {
	case err != nil:
		return 0, err
	case len(unknown) > 0:
		return 0, a.at.unknown(unknown, given.at.options)
	case given.HasTask || given.Check != "" || given.Dir != ".":
		return 0, usageOf("it takes no task, --check or --dir. Put a task in line with: untildone queue add")
	case given.DryRun:
		return 0, usageOf("it has no --dry-run. The line is shown by: untildone queue")
	case given.Fresh:
		return 0, usageOf("a task that was not finished goes on where it was, so there is no --fresh here. To begin one anew: untildone run TASK.md --fresh")
	case tooSmall(given) != "":
		return 0, usageOf(tooSmall(given))
	case given.KeyFile == "-":
		return 0, usageOf("it starts many runs, and a key from stdin can be read only once: give a file to --api-key-file")
	}
	return given.Hours, nil
}
