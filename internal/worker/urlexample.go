package worker

import (
	"path/filepath"
	"regexp"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
)

// The rule url-example: the task says `blood run weather.blood -- URL`, and forecast.json shows what comes from such a URL. The check
// that was written from the example gave the program the name of the file. A program that asks curl for its URL, as the task says, gets
// nothing for "forecast.json": the check refused what was right, and accepted only a program that opens a file. The file has a
// URL too, so that is what the program gets.

var (
	urlWord   = regexp.MustCompile(`(?i)^(?:[a-z]+[_-])?(?:url|uri)s?$`)
	plainPath = regexp.MustCompile(`^[` + letter + `.-][` + letter + `./-]*$`)
	fileURL   = regexp.MustCompile(`file://\S.*/`)
)

// inputWord is how an example goes on the command line of a program: by its name, or by its URL when the task shows the program with one.
func (w *Worker) inputWord(program, input string) string {
	if !ruleOff("url-example") && plainPath.MatchString(input) && w.takesURL(program) {
		return `"file://$PWD/` + input + `"`
	}
	return py.Quote(input)
}

// takesURL: a command in the task starts the program with URL in the place of what goes in.
func (w *Worker) takesURL(program string) bool {
	for _, m := range inBackticks.FindAllStringSubmatch(w.state.Goal, -1) {
		started := false
		for _, word := range strings.Fields(m[1]) {
			word = strings.Trim(word, `<>[]{}"'$`)
			if started && urlWord.MatchString(word) {
				return true
			}
			started = started || filepath.Base(word) == filepath.Base(program)
		}
	}
	return false
}
