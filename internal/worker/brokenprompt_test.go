package worker

import (
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
)

// TestWhoWritesIsToldWhatIsBroken: the check of the step passes, and the change broke a finished step. The prompt for the next version of the file said
// "Now it fails: exit 0", and nothing of the step that was broken.
func TestWhoWritesIsToldWhatIsBroken(t *testing.T) {
	for off, told := range map[string]bool{"": true, "broke-stays-said": false} {
		t.Setenv("UNTILDONE_WITHOUT", off)
		w := loop(t, task.Item{Text: "x.txt says one", Check: "grep one x.txt || { echo line 7 is wrong; exit 1; }"}, task.Item{Text: "x.txt says two", Check: "grep two x.txt"})
		putFiles(t, w, map[string]string{"x.txt": "one\n"})
		w.state.Steps[0].Status = "done"
		step := w.state.Steps[1]
		a := began(w, step)
		a.writes("x.txt", "two\n")
		for which, said := range map[string]string{"writer": w.job(step, w.wish(step, "x.txt", "", ""), "x.txt"), "brief": w.brief(step, "named")(nil, 9000)} {
			if strings.Contains(said, "line 7 is wrong") != told || strings.Contains(said, "BROKE finished work") != told || told && strings.Contains(said, "the check fails: your answer") ||
				strings.Contains(said, "Now it fails:\nexit 0") == (told || which == "brief") {
				t.Errorf("without %q, %s:\n%s", off, which, said)
			}
		}
		a.writes("x.txt", "three\n") // now the check of the step itself fails: that comes first
		if said := w.job(step, w.wish(step, "x.txt", "", ""), "x.txt"); strings.Contains(said, "BROKE") || !strings.Contains(said, "Now it fails:\nexit 1") {
			t.Errorf("without %q:\n%s", off, said)
		}
	}
}
