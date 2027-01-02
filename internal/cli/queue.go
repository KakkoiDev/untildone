package cli

import (
	"cmp"
	"errors"
	"fmt"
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
	"github.com/KakkoiDev/untildone/internal/supervisor"
	"github.com/KakkoiDev/untildone/internal/task"
	"github.com/KakkoiDev/untildone/internal/worker"
)

// One small machine, many tasks: they wait in line, and one model works through them.
//
// Every task keeps its state in its own folder, so a task that has no answer yet can step back, let the others go first,
// and continue later exactly where it was. Tasks can be added while the queue runs.

var results = map[int]string{0: "done, every check passed", 4: "finished, some steps were not tested", 5: "finished, some checks do not pass"}

func lineUp(a *Args, options []string) int {
	line, err := task.OpenQueue("")
	if err != nil {
		return problem("%s", proc.Error(err))
	}
	line.Say = tell
	switch a.Action {
	case "add":
		return add(line, a)
	case "remove":
		return remove(line, a)
	case "rework":
		return putBack(line, a)
	case "move":
		return move(line, a)
	case "stop":
		hint("asking the runner to stop ...")
		if !stopRunner(line, time.Minute) {
			tell("the runner has not stopped within a minute: it may be ending a command. Type the same again; the number of its process is in " + task.WithSuffix(line.Path, ".running"))
			return 1
		}
		if id := stopOrphans(line, time.Minute); id != 0 {
			tell(fmt.Sprintf("task %d has not stopped within a minute: it may be ending a command. Type the same again", id))
			return 1
		}
		say("no runner works on the queue now. To start one: untildone queue run")
		return 0
	case "run":
		if wrong := noRun(options); wrong != "" {
			return problem("%s", wrong)
		}
		proc.StayAwake(runtime.GOOS)
		return runQueue(line, options, cmp.Or(a.Hours, a.Slice), a.Watch)
	}
	rows, err := line.Rows()
	if err != nil {
		return problem("%s", proc.Error(err))
	}
	if !running(line) { // in this order, as for a move
		for _, row := range rows {
			if left(row) { // its runner was killed, or the machine went off
				row.Status, row.Result = "waiting", "stopped before its end; `untildone queue run` goes on with it"
			}
		}
	}
	asReported(rows)
	shown := task.InLine(rows) // after that: a task that waits again has the place that it has for the next runner
	if a.JSON {
		sayJSON(shown)
		return 0
	}
	page(a, task.Text(shown))
	if len(rows) == 0 {
		hint("Put a task in line with: untildone queue add TASK.md --dir my-project")
	}
	afterFailure(rows)
	return 0
}

// noRun is what every run of the line would refuse before it began (3): an address that is none, a key file that is not there, a shell prefix
// that is not installed. With it each task was tried three times, and the whole line stood there as `could not run`.
func noRun(options []string) string {
	given, _, err := parse(append([]string{"run"}, options...))
	if err != nil {
		return "" // said already
	}
	if given.KeyFile != "" {
		if _, err := key(given); err != nil {
			return err.Error()
		}
	}
	return cmp.Or(llm.BadAddress(given.URL), noPrefix(given, ""))
}

func afterFailure(rows []*task.Row) {
	for _, row := range rows {
		if row.Status == "finished" && row.Result != results[0] { // the line has no room for why
			hint("Not every finished task is proven. To see what one still needs: untildone status %s", py.Quote(row.Dir))
			break
		}
	}
	for _, row := range rows {
		if row.Status == "failed" {
			hint("A task with [!] is not tried again. When its reason is repaired, put it in line again: untildone queue rework %d", row.ID)
			return
		}
	}
}

