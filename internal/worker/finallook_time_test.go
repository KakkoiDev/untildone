package worker

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/KakkoiDev/untildone/internal/task"
	"github.com/KakkoiDev/untildone/internal/workspace"
)

// P687: with no time left for them, the variations were left out without a word.
func TestVariationsThatThereWasNoTimeForAreNamed(t *testing.T) {
	root := t.TempDir()
	must(os.WriteFile(filepath.Join(root, "in.txt"), []byte("a\nb\n"), 0o666))
	store, err := task.Open(root)
	must(err)
	must(store.Create("x", nil, []string{}, task.Config{}))
	w := &Worker{store: store, state: store.State, space: workspace.New(root, nil, 30)}
	c := compared{command: "cat in.txt", answer: "in.out"}
	for name, until := range map[string]time.Time{"no time": time.Now(), "time": time.Now().Add(time.Minute)} {
		said := strings.Join(w.vary(1, "cat in.txt | diff - in.out", c, until), "\n")
		if strings.Contains(said, "no time") != (name == "no time") {
			t.Errorf("%s: %q", name, said)
		}
	}
	// and so for the runs of the example itself
	must(os.WriteFile(filepath.Join(root, "in.out"), []byte("a\nb\n"), 0o666))
	must(os.WriteFile(filepath.Join(root, "p.py"), []byte("import sys\nprint(open(sys.argv[1]).read(), end='')\n"), 0o666))
	w.cfg = &task.Config{Deadline: 1e12, CheckTimeout: 30}
	w.state.Steps = []*task.Step{{ID: 1, Status: "done", Check: "python3 p.py in.txt | diff - in.out", CheckFrom: "user"}}
	defer func(was float64) { allLooks = was }(allLooks)
	allLooks = 0
	w.finalLook()
	if said := strings.Join(w.state.Looked, "\n"); !strings.Contains(said, "no time to run the example again") || !strings.Contains(said, "not all variations") {
		t.Errorf("%q", said)
	}
}

// A program that slept for eleven seconds and then printed a typed answer was a SUCCESS: the look that finds such an answer gave it ten.
func TestASlowProgramHasTimeToShowWhetherItUsesItsInput(t *testing.T) {
	for cost, want := range map[float64]float64{0.1: 10, 11: 22, 300: 60} {
		if got := (&Worker{recheckCost: cost}).lookFor(); got != want {
			t.Errorf("a check of %v s: %v s, want %v", cost, got, want)
		}
	}
}
