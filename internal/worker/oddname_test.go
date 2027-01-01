package worker

import (
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
)

// On Linux a file can be called caf\xe9.txt, and a pattern with that in it does not compile.
func TestAFileNameThatIsNoTextEndsNoWorker(t *testing.T) {
	w := &Worker{state: &task.State{Goal: "make out.txt", Steps: []*task.Step{{ID: 1, Text: "make out.txt", Check: "test -e out.txt", CheckFrom: "user"}}}}
	if w.mayChange("caf\xe9.txt") {
		t.Error("nobody ordered that")
	}
}
