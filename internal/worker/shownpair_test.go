package worker

import (
	"slices"
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
)

func TestEveryPersonExampleNeedsAComparison(t *testing.T) {
	w, _ := idle(t, []task.Item{{Text: "Write app.py"}}, func(int, *asked) answer { return answer{} })
	w.state.Goal = "Make app.py. a.in and a.out are examples. b.in and b.out are examples."
	fill(t, w, map[string]string{"a.in": "a\n", "a.out": "A\n", "b.in": "b\n", "b.out": "B\n"})
	step := w.state.Steps[0]
	step.Status = "done"
	step.Check, step.CheckFrom = sameAs("python3 app.py a.in", "a.out"), "model"
	if got := w.notCompared(); !slices.Equal(got, []string{"b.in", "b.out"}) {
		t.Errorf("unchecked second example: %v", got)
	}
	step.Check, step.CheckFrom = "test -s app.py", "user"
	if got := w.notCompared(); !slices.Equal(got, []string{"a.in", "a.out", "b.in", "b.out"}) {
		t.Errorf("unrelated user check: %v", got)
	}
}