// remove takes a task out of the line. Its folder stays as it is.
func remove(line *task.Queue, a *Args) int {
	rows, err := line.Rows()
	if err != nil {
		return problem("%s", proc.Error(err))
	}
	for _, row := range rows {
		if row.ID != a.ID {
			continue
		}
		what := fmt.Sprintf("task %d (%s, in %s)", row.ID, row.Name(), row.Dir)
		if a.DryRun {
			say(what + " would be taken out of the line")
			return 0
		}
		if !a.Force && mayAsk(a) && !confirm(a, "Take %s out of the line?", what) {
			tell("nothing was changed")
			return 1
		}
		worked := row.Status == "running" && running(line)
		orphan := 0 // the run of a runner that was killed: once the row is gone, `queue stop` does not find it
		if row.Status == "running" && !worked && !free(row.Dir) {
			text, _ := os.ReadFile(filepath.Join(row.Dir, ".untildone", "lock"))
			orphan, _ = strconv.Atoi(py.Strip(string(text)))
		}
		if gone, err := line.Remove(a.ID); err != nil {
			return problem("%s", proc.Error(err))
		} else if gone > 0 {
			if orphan > 1 {
				tell(fmt.Sprintf("%s is out of the line, but a run whose queue was killed still works on it and goes on to its end. To end it now: kill -INT %d", what, orphan))
			} else if worked {
				tell(what + " is out of the line, but it is being worked on and that goes on to its end. To end it now: untildone queue stop, and then `untildone queue run` for the others")
			} else if pid := runnerOf(row.Dir); row.Status == "running" && pid > 1 { // its queue was killed, and `queue stop` only knows what is in the line
				tell(fmt.Sprintf("%s is out of the line, but its run goes on although its queue was killed. To end it now: kill -INT %d", what, pid))
			} else {
				tell(what + " is out of the line. Its folder is as it was")
			}
			return 0
		}
	}
	tell(noTask(a.ID))
	return 1
}

func noTask(id int) string {
	return fmt.Sprintf("there is no task %d. The numbers are shown by: untildone queue", id)
}

// move gives a waiting task another place. The runner looks at the line again before each task, so it hears of it by itself.
func move(line *task.Queue, a *Args) int {
	done, err := line.Move(a.ID, a.Place, a.Other, func(row *task.Row) bool { return running(line) || !free(row.Dir) }) // in this order: a look at the folder could be in the way of a run that just starts
	var no *task.Unmoved
	if errors.As(err, &no) {
		tell(whyUnmoved(a, no))
		return 2
	}
	if err != nil {
		return problem("%s", proc.Error(err))
	}
	what := fmt.Sprintf("task %d (%s, in %s)", a.ID, done.Row.Name(), done.Row.Dir)
	where := fmt.Sprintf("number %d of the %d that wait", done.Number, done.Waiting)
	if done.Number == 1 && done.Running {
		where = "after the task that runs now"
	} else if done.Number == 1 {
		where = "the next one"
	}
	if !done.Changed {
		tell(fmt.Sprintf("nothing was changed: %s has this place already; it is %s", what, where))
		return 0
	}
	to := map[string]string{"first": "to the front", "last": "to the end", "up": "up", "down": "down"}[a.Place]
	if to == "" {
		to = fmt.Sprintf("%s task %d", a.Place, a.Other)
	}
	verb := "it is"
	if done.Number == 1 && done.Running {
		verb = "it runs"
	}
	tell(fmt.Sprintf("moved %s %s; %s %s", what, to, verb, where))
	return 0
}

func whyUnmoved(a *Args, no *task.Unmoved) string {
	id := no.Row
	switch no.Why {
	case task.NoSuchTask:
		return noTask(id)
	case task.RunsNow:
		if id == a.ID {
			return fmt.Sprintf("task %d runs now and keeps its place. To make another one the next: untildone queue move ID first", id)
		}
		return fmt.Sprintf("task %d runs now, so nothing goes before it. To be the next: untildone queue move %d first", id, a.ID)
	case task.IsOver:
		if id == a.ID {
			return fmt.Sprintf("task %d is over, so it has no place in the line any more. To do it again or have it repaired: untildone queue rework %d", id, id)
		}
		return fmt.Sprintf("task %d is over, so there is no place before or after it. Name a task that waits; they are shown by: untildone queue", id)
	case task.Itself:
		return fmt.Sprintf("task %d cannot go %s itself. Name another task; they are shown by: untildone queue", id, a.Place)
	}
	return fmt.Sprintf("task %d cannot go before task %d: both work in the same folder, and task %d has begun there. It would have to start again. "+
		"Behind it there is a place: untildone queue move %d after %d", no.Other, id, id, no.Other, id)
}

