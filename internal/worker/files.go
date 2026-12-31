package worker

import (
	"os"
	"slices"
	"unicode/utf8"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// Which files a step is about.

// named lists the files the step itself talks about: those still missing, else those it may change.
func (w *Worker) named(step *task.Step) []string {
	if missing := w.missing(step); len(missing) > 0 {
		return missing
	}
	// The person says "put it into a function of main.blood, and test that" about a step that writes the tests: both files are to be
	// changed. Offered only the tests, the model was told that and could not do it.
	if told := keepIf(w.spoken(step.Said), w.exists); len(told) > 0 {
		return unique(append(told, w.spoken(step.Text)...))
	}
	names := w.spoken(step.Text)
	// "Write demo.py using cart.py": demo.py stays the file to work on once it exists, and cart.py is finished work
	if made := keepIf(step.Creates, func(name string) bool { return slices.Contains(names, name) }); len(made) > 0 {
		return made
	}
	return names
}

// spoken lists the file names in a text that may be written.
func (w *Worker) spoken(text string) []string {
	return keepIf(unique(fileNames(text)), func(name string) bool { return !w.unwritable(name) })
}

// writable lists the files a write may name: the existing ones that are not part of the check, and those the step talks about.
func (w *Worker) writable(step *task.Step) []string {
	names := append(fileNames(step.Text), anyFileName.FindAll(step.Check)...)
	for _, path := range w.space.FilesN(300) {
		names = append(names, w.space.Rel(path))
	}
	return firstOf(keepIf(unique(names), func(name string) bool { return !w.unwritable(name) }), 40)
}

// unwritable: would this write be refused anyway? Then do not spend a reply on its content.
func (w *Worker) unwritable(name string) bool {
	path, err := w.space.Resolve(name)
	return err != nil || w.space.IsProtected(w.space.Rel(path))
}

func (w *Worker) exists(name string) bool { return exists(under(w.space.Root, name)) }

func (w *Worker) absent(names []string) []string {
	return keepIf(names, func(name string) bool { return !w.exists(name) })
}

// missing is what the step asks to make and is not there. In "Make main.py stop writing debug.log" that is not debug.log.
func (w *Worker) missing(step *task.Step) []string {
	names := w.spoken(step.Text)
	absent, made := w.absent(names), toMake(step.Text)
	asked := keepIf(absent, func(name string) bool {
		return slices.ContainsFunc(made, func(o output) bool { return o.name == name })
	})
	if len(asked) == 0 && len(absent) == len(names) { // nothing that it names is there
		return absent
	}
	return asked
}

// notMade is what the step plainly asks to make and is not there, for a verdict. Unlike missing it never names what the step deletes or
// moves away: "Delete a.tmp" was done, and reported as FAILED for want of a.tmp (the rule required-files).
func (w *Worker) notMade(step *task.Step) []string {
	if ruleOff("required-files") {
		return nil
	}
	made := toMake(step.Text)
	return keepIf(w.absent(w.spoken(step.Text)), func(name string) bool {
		return slices.ContainsFunc(made, func(o output) bool { return o.name == name }) &&
			!slices.ContainsFunc(w.carried(step), func(a arrival) bool { return a.from == name })
	})
}

// keepIf gives the names for which it is true, never nil.
func keepIf(names []string, good func(string) bool) []string {
	out := []string{}
	for _, name := range names {
		if good(name) {
			out = append(out, name)
		}
	}
	return out
}

// readStrict reads a file that is text; false for any other.
func readStrict(path string) (string, bool) {
	raw, err := os.ReadFile(path)
	if err != nil || !utf8.Valid(raw) {
		return "", false
	}
	return py.Newlines(string(raw)), true
}

// linesOf are the lines of a file, none if there is no such file.
func linesOf(path string) []string {
	if !isFile(path) {
		return nil
	}
	text, _ := py.ReadText(path)
	return py.Splitlines(text)
}

func write(path, text string) { must(os.WriteFile(path, []byte(text), 0o666)) }
