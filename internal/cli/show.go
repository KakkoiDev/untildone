package cli

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/KakkoiDev/untildone/internal/llm"
	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
	"github.com/KakkoiDev/untildone/internal/worker"
	"github.com/KakkoiDev/untildone/internal/workspace"
)

// The same facts as the report and the queue, for other programs; what to do next; and what a run would do.

type statusJSON struct {
	Status  string           `json:"status"`
	Active  bool             `json:"active"` // a run works here now
	Folder  string           `json:"folder"`
	Goal    string           `json:"goal"`
	Model   string           `json:"model"`
	Turns   int              `json:"turns"`
	Created float64          `json:"created"`
	Ended   float64          `json:"ended"`
	Why     string           `json:"why"`
	Trouble string           `json:"trouble"`
	Steps   []stepJSON       `json:"steps"`
	Changed []string         `json:"changed"`
	NoCopy  []string         `json:"no_copy"` // changed, and too large to have been copied
	Lost    []workspace.Loss `json:"lost"`
	Verdict string           `json:"verdict"` // SUCCESS, UNPROVEN, FAILED; "" while there is none
	Read    []string         `json:"read"`    // documents that nothing tested: a person has to read them
	// why the commands of the last run were not kept from writing outside of the project folder; not there when they were
	Unconfined string `json:"unconfined,omitempty"`
}

type stepJSON struct {
	ID        int      `json:"id"`
	Text      string   `json:"text"`
	Check     string   `json:"check"`
	CheckFrom string   `json:"check_from"`
	Status    string   `json:"status"`
	Empty     bool     `json:"empty"`
	Ticked    bool     `json:"ticked"`
	Attempts  int      `json:"attempts"`
	Turns     int      `json:"turns"`
	LastCheck string   `json:"last_check"`
	Weak      []string `json:"weak"`
	NoWork    string   `json:"no_work"`
}

func statusOf(store *task.Store) statusJSON {
	s, root := store.State, filepath.Dir(store.Dir)
	out := statusJSON{s.Status, !free(root), root, s.Goal, s.Model, s.Turns, s.Created, s.Ended, s.Why, s.Trouble, []stepJSON{}, nil, nil, []workspace.Loss{}, "", []string{}, s.Config.Unconfined}
	if !out.Active {
		out.Verdict, _ = verdict(s)
		_, read := worker.Untested(s)
		out.Read = append(out.Read, read...)
	}
	for _, step := range s.Steps {
		out.Steps = append(out.Steps, stepJSON{step.ID, step.Text, step.Check, step.CheckFrom, step.Status, step.Empty, step.Ticked, step.Attempts, step.Turns, step.LastCheck, append([]string{}, step.Weak...), step.NoWork})
	}
	out.Lost = append(out.Lost, losses(store)...)
	out.Changed, out.NoCopy = workspace.New(root, nil, 120).ChangedSince(filepath.Join(store.Dir, "original"))
	return out
}

func sayJSON(value any) {
	var out strings.Builder
	to := json.NewEncoder(&out)
	to.SetEscapeHTML(false)
	to.SetIndent("", "  ")
	to.Encode(value)
	say(strings.TrimSuffix(out.String(), "\n"))
}

func nothingHere(root string) int {
	tell("nothing has run here")
	switch {
	case damaged(root) != "":
		tell(damaged(root))
	case !isDir(root):
		hint("%s is no folder", root)
	case isFile(filepath.Join(root, "TASK.md")):
		hint("%s has no records of a run. Start with: untildone run TASK.md", root)
	default:
		hint("%s has no records of a run. Start with: untildone draft", root)
	}
	return 1
}

// at is the option that a command needs when it is not given in the project folder.
func at(root string) string {
	if root == resolve(".") {
		return ""
	}
	return " --dir " + py.Quote(root)
}

// server are the options about the model of the last run that would not be the same again if nobody gave them, because the environment or a
// settings file says something else.
func server(state *task.State, root string) (options string) {
	now := &Args{Cmd: "rework", Dir: root}
	if a, err := withFiles([]string{"rework"}, now, settingsFiles(root)); err == nil {
		now = a
	}
	recall(now, state) // what is not given is as in the last run: only what the environment or a file would change has to be named
	for _, o := range []struct{ name, then, now string }{{"--model", state.Config.Model, now.Model}, {"--url", state.Config.URL, now.URL},
		{"--server-cmd", state.Config.ServerCmd, now.ServerCmd}, {"--shell-prefix", state.Config.ShellPrefix, now.ShellPrefix}} {
		if o.then != "" && o.then != o.now {
			options += " " + o.name + " " + py.Quote(o.then)
		}
	}
	return options
}

// next is what a person can do after the report.
func next(state *task.State, root string, active bool) {
	at := at(root)
	same := at + server(state, root)
	switch {
	case active:
		hint("It is working now. What it does: untildone log%s", at)
	case state.Status == "running" || state.Status == "incomplete":
		hint("Not finished. Go on with: untildone run%s%s", same, noLimit(state, root))
	case state.Status == "not started":
		hint("It could not start. When that is repaired: untildone run%s", at)
	case state.Status == "finished":
		hint("What was tried: untildone log --full%s", at)
		hint("To have it repaired: untildone rework \"what should be different\"%s", same)
		hint("To begin anew, perhaps with another --model: give the same command as before, and add --fresh")
	}
}

// noLimit is said with a command to go on that would have no time limit although the run before it had one.
func noLimit(state *task.State, root string) string {
	now := &Args{Cmd: "rework", Dir: root}
	if a, err := withFiles([]string{"rework"}, now, settingsFiles(root)); err == nil {
		now = a
	}
	if state.Config.Deadline <= 0 || state.Config.Deadline >= 1e12 || now.Hours != 0 {
		return ""
	}
	return "\n(That has no time limit, although the run before had one. Add --hours N for one.)"
}

