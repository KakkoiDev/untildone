package workspace

import (
	"os"
	"strings"
	"syscall"
	"testing"
)

func TestAFullDiskDoesNotEatAFile(t *testing.T) {
	if os.Getuid() != 0 {
		t.Skip("needs a small disk")
	}
	s := newSpace(t, "mkdir small")
	if err := syscall.Mount("tmpfs", s.at("small"), "tmpfs", 0, "size=64k"); err != nil {
		t.Skip(err)
	}
	defer syscall.Unmount(s.at("small"), 0)
	s.Act(act("write_file", "path", "small/a", "content", "precious\n"))
	for _, tool := range []string{"write_file", "append_file"} {
		if ok, text := s.Act(act(tool, "path", "small/a", "content", strings.Repeat("x", 200_000))); ok || !strings.HasPrefix(text, "error: [Errno 28] No space left on device") {
			t.Error(text)
		}
		if got := read(t, s.at("small/a")); got != "precious\n" {
			t.Error(tool, len(got))
		}
	}
	// Half of a file that was not there is no file: of a TASK.md it was a task with fewer steps, and a check can take half a program for the whole.
	if ok, text := s.Act(act("write_file", "path", "small/new", "content", strings.Repeat("ok\n", 70_000))); ok || !strings.HasPrefix(text, "error: [Errno 28] No space left on device") {
		t.Error(text)
	}
	if _, err := os.Lstat(s.at("small/new")); err == nil {
		t.Error("half of the new file stays")
	}
}
