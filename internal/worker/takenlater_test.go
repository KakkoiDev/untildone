package worker

import (
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
)

func TestOnlyAFileThatALaterStepTakesAwayIsNotMissed(t *testing.T) {
	for text, want := range map[string]bool{
		"Rename draft.txt to final.txt":                         true,
		"Move the file draft.txt into old/":                     true,
		"Merge draft.txt into final.txt, then remove draft.txt": true,
		"Merge draft.txt into final.txt":                        false,
		"Write final.txt from draft.txt, then delete draft.txt": true,
		"Remove `draft.txt`.":                                   true,
		"Rename final.txt to draft.txt":                         false,
		"Move the first line of draft.txt to final.txt":         false,
		"Move the intro out of draft.txt into intro.txt":        false,
		"Delete the empty lines in draft.txt":                   false,
		"Remove everything but draft.txt":                       false,
		"Do not delete draft.txt":                               false,
		"Read draft.txt":                                        false,
	} {
		first, second := &task.Step{ID: 1, Text: "Write draft.txt", Status: "done"}, &task.Step{ID: 2, Text: text, Status: "todo"}
		w := &Worker{state: &task.State{Steps: []*task.Step{first, second}}}
		if got := w.takenLater(first, "draft.txt"); got != want {
			t.Errorf("%s: %v", text, got)
		}
		if first.Status = "active"; w.takenLater(first, "draft.txt") { // nobody has made it yet
			t.Errorf("%s: before it was made", text)
		}
	}
}
