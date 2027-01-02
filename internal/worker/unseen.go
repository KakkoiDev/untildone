package worker

import (
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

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
	mostDecided   = 3    // commands of one case that are asked about with thinking, also when the time for the look is over
	mostPrinted   = 2500 // characters of an output that is asked about
	nothingShown  = "(nothing)"
	leftOpen      = "(the TASK leaves this open)" // an answer of the rule task-decides, and how the third reader sees it
)

var makesFiles = regexp.MustCompile(`^(?:printf|echo|mkdir|touch|rm|cp|mv|cd)\b`)

// onlyPrepares: a command that makes files for a case and does not start the program prints nothing, and that is no mistake. Judges gave the answer of
// the program for the `printf` in front of it; what came after was cut off, and no program could pass the rest.
func onlyPrepares(command, about string) bool {
	start := startOf(about)
	return start != nil && makesFiles.MatchString(command) && !strings.Contains(command, filepath.Base(start[1])) && !ruleOff("case-runs-it")
}

// firstWrong gives the number of the first command that prints something wrong, and what it must print. 0: none was found.
//
// The rule third-judge: of a return by somebody who is no member, one of the two answers was "error: not lent", as the task says, and the other what the
// program printed. Two that did not agree counted as "the program is right", and a library with that mistake was a SUCCESS. In saved runs 15 of 324
// pairs parted like this. Now a third answer decides; when it says something else again, w.torn is set, and the case is left to the person.
func (w *Worker) firstWrong(about string, steps, printed, hint []string, fails func(int) bool) (int, string) {
	w.torn, w.parted, w.silent = false, nil, false
	at, right := w.firstFound(about, steps, printed, hint, fails)
	if at > 0 || w.parted == nil {
		return at, right
	}
	at = w.parted.at
	shown, _ := echoed(steps[at-1], withoutEmpty(printed[at-1]))
	_, right = echoed(steps[at-1], w.parted.expected)
	w.torn = true
	return at, below(shown, right)
}

// parted is a command about which the answers do not agree, and what the program did not print there.
type parted struct {
	at       int
	expected string
}

