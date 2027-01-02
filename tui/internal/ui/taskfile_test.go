package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/KakkoiDev/untildone/tui/internal/engine"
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

// Found by using it: a task file that lies in the home folder itself made the home folder the place of the work. Nothing can work in all
// of it, and that was said only on the last page, as "It is not in line". The folder that was proposed stays.
func TestATaskFileInTheHomeFolderDoesNotMakeItThePlaceOfTheWork(t *testing.T) {
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, "wish.md"), []byte("# Do it\n\n## Steps\n- [ ] One\n  check: `test -s one.txt`\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := handIn(t, home, "~/wish.md")
	s.see("## Steps", "- [ ] One")
	if got := s.a.create.path(); got == home || !strings.HasPrefix(got, home+"/") {
		t.Fatalf("the work would happen in %q", got)
	}
	s.press("ctrl+s")
	s.until("the question", func() bool { return s.a.create.stage == placing })
	s.press("enter")
	s.see("Your task is in line.")
	want := filepath.Join(home, "my-first-task")
	if f := s.a.engine.(*guard).Engine.(*engine.Fake); !called(f, "Add("+filepath.Join(want, "TASK.md")+", "+want+", false)") {
		t.Errorf("not in %s", want)
	}
}