// running says whether a runner works on this line now.
func running(line *task.Queue) bool {
	return task.IsHeld(task.WithSuffix(line.Path, ".running"))
}

func add(line *task.Queue, a *Args) int {
	isFile, wrong := goalOf(a.Task, a.Folder)
	if a.Task == "-" && !isFile {
		wrong = "the queue takes the name of a file or a goal, not stdin"
	}
	if wrong != "" {
		return problem("%s", wrong)
	}
	source, folder := a.Task, a.Folder
	if isFile {
		source = resolve(source)
		if text, err := task.ReadText(source); err == nil && a.Check == "" {
			if goal, steps := task.ParseMarkdown(text); goal == "" && len(steps) == 0 {
				return problem("%s", emptyFile(a.Task))
			} else if wrong := garbledFile(source, steps); wrong != "" {
				return problem("%s", wrong)
			}
		}
	}
	if folder == "" {
		folder = "."
		if isFile {
			folder = filepath.Dir(source)
		}
	}
	if wrong := garbledOption(a.Check); wrong != "" {
		return problem("%s", wrong)
	}
	if a.Check != "" && isFile {
		again := *a
		again.Task = source
		if _, _, _, wrong := assignment(&again, resolve(folder)); wrong != "" {
			return problem("%s", wrong)
		}
	}
	number, err := putInLine(line, source, resolve(folder), a.Check, a.First)
	if err != nil {
		return problem("%s", proc.Error(err))
	}
	say(fmt.Sprintf("task %d is in line, in %s", number, resolve(folder)))
	hint("Work through the line with: untildone queue run")
	return 0
}

// putInLine adds a task for a folder, and says so when it is in line already.
func putInLine(line *task.Queue, source, folder, check string, first bool) (int, error) {
	if tooMuch(folder) {
		return 0, errors.New("refusing to work in your home folder or /: use --dir with a project folder")
	}
	if wrong := unfit(folder); wrong != "" {
		return 0, errors.New(wrong)
	}
	if !exists(folder) { // from now on a folder that is not there is one that is gone, and no run makes an empty one for it
		if err := os.MkdirAll(folder, 0o777); err != nil {
			return 0, err
		}
		tell("made the folder " + folder)
	}
	rows, _ := line.Rows()
	for _, row := range rows {
		if row.Task == source && row.Dir == folder && row.Check == check && (row.Status == "waiting" || row.Status == "running") {
			tell(fmt.Sprintf("note: this task is in line already, as task %d. To take one out: untildone queue remove %d", row.ID, row.ID))
			break
		}
	}
	return line.Add(source, folder, check, first)
}

// stopRunner ends the runner; its task goes back in line and loses nothing. True when none runs any more.
func stopRunner(line *task.Queue, limit time.Duration) bool {
	told, again := 0, time.Time{}
	for end := time.Now().Add(limit); ; time.Sleep(100 * time.Millisecond) {
		if !running(line) {
			return true
		}
		text, _ := os.ReadFile(task.WithSuffix(line.Path, ".running"))
		if pid, _ := strconv.Atoi(py.Strip(string(text))); pid > 1 && (pid != told || time.Now().After(again)) { // the lock is held, so this process is alive and it is the runner
			told, again = pid, time.Now().Add(500*time.Millisecond) // once may not be enough: see one
			syscall.Kill(pid, syscall.SIGTERM)
		}
		if time.Now().After(end) {
			return false
		}
	}
}

