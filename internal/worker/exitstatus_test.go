package worker

import (
	"testing"

	"github.com/KakkoiDev/untildone/internal/workspace"
)

// 124 and 125 say that untildone ended a command, but a program can end with them itself: a proposed check was then refused with
// "it did not end within 30 seconds" after no time, or with all that it had printed as the reason.
func TestAProposedCheckThatEndsWith124Or125ByItselfIsAFailingCheck(t *testing.T) {
	space := workspace.New(t.TempDir(), nil, 60)
	for _, command := range []string{"exit 124", "echo hello; exit 125", "exit 125"} {
		if got := tried(space, command, 30); got != "" {
			t.Errorf("%s: %q", command, got)
		}
	}
	if got := tried(space, "sleep 5", 1); got != "it did not end within 1 seconds" {
		t.Errorf("%q", got)
	}
}
