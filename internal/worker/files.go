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
	names := w.spoken(step.Text)
	if missing := w.missing(names); len(missing) > 0 {
		return missing
	}
	// "Write demo.py using cart.py": demo.py stays the file to work on once it exists, and cart.py is finished work
	if made := keepIf(step.Creates, func(name string) bool { return slices.Contains(names, name) }); len(made) > 0 {
		return made
	}
	return names
}

// spoken lists the file names in a text that may be written.
func (w *Worker) spoken(text string) []string {
	return keepIf(unique(fileName.FindAll(text)), func(name string) bool { return name != "e.g" && name != "i.e" && !w.unwritable(name) })
}

// writable lists the files a write may name: the existing ones that are not part of the check, and those the step talks about.
func (w *Worker) writable(step *task.Step) []string {
	names := anyFileName.FindAll(step.Text + " " + step.Check)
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

func (w *Worker) missing(names []string) []string {
	return keepIf(names, func(name string) bool { return !w.exists(name) })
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
