package proc

import (
	"errors"
	"io/fs"
	"os"
	"syscall"

	"github.com/KakkoiDev/untildone/internal/task"
)

// Folder is the project folder as it was when a run began. It is held open: its number on the disk is then not given to a new one.
type Folder struct {
	path string
	held *os.File
}

// HoldFolder gives nil when the folder cannot be opened; nil is never gone.
func HoldFolder(path string) *Folder {
	held, err := os.Open(path)
	if err != nil {
		return nil
	}
	task.Held = path // nor is it made again by a write that is under way at that moment
	return &Folder{path, held}
}

// Gone says that the folder was deleted or moved away, also when something else has its name now. The run made a new, empty one there,
// did its work in it, and said that the task was done.
func (f *Folder) Gone() bool {
	if f == nil {
		return false
	}
	now, err := os.Stat(f.path)
	if err != nil {
		return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)
	}
	then, err := f.held.Stat()
	return err == nil && !os.SameFile(now, then)
}

// Again makes the folder anew where it was, empty. nil when something else has its name now, or it cannot be made.
func (f *Folder) Again() *Folder {
	if _, err := os.Lstat(f.path); !errors.Is(err, fs.ErrNotExist) || os.Mkdir(f.path, 0o777) != nil {
		return nil
	}
	return HoldFolder(f.path)
}