// stopOrphans ends the runs whose queue was killed: they go on by themselves, and nobody could end them from here. It returns the task
// that does not stop, or 0.
func stopOrphans(line *task.Queue, limit time.Duration) int {
	rows, _ := line.Rows()
	for _, row := range rows {
		if row.Status != "running" || free(row.Dir) {
			continue
		}
		for end := time.Now().Add(limit); !free(row.Dir); time.Sleep(200 * time.Millisecond) {
			text, _ := os.ReadFile(filepath.Join(row.Dir, ".untildone", "lock"))
			if pid, _ := strconv.Atoi(py.Strip(string(text))); pid > 1 && !free(row.Dir) { // held, so this process is alive
				syscall.Kill(pid, supervisor.Stop)
			}
			if time.Now().After(end) {
				return row.ID
			}
		}
		line.Update(row, func(row *task.Row) { row.Status, row.Begun = "waiting", true })
		tell(fmt.Sprintf("task %d went on although its queue was killed; it is stopped now and loses nothing", row.ID))
	}
	return 0
}

func runQueue(line *task.Queue, options []string, hours float64, watch bool) int {
	lock, err := task.LockSoon(task.WithSuffix(line.Path, ".running"))
	if errors.Is(err, task.ErrLocked) {
		return problem("this queue is already running. See the line with: untildone queue. Stop it with: untildone queue stop")
	}
	if err != nil {
		return problem("%s", proc.Error(err))
	}
	defer lock.Close()
	lock.Truncate(0) // at once: the number of the runner before is no longer true
	stop := signals()
	lock.WriteString(strconv.Itoa(os.Getpid()))                                  // for `queue stop`
	if rows, err := line.Rows(); err == nil && slices.ContainsFunc(rows, left) { // no other runner is there, so its runner was killed
		line.Change(func(rows *[]*task.Row) {
			for _, row := range *rows {
				if left(row) {
					row.Status, row.Begun = "waiting", true
				}
			}
		})
	}
	// What says now that it runs is the run of a runner that was killed, and it works on.
	type orphan struct {
		id    int
		added float64
	}
	orphans := []orphan{}
	if rows, err := line.Rows(); err == nil {
		for _, row := range rows {
			if row.Status == "running" {
				orphans = append(orphans, orphan{row.ID, row.Added})
			}
		}
	}
	r := &runner{line: line, options: options, hours: hours, watch: watch, stop: stop}
	err = r.work()
	if errors.Is(err, errStopped) {
		line.Change(func(rows *[]*task.Row) {
			for _, row := range *rows {
				// A run that is not ours and still works stays "running": `queue stop` looks for it by that.
				if row.Status == "running" && (free(row.Dir) || !slices.Contains(orphans, orphan{row.ID, row.Added})) {
					row.Status = "waiting"
				}
			}
		})
		tell("stopped; `untildone queue run` continues")
		return 130
	}
	if err != nil {
		return problem("%s", proc.Error(err))
	}
	rows, err := line.Rows()
	if err != nil {
		return problem("%s", proc.Error(err))
	}
	asReported(rows)
	say(task.Text(rows))
	afterFailure(rows)
	for _, row := range rows {
		if row.Status != "finished" || failedWords(row.Result) {
			return 1
		}
	}
	return 0
}

// asReported gives the tasks that are over the result that the report in their folder has now. The file of the line only knows the run that the
// line started: after a `rework` by hand it said "some checks do not pass" of a SUCCESS, and "done, every check passed" of a FAILED.
func asReported(rows []*task.Row) {
	for _, row := range rows {
		if row.Status != "finished" || !free(row.Dir) {
			continue
		}
		state := task.ReadState(filepath.Join(row.Dir, ".untildone", "state.json"))
		if state == nil || row.Record != state.Created && (!recordOf(row, state) ||
			slices.ContainsFunc(rows, func(other *task.Row) bool { return other != row && other.Record == state.Created })) { // of another task
			continue
		}
		switch word, _ := verdict(state); word {
		case "SUCCESS":
			row.Result = results[0]
		case "UNPROVEN":
			row.Result = resultOf(row.Dir, 4)
		case "FAILED":
			row.Result = resultOf(row.Dir, 5)
		}
	}
}

