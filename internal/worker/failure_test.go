package worker

import (
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
)

// The parts of a pipe run side by side and are traced as they start. On a busy Mac the same wrong program so failed "in a new way":
// no other versions of it were drawn, and the turn counted as progress.
func TestTheOrderInWhichThePartsOfAPipeStartIsNoNewFailure(t *testing.T) {
	for check, header := range map[string]string{
		"cat out.txt | grep -q hi":                       "the last command below is the one that failed:",
		"echo seen && cat out.txt | grep hi && echo end": "the last one is the one that failed:",
	} {
		w, _ := idle(t, []task.Item{{Text: "Make out.txt", Check: check}}, nil)
		putFiles(t, w, map[string]string{"out.txt": "bad\n"})
		step := w.state.Steps[0]
		if w.check(step) {
			t.Fatal("the check passes")
		}
		one := step.LastCheck
		a, b := "+ cat out.txt\n", "+ grep "
		if !strings.Contains(one, header) {
			t.Fatalf("no trace in %q", one)
		}
		lines := strings.SplitAfter(one, "\n")
		for n := range len(lines) - 1 {
			if lines[n] == a && strings.HasPrefix(lines[n+1], b) || strings.HasPrefix(lines[n], b) && strings.HasPrefix(lines[n+1], "+ cat out.txt") {
				end := strings.HasSuffix(lines[n+1], "\n")
				lines[n], lines[n+1] = strings.TrimSuffix(lines[n+1], "\n")+"\n", strings.TrimSuffix(lines[n], "\n")
				if end {
					lines[n+1] += "\n"
				}
				break
			}
		}
		other := strings.Join(lines, "")
		if other == one {
			t.Fatalf("the two parts are not in %q", one)
		}
		first := w.failure(step)
		step.LastCheck = other
		if w.failure(step) != first {
			t.Errorf("two failures:\n%s\n\nand\n\n%s", one, other)
		}
	}
	if anyOrder("+ b\n+ a") != "+ b\n+ a" {
		t.Error("lines that a diff adds are not a trace: their order counts")
	}
}
