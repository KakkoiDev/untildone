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

var (
	speaksOfEnd = regexp.MustCompile(`(?i)\b(?:exit|return|status)[ -](?:code|status)s?\b|\bexit(?:s|ed)?(?: itself)? with [0-9]`)
	endLine     = regexp.MustCompile(`^exit code \d+$`)
	isJoined    = regexp.MustCompile(`[|&<(){}\n]`)
)

const (
	showsEnd = `; echo "exit code $?"`
	endsTold = " After each command that starts the program, its exit code is printed on a line of its own, such as `exit code 0`, and `must_print` has these lines as well."
)

// aboutEnd: this rule says with which exit code the program ends.
func aboutEnd(rule string) bool {
	return !ruleOff("ends-seen") && (speaksOfEnd.MatchString(rule) || exitCode.MatchString(rule))
}

// withEnds are the commands of a case for this rule: those that start the program, and nothing behind it, say how it ended.
func withEnds(rule string, steps, start []string) []string {
	if !aboutEnd(rule) || len(start) < 2 {
		return steps
	}
	out := slices.Clone(steps)
	for i, step := range steps {
		if startsLast(step, start) {
			out[i] += showsEnd
		}
	}
	return out
}

// startsLast: the last command of this line is a start of the program, by itself: of `python3 a.py | head` the end is the one of head.
func startsLast(step string, start []string) bool {
	bare := caseTexts.ReplaceAllStringFunc(step, func(text string) string { return strings.Repeat("x", len(text)) })
	last := bare[strings.LastIndex(bare, ";")+1:]
	words := strings.Fields(last)
	for len(words) > 0 && setsValue.MatchString(words[0]) {
		words = words[1:]
	}
	return !isJoined.MatchString(strings.ReplaceAll(last, "2>&1", "")) && len(words) > 1 && words[0] == start[0] && strings.TrimPrefix(words[1], "./") == strings.TrimPrefix(start[1], "./")
}

// withoutEnds is the case as the example of the person would have it, which does not show how the program ended.
func withoutEnds(rule string, found *py.Object) *py.Object {
	if !aboutEnd(rule) {
		return found
	}
	files, _ := found.Get("files").([]any)
	now := withFiles(found, files)
	rows := []any{}
	for _, row := range stringsOf(found.Get("must_print")) {
		if !endLine.MatchString(row) {
			rows = append(rows, row)
		}
	}
	now.Set("must_print", rows)
	return now
}
