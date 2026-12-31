package llm

import (
	"strings"
	"testing"
)

func TestRowsOfAFileAreNoLoop(t *testing.T) {
	for _, file := range []string{
		strings.Repeat("    <button class=\"cell\" onclick=\"play(this)\"></button>\n", 9),
		strings.Repeat("    [0, 0, 0, 0, 0, 0, 0, 0, 0, 0],\n", 10),
		strings.Repeat("        <td></td><td></td><td></td><td></td><td></td><td></td><td></td>\n", 6),
		"MAZE = '''\n" + strings.Repeat("#..................#\n", 18),
	} {
		if got := repetition(file, SameRows); got != "" {
			t.Errorf("a loop: %q", got)
		}
	}
	for _, loop := range []string{
		strings.Repeat("            let base = std.text.trim(base)\n", 21),
		strings.Repeat("I will write the file now.\nThen I will test it, as the task says, and report what came out of it.\n\n", 16),
		strings.Repeat("didn' ", 50),
	} {
		if repetition(loop, SameRows) == "" {
			t.Errorf("no loop: %.80q", loop)
		}
	}
}
