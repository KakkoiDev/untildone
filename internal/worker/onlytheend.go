package worker

import (
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// The rule only-the-end. A program had to end with exit code 1 after an error, and the script of the person ended with such a call:
// `bash wrong.sh | diff - wrong.out` passes in their shell, and never here, where a command in front of a | that ends with an error fails the
// check (pipefail). The program was right. The model found out why and could do nothing, for 72 turns in two steps, and the report only said that
// the check printed nothing. The check stays as strict as it is and the step is not done: it is left sooner, and the person is told why.

const triesForTheEnd = 2 // a program that ends wrongly by mistake can be repaired, and the check says where it ended

// onlyTheEnd: the check finds nothing wrong in what it looks at and nothing else was printed, as a program that breaks off would do; it fails
// because a command in front of a | ended with an error.
func (w *Worker) onlyTheEnd(step *task.Step) bool {
	if ruleOff("only-the-end") || !strings.Contains(step.Check, "|") || w.cfg.Over(0) {
		return false
	}
	// As in onlyTheExit: what it made after a place where it stopped before would let the real check pass, so one that changes files says nothing.
	if w.judge("set +o pipefail; "+step.Check) != alreadyPasses {
		return false
	}
	code, output := w.space.Prove("set +o pipefail; "+step.Check, w.cfg.CheckTimeout, false)
	return code == 0 && py.Strip(output) == ""
}

// EndsAsItMay is the check of a person in which the command in front of the | may end as it likes; "" when it is not plain how to write that.
func EndsAsItMay(check string) string {
	front, rest, _ := strings.Cut(check, "|")
	if front = py.Strip(front); front == "" || strings.ContainsAny(check, "\n;&{}()'\"`\\") || strings.Contains(rest, "|") {
		return ""
	}
	return "{ " + front + " || true; } | " + py.Strip(rest)
}
