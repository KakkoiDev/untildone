package cli

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
	"github.com/KakkoiDev/untildone/internal/worker"
	"github.com/KakkoiDev/untildone/internal/workspace"
)

var namedFiles = regexp.MustCompile(`[\pL\pM\pN_./-]+`)

var trust = map[string]string{"model": " (the model wrote this check)", "file": " (checked only that the file or folder is there, or gone)",
	"none": " (no check: only the model's word)"}

// the cases that a model thought up: untildone itself writes them anew and takes them away
var ownCase = regexp.MustCompile(`^rule-\d+\.(sh|out)$`)

// report is what `status` and the end of a run show. active: a run works on it now.
func report(store *task.Store, active bool) string {
	state := store.State
	status := state.Status
	if status == "running" && !active {
		status = "stopped"
	}
	count, cuts, cut, servers, settings, undone, kept := map[string]int{}, []string{}, 0, 0, false, []string{}, map[string]string{}
	ended := map[string]string{} // why the work on a step was given up
	over := false                // the run that the rows are about has ended
	for row := range task.Rows(filepath.Join(store.Dir, "journal.jsonl")) {
		event := row.String("event")
		count[event]++
		if event == "settled" {
			ended[py.Str(row.Get("step"))] = row.String("why")
		}
		switch event {
		case "end", "interrupted":
			over = true
		case "worker_start":
			if over { // what an earlier run put back stood in its own report. Said again it was not true: this run may have seen the change
				over, settings, undone, kept = false, false, nil, map[string]string{}
			}
		}
		if files, _ := row.Get("files").([]any); event == "protected_restored" {
			for _, file := range files {
				if name := py.Str(file); name == workspace.Settings {
					settings = true
				} else if !slices.Contains(undone, name) && !ownCase.MatchString(name) {
					undone = append(undone, name)
				}
			}
			places, _ := row.Get("kept_in").([]any)
			for _, place := range places { // .untildone/set-aside/FOLDER/NAME; the last one of each name counts
				if parts := strings.SplitN(py.Str(place), "/", 4); len(parts) == 4 {
					kept[parts[3]] = py.Str(place)
				}
			}
		}
		if why := row.String("cut"); why != "" {
			cut++
			why = cmp.Or(map[string]string{"turn-time": "took too long", "over": "the time ran out"}[why], why) // names that nobody knows
			if !slices.Contains(cuts, why) {
				cuts = append(cuts, why)
			}
		}
		if event == "server_start" && py.Truthy(row.Get("again")) {
			servers++
		}
	}
	slices.Sort(cuts)
	done, settled, unchecked, empty, unworked, idle := 0, 0, 0, 0, 0, 0
	for _, s := range state.Steps {
		switch {
		case s.Status == "done":
			done++
		case s.Status == "settled" && s.Empty:
			empty++
		case s.Status == "settled" && s.Suspected && s.Turns == 0 && s.Attempts == 0:
			unworked++
		case s.Status == "settled" && s.Check != "" && s.Turns == 0 && s.Attempts == 0: // the worker broke off on it each time: "worked on" was not true
			idle++
		case s.Status == "settled" && s.Check == "":
			unchecked++
		case s.Status == "settled":
			settled++
		}
	}
	turns := "turns"
	if state.Turns == 1 {
		turns = "turn"
	}
	first := fmt.Sprintf("%s: %d/%d steps, %d %s", status, done, len(state.Steps), state.Turns, turns)
	if state.Model != "" {
		first += ", model " + state.Model
	}
	out, weak := []string{first}, 0
	space := workspace.New(filepath.Dir(store.Dir), nil, 120)
	word, why := "", ""
	if !active {
		word, why = verdict(state)
	}
	if word != "" {
		if word == "UNPROVEN" && status == "done" { // "done" alone, below that word, reads as proven
			first = "done, not proven" + strings.TrimPrefix(first, "done")
		}
		out = []string{word + ": " + why + ".", first}
	}
	for _, s := range state.Steps {
		mark := " "
		switch {
		case s.NoWork != "":
			mark = "-"
		case s.Status == "done":
			mark = "x"
		case s.Status == "settled" && s.Empty:
			mark = "!"
		case s.Status == "settled":
			mark = "~"
		}
		known := trust[s.CheckFrom]
		if files, tests := worker.OfPerson(store, space, s); len(files) > 0 { // who wrote what: the answer is the person's
			known = " (this check compares the result with your " + strings.Join(files, " and ") + ")"
		} else if tests {
			known = " (the model chose this check; the tests that it runs are yours)"
		}
		if s.Status == "done" && s.Attempts == 0 && s.Turns == 0 && s.Check != "" {
			known += " (its check passed without any work on this step)"
		}
		if s.NoWork != "" {
			known = " (nothing to do: " + s.NoWork + ")"
		}
		if s.Ticked && s.Check == "" && s.Status == "done" && s.Turns == 0 { // else it was checked or worked on after all
			known = " (ticked by you, not checked)"
		}
		out = append(out, fmt.Sprintf("  [%s] %d. %s  attempts %d, turns %d%s", mark, s.ID, py.Head(titleOf(s), 90), s.Attempts, s.Turns, known))
		if s.Status != "done" && s.LastCheck != "" && word == "" { // else it is told below, whole
			out = append(out, "        last check: "+py.Head(oneLine(briefly(s.LastCheck)), 160))
		}
		// a check that broke a finished step did pass: "it never passed" is not said of it
		if s.Dropped != "" && s.Clashes == 0 && (s.Status == "settled" || s.Status == "done" && s.Check != s.Dropped) {
			out = append(out, "        DROPPED CHECK: it never passed, so perhaps nothing can pass it, or the result is wrong. Look at both: "+py.Head(oneLine(s.Dropped), 300))
		}
		if s.Status == "done" && len(s.Weak) > 0 {
			weak++
			out = append(out, "        WEAK CHECK: "+py.Head(oneLine(strings.Join(s.Weak, "; ")), 300))
		}
	}
	if weak > 0 {
		out = append(out, fmt.Sprintf("  WEAK CHECK = a wrong result could pass it too (%d). Look at each marked step yourself, or make the check stricter: let it try a second input, or look for more than one word", weak))
	}
	if empty > 0 {
		out = append(out, "  [!] = given up: the model produced nothing for it")
	}
	if settled > 0 {
		out = append(out, "  [~] = worked on and finished, but the check does not pass: the model's best version was kept")
	} else if unworked > 0 {
		out = append(out, "  [~] = the check does not pass; the program was not changed for it")
	}
	if idle > 0 {
		out = append(out, "  [~] = the check does not pass; nothing was changed for it, because the work on it never began")
	}
	if unchecked > 0 {
		out = append(out, "  [~] = worked on, but never said to be done, and there is no check to tell: the model's best version was kept")
	}
	if state.Reworks > 0 {
		line := fmt.Sprintf("  It took up again by itself what did not end well, %s (the option --rework says how often it may)", times(state.Reworks))
		if stuck(state) {
			line += ". The last time it got no farther, so more of the same will not help"
		}
		out = append(out, line)
	}
	if state.Why != "" && state.Status != "done" {
		out = append(out, "  WARNING, needs a look: "+state.Why)
	}
	if state.Trouble != "" && active {
		out = append(out, "  WAITING: "+state.Trouble)
	} else if state.Trouble != "" { // nobody waits any more
		out = append(out, "  When it ended, "+state.Trouble)
	}
	if why := state.Config.Unconfined; why != "" {
		out = append(out, "  Commands were NOT kept inside the project folder, so they could write wherever you can: "+why)
	}
	if closed := readOnly(filepath.Dir(store.Dir), state); len(closed) > 0 {
		out = append(out, fmt.Sprintf("  WARNING, read-only, so nothing could be written there: %s. If it has to be changed, give yourself the right (chmod u+w NAME), then: untildone rework%s", some(closed), at(filepath.Dir(store.Dir))))
	}
	changed, lost := space.ChangedSince(filepath.Join(store.Dir, "original"))
	if made := space.NewSince(filepath.Join(store.Dir, "original")); len(made) > 0 {
		out = append(out, "  new files: "+some(made))
	}
	if len(changed) > 0 {
		out = append(out, fmt.Sprintf("  existing files changed: %s (as they were: .untildone/original/files)", some(changed)))
	}
	if slices.Contains(changed, "TASK.md") && slices.Contains(state.Protect, "TASK.md") { // only the person can have changed it
		if text, err := task.ReadText(filepath.Join(filepath.Dir(store.Dir), "TASK.md")); err == nil {
			if goal, steps := task.ParseMarkdown(text); !same(state, goal, steps) {
				out = append(out, "  NOTE: TASK.md was changed, and this is not about the new one: `rework`, and `run` without a task, keep the task as it began. "+
					"To work on the file as it is now: untildone run TASK.md"+at(filepath.Dir(store.Dir))+server(state, filepath.Dir(store.Dir)))
			}
		}
	}
	out = append(out, lossLines(losses(store))...)
	if len(lost) > 0 {
		out = append(out, "  WARNING: changed or gone, and there is NO copy (too large, or not readable): "+some(lost))
	}
	var copies []string
	for _, name := range undone {
		if kept[name] != "" {
			copies = append(copies, kept[name])
		}
	}
	if settings {
		out = append(out, fmt.Sprintf("  %s was changed or made during the run. It is for your settings, so that was undone (kept as %s)", workspace.Settings, cmp.Or(kept[workspace.Settings], ".untildone/set-aside")))
	}
	if len(undone) > 0 { // nobody can tell whether a command of the model or a person did it
		out = append(out, fmt.Sprintf("  changed during the run and put back: %s%s. If that was you, this run did not see it: change it again now, and run it again", some(undone), keptAs(copies)))
	}
	var saves []string
	for _, row := range []struct {
		one, many string
		n         int
	}{
		{"fresh conversation", "fresh conversations", count["attempt_over"]}, {"repeat refused", "repeats refused", count["repeat_refused"]},
		{"reply that was no action", "replies that were no action", count["no_action"]},
		{"reply cut (" + strings.Join(cuts, ", ") + ")", "replies cut (" + strings.Join(cuts, ", ") + ")", cut}, {"compaction", "compactions", count["compact"]},
		{"server error waited out", "server errors waited out", count["server_error"] + count["no_first_token"]},
		{"long wait for a failing server", "long waits for a failing server", count["server_fails"]}, {"restart after a crash or a freeze", "restarts after a crash or a freeze", count["worker_restart"]},
		{"server restart", "server restarts", servers}, {"check file restored", "check files restored", count["protected_restored"]},
		{"finished step reopened", "finished steps reopened", count["regressed"]}, {"time finished work was restored", "times finished work was restored", count["finished_work_restored"]},
		{"other version of a file tried", "other versions of a file tried", count["version"]},
	} {
		if row.n == 1 {
			saves = append(saves, "1 "+row.one)
		} else if row.n > 0 {
			saves = append(saves, fmt.Sprintf("%d %s", row.n, row.many))
		}
	}
	if len(saves) > 0 {
		out = append(out, "  the harness stepped in: "+strings.Join(saves, "; "))
	}
	same := at(filepath.Dir(store.Dir)) + server(state, filepath.Dir(store.Dir))
	if tested := whatWasTested(filepath.Dir(store.Dir), state, same); word != "" && len(tested) > 0 {
		out = append(append(out, "", "WHAT WAS TESTED"), tested...)
	}
	if word == "FAILED" {
		out = append(append(out, "", "WHAT WENT WRONG"), wentWrong(state, ended)...)
	}
	if word == "UNPROVEN" && len(worker.OnlySuspected(state)) > 0 {
		out = append(append(out, "", "THE CASES THAT THE MODEL THOUGHT UP"), wentWrong(state, ended)...)
	}
	if now := whatNow(word, state, same); len(now) > 0 {
		out = append(append(out, "", "WHAT YOU CAN DO"), now...)
	}
	return strings.Join(out, "\n")
}

