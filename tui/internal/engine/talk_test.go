package engine

import (
	"path/filepath"
	"strings"
	"testing"
)

// The talk of a plan is another world than the screen: plain lines that scroll, and questions to answer with words. It began without a word
// about where the screen had gone and how to get it back. The first lines of the talk say so.
func TestTheTalkSaysThatTheScreenComesBack(t *testing.T) {
	t.Setenv("UNTILDONE_SEARCH", "none")
	t.Setenv("UNTILDONE_URL", "http://127.0.0.1:9/v1")
	l := NewLocal("/bin/echo", func() ([]string, error) { return nil, nil })
	l.home, l.folder = t.TempDir(), t.TempDir()
	cmd, err := l.Plan("a page for my guests", filepath.Join(l.home, "p"))
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.Output() // echo stands for untildone: it prints what it was asked
	if err != nil {
		t.Fatal(err)
	}
	first, rest, _ := strings.Cut(string(out), "\n\n")
	for _, want := range []string{"the screen steps aside", "It comes back", "type: quit"} {
		if !strings.Contains(first, want) {
			t.Errorf("the first lines do not say %q: %q", want, first)
		}
	}
	for l := range strings.Lines(first) {
		if len(l) > 80 { // a terminal breaks a longer line in the middle of a word
			t.Errorf("a line of %d characters: %q", len(l), l)
		}
	}
	if !strings.Contains(rest, "plan --dir=") || !strings.Contains(rest, "a page for my guests") {
		t.Errorf("the talk itself did not follow:\n%s", out)
	}
}
