package worker

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// The rule shown-refusal. "It prints `not JSON` to standard error and ends with 1", and the example is a file that is no JSON. A comparison looks at
// what comes on the normal output of a program that ends with 0, so no right program could pass it: 62 turns, and FAILED.
//
// What the example shows is known before there is a program: when the answer has a line that the task gives as such a message, letter by letter,
// both outputs are compared, or that exit code is right too. An example without such a line is compared as before.

var (
	// "ends with 2 columns" is no exit code
	exitCode = regexp.MustCompile(`(?i)\b(?:(?:exit|return|status)[ -](?:code|status)(?: (?:of|is|must be|to))?|exits?(?: itself)?(?: with)?(?: (?:code|status))?|ends?(?: itself)? with(?: (?:code|status))?) ` +
		"`?([1-9][0-9]?)`?" + `(?:[.,;:)]|$| (?:and|when|if|for|on|after|but|then|instead)\b)`)
	onStderr = regexp.MustCompile(`(?i)\bstandard error\b|\bstderr\b|\berror (?:output|stream)\b`)
	literal  = regexp.MustCompile("`([^`\n]+)`")
	aName    = regexp.MustCompile(`\b[A-Z][A-Z0-9_]*\b`)

	partEnd = regexp.MustCompile(`[.!?] +|[;\n]+`)
)

// oneSaying: message and exit code belong together beyond doubt: "prints `not JSON` to standard error and ends with 1", and not "prints `ok`, or ends
// with 1 when it is none". Only then is a program wrong that ends with 0.
func oneSaying(goal, message, code string) bool {
	for _, clause := range partEnd.Split(goal, -1) {
		at := strings.Index(clause, "`"+message+"`")
		if at < 0 {
			continue
		}
		rest := clause[at+len(message)+2:]
		if m := exitCode.FindStringSubmatchIndex(rest); m != nil && rest[m[2]:m[3]] == code && onlyAnd.MatchString(rest[:m[0]]) {
			return true
		}
	}
	return false
}

var onlyAnd = regexp.MustCompile("(?i)^(?: (?:to|on) (?:the )?(?:standard error|stderr))?,? and (?:then )?(?:it )?$")

// messagesAt are the messages in backticks that the task ties to a word such as "standard error": the nearest one in the same clause, or, when
// the clause introduces a list, the first one of each item. what is the part of the word that matters.
func messagesAt(goal string, word *regexp.Regexp) (messages, what []string) {
	open := ""
	for _, line := range strings.Split(goal, "\n") {
		item := itemBegins.MatchString(line)
		if m := literal.FindStringSubmatch(line); item && m != nil && open != "" && !word.MatchString(line) {
			messages, what = append(messages, m[1]), append(what, open)
		}
		for _, clause := range partEnd.Split(line, -1) {
			at := word.FindStringSubmatchIndex(clause)
			if at == nil {
				continue
			}
			said := clause[at[0]:at[1]]
			if len(at) > 2 {
				said = clause[at[2]:at[3]]
			}
			nearest, far := "", len(clause)+1
			for _, m := range literal.FindAllStringSubmatchIndex(clause, -1) {
				if away := max(at[0]-m[1], m[0]-at[1]); away >= 0 && away < far {
					nearest, far = clause[m[2]:m[3]], away
				}
			}
			if nearest != "" {
				messages, what = append(messages, nearest), append(what, said)
			}
		}
		if !item && py.Strip(line) != "" {
			open = ""
			if m := word.FindStringSubmatch(line); m != nil && strings.HasSuffix(strings.TrimSpace(line), ":") {
				open = m[len(m)-1]
			}
		}
	}
	return messages, what
}

// isMessage: the line is this message, with something in the place of the names in capitals.
func isMessage(line, message string) bool {
	if aName.ReplaceAllString(message, "") == message {
		return line == message
	}
	pattern, at := "^", 0
	for _, m := range aName.FindAllStringIndex(message, -1) {
		pattern += py.Literal(message[at:m[0]]) + ".+"
		at = m[1]
	}
	if len(py.Strip(aName.ReplaceAllString(message, ""))) < 3 { // `N`, `NAME: TEXT`: nearly any line
		return false
	}
	return regexp.MustCompile(pattern + py.Literal(message[at:]) + "$").MatchString(line)
}

