// Package supervisor keeps a worker (and optionally the model server) alive. It contains no agent logic, so there is little in it to fail.
//
// The worker promises when it will next give a sign of life. If it breaks the promise it is killed with everything it started,
// and a new one continues from the state file. Killing the supervisor is safe too: run the same command again.
package supervisor

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/KakkoiDev/untildone/internal/llm"
	"github.com/KakkoiDev/untildone/internal/proc"
	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
	"github.com/KakkoiDev/untildone/internal/workspace"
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

// Stopped is said after Ctrl-C.
const Stopped = "stopped; run the same command again to continue"

// GivingUp begins what is said when no work can be done here at all.
const GivingUp = "giving up: "

// Supervisor runs one task to its end.
type Supervisor struct {
	Store  *task.Store
	Config task.Config
	Say    func(string)
	Worker []string // the command of the worker, without the folder
	// Patient, the rule server-loads: a server that has not answered yet gets its time, twice as much after each start that got none.
	Patient bool
	Ordered func(rel string) bool // the task orders this test to be changed: it is not protected
	Folder  *proc.Folder          // the project folder as it was; nil: nobody looks whether it is still there
	Aside   bool                  // what is in set-aside goes into the second copy too
	// KeepGiven, the rule checks-stay: what the person said of the task is held here, out of reach of the commands.
	KeepGiven bool

	client         *llm.Client
	server, worker *process
	launched       bool        // the command of the server ended, but the server answers: it works on its own (docker run -d)
	served         bool        // the server answered once in this run
	misses         int         // so many times in a row the command of the server ended without an answer
	nextStart      time.Time   // not before
	started        time.Time   // when the command of the server was started
	answered       bool        // the server of that start has answered
	counted        bool        // that start is known to have failed
	hangs          int         // so many starts in a row stayed without an answer for all their time
	sickAt         time.Time   // when it was last started again because it fails
	promise        time.Time   // until when the worker is waited for. Measured here: the clock on the wall can jump, and while the machine sleeps nobody is late
	lock           os.FileInfo // the file that is locked for us
	locked         []*os.File  // those we locked again
	atWork         bool        // from the start of a worker until everything it started was ended
	blamed         bool        // its command may have sent us a signal
	blame          Blame
	cut            time.Time // when we last ended a worker with a command that can send signals
	restarts       int
	beat           *py.Object      // the last good heartbeat.json: a command can delete the file; the last promise still counts
	notPutBack     time.Time       // when its copies could not be put back
	safe           *workspace.Safe // a second copy of what the commands could change in .untildone
	given          *given
	skip           bool         // we told the next worker to leave a step, and it has not done that yet
	own            *proc.Marked // what the commands started since we run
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
	if !p.running() && proc.Born(p.cmd.Process.Pid) != "" { // it ended long ago, and somebody else has its number now
		return
	}
	proc.KillGroup(p.cmd.Process.Pid)
	<-p.done
}

// interrupted goes up as a panic, from wherever it waits, to Run. So does timeUp: the time is up, and there was no room to start a program.
type (
	interrupted struct{}
	timeUp      struct{}
)

// stopped is told of a signal.
func (s *Supervisor) stopped(sign os.Signal) {
	if sign == syscall.SIGTERM || sign == Doubt {
		folder := filepath.Dir(s.Store.Dir)
		if s.atWork {
			s.look()
			if s.blame.On(folder, s.beat) {
				s.blamed = true
				return
			}
		} else if time.Since(s.cut) < late { // it was on its way when we ended the command
			return
		}
	}
	if sign != Doubt {
		panic(interrupted{})
	}
}

// sleep ends early when the given process does.
func (s *Supervisor) sleep(wait float64, until *process) {
	var ended chan struct{}
	if until != nil {
		ended = until.done
	}
	timer := time.NewTimer(seconds(wait))
	defer timer.Stop()
	select {
	case sign := <-s.stop:
		s.stopped(sign)
	case <-ended:
	case <-timer.C:
	}
}

func (s *Supervisor) beatPath() string { return filepath.Join(s.Store.Dir, "heartbeat.json") }

