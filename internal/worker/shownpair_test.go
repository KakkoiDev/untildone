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

// total.py (or a file that the task does not speak of) next to total.in and total.out made three files of one name: no pair, and the example of the person was not seen.
func TestAProgramWithTheNameOfItsExample(t *testing.T) {
	w, _ := idle(t, []task.Item{{Text: "Write total.py"}}, func(int, *asked) answer { return answer{} })
	w.state.Goal = "Write total.py. total.in and total.out are an example."
	fill(t, w, map[string]string{"total.in": "3\n4\n", "total.out": "7\n", "total.py": "print(7)\n", "total.bak": "9\n"})
	w.state.Steps[0].Touched = []string{"total.py"}
	if got := w.pairs(); len(got) != 1 || got[0].input != "total.in" || got[0].answer != "total.out" {
		t.Errorf("pairs: %+v", got)
	}
}
