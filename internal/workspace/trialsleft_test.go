package workspace

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// A trial copies the project to /var/tmp, which nobody empties. A worker that was killed in the middle of one left that copy, up to 200 MB,
// each time: after five days of tests there were 343 of them on one machine.
func TestTheCopiesOfDeadTrialsAreCleared(t *testing.T) {
	was := trials
	trials = t.TempDir()
	defer func() { trials = was }()
	dead := exec.Command("true")
	if err := dead.Run(); err != nil {
		t.Fatal(err)
	}
	left := func(name, whose string, age time.Duration) string {
		path := filepath.Join(trials, name)
		if err := os.MkdirAll(filepath.Join(path, "files"), 0o777); err != nil {
			t.Fatal(err)
		}
		if whose != "" {
			os.WriteFile(filepath.Join(path, "owner"), []byte(whose), 0o666)
		}
		when := time.Now().Add(-age)
		os.Chtimes(path, when, when)
		return path
	}
	gone := []string{
		left("untildone-111", owner(dead.Process.Pid), time.Minute), // its process is gone
		left("untildone-222", "", 48*time.Hour),                     // of an older version, which did not say whose it is
	}
	other := left("untildone-777", "", 48*time.Hour) // not the layout of a trial: a folder of ours with such a name, when TMPDIR is this folder
	os.WriteFile(filepath.Join(other, "results.json"), []byte("{}"), 0o666)
	old := time.Now().Add(-48 * time.Hour)
	os.Chtimes(other, old, old)
	stay := []string{
		left("untildone-333", owner(os.Getpid()), 48*time.Hour),                                   // a trial that is going on, in this or another process
		left("untildone-444", "", time.Minute),                                                    // just made: its owner is not written yet
		left("untildone-probe-555", "", 48*time.Hour),                                             // something else of ours
		left("untildone-888", strconv.Itoa(dead.Process.Pid)+"\nanother-machine\n", 48*time.Hour), // of a container that shares the folder
		other,
	}
	file := filepath.Join(trials, "untildone-666") // the second copy of set-aside is a file with such a name
	os.WriteFile(file, []byte("x"), 0o666)
	os.Chtimes(file, old, old)

	s := newSpace(t, "echo mine > a.txt")
	trial, err := s.Try()
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(trial.where) != trials || !exists(trial.copy("a.txt")) {
		t.Fatalf("the copy is in %s", trial.where)
	}
	for _, path := range gone {
		if exists(path) {
			t.Errorf("%s is still there", filepath.Base(path))
		}
	}
	for _, path := range append(stay, file, trial.where) {
		if !exists(path) {
			t.Errorf("%s was removed", filepath.Base(path))
		}
	}
	trial.End()
	if exists(trial.where) {
		t.Error("the copy outlasts its trial")
	}
}
