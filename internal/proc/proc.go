// Package proc starts programs, and notices the ones that run away.
package proc

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/KakkoiDev/untildone/internal/py"
)

const (
	Most    = 300     // processes of one command
	Largest = 5 << 30 // bytes of one file a command writes
)

// Full says that the machine has no room for the moment. On a full disk the number of a new process cannot be written down.
func Full(err error) bool {
	for _, short := range []syscall.Errno{syscall.EAGAIN, syscall.ENOMEM, syscall.EMFILE, syscall.ENFILE, syscall.ENOSPC, syscall.EDQUOT} {
		if errors.Is(err, short) {
			return true
		}
	}
	return false
}

// Command is exec.Command for a program that runs in dir, in a process group of its own, without stdin.
func Command(dir string, words ...string) *exec.Cmd {
	cmd := &exec.Cmd{Path: words[0], Args: words, Dir: dir}
	if !strings.Contains(words[0], "/") {
		cmd = exec.Command(words[0], words[1:]...)
		cmd.Dir = dir
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return cmd
}

// Start waits while the machine has no room for another process, instead of ending the task. tries 0: no limit.
// make gives a new command for each try. waiting is called instead of sleeping; nil sleeps.
func Start(make func() *exec.Cmd, tries int, waiting func(seconds int, err error)) (*exec.Cmd, error) {
	return start(make, tries, waiting, (*exec.Cmd).Start)
}

func start(make func() *exec.Cmd, tries int, waiting func(int, error), begin func(*exec.Cmd) error) (cmd *exec.Cmd, err error) {
	err = WithRoom(tries, waiting, func() error {
		cmd = make()
		return begin(cmd)
	})
	if err != nil {
		return nil, err
	}
	return cmd, nil
}

// WithRoom does what a program needs before it can start, and waits like Start while there is no room for it.
func WithRoom(tries int, waiting func(seconds int, err error), do func() error) error {
	if waiting == nil {
		waiting = func(seconds int, _ error) { time.Sleep(time.Duration(seconds) * time.Second) }
	}
	for n := 1; ; n++ {
		if err := do(); err == nil || !Full(err) || n == tries {
			return err
		} else {
			waiting(min(30, 1<<min(n-1, 5)), err)
		}
	}
}

var limiting sync.Mutex

// SmallFiles starts cmd so that no file it writes can pass Largest: `yes > file` must not fill the disk.
// A child has the limits of its parent at that moment, so they are ours for as long as starting it takes.
func SmallFiles(cmd *exec.Cmd) error {
	limiting.Lock()
	defer limiting.Unlock()
	var before syscall.Rlimit
	if syscall.Getrlimit(syscall.RLIMIT_FSIZE, &before) == nil {
		limit := before
		limit.Cur = min(Largest, before.Max)
		if syscall.Setrlimit(syscall.RLIMIT_FSIZE, &limit) == nil {
			defer syscall.Setrlimit(syscall.RLIMIT_FSIZE, &before)
		}
	}
	return cmd.Start()
}

// Code is the exit code of a program that ended, or minus the number of the signal that ended it.
func Code(state *os.ProcessState) int {
	if status, ok := state.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		return -int(status.Signal())
	}
	return state.ExitCode()
}

// KillGroup ends a process and everything it started. 0 is nobody.
func KillGroup(pid int) error {
	if pid <= 1 {
		return syscall.ESRCH // 0 would be our own group, -1 every process of the user
	}
	return syscall.Kill(-pid, syscall.SIGKILL)
}

// takesItsThings is how long a command that is stopped may take to put away what it made.
const takesItsThings = 2 * time.Second

// EndGroup asks a process and everything it started to end, and kills what is still there after that: killed at once, the script of a case left
// its copy of the whole project in /tmp each time that the program hung.
func EndGroup(pid int) error {
	if pid > 1 && syscall.Kill(-pid, syscall.SIGTERM) == nil {
		for until := time.Now().Add(takesItsThings); time.Now().Before(until); time.Sleep(20 * time.Millisecond) {
			if count, _ := size(pid, nil); count == 0 { // dead ones that nobody collects do not count
				break
			}
		}
	}
	return KillGroup(pid)
}

// size is (processes, bytes of memory) of a process group and of what left it. It stops counting above Most: they multiply meanwhile.
func size(group int, left *Marked) (int, uint64) {
	if _, err := os.Stat("/proc/self/stat"); err == nil {
		return sizeProc(group, left, false)
	}
	return sizePs(group, left)
}

// sizeProc with shared: memory that several of them share is counted once, and a file of the disk that is only mapped is not counted, because the
// machine takes that memory back when it needs it. It takes longer.
func sizeProc(group int, left *Marked, shared bool) (count int, used uint64) {
	names, own := processes(), strconv.Itoa(os.Getpid())
	wanted, page, data := strconv.Itoa(group), uint64(os.Getpagesize()), make([]byte, 1024) // it runs often: on a full machine it must not add to the trouble
	for i := len(names) - 1; i >= 0 && count <= Most; i-- {                                 // the newest first
		file, err := syscall.Open("/proc/"+names[i]+"/stat", syscall.O_RDONLY|syscall.O_CLOEXEC, 0)
		if err != nil { // it ended meanwhile
			continue
		}
		n, _ := syscall.Read(file, data)
		syscall.Close(file)
		text := data[:max(n, 0)]
		field, dead := 0, false // the name in front may hold spaces and brackets
		for value := range bytes.FieldsSeq(text[bytes.LastIndexByte(text, ')')+1:]) {
			if field == 0 {
				dead = string(value) == "Z"
			}
			if field == 1 && dead { // where nobody collects them they stay for ever. Those that Adopt gave us are ours to collect
				if pid, _ := strconv.Atoi(names[i]); string(value) == own && pid != group {
					collect(pid)
				}
				break
			}
			if field == 2 && string(value) != wanted && !left.has(names[i]) {
				break
			}
			if field == 21 {
				pages, _ := strconv.ParseUint(string(value), 10, 64)
				bytes := pages * page
				if shared {
					bytes = min(bytes, share(names[i], bytes))
				}
				count, used = count+1, used+bytes
				break
			}
			field++
		}
	}
	return count, used
}

