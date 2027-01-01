package worker

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// savesOutput: "Then save what it prints for access.log in stats.txt", "Write the output of total.py to total.txt".
var savesOutput = regexp.MustCompile(`(?i)\b(?:save|write|store|put)\s+(?:what\s+\S+\s+prints|(?:the|its)\s+output)\b.*?\s(?:in|into|to)\s+["'` + "`" + `]?([` + letter + `./-]*[` + letter + `]\.\w{1,6})\b`)

// savedCheck is the rule saved-output: a step that saves what a program prints is checked by running the program, when the task shows the
// whole command. Asked for a check, a 40B model guessed the numbers, "404 2" where there are three; the right file failed it until the
// time was over. "" for any other step.
func (w *Worker) savedCheck(step *task.Step) string {
	if ruleOff("saved-output") {
		return ""
	}
	for _, sentence := range split(sentenceEnd, step.Text) {
		m := savesOutput.FindStringSubmatch(sentence)
		if m == nil {
			continue
		}
		if command := w.shownCommand(sentence); command != "" {
			return command + " > /dev/null && " + command + " | diff - " + py.Quote(m[1])
		}
	}
	return ""
}

// shownCommand is the one command in the task that starts a program with files that are all there; "" when there is none, or more than one.
// A file that the sentence names after "for" must be among them.
func (w *Worker) shownCommand(sentence string) string {
	var found []string
	for _, m := range inBackticks.FindAllStringSubmatch(w.state.Goal, -1) {
		words := strings.Fields(m[1])
		at := slices.IndexFunc(words, isProgramName)
		if at < 1 || strings.ContainsAny(m[1], "|;&<>$(){}*") || strings.Join(words[:at], " ") != runnerOf(words[at]) {
			continue
		}
		rest := slices.DeleteFunc(slices.Clone(words[at+1:]), func(word string) bool { return word == "--" })
		if len(rest) > 0 && !slices.ContainsFunc(rest, func(word string) bool { return !w.exists(word) }) {
			if wanted := forFile.FindStringSubmatch(sentence); wanted == nil || slices.ContainsFunc(rest, func(word string) bool { return filepath.Base(word) == filepath.Base(wanted[1]) }) {
				found = append(found, strings.Join(words, " "))
			}
		}
	}
	if found = unique(found); len(found) == 1 {
		return found[0]
	}
	return ""
}

var forFile = regexp.MustCompile(`\bfor\s+([` + letter + `./-]*[` + letter + `]\.\w{1,6})\b`)

// ownTests is the rule tests-stay: the check runs the tests that the step has to write. The harness made it, it can be passed, and it was
// dropped after ten tries as "perhaps impossible", with 500 of 600 seconds left.
func ownTests(step *task.Step) bool {
	return !ruleOff("tests-stay") && slices.ContainsFunc(asksFor(step.Text), func(name string) bool {
		return isTest(name) && step.Check == runsTests(name)
	})
}
