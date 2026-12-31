package proc

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"syscall"
	"testing"
	"time"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

func TestAMachineWithoutRoomIsWaitedFor(t *testing.T) {
	left, waits := 3, []int{}
	full := func(cmd *exec.Cmd) error {
		if left > 0 {
			left--
			return &os.PathError{Op: "fork/exec", Path: "true", Err: syscall.EAGAIN}
		}
		return cmd.Start()
	}
	waiting := func(seconds int, _ error) { waits = append(waits, seconds) }
	cmd, err := start(func() *exec.Cmd { return Command("", "true") }, 0, waiting, full)
	if err != nil || cmd.Wait() != nil || !reflect.DeepEqual(waits, []int{1, 2, 4}) {
		t.Error(err, waits)
	}
	left, waits = 99, nil
	if _, err := start(func() *exec.Cmd { return Command("", "true") }, 8, waiting, full); !errors.Is(err, syscall.EAGAIN) || !reflect.DeepEqual(waits, []int{1, 2, 4, 8, 16, 30, 30}) {
		t.Error(err, waits)
	}
	if _, err := Start(func() *exec.Cmd { return Command("", "no-such-program-x") }, 0, waiting); !errors.Is(err, exec.ErrNotFound) {
		t.Error(err)
	}
}

func TestSizeCountsTheWholeGroup(t *testing.T) {
	cmd := Command("", "bash", "-c", "sleep 20 & sleep 20 & exec -a 'odd) name (' sleep 20")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { KillGroup(cmd.Process.Pid); cmd.Wait() }()
	time.Sleep(500 * time.Millisecond)
	for name, size := range map[string]func(int) (int, uint64){"size": func(group int) (int, uint64) { return size(group, nil) }, "ps": func(group int) (int, uint64) { return sizePs(group, nil) }} {
		if _, err := exec.LookPath("ps"); err != nil && name == "ps" {
			continue
		}
		if n, used := size(cmd.Process.Pid); n != 3 || used < 100_000 || used > 100_000_000 {
			t.Error(name, n, used)
		}
	}
	if why := Runaway(cmd.Process.Pid, nil); why != "" {
		t.Error(why)
	}
	if all := memory(); all < 1<<28 || all > 1<<46 {
		t.Error(all)
	}
}

func TestCodesAreThoseOfPython(t *testing.T) {
	for command, want := range map[string]int{"exit 3": 3, "kill -9 $$": -9, "true": 0} {
		cmd := Command("", "bash", "-c", command)
		cmd.Run()
		if got := Code(cmd.ProcessState); got != want {
			t.Error(command, got)
		}
	}
	if KillGroup(0) == nil || KillGroup(-1) == nil || KillGroup(1) == nil {
		t.Error("that was everybody")
	}
}

func TestOurOwnLimitStaysAsItWas(t *testing.T) {
	var before, after syscall.Rlimit
	syscall.Getrlimit(syscall.RLIMIT_FSIZE, &before)
	cmd := Command("", "true")
	if SmallFiles(cmd) != nil || cmd.Wait() != nil {
		t.Fatal("did not run")
	}
	syscall.Getrlimit(syscall.RLIMIT_FSIZE, &after)
	if before != after {
		t.Error(before, after)
	}
}

func TestTheHeart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "heartbeat.json")
	h := NewHeart(path)
	h.Beat(30, "wait")
	got := task.ReadObject(path)
	if due, _ := got.Get("due").(float64); due < task.Now()+25 || due > task.Now()+30 || got.String("note") != "wait" || got.Get("child") != nil || !got.Has("child") || got.Get("pid") != int64(os.Getpid()) {
		t.Error(got)
	}
	h.OnChild(77)
	if got := task.ReadObject(path); got.Get("child") != int64(77) || got.String("note") != "tool" {
		t.Error(got)
	}
	os.Remove(path)
	h.Beat(15, "tool")
	if len(task.ReadObject(path).Keys()) != 0 {
		t.Error("written again within half a second")
	}
	h.OnChild(0)
	if got := task.ReadObject(path); got.Get("child") != nil || got.Len() != 7 {
		t.Error(got)
	}
	h.OnChild(os.Getppid())
	if got := py.Dumps(task.ReadObject(path).Get("alive"), true); got != fmt.Sprintf(`[[%d, "%s"], [%d, "%s"]]`, os.Getpid(), Born(os.Getpid()), os.Getppid(), Born(os.Getppid())) || Born(os.Getpid()) == "" || Born(1<<22+1) != "" {
		t.Error(got)
	}
	// The supervisor is gone: end the command that runs, and ourselves.
	cmd, code := Command("", "sleep", "20"), 0
	cmd.Start()
	h.OnChild(cmd.Process.Pid)
	h.parent, h.exit = -5, func(c int) { code = c }
	h.Beat(15, "tool")
	cmd.Wait()
	if code != 9 || Code(cmd.ProcessState) != -9 {
		t.Error(code, cmd.ProcessState)
	}
}

func TestAMacIsKeptAwake(t *testing.T) {
	folder := t.TempDir()
	os.WriteFile(folder+"/caffeinate", []byte("#!/bin/sh\necho \"$@\" > "+folder+"/called\n"), 0o755)
	t.Setenv("PATH", folder+":"+os.Getenv("PATH"))
	if StayAwake("linux") || !StayAwake("darwin") {
		t.Error("wrong platform")
	}
	var got []byte
	for range 100 {
		if got, _ = os.ReadFile(folder + "/called"); len(got) > 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if string(got) != "-i -s -w "+strconv.Itoa(os.Getpid())+"\n" {
		t.Errorf("%q", got)
	}
}

func TestTheThreadsAreThereFromTheStart(t *testing.T) {
	Warm()
	list, err := os.ReadDir("/proc/self/task")
	if err != nil {
		t.Skip(err)
	}
	if len(list) < 16 {
		t.Error(len(list), "threads")
	}
}

func TestWhatIsARunaway(t *testing.T) {
	for _, c := range []struct {
		count     int
		used, all uint64
		want      string
	}{{300, 50, 100, ""}, {301, 0, 100, "it started more than 300 processes. Does a script start itself?"}, {1, 51, 100, "it used more than half of the memory. Does a loop never end?"}, {1, 51, 0, ""}} {
		if got := judge(c.count, c.used, c.all); got != c.want {
			t.Error(c, got)
		}
	}
}
