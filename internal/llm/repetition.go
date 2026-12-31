package llm

import (
	"regexp"
	"slices"
	"unicode"

	"github.com/KakkoiDev/untildone/internal/py"
)

var number = regexp.MustCompile(`\p{Nd}+`)

// Repetition is the repeated unit if the end of text is the same thing over and over, else "".
//
// Needs both a long repeated span (240+ characters) and 5+ copies, so ordinary code (rules, tables, imports) passes.
func Repetition(text string) string { return repetition(text, fewest) }

const fewest = 5

// SameRows is for Client.Rows: so often the same whole lines may follow each other. The nine cells of a board, the rows of a grid of zeros
// or of a maze are written out one below the other; with five copies as the limit such a file was thrown away each time.
const SameRows = 20

func repetition(text string, rows int) string {
	const window = 1600
	tail := []rune(py.Tail(text, window))
	n := len(tail)
	for period := 1; period <= n/5; period++ {
		if tail[n-1] != tail[n-1-period] {
			continue
		}
		run := period
		for run < n && tail[n-1-run] == tail[n-1-run+period] {
			run++
		}
		if unit := tail[n-period:]; run >= 240 && run >= 5*period && (run >= min(rows*period, window-period) || !slices.Contains(unit, '\n')) {
			return string(unit)
		}
	}
	// the same few sentences with a counter in front ("201. the cat sat", "202. the dog ran") never repeat exactly
	lines := py.Splitlines(py.Tail(text, 4*window))
	last, different := []string{}, map[string]bool{}
	for i := len(lines) - 2; i >= 0 && len(last) < 40; i-- { // the very last line may still grow
		if py.Strip(lines[i]) == "" {
			continue
		}
		line := py.Strip(number.ReplaceAllLiteralString(lines[i], "#"))
		last, different[line] = append(last, line), true
		if len(different) > 3 || letters(line) < 8 {
			return ""
		}
	}
	if len(last) < 40 {
		return ""
	}
	return last[0]
}

func letters(text string) int {
	n := 0
	for _, char := range text {
		if unicode.IsLetter(char) {
			n++
		}
	}
	return n
}
