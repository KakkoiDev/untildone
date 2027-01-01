package workspace

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestSedChangesAFileAsOnLinux(t *testing.T) {
	for _, c := range []struct{ command, want string }{
		{"sed -i 's/a/c/' f", "c x\nb\n"},
		{"cd . && sed -i 's/a/c/' f && cat f", "c x\nb\n"},
		{"sed -i -e 's/a/c/' -e 's/b/d/' f", "c x\nd\n"},
		{`sed -E -i 's/(a) x/\1y/' f`, "ay\nb\n"},
		{"sed -i.bak 's/a/c/' f", "c x\nb\n"},
		{"sed 's/a/c/' f", "a x\nb\n"},
		{"echo ' -i '; sed -n 1p f", "a x\nb\n"},
	} {
		s := New(t.TempDir(), nil, 20)
		file := filepath.Join(s.Root, "f")
		os.WriteFile(file, []byte("a x\nb\n"), 0o666)
		ok, said := s.Act(act("run", "command", c.command))
		if got, _ := os.ReadFile(file); string(got) != c.want || !ok {
			t.Errorf("%s: %q, %v %s", c.command, got, ok, said)
		}
		if left, _ := filepath.Glob(filepath.Join(s.Root, "f*")); len(left) > 1 && !strings.Contains(c.command, ".bak") {
			t.Errorf("%s: it left %s", c.command, left)
		}
	}
	if runtime.GOOS == "darwin" {
		for _, command := range []string{"sed -i '' 's/a/c/' f", "sed -i .bak 's/a/c/' f"} { // as it is written on a Mac
			s := New(t.TempDir(), nil, 20)
			os.WriteFile(filepath.Join(s.Root, "f"), []byte("a\n"), 0o666)
			if ok, said := s.Act(act("run", "command", command)); !ok {
				t.Errorf("%s: %s", command, said)
			}
		}
		// a script that the model wrote runs as it will run for the person, and the rule can be switched off
		s := New(t.TempDir(), nil, 20)
		os.WriteFile(filepath.Join(s.Root, "f"), []byte("a\n"), 0o666)
		os.WriteFile(filepath.Join(s.Root, "x.sh"), []byte("sed -i 's/a/c/' f\n"), 0o666)
		if ok, _ := s.Act(act("run", "command", "bash x.sh")); ok {
			t.Error("the script does not work for the person")
		}
		s.OwnSed = true
		if ok, _ := s.Act(act("run", "command", "sed -i 's/a/c/' f")); ok {
			t.Error("it cannot be switched off")
		}
	}
}
