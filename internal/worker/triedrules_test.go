package worker

import (
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

func TestTheRulesOfATaskAreItsPoints(t *testing.T) {
	got := rulesOf("Make it.\n\n- one\n  goes on\n- two\n\nText.\n1. three\n   and more\nend\n * no\n")
	if strings.Join(got, "|") != "one goes on|two|three and more" {
		t.Errorf("%q", got)
	}
}

func TestACaseStandsOnlyWhenNoAnswerIsAgainstIt(t *testing.T) {
	for votes, want := range map[string]bool{"A B": true, "A neither": true, "neither B": true, "neither neither": false, "A A": false, "B B": false, "B A": false} {
		say, n := strings.Fields(votes), 0
		w, _ := idle(t, nil, func(int, *asked) answer {
			n++
			return answer{text: py.Dumps(py.NewObject("because", "of the words", "right", say[n-1]), false)}
		})
		w.state.Goal = "Print it."
		if got := w.wants("run it", "1", "2"); got != want {
			t.Errorf("%s: %v", votes, got)
		}
	}
}

func TestOnlySuspected(t *testing.T) {
	done, mine, other := &task.Step{ID: 1, Status: "done"}, &task.Step{ID: 2, Status: "settled", Suspected: true}, &task.Step{ID: 3, Status: "settled"}
	if len(OnlySuspected(&task.State{Steps: []*task.Step{done, mine}})) != 1 || OnlySuspected(&task.State{Steps: []*task.Step{mine, other}}) != nil {
		t.Error("only the cases of the model leave it open")
	}
}
