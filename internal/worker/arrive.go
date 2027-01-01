package worker

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
	"github.com/KakkoiDev/untildone/internal/workspace"
)

// A file that a step moves has to arrive as it was. `test -s photos/photo1.jpg` is content with any text that the model writes there, and then
// the real picture is deleted. So the files are compared with those from the beginning of the step; what was replaced by a text of
// the model is put back at once, and the model hears which action to take.

const mostDoubts = 3 // when the step does not plainly say so, the harness gives in after that

// astray is a file that did not arrive: something else is at to, or, with to "", it is gone from everywhere.
type astray struct {
	from, to string
	must     bool // the step says plainly that it is only moved
}

// began is how the files were when this step began, nil when that is not known (any more).
func (w *Worker) began(step *task.Step) *workspace.Began {
	if step.Saved != step.ID || ended(step) {
		return nil
	}
	if w.start.step != step.ID || w.start.files == nil {
		w.start.step, w.start.files = step.ID, w.space.Began(w.snapshot(step, ""))
		w.start.arrivals = nil
		if w.start.files != nil {
			w.start.arrivals = keepArrivals(arrivals(step.Text, w.start.files), func(a arrival) bool { return !w.space.IsProtected(a.from) })
		}
	}
	return w.start.files
}

func keepArrivals(all []arrival, good func(arrival) bool) []arrival {
	return slices.DeleteFunc(all, func(a arrival) bool { return !good(a) })
}

// carried are the files that this step only moves or copies.
func (w *Worker) carried(step *task.Step) []arrival {
	if w.began(step) == nil || step.Rewrites {
		return nil
	}
	return w.start.arrivals
}

// owing are those of them that are not where they belong.
func (w *Worker) owing(step *task.Step) []arrival {
	return keepArrivals(slices.Clone(w.carried(step)), func(a arrival) bool { return !w.arrived(a) })
}

func (w *Worker) arrived(a arrival) bool {
	return slices.ContainsFunc(a.to, func(to string) bool { return w.right(to, a.from) })
}

// right: is the file there, with the content that one of those had that belong there? Two folders can each have an a.txt.
func (w *Worker) right(to, from string) bool {
	if !isFile(under(w.space.Root, to)) {
		return false
	}
	return w.still(to, from) || slices.ContainsFunc(w.start.arrivals, func(a arrival) bool {
		return a.from != from && slices.Contains(a.to, to) && w.still(to, a.from)
	})
}

// still: does the file at path have the content of from? When the step also adds something, that content must be in it.
func (w *Worker) still(path, from string) bool {
	return w.start.files.Is(path, from) || w.grows(from) && w.start.files.Holds(path, from)
}

func (w *Worker) grows(from string) bool {
	return slices.ContainsFunc(w.start.arrivals, func(a arrival) bool { return a.from == from && a.adds })
}

// elsewhere: is the content of this file in another file, that was not there before with the same content? Those in but do not count.
func (w *Worker) elsewhere(from string, but ...string) bool { return w.whereabouts()(from, but...) }

// whereabouts is elsewhere for many files, as long as nothing is changed. The project is looked through once: when it was once for each file, a
// step that had put 1500 of them into a wrong folder was silent for so long that its worker was killed as frozen, again and again.
func (w *Worker) whereabouts() func(from string, but ...string) bool {
	look := sync.OnceValue(func() *workspace.Look {
		return w.start.files.Look(keepIf(w.names(), func(name string) bool { return !w.untouched(name) }))
	})
	return func(from string, but ...string) bool {
		w.space.Beat(15, "tool")
		but = append([]string{from}, but...)
		return look().Has(from, but) || w.grows(from) && look().Holds(from, but)
	}
}

func (w *Worker) names() []string {
	names := w.space.Files()
	for i, path := range names {
		names[i] = w.space.Rel(path)
	}
	return names
}

// isGoal: "Rename b.txt to c.txt and a.txt to b.txt".
func (w *Worker) isGoal(name string) bool {
	return slices.ContainsFunc(w.start.arrivals, func(a arrival) bool { return slices.Contains(a.to, name) })
}

