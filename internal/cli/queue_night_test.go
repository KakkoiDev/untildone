package cli

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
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

// The runner was killed, its number belongs to somebody else by now, and a screen that shows the line looks at the lock just then.
func TestALookAtTheLockIsNotTakenForTheRunner(t *testing.T) {
	other := exec.Command("sleep", "60")
	if err := other.Start(); err != nil {
		t.Fatal(err)
	}
	ended := make(chan struct{})
	go func() { other.Wait(); close(ended) }()
	defer other.Process.Kill()
	line, err := task.OpenQueue(filepath.Join(t.TempDir(), "queue.json"))
	if err != nil {
		t.Fatal(err)
	}
	name := task.WithSuffix(line.Path, ".running")
	if err := os.WriteFile(name, []byte(strconv.Itoa(other.Process.Pid)), 0o666); err != nil {
		t.Fatal(err)
	}
	looks := make(chan struct{})
	defer close(looks)
	for range 4 {
		go func() {
			for {
				select {
				case <-looks:
					return
				default:
					running(line)
				}
			}
		}()
	}
	for range 2000 {
		if !stopRunner(line, time.Second) {
			t.Fatal("it waits for a runner that is not there")
		}
	}
	select {
	case <-ended:
		t.Fatal("queue stop ended a process that is no runner")
	case <-time.After(100 * time.Millisecond):
	}
}

func TestAFullDiskDoesNotEndTheLine(t *testing.T) {
	line, err := task.OpenQueue(filepath.Join(t.TempDir(), "queue.json"))
	if err != nil {
		t.Fatal(err)
	}
	// a folder that is gone: the task is tried and counted without a program being started
	if _, err := line.Add("goal", filepath.Join(t.TempDir(), "gone"), "true", false); err != nil {
		t.Fatal(err)
	}
	write, writes := task.WriteRows, 0
	defer func() { task.WriteRows = write }()
	task.WriteRows = func(path string, value any) error {
		if writes++; writes == 1 || writes == 4 || writes == 5 {
			return &fs.PathError{Op: "write", Path: path, Err: syscall.ENOSPC}
		}
		return write(path, value)
	}
	code := runQueue(line, nil, 1, false)
	rows, err := line.Rows()
	if err != nil || code != 1 || len(rows) != 1 || rows[0].Status != "failed" || rows[0].Errors != 3 {
		t.Fatalf("code %d, err %v, rows %+v", code, err, rows[0])
	}
}
