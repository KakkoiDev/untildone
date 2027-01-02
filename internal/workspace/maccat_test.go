package workspace

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestCatShowsHiddenSignsAsOnLinux(t *testing.T) {
	s := New(t.TempDir(), nil, 20)
	os.WriteFile(filepath.Join(s.Root, "f"), []byte("a\tb\n"), 0o666)
	for _, command := range []string{"cat -A f", "cat f | cat -A | head -5", "cat -nA f", "cat --show-all f", "cd . && cat -A f"} {
		if ok, said := s.Act(act("run", "command", command)); !ok || !strings.Contains(said, "a^Ib$") {
			t.Errorf("%s: %v %s", command, ok, said)
		}
	}
	for command, want := range map[string]string{"cat f": "a\tb", "echo ' cat -A'": "cat -A", "printf x | cat - f": "xa\tb"} {
		if ok, said := s.Act(act("run", "command", command)); !ok || !strings.Contains(said, want) {
			t.Errorf("%s: %v %s", command, ok, said)
		}
	}
	if s.OwnCat = true; runtime.GOOS == "darwin" {
		if ok, _ := s.Act(act("run", "command", "cat -A f")); ok {
			t.Error("it cannot be switched off")
		}
	}
}