func (w *Worker) untouched(name string) bool {
	return w.start.files.File(name) && w.start.files.Is(name, name)
}

func (w *Worker) gone(name string) bool {
	_, err := os.Lstat(under(w.space.Root, name))
	return err != nil
}

// lost finds the files that this step replaced by something else, or deleted without need.
func (w *Worker) lost(step *task.Step) []astray {
	files := w.began(step)
	if files == nil || step.Rewrites {
		return nil
	}
	var out []astray
	known, elsewhere := map[string]bool{}, w.whereabouts()
	for _, a := range w.start.arrivals {
		known[a.from] = true
		if w.arrived(a) || files.Kept(a.from) == "" {
			continue
		}
		at := slices.IndexFunc(a.to, func(to string) bool { return isFile(under(w.space.Root, to)) && !w.untouched(to) })
		switch {
		case at >= 0:
			out = append(out, astray{a.from, a.to[at], true})
		case (w.gone(a.from) || !w.still(a.from, a.from) && !w.isGoal(a.from)) && !elsewhere(a.from): // `echo x > photo1.jpg`, to have something to move
			out = append(out, astray{a.from, "", true})
		}
	}
	if step.Doubts >= mostDoubts {
		return out
	}
	return append(out, w.replaced(step, known, elsewhere)...)
}

// replaced: a file is gone that the step does not say to delete, and this step wrote a file of that name elsewhere, with something else in it.
func (w *Worker) replaced(step *task.Step, known map[string]bool, elsewhere func(from string, but ...string) bool) []astray {
	files := w.start.files
	missing := keepIf(files.Files(), func(name string) bool {
		return !known[name] && w.gone(name) && !w.space.IsProtected(name) && filepath.Base(name) != "__init__.py" && files.Kept(name) != ""
	})
	moves := says(saysMove, step.Text) || says(saysCopy, step.Text)
	if len(missing) == 0 || len(missing) > 200 || says(saysChange, step.Text) || says(saysDelete, step.Text) && !moves {
		return nil
	}
	now := map[string][]string{} // by name without folder: what this step wrote
	for _, path := range w.space.Files() {
		if name := w.space.Rel(path); !w.untouched(name) {
			now[filepath.Base(name)] = append(now[filepath.Base(name)], name)
		}
	}
	var out []astray
	for _, from := range missing {
		names := now[filepath.Base(from)]
		if len(names) == 0 || elsewhere(from) || slices.Contains(toDelete(step.Text), from) {
			continue
		}
		others := keepIf(names, func(name string) bool { // the file of that name from another folder
			return !slices.ContainsFunc(missing, func(other string) bool { return other != from && files.Is(name, other) })
		})
		if len(others) > 0 && (moves || !madeOf(files.Kept(from), under(w.space.Root, others[0]))) {
			out = append(out, astray{from, others[0], false})
		}
	}
	return out
}

// madeOf: is the second text a changed version of the first? Half of its words are enough.
func madeOf(first, second string) bool {
	a, good := readStrict(first)
	b, good2 := readStrict(second)
	if !good || !good2 || strings.Contains(a, "\x00") {
		return false
	}
	words, has, kept := unique(plainWord.FindAll(py.Head(a, 20_000))), map[string]bool{}, 0
	for _, word := range plainWord.FindAll(b) {
		has[word] = true
	}
	for _, word := range words {
		if has[word] {
			kept++
		}
	}
	return 2*kept >= len(words)
}

