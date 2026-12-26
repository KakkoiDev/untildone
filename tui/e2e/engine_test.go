package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/tui/e2e/fakemodel"
)

// The real engine and the fake model work together, without any screen.
func TestEngineWithFakeModel(t *testing.T) {
	w := NewWorld(t)
	dir := w.Folder("project")
	out := w.Engine("draft", "Write hello.txt and notes.txt with a greeting", "--dir", dir, "--out", filepath.Join(dir, "TASK.md"))
	text, err := os.ReadFile(filepath.Join(dir, "TASK.md"))
	if err != nil || !strings.Contains(string(text), "Write hello.txt") || !strings.Contains(string(text), "Write notes.txt") || strings.Count(string(text), "check:") != 2 {
		t.Fatalf("%v\n%s\n%s", err, text, out)
	}
	w.Engine("queue", "add", filepath.Join(dir, "TASK.md"))
	w.Engine("queue", "run", "--url", w.Model.URL())
	if rows := w.Rows(); len(rows) != 1 || rows[0].Result != "done, every check passed" {
		t.Fatalf("%+v", rows)
	}
	if _, err := os.Stat(filepath.Join(dir, "notes.txt")); err != nil {
		t.Fatal(err)
	}
	w.Model.Set(fakemodel.Hold)
	if len(w.Processes()) != 0 {
		t.Fatalf("left behind: %v", w.Processes())
	}
}
