package search

import (
	"strings"
	"testing"
	"time"
)

// A README of 256 KB is the longest that is read. Each "![" that is never closed made the whole rest be read once more, with no limit of time.
func TestAReadmeMadeToKeepUsBusyDoesNot(t *testing.T) {
	for _, piece := range []string{"![`a`", "<!--`a`", "x<!--`a`", "![](`a`", "![x][`a`", "[](`a`", "<b `a` "} {
		for _, end := range []string{"", "]x", "](x"} {
			done := make(chan bool)
			go func() {
				markdown(strings.Repeat(piece, readmeBytes/len(piece)-1) + end)
				close(done)
			}()
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Errorf("%q and %q at the end: not ready after 5 s", piece, end)
			}
		}
	}
}

// A comment ends at its mark and nowhere else: a block of code in it does not show it (P714).
func TestACommentOfAReadmeIsNotReadWhateverIsInIt(t *testing.T) {
	for text, want := range map[string]string{
		"a\n<!--\n```\nsecret\n```\n-->\nb":                                        "a\n\nb",
		"a\n<!-- old:\n\n~~~sh\nsecret\n~~~\n--> b <!--\n```\nsecret\n```\n-->\nc": "a\n b\nc",
		"a\n<!-- secret\n```\nsecret\n```\n":                                       "a",
		"a\n```html\n<!-- shown\n```\nb\n-->":                                      "a\n```html\n<!-- shown\n```\nb\n-->",
		"a `<!--` b\n```\nshown\n```\nc --> d":                                     "a `<!--` b\n```\nshown\n```\nc --> d",
		"a <!-- secret --> b ![`x`](y) `![x](y)` ![c] [d][]":                       "a  b  `![x](y)` ![c] [d][]",
	} {
		if got := markdown(text); got != want {
			t.Errorf("%q: %q, not %q", text, got, want)
		}
	}
}
