package cli

import (
	"os"
	"path/filepath"
	"testing"
)

// TestWhatIsWrittenDownInTheLookAtTheRulesIsWork: that look has no turns, and each kill after more of it is no kill at the same place.
func TestWhatIsWrittenDownInTheLookAtTheRulesIsWork(t *testing.T) {
	folder := t.TempDir()
	records := filepath.Join(folder, ".untildone")
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(records, name), []byte(text), 0o666); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(records, 0o777); err != nil {
		t.Fatal(err)
	}
	write("state.json", `{"goal": "", "status": "running", "protect": [], "config": {}, "turns": 3, "notes": [], "rules_began": 2, "steps": []}`)
	first := gotTo(folder)
	write("rules.json", `{"done": 1}`)
	second := gotTo(folder)
	write("rules.json", `{"done": 2}`)
	if third := gotTo(folder); first.turns != 3 || first == second || second == third || third != gotTo(folder) {
		t.Errorf("%v %v %v", first, second, third)
	}
}
