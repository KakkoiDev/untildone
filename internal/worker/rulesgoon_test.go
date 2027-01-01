package worker

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
	"github.com/KakkoiDev/untildone/internal/workspace"
)

// TestTheFilesOfACaseComeBackAsTheyWere: each new worker takes them away first, and a case may be about a carriage return.
func TestTheFilesOfACaseComeBackAsTheyWere(t *testing.T) {
	root := t.TempDir()
	records := filepath.Join(root, ".untildone")
	if err := os.Mkdir(records, 0o777); err != nil {
		t.Fatal(err)
	}
	script, answer, rules := filepath.Join(root, "rule-1.sh"), filepath.Join(root, "rule-1.out"), []string{"one", "two"}
	put := func(path, text string) {
		if err := os.WriteFile(path, []byte(text), 0o666); err != nil {
			t.Fatal(err)
		}
	}
	put(script, "echo\n")
	put(answer, "a\rb\r\n")
	w := &Worker{state: &task.State{RulesBegan: 1}, store: &task.Store{Dir: records}, space: workspace.New(root, nil, 10)}
	r := w.goneOn(rules)
	r.checks, r.told, r.tried, r.known["one"] = []string{"bash rule-1.sh"}, []string{"one: wrong"}, 1, true
	w.keepRound(r)
	for _, theirs := range []string{"", "what a person wrote\n"} {
		os.Remove(script)
		os.Remove(answer)
		if theirs != "" {
			put(script, theirs)
		}
		r = w.goneOn(rules)
		text, _ := os.ReadFile(answer)
		if theirs == "" && (r.tried != 1 || !r.known["one"] || string(text) != "a\rb\r\n") || theirs != "" && (r.tried != 0 || len(text) > 0) {
			t.Errorf("with %q there: %d rules tried, the answer is %q", theirs, r.tried, text)
		}
	}
}
