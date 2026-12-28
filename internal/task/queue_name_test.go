package task

import (
	"strings"
	"testing"
)

// TestATaskIsNamedByItsFileInItsFolder: six tasks whose files were all TASK.md in a long path could not be told apart in the list.
func TestATaskIsNamedByItsFileInItsFolder(t *testing.T) {
	long := "/home/someone/projects/customers/2026/" + strings.Repeat("deep/", 12)
	for _, c := range []struct{ task, dir, want string }{
		{long + "columns/TASK.md", long + "columns", "TASK.md"},
		{long + "columns/docs/TASK.md", long + "columns", "docs/TASK.md"},
		{"/elsewhere/TASK.md", "/work/columns", "/elsewhere/TASK.md"},
		{"Write  hello.py\nthat prints hello", "/work/hello", "Write hello.py that prints hello"},
		{"../x is what I want", "/work/hello", "../x is what I want"},
		{strings.Repeat("word ", 40), "/work", strings.Repeat("word ", 40)[:80]},
	} {
		if got := (&Row{Task: c.task, Dir: c.dir}).Name(); got != c.want {
			t.Errorf("%q in %q: %q", c.task, c.dir, got)
		}
	}
	text := Text([]*Row{{ID: 1, Task: long + "columns/TASK.md", Dir: long + "columns", Status: "waiting"}, {ID: 2, Task: long + "roman/TASK.md", Dir: long + "roman", Status: "waiting"}})
	if !strings.Contains(text, "[ ] 1. TASK.md  in "+long+"columns  waiting") || !strings.Contains(text, "[ ] 2. TASK.md  in "+long+"roman  waiting") {
		t.Errorf("the line:%s", text)
	}
}