// setRight looks whether files were replaced instead of moved. Then they are put back, and it says so to the model. passed: what the check
// says now. It returns "" when everything is as it should be; changed tells that files were put back.
func (w *Worker) setRight(step *task.Step, passed bool) (text string, changed bool) {
	wrong := w.lost(step)
	if len(wrong) > 0 && step.Check != "" && w.wantsOther(step, wrong, passed) {
		step.Rewrites, step.Owed = true, nil
		w.log("content_may_change", "step", step.ID, "files", namesOf(wrong))
		return "", false
	}
	var rows, all []string
	if len(wrong) > 0 {
		aside := filepath.Join(w.store.Dir, "set-aside", task.Dated(fmt.Sprintf("step%d-not-moved", step.ID)))
		for _, one := range wrong {
			what := fmt.Sprintf("%s was deleted, but this step has to move it.", one.from)
			if one.to != "" {
				what = fmt.Sprintf("%s was not the file %s, but a new text in its place.", one.to, one.from)
				if w.grows(one.from) {
					what = fmt.Sprintf("%s did not have the old text of %s in it any more.", one.to, one.from)
				}
			} else if !w.gone(one.from) {
				what = fmt.Sprintf("%s was overwritten with a new text, but this step has to move it.", one.from)
			}
			names := []string{one.to, one.from}
			if one.to != "" { // "move memo.txt to summary.txt", where report.txt belongs: memo.txt comes back too
				names = append(names, keepIf(w.start.files.Files(), func(name string) bool {
					return name != one.from && w.gone(name) && w.start.files.Is(one.to, name) && !w.elsewhere(name, one.to)
				})...)
			}
			for _, name := range names { // it may be a folder that nobody may write: then it is told, and tried again at the next check
				if name != "" {
					w.trouble(step, w.start.files.GiveBack(name, aside))
				}
			}
			owed := task.Owed{From: one.from, To: w.goal(one), Must: one.must}
			step.Owed = append(slices.DeleteFunc(step.Owed, func(o task.Owed) bool { return o.From == one.from }), owed)
			rows, all = append(rows, what), append(all, actionFor(step, owed))
		}
		if slices.ContainsFunc(wrong, func(one astray) bool { return !one.must }) {
			step.Doubts++
		}
		w.log("put_back", "step", step.ID, "files", namesOf(wrong), "kept_in", aside)
		return strings.Join(firstOf(rows, 3), " ") + fmt.Sprintf(" The real file is back at %s. Do not write or delete it: move it as it is, with this action: %s",
			strings.Join(firstOf(namesOf(wrong), 3), ", "), strings.Join(firstOf(all, 2), " and then ")) + w.thenAdd(wrong), true
	}
	if w.began(step) == nil || step.Rewrites {
		return "", false
	}
	if !passed {
		w.sayFrom(step)
	}
	elsewhere := w.whereabouts()
	for _, o := range step.Owed { // a check like `test -d photos` passes without them
		if o.Must && w.start.files.File(o.From) && !elsewhere(o.From) && !w.right(o.To, o.From) {
			rows, all = append(rows, o.From), append(all, actionFor(step, o))
		}
	}
	if len(rows) == 0 {
		return "", false
	}
	return fmt.Sprintf("Not moved yet: %s. Next action: %s", strings.Join(firstOf(rows, 5), ", "), all[0]), false
}

func (w *Worker) thenAdd(wrong []astray) string {
	if !slices.ContainsFunc(wrong, func(one astray) bool { return w.grows(one.from) }) {
		return ""
	}
	return " After that, add to it with append_file, so that the old text stays."
}

// sayFrom: "photos/a.jpg must exist as a file with content" makes a small model write one. So the output of the check also says where it is.
func (w *Worker) sayFrom(step *task.Step) {
	for _, a := range w.owing(step) {
		for _, to := range a.to {
			if strings.Contains(step.LastCheck, "\nIn words: "+to+" must exist") {
				if from := w.comesFrom(step, to); !strings.Contains(step.LastCheck, from) {
					step.LastCheck += "\n" + from
				}
				return
			}
		}
	}
}

// comesFrom is said instead of "does not exist. Create it with write_file" about a file that is still to be moved there.
func (w *Worker) comesFrom(step *task.Step, name string) string {
	name = pathText(name)
	if w.exists(name) {
		return ""
	}
	for _, a := range w.owing(step) {
		if slices.Contains(a.to, name) {
			return fmt.Sprintf("%s is not there yet. It has to come from %s, as it is: %s", name, a.from, actionFor(step, task.Owed{From: a.from, To: name}))
		}
	}
	return ""
}

func (w *Worker) trouble(step *task.Step, err error) {
	if err != nil {
		w.log("harness_error", "step", step.ID, "error", err.Error())
	}
}

