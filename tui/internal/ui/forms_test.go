package ui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/KakkoiDev/untildone/tui/internal/engine"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A folder name is taken as it is: two spaces, or the wide space of Japanese text, are part of it.
func TestAFolderKeepsTheSpacesOfItsName(t *testing.T) {
	for _, name := range []string{"my  notes", "新しい\u3000フォルダ", "a\u00a0b"} {
		f := fakeAt()
		s := newSim(t, f, 80, 24)
		s.see("Server up")
		s.press("n")
		s.send(pageMsg{s.a.create, folderMsg{"/home/ada/" + name}})
		if got := s.a.create.path(); got != "/home/ada/"+name {
			t.Errorf("picked %q, the task goes to %q", "/home/ada/"+name, got)
		}
		if got := startDir(Options{Home: "/home/ada", Dir: "/home/ada/" + name}); fullPath(got, "/home/ada", "") != "/home/ada/"+name {
			t.Errorf("started in %q, proposed %q", name, got)
		}
	}
}

// A wish that ends in the name of a file is a wish, not a file that is not there.
func TestAWishThatEndsInAFileName(t *testing.T) {
	f := fakeAt()
	s := newSim(t, f, 80, 24)
	s.see("Server up")
	s.press("n")
	s.write("Add a list of contents to docs/guide.md")
	s.press("enter")
	s.focus("dir")
	s.press("enter")
	s.focus("how")
	s.press("enter")
	s.see("## Steps")
	if !called(f, "Draft(Add a list of contents to docs/guide.md") {
		t.Fatal(f.Calls())
	}
}

func taskFromFile(t *testing.T, text string) (*sim, func() string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "TASK.md")
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	f := fakeAt()
	f.Checks = nil
	s := newSim(t, f, 80, 30)
	s.see("Server up")
	s.press("n")
	s.send(tea.PasteMsg{Content: path})
	s.press("enter")
	s.focus("dir")
	s.press("enter")
	s.focus("how")
	s.press("enter")
	s.see("## Steps")
	s.press("ctrl+s")
	s.until("the question", func() bool { return s.a.create.stage == placing })
	return s, func() string {
		s.press("enter")
		s.see("Your task is in line.")
		return f.Saved[filepath.Join(dir, "TASK.md")]
	}
}

// The checks of a draft are the model's however their line is written, as the engine reads it.
func TestDraftChecksAreSeenAsTheEngineReadsThem(t *testing.T) {
	for _, line := range []string{"check: `true`", "Check: `true`", "**Check:** `true`", "check:\n  `true`", "+ check: `true`"} {
		s, add := taskFromFile(t, "# Do it\n\n<!-- untildone draft: the model thought up these checks. -->\n\n## Steps\n- [ ] One\n  "+line+"\n")
		s.see("Do these checks prove")
		add()
		var saved string
		for _, text := range s.a.engine.(*guard).Engine.(*engine.Fake).Saved {
			saved = text
		}
		if !strings.Contains(saved, "<!-- untildone draft:") {
			t.Errorf("%q: nobody vouched for the check, and the line that says so is gone:\n%s", line, saved)
		}
	}
}

// A task file that nobody changed goes in line as it is: a tab in a check is not four spaces.
func TestAnUnchangedTaskFileStaysAsItIs(t *testing.T) {
	const text = "# Do it\n\n## Steps\n- [ ] One\n  check: `grep -q 'a\tb' out.tsv`\n"
	s, add := taskFromFile(t, text)
	add()
	f := s.a.engine.(*guard).Engine.(*engine.Fake)
	for path, saved := range f.Saved {
		if saved != text {
			t.Errorf("%s was written as %q", path, saved)
		}
	}
}

// What is written about a result is not thrown away by one key.
func TestLeavingTheRepairPageAsks(t *testing.T) {
	f := fakeAt()
	s := newSim(t, f, 80, 24)
	s.openTask("Say hello in three", "r")
	s.see("What is wrong")
	s.write("it prints 3")
	s.press("esc")
	s.see("Leave")
	s.press("n")
	s.see("it prints 3")
}

// What is written on the page of a repair or in the settings is not thrown away by the end of the screen either, also from the help in front of it.
func TestQuittingWithUnsavedTextAsks(t *testing.T) {
	repair := func(s *sim) {
		s.openTask("Say hello in three", "r")
		s.see("What is wrong")
		s.write("it prints 3")
	}
	settings := func(s *sim) {
		s.see("Server up")
		s.press("o", "ctrl+u")
		s.write("http://127.0.0.1:9/mine")
		s.until("the end of the test", func() bool { return !s.a.current.working() })
	}
	for name, page := range map[string]struct {
		open func(*sim)
		text string
	}{"repair": {repair, "it prints 3"}, "settings": {settings, "127.0.0.1:9/mine"}} {
		for _, keys := range [][]string{{"ctrl+c"}, {"f1", "q"}, {"f1", "ctrl+c"}} {
			s := newSim(t, fakeAt(), 80, 24)
			page.open(s)
			s.press(keys...)
			s.settle(50 * 1e6)
			if s.quit {
				t.Errorf("%s: %v ended the screen, and what was written is lost", name, keys)
				continue
			}
			s.see("lose what you wrote")
			s.press("n")
			if len(keys) > 1 {
				s.press("f1")
			}
			s.see(page.text)
			s.press("ctrl+c", "ctrl+c")
			s.until("the end", func() bool { return s.quit })
		}
	}
}

// An address that ends in a slash is no change that the person made.
func TestUnchangedSettingsAreLeftWithoutAQuestion(t *testing.T) {
	f := fakeAt()
	f.Config.URL = ollama + "/"
	s := newSim(t, f, 80, 24)
	s.see("Say hello in three")
	s.press("o")
	s.press("esc")
	s.not("Leave without saving")
	if s.a.current != screen(s.a.home) {
		t.Fatal(s.a.compose())
	}
}

// Somebody who names a task file and another folder gets the work done in that folder. Without one, it is the folder of the file.
func TestTheFolderThatIsNamedBesideATaskFileCounts(t *testing.T) {
	files, work := t.TempDir(), t.TempDir()
	path := filepath.Join(files, "TASK.md")
	if err := os.WriteFile(path, []byte("# Do it\n\n## Steps\n- [ ] One\n  check: `test -s one.txt`\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, named := range []string{"", work} {
		f := fakeAt()
		f.Checks = nil
		s := newSim(t, f, 80, 30)
		s.see("Server up")
		s.press("n")
		s.send(tea.PasteMsg{Content: path})
		s.press("enter")
		s.focus("dir")
		want := files
		if named != "" {
			want = named
			s.press("ctrl+u")
			s.send(tea.PasteMsg{Content: named})
		}
		s.press("enter")
		s.focus("how")
		s.press("enter")
		s.see("## Steps")
		s.press("ctrl+s")
		s.until("the question", func() bool { return s.a.create.stage == placing })
		s.press("enter")
		s.see("Your task is in line.")
		if !called(f, "Add("+filepath.Join(want, "TASK.md")+", "+want+", false)") {
			t.Errorf("the folder %q was named, and the calls are %v", named, f.Calls())
		}
	}
}
