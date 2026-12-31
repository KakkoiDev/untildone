package actions

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/KakkoiDev/untildone/internal/py"
)

// FuzzReplies: whatever a model says, reading it does not break the worker, and what comes out can be written into the journal.
func FuzzReplies(f *testing.F) {
	for _, text := range []string{"", "{", `{"tool":`, "[]", `{"tool":"run"}`, `{"tool":"run","command":"ls"}`, `{"action":{"name":"run","arguments":"{\"command\":\"ls\"}"}}`,
		`{"function":{"name":"write_file","arguments":{"path":["a"],"content":7}}}`, "<think>x</think>{\"tool\":\"done\"}", "```bash\necho ok\n```", "```py\nx = 1\n```\n\n", "~~~\nx\n```",
		"# Tool\n```\ncode\n```\nmore", `{"tool":"write_file","path":"a.txt","content":"ok\nok\nok\nok\nok\u00`, `{"tool":"move","path":"a","to":"b"}`, "a\\nb\\nc\\\"", "\xff{\xfe", "{]}", `{"thought":null,"tool":{}}`} {
		f.Add(text, false, "")
		f.Add(text, true, "```python\n")
		f.Add(text, true, "```markdown\n")
	}
	f.Fuzz(func(t *testing.T, text string, cut bool, started string) {
		if len(text) > 5000 { // of a brace in a brace in a brace, the time grows with the square
			return
		}
		text = py.Decode([]byte(text))
		if action, why := Parse(text); (action == nil) == (why == "") {
			t.Errorf("an action and a reason, or none: %v %q", action, why)
		} else if action != nil {
			py.Dumps(action, false)
			want, known := Args(action.Tool)
			for _, name := range want {
				if !known || !action.Has(name) {
					t.Errorf("%s without %s", action.Tool, name)
				}
			}
			action.Int("first")
		}
		if started != "" {
			started = Opening("x." + strings.ReplaceAll(started, "\n", ""))
		}
		if body, _ := Body(text, cut, started); utf8.ValidString(text) && !utf8.ValidString(body) {
			t.Errorf("the content of a file is no text any more: %q", body)
		}
		Unescaped("a.txt", text)
	})
}
