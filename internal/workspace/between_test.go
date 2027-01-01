package workspace

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// What a person did between two runs is told apart from what was there, by content, and is in the snapshot afterwards.
func TestBetween(t *testing.T) {
	root := t.TempDir()
	s := New(root, nil, 0)
	put := func(name, text string) {
		os.MkdirAll(filepath.Dir(s.at(name)), 0o777)
		if err := os.WriteFile(s.at(name), []byte(text), 0o666); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"a.py", "b.py", "gone.txt", "caf\u00e9.txt"} {
		put(name, name)
	}
	snap := s.at(".untildone/snapshot/step1")
	put("made.txt", "of the model")
	os.Remove(s.at("made.txt"))
	if err := s.Save(snap); err != nil {
		t.Fatal(err)
	}
	put("made.txt", "of the model")
	if err := s.Leave(); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Hour)
	os.Chtimes(s.at("b.py"), later, later) // looked at, or saved without a change
	if got := s.Between(false); len(got) > 0 {
		t.Fatalf("nothing changed: %q", got)
	}
	put("a.py", "mine")
	put("caf\u00e9.txt", "mine too")
	put("notes/new.txt", "new")
	os.Remove(s.at("gone.txt"))
	got := s.Between(false)
	if want := []string{"a.py", "caf\u00e9.txt", "gone.txt", "notes/new.txt"}; !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	if err := s.Renew(snap, got); err != nil {
		t.Fatal(err)
	}
	put("a.py", "of the model")
	put("b.py", "of the model")
	undone, err := s.BackTo(snap, s.at(".untildone/set-aside/x"), true)
	if want := []string{"a.py", "b.py", "made.txt"}; err != nil || !slices.Equal(undone, want) {
		t.Fatalf("got %q %v, want %q", undone, err, want)
	}
	if text, _ := os.ReadFile(s.at("a.py")); string(text) != "mine" {
		t.Fatalf("a.py is %q", text)
	}
	if !exists(s.at("notes/new.txt")) || exists(s.at("gone.txt")) {
		t.Fatal("the new file has to stay, and the deleted one stays away")
	}
}

// After a kill nothing was written down: the last sign of life is what counts.
func TestBetweenAfterAKill(t *testing.T) {
	s := New(t.TempDir(), nil, 0)
	os.Mkdir(s.at(".untildone"), 0o777)
	os.WriteFile(s.at("a.py"), nil, 0o666)
	if got := s.Between(true); len(got) > 0 {
		t.Fatalf("no sign of life: nobody can say, %q", got)
	}
	os.WriteFile(s.at(".untildone/heartbeat.json"), nil, 0o666)
	time.Sleep(2100 * time.Millisecond)
	os.WriteFile(s.at("b.py"), nil, 0o666)
	if got := s.Between(true); !slices.Equal(got, []string{"b.py"}) {
		t.Fatalf("got %q", got)
	}
	if got := s.Between(false); len(got) > 0 {
		t.Fatalf("a command was still there, it may have been that one: %q", got)
	}
}

func TestAListOfTheFilesNamesNothingOutside(t *testing.T) {
	root := filepath.Join(t.TempDir(), "a", "b", "project")
	outside := filepath.Join(root, "..", "precious")
	os.MkdirAll(filepath.Join(root, ".untildone/trying/files"), 0o777)
	os.WriteFile(outside, []byte("precious"), 0o666)
	os.WriteFile(filepath.Join(root, ".untildone/trying/list.json"), []byte(`{"files": {}, "folders": [], "without": {}}`), 0o666)
	os.WriteFile(filepath.Join(root, ended), []byte(`{"../../../../precious": "x"}`), 0o666)
	UndoTrial(root, true)
	if _, err := os.Stat(outside); err != nil {
		t.Error("a file outside of the project is gone:", err)
	}
}
