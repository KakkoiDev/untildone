package worker

import (
	"regexp"
	"slices"

	"github.com/KakkoiDev/untildone/internal/task"
)

const testCommand = `(?:blood test|(?:python3? -m )?pytest|python3? -m unittest)\b[^&|;(){}]*`

var (
	runsTheTests = regexp.MustCompile(`(?:^|[\s;&|(])` + testCommand)
	testsAtEnd   = regexp.MustCompile(`\s*&&\s*` + testCommand + `$`)
	testsBefore  = regexp.MustCompile(`(^|&&\s*)` + testCommand + `&&\s*`)
)

// beforeTheTests takes the tests out of a proposed check while they are still to be written by a later step: nothing that this step
// does can make them pass. A 40B model proposed `blood run -- 1 | grep -q I && ... && blood test` for its program in five runs of
// five, with the tests in the step behind it. The program was right after a minute, `blood test` said "no matching tests", and the
// model repaired the right program until the time was over, or until it had written the tests out of turn.
//
// What is left is the check; the later step runs the tests. why is set when they cannot be taken out, or when nothing is left.
func (w *Worker) beforeTheTests(step *task.Step, check string) (left, why string) {
	if ruleOff("later-tests") || !runsTheTests.MatchString(check) || slices.ContainsFunc(asksFor(step.Text), isTest) {
		return check, ""
	}
	name := ""
	for _, later := range w.state.Steps {
		if later.ID > step.ID && later.Status != "done" {
			for _, made := range asksFor(later.Text) {
				if isTest(made) && !w.exists(made) {
					name = made
				}
			}
		}
	}
	if name == "" {
		return check, ""
	}
	left = testsAtEnd.ReplaceAllString(testsBefore.ReplaceAllString(check, "$1"), "")
	if runsTheTests.MatchString(left) {
		return check, "it runs the tests, and a later step writes them (" + name + ")"
	}
	return left, ""
}
