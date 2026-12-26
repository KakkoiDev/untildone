package worker

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/KakkoiDev/untildone/internal/workspace"
)

// tests/cases/carry_rules.json: which files a step only brings elsewhere, and where to. No rows in must_arrive: the step changes them, or it
// is not plain, and no demand may be made. must_keep: it adds something to them, so the old text must still be there. missed: such a step has a demand that is not made, which costs little.
func TestWhatAStepOnlyMoves(t *testing.T) {
	name := "../../tests/cases/carry_rules.json"
	if other := os.Getenv("CARRY_CASES"); other != "" {
		name = other
	}
	raw, err := os.ReadFile(name)
	must(err)
	var all struct {
		Cases []struct {
			Step        string
			Files_there []string
			Must_arrive [][2]string
			Must_keep   [][2]string
			Missed      bool
		}
	}
	must(json.Unmarshal(raw, &all))
	wrong, missed := 0, 0
	for _, c := range all.Cases {
		root := folder(t)
		put(t, root, c.Files_there)
		space := workspace.New(root, nil, 120)
		must(space.Save(filepath.Join(root, ".untildone/s")))
		found := arrivals(c.Step, space.Began(filepath.Join(root, ".untildone/s")))
		bad := len(found) != len(c.Must_arrive)+len(c.Must_keep)
		for n, want := range append(slices.Clone(c.Must_arrive), c.Must_keep...) {
			adds := n >= len(c.Must_arrive)
			bad = bad || !slices.ContainsFunc(found, func(a arrival) bool { return a.from == want[0] && slices.Contains(a.to, want[1]) && a.adds == adds })
		}
		switch {
		case !bad && c.Missed:
			t.Errorf("no longer missed: %q", c.Step)
		case bad && len(found) == 0:
			if missed++; !c.Missed {
				t.Errorf("no demand for %q", c.Step)
			}
		case bad:
			wrong++
			t.Errorf("a wrong demand for %q: %v, not %v, and with something added %v", c.Step, found, c.Must_arrive, c.Must_keep)
		}
	}
	t.Logf("%d steps, %d wrong demands, %d without the demand they could have", len(all.Cases), wrong, missed)
}
