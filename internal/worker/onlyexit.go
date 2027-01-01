package worker

import (
	"regexp"
	"strings"
)

// OnlyExit begins what is said of a check that fails for an exit code alone (the rule only-exit). The report knows it by this.
const OnlyExit = "What is printed passes the check. It fails only because "

var (
	afterPipe = regexp.MustCompile(`\|\s*(\S*)`)
	differs   = regexp.MustCompile(`(?m)^\d+(?:,\d+)?[acd]\d+(?:,\d+)?$`)
)

// onlyTheExit: checks run with pipefail, so `python3 mini.py wrong.mini | diff - wrong.out` fails when the program ends with an error, also
// when the task says that it must and every line is right. A model saw only where the program had ended itself, and that nothing was printed by
// the check; what it could do about that was to break the task. The check stays as strict as it is. What is known is said: without the codes in
// front of the `|` it passes. Only when each `|` leads into a command that looks at what is printed: `pytest | tail` says nothing with its own code.
func (w *Worker) onlyTheExit(check, output string) string {
	pipes := afterPipe.FindAllStringSubmatch(strings.ReplaceAll(check, "||", ";"), -1)
	if ruleOff("only-exit") || ruleOff("clean-proposals") || len(pipes) == 0 || w.recheckCost >= 5 || w.cfg.Over(0) || differs.MatchString(output) || strings.Contains(output, "The program wrote over ") {
		return ""
	}
	for _, pipe := range pipes {
		switch pipe[1] {
		case "diff", "cmp", "grep", "egrep", "fgrep":
		default:
			return ""
		}
	}
	// Without the codes it goes on after a `&&` where it stopped before. What it made there let the real check pass the next time, so this is
	// tried like a check that the model proposes: everything is put back, and one that changes files says nothing.
	if w.judge("set +o pipefail; "+check) != alreadyPasses {
		return ""
	}
	return "\n" + OnlyExit + "a command in front of a `|` ends with an error code.\n" +
		"When the TASK says that it must end like that, this is right: keep it. Otherwise find out why it does not end with 0."
}
