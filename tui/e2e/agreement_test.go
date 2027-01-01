package e2e

import (
	"os"
	"strings"
	"testing"
)

// What the screen says about a task that ran is what `untildone status` says for the same folder; and when the folder is
// gone, the screen stays up and says so, in place of the old verdict.
func TestTheScreenAgreesWithStatus(t *testing.T) {
	t.Parallel()
	w := NewWorld(t)
	good := w.Line("alpha")
	bad := w.Folder("beta")
	write(t, bad+"/TASK.md", task("Greet beta", "Write hello.txt :: grep -q beta hello.txt && false"))
	w.Engine("queue", "add", bad+"/TASK.md")
	_, _ = w.command("queue", "run").CombinedOutput() // one of the two fails, and the exit code says so
	w.Wait("both tasks are over", long, w.Finished(2))

	verdict := func(dir string) string {
		out, _ := w.command("status", "--dir", dir).Output() // its exit code is the verdict
		first, _, _ := strings.Cut(string(out), "\n")
		return first
	}
	passed, failed := verdict(good), verdict(bad)
	if !strings.HasPrefix(passed, "SUCCESS: ") || !strings.HasPrefix(failed, "FAILED: ") {
		t.Fatalf("status says %q and %q", passed, failed)
	}
	p := w.Screen(160, 40)
	p.See("Tasks", passed, failed)
	p.Press("enter") // the newest comes first
	p.See("Steps", failed)
	p.Press("4")
	p.See("[Result]", failed)
	p.Press("esc", "down", "enter", "4")
	p.See("[Result]", passed)
	p.Press("esc")
	p.See("Tasks")

	for _, dir := range []string{good, bad} {
		if err := os.RemoveAll(dir); err != nil {
			t.Fatal(err)
		}
	}
	p.Gone("SUCCESS: ")
	p.Press("enter", "4")
	p.See("There is no record of this task in its folder")
	p.Press("1", "2", "3", "esc", "?", "esc")
	p.See("Tasks", "~/alpha", "~/beta") // their files are gone, so the folder says which is which
	p.QuitClean()
}
