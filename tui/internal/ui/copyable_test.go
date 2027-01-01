package ui

import (
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/tui/internal/engine"
	"github.com/charmbracelet/x/ansi"
)

// The commands of a report are there to be copied: a path that fits in the window is not broken, and the command is not torn from it.
func TestTheCommandsOfAReportCanBeCopied(t *testing.T) {
	const dir = "/home/ada/projects/count-the-words"
	for _, size := range [][2]int{{80, 24}, {60, 15}, {160, 40}} {
		f := emptyFake()
		f.TaskList = []engine.Task{{ID: 1, Goal: "Count the words", Dir: dir, Status: engine.Finished}}
		f.Projects = map[string]engine.Project{dir: {Exists: true, Status: "finished", Verdict: "FAILED", Why: "step 1 does not pass its check."}}
		f.Reports = map[string]string{dir: "FAILED: step 1 does not pass its check.\n\nWHAT YOU CAN DO\n" +
			"  To have it repaired:            untildone rework --dir " + dir + "\n" +
			"  Better, say what is wrong:      untildone rework \"what should be different\" --dir " + dir}
		s := newSim(t, f, size[0], size[1])
		s.see("FAILED")
		s.press("enter", "4")
		s.see("[Result]")
		s.until("the report", func() bool {
			s.press("G")
			return strings.Contains(s.text(), "Better, say")
		})
		screen := ansi.Strip(s.a.compose())
		if !strings.Contains(screen, "untildone rework --dir ~/projects/count-the-words") {
			t.Errorf("%v: the first command is not whole on one line\n%s", size, screen)
		}
		if !strings.Contains(screen, "--dir ~/projects/count-the-words\n") && size[0] < 120 {
			t.Errorf("%v: the path of the second command is broken\n%s", size, screen)
		}
		fits(t, s.a, nil)
	}
}
