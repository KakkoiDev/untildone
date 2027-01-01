package bench

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/KakkoiDev/untildone/internal/workspace"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// sitting is what the bench knows about a run that is not finished yet. It lies beside the folder of the run.
type sitting struct {
	Pid      int     `json:"pid"` // of `untildone run`
	Started  int64   `json:"started"`
	Seconds  float64 `json:"seconds"` // worked on it so far
	Tick     float64 `json:"tick"`    // when Seconds was right
	Restarts int     `json:"restarts"`
	Exit     *int    `json:"exit"` // not null: it is finished, only the hidden check and the row are missing
}

// cannotRun: this says nothing about the model, so it is no result.
type cannotRun struct {
	why   string
	model bool // the server does not have it
}

func (e *cannotRun) Error() string { return e.why }

func now() float64 { return float64(time.Now().UnixMicro()) / 1e6 }

// one does a run, or goes on with it. Whatever happens, calling it again is right.
func (b *bench) one(j job) (row Row, err error) {
	model := b.private.model(j.model)
	place := filepath.Join(b.work, b.id(j.c.Name, j.c.Hash, model, j.try))
	project, note := filepath.Join(place, "project"), place+".json"
	var s sitting
	if isDir(place) {
		if data, err := os.ReadFile(note); err == nil {
			json.Unmarshal(data, &s)
		}
		if info, err := os.Stat(place); s.Started == 0 && err == nil {
			// The bench was killed between the start of the run and its first note, and the run may have gone on alone, to its
			// end. What it did since the folder was made is in its records.
			s.Started, s.Tick = info.ModTime().Unix(), float64(info.ModTime().UnixMicro())/1e6
		}
	} else {
		workspace.RemoveAll(place + ".new")
		os.Remove(note)
		if err := j.c.lay(filepath.Join(place+".new", "project")); err != nil {
			return row, err
		}
		if err := os.Rename(place+".new", place); err != nil {
			return row, err
		}
		s.Tick = now() // records that a case brings with it are not work
	}
	keep := func() error {
		s.Tick = now()
		data, _ := json.Marshal(s)
		return replace(note, data)
	}
	if s.Started == 0 {
		s.Started = time.Now().Unix()
	}
	for idle := 0; s.Exit == nil; {
		s.Seconds += worked(project, s.Tick) // without the bench, after a kill
		before := readRecords(project).Turns
		code, said, err := b.sit(j, project, &s, keep)
		if err != nil {
			return row, err
		}
		r := readRecords(project)
		switch {
		case r.present && (code == 0 || code == 4 || code == 5 || code == 2 && r.Status == "incomplete"):
			s.Exit = &code
		case code == 3 && r.Status == "not started":
			if r.Why != "" { // the reason first; the last line of the output is only the advice
				said = strings.Join(strings.Fields(r.Why), " ")
			}
			return row, &cannotRun{said, true}
		case code == 3 && r.Turns > 0: // it gave up: that is a result, too
			s.Exit = &code
		case code == 0 || code == 4 || code == 5:
			return row, &cannotRun{fmt.Sprintf("untildone ended with %d but left no %s/state.json", code, recordsDir), false}
		case code == 3:
			return row, &cannotRun{said, false}
		default: // killed, or broken (a Go program that breaks also ends with 2): the same command goes on
			if idle++; r.Turns > before {
				idle = 0
			}
			if idle == 5 && r.Turns == 0 {
				return row, &cannotRun{fmt.Sprintf("untildone ended %d times with %d before the first turn: %s", idle, code, said), false}
			}
			if idle == 5 { // leaving this out would flatter untildone
				s.Exit = &code
				break
			}
			s.Restarts++
			// Its worker may live a little longer and hold the folder; the next one would only say that somebody is at work here.
			for pause, begin := time.Duration(1<<idle)*250*time.Millisecond, time.Now(); !b.stopped() && (time.Since(begin) < pause || locked(project) && time.Since(begin) < 2*time.Minute); {
				time.Sleep(50 * time.Millisecond)
			}
		}
		if err := keep(); err != nil {
			return row, err
		}
	}

	r := readRecords(project)
	row = Row{Case: j.c.Name, Hash: j.c.Hash, Model: model, Try: j.try, Exit: *s.Exit, Status: r.Status, Steps: len(r.Steps), Hidden: len(j.c.Lines), HiddenFailed: []int{}, Turns: r.Turns,
		Seconds: float64(int(s.Seconds*10+0.5)) / 10, SteppedIn: r.steppedIn(), Restarts: s.Restarts, Started: s.Started, SawCheck: j.c.sawCheck(project)}
	open := 0
	for _, step := range r.Steps {
		switch {
		case step.Status == "done":
			row.StepsDone++
		case step.Status == "settled" && step.Empty:
			row.StepsEmpty++
		case step.Status == "settled":
			row.StepsGivenUp++
		default:
			open++
		}
	}
	row.SaidDone = row.Exit == 0 || row.Exit == 4
	row.Finished = row.SaidDone || row.Exit == 5
	row.Answered = row.Finished && row.Steps > 0 && open+row.StepsEmpty == 0
	row.Folder = b.folderFor(row)

	b.progress(fmt.Sprintf("[%d/%d] %s, %s, try %d: hidden check", b.number(), b.planned, j.model, j.c.Name, j.try))
	copied := place + ".check"
	defer workspace.RemoveAll(copied)
	workspace.RemoveAll(copied)
	if err := copyTree(project, copied, recordsDir); err != nil {
		return row, err
	}
	v := j.c.check(copied, b.checkSeconds, b.stop)
	if v.stopped {
		return row, errStopped
	}
	if v.log != "" { // for people. The run is over, so no model sees it
		if err := os.WriteFile(filepath.Join(project, recordsDir, checkLog), []byte(v.log), 0o666); err != nil {
			return row, err
		}
	}
	if v.problem != "" && isDir(filepath.Join(j.c.Dir, solution)) { // does the solution pass? Then it is this run that failed, not the case
		problem, err := j.c.tryOut(place+".solution", b.checkSeconds, b.stop)
		if err != nil {
			return row, err
		}
		if problem == "" {
			v.problem = ""
		}
	}
	row.Broken = v.problem
	row.Passed = len(v.failed) == 0
	row.HiddenFailed = append(row.HiddenFailed, v.failed...)
	return row, nil
}

