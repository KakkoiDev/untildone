package worker

import (
	"regexp"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
)

// The rule ends-seen. "When a line is bad, the exit code is 1": the case of the model is a list of commands, and only what they print is looked at. A
// program that printed the right message and ended with 0 passed the case for that very rule, and the run was a SUCCESS that said "3 of the 3 rules".
// So when the rule speaks of an exit code, the case prints with which one the program ended, after each start of it. Then it is judged like
// any other line. A rule that does not speak of it is tried as before.
//
// The rule errors-seen is the same for "it prints `error: division by zero` to standard error": a case has both outputs in one, so a program that wrote
// its message to the normal output, where the next program reads it as an answer, passed the case for that rule.

var (
	speaksOfEnd = regexp.MustCompile(`(?i)\b(?:exit|return|status)[ -](?:code|status)s?\b|\bexit(?:s|ed)?(?: itself)? with [0-9]`)
	endLine     = regexp.MustCompile(`^exit code \d+$`)
	isJoined    = regexp.MustCompile(`[|&<(){}\n]`)
)

const (
	showsEnd   = `; echo "exit code $?"`
	setsAway   = ` 2> "$folder.errors"` // beside the copy, where no program that lists its folder finds it
	showsThem  = `; sed 's/^/standard error: /' "$folder.errors"; rm -f "$folder.errors"`
	onError    = "standard error: "
	errorsTold = " After what such a command prints to the normal output come the lines that it wrote to standard error, each with `standard error: ` in front, also in `must_print`."
	endsTold   = " After each command that starts the program, its exit code is printed on a line of its own, such as `exit code 0`, and `must_print` has these lines as well."
)

// aboutEnd: this rule says with which exit code the program ends.
func aboutEnd(rule string) bool {
	return !ruleOff("ends-seen") && (speaksOfEnd.MatchString(rule) || exitCode.MatchString(rule))
}

// aboutErrors: this rule says what the program writes to standard error.
func aboutErrors(rule string) bool { return !ruleOff("errors-seen") && onStderr.MatchString(rule) }

// endsAreTold is what the model hears of these lines when it writes the case.
func endsAreTold(rule string) (told string) {
	if aboutEnd(rule) {
		told = endsTold
	}
	if aboutErrors(rule) {
		told += errorsTold
	}
	return told
}

// withEnds are the commands of a case for this rule: those that start the program, and nothing behind it, say how it ended, and what it wrote where.
// programs are those that this run wrote, in any language: of a shell script that ended with the wrong code nothing was seen as long as only the start
// of a Python program was known.
func withEnds(rule string, steps, programs []string) []string {
	end, errors := aboutEnd(rule), aboutErrors(rule)
	if !end && !errors {
		return steps
	}
	out := slices.Clone(steps)
	for i, step := range steps {
		if startsLast(step, programs) {
			if errors {
				out[i] = strings.TrimSuffix(out[i], " 2>&1") + setsAway
			}
			if end {
				out[i] += showsEnd
			}
			if errors {
				out[i] += showsThem
			}
		}
	}
	return out
}

var runsPrograms = regexp.MustCompile(`^(?:python[\d.]*|bash|sh|zsh|node|ruby|perl|php)$`)

// startsLast: the last command of this line is a start of a program, by itself: of `python3 a.py | head` the end is the one of head.
func startsLast(step string, programs []string) bool {
	bare := caseTexts.ReplaceAllStringFunc(step, func(text string) string { return strings.Repeat("x", len(text)) })
	last := bare[strings.LastIndex(bare, ";")+1:]
	words := strings.Fields(last)
	for len(words) > 0 && setsValue.MatchString(words[0]) {
		words = words[1:]
	}
	if len(words) == 0 || isJoined.MatchString(strings.ReplaceAll(last, "2>&1", "")) {
		return false
	}
	name, itself := strings.CutPrefix(words[0], "./")
	if !itself && len(words) > 1 && runsPrograms.MatchString(words[0]) {
		name, itself = strings.TrimPrefix(words[1], "./"), true
	}
	return itself && slices.Contains(programs, name)
}

// endsOf is withEnds for the programs of this run; the scripts of the person start them, and are none.
func (w *Worker) endsOf(rule string, steps []string) []string {
	return withEnds(rule, steps, keepIf(w.programs(), func(name string) bool { return !w.space.IsProtected(name) }))
}

// inOne is what a case printed without the marks of errors-seen: a crash is known by how its line begins.
func inOne(printed string) string {
	if ruleOff("errors-seen") {
		return printed
	}
	return strings.TrimPrefix(strings.ReplaceAll(printed, "\n"+onError, "\n"), onError)
}

// withoutEnds is the case as the example of the person would have it, which does not show how the program ended.
func withoutEnds(rule string, found *py.Object) *py.Object {
	if !aboutEnd(rule) && !aboutErrors(rule) {
		return found
	}
	files, _ := found.Get("files").([]any)
	now := withFiles(found, files)
	rows := []any{}
	for _, row := range stringsOf(found.Get("must_print")) {
		if !endLine.MatchString(row) {
			rows = append(rows, inOne(row))
		}
	}
	now.Set("must_print", rows)
	return now
}
