package worker

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
	"github.com/KakkoiDev/untildone/internal/workspace"
)

// In a folder with a ":" in its name, as of a time of day, no check was ever said to be weak: a ":" ends a name in the variable
// that keeps git in the copy.
func TestAWeakCheckIsSaidAlsoInAFolderWithAColon(t *testing.T) {
	w := loop(t, task.Item{Text: "Write out.txt", Check: "test -e out.txt"})
	root := filepath.Join(t.TempDir(), "run 10:30")
	if err := os.Mkdir(root, 0o777); err != nil {
		t.Fatal(err)
	}
	store, err := task.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	store.State = w.state
	w.store, w.space = store, workspace.New(root, nil, 60)
	putFiles(t, w, map[string]string{"out.txt": "one\ntwo\n"})
	step := w.state.Steps[0]
	step.Status, step.CheckFrom, step.Creates = "done", "model", []string{"out.txt"}
	w.FindWeakChecks()
	if got := strings.Join(step.Weak, "; "); !strings.Contains(got, "it also passes when out.txt is empty") {
		t.Errorf("%q", got)
	}
	if text, _ := os.ReadFile(filepath.Join(root, "out.txt")); string(text) != "one\ntwo\n" {
		t.Errorf("out.txt is %q", text)
	}
}