var doing = map[string]string{"wait": "waiting for the model server", "model": "waiting for the model's answer", "tool": "a command runs", "sick": "the model server keeps failing", "failing": "the model server keeps failing"}

// now is what goes on, in one line, in a run that began at since.
func now(folder string, since time.Time) string {
	state, beat, what := task.ReadState(filepath.Join(folder, "state.json")), filepath.Join(folder, "heartbeat.json"), "starting"
	if info, err := os.Stat(beat); err == nil && info.ModTime().After(since) { // else it is from an earlier run
		what = cmp.Or(doing[task.ReadObject(beat).String("note")], what)
	}
	if strings.Contains(what, "model server") {
		if why := lastError(filepath.Join(folder, "journal.jsonl")); why != "" {
			return what + ", it says: " + why
		}
		return what
	}
	if what == "starting" {
		return what
	}
	if state == nil || len(state.Steps) == 0 {
		return "planning: " + what
	}
	for _, step := range state.Steps {
		if step.Status == "active" {
			return fmt.Sprintf("step %d of %d, turn %d: %s | %s", step.ID, len(state.Steps), step.Turns+1, what, firstLine(step.Text))
		}
	}
	for _, step := range state.Steps {
		if step.Status != "done" && step.Status != "settled" { // its check is run before any work, or first thought up
			return fmt.Sprintf("step %d of %d: %s | %s", step.ID, len(state.Steps), what, firstLine(step.Text))
		}
	}
	return "last checks: " + what // every step has ended; this can take minutes
}

// lastError is what the model server said, when that is the last thing that happened.
func lastError(journal string) string {
	file, err := os.Open(journal)
	if err != nil {
		return ""
	}
	defer file.Close()
	file.Seek(-4096, io.SeekEnd) // a shorter file is read from its beginning
	text, _ := io.ReadAll(file)
	lines := strings.Split(strings.TrimSpace(string(text)), "\n")
	last, _ := py.Loads(lines[len(lines)-1])
	row, _ := last.(*py.Object)
	return oneLine(row.String("error"))
}

// rehearse is `run --dry-run`: it reads and writes nothing but the answer.
func rehearse(a *Args, root string) int {
	if wrong := cmp.Or(unfit(root), llm.BadAddress(a.URL), noPrefix(a, root)); wrong != "" {
		return problem("%s", wrong)
	}
	if !free(root) {
		return problem("already running in this folder. See how far it is: untildone status %s", py.Quote(root))
	}
	state := task.ReadState(filepath.Join(root, ".untildone", "state.json"))
	_, left := recall(a, state)
	if note, _ := notTaken(left); note != "" {
		problem("%s", note)
	}
	how, goal, steps := "", "", []task.Item(nil)
	if a.Task != "" {
		var wrong string
		if goal, steps, _, wrong = assignment(a, root); wrong != "" {
			return problem("%s", wrong)
		}
	}
	switch {
	case a.Task == "" && state == nil:
		return problem("%s", cmp.Or(damaged(root), nothingToGoOn))
	case a.Task == "" || !a.Fresh && same(state, goal, steps):
		how, goal, steps = "goes on with the task of this folder", state.Goal, nil
		for _, s := range state.Steps {
			steps = append(steps, task.Item{Text: map[string]string{"done": "(done) ", "settled": "(given up) "}[s.Status] + s.Text, Check: s.Check, Ticked: s.Ticked})
		}
	case state != nil && !a.Fresh && len(finished(state, goal, steps))+len(askedFor(state, goal, steps)) > 0:
		asked := askedFor(state, goal, steps)
		how = "goes on with the changed steps; the records of the other ones here move to .untildone/previous-*"
		for n, s := range finished(state, goal, steps) {
			if s != nil {
				steps[n].Text = "(done) " + s.Text
				if s.OwnCheck {
					steps[n].Check = s.Check
				}
			}
		}
		for _, s := range asked {
			steps = append(steps, task.Item{Text: map[bool]string{true: "(done) "}[s.Status == "done"] + s.Text, Check: s.Check})
		}
	case state != nil:
		how = "begins a new task; the records of the other one here move to .untildone/previous-*"
	default:
		how = "begins a new task"
	}
	limit := "none"
	if a.Hours != 0 {
		limit = fmt.Sprintf("%v hours", a.Hours)
	}
	folder := root
	if !exists(root) {
		folder += " (not there yet; the run makes it)"
	}
	out := []string{"Nothing was done. Without --dry-run it " + how + ".", "", "folder  " + folder, "server  " + a.URL,
		"model   " + cmp.Or(a.Model, "the first one of the server"), "time    " + limit, "goal    " + py.Head(oneLine(goal), 160)}
	if a.Effort != 30 && !a.Strict {
		out = append(out, fmt.Sprintf("tries   %d for one step", a.Effort))
	}
	if a.Strict {
		out = append(out, "tries   until the check passes (--strict)")
	}
	if a.Attempts > 0 {
		out = append(out, fmt.Sprintf("        at most %d attempts for each open step", a.Attempts))
	}
	if note := emptyChecks(steps); note != "" {
		out = append(out, note)
	}
	if len(steps) == 0 {
		out = append(out, "steps   the model plans them, with their checks")
	}
	for n, step := range steps {
		check := cmp.Or(step.Check, "the model proposes one")
		if step.Check == "" && step.Ticked {
			check = "none; ticked by you, it counts as done"
		}
		out = append(out, fmt.Sprintf("%5d.  %s", n+1, py.Head(firstLine(step.Text), 160)), "        check: "+check)
	}
	say(strings.Join(out, "\n"))
	return 0
}
