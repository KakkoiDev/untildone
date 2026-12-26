package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// There is no way to provoke this from the outside: a known one would be repaired.
func TestAMistakeOfOurOwnIsExplained(t *testing.T) {
	file, err := os.Create(filepath.Join(t.TempDir(), "err"))
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stderr
	os.Stderr = file
	code := withoutTrace(func() int { panic("broken") })
	os.Stderr = old
	text, _ := os.ReadFile(file.Name())
	for _, words := range []string{"show_test.go", "not in what you did", "/issues", "What went wrong: broken\n"} {
		if !strings.Contains(string(text), words) {
			t.Errorf("%q is missing in\n%s", words, text)
		}
	}
	if code != 3 {
		t.Error(code)
	}
}

func TestNearest(t *testing.T) {
	names := []string{"run", "draft", "check", "queue", "log", "status"}
	for word, want := range map[string]string{"statsu": "status", "chek": "check", "RUN": "run", "rnu": "run", "logs": "log", "stat": "status", "x": "", "TASK.md": "", "quit": "", "": ""} {
		if got := nearest(word, names); got != want {
			t.Errorf("%q: %q, want %q", word, got, want)
		}
	}
}
