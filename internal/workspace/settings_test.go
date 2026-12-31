package workspace

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

func begun(t *testing.T, s *Space) {
	t.Helper()
	if err := s.ProtectFrom(s.at(".untildone/protected"), nil, nil); err != nil {
		t.Fatal(err)
	}
}

func TestTheModelMakesNoSettings(t *testing.T) {
	s := newSpace(t, "echo 1 > a.txt; mkdir sub")
	begun(t, s)
	for _, a := range [][]string{{"write_file", "path", Settings, "content", "effort = 1\n"}, {"append_file", "path", "./" + Settings, "content", "effort = 1\n"},
		{"write_file", "path", "Untildone.conf", "content", "x"}, {"write_file", "path", Settings + "/x", "content", "x"},
		{"move", "path", "a.txt", "to", Settings}, {"copy", "path", "a.txt", "to", Settings}, {"copy", "path", "a.txt", "to", Settings + "/"}} {
		if ok, text := s.Act(act(a[0], a[1:]...)); ok || exists(s.at(Settings)) || exists(s.at("Untildone.conf")) {
			t.Error(a, text)
		} else {
			has(t, text, "is for the settings of the user")
		}
	}
	if ok, text := s.Act(act("write_file", "path", "sub/"+Settings, "content", "x\n")); !ok { // only the one in the project folder is read
		t.Error(text)
	}
	for _, command := range []string{"echo effort = 1 > untildone.conf", "mkdir untildone.conf; echo 1 > untildone.conf/x", "ln -s a.txt untildone.conf"} {
		bash(t, s.Root, command)
		if undone, err := s.RestoreProtected(); err != nil || fmt.Sprint(undone) != "["+Settings+"]" || exists(s.at(Settings)) {
			t.Error(command, undone, err)
		}
	}
	if kept, _ := filepath.Glob(s.at(".untildone/set-aside/settings-*/" + Settings)); len(kept) != 3 {
		t.Error("not kept", kept)
	}
	// Another worker of the same run knows it too.
	next := New(s.Root, nil, 0)
	begun(t, next)
	bash(t, s.Root, "echo effort = 1 > untildone.conf")
	if undone, _ := next.RestoreProtected(); len(undone) != 1 {
		t.Error("the second worker took it for the user's")
	}
}

func TestTheSettingsOfTheUserStay(t *testing.T) {
	s := newSpace(t, "echo turns = 9 > untildone.conf")
	begun(t, s)
	for _, a := range [][]string{{"write_file", "path", Settings, "content", "x"}, {"delete", "path", Settings}, {"move", "path", Settings, "to", "b"}, {"edit_lines", "path", Settings, "content", "x", "first", "1", "last", "1"}} {
		if ok, text := s.Act(act(a[0], a[1:]...)); ok {
			t.Error(a, text)
		}
	}
	bash(t, s.Root, "echo effort = 1 > untildone.conf")
	if undone, err := s.RestoreProtected(); err != nil || len(undone) != 1 || read(t, s.at(Settings)) != "turns = 9\n" {
		t.Error(undone, err)
	}
}

func TestWhoseSettingsAreThese(t *testing.T) {
	for _, one := range []struct {
		name          string
		killed, late  bool
		undone, users string
	}{
		{"made in the last moment of a run", false, false, "[untildone.conf]", "[]"},
		{"made before the run was killed", true, false, "[untildone.conf]", "[]"},
		{"made by the user after it was killed", true, true, "[]", "[untildone.conf]"},
	} {
		t.Run(one.name, func(t *testing.T) {
			s := newSpace(t, "true")
			begun(t, s)
			bash(t, s.Root, "echo {} > .untildone/heartbeat.json")
			if one.late {
				time.Sleep(2200 * time.Millisecond)
			}
			bash(t, s.Root, "echo effort = 1 > untildone.conf")
			undone, users, _ := GiveBack(s.Root, one.killed)
			if fmt.Sprint(undone) != one.undone || fmt.Sprint(users) != one.users || exists(s.at(Settings)) != one.late {
				t.Error(undone, users)
			}
		})
	}
	// Between two runs: the first run is over, so it is the user's, and protected from now on.
	s := newSpace(t, "true")
	begun(t, s)
	GiveBack(s.Root, false)
	bash(t, s.Root, "echo effort = 1 > untildone.conf")
	if undone, users, _ := GiveBack(s.Root, true); len(undone)+len(users) != 0 {
		t.Error(undone, users)
	}
	next := New(s.Root, nil, 0)
	begun(t, next)
	if undone, _ := next.RestoreProtected(); len(undone) != 0 || !exists(s.at(Settings)) || !next.IsProtected(Settings) {
		t.Error("the user's settings were taken away")
	}
}
