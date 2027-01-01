package bench

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/KakkoiDev/untildone/internal/proc"
	"github.com/KakkoiDev/untildone/internal/task"
)

// `pkill untildone` has often ended before the bench, on a busy machine, comes to look who may have sent the signal. What ended just now is in the
// heartbeat (SPEC.md 5), and was read from a field that is not there any more.
func TestACommandThatHasJustEnded(t *testing.T) {
	project := t.TempDir()
	heart := proc.NewHeart(filepath.Join(project, recordsDir, "heartbeat.json"))
	task.WriteJSON(filepath.Join(project, recordsDir, "heartbeat.json"), 0) // makes the folder
	if got := commandOf(project); got != "" {
		t.Errorf("before: %q", got)
	}
	heart.Running("pkill untildone")
	heart.OnChild(4242)
	if got := commandOf(project); got == "" {
		t.Error("a command that runs")
	}
	heart.OnChild(0)
	if got := commandOf(project); got == "" {
		t.Error("a command that has just ended")
	}
	time.Sleep(1100 * time.Millisecond)
	if got := commandOf(project); got != "" {
		t.Errorf("long after: %q", got)
	}
}
