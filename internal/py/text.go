// Package py holds the few things of Python's language and library that the first version of this program relied on: how it
// cuts, counts, quotes and prints text. A run started by one version is continued by the other, so they have to agree.
package py

import (
	"errors"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// IsSpace is str.isspace for one character.
func IsSpace(c rune) bool { return unicode.IsSpace(c) || c >= 0x1c && c <= 0x1f }

// IsWord is \w: str.isalnum or the underscore. Unlike in Python the marks that stand on or beside a letter count too (the vowels of Hindi and
// Thai, an accent that is a character of its own), and the two joiners that are written within words of Persian and Hindi: `हिन्दी.py` was
// taken for a file `दी.py`, which nobody ever makes, and every right program of that name was FAILED. What makes a sign colourful (⚙️main.py) does not.
func IsWord(c rune) bool {
	return isWordInPython(c) || unicode.In(c, unicode.Mn, unicode.Mc) && !unicode.Is(unicode.Variation_Selector, c) || c == '\u200c' || c == '\u200d'
}

func isWordInPython(c rune) bool { return c == '_' || unicode.IsLetter(c) || unicode.IsNumber(c) }

// Len counts characters, not bytes.
func Len(s string) int { return utf8.RuneCountInString(s) }

// Head is s[:n] in characters; n < 1 gives "".
func Head(s string, n int) string { return s[:offset(s, n)] }

// Tail is s[-n:] in characters; n < 1 gives "".
func Tail(s string, n int) string {
	if n < 1 {
		return ""
	}
	return s[offset(s, Len(s)-n):]
}

func offset(s string, n int) int {
	at := 0
	for ; n > 0 && at < len(s); n-- {
		_, size := utf8.DecodeRuneInString(s[at:])
		at += size
	}
	return at
}

// Strip takes the white space from both ends; for other characters use strings.Trim.
func Strip(s string) string { return strings.TrimFunc(s, IsSpace) }

// Lstrip takes it from the start.
func Lstrip(s string) string { return strings.TrimLeftFunc(s, IsSpace) }

// Rstrip takes it from the end.
func Rstrip(s string) string { return strings.TrimRightFunc(s, IsSpace) }

// Split is s.split().
func Split(s string) []string { return strings.FieldsFunc(s, IsSpace) }

// Splitlines is s.splitlines(). "" has no lines.
func Splitlines(s string) []string { return lines(s, false) }

// SplitlinesKeep is s.splitlines(keepends=True).
func SplitlinesKeep(s string) []string { return lines(s, true) }

func lines(s string, keep bool) []string {
	var out []string
	start := 0
	for at := 0; at < len(s); {
		c, size := utf8.DecodeRuneInString(s[at:])
		end := at + size
		if c == utf8.RuneError || !strings.ContainsRune("\n\r\v\f\x1c\x1d\x1e\u0085\u2028\u2029", c) {
			at = end
			continue
		}
		if c == '\r' && strings.HasPrefix(s[end:], "\n") {
			end++
		}
		if keep {
			at = end
		}
		out = append(out, s[start:at])
		start, at = end, end
	}
	if start < len(s) {
		out = append(out, s[start:])
	}
	return out
}

// Quote is shlex.quote.
func Quote(s string) string {
	if s == "" {
		return "''"
	}
	for _, c := range s {
		if !(c < 128 && (IsWord(c) || strings.ContainsRune("@%+=:,./-", c))) {
			return "'" + strings.ReplaceAll(s, "'", `'"'"'`) + "'"
		}
	}
	return s
}

// ShlexSplit is shlex.split; the error is its ValueError, for a text cut inside a quote.
func ShlexSplit(s string) ([]string, error) {
	out := []string{}
	var word strings.Builder
	in, quote, runes := false, rune(0), []rune(s)
	for n := 0; n < len(runes); n++ {
		c := runes[n]
		switch {
		case quote != 0 && c == quote:
			quote = 0
		case quote == '\'':
			word.WriteRune(c)
		case c == '\\':
			if n++; n == len(runes) {
				return nil, errors.New("No escaped character")
			}
			if quote != 0 && runes[n] != '"' && runes[n] != '\\' {
				word.WriteRune('\\')
			}
			word.WriteRune(runes[n])
			in = true
		case quote != 0:
			word.WriteRune(c)
		case c == '"' || c == '\'':
			quote, in = c, true
		case strings.ContainsRune(" \t\r\n", c):
			if in {
				out = append(out, word.String())
			}
			word.Reset()
			in = false
		default:
			word.WriteRune(c)
			in = true
		}
	}
	if quote != 0 {
		return nil, errors.New("No closing quotation")
	}
	if in {
		out = append(out, word.String())
	}
	return out, nil
}

// Repr is repr(s) of a string.
func Repr(s string) string {
	quote := '\''
	if strings.Contains(s, "'") && !strings.Contains(s, `"`) {
		quote = '"'
	}
	var out strings.Builder
	out.WriteRune(quote)
	for _, c := range s {
		switch {
		case c == quote || c == '\\':
			out.WriteString("\\" + string(c))
		case c == '\n':
			out.WriteString(`\n`)
		case c == '\r':
			out.WriteString(`\r`)
		case c == '\t':
			out.WriteString(`\t`)
		case unicode.IsPrint(c):
			out.WriteRune(c)
		case c < 0x100:
			out.WriteString(`\x` + hex(c, 2))
		case c < 0x10000:
			out.WriteString(`\u` + hex(c, 4))
		default:
			out.WriteString(`\U` + hex(c, 8))
		}
	}
	out.WriteRune(quote)
	return out.String()
}

func hex(c rune, width int) string {
	s := strconv.FormatInt(int64(c), 16)
	return strings.Repeat("0", max(0, width-len(s))) + s
}

// G is f"{x:g}".
func G(x float64) string { return strconv.FormatFloat(x, 'g', 6, 64) }

// Lower is s.lower().
func Lower(s string) string { return strings.ToLower(strings.ReplaceAll(s, "İ", "i\u0307")) }
