package task

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

// The table of SPEC.md, the same for every implementation.
func TestTableTaskMD(t *testing.T) {
	data, err := os.ReadFile("../../tests/cases/task_md.json")
	if err != nil {
		t.Skip(err)
	}
	var all struct {
		Cases []struct {
			In  string
			Out struct {
				Goal  string
				Steps []Item
			}
		}
	}
	if err := json.Unmarshal(data, &all); err != nil {
		t.Fatal(err)
	}
	for _, c := range all.Cases {
		if goal, steps := ParseMarkdown(c.In); goal != c.Out.Goal || !reflect.DeepEqual(steps, c.Out.Steps) {
			t.Errorf("%q: %q %q", c.In, goal, steps)
		}
	}
	t.Log(len(all.Cases))
}
