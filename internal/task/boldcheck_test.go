package task

import (
	"strings"
	"testing"
	"time"
)

// One line with many spaces after "**check:" held the reading of a TASK.md for more than five minutes.
func TestALongLineWithABoldCheckIsReadAtOnce(t *testing.T) {
	started := time.Now()
	ParseMarkdown("## Steps\n- a\n**check:" + strings.Repeat(" ", 20000) + "x\n")
	if took := time.Since(started); took > 10*time.Second {
		t.Error(took)
	}
	for line, want := range map[string]string{"**check: test -f a**": "test -f a", "- _Check： `ls` _": "ls", "***check: echo a**b***": "echo a**b", "**check: x* ": ""} {
		if _, steps := ParseMarkdown("## Steps\n- a\n  " + line + "\n"); steps[0].Check != want {
			t.Errorf("%q: %q, want %q", line, steps[0].Check, want)
		}
	}
}
