package proc

import (
	"bytes"
	"os"
	"strconv"
	"sync/atomic"

	"golang.org/x/sys/unix"
)

// processes are the numbers of all processes, as /proc has them.
func processes() []string {
	folder, err := os.Open("/proc")
	if err != nil {
		return nil
	}
	defer folder.Close()
	names, _ := folder.Readdirnames(-1)
	out := names[:0]
	for _, name := range names {
		if name[0] >= '0' && name[0] <= '9' {
			out = append(out, name)
		}
	}
	return out
}

// environment of a process, one NUL after each entry: empty when it ended, an error when it is somebody else's.
func environment(pid string) ([]byte, error) { return os.ReadFile("/proc/" + pid + "/environ") }

var adopts atomic.Bool

// Adopt makes this process the parent of every program below it whose own parent ends. Redis, postgres and nginx go into the background and
// write their title over their environment: without the mark nobody found them, and the old server answered the check of the new program.
// Only for a process whose every child is a command, or ends before the next command begins: the worker.
func Adopt() { adopts.Store(unix.Prctl(unix.PR_SET_CHILD_SUBREAPER, 1, 0, 0, 0) == nil) }

// collect takes away a dead program that Adopt gave us. Without Adopt it is a child that somebody here waits for: the bench has its runs.
func collect(pid int) {
	if adopts.Load() {
		unix.Wait4(pid, nil, unix.WNOHANG, nil)
	}
}

// descends: this process started it, or what started it. The dead do not count.
func descends(pid string) bool {
	if !adopts.Load() {
		return false
	}
	own := strconv.Itoa(os.Getpid())
	state, parent := parentOf(pid)
	for n := 0; state != "" && n < 100; n++ {
		if n == 0 && state == "Z" {
			return false
		}
		if parent == own {
			return true
		}
		state, parent = parentOf(parent)
	}
	return false
}

// parentOf gives ("", "") when there is no such process.
func parentOf(pid string) (state, parent string) {
	data, err := os.ReadFile("/proc/" + pid + "/stat")
	if err != nil {
		return "", ""
	}
	fields := bytes.Fields(data[bytes.LastIndexByte(data, ')')+1:]) // the name in front may hold spaces and brackets
	if len(fields) < 2 {
		return "", ""
	}
	return string(fields[0]), string(fields[1])
}