// asShown is a command of an example as its answer shows it: with ` 2>&1` when a message for standard error is in the answer, and with the exit
// code of the task when the answer ends with the message of such an end.
func asShown(goal, command, answer string) string {
	if ruleOff("shown-refusal") || ruleOff("strict-spaces") {
		return command
	}
	var lines []string
	for _, line := range py.Splitlines(answer) {
		if line = strings.TrimRight(line, " \t\r"); line != "" {
			lines = append(lines, line)
		}
	}
	if len(lines) == 0 {
		return command
	}
	last, ends, both := lines[len(lines)-1], "", false
	messages, _ := messagesAt(goal, onStderr)
	for _, message := range messages {
		for n, line := range lines {
			if isMessage(line, message) {
				both = true
				if n == len(lines)-1 {
					ends = " || [ $? -lt 100 ]" // a program that breaks down shows it in what is compared
				}
			}
		}
	}
	messages, codes := messagesAt(goal, exitCode)
	for n, message := range messages {
		if isMessage(last, message) {
			ends = fmt.Sprintf(" || [ $? = %s ]", codes[n])
			if oneSaying(goal, message, codes[n]) {
				ends = fmt.Sprintf(" && echo '%s, and the task says %s)' || [ $? = %s ]", endedWell, codes[n], codes[n])
			}
		}
	}
	return command + map[bool]string{true: " 2>&1"}[both] + ends
}

// refusalsToo is the rule refusal-in-check: the check of the person as it is when each comparison `COMMAND | diff - ANSWER` in it also takes the
// exit code that the task ties to the message in the last line of the answer. Checks run with pipefail. "It prints `cannot read line N` and ends with exit
// code 1", and the check `bash unread.sh | diff - unread.out`, whose last command is such a refusal: every right program failed it, with nothing
// printed, and the person who ran it in a shell of their own saw it pass. "" when there is nothing of that kind.
func (w *Worker) refusalsToo(step *task.Step) string {
	if ruleOff("refusal-in-check") || step.CheckFrom != "user" {
		return ""
	}
	var ends []string
	messages, codes := messagesAt(w.state.Goal, exitCode)
	for n, message := range messages {
		if words := aName.ReplaceAllString(message, ""); words != message && len(py.Strip(words)) < 3 {
			continue // as in isMessage
		}
		pattern, at := "", 0
		for _, m := range aName.FindAllStringIndex(message, -1) {
			pattern, at = pattern+regexp.QuoteMeta(message[at:m[0]])+".+", m[1]
		}
		ends = append(ends, codes[n]+":"+pattern+regexp.QuoteMeta(message[at:]))
	}
	if len(ends) == 0 {
		return ""
	}
	wanted, out, at := py.Quote(strings.Join(unique(ends), "|")), "", 0
	for _, form := range plainRuns[:2] {
		for _, m := range form.FindIter(step.Check) {
			before := step.Check[:m.Start(1)]
			if m.Start(1) < at || strings.Count(before, "'")%2 == 1 || strings.Count(before, `"`)%2 == 1 {
				continue
			}
			out += step.Check[at:m.Start(1)] + "{ " + m.Group(1) + ` || printf '%s\n' "$?:$(tail -n 1 ` + m.Group(2) + `)" | grep -qxE ` + wanted + "; }"
			at = m.End(1)
		}
	}
	if at == 0 {
		return ""
	}
	return out + step.Check[at:]
}

// sameAsShown is sameAs for an example of the person.
func (w *Worker) sameAsShown(command, answer string) string {
	text, _ := os.ReadFile(under(w.space.Root, answer))
	return sameAs(asShown(w.state.Goal, command, string(text)), py.Quote(answer))
}

// CompareShown is Compare for an answer that is known, in a task that is known.
func CompareShown(task, command, answer, text string) string {
	return sameAs(asShown(task, command, text), py.Quote(answer))
}

// shownRefusal: this example shows how the program refuses its input. It says the same of every other broken input, and that is right when
// another example shows an answer (showsAnswer); else the program may refuse everything.
func shownRefusal(check string, c compared) bool {
	check = strings.ReplaceAll(check, " && echo '"+endedWell, " || [ $? ")
	return strings.Contains(check, c.command+" 2>&1 || [ $? ") || strings.Contains(check, c.command+" || [ $? ") || strings.Contains(check, c.command+endsAsSaid)
}

func (w *Worker) showsAnswer() bool {
	return slices.ContainsFunc(w.state.Steps, func(s *task.Step) bool {
		return s.Status == "done" && slices.ContainsFunc(comparedIn(s), func(c compared) bool { return !shownRefusal(w.asRun(s), c) })
	})
}

const endedWell = "(the program ended with exit code 0"
