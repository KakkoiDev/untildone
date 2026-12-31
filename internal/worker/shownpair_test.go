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

func TestAComparisonOfThePerson(t *testing.T) {
	for check, want := range map[string]bool{
		"python3 total.py nums.txt | diff - nums.out":                 true,
		"diff <(python3 total.py ./nums.txt) nums.out":                true,
		`[ "$(python3 total.py nums.txt)" = "$(cat nums.out)" ]`:      true,
		"python3 total.py nums.txt > got && cmp got nums.out":         true,
		"python3 total.py nums.txt | grep -q 33 && test -s nums.out":  false,
		"python3 total.py other.txt | diff - other.out":               false,
		"python3 total.py nums.txt | diff - old/nums.out":             false,
		`[ "$(python3 total.py nums.txt)" = 33 ] && test -s nums.out`: false,
	} {
		if ownComparison(check, "nums.txt", "nums.out") != want {
			t.Errorf("%s: not %v", check, want)
		}
	}
}
