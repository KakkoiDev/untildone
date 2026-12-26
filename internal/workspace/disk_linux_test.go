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
}
