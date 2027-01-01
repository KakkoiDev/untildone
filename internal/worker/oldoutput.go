package worker

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
	"github.com/KakkoiDev/untildone/internal/workspace"
)

// The rule old-output. `python3 site.py one out; cat out/page.html` looks at a page that the program has just written, or at the one that an
// earlier version of it wrote. Once it had been right, the check passed for every later version, also for an empty file: a later step broke the
// page, and the run said that every check passes.
//
// So what the checks write is noted. When one passes, it is run once more in a copy without all that. It is wrong only when such a file does not
// come back, and when nothing else explains that: the checks of the other steps do not make it either, the copy with the files passes, and the
// data of the beginning does not.

// stamps is when each file of the project was last changed.
func (w *Worker) stamps() map[string]int64 {
	out := map[string]int64{}
	for _, path := range w.space.Files() {
		out[w.space.Rel(path)] = workspace.Changed(path)
	}
	return out
}

// noteWrote notes which files the check of a step has just written, also when it failed: the first version may have made what a later one leaves out. What was there when the task began is the person's.
func (w *Worker) noteWrote(step *task.Step, before map[string]int64) {
	if ruleOff("old-output") || w.store == nil {
		return
	}
	began := w.space.Began(filepath.Join(w.store.Dir, "original"))
	if began == nil {
		return
	}
	names := step.Wrote[step.Check]
	for name, now := range w.stamps() {
		if was, there := before[name]; there && was == now || began.File(name) || w.space.IsProtected(name) || slices.Contains(names, name) {
			continue
		}
		names = append(names, name)
	}
	if slices.Sort(names); len(names) > 0 && len(names) <= 200 {
		step.Wrote = map[string][]string{step.Check: names} // of another check nothing is known
	}
}

// wrote are the files that the checks of all steps have written, as far as they are still the checks of these steps.
func (w *Worker) wrote() (names []string) {
	for _, step := range w.state.Steps {
		names = append(names, step.Wrote[step.Check]...)
	}
	return unique(names)
}

// clearWrote takes them out of a copy, and the folders that are empty then.
func (w *Worker) clearWrote(twin *workspace.Space, but ...string) (gone []string) {
	began := w.space.Began(filepath.Join(w.store.Dir, "original"))
	if ruleOff("old-output") || began == nil {
		return nil
	}
	for _, name := range w.wrote() {
		if path := under(twin.Root, name); slices.Contains(but, name) || !twin.Holds(path) || os.Remove(path) != nil {
			continue
		}
		gone = append(gone, name)
		for folder := filepath.Dir(name); folder != "." && !began.Folder(folder) && os.Remove(under(twin.Root, folder)) == nil; folder = filepath.Dir(folder) {
		}
	}
	return gone
}

// oldOutput is what to tell the model when the check of a step passes only because of files that an earlier version of the program wrote, else "".
func (w *Worker) oldOutput(step *task.Step, limit float64) string {
	if w.store == nil || ruleOff("old-output") || len(w.wrote()) == 0 || w.onTheReal(step) {
		return ""
	}
	now := w.space.Fingerprint()
	if w.oldAt != now {
		w.oldAt, w.old = now, map[string]string{}
	}
	said, known := w.old[step.Check]
	if !known {
		said = w.findOld(step, limit)
		w.old[step.Check] = said
	}
	return said
}

// onTheReal: this check works on the real files, also from a copy.
func (w *Worker) onTheReal(step *task.Step) bool {
	return leavesFolder.MatchString(step.Check) || w.space.Leads(step.Check) || slices.ContainsFunc(os.Environ(), w.leads)
}

func (w *Worker) findOld(step *task.Step, limit float64) string {
	folder := filepath.Join(w.store.Dir, "old-output")
	defer os.RemoveAll(folder)
	twin, err := w.space.Twin(folder)
	if err != nil {
		return ""
	}
	check := w.asRun(step)
	gone := w.clearWrote(twin)
	code, output := twin.Prove(check, limit, true)
	lost := func(name string) bool { return !exists(under(twin.Root, name)) }
	if code == 0 || stoppedLate(code, output) || !slices.ContainsFunc(gone, lost) { // all is there again: it fails for another reason, perhaps by chance
		return ""
	}
	for _, other := range w.state.Steps { // one step makes what the next one reads
		if other != step && other.Check != "" && !w.onTheReal(other) {
			twin.Prove(w.asRun(other), limit, false)
		}
	}
	missing := keepIf(gone, lost)
	if code, _ := twin.Prove(check, limit, false); code == 0 || len(missing) == 0 {
		return ""
	}
	if twin, err = w.space.Twin(folder); err != nil {
		return ""
	}
	if code, _ := twin.Prove(check, limit, false); code != 0 { // it needs something that is not in the copy
		return ""
	}
	made, changed := w.leftOver()
	if twin = w.asItBegan(folder, made, changed); twin == nil {
		return ""
	}
	began := w.space.Began(filepath.Join(w.store.Dir, "original"))
	for _, name := range began.Files() { // a program that renames pictures finds none under the old name the second time
		if path := under(twin.Root, name); !exists(path) && began.Kept(name) != "" {
			if text, err := os.ReadFile(began.Kept(name)); err == nil && os.MkdirAll(filepath.Dir(path), 0o777) == nil {
				os.WriteFile(path, text, 0o666)
			}
		}
	}
	w.clearWrote(twin)
	if code, _ := twin.Prove(check, limit, false); code == 0 { // a program that keeps notes of what it has made already
		return ""
	}
	names := strings.Join(firstOf(missing, 5), ", ")
	w.log("old_output", "step", step.ID, "files", firstOf(missing, 20))
	return "The program does not write " + names + ". What is there was written by an earlier version of it, and the check only found that old file. " +
		"It must be written each time that the program runs. Without the old file the check says:\n" + py.Head(output, 1000)
}
