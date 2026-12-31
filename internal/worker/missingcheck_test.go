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

func TestWhatIsDeletedOrMovedIsNotRequired(t *testing.T) {
	for text, want := range map[string]string{
		"Delete a.tmp and remove b.txt":       "",
		"Make main.py stop writing debug.log": "main.py",
		"Rename old.txt to new.txt":           "new.txt",
		"Write a.txt and b.txt":               "a.txt b.txt",
		"Create c.txt, then delete a.tmp":     "c.txt",
	} {
		w, _ := idle(t, []task.Item{{Text: text, Check: "true"}}, nil)
		if got := strings.Join(w.notMade(w.state.Steps[0]), " "); got != want {
			t.Errorf("%s: %q", text, got)
		}
	}
}

// A failed check is measured once more, to see whether it passes now and then. The command passes here both times; the file is missing all the same.
func TestTheSecondLookDoesNotForgetTheMissingFile(t *testing.T) {
	w, _ := idle(t, []task.Item{{Text: "Write a.txt and b.txt", Check: "test -s a.txt"}}, nil)
	putFiles(t, w, map[string]string{"a.txt": "a\n"})
	step := w.state.Steps[0]
	w.check(step)
	w.failure(step)
	if w.passedSecond() || !strings.Contains(step.LastCheck, "Required file missing: b.txt") {
		t.Fatalf("missing b.txt: %q", step.LastCheck)
	}
}
