package worker

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
)

// An example beside those that were compared is named, and what may be something else is not.
func TestAnExampleBesideTheComparedOnesIsNamed(t *testing.T) {
	w, _ := idle(t, nil, nil)
	for _, name := range []string{"expected/sum.txt", "expected/max.txt", "expected/how.md", "expected/mine.txt", "data/a.csv", "data/b.csv", "data/a.txt", "data/b.txt"} {
		os.MkdirAll(filepath.Dir(under(w.space.Root, name)), 0o777)
		write(under(w.space.Root, name), "1\n")
	}
	w.state.Goal = "sum.txt, max.txt and how.md are in expected. data has a.csv, b.csv, a.txt and b.txt."
	for check, want := range map[string][]string{
		"python3 p.py in sum | diff - expected/sum.txt":                                                  {"expected/max.txt"},
		"python3 p.py in sum | diff - expected/sum.txt && python3 p.py in max | diff - expected/max.txt": nil,
		"python3 p.py in sum | diff - expected/sum.txt && diff -r expected out":                          nil,
		"python3 p.py in sum | diff - expected/sum.txt && for c in a b; do cat expected/$c.txt; done":    nil,
		"python3 p.py data/a.csv | diff - data/a.txt":                                                    nil, // b.csv may be read too
		"grep -q 1 out.txt": nil,
	} {
		w.state.Steps = []*task.Step{{ID: 1, Status: "done", Check: check, CheckFrom: "user"}}
		if got := w.leftBeside(nil); !slices.Equal(got, want) {
			t.Errorf("%s: %q", check, got)
		}
	}
}
