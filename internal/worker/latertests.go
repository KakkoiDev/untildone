package worker

import (
	"regexp"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/task"

	"github.com/KakkoiDev/untildone/internal/py"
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

// beforeTheFile does the same for any other file that only a later step makes: a part of the check that looks into it is left out.
// "Write logstats.blood ... Then save what it prints in stats.txt" became two steps, and in each recorded run of that task the check
// of the first one was `blood run logstats.blood -- access.log | grep -q '^200 ' && test -s stats.txt && grep -q '^200 ' stats.txt`.
func (w *Worker) beforeTheFile(step *task.Step, check string) (left, why string) {
	if ruleOff("later-tests") {
		return check, ""
	}
	for _, later := range w.state.Steps {
		if later.ID <= step.ID || later.Status == "done" {
			continue
		}
		for _, made := range asksFor(later.Text) {
			named := regexp.MustCompile(`(?:^|[\s"'=<>(/])` + py.Literal(made) + `(?:$|[\s"';,|&)]|\.(?:\s|$))`)
			if isTest(made) || w.exists(made) || named.MatchString(step.Text) || !named.MatchString(check) {
				continue
			}
			if regexp.MustCompile(`>\s*["']?(?:\./)?` + py.Literal(made)).MatchString(check) {
				continue // the check makes it by itself
			}
			parts, plain := joined(check)
			parts = slices.DeleteFunc(parts, named.MatchString)
			if !plain || len(parts) == 0 {
				return check, "it needs " + made + ", and a later step makes that file"
			}
			check = strings.Join(parts, " && ")
		}
	}
	return check, ""
}

// joined are the commands of a check that are joined with && and nothing else. plain is false when there is more to it, outside of
// quotes and brackets.
func joined(check string) (parts []string, plain bool) {
	quote, depth, start := byte(0), 0, 0
	for i := 0; i < len(check); i++ {
		c := check[i]
		switch {
		case quote != 0:
			if c == '\\' && quote == '"' {
				i++
			} else if c == quote {
				quote = 0
			}
		case c == '\\':
			i++
		case c == '\'' || c == '"':
			quote = c
		case c == '(' || c == '{':
			depth++
		case c == ')' || c == '}':
			depth--
		case depth > 0:
		case strings.HasPrefix(check[i:], "&&"):
			parts = append(parts, strings.TrimSpace(check[start:i]))
			i++
			start = i + 1
		case strings.HasPrefix(check[i:], "||"), c == ';', c == '\n':
			return nil, false
		}
	}
	return append(parts, strings.TrimSpace(check[start:])), quote == 0 && depth == 0
}