// worked is how long a run was at work after the bench last looked at it (since), as far as its records show: until it last
// wrote one of them. A reply that came and was kept counts although no line of the journal says so yet, since the next
// start takes the reply from there and does not ask again. The time of the files is the time of this machine, whatever a
// run believes the time to be.
func worked(project string, since float64) float64 {
	last := 0.0
	entries, _ := os.ReadDir(filepath.Join(project, recordsDir))
	for _, entry := range entries {
		if info, err := entry.Info(); err == nil && !info.IsDir() {
			last = max(last, float64(info.ModTime().UnixMicro())/1e6)
		}
	}
	return max(0, min(last, now())-since)
}

// sit starts untildone and stays with it until it ends.
func (b *bench) sit(j job, project string, s *sitting, keep func() error) (code int, said string, err error) {
	left := 0.0
	if b.hours > 0 {
		left = max(b.hours-s.Seconds/3600, 1.0/3600) // 0 would be no limit
	}
	logName := filepath.Dir(project) + ".log"
	out, err := os.OpenFile(logName, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o666)
	if err != nil {
		return 0, "", err
	}
	defer out.Close()
	cmd := exec.Command(b.bin, b.command(j.model, left)...)
	cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = project, b.runEnv(), out, out
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} // Ctrl-C is for the bench, which passes it on
	if b.stopped() {
		return 0, "", errStopped
	}
	if err := cmd.Start(); err != nil { // no room on the machine: like a run that broke down at once
		return -1, err.Error(), nil
	}
	b.works(project, true)
	defer b.works(project, false)
	begin, before := time.Now(), s.Seconds
	s.Pid = cmd.Process.Pid
	if err := keep(); err != nil {
		cmd.Process.Signal(syscall.SIGTERM)
		cmd.Wait()
		return 0, "", err
	}
	ended := make(chan struct{})
	go func() { cmd.Wait(); close(ended) }()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	stop, late := b.stop, (<-chan time.Time)(nil)
	for n := 1; ; n++ {
		select {
		case <-ended:
			s.Seconds, s.Pid = before+time.Since(begin).Seconds(), 0
			if stop == nil {
				keep()
				return 0, "", errStopped
			}
			data, _ := os.ReadFile(logName)
			return cmd.ProcessState.ExitCode(), tail(string(data)), nil
		case <-stop:
			cmd.Process.Signal(syscall.SIGTERM)
			stop, late = nil, time.After(time.Minute)
		case <-late:
			return 0, "", errStopped // it is found again the next time
		case <-tick.C:
			if stop == nil { // the first signal only ends the command of the model, if one runs: it may have sent it (SPEC.md)
				cmd.Process.Signal(syscall.SIGTERM)
			}
			s.Seconds = before + time.Since(begin).Seconds()
			if n%5 == 0 {
				keep() // when the disk is full, the time is wrong and nothing else
			}
			if b.terminal {
				r := readRecords(project)
				done := 0
				for _, step := range r.Steps {
					if step.Status == "done" {
						done++
					}
				}
				b.progress(fmt.Sprintf("[%d/%d] %s, %s, try %d: %d/%d steps, %d turns, %s", b.number(), b.planned, j.model, j.c.Name, j.try, done, len(r.Steps), r.Turns, duration(s.Seconds)))
			}
		}
	}
}

