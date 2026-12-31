package worker

import (
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
)

func TestRightLinesAreProgress(t *testing.T) {
	for output, want := range map[string]int{
		"1c1,7\n< cannot read line 1\n---\n> 15\n": 0,
		"4c4\n< error: 1 has it\n":                 3,
		"2a3\n> error on line 9\n":                 2,
		"0a1,3\n> one\n":                           0,
		"3d2\n< too much\n":                        2,
		"Traceback (most recent call last):\n":     0,
	} {
		if got := rightLines(output); got != want {
			t.Errorf("%q: %d right lines, want %d", output, got, want)
		}
	}
	if !farther([]int{20, 0, 0, 2}, []int{20, 0, 0}) || farther([]int{13, 0, 0, 6}, []int{20, 0, 0}) {
		t.Error("a whole example more counts before lines, and lines count when the examples are the same")
	}
}

func TestProgressEarnsTries(t *testing.T) {
	w := planner(t, "")
	w.cfg = &task.Config{Effort: 10}
	putFiles(t, w, map[string]string{"a.py": "a = 1\n"})
	for _, one := range []struct {
		turns    int
		farthest float64
		spent    bool
	}{{9, 0, false}, {10, 0, true}, {10, 6, false}, {16, 6, true}, {29, 28, false}, {30, 28, true}} {
		step := &task.Step{ID: 1, Turns: one.turns, Farthest: one.farthest, Creates: []string{"a.py"}}
		if got := w.spent(step); got != one.spent {
			t.Errorf("%+v: spent %v", one, got)
		}
	}
	t.Setenv("UNTILDONE_WITHOUT", "progress-earns")
	if !w.spent(&task.Step{ID: 1, Turns: 10, Farthest: 6, Creates: []string{"a.py"}}) {
		t.Error("without the rule")
	}
}

func TestMissingAnswerStopsAfterThreeEffortsDespiteProgress(t *testing.T) {
	w := planner(t, "")
	w.cfg = &task.Config{Effort: 10}
	for _, one := range []struct {
		turns int
		spent bool
	}{{29, false}, {30, true}, {89, true}} {
		step := &task.Step{ID: 1, Text: "Write missing.py", Turns: one.turns, Farthest: float64(one.turns - 1), Creates: []string{"missing.py"}}
		if got := w.spent(step); got != one.spent {
			t.Errorf("%d tries without missing.py: spent %v, want %v", one.turns, got, one.spent)
		}
	}
}
