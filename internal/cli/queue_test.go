package cli

import (
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
)

// TestTheLineSaysWhyATaskIsNotProven: exit 4 has more reasons than a step without a check, and in the morning only the line is read.
func TestTheLineSaysWhyATaskIsNotProven(t *testing.T) {
	step := func(from, status string) *task.Step {
		check := "test -s a.py"
		if from == "user" { // one that proves something
			check = "python3 a.py | grep -q 42"
		}
		return &task.Step{ID: 1, Text: "Write a.py", Check: check, CheckFrom: from, Status: status}
	}
	guess := step("model", "settled")
	guess.Suspected, guess.Check = true, "bash rule-1.sh"
	for want, state := range map[string]*task.State{
		results[4]:                   {Status: "done", Steps: []*task.Step{step("file", "done")}},
		"with your example want.txt": {Status: "done", Steps: []*task.Step{step("user", "done")}, NotCompared: []string{"want.txt"}},
		"whatever is in in.txt":      {Status: "done", Steps: []*task.Step{step("user", "done")}, SameAlways: []string{"in.txt"}},
		"not enough time to try":     {Status: "done", Steps: []*task.Step{step("user", "done")}, LookSkipped: true},
		"thought up cases":           {Status: "finished", Steps: []*task.Step{step("user", "done"), guess}},
	} {
		folder := t.TempDir()
		store, err := task.Open(folder)
		if err != nil {
			t.Fatal(err)
		}
		state.Protect, state.Notes = []string{}, []string{}
		store.State = state
		if err := store.Save(); err != nil {
			t.Fatal(err)
		}
		if got := resultOf(folder, 4); !strings.HasPrefix(got, "finished, ") || !strings.Contains(got, want) {
			t.Errorf("%q, not %q", got, want)
		}
	}
	if got := resultOf(t.TempDir(), 4); got != results[4] {
		t.Error(got)
	}
	if got := resultOf(t.TempDir(), 0); got != results[0] {
		t.Error(got)
	}
}
