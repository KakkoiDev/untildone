//go:build unix && !linux

package engine

import (
	"io"
	"os"
	"syscall"
)

// On macOS and the BSDs, F_GETLK also sees the locks of flock.
func lockSeen(file *os.File) sight {
	lock := syscall.Flock_t{Type: syscall.F_WRLCK, Whence: io.SeekStart}
	if syscall.FcntlFlock(file.Fd(), syscall.F_GETLK, &lock) != nil {
		return maybe
	}
	if lock.Type != syscall.F_UNLCK {
		return taken
	}
	return free
}
