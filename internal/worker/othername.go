package worker

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// The rule other-name. A program can read the file of the example by the name that it has there, whatever it is given: `open('nums.txt')` where
// the numbers come in on the standard input, `os.walk('notes')` for `python3 count.py FOLDER`. The looks change what is in the file, never how
// it is called, so such a program followed every variation and was a SUCCESS; given any other file it prints the answer of this one.
//
// In a copy of the project the text gets another name, and its own name keeps nothing. The command names the new one. A program that reads what
// it is given prints its answer; one that prints what it printed for the empty file under the old name has that name typed in.

const mostRenamed = 3 // of the files that go into a command

// nameTypedIn is what to tell the model when the program of a check that passes reads a file by the name of the example, else "".
func (w *Worker) nameTypedIn(step *task.Step, found []compared) string {
	if ruleOff("other-name") {
		return ""
	}
	for _, c := range found {
		if shownRefusal(w.asRun(step), c) {
			continue
		}
		if name, other := w.readsByName(c, c.shows(step.Check)); name != "" {
			w.log("name_typed_in", "step", step.ID, "name", name, "under", other)
			return "The program does not read what it is given: with the text of " + name + " under another name, " + other + ", and nothing in " + name +
				", it prints what it prints for an empty " + name + ". The name " + name + " is typed into the program, and it will be wrong for every other one. " +
				"Take the name out. Read what the command gives the program: the name in its arguments, or the standard input."
		}
	}
	return ""
}

// startsProgram: this line of a script starts a program, so what it names is given to that program.
func startsProgram(line string) bool {
	words, err := py.ShlexSplit(line)
	return err == nil && startEnds(words) >= 0
}

// readsByName gives the name of a file or folder of the person that the program reads whatever the command names, and the other name that it got.
func (w *Worker) readsByName(c compared, command string) (name, other string) {
	names, _ := w.goesInto(c.command)
	words, err := py.ShlexSplit(c.command)
	script := w.scriptOf(c.command)
	if len(names) == 0 || err != nil {
		return "", ""
	}
	var said []string // the task says in words that this file is read: then its name is no mistake (spoken-input)
	for _, m := range readFrom.FindAllStringSubmatch(flat(w.state.Goal), -1) {
		said = append(said, strings.TrimPrefix(m[1], "./"))
	}
	folder := filepath.Join(w.store.Dir, "other-name")
	defer os.RemoveAll(folder)
	twin, err := w.space.Twin(folder)
	if err != nil {
		return "", ""
	}
	limit := w.lookFor()
	code, usual := twin.Run(command, limit, false)
	if code != 0 || py.Strip(usual) == "" {
		return "", ""
	}
	for _, name := range firstOf(names, mostRenamed) {
		own, moved := under(twin.Root, name), ""
		ending := filepath.Ext(name)
		if isFolder(own) {
			ending = ""
		}
		other = strings.TrimSuffix(name, ending) + "-other" + ending
		if moved = under(twin.Root, other); exists(moved) || strings.Contains(w.state.Goal+script, other) || slices.Contains(said, name) {
			continue
		}
		at := py.Compile(`(?<![\w./-])` + py.Escape(name) + `(?![\w-]|\.\w|/[\w.])`)
		renamed, lines := command, strings.SplitAfter(script, "\n")
		if script == "" {
			renamed = at.Sub(other, command)
		} else {
			for n, line := range lines {
				if startsProgram(line) {
					lines[n] = at.Sub(other, line)
				}
			}
		}
		if renamed == command && strings.Join(lines, "") == script {
			continue // nothing hands it to the program by this name
		}
		if os.Rename(own, moved) != nil {
			return "", ""
		}
		if isFolder(moved) {
			err = os.Mkdir(own, 0o777)
		} else {
			err = os.WriteFile(own, nil, 0o666)
		}
		if err != nil {
			return "", ""
		}
		_, empty := twin.Run(command, limit, false)
		if script != "" && os.WriteFile(under(twin.Root, words[1]), []byte(strings.Join(lines, "")), 0o666) != nil {
			return "", ""
		}
		_, given := twin.Run(renamed, limit, false)
		if script != "" && os.WriteFile(under(twin.Root, words[1]), []byte(script), 0o666) != nil {
			return "", ""
		}
		if os.RemoveAll(own) != nil || os.Rename(moved, own) != nil {
			return "", ""
		}
		if py.Strip(empty) != py.Strip(usual) && strings.ReplaceAll(given, other, name) == empty {
			return name, other
		}
	}
	return "", ""
}
