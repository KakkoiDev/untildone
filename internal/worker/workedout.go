package worker

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// The rule worked-out. Asked for a check, a 40B model wrote `blood run twins.blood -- . | grep -q 'box/a.txt box/b.txt box/c.txt'`
// in nine runs of nine, with "one", "two" and "two" as the content of the three files before its eyes. No right program passes
// that. Asked what the program prints for `box`, it gave the right lines each time. So the model says what to run and what must
// come out, and the harness makes the check of it: 20 checks of 20 were good on five tasks, against 7 of 20.
//
// What comes out can only be worked out from files that are shown whole; a log of which the start was shown gave numbers that were
// made up. And it is asked twice: only the lines that are in both answers are looked for.

const (
	shownOfAFile = 300 // characters of each example that the question shows
	shownInAll   = 1200
	mostWorked   = 4 // lines that are looked for
)

const askWorkedOut = "Give the shell `command` that runs the program on a file or a folder that FILES NOW names, by that name and not as `.`, and in `prints` " +
	"exactly what a right program prints for it, worked out from WHAT IS IN THEM. Nothing else in the command: no pipe, no grep, no `test`."

var notPlain = regexp.MustCompile("[|&;<>$`(){}\n]")

// workedOut settles a check of lines that the model worked out from the example files. false: there is none, and it is asked as before.
func (w *Worker) workedOut(step *task.Step, made, needs, about, program string) bool {
	if ruleOff("worked-out") || w.examples() == "" {
		return false
	}
	shape := object(py.NewObject("file", oneOf(program), "command", text(3, 160), "prints", text(1, 500)))
	var command string
	var agreed []string
	answers := 0
	for value := range w.forms(request{quiet: ruleOff("brief-thought"), brief: true}, about+askWorkedOut, shape, 2) { // each time with another seed
		now := strings.Trim(words(value.Get("command")), "` ")
		printed, _ := value.Get("prints").(string)
		lines := unique(keepIf(stripped(py.Splitlines(printed)), func(line string) bool { return line != "" }))
		if answers++; answers == 1 {
			command, agreed = now, lines
		} else {
			agreed = keepIf(agreed, func(line string) bool { return now == command && slices.Contains(lines, line) })
		}
		if len(agreed) == 0 || notPlain.MatchString(command) || !w.shownWhole(command, program) {
			return false
		}
	}
	if answers < 2 {
		return false
	}
	// A line that stands in the input is also printed by a program that only copies it.
	shown := stripped(py.Splitlines(w.examples()))
	own := func(line string) bool { return !slices.Contains(shown, line) }
	if !slices.ContainsFunc(agreed, own) {
		return false
	}
	agreed = firstOf(slices.Concat(keepIf(slices.Clone(agreed), own), keepIf(slices.Clone(agreed), func(line string) bool { return !own(line) })), mostWorked)
	parts := []string{}
	for _, line := range agreed {
		parts = append(parts, command+` | sed 's/[[:space:]]*$//' | grep -qxF -- `+py.Quote(line))
	}
	return w.take(step, made, needs, strings.Join(parts, " && "), "model")
}

func stripped(lines []string) (out []string) {
	for _, line := range lines {
		out = append(out, py.Strip(line))
	}
	return out
}

// shownWhole: the command names a file or a folder of the project, and the question held everything that is in it.
func (w *Worker) shownWhole(command, program string) bool {
	shown, found := w.examples(), false
	for _, word := range strings.Fields(command) {
		word = filepath.Clean(strings.Trim(word, `'"`))
		if word == "." || word == program || !w.exists(word) {
			if word == "." {
				return false // it holds the task and the files of the harness, too
			}
			continue
		}
		for _, path := range w.space.FilesN(100) {
			name := w.space.Rel(path)
			if name != word && !strings.HasPrefix(name, word+"/") {
				continue
			}
			content, good := readStrict(path)
			if !good || !strings.Contains(shown, "--- "+name+"\n"+py.Strip(content)+"\n") {
				return false
			}
			found = true
		}
	}
	return found
}
