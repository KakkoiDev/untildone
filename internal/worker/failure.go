package worker

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/actions"
	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// failure names the way the check of a step fails now: two failures with the same name are the same failure.
//
// An output can hold something else each time: the name of a temporary file, a number of a process, a random order. An 8B model
// wrote the same wrong program again and again, and each time a new name in the message looked like progress. So a failure that
// looks new is measured once more, with the same files: what differs between the two says nothing about the work.
func (w *Worker) failure(step *task.Step) string {
	said := step.LastCheck
	if name, known := w.ways[said]; known {
		return name
	}
	text := anyOrder(steady(said))
	if said != "" && step.Check != "" && w.recheckCost < 10 && w.misplaced == "" && len(w.notMade(step)) == 0 { // misplaced, or a file is missing: the command passes, and the harness says no
		again, cost := *step, w.recheckCost
		if w.measure(&again) { // a check that passes now and then has passed
			step.LastCheck, step.Score, step.Aim, w.passedAgain = again.LastCheck, again.Score, again.Aim, true
			return digest("passed")
		}
		text = common(text, anyOrder(steady(again.LastCheck)))
		w.recheckCost = cost
	}
	if w.ways == nil {
		w.ways = map[string]string{}
	}
	w.ways[said] = digest(text)
	return w.ways[said]
}

// anyOrder puts the commands that a check ran in one order. The parts of a pipe run side by side, and which is traced first is chance: on a
// busy Mac `blood run tool.blood | grep -q hi` failed "in a new way" with the same wrong program. That is no progress. Only below the two
// headers of a trace: in a diff the order of the lines with a `+` counts.
func anyOrder(text string) string {
	lines, inTrace := py.Splitlines(text), false
	for n := 0; n < len(lines); n++ {
		if inTrace {
			end := n
			for end < len(lines) && strings.HasPrefix(lines[end], "+") {
				end++
			}
			slices.Sort(lines[n:end])
		}
		inTrace = strings.HasSuffix(lines[n], " one that failed:")
	}
	return strings.Join(lines, "\n")
}

// isProgram: source code, which is written and not the result of a command.
func isProgram(name string) bool {
	return slices.Contains([]string{".py", ".sh", ".js", ".ts", ".rb", ".go", ".pl", ".php", ".lua", ".c", ".rs", ".java", ".html", ".css", bloodEnding}, filepath.Ext(name))
}

// passedSecond: the check passed when failure measured it again. Asked once.
func (w *Worker) passedSecond() bool {
	passed := w.passedAgain
	w.passedAgain = false
	return passed
}

// A command that can only look: nothing it does can finish a step.
var looker = py.Compile(`^\s*(ls|cat|which|find|head|tail|grep|echo|pwd|file|stat|wc|type|whereis|tree|du|df|whoami|uname|date|id|env|printenv|true|` +
	`blood (guide|map|show)|command -v|pip3? (list|show|freeze)|python3? (-V|--version))(\s|$)`)

// nowhere is a `>` that writes no file. With it `blood guide 2>&1 | head` was taken for work: a 40B model with a program that ran, and
// one mistake left in it that it had named itself, read the guide of its language in 29 of 48 turns.
var nowhere = py.Compile(`[012&]?>\s*/dev/null|[012]?>&[012]`)

// looksOnly: a look into files, or a command made of lookers only that writes nowhere.
func looksOnly(action *actions.Action) bool {
	switch action.Tool {
	case "read_file", "list", "search":
		return true
	case "run":
		command := action.Get("command")
		command = nowhere.Sub("", command)
		if strings.ContainsAny(command, ">`$") {
			return false
		}
		for _, part := range strings.Split(commandEnd.Sub(";", strings.ReplaceAll(command, "||", ";")), ";") {
			part, _, _ = strings.Cut(part, "|") // what it pipes into only filters
			if py.Strip(part) != "" && looker.Search(part) == nil {
				return false
			}
		}
		return true
	}
	return false
}

// common is the part of two outputs that is in both.
func common(a, b string) string {
	if a == b {
		return a
	}
	one, two := py.Split(a), py.Split(b)
	if len(one) == len(two) {
		for n := range one {
			if one[n] != two[n] {
				one[n] = "#"
			}
		}
		return strings.Join(one, " ")
	}
	left := map[string]int{} // more or fewer words: whole lines, wherever they are
	for _, line := range py.Splitlines(b) {
		left[line]++
	}
	return strings.Join(keepIf(py.Splitlines(a), func(line string) bool {
		left[line]--
		return left[line] >= 0
	}), "\n")
}
