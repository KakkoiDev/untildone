package workspace

import (
	"bufio"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/KakkoiDev/untildone/internal/proc"
	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// The test program is also a worker that runs one command.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == Helper { // and, on Linux, what a confined command begins as
		os.Exit(Confine(os.Args[2:]))
	}
	if folder := os.Getenv("ONE_COMMAND_IN"); folder != "" {
		heart := proc.NewHeart(filepath.Join(folder, ".untildone/heartbeat.json"))
		s := New(folder, nil, 30)
		s.Beat, s.OnChild = heart.Beat, heart.OnChild
		os.Stdout.WriteString("now\n")
		s.Run(os.Getenv("ONE_COMMAND"), 0, false)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// A worker that is killed right after it started a command, before anybody was told the number of its process group, left the command
// running for ever: 9,986 processes of a script that starts itself, for eight hours.
func TestNoCommandWithoutItsNumberWrittenDown(t *testing.T) {
	folder := t.TempDir()
	os.Mkdir(filepath.Join(folder, ".untildone"), 0o777)
	pids, beat := filepath.Join(folder, "pids"), filepath.Join(folder, ".untildone/heartbeat.json")
	rounds, began, survived := 200, 0, 0
	if n, err := strconv.Atoi(os.Getenv("ROUNDS")); err == nil {
		rounds = n
	}
	for range rounds {
		os.Remove(pids)
		task.WriteJSON(beat, py.NewObject("child", nil))
		cmd := proc.Command("", os.Args[0])
		cmd.Env = append(os.Environ(), "ONE_COMMAND_IN="+folder, "ONE_COMMAND=echo $$ > pids; exec sleep 20")
		out, _ := cmd.StdoutPipe()
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		bufio.NewReader(out).ReadString('\n')
		time.Sleep(time.Duration(rand.IntN(12_000)) * time.Microsecond)
		proc.KillGroup(cmd.Process.Pid) // what the supervisor does
		cmd.Wait()
		child, _ := task.ReadObject(beat).Get("child").(int64)
		proc.KillGroup(int(child))
		time.Sleep(15 * time.Millisecond)
		data, _ := os.ReadFile(pids)
		if pid, err := strconv.Atoi(strings.TrimSpace(string(data))); err == nil {
			began++
			if !gone(pid) {
				survived++
				proc.KillGroup(pid)
			}
		}
	}
	t.Logf("%d rounds, the command had begun in %d", rounds, began)
	if survived > 0 {
		t.Errorf("in %d of them it outlived the worker", survived)
	}
}

// gone: ended, at most not collected yet.
func gone(pid int) bool {
	for range 20 {
		data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
		if err == nil && strings.Contains(string(data), ") Z ") || syscall.Kill(pid, 0) != nil {
			return true
		}
		time.Sleep(10 * time.Millisecond)
	}
	return false
}
