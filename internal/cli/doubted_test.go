package cli

import (
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
)

// A case that is doubted gets no work, and the report must not say that a best version of the model was kept.
func TestTheReportOfADoubtedCase(t *testing.T) {
	store, err := open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Create("show words", nil, nil, task.Config{}); err != nil {
		t.Fatal(err)
	}
	store.AddStep(1, "These rules do not hold yet", "bash rule-1.sh", "model")
	step := store.State.Steps[0]
	step.Suspected, step.Status, store.State.Status = true, "settled", "finished"
	text := report(store, false)
	if strings.Contains(text, "worked on and finished") || !strings.Contains(text, "[~] = the check does not pass; the program was not changed for it") {
		t.Errorf("%s", text)
	}
}
