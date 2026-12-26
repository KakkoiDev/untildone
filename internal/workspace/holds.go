package workspace

import (
	"io"
	"os"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/KakkoiDev/untildone/internal/py"
)

const mostRead = 5_000_000 // bytes of a file that are compared as text

// Holds says whether the text that name had is still in the file at path, whatever was added to it: every line is there, or, when lines
// were added to ("def f(x)" became "def f(x: int)"), every word as often as before. What is not text or too large to look at counts as there.
func (b *Began) Holds(path, name string) bool {
	old, known := textOf(b.Kept(name))
	now, readable := textOf(b.s.at(path))
	if !known || !readable {
		return isRegular(b.s.at(path))
	}
	return hasLines(old, now) || hasWords(old, now)
}

func isRegular(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode().IsRegular()
}

// textOf is the text of a file, false when it is none, or too much.
func textOf(path string) (string, bool) {
	if path == "" || !isRegular(path) {
		return "", false
	}
	file, err := os.Open(path)
	if err != nil {
		return "", false
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, mostRead+1))
	if err != nil || len(raw) > mostRead || !utf8.Valid(raw) || strings.IndexByte(string(raw), 0) >= 0 {
		return "", false
	}
	return py.Newlines(string(raw)), true
}

// linesIn are the lines that say something: "}" and "---" do not.
func linesIn(text string) []string {
	var out []string
	for line := range strings.SplitSeq(text, "\n") {
		if line = strings.TrimSpace(line); strings.ContainsFunc(line, isWord) {
			out = append(out, line)
		}
	}
	return out
}

func isWord(c rune) bool { return unicode.IsLetter(c) || unicode.IsDigit(c) }

// wordsIn counts the words. Japanese has no spaces, so there every character is one.
func wordsIn(text string) map[string]int {
	out, start := map[string]int{}, -1
	for at, c := range text {
		if isWord(c) && c < 0x2e80 {
			if start < 0 {
				start = at
			}
			continue
		}
		if start >= 0 {
			out[text[start:at]]++
			start = -1
		}
		if isWord(c) {
			out[string(c)]++
		}
	}
	if start >= 0 {
		out[text[start:]]++
	}
	return out
}

func hasLines(old, now string) bool {
	for _, line := range linesIn(old) {
		if !strings.Contains(now, line) {
			return false
		}
	}
	return true
}

func hasWords(old, now string) bool {
	there := wordsIn(now)
	for word, times := range wordsIn(old) {
		if there[word] < times {
			return false
		}
	}
	return true
}
