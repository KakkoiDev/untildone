package proc

import (
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// Heart is the worker's side of the promise to the supervisor. Beat(due, note): alive now, and will say so again within due seconds.
type Heart struct {
	path   string
	parent int
	exit   func(int)

	mu    sync.Mutex
	child int
	ended float64 // when the last command ended
	alive [][]any // [process group, when it started] of the worker and of its command: what a killed supervisor leaves behind
	last  time.Time
	note  string
}

func NewHeart(path string) *Heart {
	return &Heart{path: path, parent: os.Getppid(), exit: os.Exit, alive: [][]any{{os.Getpid(), Born(os.Getpid())}}}
}

// For is the heart of a worker that was told who its supervisor is: that one may be gone before the worker could ask.
func (h *Heart) For(supervisor int) *Heart {
	h.parent = supervisor
	return h
}

func (h *Heart) Beat(due float64, note string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.beat(due, note) // not being able to write is a broken promise: the supervisor then does what is needed
}

// orphaned ends us when the supervisor is gone: the work is for its successor.
func (h *Heart) orphaned() {
	if os.Getppid() != h.parent {
		KillGroup(h.child)
		InFolder(filepath.Dir(filepath.Dir(h.path))).End()
		h.exit(9)
	}
}

// Watch looks for the supervisor also while nothing beats, as in a long wait for the server. It is no sign of life: that must come from the work.
func (h *Heart) Watch() {
	for {
		time.Sleep(500 * time.Millisecond)
		h.mu.Lock()
		h.orphaned()
		h.mu.Unlock()
	}
}

func (h *Heart) beat(due float64, note string) error {
	h.orphaned()
	if time.Since(h.last) <= 500*time.Millisecond && note == h.note {
		return nil
	}
	h.last, h.note = time.Now(), note
	var child any
	if h.child != 0 {
		child = h.child
	}
	return task.WriteJSON(h.path, py.NewObject("due", task.Now()+due, "in", due, "note", note, "child", child, "ended", h.ended, "pid", os.Getpid(), "alive", h.alive))
}

// OnChild tells the supervisor which process group has to go with the worker; 0: none any more.
// An error: it could not be told.
func (h *Heart) OnChild(pid int) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.child != 0 && pid == 0 {
		h.ended = task.Now()
	}
	h.child, h.last = pid, time.Time{}
	h.alive = h.alive[:1]
	if pid != 0 {
		h.alive = append(h.alive, []any{pid, Born(pid)})
	}
	return h.beat(20, "tool")
}
