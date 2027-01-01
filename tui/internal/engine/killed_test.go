package engine

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A command that the system kills (no memory left, most often) did not finish its work, and must not be taken for one that did.
func TestKilledCommand(t *testing.T) {
	l := local(t)
	script := write(t, filepath.Join(t.TempDir(), "untildone"), "#!/bin/sh\necho '1. one'\necho '   check: true'\nkill -9 $$\n")
	if err := os.Chmod(script, 0o755); err != nil {
		t.Fatal(err)
	}
	l.bin = script
	got, err := l.Check(context.Background(), oneStep, t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "killed") {
		t.Errorf("check of a killed command: %+v, %v", got, err)
	}
	write(t, l.queue, `[{"id": 1, "task": "x", "dir": "/nowhere", "status": "waiting"}]`)
	if err := l.StartQueue(); err == nil || !strings.Contains(err.Error(), "killed") {
		t.Errorf("start of a queue that was killed: %v", err)
	}
}