// goal is where the file should go.
func (w *Worker) goal(one astray) string {
	if one.to != "" {
		return one.to
	}
	for _, a := range w.start.arrivals {
		if a.from == one.from {
			return a.to[0]
		}
	}
	return ""
}

func actionFor(step *task.Step, o task.Owed) string {
	tool := "move"
	if says(saysCopy, step.Text) && !says(saysMove, step.Text) {
		tool = "copy"
	}
	return py.Dumps(py.NewObject("tool", tool, "path", o.From, "to", o.To), false)
}

func namesOf(wrong []astray) []string {
	var out []string
	for _, one := range wrong {
		out = append(out, one.from)
	}
	return out
}

// wantsOther: does the check get less far with the real files there? Then the step wants them changed, whatever it says, and the harness
// must not stand in the way. (Or the file is empty, and the check is test -s.)
func (w *Worker) wantsOther(step *task.Step, wrong []astray, passed bool) bool {
	score, aim, last := step.Score, step.Aim, step.LastCheck
	hold := filepath.Join(w.store.Dir, "hold.tmp")
	if err := errors.Join(os.RemoveAll(hold), os.MkdirAll(hold, 0o777)); err != nil {
		w.trouble(step, err)
		return false
	}
	defer os.RemoveAll(hold)
	held, ready := map[string]string{}, true // where the model's versions wait
	for n, one := range wrong {
		if one.to == "" || held[one.to] != "" {
			continue
		}
		place := filepath.Join(hold, fmt.Sprint(n))
		if err := os.Rename(under(w.space.Root, one.to), place); err != nil {
			w.trouble(step, err)
			ready = false
			break
		}
		held[one.to] = place
		if err := w.start.files.Copy(one.from, one.to); err != nil {
			w.trouble(step, err)
			ready = false
			break
		}
		if w.grows(one.from) { // the old text, and what the model wrote: so it could be
			w.trouble(step, join(under(w.space.Root, one.to), place))
		}
	}
	less := false
	if ready && len(held) > 0 {
		good := w.measure(step)
		less = passed && !good || !passed && !good && farther(score, step.Score)
	}
	for name, place := range held {
		w.trouble(step, os.Rename(place, under(w.space.Root, name)))
	}
	step.Score, step.Aim, step.LastCheck = score, aim, last
	return less
}

func join(path, more string) error {
	one, err := os.ReadFile(path)
	two, err2 := os.ReadFile(more)
	if err = errors.Join(err, err2); err != nil {
		return err
	}
	if len(one) > 0 && one[len(one)-1] != '\n' {
		one = append(one, '\n')
	}
	return os.WriteFile(path, append(one, two...), 0o666)
}

func says(what *py.Regexp, text string) (yes bool) {
	defer tooLong()
	return what.Search(sentences(text)) != nil
}

// ---- the tools for it ----

// carries says whether the step can need this tool. They are only offered then: every line of a prompt distracts a small model.
func (w *Worker) carries(step *task.Step, tool string) bool {
	text := step.Text
	if tool == "copy" {
		return says(saysCopy, text)
	}
	return says(saysMove, text) || len(step.Owed) > 0 && !says(saysCopy, text) ||
		notThere.Search(step.Check) != nil && !says(saysDelete, text) && !says(saysCopy, text)
}

// onlyCarries: files still have to be moved, and the step names no others. Then there is nothing to write.
func (w *Worker) onlyCarries(step *task.Step) bool {
	owing := w.owing(step)
	if len(owing) == 0 || len(step.Owed) == 0 && w.grows(owing[0].from) { // it may as well write the old text and the new one there
		return false
	}
	return !slices.ContainsFunc(fileNames(step.Text), func(name string) bool {
		return !slices.ContainsFunc(w.start.arrivals, func(a arrival) bool {
			return a.from == name || filepath.Base(a.from) == name || slices.Contains(a.to, name)
		})
	})
}

// mustMove: the check wants name gone, but what is there has not arrived yet: to delete it is wrong.
func (w *Worker) mustMove(step *task.Step, name string) bool {
	name = pathText(name)
	return slices.ContainsFunc(w.owing(step), func(a arrival) bool { return a.from == name || strings.HasPrefix(a.from, name+"/") })
}
