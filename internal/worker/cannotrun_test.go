package worker

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/KakkoiDev/untildone/internal/workspace"
)

// An example may show a usage message, and a program that is there already prints one for what it does not know yet: both are a test that
// fails before the work, as it must. It cannot run only when the shell says so itself.
func TestAnExampleWithAUsageMessageCanBeRun(t *testing.T) {
	root := t.TempDir()
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o666); err != nil {
			t.Fatal(err)
		}
	}
	write("usage.out", "usage: sum.py FILE\n")
	write("lost.out", "todo: command not found\n")
	write("one.out", "1\n")
	write("old.py", "import sys\nsys.exit('usage: old.py FILE\\nold.py: error: invalid option --count')\n")
	space := workspace.New(root, nil, 30)
	try := func(command, answer string) string {
		check, known := Compare(command, answer)
		if !known {
			t.Fatalf("not known: %s", check)
		}
		return tried(space, check, 30)
	}
	for _, c := range [][2]string{{"python3 sum.py", "usage.out"}, {"bash todo.sh", "lost.out"}, {"python3 old.py --count", "one.out"}} {
		if why := try(c[0], c[1]); why != "" {
			t.Errorf("%s with %s: %s", c[0], c[1], why)
		}
	}
}
