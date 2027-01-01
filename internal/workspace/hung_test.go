package workspace

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// P686: after the limit, one that did not end is not waited for again, unless the files are others.
func TestACommandThatHungIsNotRunAgainOnTheSameFilesAfterTheLimit(t *testing.T) {
	root := t.TempDir()
	s := New(root, nil, 30)
	s.Left = func() float64 { return 0 }
	command := "test -f there || exec sleep 60"
	if code, said := s.Run(command, 0, false); code != TimedOut {
		t.Fatal(code, said)
	}
	began := time.Now()
	if code, said := s.Run(command, 0, false); code != TimedOut || time.Since(began) > 5*time.Second {
		t.Fatal("run again:", code, said, time.Since(began))
	}
	if err := os.WriteFile(filepath.Join(root, "there"), nil, 0o666); err != nil {
		t.Fatal(err)
	}
	if code, said := s.Run(command, 0, false); code != 0 {
		t.Fatal("not run with other files:", code, said)
	}
}
