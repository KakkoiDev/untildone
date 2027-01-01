package worker

import (
	"path/filepath"
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
)

// A test that came during the work is the model's, also when only a command made it; one that came between two runs is the person's.
func TestWhoseTestItIs(t *testing.T) {
	w, _ := idle(t, []task.Item{{Text: "Write add.py"}}, nil)
	putFiles(t, w, map[string]string{"test_first.py": "pass\n"})
	if err := w.space.SaveOriginal(filepath.Join(w.store.Dir, "original")); err != nil {
		t.Fatal(err)
	}
	putFiles(t, w, map[string]string{"test_command.py": "pass\n", "test_between.py": "pass\n"})
	w.state.Yours = []string{"test_between.py"}
	w.yoursStays()
	step := w.state.Steps[0]
	step.Status, step.CheckFrom = "done", "model"
	for name, own := range map[string]bool{"test_first.py": false, "test_command.py": true, "./test_command.py": true, "test_between.py": false} {
		if step.Check = "python3 -m unittest " + name; w.onlyOwnTests() != own {
			t.Errorf("%s: only the model's own: %v", name, !own)
		}
	}
}
