package worker

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
)

// The rule unseen-program. Who has read a program expects what it prints: a 40B model wrote "the program names the member by its id and not
// by its name" about a real mistake, and then `error: 1 has this book` as the right output. The run ended with a SUCCESS that was false.
//
// So the case is still thought up with the program in sight, but what it must print is worked out by a model that sees only the task: three
// times without thinking, each command written down again beside its output (without that it lost count of the commands: 4 of 12 answers
// were right, and with it 12 of 12). Where two of the three expect something else than the program printed, that one command is asked about
// with thinking, twice, with both outputs in sight, the other way round the second time. The case stands when both answers are the same
// lines and not those of the program.

const answersUnseen = 3

// firstWrong gives the number of the first command that prints something wrong, and what it must print. 0: none was found.
func (w *Worker) firstWrong(about string, steps, printed []string) (int, string) {
	run := func(many int) string {
		out := "These commands are run one after the other in a copy of the project folder:\n"
		for i, command := range steps[:many] {
			out += fmt.Sprintf("%d. %s\n", i+1, command)
		}
		return out
	}
	shape := py.NewObject()
	for i, command := range steps {
		shape.Set(strconv.Itoa(i+1), object(py.NewObject("command", py.NewObject("const", command), "because", text(0, 200), "prints", lines(0, 200, 0, 20))))
	}
	prompt := about + "The program is finished and does exactly what the TASK says. " + run(len(steps)) +
		"\nWhat does each command print? Give one entry for each command, in this order. `because` is the rule of the TASK that decides it, with the values of this command " +
		"put in; `prints` are the lines, exactly, and an empty list when it prints nothing."
	said := make([]map[string]int, len(steps)) // for each command how often each output was expected
	for i := range said {
		said[i] = map[string]int{}
	}
	for answer := range w.forms(request{quiet: true}, prompt, object(shape), answersUnseen) {
		for i := range steps {
			if entry, ok := answer.Get(strconv.Itoa(i + 1)).(*py.Object); ok {
				said[i][strings.Join(stringsOf(entry.Get("prints")), "\n")]++
			}
		}
	}
	for i, votes := range said {
		for expected, many := range votes {
			if many*2 > answersUnseen && expected != printed[i] {
				return w.decided(about+run(i+1), steps[i], i+1, expected, printed[i])
			}
		}
	}
	return 0, ""
}

// decided asks twice what one command must print.
func (w *Worker) decided(about, command string, number int, expected, printed string) (int, string) {
	show := func(out string) string {
		if out == "" {
			return "(nothing)"
		}
		return clip(out, 2500)
	}
	var answers []string
	for _, pair := range [][2]string{{expected, printed}, {printed, expected}} {
		prompt := about + fmt.Sprintf("\nTwo programs were written for this TASK. They print the same up to command %d. For command %d, `%s`,\n\nA prints:\n%s\n\nB prints:\n%s\n\n"+
			"One of them may be right, or none. What must command %d print by the TASK? First say in `because` what the commands before it have done to what this one works with, "+
			"and which rule of the TASK decides it. `prints` are the lines that command %d must print, exactly, and an empty list for nothing.",
			number, number, command, show(pair[0]), show(pair[1]), number, number)
		for answer := range w.forms(request{}, prompt, object(py.NewObject("because", text(5, 400), "prints", lines(0, 200, 0, 20))), 1) {
			answers = append(answers, strings.Join(stringsOf(answer.Get("prints")), "\n"))
		}
	}
	if len(answers) != 2 || answers[0] != answers[1] || answers[0] == printed {
		return 0, ""
	}
	return number, answers[0]
}

// eachPrints is what each command prints, when `so` runs the first n of them. False when it is not the same every time.
func eachPrints(many int, so func(n int) (string, bool)) ([]string, bool) {
	var out, before []string
	for n := 1; n <= many; n++ {
		text, good := so(n)
		rows := py.Splitlines(strings.TrimRight(text, "\n"))
		if !good || len(rows) < len(before) || !slices.Equal(rows[:len(before)], before) {
			return nil, false
		}
		out, before = append(out, strings.Join(rows[len(before):], "\n")), rows
	}
	return out, true
}