// readOnly are the files and folders that an unfinished step names and that nobody can write. The report said that the model had made nothing.
func readOnly(root string, state *task.State) (names []string) {
	closed := func(path string) bool { return errors.Is(syscall.Access(path, 2), fs.ErrPermission) } // 2: W_OK
	for _, s := range state.Steps {
		if s.Status == "done" {
			continue
		}
		for _, name := range namedFiles.FindAllString(s.Text+" "+s.Check, -1) {
			name = filepath.Clean(strings.TrimRight(name, "."))
			if !filepath.IsLocal(name) {
				continue
			}
			info, err := os.Stat(filepath.Join(root, name))
			switch {
			case err == nil && info.Mode().IsRegular() && closed(filepath.Join(root, name)):
			case errors.Is(err, fs.ErrNotExist) && filepath.Ext(name) != "" && closed(filepath.Join(root, filepath.Dir(name))):
				if name = filepath.Dir(name) + "/"; name == "./" {
					name = "the project folder"
				}
			default:
				continue
			}
			if !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
	}
	return names
}

// briefly is a check that failed without a word in one line: the command that failed. All that ran before it pushed it past the end of
// the line, which then said "the last command below" with no command in it.
func briefly(last string) string {
	exit, rest, silent := strings.Cut(last, "\nthe check printed nothing; the last command below is the one that failed:\n")
	failed := ""
	for _, line := range strings.Split(rest, "\n") {
		if !strings.HasPrefix(line, "+") {
			break
		}
		failed = strings.TrimLeft(line, "+ ")
	}
	if !silent || failed == "" {
		return last
	}
	return exit + ", nothing printed; the command that failed: " + failed
}

// stuck: the last time it took up a step again, it got no farther.
func stuck(state *task.State) bool {
	return slices.ContainsFunc(state.Steps, func(s *task.Step) bool {
		return s.Status == "settled" && s.Rounds > 0 && slices.Compare(s.Best, s.Reached) <= 0
	})
}

func comparing() string { return "comparing the files with those of before" }

// some names, at most twelve. A name can hold any bytes.
// keptAs says in brackets where the changed versions are, by their whole names: a person has to find what they wrote.
func keptAs(copies []string) string {
	switch len(copies) {
	case 0:
		return ""
	case 1:
		return " (the changed one is kept: " + some(copies) + ")"
	}
	return " (the changed ones are kept: " + some(copies) + ")"
}

func some(names []string) string {
	text := py.Decode([]byte(strings.Join(names[:min(12, len(names))], ", ")))
	if len(names) > 12 {
		text += " ..."
	}
	return lineBreaks.Replace(text)
}

// lineBreaks: a file can have a name of two lines, and the second one looked like a line of the report, "SUCCESS: every check passes." too.
var lineBreaks = strings.NewReplacer("\n", "\uFFFD", "\r", "\uFFFD")

// oneLine is " ".join(text.split()).
func oneLine(text string) string { return strings.Join(py.Split(text), " ") }

func times(n int) string {
	if n == 1 {
		return "once"
	}
	return fmt.Sprintf("%d times", n)
}
