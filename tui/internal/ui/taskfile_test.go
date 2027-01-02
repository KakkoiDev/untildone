package ui

import (
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// handIn opens the page of a new task in a home folder of the test and gives name where the wish is asked.
func handIn(t *testing.T, home, name string) *sim {
	t.Helper()
	f := fakeAt()
	f.Checks = nil
	s := newSim(t, f, 100, 30)
	s.see("Server up")
	s.a.opt.Home, s.a.opt.Dir = home, home
	s.press("n")
	s.send(tea.PasteMsg{Content: name})
	s.press("enter")
	s.focus("dir")
	s.press("enter")
	s.focus("how")
	s.press("enter")
	return s
}

// Found by using it: the path of a task file with a slip of the finger gave "Stat /Users/.../nope/TASK.md: no such file or directory."
func TestATaskFileThatIsNotThereIsSaidKindly(t *testing.T) {
	home := t.TempDir()
	s := handIn(t, home, "~/nope/TASK.md")
	s.see("There is no file ~/nope/TASK.md. Look at the name again, or say in your own words what you want.")
	s.not("Stat ", "no such file or directory", home)
	s.see("What do you want?", "~/nope/TASK.md") // what was typed is still there, to be put right

	if os.Getuid() == 0 {
		return // root may read everything
	}
	locked := filepath.Join(home, "locked.md")
	if err := os.WriteFile(locked, []byte("# Do it\n"), 0o000); err != nil {
		t.Fatal(err)
	}
	s = handIn(t, home, "~/locked.md")
	s.see("You are not allowed to read ~/locked.md.")
	s.not("permission denied", "Open ")
}
