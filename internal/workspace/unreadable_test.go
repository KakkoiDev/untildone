package workspace

import (
	"os"
	"path/filepath"
	"testing"
)

// A command had taken all rights from a file (`chmod 000 a.txt`), so it had no copy from the beginning of the step. When it was replaced, the real one
// was in set-aside and could not be read there: it never came back to the person, and each check tried it again.
func TestAFileThatNobodyMayReadComesBack(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root may read everything")
	}
	s := New(t.TempDir(), nil, 0)
	path, where := s.at("a.txt"), s.at(".untildone/begin")
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(os.WriteFile(path, []byte("of the person\n"), 0o666))
	check(os.Chmod(path, 0))
	check(s.Save(where))
	b := s.Began(where)
	check(os.MkdirAll(s.at(".untildone/set-aside/earlier"), 0o777))
	check(os.Rename(path, s.at(".untildone/set-aside/earlier/a.txt")))
	check(os.WriteFile(path, []byte("a new text\n"), 0o666))
	if b.Is("a.txt", "a.txt") {
		t.Error("another text counts as the file")
	}
	aside := s.at(".untildone/set-aside/now")
	check(b.GiveBack("a.txt", aside))
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0 {
		t.Errorf("its rights: %v %v", info, err)
	}
	if !b.Is("a.txt", "a.txt") {
		t.Error("it is back, and does not count as the file")
	}
	check(b.GiveBack("a.txt", s.at(".untildone/set-aside/again")))
	if exists(s.at(".untildone/set-aside/again")) {
		t.Error("it was given back a second time")
	}
	check(os.Chmod(path, 0o600))
	if text, _ := os.ReadFile(path); string(text) != "of the person\n" {
		t.Errorf("it says %q", text)
	}
	if text, _ := os.ReadFile(filepath.Join(aside, "a.txt")); string(text) != "a new text\n" {
		t.Errorf("what was in its place says %q", text)
	}
	if info, _ := os.Stat(s.at(".untildone/set-aside/earlier/a.txt")); info == nil || info.Mode().Perm() != 0 {
		t.Errorf("the one in set-aside: %v", info)
	}
}
