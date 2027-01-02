package cli

import (
	"strings"
	"testing"
)

// `untildone status DIR` takes a folder as a word, `untildone log DIR` does not: it said "'DIR' is one word too many" and not what to type.
func TestLogSaysHowItsFolderIsGiven(t *testing.T) {
	p := newProject(t)
	if out := p.says(2, "log", "some folder"); !strings.Contains(out, "'some folder' is one word too many. The folder is given with --dir: untildone log --dir 'some folder'") {
		t.Errorf("no word of --dir in:\n%s", out)
	}
}
