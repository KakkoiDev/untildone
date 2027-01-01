package search

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// A page of 2 MB is the largest that is read, and reading its text is not bounded by the time of the call: it has to be quick by itself.
func TestHiddenTagsThatAreNeverClosedDoNotTakeForever(t *testing.T) {
	var b strings.Builder
	b.WriteString("<p>seen</p>")
	for i := range 20000 {
		fmt.Fprintf(&b, "<x%d hidden>", i)
	}
	start := time.Now()
	if got := pageText(b.String()); got != "seen" {
		t.Errorf("%q", got)
	}
	if took := time.Since(start); took > 3*time.Second {
		t.Errorf("it took %v", took)
	}
}

// A tag ends where the one of its depth does, and a tag that closes itself opens nothing.
func TestWhatIsHiddenAndClosedIsNotRead(t *testing.T) {
	for page, want := range map[string]string{
		"a<div hidden><div>secret</div>more</div>b": "a\nb",
		"a<div hidden>shown b":                      "a\nshown b",
		"a<div hidden><br><div/>secret</div>b":      "a\nb",
	} {
		if got := pageText(page); got != want {
			t.Errorf("%q: %q, not %q", page, got, want)
		}
	}
}
