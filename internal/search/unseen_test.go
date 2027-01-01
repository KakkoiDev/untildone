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
