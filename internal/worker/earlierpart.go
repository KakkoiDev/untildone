package worker

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
)

// earlierPart is for a check that failed without a word although the last command of its pipe found nothing wrong: a command before it ended
// with another code than 0, and a pipe needs 0 of each (the rule earlier-part). `bash wrong.sh | diff - wrong.out`, where the last program
// that wrong.sh starts has to end with 1, was told as "the last command below is the one that failed: diff - wrong.out". The program printed
// every line as it should, and a model looked for the difference in two attempts, with sed, od and cat -A.
// It only says what failed; whether the check passes is as before.
func (w *Worker) earlierPart(check string, code int, said string) string {
	if ruleOff("earlier-part") || !strings.Contains(check, "|") {
		return ""
	}
	const mark = "the parts of the pipe ended with"
	os.Remove(said) // what the programs say of their own end is said once: the check runs once more
	// At its end, wherever that is: `for c in a b; do bash $c.sh | diff - $c.out || exit 1; done` ends in its loop. One with an EXIT trap of its own says nothing.
	now, output := w.space.Prove("trap 'printf \"\\n"+mark+" %s\\n\" \"${PIPESTATUS[*]}\"' EXIT\n"+check, w.cfg.CheckTimeout, true)
	_, err := w.space.RestoreProtected()
	must(err)
	_, last, found := strings.Cut(output, mark)
	codes := strings.Fields(last)
	if !found || len(codes) < 2 || codes[len(codes)-1] != "0" {
		return ""
	}
	at := len(codes) - 1
	for at >= 0 && codes[at] == "0" {
		at--
	}
	if ended, _ := strconv.Atoi(codes[max(at, 0)]); at < 0 || now != code || ended > 128 { // it passes now, or a signal ended the part: that is no exit code which was meant
		return ""
	}
	before, behind, example := "a command before the last `|`", "what comes behind it", ""
	var same [][]string
	for _, parts := range pipes(check) {
		if len(parts) == len(codes) {
			same = append(same, parts)
		}
	}
	if len(same) == 1 {
		before, behind = "`"+same[0][at]+"`", "`"+strings.Join(same[0][at+1:], " | ")+"`"
		example = fmt.Sprintf(" (A check in which its exit code does not count begins with: { %s || true; } |)", strings.TrimRight(same[0][at], "; "))
	}
	if !looksAt.MatchString(strings.Trim(behind[strings.LastIndex(behind, "|")+1:], " `")) { // it takes what comes, as cat does, or is not known
		return fmt.Sprintf("the check printed nothing, and failed because %s ended with exit code %s: it needs 0 of every command of the pipe.\n"+
			"If the TASK wants this exit code, the program is right about it, and the check is not: leave it as it is.%s", before, codes[at], example)
	}
	return fmt.Sprintf("the check printed nothing, and %s found nothing wrong: what is printed is right. The check failed because %s ended with exit code %s, and it needs 0.\n"+
		"If the TASK wants this exit code, the program is right about it, and the check is not: leave it as it is.%s", behind, before, codes[at], example)
}

// looksAt: the commands that end with 0 only when they found what they look for.
var looksAt = regexp.MustCompile(`^(diff|cmp|[ef]?grep)\s`)

// pipes are the commands of a check as they are joined by |, one list for each pipe. What stands in quotes and brackets stays whole.
func pipes(check string) (out [][]string) {
	parts, start, depth, quote := []string{}, 0, 0, byte(0)
	part := func(end, next int) {
		parts, start = append(parts, py.Strip(check[start:end])), next
	}
	for n := 0; n < len(check); n++ {
		c := check[n]
		two := n+1 < len(check) && check[n+1] == c
		switch {
		case c == '\\' && quote != '\'':
			n++
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '\'' || c == '"' || c == '`':
			quote = c
		case c == '(' || c == '{':
			depth++
		case c == ')' || c == '}':
			depth--
		case depth > 0:
		case c == '|' && !two:
			part(n, n+1)
		case c == ';' || c == '\n' || (c == '|' || c == '&') && two:
			part(n, n+1)
			out, parts = append(out, parts), nil
			if two {
				n++
				start = n + 1
			}
		}
	}
	part(len(check), len(check))
	return append(out, parts)
}
