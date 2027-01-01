package worker

import (
	"fmt"
	"iter"
	"slices"
	"strings"
	"unicode"

	"github.com/KakkoiDev/untildone/internal/py"
)

// The rule unseen-signs. A case had a form feed in a line: what goes in is `a\fb`, and so is what must be printed. The model that judges the case got
// the sign itself, which nobody can see in a text, and answered `ab`. Of a right program this made a wrong one: it was repaired until it deleted
// every form feed, and the run ended as a SUCCESS. The same with a carriage return in the middle of a line: `x`, the sign and `Anna` were read as `xAnna`. So such a sign is written down with its number for whoever judges, and read back in the answer.

// unseeable: a character that leaves no mark of its own. Not the tab and the end of a line, which every model knows, and not what joins emoji.
// A mark of its own after a letter (`e` and U+0308) is one too, for it looks like the letter with its mark (U+00EB), which is another text, and so is a
// space that is not the plain one.
// A carriage return is one where it does not stand before the end of a line (spelled).
func unseeable(r rune) bool {
	switch r {
	case '\n', '\t', ' ', '\u3000', '\u200c', '\u200d':
		return false
	}
	return unicode.IsControl(r) || r >= '\u0300' && r <= '\u036f' || unicode.In(r, unicode.Cf, unicode.Zs, unicode.Zl, unicode.Zp)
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
	return strings.NewReplacer(there...).Replace(text) + "\n\n`" + there[3] + "` in these texts stands for one character that cannot be seen or looks like another, the one with this number. Where it belongs into your answer, write it in the same way.",
		strings.NewReplacer(back...).Replace
}

// hasUnseeable: in such a text is a character that the output, which is read as text, may not show as the program wrote it.
func hasUnseeable(text string) bool {
	return !ruleOff("unseen-signs") && strings.ContainsFunc(strings.ReplaceAll(text, "\r\n", "\n"), unseeable)
}

// endsUnseen: a check takes what is unseen at the end of a line off the answer, so no program could pass with such a line.
func endsUnseen(text string) bool {
	return !ruleOff("unseen-signs") && slices.ContainsFunc(strings.Split(text, "\n"), func(row string) bool {
		return strings.HasSuffix(row, "\r") || strings.HasSuffix(row, "\f") || strings.HasSuffix(row, "\v")
	})
}

// asSpelled is as much text as the question and the answer have for this output.
func asSpelled(text string) string {
	if !hasUnseeable(text) {
		return text
	}
	var out strings.Builder
	for _, r := range text {
		if out.WriteRune(r); unseeable(r) {
			out.WriteString("u000c0")
		}
	}
	return out.String()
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

// printedLines are the lines that a program printed, as the diff of a check sees them: only the end of a line ends one, not a form feed or U+2028 in
// the middle, as with py.Splitlines.
func printedLines(out string) []string {
	if ruleOff("unseen-signs") {
		return py.Splitlines(strings.TrimRight(out, "\n"))
	}
	if out = strings.TrimRight(strings.ReplaceAll(out, "\r\n", "\n"), "\n"); out == "" {
		return nil
	}
	return strings.Split(out, "\n")
}