func (w *Worker) firstFound(about string, steps, printed, hint []string, fails func(int) bool) (int, string) {
	printed = slices.Clone(printed)
	for i := range printed {
		printed[i] = withoutEmpty(printed[i])
	}
	run := func(many int) string {
		out := "These commands are run one after the other in a copy of the project folder:\n"
		for i, command := range steps[:many] {
			out += fmt.Sprintf("%d. %s\n", i+1, command)
		}
		return out
	}
	missing, is := linesMissing(steps, printed, hint)
	if one, more := linesTooMany(steps, printed, hint); more {
		missing, is = []suspect{one}, true
	}
	for _, one := range missing {
		shown, own := echoed(steps[one.at-1], printed[one.at-1])
		if own == "" && (onlyPrepares(steps[one.at-1], about) || !ruleOff("silent-refusal") && fails(one.at)) || w.cfg.Over(0) {
			continue
		}
		if n, right := w.decided(about+run(one.at), steps[one.at-1], one.at, one.expected, own); n > 0 {
			if _, right = echoed(steps[one.at-1], right); right != own {
				return one.at, below(shown, right)
			}
		}
	}
	settled := 0 // the command that the case names, when the program is right there
	if at, expected := hinted(steps, printed, hint); at > 0 && !is && !ruleOff("hinted") {
		shown, own := echoed(steps[at-1], printed[at-1])
		if own == "" && !ruleOff("silent-refusal") && fails(at) {
			return 0, ""
		}
		if n, right := w.decided(about+run(at), steps[at-1], at, expected, own); n > 0 {
			if _, right = echoed(steps[at-1], right); right != own {
				return at, below(shown, right)
			}
		}
		if ruleOff("every-suspect") {
			return 0, ""
		}
		settled = at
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
	for answer := range w.judged(request{quiet: true}, prompt, object(shape), answersUnseen) {
		for i := range steps {
			if entry, ok := answer.Get(strconv.Itoa(i + 1)).(*py.Object); ok {
				said[i][withoutEmpty(strings.Join(stringsOf(entry.Get("prints")), "\n"))]++
			}
		}
	}
	if !slices.ContainsFunc(said, func(votes map[string]int) bool { return len(votes) > 0 }) {
		w.noAnswer(strings.Join(steps, "\n"))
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
		if i+1 <= settled { // before it the program printed what the case expects
			continue
		}
		for expected, many := range suspected(votes, own) {
			if many*2 > answersUnseen && expected != own || !ruleOff("every-suspect") {
				if asked >= mostDecided && time.Now().After(w.casesUntil) && !ruleOff("every-suspect") && !w.cfg.Over(0) { // not all of it was looked at
					w.silent = true
					return 0, ""
				}
				// The rule silent-refusal: `add-book Dune Frank Herbert 1` without quotes has four values, and the program that wants three ended
				// without a word. Told of the four, a 40B model still said four times of four that it must print "book 1". What crashes says so.
				if own == "" && !ruleOff("silent-refusal") && fails(i+1) {
					return 0, ""
				}
				// The rule all-commands: a 40B model expected "book ID 1" of the second command, and was talked out of it. That was the end of the case,
				// and the fifth command, of which it had said rightly what the program does wrong, was never looked at.
				at, right := w.decided(about+run(i+1), steps[i], i+1, expected, own)
				if _, right = echoed(steps[i], right); at > 0 && right != own {
					return at, below(shown, right)
				}
				if ruleOff("all-commands") {
					return 0, ""
				}
				if asked++; asked >= mostDecided && ruleOff("every-suspect") || w.cfg.Over(0) {
					return 0, ""
				}
			}
		}
	}
	return 0, ""
}

// suspected is what most of the answers without the program expect of a command, when the program did not print it; empty when most of them expect what
// it printed.
//
// The rule every-suspect: two of three answers said that the program is wrong, each in its own words, and that was no majority; the program was right for
// three commands, and the fourth was never asked about; the case named a mistake where there was none, and what came after it was not looked at. Each
// time the program counted as right. Whoever says something else of a command makes it one that is asked about.
func suspected(votes map[string]int, own string) map[string]int {
	if ruleOff("every-suspect") {
		return votes
	}
	most, found := 0, ""
	for _, expected := range slices.Sorted(maps.Keys(votes)) {
		if expected != own && votes[expected] > most {
			most, found = votes[expected], expected
		}
	}
	if most == 0 || votes[own]*2 > answersUnseen {
		return nil
	}
	return map[string]int{found: most}
}

// noAnswer, the rule no-answer: nobody has said what this command must print. An answer was cut in its middle, had no form, or filled all the room that it
// had, and when nothing else spoke against the program it was taken to be right. So each question is asked once more, and when that brings nothing
// either, the case is not judged: the look goes on with its rule, and what nobody can judge even then makes the run UNPROVEN.
func (w *Worker) noAnswer(command string) {
	if !ruleOff("no-answer") && !w.cfg.Over(0) {
		w.silent = true
		w.log("no_answer", "command", command)
	}
}

// decided asks twice what one command must print.
func (w *Worker) decided(about, command string, number int, expected, printed string) (int, string) {
	show := func(out string) string {
		if out == "" {
			return nothingShown
		}
		return clip(out, mostPrinted)
	}
	many, longest := answerRoom(asSpelled(expected), asSpelled(printed))
	// The rule task-decides. A list that holds itself was printed. Both judges wrote that the task has no rule for that and that only the line before it
	// is fixed, and all they could answer with was that line: a program that prints anything there could not pass. So they can say that it is left open.
	// Who says so does not speak against the program, and does not take back what another one says against it either: then the third one decides.
	ask, form := "", py.NewObject("because", text(5, 400))
	if !ruleOff("task-decides") {
		ask = " `decided` is `no` when the TASK leaves open what one of these lines is, so that two programs that both do what it says could print something else there."
		form.Set("decided", oneOf("yes", "no"))
	}
	form.Set("prints", lines(0, longest, 0, many))
	isOpen := func(answer *py.Object) bool {
		if answer.Get("decided") != "no" {
			return false
		}
		w.log("left_open", "command", command, "because", answer.Get("because"))
		return true
	}
	var answers, reasons []string
	tries := 2
	if ruleOff("no-answer") {
		tries = 1
	}
	for _, pair := range [][2]string{{expected, printed}, {printed, expected}} {
		prompt := about + fmt.Sprintf("\nTwo programs were written for this TASK. They print the same up to command %d. For command %d, `%s`,\n\nA prints:\n%s\n\nB prints:\n%s\n\n"+
			"One of them may be right, or none. What must command %d print by the TASK? First say in `because` what the commands before it have done to what this one works with, "+
			"and which rule of the TASK decides it. `prints` are the lines that command %d must print, exactly, and an empty list for nothing.%s",
			number, number, command, show(pair[0]), show(pair[1]), number, number, ask)
		for answer := range w.judged(request{}, prompt, object(form), tries) {
			if isOpen(answer) {
				answers, reasons = append(answers, leftOpen), append(reasons, answer.String("because"))
				break
			}
			said := stringsOf(answer.Get("prints"))
			if !answer.Has("prints") && tries > 1 {
				continue
			}
			if !wholeAnswer(said, many, longest, expected, printed) {
				if tries > 1 {
					continue
				}
				return 0, ""
			}
			right := withoutEmpty(strings.Join(said, "\n"))
			if right != printed && endsUnseen(right) {
				return 0, ""
			}
			// The rule nothing-said: the harness writes "(nothing)" for an output without a line, and who judges says it back in these words.
			if right == nothingShown && (expected == "" || printed == "") && !strings.Contains(w.state.Goal, nothingShown) && !ruleOff("nothing-said") {
				right = ""
			}
			if !ruleOff("any-two-answers") { // the line of the case that one answer repeats and the other leaves out is no difference
				_, right = echoed(command, right)
			}
			answers, reasons = append(answers, right), append(reasons, answer.String("because"))
			break
		}
	}
	if len(answers) < 2 {
		w.noAnswer(command)
		return 0, ""
	}
	// The rule any-two-answers: a third answer was asked for only when one of the two was the program's and the other what had been expected. Two answers that
	// both spoke against the program, in other words, did not agree either, and counted as "the program is right". Now it is right when two of three say so.
	against := func(s string) bool { return s != printed && s != leftOpen }
	if !slices.ContainsFunc(answers, against) {
		return 0, ""
	}
	one := func(s string) bool { return s == expected || s == printed }
	open := slices.Contains(answers, leftOpen)
	if len(answers) == 2 && answers[0] != answers[1] && (open || one(answers[0]) && one(answers[1]) || !ruleOff("any-two-answers")) && !ruleOff("third-judge") {
		if answers[1] == printed { // what the program printed comes first
			slices.Reverse(answers)
			slices.Reverse(reasons)
		}
		third := ""
		prompt := about + fmt.Sprintf("\nTwo readers of the TASK do not agree what command %d, `%s`, must print.\n\nOne says:\n%s\nbecause: %s\n\nThe other says:\n%s\nbecause: %s\n\n"+
			"Look for the sentence of the TASK that is about this command and decides it, and write it down in `because`. `prints` are the lines that command %d must print by that sentence, exactly, "+
			"and an empty list for nothing.%s", number, command, show(answers[0]), reasons[0], show(answers[1]), reasons[1], number, ask)
		for answer := range w.judged(request{}, prompt, object(form), 1) {
			if isOpen(answer) {
				if !against(answers[0]) || !against(answers[1]) { // two of three do not speak against the program
					return 0, ""
				}
				break
			}
			third = withoutEmpty(strings.Join(stringsOf(answer.Get("prints")), "\n"))
			if third == nothingShown && !one(third) {
				third = ""
			}
			if !ruleOff("any-two-answers") { // as of the two answers: with the line of the case in it the third one agreed with nobody
				_, third = echoed(command, third)
			}
			w.log("third_judge", "command", command, "one", answers[0], "other", answers[1], "says", third)
			if slices.Contains(answers, third) && third != printed {
				return number, third
			} else if third == printed && (answers[0] == printed || open) {
				return 0, ""
			}
		}
		if w.parted == nil && !w.cfg.Over(0) {
			for _, said := range []string{expected, answers[1], answers[0]} { // what one of them has said against the program, if it is not silence: no check can want that alone
				if slices.Contains(answers, said) && against(said) && (w.parted == nil || w.parted.expected == "") {
					w.parted = &parted{number, said}
				}
			}
		}
		return 0, ""
	}
	if len(answers) != 2 || answers[0] != answers[1] {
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

// notJudged: nobody can say whether this output is right, as the question does not show all of it, or a line is longer than an answer can be.
func notJudged(printed string) bool {
	return !ruleOff("whole-answer") && (py.Len(printed) > mostPrinted || slices.ContainsFunc(py.Splitlines(printed), func(row string) bool { return py.Len(row) > 1000 }))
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

// withoutEmpty leaves out the empty lines, as every check does (sameAs): where only these are not the same, nothing is wrong.
func withoutEmpty(out string) string {
	return strings.Join(keepIf(strings.Split(out, "\n"), func(line string) bool { return py.Strip(line) != "" }), "\n")
}

// eachPrints is what each command prints, when `so` runs the first n of them. False when it is not the same every time.
func eachPrints(many int, so func(n int) (string, bool)) ([]string, bool) {
	var out, before []string
	for n := 1; n <= many; n++ {
		text, good := so(n)
		rows := printedLines(text)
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
	// `show() { echo "> $*"; python3 show.py "$@"; }; show d` makes the helper and uses it in one line: what it repeats is the last command.
	repeats := func(command string) bool {
		_, arguments, _ := strings.Cut(plain(command), " ")
		return said == plain(command) || said == arguments
	}
	last := command[strings.LastIndex(command, ";")+1:]
	if said = plain(said); !marked || said == "" || !repeats(command) && !repeats(last) || ruleOff("case-echo") {
		return "", printed
	}
	if more {
		first += "\n"
	}
	return first, rest
}

// below puts what a command must print under the line that echoed took off. That line had no end when the program printed nothing after it, and
// `> top 1` and `1 Dune` became one line.
func below(line, right string) string {
	if line != "" && right != "" && !strings.HasSuffix(line, "\n") {
		line += "\n"
	}
	return line + right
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

// suspect is a command of a case, and what the case expects of it.
type suspect struct {
	at       int
	expected string
}

// linesMissing, the rule lines-missing: the case expects all that the program printed, and lines more somewhere between. Of a program that left out
// the last line, hinted said that it printed just what the case expects, and the model was told so; of one that should have said "added" and was
// silent, it asked about the next command, which was right. Both were a false SUCCESS. Whose the lines are is not known: of the last command
// before them that printed something, of the one that was silent since (of several nobody can say which), or of the one that comes after. So
// these are asked about in this order, and when it is none of them the answers without the program decide. False: it is not that kind of difference.
func linesMissing(steps, printed, hint []string) (found []suspect, is bool) {
	if ruleOff("lines-missing") || ruleOff("hinted") {
		return nil, false
	}
	full := func(text string) []string {
		return keepIf(strings.Split(text, "\n"), func(line string) bool { return line != "" })
	}
	left, last := full(strings.Join(hint, "\n")), 0
	var silent []int
	at := 0
	for ; at < len(steps); at++ {
		_, rest := echoed(steps[at], strings.Join(left, "\n"))
		_, own := echoed(steps[at], printed[at])
		lines := full(own)
		if rows := full(rest); len(rows) >= len(lines) && slices.Equal(rows[:len(lines)], lines) {
			if left = rows[len(lines):]; len(lines) == 0 {
				silent = append(silent, at+1)
			} else {
				last, silent = at+1, nil
			}
			continue
		}
		break
	}
	after := full(strings.Join(printed[at:], "\n"))
	many := len(left) - len(after)
	if many <= 0 || !slices.Equal(left[many:], after) || last == 0 && len(silent) == 0 {
		return nil, false
	}
	more := strings.Join(left[:many], "\n")
	if last > 0 {
		_, own := echoed(steps[last-1], printed[last-1])
		found = append(found, suspect{last, own + "\n" + more})
	}
	if len(silent) == 1 {
		found = append(found, suspect{silent[0], more})
	}
	if at < len(steps) {
		_, own := echoed(steps[at], printed[at])
		found = append(found, suspect{at + 1, more + "\n" + own})
	}
	return found, true
}

// linesTooMany, the rule lines-too-many: the case expects all that the program printed but the lines of one command, after which nothing comes any
// more. Between two other commands hinted saw that; at the end it took the answer for one that stops early, and the model was told that the program
// printed exactly what it said. Which of the two it is, the questions of decided find out. Of several such commands nobody can say which is meant.
func linesTooMany(steps, printed, hint []string) (one suspect, is bool) {
	if ruleOff("lines-too-many") || ruleOff("hinted") {
		return suspect{}, false
	}
	full := func(text string) []string {
		return keepIf(strings.Split(text, "\n"), func(line string) bool { return line != "" })
	}
	left := full(strings.Join(hint, "\n"))
	for i, command := range steps {
		_, rest := echoed(command, strings.Join(left, "\n"))
		_, own := echoed(command, printed[i])
		lines := full(own)
		left = full(rest)
		if len(lines) > 0 && len(left) == 0 {
			if one.at > 0 {
				return suspect{}, false
			}
			one = suspect{at: i + 1}
			continue
		}
		if len(left) < len(lines) || !slices.Equal(left[:len(lines)], lines) {
			return suspect{}, false
		}
		left = left[len(lines):]
	}
	return one, one.at > 0 && len(left) == 0
}
