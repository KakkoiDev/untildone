package worker

import (
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// The rule piped-refusal. `bash wrong.sh | diff - wrong.out` passes in the terminal of a person when the lines are the same, whatever bash wrong.sh ends
// with. Here it runs with pipefail, so that a program that breaks off after the right lines is not right. But when the last of those lines is a message
// for which the task wants exit code 1, every right program ends with 1, and none could pass: a model had the right output after one turn, looked for
// its mistake for 30 turns in each of two steps, and both were given up. The rule shown-refusal knew this for the checks that the harness writes.

// inPipes are the forms in which pipefail, and not the person, asks for the exit code of the program.
func inPipes() []*py.Regexp { return personForms().runs[:2] }

// asRun is the check of a step as it is run: in a check of the person a program may end with the exit code that the task ties to the last line of the
// answer. In a loop that counts for the answers that end so, and for no other.
func (w *Worker) asRun(step *task.Step) string {
	check := step.Check
	if step.CheckFrom == "file" {
		return w.butTaken(step)
	}
	if step.CheckFrom == "model" {
		return w.alsoGone(step)
	}
	if step.CheckFrom != "user" || ruleOff("piped-refusal") || ruleOff("shown-refusal") || ruleOff("plain-diff") {
		return check
	}
	messages, codes := messagesAt(w.state.Goal+"\n"+step.Text, exitCode)
	if len(messages) == 0 {
		return check
	}
	done := map[string]bool{}
	for _, form := range inPipes() {
		for _, m := range form.FindIter(step.Check) {
			command, answer := m.Group(1), m.Group(2)
			if done[m.Group(0)] {
				continue
			}
			done[m.Group(0)] = true
			var ends []string
			for _, name := range w.thereIn(step.Check, answer) {
				text, _ := os.ReadFile(under(w.space.Root, name))
				lines := keepIf(strings.Split(string(text), "\n"), func(line string) bool { return py.Strip(line) != "" })
				for n, message := range messages {
					if len(lines) > 0 && isMessage(strings.TrimRight(lines[len(lines)-1], " \t\r"), message) {
						ends = append(ends, py.Quote(codes[n]+":"+name))
					}
				}
			}
			if len(ends) > 0 {
				with := "{ " + command + endsAsSaid + answer + " in " + strings.Join(unique(ends), "|") + ") ;; *) false ;; esac; }"
				check = strings.ReplaceAll(check, m.Group(0), strings.Replace(m.Group(0), command, with, 1))
			}
		}
	}
	return check
}

var asksCase = regexp.MustCompile(`^\++ (?:case '?\d+:|false$)`)

const endsAsSaid = ` || case "$?:"`

// withoutCase is a trace without the line that asRun adds to it.
func withoutCase(trace string) string {
	return strings.Join(slices.DeleteFunc(strings.Split(trace, "\n"), func(line string) bool { return asksCase.MatchString(line) }), "\n")
}
