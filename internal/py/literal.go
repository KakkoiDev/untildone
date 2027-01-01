package py

import (
	"regexp"
	"strings"
)

// Literal is regexp.QuoteMeta for any text. A name of a file on Linux can have bytes that are no text, and a pattern with one of them does not
// compile: the worker ended in the middle of the work. Such a byte is read as U+FFFD in the text that is searched too, so it still finds itself.
func Literal(text string) string {
	var out strings.Builder
	for _, r := range text { // each byte that is no text comes as U+FFFD
		out.WriteRune(r)
	}
	return regexp.QuoteMeta(out.String())
}
