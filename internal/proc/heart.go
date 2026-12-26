package proc

import (
	"os"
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
	h.beat(due, note)
}

func (h *Heart) beat(due float64, note string) {
	if os.Getppid() != h.parent { // the supervisor is gone: leave the work to its successor
		KillGroup(h.child)
		h.exit(9)
	}
	if time.Since(h.last) > 500*time.Millisecond || note != h.note {
		h.last, h.note = time.Now(), note
		var child any
		if h.child != 0 {
			child = h.child
		}
		// Not being able to write is a broken promise: the supervisor then does what is needed.
		task.WriteJSON(h.path, py.NewObject("due", task.Now()+due, "note", note, "child", child, "pid", os.Getpid(), "alive", h.alive))
	}
}

// OnChild tells the supervisor which process group has to go with the worker; 0: none any more.
func (h *Heart) OnChild(pid int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.child, h.last = pid, time.Time{}
	h.alive = h.alive[:1]
	if pid != 0 {
		h.alive = append(h.alive, []any{pid, Born(pid)})
	}
	h.beat(20, "tool")
}
