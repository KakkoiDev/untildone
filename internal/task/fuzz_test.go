package task

import (
	"testing"

	"github.com/KakkoiDev/untildone/internal/py"
)

// FuzzMarkdown: whatever is in a TASK.md, it can be read, and nobody gets a step without words.
func FuzzMarkdown(f *testing.F) {
	for _, text := range []string{"", "# Goal\n## Steps\n- a\n  check: `true`\n", "- [ ] a\n- [x] b\n", "## Steps\n1. a\n   check:\n   ```bash\n   a\n   b\n   ```\n", "Do it\ncheck: `x`", "**check: `x`**",
		"## Steps\n- a\n  check:\n  - `x`\n  - `y`\n", "```\nnever closed", "手順\n- a", "- a\n\t- b\n\tcheck: ``", "## Steps\n-\n- \n* [X]  \n", "\x00\x85\u2028- a\rcheck: `"} {
		f.Add(text)
	}
	f.Fuzz(func(t *testing.T, text string) {
		if len(text) > 300 { // "**check:" and a thousand spaces take seconds
			return
		}
		_, steps := ParseMarkdown(py.Newlines(py.Decode([]byte(text))))
		for n, step := range steps {
			if py.Strip(step.Text) == "" && step.Check == "" {
				t.Errorf("step %d has no words: %q", n+1, text)
			}
		}
	})
}
