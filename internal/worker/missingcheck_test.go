package worker

import (
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
)

func TestPassingCheckStillNeedsEveryRequestedFile(t *testing.T) {
	w, _ := idle(t, []task.Item{{Text: "Write a.txt and b.txt", Check: "test -s a.txt"}}, nil)
	putFiles(t, w, map[string]string{"a.txt": "a\n"})
	step := w.state.Steps[0]
	if w.check(step) || !strings.Contains(step.LastCheck, "Required file missing: b.txt") {
		t.Fatalf("missing b.txt: %q", step.LastCheck)
	}
	putFiles(t, w, map[string]string{"b.txt": "b\n"})
	if !w.check(step) {
		t.Fatalf("both files present: %q", step.LastCheck)
	}
}