// recordOf says whether this record is the one of the task. Tasks may share a folder, and it holds the record of one of them. That of a task
// whose steps the person changed and ran by hand began later than the line knows.
func recordOf(row *task.Row, state *task.State) bool {
	if row.Record != 0 && row.Record == state.Created {
		return true
	}
	goal, steps, _, wrong := assignment(ofRow(row), row.Dir)
	return wrong == "" && same(state, goal, steps)
}

// isGoal: in the line a file has its full path, so anything else is a goal. `queue add snake --dir snake` made the folder, and when its turn came
// "snake" was taken for the name of that folder, or of whatever is called so where the runner was started.
func isGoal(words string) bool { return words != "" && !filepath.IsAbs(words) && !taskName(words) }

func ofRow(row *task.Row) *Args {
	return &Args{Task: row.Task, Check: row.Check, Dir: row.Dir, AGoal: isGoal(row.Task)}
}

// left is a task that says it runs, but nobody works in its folder. Only the runner may ask that, before its first task.
func left(row *task.Row) bool { return row.Status == "running" && free(row.Dir) }

// inLine tells a run that the queue started it: what a person can do next is said by the queue.
const inLine = "UNTILDONE_IN_LINE"

type runner struct {
	line    *task.Queue
	options []string
	hours   float64
	watch   bool
	stop    <-chan os.Signal
}

var errStopped = errors.New("stopped")

func (r *runner) sleep(d time.Duration) error {
	select {
	case <-r.stop:
		return errStopped
	case <-time.After(d):
		return nil
	}
}

// kept does what writes the file of the line, again and again while the disk has no room: the line ended there, and the tasks behind waited
// until somebody looked in the morning.
func (r *runner) kept(do func() error) error {
	for wait, told := time.Second, false; ; wait = min(2*wait, 30*time.Second) {
		err := do()
		if !proc.Full(err) {
			return err
		}
		if !told {
			told = true
			tell(fmt.Sprintf("the line cannot be saved: %s. Make some room, and the work goes on by itself; stop with Ctrl-C.", proc.Error(err)))
		}
		if err := r.sleep(wait); err != nil {
			return err
		}
	}
}

func (r *runner) work() error {
	waiting := false
	for {
		var row *task.Row
		if err := r.kept(func() (err error) {
			row, err = r.line.Take()
			return err
		}); err != nil {
			return err
		}
		if row == nil {
			if !r.watch {
				return nil
			}
			if !waiting {
				hint("The line is empty. Waiting for new tasks; Ctrl-C stops it.")
				waiting = true
			}
			if err := r.sleep(2 * time.Second); err != nil {
				return err
			}
			continue
		}
		waiting = false
		tell(fmt.Sprintf("[%d] %s  in %s", row.ID, row.Name(), row.Dir))
		limit := time.Duration(min(r.hours, 1e6) * float64(time.Hour)) // a duration holds no more than 2.5 million hours
		wait := limit
		if wait <= 0 {
			wait = time.Hour
		}
		alone, err := r.alone(row.Dir, wait)
		if err != nil {
			return err
		}
		if !alone {
			if err := r.kept(func() error { return r.line.Update(row, (*task.Row).Back) }); err != nil {
				return err
			}
			continue
		}
		look, record := cutInLook(row.Dir)
		before := gotTo(row.Dir)
		watch, code := task.Since(), 3 // its folder is gone: a run would do the work in a new, empty one, and say done
		if isDir(row.Dir) {
			if code, err = r.one(row); err != nil {
				return err
			}
		}
		took, pause := watch(), time.Duration(0)
		if code == 3 && !free(row.Dir) { // somebody was faster
			continue
		}
		wrote := float64(0)
		if state := task.ReadState(filepath.Join(row.Dir, ".untildone", "state.json")); state != nil {
			wrote = state.Created
		}
		edit := func(row *task.Row) {
			if code != 3 && wrote != 0 { // 3: it did not run, so the record may be the one of another task
				row.Record = wrote
			}
			_, good := results[code]
			switch {
			case code == 4 && limit > 0 && looksOn(row.Dir, look, record): // only its share was over: it goes on with the look
				row.Back()
				return
			case good:
				row.Status, row.Result = "finished", resultOf(row.Dir, code)
				return
			case code == 2 && limit > 0 && took > limit/10*9: // its time is up without an answer: the others first
				row.Back()
				return
			}
			row.Back()
			row.Errors, row.Result = row.Errors+1, ""
			// It ran, and something killed it, as the system does when the memory is full, or the server was gone later: what comes after work does not
			// count. --attempts (2) ends each run after some work: it would go round for ever.
			if code != 2 && gotTo(row.Dir) != before {
				row.Errors = 0
			}
			if row.Errors >= 3 {
				row.Status, row.Result = "failed", fmt.Sprintf("could not run (exit %d)", code)
				if code == 2 { // --attempts, for example: it would go round for ever
					row.Result = "not finished: it stopped before its time (exit 2)"
				}
				if why := whyNot(row, code); why != "" {
					row.Result = fmt.Sprintf("could not run (exit %d): %s", code, why)
				}
			}
			if pause = 3 * time.Second; took > 30*time.Second {
				pause = time.Second
			}
		}
		if err := r.kept(func() error { return r.line.Update(row, edit) }); err != nil {
			return err
		}
		if pause > 0 {
			if err := r.sleep(pause); err != nil {
				return err
			}
		}
	}
}

