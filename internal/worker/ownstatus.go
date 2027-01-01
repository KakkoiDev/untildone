package worker

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const aKill = `kill\s+(?:-\w+\s+)?"?[$%][^;&|\n(){}]*(?:2>&1)?`

// The ways to ask for an exit code: `test $? -eq 1`, `[ "$?" = 1 ]`, `[[ $? != 0 ]]`, `(( $? == 1 ))`, and with the number first.
const (
	theStatus = `"?\$\?"?`
	aNumber   = `"?\d+"?`
	isEqual   = `\s+(?:-(?:eq|ne|gt|ge|lt|le)|==?|!=)\s+`
	askedFor  = `(?:` + theStatus + isEqual + aNumber + `|` + aNumber + isEqual + theStatus + `)`
)

var (
	asksStatus = regexp.MustCompile(`[;\n]\s*(?:test\s+` + askedFor + `|\[\s+` + askedFor + `\s+\]|\[\[\s+` + askedFor + `\s+\]\]|\(\(\s*\$\?\s*(?:==|!=|<=?|>=?)\s*\d+\s*\)\))`)
	runsAll    = regexp.MustCompile(`\bblood run(?:\s+--(?:\s|$)|\s*(?:$|[|<>;&)]))`)
	beginsIt   = regexp.MustCompile(`(?m)^\s*(?:pub )?fn main\(`)
	// The kill may stand in brackets, and a group may end behind it: `(server & curl URL | grep -q hello; kill $!)`.
	killsLast = regexp.MustCompile(`\s*[;\n]\s*(?:` + aKill + `|\(\s*` + aKill + `\s*\))(?:\s*[;\n]\s*wait\b[^;&|\n(){}]*(?:2>&1)?)?((?:[;\s]*[)}])*)[;\s]*$`)
)

// ownStatus is the rule own-status. In `a && b; test $? -eq 1` the test looks at `a` when that failed, and a failed `grep` ends with 1
// too: such a check of an error passes for a program that prints nothing. Meant is `a && { b; test $? -eq 1; }`.
//
// A last `kill $!` is the same mistake: `server & curl URL | grep -q hello; kill $!` ends with the status of the kill, and passed for a server
// that answered something else. The harness ends what a command started, so the kill is taken off.
func ownStatus(check string) string {
	if ruleOff("own-status") {
		return check
	}
	if m := killsLast.FindStringSubmatchIndex(check); m != nil {
		ends := strings.TrimLeft(check[m[2]:m[3]], "; \t\n") // the brackets that were open before it are closed as before
		if strings.HasPrefix(ends, "}") {
			ends = "; " + ends
		}
		check = check[:m[0]] + ends
	}
	for from := 0; ; {
		at := asksStatus.FindStringIndex(check[from:])
		if at == nil {
			return check
		}
		semicolon, end := from+at[0], from+at[1]
		start, plain := lastCommand(check[:semicolon])
		if !plain || start <= 0 || start >= semicolon {
			from = end
			continue
		}
		check = check[:start] + "{ " + check[start:end] + "; }" + check[end:]
		from = end + 2
	}
}

// lastCommand is where the command after the last && begins. plain is false when that cannot be told: in quotes, in brackets, after
// an || or a second semicolon.
func lastCommand(text string) (start int, plain bool) {
	quote, plain, inTest := byte(0), true, false
	for i := 0; i < len(text); i++ {
		c := text[i]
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
		case strings.HasPrefix(text[i:], "[["), strings.HasPrefix(text[i:], "]]"): // `[[ a && b ]]` is one command
			inTest = c == '['
			i++
		case inTest:
		case strings.HasPrefix(text[i:], "&&"):
			start, plain = i+2, true
			for start < len(text) && text[start] == ' ' {
				start++
			}
			i++
		case strings.HasPrefix(text[i:], "||"), strings.ContainsRune("(){};\n", rune(c)):
			plain = false
		}
	}
	return start, plain && quote == 0
}

// runsPackage is the rule package-run: where package.blood is, `blood run -- 14` starts the program of the package. A 40B model proposed
// `blood run -- 3999 | grep -q MMMCMXCIX` for main.blood, four times in each of three runs. It was refused each time because it "says
// nothing of main.blood", the program was only checked for being readable, and printed nothing.
func (w *Worker) runsPackage(name, check string) bool {
	if ruleOff("package-run") || !isBlood(name) || !runsBlood() || !w.exists(filepath.Join(filepath.Dir(name), "package.blood")) || !runsAll.MatchString(check) {
		return false
	}
	if filepath.Base(name) == "main.blood" {
		return true
	}
	source, err := os.ReadFile(under(w.space.Root, name))
	return err == nil && beginsIt.Match(source)
}
