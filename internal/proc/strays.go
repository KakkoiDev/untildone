package proc

import (
	"bytes"
	"os"
	"strconv"
	"syscall"
	"time"
)

// mark is in the environment of every command: it finds those that left the process group (setsid, a daemon).
const mark = "UNTILDONE_WORKS_IN"

// Marked is what the commands in one folder started, wherever it is now. It needs /proc: on macOS there is nobody to find.
type Marked struct {
	entry []byte
	older map[string]bool // ran before; not looked at
}

// InFolder is everything with the mark of this folder.
func InFolder(folder string) *Marked { return &Marked{entry: []byte(mark + "=" + folder)} }

// FromNow leaves out what runs already.
func FromNow(folder string) *Marked {
	m := InFolder(folder)
	m.older = map[string]bool{}
	for _, name := range processes() {
		m.older[name] = true
	}
	return m
}

// Env is the mark, for the environment of a command.
func (m *Marked) Env() string { return string(m.entry) }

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

func (m *Marked) has(pid string) bool {
	if m == nil || m.older[pid] {
		return false
	}
	data, err := os.ReadFile("/proc/" + pid + "/environ") // empty when it ended, an error when it is somebody else's
	if err != nil || !bytes.Contains(data, m.entry) {
		return false
	}
	for row := range bytes.SplitSeq(data, []byte{0}) {
		if bytes.Equal(row, m.entry) {
			return true
		}
	}
	return false
}

// End ends all of them. First they are stopped, until no new one appears: else a script that starts itself could be faster than we are.
func (m *Marked) End() {
	stopped, own := map[int]bool{}, os.Getpid()
	for until := time.Now().Add(3 * time.Second); ; time.Sleep(2 * time.Millisecond) {
		found, news := []int{}, false
		for _, name := range processes() {
			if pid, _ := strconv.Atoi(name); pid > 1 && pid != own && m.has(name) {
				found = append(found, pid)
				if !stopped[pid] {
					syscall.Kill(pid, syscall.SIGSTOP)
					stopped[pid], news = true, true
				}
			}
		}
		late := time.Now().After(until)
		if !news || late {
			for _, pid := range found {
				syscall.Kill(pid, syscall.SIGKILL)
			}
		}
		if len(found) == 0 || late {
			return
		}
	}
}
