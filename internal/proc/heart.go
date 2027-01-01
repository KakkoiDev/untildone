package proc

import (
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// Heart is the worker's side of the promise to the supervisor. Beat(due, note): alive now, and will say so again within due seconds.
type Heart struct {
	path   string
	Write  func(path string, value any) error // takes the API key out of the commands (P114)
	parent int
	exit   func(int)
	Folder *Folder // the project; nil: nobody looks whether it is still there

	mu       sync.Mutex
	child    int
	commands [][]any // [text, when it ended or nil] of the one that runs, and of those that ended just now
	alive    [][]any // [process group, when it started] of the worker and of its command: what a killed supervisor leaves behind
	last     time.Time
	note     string
}

func NewHeart(path string) *Heart {
	return &Heart{path: path, Write: task.WriteJSON, parent: os.Getppid(), exit: os.Exit, commands: [][]any{}, alive: [][]any{{os.Getpid(), Born(os.Getpid())}}}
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

// orphaned ends us when the supervisor is gone: the work is for its successor. So does a project folder that is gone.
func (h *Heart) orphaned() {
	if os.Getppid() != h.parent || h.Folder.Gone() { // nothing is written into a folder that is gone: it would be made again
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
	// A promise of more seconds than a duration holds was read as one of long ago, and "inf" for a wait is such a number. 30 years do.
	due = min(due, 1e9)
	var child any
	if h.child != 0 {
		child = h.child
	}
	return h.Write(h.path, py.NewObject("due", task.Now()+due, "in", due, "note", note, "child", child, "commands", h.commands, "pid", os.Getpid(), "alive", h.alive))
}

// JustNow is how many seconds after its end a command can still be the one that sent a signal: a busy machine is slow to tell.
const JustNow = 1.0

// Running is told the command that OnChild comes for next.
func (h *Heart) Running(command string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.commands = append(slices.DeleteFunc(h.commands, func(row []any) bool { return row[1] == nil || task.Now()-row[1].(float64) > JustNow }), []any{command, nil})
}

// OnChild tells the supervisor which process group has to go with the worker; 0: none any more.
// An error: it could not be told.
func (h *Heart) OnChild(pid int) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if last := len(h.commands) - 1; pid == 0 && last >= 0 && h.commands[last][1] == nil {
		h.commands[last][1] = task.Now()
	}
	h.child, h.last = pid, time.Time{}
	h.alive = h.alive[:1]
	if pid != 0 {
		h.alive = append(h.alive, []any{pid, Born(pid)})
	}
	return h.beat(20, "tool")
}
