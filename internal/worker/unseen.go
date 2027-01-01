package worker

import (
	"fmt"
	"path/filepath"
	"regexp"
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

const (
	answersUnseen = 3
	mostDecided   = 3    // commands of one case that are asked about with thinking
	mostPrinted   = 2500 // characters of an output that is asked about
)

var makesFiles = regexp.MustCompile(`^(?:printf|echo|mkdir|touch|rm|cp|mv|cd)\b`)

// onlyPrepares: a command that makes files for a case and does not start the program prints nothing, and that is no mistake. Judges gave the answer of
// the program for the `printf` in front of it; what came after was cut off, and no program could pass the rest.
func onlyPrepares(command, about string) bool {
	start := startOf(about)
	return start != nil && makesFiles.MatchString(command) && !strings.Contains(command, filepath.Base(start[1])) && !ruleOff("case-runs-it")
}

// firstWrong gives the number of the first command that prints something wrong, and what it must print. 0: none was found.
func (w *Worker) firstWrong(about string, steps, printed, hint []string, fails func(int) bool) (int, string) {
	run := func(many int) string {
		out := "These commands are run one after the other in a copy of the project folder:\n"
		for i, command := range steps[:many] {
			out += fmt.Sprintf("%d. %s\n", i+1, command)
		}
		return out
	}
	if at, expected := hinted(steps, printed, hint); at > 0 && !ruleOff("hinted") {
		shown, own := echoed(steps[at-1], printed[at-1])
		if own == "" && !ruleOff("silent-refusal") && fails(at) {
			return 0, ""
		}
		if n, right := w.decided(about+run(at), steps[at-1], at, expected, own); n > 0 {
			if _, right = echoed(steps[at-1], right); right != own {
				return at, shown + right
			}
		}
		return 0, ""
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
	asked := 0
	for i, votes := range said {
		shown, own := echoed(steps[i], printed[i])
		if own == "" && onlyPrepares(steps[i], about) {
			continue
		}
		if shown != "" { // what is expected may have the line of the case in it, or not
			fair := map[string]int{}
			for expected, many := range votes {
				_, rest := echoed(steps[i], expected)
				fair[rest] += many
			}
			votes = fair
		}
		for expected, many := range votes {
			if many*2 > answersUnseen && expected != own {
				// The rule silent-refusal: `add-book Dune Frank Herbert 1` without quotes has four values, and the program that wants three ended
				// without a word. Told of the four, a 40B model still said four times of four that it must print "book 1". What crashes says so.
				if own == "" && !ruleOff("silent-refusal") && fails(i+1) {
					return 0, ""
				}
				// The rule all-commands: a 40B model expected "book ID 1" of the second command, and was talked out of it. That was the end of the case,
				// and the fifth command, of which it had said rightly what the program does wrong, was never looked at.
				at, right := w.decided(about+run(i+1), steps[i], i+1, expected, own)
				if _, right = echoed(steps[i], right); at > 0 && right != own {
					return at, shown + right
				}
				if ruleOff("all-commands") {
					return 0, ""
				}
				if asked++; asked >= mostDecided || w.cfg.Over(0) {
					return 0, ""
				}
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
		return clip(out, mostPrinted)
	}
	many, longest := answerRoom(expected, printed)
	var answers []string
	for _, pair := range [][2]string{{expected, printed}, {printed, expected}} {
		prompt := about + fmt.Sprintf("\nTwo programs were written for this TASK. They print the same up to command %d. For command %d, `%s`,\n\nA prints:\n%s\n\nB prints:\n%s\n\n"+
			"One of them may be right, or none. What must command %d print by the TASK? First say in `because` what the commands before it have done to what this one works with, "+
			"and which rule of the TASK decides it. `prints` are the lines that command %d must print, exactly, and an empty list for nothing.",
			number, number, command, show(pair[0]), show(pair[1]), number, number)
		for answer := range w.forms(request{}, prompt, object(py.NewObject("because", text(5, 400), "prints", lines(0, longest, 0, many))), 1) {
			said := stringsOf(answer.Get("prints"))
			if !wholeAnswer(said, many, longest, expected, printed) {
				return 0, ""
			}
			answers = append(answers, strings.Join(said, "\n"))
		}
	}
	if len(answers) != 2 || answers[0] != answers[1] || answers[0] == printed {
		return 0, ""
	}
	return number, answers[0]
}

// The rule whole-answer: an answer had room for 20 lines of 200 characters. Of a program that rightly prints 25 lines, both answers were cut at the
// same place, so they agreed with each other and not with the program: no program could pass that case. So there is room for more lines, and longer
// ones, than were shown. What fills its room all the same may go on, and of an output that was too long to be shown whole a copy has a hole in it:
// neither is an answer.
func answerRoom(shown ...string) (many, longest int) {
	many, longest = 20, 200
	if ruleOff("whole-answer") {
		return many, longest
	}
	for _, out := range shown {
		rows := strings.Split(out, "\n")
		many = max(many, min(100, len(rows)+5))
		for _, row := range rows {
			longest = max(longest, min(1000, py.Len(row)+50))
		}
	}
	return many, longest
}

func wholeAnswer(said []string, many, longest int, shown ...string) bool {
	if ruleOff("whole-answer") || len(said) == 0 {
		return true
	}
	if len(said) >= many || slices.ContainsFunc(said, func(row string) bool { return py.Len(row) >= longest }) {
		return false
	}
	return !slices.ContainsFunc(shown, func(out string) bool {
		rows := strings.Split(out, "\n")
		return py.Len(out) > mostPrinted && said[0] == rows[0] && said[len(said)-1] == rows[len(rows)-1]
	})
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

// echoed takes the first line off when it is only the command itself, printed by the case and not by the program: a 40B model began its case with
// `lib() { echo "> $*"; python3 library.py db "$@"; }`. The line that it had not expected made a program that was right look broken, with a test that
// no program can pass (the rule case-echo).
func echoed(command, printed string) (line, rest string) {
	first, rest, more := strings.Cut(printed, "\n")
	said, marked := strings.CutPrefix(first, "> ")
	if !marked {
		if said, marked = strings.CutPrefix(first, "$ "); !marked {
			said, marked = strings.CutPrefix(first, "+ ")
		}
	}
	plain := func(s string) string { return flat(strings.NewReplacer(`"`, "", "'", "", `\\`, "").Replace(s)) }
	_, arguments, _ := strings.Cut(plain(command), " ")
	if said = plain(said); !marked || said == "" || said != plain(command) && said != arguments || ruleOff("case-echo") {
		return "", printed
	}
	if more {
		first += "\n"
	}
	return first, rest
}

// hinted, the rule hinted: the first command where the case, as the model wrote it with the program in sight, expects something else than the program
// printed. A 40B model named a mistake rightly there, and one of its three answers without the program agreed, so the case was dropped. In 19 such
// places of a project whose right program is known, the two questions of decided alone found 6 of 7 mistakes, and called no right output wrong.
func hinted(steps, printed, hint []string) (int, string) {
	full := func(text string) []string {
		return keepIf(strings.Split(text, "\n"), func(line string) bool { return line != "" })
	}
	left := full(strings.Join(hint, "\n"))
	for i, command := range steps {
		_, rest := echoed(command, strings.Join(left, "\n"))
		left = full(rest)
		_, own := echoed(command, printed[i])
		lines := full(own)
		if len(left) >= len(lines) && slices.Equal(left[:len(lines)], lines) {
			left = left[len(lines):]
			continue
		}
		if len(left) == 0 { // it stopped to say what is printed
			return 0, ""
		}
		later := full(strings.Join(printed[i+1:], "\n"))
		if n := len(left) - len(later); len(later) > 0 && n >= 0 && slices.Equal(left[n:], later) {
			return i + 1, strings.Join(left[:n], "\n")
		}
		return i + 1, strings.Join(left[:min(len(left), max(1, len(lines)))], "\n")
	}
	return 0, ""
}