// share is the part of the memory of a process that is its own, with its part of what it shares; other when the system does not tell.
func share(pid string, other uint64) uint64 {
	data, _ := os.ReadFile("/proc/" + pid + "/smaps_rollup")
	sum, known := uint64(0), false
	for row := range bytes.Lines(data) {
		if fields := bytes.Fields(row); len(fields) == 3 && (string(fields[0]) == "Pss_Anon:" || string(fields[0]) == "Pss_Shmem:") {
			kb, _ := strconv.ParseUint(string(fields[1]), 10, 64)
			sum, known = sum+kb*1024, true
		}
	}
	if !known {
		return other
	}
	return sum
}

// sizePs is for macOS. Its ps takes "pgid=,rss=" for one column with the title ",rss=".
func sizePs(group int, left *Marked) (count int, used uint64) {
	cmd := exec.Command("ps", "-A", "-o", "pgid=", "-o", "rss=", "-o", "pid=")
	var out strings.Builder
	cmd.Stdout = &out
	if err := cmd.Start(); err != nil {
		if Full(err) { // no room even for ps
			return Most + 1, 0
		}
		return 0, 0
	}
	late := time.AfterFunc(10*time.Second, func() { cmd.Process.Kill() })
	cmd.Wait()
	if !late.Stop() {
		return 0, 0
	}
	for _, row := range strings.Split(out.String(), "\n") {
		fields := strings.Fields(row)
		if len(fields) == 3 && (fields[0] == strconv.Itoa(group) || left.has(fields[2])) {
			kb, _ := strconv.ParseUint(fields[1], 10, 64)
			count, used = count+1, used+kb*1024
		}
	}
	return count, used
}

// Born is when a process started, "" when there is none. The number alone may belong to another program by now.
func Born(pid int) string {
	if data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid)); err == nil {
		if fields := bytes.Fields(data[bytes.LastIndexByte(data, ')')+1:]); len(fields) > 19 {
			return string(fields[19])
		}
	}
	if _, err := os.Stat("/proc/self/stat"); err == nil {
		return ""
	}
	out, _ := exec.Command("ps", "-o", "lstart=", "-p", strconv.Itoa(pid)).Output()
	return strings.TrimSpace(string(out))
}

// Runaway says why this command has to be stopped now, or "". A small model wrote a script that starts itself: the whole machine stood still.
// left: what is counted although it is in another group; nil: nothing.
func Runaway(group int, left *Marked) string {
	count, used := size(group, left)
	all := Memory()
	if _, err := os.Stat("/proc/self/stat"); err == nil && count <= Most && judge(count, used, all) != "" { // five workers that share 300 MB were 1.5 GB
		count, used = sizeProc(group, left, true)
	}
	return judge(count, used, all)
}

// Memory is all there is in this machine, in bytes; 0 when nobody knows. Less in tests.
var Memory = memory

func judge(count int, used, all uint64) string {
	if count > Most {
		return fmt.Sprintf("it started more than %d processes. Does a script start itself?", Most)
	}
	if all > 0 && used > all/2 {
		return "it used more than half of the memory. Does a loop never end?"
	}
	return ""
}

// StayAwake keeps a Mac awake, which would work on nothing in its sleep. caffeinate ends together with this process.
func StayAwake(platform string) bool {
	if platform != "darwin" {
		return false
	}
	if _, err := exec.LookPath("caffeinate"); err != nil {
		return false
	}
	cmd, err := Start(func() *exec.Cmd {
		return Command("", "caffeinate", "-i", "-s", "-w", strconv.Itoa(os.Getpid()))
	}, 8, nil)
	if err == nil {
		go cmd.Wait()
	}
	return err == nil
}

// Error is the text of an error of the operating system as Python writes it: [Errno 2] No such file or directory: 'x'.
// The model has always read it like this.
func Error(err error) string {
	var code syscall.Errno
	if !errors.As(err, &code) {
		if errors.Is(err, exec.ErrNotFound) {
			code = syscall.ENOENT
		} else {
			return err.Error()
		}
	}
	text := code.Error()
	text = fmt.Sprintf("[Errno %d] %s", int(code), strings.ToUpper(text[:1])+text[1:])
	var path *os.PathError
	var program *exec.Error
	var link *os.LinkError
	switch {
	case errors.As(err, &program):
		return text + ": " + py.Repr(program.Name)
	case errors.As(err, &link):
		return text + ": " + py.Repr(link.Old) + " -> " + py.Repr(link.New)
	case errors.As(err, &path):
		return text + ": " + py.Repr(path.Path)
	}
	return text
}
