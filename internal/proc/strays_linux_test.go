package proc

import (
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Where nobody collects the dead (a container without init), every program that ended in the background still counted as one that runs.
func TestTheDeadAreNoProcessesOfACommand(t *testing.T) {
	// The parent never waits for them: all five stay there as zombies.
	cmd := Command("", "python3", "-c", "import os, time\nfor n in range(5):\n  if os.fork() == 0: os._exit(0)\ntime.sleep(20)")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { KillGroup(cmd.Process.Pid); cmd.Wait() }()
	for until := time.Now().Add(5 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		out, _ := exec.Command("ps", "-A", "-o", "pgid=,stat=").Output()
		dead := 0
		for _, row := range strings.Split(string(out), "\n") {
			if words := strings.Fields(row); len(words) == 2 && words[0] == strconv.Itoa(cmd.Process.Pid) && words[1][0] == 'Z' {
				dead++
			}
		}
		if dead == 5 {
			break
		}
		if time.Now().After(until) {
			t.Skip("they were not seen dead: ", dead)
		}
	}
	if count, _ := size(cmd.Process.Pid, nil); count != 1 {
		t.Error(count, "processes, and one runs")
	}
}

// The bench counts a hidden check while other runs, its own children, end: their exit codes are not taken away from it.
func TestTheEndOfAnotherChildIsLeftToWhoWaitsForIt(t *testing.T) {
	group, other := Command("", "sleep", "20"), Command("", "sh", "-c", "exit 4")
	if group.Start() != nil || other.Start() != nil {
		t.Fatal("did not start")
	}
	defer func() { KillGroup(group.Process.Pid); group.Wait() }()
	for until := time.Now().Add(5 * time.Second); time.Now().Before(until); time.Sleep(10 * time.Millisecond) {
		if state, _ := parentOf(strconv.Itoa(other.Process.Pid)); state == "Z" {
			break
		}
	}
	size(group.Process.Pid, nil)
	other.Wait()
	if other.ProcessState == nil || other.ProcessState.ExitCode() != 4 {
		t.Error(other.ProcessState)
	}
}
