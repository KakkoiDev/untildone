package proc

import (
	"bytes"
	"os"
	"slices"
	"strconv"
	"syscall"
	"time"
)

// mark is in the environment of every command: it finds those that left the process group (setsid, a daemon).
const mark = "UNTILDONE_WORKS_IN"

// Marked is what the commands in one folder started, wherever it is now. On macOS
// the programs of the system itself do not show their environment and are not found.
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

func (m *Marked) has(pid string) bool {
	if m == nil || m.older[pid] {
		return false
	}
	data, err := environment(pid)
	if err != nil || !bytes.Contains(data, m.entry) {
		return descends(pid)
	}
	for row := range bytes.SplitSeq(data, []byte{0}) {
		// Also those of a copy of the project that we tried something in (.untildone/final-look): the worker that ends them can be gone.
		if bytes.Equal(row, m.entry) || bytes.HasPrefix(row, slices.Concat(m.entry, []byte("/.untildone/"))) {
			return true
		}
	}
	return descends(pid)
}

// stopsFor is how long End only stops them while new ones appear. Then it kills what it finds, again and again until nothing is left, for endsFor
// more: one that cannot be killed (it waits for a disk) must not hold the run. Less in tests.
var stopsFor, endsFor = 3 * time.Second, 10 * time.Second

// End ends all of them. First they are stopped, until no new one appears: else a script that starts itself could be faster than we are.
func (m *Marked) End() {
	stopped, own := map[int]bool{}, os.Getpid()
	for until := time.Now().Add(stopsFor); ; time.Sleep(2 * time.Millisecond) {
		found, news := []int{}, false
		for _, name := range processes() {
			if pid, _ := strconv.Atoi(name); pid > 1 && pid != own && m.has(name) {
				if !stopped[pid] {
					if syscall.Kill(pid, syscall.SIGSTOP) == syscall.EPERM { // of another user: waiting does not end it either
						continue
					}
					stopped[pid], news = true, true
				}
				found = append(found, pid)
			}
		}
		if !news || time.Now().After(until) {
			for _, pid := range found {
				syscall.Kill(pid, syscall.SIGKILL)
			}
		}
		if len(found) == 0 || time.Now().After(until.Add(endsFor)) {
			return
		}
	}
}