// start runs words in a session of its own, with its output added to a log file. It begins when known has written its number down.
func (s *Supervisor) start(log string, words, env []string, known func(pid int) error) (*process, error) {
	var out *os.File
	err := proc.WithRoom(0, s.noRoom, func() (err error) {
		if out, err = task.OpenLog(filepath.Join(s.Store.Dir, log)); err != nil { // a full disk ends no run; the worker says when it cannot work
			out, err = os.OpenFile(os.DevNull, os.O_WRONLY, 0)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	defer out.Close()
	cmd, err := proc.StartHeld(func() *exec.Cmd {
		cmd := proc.Command("", words...)
		cmd.Env, cmd.Stdout, cmd.Stderr = env, out, out
		return cmd
	}, 0, s.noRoom, known)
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

func (s *Supervisor) noRoom(wait int, err error) {
	s.Store.Log("no_room", "error", proc.Error(err), "wait_s", wait)
	s.Say(fmt.Sprintf("the machine cannot start another program now (%s); trying again in %ds", proc.Error(err), wait))
	s.sleep(min(float64(wait), max(0.5, s.Config.Left())), nil)
	if s.Config.Over(10) { // no worker is there to keep the time
		panic(timeUp{})
	}
	s.expectWorker()
}

// healthy asks the server, which may take seconds to say nothing. A signal does not wait for that.
func (s *Supervisor) healthy() bool {
	answer := make(chan bool, 1)
	go func() { answer <- s.client.Healthy() }()
	for !s.blamed {
		select {
		case sign := <-s.stop:
			s.stopped(sign)
		case good := <-answer:
			return good
		}
	}
	return false
}

// serverUp starts the model server when we own it. Without --server-cmd the worker just waits for it to come back.
func (s *Supervisor) serverUp(restart bool) error {
	if s.Config.ServerCmd == "" {
		return nil
	}
	if restart && s.server != nil {
		s.server.kill()
		s.server, s.launched = nil, false
	}
	if s.server != nil && (s.server.running() || s.launched) {
		return nil
	}
	if !restart && s.healthy() {
		s.launched = s.server != nil
		if s.server != nil {
			s.isUp()
		}
		return nil // someone else's server is fine
	}
	if s.blamed || !restart && s.loading() {
		return nil // `docker run -d`: the command has ended, and the server it started may still be loading
	}
	if !restart && s.server != nil && !s.answered && !s.counted { // it ended, and nothing came of it in all its time: else this went on for ever
		s.counted = true
		if !s.server.cmd.ProcessState.Success() {
			return s.missed()
		}
		if err := s.hung(); err != nil {
			return err
		}
	}
	if time.Now().Before(s.nextStart) {
		return nil
	}
	words, err := py.ShlexSplit(s.Config.ServerCmd)
	if err == nil && len(words) == 0 {
		err = errors.New("the command is empty")
	}
	if err != nil {
		return fmt.Errorf("--server-cmd: %w", err)
	}
	s.Store.Log("server_start", "again", restart || s.server != nil)
	if s.server != nil { // a command that ended can have left the model server it started, with the model in memory
		s.server.kill()
	}
	server, err := s.start("server.log", words, nil, func(pid int) error { return task.WriteJSON(s.serverPath(), [][]any{{pid, proc.Born(pid)}}) })
	if err != nil {
		return err
	}
	s.server, s.started, s.answered, s.counted = server, time.Now(), false, false
	if s.atWork { // what the worker says of the server until it is there again is about the one before
		defer func() { s.sickAt = time.Now() }()
	}
	began, wait, said := time.Now(), min(s.Config.ServerWait, max(1, s.Config.Left())), false
	for time.Since(began) < seconds(wait) && !s.blamed {
		if s.atWork { // nobody else hears its signs of life meanwhile, and it can come to its end
			if s.look(); !s.worker.running() {
				return nil
			}
		}
		if s.healthy() {
			s.isUp()
			s.launched = !s.server.running()
			return nil
		}
		if s.server.running() {
			s.sleep(0.5, s.server)
		} else if s.server.cmd.ProcessState.Success() { // a program that starts a server and ends: it may still be loading
			s.sleep(0.5, nil)
		} else {
			break
		}
		if !said && time.Since(began) > 15*time.Second {
			said = true
			s.Say(fmt.Sprintf("--server-cmd was started, and does not answer yet at %s. Waiting for it, up to %.0f s", s.Config.URL, wait))
		}
	}
	if s.blamed || s.server.running() || s.loading() {
		return nil
	}
	s.counted = true
	return s.missed()
}

func (s *Supervisor) isUp() { s.served, s.answered, s.misses, s.hangs = true, true, 0, 0 }

// allowance is how long the server of this start has for its first answer. A large model from a slow disk can take more than any
// fixed time, and one that is started again before it is there never gets there.
func (s *Supervisor) allowance() time.Duration {
	return seconds(s.Config.ServerWait) << min(s.hangs+1, 5)
}

// loading: what we started has not answered, and still has time for it.
func (s *Supervisor) loading() bool {
	return s.Patient && s.server != nil && !s.answered && time.Since(s.started) < s.allowance() && (s.server.running() || s.server.cmd.ProcessState.Success())
}

const mostHangs = 4 // 150 minutes without one answer

// listen sees whether the server has answered by now. One that runs and has not for all its time hangs: it is started again, and
// one that never worked is given up.
func (s *Supervisor) listen() error {
	if !s.Patient || s.server == nil || s.answered {
		return nil
	}
	if s.healthy() {
		s.isUp()
		return nil
	}
	if !s.server.running() || s.loading() || s.blamed {
		return nil
	}
	if err := s.hung(); err != nil {
		return err
	}
	return s.serverUp(true)
}

// hung counts a start that had all its time and brought no answer.
func (s *Supervisor) hung() error {
	s.hangs++
	why := fmt.Sprintf("--server-cmd was started %s ago and has not answered at %s", time.Since(s.started).Round(time.Second), s.Config.URL)
	if s.hangs >= mostHangs && !s.served {
		return fmt.Errorf("%s, the %dth start in a row that did not. The end of it is in %s/server.log", why, s.hangs, s.Store.Dir)
	}
	s.Say(why + ". Starting it again, and waiting twice as long")
	return nil
}

const mostMisses = 8 // about two minutes

// lastLook is the longest promise that counts after the time limit, in seconds: a worker only looks at the checks once more then, and
// says every 15 that it does.
var lastLook = 20.0

var oneStart = time.Minute // not more often is a server started again that fails

var missPause = time.Second

// missed: the command of the server ended without an answer. Again, later each time; but one that never worked (a wrong name of the
// model) does not get better in a night.
func (s *Supervisor) missed() error {
	s.misses++
	s.nextStart = time.Now().Add(missPause << min(s.misses, 5))
	said := end(filepath.Join(s.Store.Dir, "server.log"), 2000)
	why := fmt.Sprintf("--server-cmd ended %d times in a row before the server answered at %s. The end of %s/server.log: %s", s.misses, s.Config.URL, s.Store.Dir,
		py.Tail(strings.Join(strings.Fields(py.Decode(said)), " "), 300))
	if s.misses >= mostMisses && !s.served {
		return errors.New(why)
	}
	if s.misses == 2 {
		s.Say(why + "\nTrying again, at most 32 s from one time to the next; stop with Ctrl-C.")
	}
	return nil
}

// mostLog is where the log of the server starts again: it can write a line for every word, for days.
var mostLog int64 = 50_000_000

// trimLog keeps the end of a long server.log in server.old.log. The server goes on writing: its file is open for adding.
func (s *Supervisor) trimLog() {
	path := filepath.Join(s.Store.Dir, "server.log")
	if info, err := os.Stat(path); err == nil && info.Size() > mostLog {
		os.WriteFile(filepath.Join(s.Store.Dir, "server.old.log"), end(path, 1_000_000), 0o666)
		os.Truncate(path, 0)
	}
}

// end is the last part of a file.
func end(path string, most int64) []byte {
	file, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer file.Close()
	if info, err := file.Stat(); err == nil && info.Size() > most {
		file.Seek(-most, io.SeekEnd)
	}
	text, _ := io.ReadAll(io.LimitReader(file, most))
	return text
}

// within is how long a promise of that many seconds counts. Not beyond the time limit: there a worker ends what it does and says so. And after
// the limit not longer than the last look needs. A worker that froze before a wait for the server held the run for four minutes and a half.
func (s *Supervisor) within(promised float64) time.Duration {
	if left := s.Config.Left(); left > 0 {
		return seconds(min(promised, left))
	}
	return seconds(min(promised, lastLook))
}

func (s *Supervisor) expectWorker() {
	s.promise, s.beat = time.Now().Add(s.within(60)), py.NewObject()
	task.WriteJSON(s.beatPath(), py.NewObject("due", task.Now()+60, "in", 60, "note", "start", "child", nil))
}

func (s *Supervisor) serverPath() string { return filepath.Join(s.Store.Dir, "server.json") }

// Clear ends what a killed supervisor left behind: a worker, its command, and a model server that may be stuck and hold the port.
// It says whether a worker or a command was still there.
func (s *Supervisor) Clear() (found bool) {
	defer proc.InFolder(filepath.Dir(s.Store.Dir)).End()
	left, _ := task.ReadObject(s.beatPath()).Get("alive").([]any)
	found = endAll(left)
	if s.Config.ServerCmd != "" {
		s.endServer()
	}
	return found
}

// endServer ends the model server that a run in this folder started and could not stop, because it was killed. It says whether one was there.
func (s *Supervisor) endServer() bool {
	servers, _ := task.ReadJSON(s.serverPath()).([]any)
	return endAll(servers)
}

// endAll ends the process groups [number, when it started] that are still there, and says whether one was.
func endAll(left []any) (found bool) {
	for _, one := range left {
		if row, _ := one.([]any); len(row) == 2 {
			if born, _ := row[1].(string); born != "" && proc.Born(integer(row[0])) == born {
				proc.KillGroup(integer(row[0]))
				found = true
			}
		}
	}
	return found
}

// putBack repairs what a command did to the copies in .untildone.
func (s *Supervisor) putBack() bool {
	task.OpenAll(s.Store.Dir)
	names, err := s.safe.PutBack()
	if len(names) > 0 {
		s.Store.Log("copies_restored", "files", len(names))
	}
	if err != nil {
		s.Store.Log("copies_not_restored", "error", proc.Error(err))
	}
	return err == nil
}

// putBackSoon does it while the worker lives, when no command is running. Everything can be killed before the next worker starts, and then
// this copy is gone and the next run takes a changed test for the one of the person. What failed is tried again after a minute.
func (s *Supervisor) putBackSoon() {
	if s.beat.Get("child") == nil && time.Since(s.notPutBack) > time.Minute && s.safe.Touched() && !s.putBack() {
		s.notPutBack = time.Now()
	}
}

// full says whether the disk takes nothing more. A few bytes can still find a place, so it tries with more than a state needs.
var full = func(folder string) bool {
	path := filepath.Join(folder, "room.tmp")
	defer os.Remove(path)
	return proc.Full(os.WriteFile(path, make([]byte, 256<<10), 0o666))
}

func (s *Supervisor) noDisk() string {
	return "the disk is full, so nothing can be saved in " + s.Store.Dir
}

// errGone: the project folder is not there any more. Nothing is written after that: it would be made again.
var errGone = errors.New("the project folder is not there any more")

func (s *Supervisor) keep() {
	if s.Aside {
		if err := s.safe.Keep(); err != nil {
			s.Store.Log("copies_not_kept", "error", proc.Error(err))
		}
	}
}

// gone: the project folder is not there any more, and the worker did not make it again after its own command had taken it away (proc.Heart).
func (s *Supervisor) gone() bool {
	for until := time.Now().Add(2 * time.Second); s.Folder.Gone(); time.Sleep(50 * time.Millisecond) {
		if s.worker != nil && integer(task.ReadObject(s.beatPath()).Get("pid")) == s.worker.cmd.Process.Pid {
			s.Folder = proc.HoldFolder(filepath.Dir(s.Store.Dir))
			return false
		}
		if time.Now().After(until) {
			return true
		}
	}
	return false
}

func (s *Supervisor) startWorker() error {
	if s.gone() {
		return errGone
	}
	s.putBack()
	s.keepGiven()
	s.onlyOurSkip()
	s.expectWorker()
	if state := task.ReadState(s.Store.Path); state != nil {
		s.Store.State = state
	} else { // deleted or damaged: from the last good one; the checks of finished steps pass at once
		s.Store.Save()
	}
	words := append(slices.Clone(s.Worker), filepath.Dir(s.Store.Dir), strconv.Itoa(os.Getpid()))
	known := func(int) error { return nil }                            // it knows us, and ends itself when we are gone
	env := append(os.Environ(), workspace.KeyName+"="+s.Config.APIKey) // not in its arguments or the state, which others can read
	worker, err := s.start("worker.log", words, env, known)
	if errors.Is(err, fs.ErrNotExist) && runtime.GOOS == "linux" { // somebody removed our own file while we run
		words[0] = "/proc/self/exe"
		worker, err = s.start("worker.log", words, env, known)
	}
	if err == nil {
		s.worker, s.atWork, s.blamed = worker, true, false
	}
	return err
}

// onlyOurSkip takes away a `skip` that a command wrote: the worker left out a step, or the last look at the checks, and the report said
// that it had crashed there again and again.
func (s *Supervisor) onlyOurSkip() {
	path := filepath.Join(s.Store.Dir, "skip")
	if _, err := os.Lstat(path); err != nil {
		s.skip = false // the worker has done it
	} else if !s.skip {
		os.RemoveAll(path) // also a folder: no worker could take that away, and each one ended there
	}
}

func (s *Supervisor) stopWorker() {
	s.worker.kill()
	s.look()
	end := proc.EndGroup
	if s.blamed { // at once: forgive drops the signals that come until then, and the second one of a person was among them
		end = proc.KillGroup
	}
	end(integer(s.beat.Get("child"))) // read when nobody writes it any more
	s.own.End()
	if !s.Folder.Gone() {
		workspace.UndoTrial(filepath.Dir(s.Store.Dir), false)
		workspace.Sweep(filepath.Dir(s.Store.Dir))
	}
	s.atWork = false
	if s.blamed || new(Blame).On(filepath.Dir(s.Store.Dir), s.beat) {
		s.cut = time.Now()
	}
}

// forgive forgets the other signals of the command that sent one, and its reply: the next worker would do the same without asking the model.
func (s *Supervisor) forgive() {
	s.blamed = false
	os.Remove(filepath.Join(s.Store.Dir, "replies.json"))
	for {
		select {
		case sign := <-s.stop:
			if sign != syscall.SIGTERM && sign != Doubt {
				panic(interrupted{})
			}
		default:
			// The queue reads there that no command runs any more, only a moment later: its signal may still be on its way.
			s.beat = py.NewObject()
			task.WriteJSON(s.beatPath(), py.NewObject("due", task.Now()+60, "in", 60, "note", "start", "child", nil,
				"commands", [][]any{{s.blame.command, task.Now() - proc.JustNow + late.Seconds()}}))
			return
		}
	}
}

// look reads heartbeat.json. A new sign of life with a new promise counts from now on, if it is from the worker that runs: another one is
// still starting, or the disk is full and the file is an old one.
func (s *Supervisor) look() {
	beat := task.ReadObject(s.beatPath())
	if beat.Len() == 0 {
		return
	}
	if news := beat.Get("due") != s.beat.Get("due"); news && s.worker != nil && integer(beat.Get("pid")) == s.worker.cmd.Process.Pid {
		s.promise = time.Now().Add(s.within(Float(beat.Get("in"))))
	}
	s.beat = beat
}

func seconds(n float64) time.Duration { return time.Duration(n * float64(time.Second)) }

// Lock makes this process the only one that works on the task, until the file is closed. task.ErrLocked: there is one already.
func Lock(store *task.Store) (file *os.File, err error) {
	path := filepath.Join(store.Dir, "lock")
	task.NoLink(path) // the number of this process would be written over what it leads to
	err = task.Insist(path, func() error {
		file, err = task.LockSoon(path)
		return err
	})
	if err == nil { // for `queue stop`, when the queue that started it was killed
		file.Truncate(0)
		file.WriteString(strconv.Itoa(os.Getpid()))
	}
	return file, err
}

// lockAgain: a command can delete .untildone with the lock in it, and a second run would begin beside us.
func (s *Supervisor) lockAgain() {
	path := filepath.Join(s.Store.Dir, "lock")
	info, err := os.Stat(path)
	if err == nil && (s.lock == nil || os.SameFile(info, s.lock)) {
		s.lock = info
		return
	}
	if s.lock == nil { // nobody locked it before
		return
	}
	if file, err := Lock(s.Store); err == nil {
		s.locked = append(s.locked, file)
		s.lock, _ = file.Stat()
	}
}

// Run returns the exit code. A signal on stop interrupts it. The caller holds the Lock.
func (s *Supervisor) Run(stop <-chan os.Signal) (code int) {
	s.stop, s.client, s.beat = stop, llm.New(s.Config.URL, s.Config.Model, s.Config.APIKey, 0), py.NewObject()
	proc.StayAwake(runtime.GOOS)
	defer func() {
		problem := recover()
		if _, good := problem.(interrupted); good {
			s.Store.Log("interrupted")
			s.Say(Stopped)
			code, problem = Interrupted, nil
		} else if _, over := problem.(timeUp); over {
			s.outOfTime("while the machine had no room to start a program")
			code, problem = Incomplete, nil
		}
		if s.worker != nil {
			s.stopWorker()
		}
		if !s.Folder.Gone() {
			s.keep()
			s.putBack()
			s.keepGiven()
			if undone, _, kept := workspace.GiveBack(filepath.Dir(s.Store.Dir), false); len(undone) > 0 {
				s.Store.Log("protected_restored", "files", undone, "kept_in", kept)
			}
		}
		s.safe.Close()
		if s.server != nil {
			s.server.kill()
		} else if s.endServer() { // of a run that was killed. A run without --server-cmd works with it, and no later one would know of it
			s.Say("the model server that an earlier run here had started (--server-cmd) and could not stop is stopped now")
		}
		if problem != nil {
			panic(problem)
		}
	}()
	s.lockAgain()
	s.Clear()
	os.RemoveAll(filepath.Join(s.Store.Dir, "skip")) // of a run that was given up: perhaps the reason for its crashes is gone, and no step is to blame
	s.own = proc.FromNow(filepath.Dir(s.Store.Dir))
	safe, err := workspace.NewSafeBut(filepath.Dir(s.Store.Dir), s.Store.State, s.Ordered)
	if err != nil { // then there is less to put back
		s.Store.Log("no_second_copy", "error", proc.Error(err))
	}
	s.safe = safe
	if s.KeepGiven && s.Store.State != nil {
		s.given = givenBy(s.state())
	}
	code, err = s.watch()
	if errors.Is(err, errGone) || s.Folder.Gone() {
		s.Say(GivingUp + "its folder is not there any more: " + filepath.Dir(s.Store.Dir) + " was moved or deleted while the run worked. Nothing is done there.")
		return CannotRun
	}
	if err != nil { // a program that cannot be started at all
		s.noWork("it could not run: " + proc.Error(err))
		s.Store.Log("gave_up", "why", proc.Error(err))
		s.Say(GivingUp + proc.Error(err))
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
	crashes, then := 0, progress{turns: -1}
	told := 0 // what the user knows of the server. 1: it does not answer; 2: it fails every request
	toldDisk := false
	for {
		began := time.Now()
		s.sleep(s.Config.Poll, s.worker)
		stood := time.Since(began) - seconds(s.Config.Poll)
		if s.gone() {
			return 0, errGone
		}
		s.keep()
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
			s.sleep(0.05, nil) // a command that ended the worker may have meant us, too; soon nobody can tell that any more
		}
		s.look()
		s.lockAgain()
		s.trimLog()
		beat := s.beat
		s.putBackSoon()
		if s.blamed {
			why = "a command that was running may have sent the signal to stop"
			s.Say(s.blame.Words())
		} else if !ended {
			if s.server != nil && !s.server.running() && !s.launched {
				if err := s.serverUp(false); err != nil {
					return 0, err
				}
			}
			if err := s.listen(); err != nil {
				return 0, err
			}
			failing := beat.String("note") == "failing"
			if (failing || beat.String("note") == "sick") && !s.loading() && time.Since(s.sickAt) > oneStart {
				s.sickAt = time.Now()
				if err := s.serverUp(true); err != nil {
					return 0, err
				}
			}
			if trouble := s.state().Trouble; failing && told < 2 {
				told = 2
				s.Say(trouble + "\nWaiting for it, at most 5 minutes from one request to the next. This uses up no tries; stop with Ctrl-C.")
			} else if trouble != "" && told == 0 {
				told = 1
				s.Say(trouble + "\nWaiting until it works; stop with Ctrl-C.")
			} else if trouble == "" && told > 0 && !failing {
				told = 0
				s.Say("the model server works again")
			}
			if stood > 5*time.Second { // we were stopped ourselves (a virtual machine, a container that was paused), and the worker with us
				s.promise = later(s.promise, time.Now().Add(seconds(s.Config.Grace)))
			}
			if time.Since(s.promise) <= seconds(s.Config.Grace) {
				continue
			}
			why = fmt.Sprintf("no sign of life (last: %s)", py.Str(beat.Get("note")))
		}
		other := s.blamed && !s.blame.again // no crash, and not a command that does it each time
		s.stopWorker()
		if s.blamed {
			s.forgive()
		}
		s.restarts++
		now := s.progress()
		if now != then || other {
			crashes, then = 0, now
		}
		crashes++
		s.Store.Log("worker_restart", "why", why, "n", s.restarts)
		noDisk := full(s.Store.Dir)
		alive := now.steps > 0 && integer(beat.Get("pid")) != 0 // it did start, so it is something in the work
		givenUp, over := crashes > s.Config.MaxCrashes && (!alive || crashes > 2*s.Config.MaxCrashes), s.Config.Over(10)
		if givenUp || over { // the run ends here: it said "started again" of a worker that was the last one
			s.Say("not started again after a problem: " + why)
		} else {
			s.Say("started again after a problem: " + why)
		}
		if noDisk && !toldDisk {
			s.Say(s.noDisk() + ". Make some room, and the work goes on by itself; stop with Ctrl-C.")
		}
		toldDisk = noDisk
		if givenUp {
			// it cannot work here (a broken setup, a full disk), which waiting does not repair
			s.Store.Log("gave_up", "why", fmt.Sprintf("%d crashes in a row without one turn", crashes))
			if noDisk {
				s.noWork(s.noDisk())
				s.Say(GivingUp + s.noDisk() + ". Make some room; the same command then continues the work.")
				return CannotRun, nil
			}
			s.noWork(fmt.Sprintf("it crashes at once, before it can do anything; see %s/worker.log", s.Store.Dir))
			s.Say(fmt.Sprintf(GivingUp+"it crashes at once, before it can do anything; see %s/worker.log. The same command continues the work.", s.Store.Dir))
			return CannotRun, nil
		}
		if crashes == s.Config.MaxCrashes && alive && !noDisk { // perhaps it is this step: leave it, go on with the next
			s.skip = os.WriteFile(filepath.Join(s.Store.Dir, "skip"), nil, 0o666) == nil
		}
		if over { // the worker keeps the time, unless it cannot start
			s.outOfTime("while the worker kept crashing")
			return Incomplete, nil
		}
		wait := min(s.Config.MaxWait, 0.5*math.Pow(2, float64(min(crashes, 10))))
		s.sleep(min(wait, max(0.5, s.Config.Left())), nil) // at the time limit the next worker ends the run in the usual way
		if err := s.begin(); err != nil {
			return 0, err
		}
	}
}

// noWork leaves the reason in the state, for who looks at it in the morning, and for the line.
func (s *Supervisor) noWork(why string) {
	s.Store.State = s.state()
	s.Store.State.Trouble = why
	s.Store.Save()
}

func (s *Supervisor) outOfTime(how string) {
	s.Store.State = s.state()
	s.Store.State.Status = "incomplete"
	s.Store.State.End(true)
	if full(s.Store.Dir) {
		s.Store.State.Trouble = s.noDisk()
	}
	s.Store.Save()
	s.Store.Log("end", "status", "incomplete", "why", "out of time "+how)
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func integer(value any) int { return int(Float(value)) }

// Float is the number in a value read from JSON, 0 when there is none.
func Float(value any) float64 {
	switch n := value.(type) {
	case int64:
		return float64(n)
	case float64:
		return n
	}
	return 0
}
