package worker

import (
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/actions"
)

// What is shown is what the model is asked for: turns by turns, each answer an action, each thought short.
func TestShownTurnsAreTurnsOfThisProgram(t *testing.T) {
	names := ""
	for _, tool := range actions.Tools {
		names += " " + tool.Name + " "
	}
	for i, m := range shownTurns {
		if want := [2]string{"user", "assistant"}[i%2]; m.Role != want || m.Content == "" {
			t.Fatalf("turn %d is of %s, not of %s", i, m.Role, want)
		}
		if m.Role == "user" {
			continue
		}
		if m.Thinking == "" || len(m.Thinking) > 500 {
			t.Errorf("the thought of turn %d has %d letters", i, len(m.Thinking))
		}
		_, after, _ := strings.Cut(m.Content, `"tool": "`)
		if tool, _, _ := strings.Cut(after, `"`); !strings.Contains(names, " "+tool+" ") {
			t.Errorf("turn %d uses %q", i, tool)
		}
	}
	if len(shownTurns)%2 != 0 {
		t.Error("the last word is not the assistant's")
	}
	if n := sizeOf(shownTurns); n > roomToShow/2 {
		t.Errorf("%d letters are too many", n)
	}
}

// The turns shown for the content of a file end in a code block, after a short thought.
func TestWrittenTurnsAreFiles(t *testing.T) {
	for i, m := range writtenTurns {
		if want := [2]string{"user", "assistant"}[i%2]; m.Role != want {
			t.Fatalf("turn %d is of %s, not of %s", i, m.Role, want)
		}
		if m.Role == "assistant" && (m.Thinking == "" || len(m.Thinking) > 500 || !strings.HasPrefix(m.Content, "```python\n") || !strings.HasSuffix(m.Content, "\n```")) {
			t.Errorf("turn %d is no short thought and a file: %q", i, m.Content)
		}
	}
	if len(writtenTurns) != 6 {
		t.Errorf("%d turns", len(writtenTurns))
	}
}