// cutInLook: everything passes, and the time was too short to try the finished program, or all rules of the task (that look ends 120 s before the
// limit). It is how much of that look is left, and of which record; 0: nothing that more time would do.
func cutInLook(folder string) (left int, record float64) {
	state := task.ReadState(filepath.Join(folder, ".untildone", "state.json"))
	if state == nil || !state.LookSkipped && state.Config.Deadline-state.Ended >= 125 {
		return 0, 0
	}
	return worker.LookLeft(state), state.Created
}

// looksOn: each share of the time has to get on with that look. One that is always too short does not go round for ever.
func looksOn(folder string, before int, record float64) bool {
	left, now := cutInLook(folder)
	return left > 0 && (before == 0 || now != record || left < before)
}

// gotTo is how far the work in a folder is. Each of these has an end, so a task that gets farther before each kill does not go round for ever.
func gotTo(folder string) (at struct{ turns, plans, over, looks, looked, rounds int }) {
	state := task.ReadState(filepath.Join(folder, ".untildone", "state.json"))
	if state == nil {
		return at
	}
	at.turns, at.plans, at.looks, at.rounds = state.Turns, state.Plans, state.RulesBegan, state.Reworks
	for _, step := range state.Steps {
		if step.Status == "done" || step.Status == "settled" {
			at.over++
		}
	}
	at.looked = worker.RoundSoFar(filepath.Join(folder, ".untildone"))
	return at
}

// resultOf is what the line says of a task that is over. "Not proven" (4) has more reasons than a step without a check: then it is the one
// that stands in the report.
func resultOf(folder string, code int) string {
	state := task.ReadState(filepath.Join(folder, ".untildone", "state.json"))
	if code == 4 && state != nil {
		untested, _ := worker.Untested(state)
		if word, why := verdict(state); word == "UNPROVEN" && (len(untested) == 0 || state.Status == "finished") {
			return py.Head("finished, not proven: "+why, 300)
		}
	}
	// "Some checks do not pass" was said of a task whose only step had no check at all: then the line says what the report says.
	if code == 5 && state != nil && !slices.ContainsFunc(state.Steps, func(s *task.Step) bool { return s.Status != "done" && s.Check != "" }) {
		if word, why := verdict(state); word == "FAILED" {
			return py.Head(task.NotDone+why, 300)
		}
	}
	return results[code]
}

// failedWords: what the line says of this task is that it ended FAILED.
func failedWords(result string) bool {
	return result == results[5] || strings.HasPrefix(result, task.NotDone)
}

