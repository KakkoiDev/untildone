package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
	"github.com/KakkoiDev/untildone/internal/worker"
)

// reportIn is reportOf for a folder that has files in it.
func reportIn(t *testing.T, files map[string]string, change func(*task.State)) string {
	root := t.TempDir()
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o666); err != nil {
			t.Fatal(err)
		}
	}
	store, err := task.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	store.Create("g", nil, nil, task.Config{})
	change(store.State)
	return report(store, false)
}

// Shown in the second design review (finding 11): beside the comparison with the person's own n.out the report said "(the model wrote this
// check)". The answer is the person's, and the verdict counts it so.
func TestTheExampleOfThePersonIsNotSaidToBeOfTheModel(t *testing.T) {
	check, _ := worker.Compare("python3 add.py n.txt", "n.out")
	files := map[string]string{"n.out": "15\n", "n.txt": "4\n9\n2\n", "add.py": "print(15)\n", "rule-1.out": "3\n", "made.out": "15\n"}
	text := reportIn(t, files, func(s *task.State) {
		s.Status = "done"
		s.Steps = []*task.Step{{ID: 1, Text: "Write add.py", Check: check, CheckFrom: "model", Status: "done", Turns: 1, Attempts: 1, Creates: []string{"add.py"}}}
	})
	says(t, text, []string{"attempts 1, turns 1 (this check compares the result with your n.out)"}, []string{"the model wrote this check"})

	// What the run itself made is nobody's example, and neither is the answer of a case that the model thought up.
	made, _ := worker.Compare("python3 add.py n.txt", "made.out")
	own, _ := worker.Compare("bash rule-1.sh", "rule-1.out")
	text = reportIn(t, files, func(s *task.State) {
		s.Status = "done"
		s.Steps = []*task.Step{{ID: 1, Text: "Write add.py and made.out", Check: made, CheckFrom: "model", Status: "done", Turns: 1, Attempts: 1, Creates: []string{"add.py", "made.out"}},
			{ID: 2, Text: "repair", Check: own, CheckFrom: "model", Status: "done", Suspected: true, Turns: 1, Attempts: 1},
			{ID: 3, Text: "more", Check: "grep -q 15 n.out", CheckFrom: "model", Status: "done", Turns: 1, Attempts: 1}}
	})
	if n := strings.Count(text, "(the model wrote this check)"); n != 3 || strings.Contains(text, "with your") {
		t.Errorf("%d of 3 checks are said to be the model's in\n%s", n, text)
	}
}

// The same for tests that were there before the work: the model chose to run them, and did not write them.
func TestTheTestsOfThePersonAreNotSaidToBeOfTheModel(t *testing.T) {
	files := map[string]string{"test_add.py": "from add import add\n\ndef test_add():\n    assert add(1, 2) == 3\n", "add.py": "def add(a, b):\n    return a + b\n"}
	for _, made := range []bool{false, true} {
		text := reportIn(t, files, func(s *task.State) {
			s.Status = "done"
			s.Steps = []*task.Step{{ID: 1, Text: "Write add.py", Check: "python3 -m pytest -q test_add.py", CheckFrom: "model", Status: "done", Turns: 1, Attempts: 1, Creates: []string{"add.py"}}}
			if made {
				s.Steps[0].Creates = append(s.Steps[0].Creates, "test_add.py")
			}
		})
		if theirs := strings.Contains(text, "(the model chose this check; the tests that it runs are yours)"); theirs == made || strings.Contains(text, "(the model wrote this check)") != made {
			t.Errorf("the tests were made in the run: %v, and the report says\n%s", made, text)
		}
	}
}
