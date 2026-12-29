package supervisor

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/KakkoiDev/untildone/internal/proc"
	"github.com/KakkoiDev/untildone/internal/task"
)

func (r *run) child() int { return integer(task.ReadObject(r.keeper.beatPath()).Get("child")) }

// `pkill untildone`, as a command of the model.
func TestASignalWhileACommandRunsDoesNotEndTheRun(t *testing.T) {
	r := prepare(t, "command exit=0")
	child := 0
	go func() {
		r.until(func() bool { child = r.child(); return child != 0 })
		r.stop <- syscall.SIGTERM
	}()
	r.ends(Done)
	if got := r.events("worker_restart"); len(got) != 1 || !strings.Contains(got[0].String("why"), "signal") || !gone(child) {
		t.Errorf("%v, the command is gone: %v", got, gone(child))
	}
}

func TestWhatStopsItForCertain(t *testing.T) {
	for name, signs := range map[string][]os.Signal{"Ctrl-C": {os.Interrupt}, "our own queue": {Stop}, "twice": {syscall.SIGTERM, syscall.SIGTERM}, "a check that sends nothing": {syscall.SIGTERM}} {
		t.Run(name, func(t *testing.T) {
			r := prepare(t, "command")
			if strings.HasPrefix(name, "a check") {
				r = prepare(t, "command=check")
			}
			r.keeper.Config.MaxWait = 30
			go func() {
				r.until(func() bool { return r.child() != 0 })
				for _, sign := range signs {
					r.stop <- sign
					time.Sleep(500 * time.Millisecond)
				}
			}()
			r.ends(Interrupted)
		})
	}
}

// On a busy machine the check begins before the signal of the command arrives.
func TestTheCommandBeforeTheCheckIsTheOne(t *testing.T) {
	path := t.TempDir() + "/heartbeat.json"
	h := proc.NewHeart(path)
	h.Running("pkill untildone")
	h.OnChild(4_000_001)
	h.OnChild(0)
	h.Running("grep -q ok out.txt")
	h.OnChild(4_000_002)
	b := Blame{}
	if !b.On(t.TempDir(), task.ReadObject(path)) || b.command != "pkill untildone" {
		t.Error(b)
	}
	time.Sleep(1100 * time.Millisecond)
	if b.On(t.TempDir(), task.ReadObject(path)) {
		t.Error("a check that sends nothing is blamed")
	}
}

func TestOnlyACommandThatDoesItEachTimeIsACrash(t *testing.T) {
	for script, skipped := range map[string]bool{"command command command command exit=0": true, "command exit=0": false} {
		r := prepare(t, script)
		stop := make(chan bool)
		go func() {
			for want := 0; ; {
				select {
				case <-stop:
					return
				case <-time.After(10 * time.Millisecond):
					// The restart first: a child that was read before it may be the last command, and a signal that soon after its end is
					// taken for one of its own and is not heard. It was sent once only, so on a busy machine the test did not end.
					if len(r.events("worker_restart")) == want && r.child() != 0 {
						r.stop <- syscall.SIGTERM
						want++
					}
				}
			}
		}()
		r.ends(Done)
		close(stop)
		if _, err := os.Stat(r.keeper.Store.Dir + "/skip"); (err == nil) != skipped {
			t.Errorf("%s: %v", script, err)
		}
	}
}

// On a busy machine the worker may end first, and the signal of the same command arrives when nothing runs any more.
func TestASignalThatComesLate(t *testing.T) {
	r := prepare(t, "command exit=0")
	r.keeper.Config.MaxWait = 30
	go func() {
		r.until(func() bool { return r.child() != 0 })
		syscall.Kill(integer(task.ReadObject(r.keeper.beatPath()).Get("pid")), syscall.SIGTERM)
		r.until(func() bool { return len(r.events("worker_restart")) == 1 })
		r.stop <- syscall.SIGTERM
	}()
	r.ends(Done)
}

func TestWhatCanSendASignal(t *testing.T) {
	root := t.TempDir()
	for command, want := range map[string]int{"sleep 30": no, "grep -q ok out.txt": no, "echo skilled": no, "python3 test_it.py": no,
		"pkill untildone": surely, "sudo killall x": surely, "kill $PPID": surely, "python3 -c 'import os; os.kill(1, 15)'": surely, "docker stop x": surely} {
		if got := canSend(root, command); got != want {
			t.Errorf("%q: %v", command, got)
		}
	}
	os.WriteFile(root+"/s.sh", []byte("kill $1\n"), 0o666)
	if canSend(root, "bash s.sh") != surely || canSend(root, "make") != maybe {
		t.Error("the script was not looked at")
	}
}

// Found by the fuzzer: every signal of a person met a check and was blamed on it, and after some the step was given up.
func TestAPersonWhoRepeatsTheSignalIsHeard(t *testing.T) {
	r := prepare(t, "command=check command=check command=check")
	os.WriteFile(filepath.Dir(r.keeper.Store.Dir)+"/notes.txt", []byte("where to stop\n"), 0o666)
	go func() {
		for want := range 2 {
			r.until(func() bool { return r.child() != 0 && len(r.events("worker_restart")) == want })
			time.Sleep(burst)
			r.stop <- syscall.SIGTERM
		}
	}()
	r.ends(Interrupted)
	if n := len(r.events("worker_restart")); n != 1 {
		t.Errorf("%d restarts", n)
	}
}

// The clock of the supervisor is wrong by an hour, as after a jump between two signs of life.
func TestTheClockOnTheWallDoesNotCount(t *testing.T) {
	defer func() { task.Clock = time.Now }()
	for _, off := range []time.Duration{time.Hour, -time.Hour} {
		task.Clock = func() time.Time { return time.Now().Add(off) }
		r := prepare(t, "freeze live")
		began := time.Now()
		go func() {
			r.until(func() bool { return len(r.events("worker_restart")) == 1 })
			time.Sleep(time.Second)
			r.stop <- os.Interrupt
		}()
		r.ends(Interrupted)
		if n := len(r.events("worker_restart")); n != 1 || time.Since(began) > 15*time.Second {
			t.Errorf("%v: %d restarts, %v", off, n, time.Since(began))
		}
	}
}
