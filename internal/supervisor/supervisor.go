// Package supervisor keeps a worker (and optionally the model server) alive. It contains no agent logic, so there is little in it to fail.
//
// The worker promises when it will next give a sign of life. If it breaks the promise it is killed with everything it started,
// and a new one continues from the state file. Killing the supervisor is safe too: run the same command again.
package supervisor

import (
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"time"

	"github.com/KakkoiDev/untildone/internal/llm"
	"github.com/KakkoiDev/untildone/internal/proc"
	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// Exit codes of a run.
const (
	Done        = 0
	Incomplete  = 2
	CannotRun   = 3
	Finished    = 5
	Interrupted = 130
)

// WorkerIncomplete is what the worker process says for Incomplete: a Go program that breaks down ends with 2, and that must
// not look like a result.
const WorkerIncomplete = 12

// Supervisor runs one task to its end.
type Supervisor struct {
	Store  *task.Store
	Config task.Config
	Say    func(string)
	Worker []string // the command of the worker, without the folder

	client         *llm.Client
	server, worker *process
	due            float64 // the promise made for a worker that is starting, also when its file could not be written
	restarts       int
	stop           <-chan os.Signal
}

// process is a started program that somebody waits for.
type process struct {
	cmd  *exec.Cmd
	done chan struct{}
}

func (p *process) running() bool {
	select {
	case <-p.done:
		return false
	default:
		return true
	}
}

func (p *process) kill() {
	proc.KillGroup(p.cmd.Process.Pid)
	<-p.done
}

// interrupted goes up as a panic, from wherever it waits, to Run.
type interrupted struct{}

// sleep ends early when the given process does.
func (s *Supervisor) sleep(seconds float64, until *process) {
	var ended chan struct{}
	if until != nil {
		ended = until.done
	}
	timer := time.NewTimer(time.Duration(seconds * float64(time.Second)))
	defer timer.Stop()
	select {
	case <-s.stop:
		panic(interrupted{})
	case <-ended:
	case <-timer.C:
	}
}

func (s *Supervisor) beatPath() string { return filepath.Join(s.Store.Dir, "heartbeat.json") }

// start runs words in a session of its own, with its output added to a log file.
func (s *Supervisor) start(log string, words []string) (*process, error) {
	out, err := os.OpenFile(filepath.Join(s.Store.Dir, log), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o666)
	if err != nil { // a full disk ends no run; the worker says when it cannot work
		if out, err = os.OpenFile(os.DevNull, os.O_WRONLY, 0); err != nil {
			return nil, err
		}
	}
	defer out.Close()
	cmd, err := proc.Start(func() *exec.Cmd {
		cmd := proc.Command("", words...)
		cmd.Stdout, cmd.Stderr = out, out
		return cmd
	}, 0, s.noRoom)
	if err != nil {
		return nil, err
	}
	p := &process{cmd, make(chan struct{})}
	go func() {
		cmd.Wait()
		close(p.done)
	}()
	return p, nil
}

func (s *Supervisor) noRoom(seconds int, err error) {
	s.Store.Log("no_room", "error", proc.Error(err), "wait_s", seconds)
	s.Say(fmt.Sprintf("the machine cannot start another program now (%s); trying again in %ds", proc.Error(err), seconds))
	s.sleep(float64(seconds), nil)
	s.expectWorker()
}

// healthy asks the server, which may take seconds to say nothing. A signal does not wait for that.
func (s *Supervisor) healthy() bool {
	answer := make(chan bool, 1)
	go func() { answer <- s.client.Healthy() }()
	select {
	case <-s.stop:
		panic(interrupted{})
	case good := <-answer:
		return good
	}
}

// serverUp starts the model server when we own it. Without --server-cmd the worker just waits for it to come back.
func (s *Supervisor) serverUp(restart bool) error {
	if s.Config.ServerCmd == "" {
		return nil
	}
	if restart && s.server != nil {
		s.server.kill()
		s.server = nil
	}
	if s.server != nil && s.server.running() {
		return nil
	}
	if s.server == nil && !restart && s.healthy() {
		return nil // someone else's server is fine
	}
	words, err := py.ShlexSplit(s.Config.ServerCmd)
	if err == nil && len(words) == 0 {
		err = errors.New("the command is empty")
	}
	if err != nil {
		return fmt.Errorf("--server-cmd: %w", err)
	}
	s.Store.Log("server_start", "again", restart || s.server != nil)
	if s.server, err = s.start("server.log", words); err != nil {
		return err
	}
	pid := s.server.cmd.Process.Pid
	task.WriteJSON(s.serverPath(), [][]any{{pid, proc.Born(pid)}})
	until := task.Now() + s.Config.ServerWait
	for task.Now() < until && s.server.running() && !s.healthy() {
		s.sleep(0.5, s.server)
	}
	return nil
}

func (s *Supervisor) expectWorker() {
	s.due = task.Now() + 60
	task.WriteJSON(s.beatPath(), py.NewObject("due", s.due, "note", "start", "child", nil))
}

func (s *Supervisor) serverPath() string { return filepath.Join(s.Store.Dir, "server.json") }

// clear ends what a killed supervisor left behind: a worker, its command, and a model server that may be stuck and hold the port.
func (s *Supervisor) clear() {
	left, _ := task.ReadObject(s.beatPath()).Get("alive").([]any)
	if s.Config.ServerCmd != "" {
		servers, _ := task.ReadJSON(s.serverPath()).([]any)
		left = append(left, servers...)
	}
	for _, one := range left {
		if row, _ := one.([]any); len(row) == 2 {
			if born, _ := row[1].(string); born != "" && proc.Born(integer(row[0])) == born {
				proc.KillGroup(integer(row[0]))
			}
		}
	}
}

func (s *Supervisor) startWorker() error {
	s.expectWorker()
	if state := task.ReadState(s.Store.Path); state != nil {
		s.Store.State = state
	} else { // deleted or damaged: from the last good one; the checks of finished steps pass at once
		s.Store.Save()
	}
	words := append(slices.Clone(s.Worker), filepath.Dir(s.Store.Dir), strconv.Itoa(os.Getpid()))
	worker, err := s.start("worker.log", words)
	if errors.Is(err, fs.ErrNotExist) && runtime.GOOS == "linux" { // somebody removed our own file while we run
		words[0] = "/proc/self/exe"
		worker, err = s.start("worker.log", words)
	}
	if err == nil {
		s.worker = worker
	}
	return err
}

func (s *Supervisor) stopWorker() {
	s.worker.kill()
	proc.KillGroup(integer(task.ReadObject(s.beatPath()).Get("child"))) // read when nobody writes it any more
}

// Lock makes this process the only one that works on the task, until the file is closed. task.ErrLocked: there is one already.
func Lock(store *task.Store) (*os.File, error) {
	return task.Lock(filepath.Join(store.Dir, "lock"), false)
}

// Run returns the exit code. A signal on stop interrupts it. The caller holds the Lock.
func (s *Supervisor) Run(stop <-chan os.Signal) (code int) {
	s.stop, s.client = stop, llm.New(s.Config.URL, s.Config.Model, s.Config.APIKey, 0)
	proc.StayAwake(runtime.GOOS)
	defer func() {
		problem := recover()
		if _, good := problem.(interrupted); good {
			s.Store.Log("interrupted")
			s.Say("stopped; run the same command again to continue")
			code, problem = Interrupted, nil
		}
		if s.worker != nil && s.worker.running() {
			s.stopWorker()
		}
		if s.server != nil {
			s.server.kill()
		}
		if problem != nil {
			panic(problem)
		}
	}()
	s.clear()
	code, err := s.watch()
	if err != nil { // a program that cannot be started at all
		s.Store.Log("gave_up", "why", proc.Error(err))
		s.Say("giving up: " + proc.Error(err))
		return CannotRun
	}
	return code
}

// progress is a turn, a plan, a step that ended (also one that was left because of the crashes), or more of a reply than there was.
type progress struct{ turns, steps, ended, grown int }

// state is the one in the file, or the last good one.
func (s *Supervisor) state() *task.State {
	if state := task.ReadState(s.Store.Path); state != nil {
		return state
	}
	return s.Store.State
}

func (s *Supervisor) progress() progress {
	state := s.state()
	replies := task.ReadObject(filepath.Join(s.Store.Dir, "replies.json"))
	out := progress{turns: state.Turns, steps: len(state.Steps), grown: integer(replies.Get("grown"))}
	for _, step := range state.Steps {
		if step.Status == "done" || step.Status == "settled" {
			out.ended++
		}
	}
	return out
}

func (s *Supervisor) begin() error {
	if err := s.serverUp(false); err != nil {
		return err
	}
	return s.startWorker()
}

func (s *Supervisor) watch() (int, error) {
	if err := s.begin(); err != nil {
		return 0, err
	}
	crashes, then, sickAt := 0, progress{turns: -1}, 0.0
	for {
		s.sleep(s.Config.Poll, s.worker)
		ended, why := !s.worker.running(), ""
		if ended {
			code := proc.Code(s.worker.cmd.ProcessState)
			switch code {
			case WorkerIncomplete:
				return Incomplete, nil
			case Done, Finished:
				return code, nil
			}
			why = fmt.Sprintf("exit %d", code)
		}
		beat := task.ReadObject(s.beatPath())
		if !ended {
			if s.server != nil && !s.server.running() {
				if err := s.serverUp(false); err != nil {
					return 0, err
				}
			}
			if beat.String("note") == "sick" && task.Now()-sickAt > 60 {
				sickAt = task.Now()
				if err := s.serverUp(true); err != nil {
					return 0, err
				}
			}
			due := s.due
			if integer(beat.Get("pid")) == s.worker.cmd.Process.Pid { // else it is still starting, or the file is an old one: the disk is full
				due = decimal(beat.Get("due"))
			}
			if task.Now() <= due+s.Config.Grace {
				continue
			}
			why = fmt.Sprintf("no sign of life (last: %s)", py.Str(beat.Get("note")))
		}
		s.stopWorker()
		s.restarts++
		now := s.progress()
		if now != then {
			crashes, then = 0, now
		}
		crashes++
		s.Store.Log("worker_restart", "why", why, "n", s.restarts)
		s.Say("worker restarted: " + why)
		alive := now.steps > 0 && integer(beat.Get("pid")) != 0 // it did start, so it is something in the work
		if crashes > s.Config.MaxCrashes && (!alive || crashes > 2*s.Config.MaxCrashes) {
			// it cannot work here (a broken setup, a full disk), which waiting does not repair
			s.Store.Log("gave_up", "why", fmt.Sprintf("%d crashes in a row without one turn", crashes))
			s.Say(fmt.Sprintf("giving up: the worker crashes before it can do anything; see %s/worker.log. The same command continues the work.", s.Store.Dir))
			return CannotRun, nil
		}
		if crashes == s.Config.MaxCrashes && alive { // perhaps it is this step: leave it, go on with the next
			os.WriteFile(filepath.Join(s.Store.Dir, "skip"), nil, 0o666)
		}
		if task.Now() > s.Config.Deadline+60 { // the worker keeps the time, unless it cannot start
			s.Store.State = s.state()
			s.Store.State.Status, s.Store.State.Ended = "incomplete", task.Now()
			s.Store.Save()
			s.Store.Log("end", "status", "incomplete", "why", "out of time while the worker kept crashing")
			return Incomplete, nil
		}
		s.sleep(min(s.Config.MaxWait, 0.5*math.Pow(2, float64(min(crashes, 10)))), nil)
		if err := s.begin(); err != nil {
			return 0, err
		}
	}
}

func integer(value any) int { return int(decimal(value)) }

func decimal(value any) float64 {
	switch n := value.(type) {
	case int64:
		return float64(n)
	case float64:
		return n
	}
	return 0
}