// whyNot is what kept a task from running, as far as its folder tells: a mistake in its settings, a task file that cannot be read, or what the run found out at the server.
func whyNot(row *task.Row, code int) string {
	folder := row.Dir
	if code < 0 {
		return fmt.Sprintf("its run was killed (signal %d) three times at the same place; perhaps the memory of the machine was full", -code)
	}
	if code == 2 {
		known := runOptions()
		_, err := settings(filepath.Join(folder, projectFile), knownSettings(commands(&Args{})), known)
		var wrong *usageError
		if errors.As(err, &wrong) {
			return wrong.text
		}
	} else if code == 3 && !isDir(row.Dir) {
		return "its folder is not there any more"
	} else if _, _, _, wrong := assignment(ofRow(row), row.Dir); code == 3 && wrong != "" { // the task file itself, before what a run of before found
		return wrong
	} else if state := task.ReadState(filepath.Join(folder, ".untildone", "state.json")); code == 3 && state != nil && state.Status == "not started" {
		return py.Head(state.Why, 300)
	} else if code == 3 && state != nil {
		return py.Head(strings.TrimPrefix(state.Trouble, "it could not run: "), 300)
	}
	return ""
}

// free says whether no `untildone run` works in this folder.
func free(folder string) bool {
	return !task.IsHeld(filepath.Join(folder, ".untildone", "lock"))
}

// runnerOf is the process that works in this folder now, or 0.
func runnerOf(folder string) int {
	if free(folder) {
		return 0
	}
	text, _ := os.ReadFile(filepath.Join(folder, ".untildone", "lock")) // held, so this process is alive
	pid, _ := strconv.Atoi(py.Strip(string(text)))
	return pid
}

// alone waits for that. The run of a runner that was killed goes on by itself.
func (r *runner) alone(folder string, limit time.Duration) (bool, error) {
	for end, told := time.Now().Add(limit), false; !free(folder); {
		if time.Now().After(end) {
			return false, nil
		}
		if !told {
			told = true
			tell(fmt.Sprintf("another run still works in %s: waiting for it", folder))
		}
		if err := r.sleep(500 * time.Millisecond); err != nil {
			return false, err
		}
	}
	return true, nil
}

// one runs `untildone run` on a task, for its share of the time.
func (r *runner) one(row *task.Row) (int, error) {
	program, err := os.Executable()
	if err != nil {
		return 0, err
	}
	words := append(append([]string{"run"}, r.options...), "--dir="+row.Dir, "--hours="+strconv.FormatFloat(r.hours, 'g', -1, 64))
	if row.Check != "" {
		words = append(words, "--check="+row.Check)
	}
	heartbeat := filepath.Join(row.Dir, ".untildone/heartbeat.json")
	blame := supervisor.NewBlame(task.ReadObject(heartbeat))
	cmd, err := proc.Start(func() *exec.Cmd {
		cmd := exec.Command(program, append(words, "--", row.Task)...)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		cmd.Env = append(os.Environ(), inLine+"=yes")
		return cmd
	}, 0, nil)
	if err != nil {
		return 0, err
	}
	done := make(chan struct{})
	go func() {
		cmd.Wait()
		close(done)
	}()
	for running := true; running; {
		select {
		case <-done:
			running = false
		case sign := <-r.stop:
			// `pkill untildone` as a command of the model reaches us, too. Its run ends that command.
			if sign == syscall.SIGTERM && blame.On(row.Dir, task.ReadObject(heartbeat)) {
				cmd.Process.Signal(supervisor.Doubt)
				tell(blame.Words())
				continue
			}
			for { // it saves its state and stops the worker. A run that has just been started does not hear it yet
				cmd.Process.Signal(supervisor.Stop)
				select {
				case <-done:
					return 0, errStopped
				case <-time.After(200 * time.Millisecond):
				}
			}
		}
	}
	code := proc.Code(cmd.ProcessState)
	if code == 130 {
		return code, errStopped
	}
	return code, nil
}
