package cli

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/KakkoiDev/untildone/internal/supervisor"
	"github.com/KakkoiDev/untildone/internal/task"
)

// holdFor takes the lock as somebody does who only looks, and lets it go a moment later.
func holdFor(t *testing.T, name string) {
	t.Helper()
	lock, err := task.Lock(name, false)
	if err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(100*time.Millisecond, func() { lock.Close() })
}

func TestALookAtTheLockRefusesNoRunner(t *testing.T) {
	line, err := task.OpenQueue(filepath.Join(t.TempDir(), "queue.json"))
	if err != nil {
		t.Fatal(err)
	}
	holdFor(t, task.WithSuffix(line.Path, ".running"))
	if code := runQueue(line, nil, 1, false); code != 0 {
		t.Fatalf("queue run ended with %d", code)
	}
	store, err := task.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	holdFor(t, filepath.Join(store.Dir, "lock"))
	lock, err := supervisor.Lock(store)
	if err != nil {
		t.Fatalf("a run was refused: %v", err)
	}
	lock.Close()
}