func (b *bench) works(project string, yes bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.atWork == nil {
		b.atWork = map[string]bool{}
	}
	b.atWork[project] = yes
}

func (b *bench) number() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.ended + 1
}

// interrupt ends a run that goes on although its bench was killed.
func (b *bench) interrupt(place string) error {
	project := filepath.Join(place, "project")
	if !locked(project) {
		return nil
	}
	var s sitting
	if data, err := os.ReadFile(place + ".json"); err == nil {
		json.Unmarshal(data, &s)
	}
	b.say("A run of the last time is still at work. Interrupting it; it goes on when it is its turn.")
	ask := func() {
		if s.Pid > 0 { // the number may belong to another program by now
			if args, err := exec.Command("ps", "-o", "args=", "-p", strconv.Itoa(s.Pid)).Output(); err == nil && strings.Contains(string(args), "run "+taskFile) {
				syscall.Kill(s.Pid, syscall.SIGTERM)
			}
		}
	}
	for begin, n := time.Now(), 0; locked(project); n++ {
		if n%10 == 0 { // once may only end a command of the model
			ask()
		}
		if time.Since(begin) > time.Minute {
			return fmt.Errorf("a run of an earlier bench does not end (process %d)", s.Pid)
		}
		select {
		case <-b.stop:
			return errStopped
		case <-time.After(100 * time.Millisecond):
		}
	}
	return nil
}

// folderFor is where the finished run will be kept, beside the results file. The same place always for the same run, but never one that is taken.
func (b *bench) folderFor(row Row) string {
	safe := func(name string) string {
		out := regexp.MustCompile(`[^A-Za-z0-9._-]+`).ReplaceAllString(name, "_")
		if out != name {
			out += "-" + id(name)[:4]
		}
		return out
	}
	runs := strings.TrimSuffix(filepath.Base(b.out), ".jsonl") + ".runs"
	name := filepath.Join(runs, fmt.Sprintf("%s--%s--%d", safe(row.Model), safe(row.Case), row.Try))
	for n, first := 2, name; exists(filepath.Join(filepath.Dir(b.out), name)); n++ {
		name = fmt.Sprintf("%s.%d", first, n)
	}
	return name
}

// putAway moves a finished run to its place, where no later run comes across it. The key of the server does not go with it.
func (b *bench) putAway(place, folder string) error {
	project, target := filepath.Join(place, "project"), filepath.Join(filepath.Dir(b.out), folder)
	if b.private.key != "" {
		name := filepath.Join(project, recordsDir, "state.json")
		if data, err := os.ReadFile(name); err == nil {
			quoted, _ := json.Marshal(b.private.key)
			replace(name, []byte(strings.ReplaceAll(string(data), string(quoted), `""`)))
		}
	}
	if !exists(target) {
		if err := move(project, target); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("the run is counted, but its folder cannot be kept: %w", err)
		}
	}
	os.Remove(place + ".json")
	os.Remove(place + ".log")
	return workspace.RemoveAll(place)
}
