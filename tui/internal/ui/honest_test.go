package ui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/KakkoiDev/untildone/tui/internal/engine"
)

// Found by using it: the list said "1/1 steps" of a task whose only step had failed.
func TestAStepThatDidNotPassIsNotCountedAsDone(t *testing.T) {
	p := engine.Project{Steps: []engine.Step{{Status: "done"}, {Status: "settled"}, {Status: "todo"}}}
	if got := progress(&p); got != "1/3 steps" {
		t.Error(got)
	}
}

func TestWhatIsNotProvenHasAMarkOfItsOwn(t *testing.T) {
	marks := map[string]string{"SUCCESS": "✓", "UNPROVEN": "?", "FAILED": "!"}
	for verdict, mark := range marks {
		task := engine.Task{Status: engine.Finished, Project: engine.Project{Exists: true, Verdict: verdict, Why: "x"}}
		if got := taskState(&task); got.mark != mark {
			t.Errorf("%s: %s", verdict, got.mark)
		}
	}
}

// A second task in the folder of the first moves the record of the first away: its page was empty then.
func TestEveryNewTaskIsOfferedAFolderOfItsOwn(t *testing.T) {
	o := Options{Home: t.TempDir()}
	for _, want := range []string{"~/my-first-task", "~/my-task-2", "~/my-task-3"} {
		if got := startDir(o); got != want {
			t.Errorf("%s, want %s", got, want)
		}
		if err := os.Mkdir(filepath.Join(o.Home, want[2:]), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	o.Dir = filepath.Join(o.Home, "site")
	if got := startDir(o); got != "~/site" {
		t.Error(got)
	}
}
