package worker

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// The best check of a program is an example of the user: note.png, and next to it note.txt with the text that is in the image. Left to itself
// an 8B model wrote "fake png content" into a file x.png, expected its program to read that, and worked on it until the turns were over.

const (
	mostExamples = 3
	largeAnswer  = 20_000
)

var (
	answers    = []string{".txt", ".out", ".expected", ".csv", ".json", ".md"}
	runners    = map[string]string{".py": "python3", ".sh": "bash", ".js": "node", ".rb": "ruby", ".pl": "perl", ".php": "php"}
	exampleRun = py.Compile(`((?:python3|bash|node|ruby|perl|php) [^|&;]+?) \| diff (?:-wB|-w -I '\^\[\[:space:\]\]\*\$') - (\S+)`)
)

// Same compares what a program prints with a file; spaces, and lines with nothing but spaces, do not count. `diff -wB` says
// the same with GNU diff only: the diff of a Mac takes a line with a form feed (Tesseract ends its text with one), with spaces
// or with a carriage return for a difference. This form was tried on both.
const Same = `diff -w -I '^[[:space:]]*$'`

type example struct{ input, answer string }

// pairs are the files of the user with the same name but for the ending, one of them a text that the program can print.
func (w *Worker) pairs() (out []example) {
	made := map[string]bool{}
	for _, step := range w.state.Steps {
		for _, name := range slices.Concat(step.Creates, step.Touched) {
			made[name] = true
		}
	}
	same := map[string][]string{}
	var stems []string
	for _, path := range w.space.FilesN(300) {
		name := w.space.Rel(path)
		stem := strings.TrimSuffix(name, filepath.Ext(name))
		if len(same[stem]) == 0 {
			stems = append(stems, stem)
		}
		same[stem] = append(same[stem], name)
	}
	for _, stem := range stems {
		names := same[stem]
		if len(names) != 2 || made[names[0]] || made[names[1]] {
			continue
		}
		for _, ending := range answers {
			at := slices.IndexFunc(names, func(name string) bool { return filepath.Ext(name) == ending })
			if at < 0 {
				continue
			}
			answer, input := names[at], names[1-at]
			info, err := os.Stat(under(w.space.Root, answer))
			_, isText := readStrict(under(w.space.Root, answer))
			if err == nil && isText && info.Size() > 0 && info.Size() <= largeAnswer && program.Search(input) == nil && w.speaksOf(answer) && w.speaksOf(input) {
				out = append(out, example{input, answer})
			}
			break
		}
	}
	return firstOf(out, mostExamples)
}

// speaksOf: the task names the file, or its folder.
func (w *Worker) speaksOf(name string) bool {
	folder := filepath.Dir(name)
	return strings.Contains(w.state.Goal, filepath.Base(name)) || folder != "." && strings.Contains(w.state.Goal, folder)
}

// exampleCheck compares what the program prints with the examples of the user. How it is started is the only thing the model is asked, and
// it has a choice of three.
func (w *Worker) exampleCheck(step *task.Step) string {
	name := w.programOf(step, "")
	runner := runners[filepath.Ext(name)]
	if runner == "" || strings.HasPrefix(name, "-") {
		return ""
	}
	found := w.pairs()
	if len(found) == 0 {
		return ""
	}
	for _, other := range w.state.Steps { // one program of a plan prints the answers; the first that says so
		if other != step && exampleRun.Search(other.Check) != nil {
			return ""
		}
	}
	command := func(e example, between string) string {
		return runner + " " + py.Quote(name) + between + py.Quote(e.input)
	}
	first := found[0]
	prompt := fmt.Sprintf("TASK\n%s\n\nThe files %s and %s belong together. When %s is finished, which command prints what is in %s? "+
		"Answer neither when it must print something else.", clipHead(w.state.Goal, 3000), first.input, first.answer, name, first.answer)
	between := ""
	for value := range w.structured(prompt, object(py.NewObject("command", oneOf(command(first, " "), command(first, " < "), "neither"))), 1) {
		switch value.String("command") {
		case command(first, " "):
			between = " "
		case command(first, " < "):
			between = " < "
		}
	}
	if between == "" {
		return ""
	}
	var all []string
	for _, e := range found {
		all = append(all, command(e, between)+" | "+Same+" - "+py.Quote(e.answer))
	}
	return strings.Join(all, " && ")
}

// examplesIn are the lines "COMMAND prints what is in FILE" of a check.
func examplesIn(check string) (lines []string) {
	for _, m := range exampleRun.FindIter(check) {
		lines = append(lines, fmt.Sprintf("`%s` prints what is in %s", m.Group(1), m.Group(2)))
	}
	return lines
}

// failedExamples are the examples of a check whose comparison is the command that failed. Said of a check with five commands
// whose fourth failed, "it is right when `python3 ocr.py samples/note.png` prints what is in samples/note.txt" described a part
// that had passed, and an 8B model took it for the job.
func failedExamples(check, trace, output string) (lines []string) {
	ran := keepIf(py.Splitlines(trace), func(line string) bool { return strings.HasPrefix(line, "+") })
	for _, m := range exampleRun.FindIter(check) {
		file := strings.Trim(m.Group(2), "'")
		failed := len(ran) == 0 // one command: it is the one
		for _, line := range lastOf(ran, 2) {
			words := strings.Fields(line)
			failed = failed || slices.Contains(words, "diff") && slices.Contains(words, "-") && slices.Contains(words, file)
		}
		if failed {
			lines = append(lines, fmt.Sprintf("`%s` prints what is in %s", m.Group(1), m.Group(2)))
		}
	}
	return lines
}

// answersIn are the files that a check compares with: they are the truth, so nobody changes them.
func answersIn(check string) (names []string) {
	for _, m := range exampleRun.FindIter(check) {
		names = append(names, strings.Trim(m.Group(2), "'"))
	}
	return names
}

// forTests tells a step that writes tests what is known to be right.
func (w *Worker) forTests(step *task.Step) string {
	if !strings.Contains(step.Check, "pytest") && !strings.Contains(step.Check, "unittest") {
		return ""
	}
	var lines []string
	for _, other := range w.state.Steps {
		if other != step {
			lines = append(lines, examplesIn(other.Check)...)
		}
	}
	if len(lines) == 0 {
		return ""
	}
	return "KNOWN TO BE RIGHT (use these files in the tests; do not make up others of their kind)\n" + strings.Join(lines, "\n")
}
