package supervisor

import (
	"os"
	"strings"
	"syscall"
	"testing"
	"time"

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
	for name, signs := range map[string][]os.Signal{"Ctrl-C": {os.Interrupt}, "our own queue": {Stop}, "twice": {syscall.SIGTERM, syscall.SIGTERM}} {
		t.Run(name, func(t *testing.T) {
			r := prepare(t, "command")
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
