package ui

import (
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
