package proc

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// The test program is also one that starts another, writes its number down and waits, to be killed at that moment.
func TestMain(m *testing.M) {
	if depth, err := strconv.Atoi(os.Getenv("TEST_TREE")); err == nil { // starts two like itself, each in a session of its own: 127 at most
		for range 2 * min(depth, 1) {
			next := exec.Command(os.Args[0])
			next.Env = append(os.Environ(), "TEST_TREE="+strconv.Itoa(depth-1))
			next.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
			next.Start()
			time.Sleep(20 * time.Millisecond)
		}
		time.Sleep(10 * time.Second)
		return
	}
	if folder := os.Getenv("HOLD_IN"); folder != "" {
		StartHeld(func() *exec.Cmd { return Command(folder, "touch", "began") }, 1, nil, func(pid int) error {
			os.WriteFile(filepath.Join(folder, "pid.new"), []byte(strconv.Itoa(pid)), 0o666)
			os.Rename(filepath.Join(folder, "pid.new"), filepath.Join(folder, "pid"))
			time.Sleep(time.Minute)
			return nil
		})
		os.Exit(1)
	}
	os.Exit(m.Run())
}

func there(path string) bool { _, err := os.Stat(path); return err == nil }

func soon(t *testing.T, what string, true func() bool) {
	t.Helper()
	for until := time.Now().Add(10 * time.Second); time.Now().Before(until); time.Sleep(5 * time.Millisecond) {
		if true() {
			return
		}
	}
	t.Fatal("not within 10 s: " + what)
}

func TestNothingBeginsWhenItsStarterDies(t *testing.T) {
	folder := t.TempDir()
	starter := Command("", os.Args[0])
	starter.Env = append(os.Environ(), "HOLD_IN="+folder)
	if err := starter.Start(); err != nil {
		t.Fatal(err)
	}
	soon(t, "the number", func() bool { return there(filepath.Join(folder, "pid")) })
	data, _ := os.ReadFile(filepath.Join(folder, "pid"))
	pid, _ := strconv.Atoi(string(data))
	if pid < 2 || Born(pid) == "" {
		t.Fatal(pid)
	}
	time.Sleep(200 * time.Millisecond)
	if there(filepath.Join(folder, "began")) {
		t.Error("it did not wait")
	}
	starter.Process.Kill()
	starter.Wait()
	soon(t, "the end of what waits", func() bool { return dead(pid) })
	if there(filepath.Join(folder, "began")) {
		t.Error("it began")
	}
}

// dead: at most not collected yet.
func dead(pid int) bool {
	data, _ := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	return syscall.Kill(pid, 0) != nil || strings.Contains(string(data), ") Z ")
}

func TestTheProgramBehindTheDoor(t *testing.T) {
	folder := t.TempDir()
	good := func(int) error { return nil }
	run := func(words ...string) (string, int, int) {
		var out strings.Builder
		known := 0
		cmd, err := StartHeld(func() *exec.Cmd {
			cmd := Command(folder, words...)
			cmd.Stdout, cmd.Stderr = &out, &out
			return cmd
		}, 1, nil, func(pid int) error { known = pid; return nil })
		if err != nil {
			t.Fatal(words, err)
		}
		if known != cmd.Process.Pid {
			t.Error("another number", known, cmd.Process.Pid)
		}
		cmd.Wait()
		return out.String(), Code(cmd.ProcessState), known
	}
	if out, code, pid := run("bash", "-c", `echo "$0|$1|$2|$$"; exit 7`, "a b", "", "$(x)*"); code != 7 || out != "a b||$(x)*|"+strconv.Itoa(pid)+"\n" {
		t.Error(out, code)
	}
	if _, code, _ := run("bash", "-c", "kill -9 $$"); code != -9 {
		t.Error(code)
	}
	// Nothing of the door is left: no open file, no name, and stdin is empty.
	if out, _, _ := run("bash", "-c", `(: <&3) 2>&-  || echo closed; env | grep -c untildone_go; read -r x || echo end`); out != "closed\n0\nend\n" {
		t.Errorf("%q", out)
	}
	os.WriteFile(filepath.Join(folder, "no"), nil, 0o644)
	os.WriteFile(filepath.Join(folder, "yes"), []byte("#!/bin/sh\necho yes\n"), 0o755)
	if out, code, _ := run("./yes"); out != "yes\n" || code != 0 {
		t.Error(out, code)
	}
	for word, want := range map[string]error{"no-such-program": exec.ErrNotFound, "./none": syscall.ENOENT, folder: syscall.EACCES, "./no": syscall.EACCES} {
		if _, err := StartHeld(func() *exec.Cmd { return Command(folder, word) }, 1, nil, good); !errors.Is(err, want) {
			t.Error(word, err)
		}
	}
	// Nobody could be told: it does not begin.
	pid := 0
	_, err := StartHeld(func() *exec.Cmd { return Command(folder, "touch", "began") }, 1, nil, func(n int) error { pid = n; return syscall.EROFS })
	if unknown := (*NotKnown)(nil); !errors.As(err, &unknown) || !errors.Is(err, syscall.EROFS) || there(filepath.Join(folder, "began")) || !dead(pid) {
		t.Error(err, pid)
	}
}

func TestWhatLeftTheGroupIsFound(t *testing.T) {
	folder, pids := t.TempDir(), []int{}
	begin := func(mark ...string) int {
		cmd := Command(folder, "python3", "-c", "import time; time.sleep(60)") // not `sleep`: a Mac does not show the environment of its own programs
		cmd.Env = append(os.Environ(), mark...)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		go cmd.Wait()
		t.Cleanup(func() { cmd.Process.Kill() })
		pids = append(pids, cmd.Process.Pid)
		return cmd.Process.Pid
	}
	mark := InFolder(folder).Env()
	other, longer, none, before := begin(mark+"/sub"), begin("X"+mark), begin(), begin(mark)
	own := FromNow(folder)
	after := begin(mark)
	time.Sleep(500 * time.Millisecond) // python3 can be a script that starts the real one
	if n, _ := size(1<<22+5, own); n != 1 {
		t.Error("counted", n)
	}
	own.End()
	if !dead(after) || dead(before) || dead(other) || dead(longer) || dead(none) {
		t.Error("only the new one should be gone")
	}
	InFolder(folder).End()
	if !dead(before) || dead(other) || dead(longer) || dead(none) {
		t.Error("only those with the mark should be gone")
	}
}

// Real, on a slow machine of GitHub: the time to stop a script that starts itself was over, what was there was killed once, and 312 that had
// begun meanwhile went on.
func TestWhatMultipliesIsEndedAlsoWhenTheTimeToStopItIsOver(t *testing.T) {
	defer func(was time.Duration) { stopsFor = was }(stopsFor)
	stopsFor = 0
	own := FromNow(t.TempDir())
	first := exec.Command(os.Args[0])
	first.Env = append(os.Environ(), own.Env(), "TEST_TREE=6")
	first.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := first.Start(); err != nil {
		t.Fatal(err)
	}
	go first.Wait()
	left := func() (many int) {
		for _, pid := range processes() {
			if own.has(pid) {
				many++
			}
		}
		return many
	}
	for late := time.Now().Add(8 * time.Second); left() < 12 && time.Now().Before(late); {
		time.Sleep(time.Millisecond)
	}
	own.End()
	time.Sleep(200 * time.Millisecond)
	if many := left(); many != 0 {
		t.Errorf("%d are still there", many)
		stopsFor = 3 * time.Second
		own.End()
	}
}
