package workspace

import (
	"regexp"
	"strings"
)

// notInPipe takes pipefail off a pipe behind a `!` (the rule not-in-pipe). `! python3 app.py 2>&1 | grep -q Traceback` passed for a program that
// crashes: grep found the word, but the program had ended with an error, so with pipefail the pipe "failed", and `!` made a SUCCESS of that.
//
// It can only make a check stricter, never looser: a pipe that succeeds with pipefail also does without. So it is done only where a part that fails
// makes the whole check fail: in the commands joined with && at the end of the check. Not in `if ! a | b`, and not when there is a || (there it
// could be the other way round), nor in what is not plain enough to be read here.
func notInPipe(check string) string {
	type part struct{ from, to int }
	var parts []part // of the last statement, between &&
	from, depth, piped, quote := 0, 0, false, byte(0)
	pipes := map[int]bool{}
	for i := 0; i < len(check); i++ {
		c, next := check[i], byte(0)
		if i+1 < len(check) {
			next = check[i+1]
		}
		switch {
		case quote != 0:
			if c == '\\' && quote != '\'' {
				i++
			} else if c == quote {
				quote = 0
			}
		case c == '\\':
			i++
		case c == '\'' || c == '"' || c == '`':
			quote = c
		case c == '(' || c == '{':
			depth++
		case c == ')' || c == '}':
			depth--
		case c == '#' && (i == 0 || strings.IndexByte(" \t\n;", check[i-1]) >= 0), c == '<' && next == '<':
			return check // a comment can hold half a quote, and the text of a << anything
		case depth != 0:
		case c == '|' && next == '|':
			return check
		case c == '|':
			piped = true
		case c == '&' && next == '&':
			pipes[from] = piped
			parts, from, piped = append(parts, part{from, i}), i+2, false
			i++
		case c == '&' && (next == '>' || i > 0 && strings.IndexByte("<>|", check[i-1]) >= 0): // 2>&1, &>file, |&
		case (c == ';' || c == '\n' || c == '&') && strings.Trim(check[i+1:], " \t\n;") != "":
			parts, from, piped = nil, i+1, false
		case c == ';' || c == '\n' || c == '&':
			pipes[from] = piped
			parts, from, piped = append(parts, part{from, i}), len(check), false
			i = len(check)
		}
	}
	if quote != 0 || depth != 0 {
		return check
	}
	if from < len(check) {
		pipes[from] = piped
		parts = append(parts, part{from, len(check)})
	}
	for n := len(parts) - 1; n >= 0; n-- {
		p := parts[n]
		text := strings.TrimLeft(check[p.from:p.to], " \t\n")
		if rest, not := strings.CutPrefix(text, "! "); not && pipes[p.from] && !strings.HasPrefix(strings.TrimLeft(rest, " "), "!") {
			check = check[:p.to-len(text)] + "! (" + noPipefail + "; " + strings.TrimRight(rest, " \t") + ") " + check[p.to:]
		}
	}
	return check
}

const noPipefail = "set +o pipefail"

// ownTrace is what notInPipe adds to the trace of a check.
var ownTrace = regexp.MustCompile(`(?m)^\++ set \+o pipefail\n`)

func (s *Space) strictly(check string) string {
	if s.OldNot {
		return check
	}
	return notInPipe(check)
}
