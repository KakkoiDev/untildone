package worker

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
	"github.com/KakkoiDev/untildone/internal/workspace"
)

// TestARepairThatQuotesPlaceholdersAsksForNoneOfThem: the words of a real repair step. A new file that the step says to make is still asked for.
func TestARepairThatQuotesPlaceholdersAsksForNoneOfThem(t *testing.T) {
	quoted := "The example comes out right, but these rules of the task do not hold yet:\n- For each post NAME.md the page NAME.html. Its title is the title of the post. (rule-3.sh): " +
		"posts.py uses str.splitlines(), so the heading is broken.\nRepair the program so that they hold, and everything else stays as it is."
	for text, want := range map[string][]string{quoted: {"posts.py"}, "posts.py is too long. Write markup.py for the headings.": {"posts.py", "markup.py"}} {
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, "posts.py"), []byte("x = 0\n"), 0o666); err != nil {
			t.Fatal(err)
		}
		a := &attempt{Worker: &Worker{state: &task.State{}, space: workspace.New(root, nil, 10)}, step: &task.Step{ID: 2, Text: text, Added: true}}
		var asked []string
		for file := a.toRework(); file != ""; file = a.toRework() {
			asked = append(asked, file)
		}
		if !slices.Equal(asked, want) {
			t.Errorf("%s\nasked for %q, not %q", text, asked, want)
		}
	}
}
