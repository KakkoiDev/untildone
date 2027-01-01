package task

import (
	"reflect"
	"testing"
)

// A mark that nobody sees hid the step, or the check of the person, and a check of the model took its place.
func TestAnUnseenMarkHidesNoStepAndNoCheck(t *testing.T) {
	const mark = "\u200f"
	want := []Item{{Text: "write out.txt", Check: "grep -q hello out.txt"}}
	for _, mark := range []string{mark, "\u200e", "\u200b", "\ufeff", "\u061c", "\u2067", "\u2060"} {
		for _, text := range []string{
			mark + "## Steps\n- write out.txt\n  check: `grep -q hello out.txt`\n",
			"## Steps\n" + mark + "- [ ] write out.txt\n" + mark + "  check: `grep -q hello out.txt`\n",
			"## Steps\n- [ ] " + mark + "write out.txt\n  " + mark + "check: `grep -q hello out.txt`\n",
			"- [ ] write out.txt\n  check" + mark + ": " + mark + "`grep -q hello out.txt`" + mark + "\n",
			"- [ ] write out.txt\n  **check:** `grep -q hello out.txt` " + mark + "\n",
			"- [ ] write out.txt\n  check:\n  " + mark + "```\n  grep -q hello out.txt\n  " + mark + "```\n",
		} {
			if _, steps := ParseMarkdown(text); !reflect.DeepEqual(steps, want) {
				t.Errorf("%+q: %+v", text, steps)
			}
		}
	}
	// between other words it is what the person wrote
	_, steps := ParseMarkdown("- [ ] a\n  check: `grep -q 'a" + mark + "b' f`\n- [ ] b\n  check:\n  ```\n  cat <<END\n" + mark + "- x\n  END\n  ```\n")
	if len(steps) != 2 || steps[0].Check != "grep -q 'a"+mark+"b' f" || steps[1].Check != "cat <<END\n"+mark+"- x\nEND" {
		t.Errorf("%+v", steps)
	}
}
