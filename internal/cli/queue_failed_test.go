package cli

import (
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
)

// Shown in the second design review: the line said "finished, some checks do not pass" of a task whose only step had no check at all. The
// report in its folder said what was so: "step 1 has no check and was not finished".
func TestTheLineSaysOfNoCheckThatItDoesNotPassWhenThereIsNone(t *testing.T) {
	step := func(id int, check, status string) *task.Step {
		from := "user"
		if check == "" {
			from = "none"
		}
		return &task.Step{ID: id, Text: "tidy", Check: check, CheckFrom: from, Status: status, Turns: 3, Attempts: 1}
	}
	for want, state := range map[string]*task.State{
		"finished, not done: step 1 has no check and was not finished":          {Status: "finished", Steps: []*task.Step{step(1, "", "settled")}},
		"finished, not done: every step is done, but the last round, in which ": {Status: "finished", Steps: []*task.Step{step(1, "true", "done")}},
		results[5]: {Status: "finished", Steps: []*task.Step{step(1, "", "settled"), step(2, "false", "settled")}},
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
		got := resultOf(folder, 5)
		if !strings.HasPrefix(got, want) || !failedWords(got) {
			t.Errorf("%q, not %q", got, want)
		}
		// In the list it has the mark of work that did not come through, as the other kind of FAILED has.
		if text := task.Text([]*task.Row{{ID: 1, Task: "tidy", Dir: folder, Status: "finished", Result: got}}); !strings.Contains(text, "[~] 1. ") {
			t.Errorf("%q has the mark of a task that is done:\n%s", got, text)
		}
	}
	if got := resultOf(t.TempDir(), 5); got != results[5] { // nothing tells more
		t.Error(got)
	}
	for _, words := range []string{results[0], results[4], "finished, not proven: x", "", "could not run (exit 3)"} {
		if failedWords(words) {
			t.Errorf("%q is no FAILED", words)
		}
	}
}
