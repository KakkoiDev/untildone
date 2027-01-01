package worker

import (
	"fmt"
	"iter"
	"strings"
	"unicode"

	"github.com/KakkoiDev/untildone/internal/py"
)

// The rule unseen-signs. A case had a form feed in a line: what goes in is `a\fb`, and so is what must be printed. The model that judges the case got
// the sign itself, which nobody can see in a text, and answered `ab`. Of a right program this made a wrong one: it was repaired until it deleted
// every form feed, and the run ended as a SUCCESS. The same with a carriage return in the middle of a line: `x`, the sign and `Anna` were read as `xAnna`. So such a sign is written down with its number for whoever judges, and read back in the answer.

// unseeable: a character that leaves no mark of its own. Not the tab and the end of a line, which every model knows, and not what joins emoji.
// A carriage return is one where it does not stand before the end of a line (spelled).
func unseeable(r rune) bool {
	switch r {
	case '\n', '\t', '\u200c', '\u200d':
		return false
	}
	return unicode.IsControl(r) || r == '\u00a0' || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp)
}

// spelled is the text with these characters as `\u000c`, and the way back. A text that has the same letters in it already keeps the character.
func spelled(text string) (string, func(string) string) {
	there, back := []string{"\r\n", "\r\n"}, []string{}
	seen := map[rune]bool{}
	for _, r := range strings.ReplaceAll(text, "\r\n", "\n") {
		if !unseeable(r) || seen[r] {
			continue
		}
		seen[r] = true
		name := fmt.Sprintf(`\u%04x`, r)
		if r > 0xFFFF {
			name = fmt.Sprintf(`\U%08x`, r)
		}
		if !strings.Contains(text, name) {
			there, back = append(there, string(r), name), append(back, name, string(r), name[:2]+strings.ToUpper(name[2:]), string(r))
		}
	}
	if len(there) == 2 || ruleOff("unseen-signs") {
		return text, func(said string) string { return said }
	}
	return strings.NewReplacer(there...).Replace(text) + "\n\n`" + there[3] + "` in these texts stands for one character that cannot be seen, the one with this number. Where it belongs into your answer, write it in the same way.",
		strings.NewReplacer(back...).Replace
}

// judged is forms for a question about what a program must print.
func (w *Worker) judged(how request, prompt string, schema *py.Object, tries int) iter.Seq[*py.Object] {
	prompt, back := spelled(prompt)
	return func(yield func(*py.Object) bool) {
		for answer := range w.forms(how, prompt, schema, tries) {
			if !yield(readBack(answer, back).(*py.Object)) {
				return
			}
		}
	}
}

func readBack(value any, back func(string) string) any {
	switch v := value.(type) {
	case string:
		return back(v)
	case []any:
		out := make([]any, len(v))
		for i, one := range v {
			out[i] = readBack(one, back)
		}
		return out
	case *py.Object:
		out := py.NewObject()
		for _, key := range v.Keys() {
			out.Set(key, readBack(v.Get(key), back))
		}
		return out
	}
	return value
}

// rowsOf is py.Splitlines for what a program printed: only the end of a line ends one, not a form feed or U+2028 in the middle.
func rowsOf(text string) []string {
	if text == "" || ruleOff("unseen-signs") {
		return py.Splitlines(text)
	}
	return strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
}
