package engine

import (
	"os"
	"strconv"
	"strings"
	"syscall"
)

type sight int

const (
	free  sight = iota
	maybe       // the system does not tell for certain
	taken
)

// held says whether a process has the flock on this file.
//
// Trying to take the lock would tell, but whoever starts in that moment would believe that another one is running. So the system
// is asked who has it. Only when it is not certain, or when it says "nobody" and `likely` has a reason to doubt that, the lock is tried.
func held(path string, likely func() bool) bool {
	if info, err := stat(path); err != nil || info == nil {
		return false
	}
	file, err := os.Open(path)
	if err != nil {
		return likely()
	}
	defer file.Close()
	switch seen := lockSeen(file); {
	case seen == taken:
		return true
	case seen == free && !likely():
		return false
	}
	if err = syscall.Flock(int(file.Fd()), syscall.LOCK_SH|syscall.LOCK_NB); err == nil {
		_ = syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
	}
	return err == syscall.EWOULDBLOCK
}

// pidIn is the process that a file names, or 0.
func pidIn(path string) int {
	pid, _ := strconv.Atoi(strings.TrimSpace(string(small(path))))
	return pid
}
