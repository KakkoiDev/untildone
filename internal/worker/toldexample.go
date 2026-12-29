package worker

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// The rule told-example. An example was only known by its names: note.png and note.txt. "routes.txt and requests.txt are an example, and
// answers.txt is what is printed for them" has three names, so the check was words that a 40B model thought up, and in a second task of
// the same kind it was one that nothing could pass. The task says both halves itself: how the program is started, and which files there
// are. So the commands that it can mean are written here, and the model only says which of them prints which file.

const (
	mostOptions = 12
	mostNames   = 6
)

var placeholder = regexp.MustCompile(`^[<\[]?[A-Z][A-Z0-9_-]*(\.[a-z0-9]+)?[>\]]?(?:\.\.\.)?$`)

// shownStarts are the arguments with which the task starts the program: commands that can be run as they stand, and patterns like
// `prog FILE FILE`.
func (w *Worker) shownStarts(program string) (whole, patterns [][]string) {
	for _, m := range inBackticks.FindAllStringSubmatch(w.state.Goal, -1) {
		words, err := py.ShlexSplit(m[1])
		if err != nil {
			continue
		}
		at := slices.IndexFunc(words, func(word string) bool { return filepath.Clean(word) == filepath.Clean(program) })
		if at < 0 || strings.ContainsAny(m[1], "|&;{$") || strings.Contains(m[1], " < ") || strings.Contains(m[1], " > ") {
			continue
		}
		args := words[at+1:]
		if len(args) > 0 && args[0] == "--" {
			args = args[1:]
		}
		switch open := keepIf(args, placeholder.MatchString); {
		case len(args) == 0:
		case len(open) > 0:
			patterns = append(patterns, args)
		case slices.ContainsFunc(args, w.isOfPerson):
			whole = append(whole, args)
		}
	}
	return whole, patterns
}

// isOfPerson: a file or a folder that is there and that no step made.
func (w *Worker) isOfPerson(name string) bool {
	if name == "" || strings.HasPrefix(name, "-") || !w.exists(name) || isProgramName(name) || filepath.Clean(name) == "." {
		return false
	}
	return !slices.ContainsFunc(w.state.Steps, func(s *task.Step) bool { return slices.Contains(s.Creates, name) || slices.Contains(s.Touched, name) })
}

// ofPerson are the files and folders of the person that the task names and does not order, in the order of the task.
func (w *Worker) ofPerson() (names []string) {
	for _, word := range checkWord.FindAll(w.state.Goal) {
		if word = strings.TrimRight(word, "./"); w.isOfPerson(word) && !w.ordered(word) && !slices.Contains(names, word) {
			names = append(names, word)
		}
	}
	return names
}

// toldPair: a command and the file of the person that has what it must print.
type toldPair struct {
	command, answer string
	inputs          []string
}

// tellable are the pairs of a command and an answer that the task can mean, the likely ones first.
func (w *Worker) tellable(program string) (out []toldPair) {
	whole, patterns := w.shownStarts(program)
	names := w.ofPerson()
	start := runnerOf(program) + " " + py.Quote(program) + beforeArgs(program)
	add := func(args, inputs []string) {
		for _, answer := range names {
			if slices.Contains(inputs, answer) || !w.isText(answer) || !w.short(answer) ||
				slices.ContainsFunc(inputs, func(in string) bool { return strings.HasPrefix(answer, in+"/") }) {
				continue
			}
			t := toldPair{start + strings.Join(args, " "), answer, inputs}
			if !slices.ContainsFunc(out, func(o toldPair) bool { return o.command == t.command && o.answer == t.answer }) {
				out = append(out, t)
			}
		}
	}
	for _, args := range whole {
		var quoted []string
		for _, arg := range args {
			quoted = append(quoted, py.Quote(arg))
		}
		add(quoted, keepIf(args, w.isOfPerson))
	}
	if len(whole) > 0 || len(names) > mostNames { // the task says it to the letter; or there are too many to choose from
		return out
	}
	for _, args := range patterns {
		w.fillIn(program, args, nil, nil, names, add)
	}
	return out
}

// fillIn puts the names of the person in the place of FILE and the like, each once, in the order in which the task names them.
func (w *Worker) fillIn(program string, args, done, used, names []string, add func(args, inputs []string)) {
	if len(done) == len(args) {
		add(slices.Clone(done), slices.Clone(used))
		return
	}
	arg := args[len(done)]
	m := placeholder.FindStringSubmatch(arg)
	if m == nil {
		w.fillIn(program, args, append(slices.Clone(done), py.Quote(arg)), used, names, add)
		return
	}
	from := 0
	if len(used) > 0 {
		from = slices.Index(names, used[len(used)-1]) + 1
	}
	for _, name := range names[from:] {
		if m[1] == "" || filepath.Ext(name) == m[1] {
			w.fillIn(program, args, append(slices.Clone(done), w.inputWord(program, name)), append(slices.Clone(used), name), names, add)
		}
	}
}

// saysMore: the task shows more than one file going in, or a command to the letter, so a pair of names does not say how the program is started.
func (w *Worker) saysMore(program string) bool {
	whole, patterns := w.shownStarts(program)
	return len(whole) > 0 || slices.ContainsFunc(patterns, func(args []string) bool { return len(args) > 1 })
}

// toldCheck compares what the program prints with the file that the task means. When there is a choice, two questions in other words have to agree.
func (w *Worker) toldCheck(program string) string {
	options := w.tellable(program)
	if len(options) == 0 || len(options) > mostOptions {
		return ""
	}
	var texts, answers []string
	for _, o := range options {
		texts = append(texts, o.command+" prints what is in "+o.answer)
		if !slices.Contains(answers, o.answer) {
			answers = append(answers, o.answer)
		}
	}
	goal := clipHead(w.state.Goal, 3000)
	at := -1
	for value := range w.decide(fmt.Sprintf("TASK\n%s\n\nWhich of these is right when %s is finished?\n%s\nAnswer with that line, or none when the task does not say it.", goal, program, bullets(texts)),
		object(py.NewObject("right", oneOf(append(slices.Clone(texts), "none")...)))) {
		at = slices.Index(texts, value.String("right"))
	}
	if at < 0 {
		return ""
	}
	chosen, agreed := options[at], len(options) == 1 // asked again only when there was something to choose
	if !agreed {
		for value := range w.decide(fmt.Sprintf("TASK\n%s\n\nWhich file has, to the letter, what `%s` must print: %s? Answer none when it is not so.", goal, chosen.command, strings.Join(answers, " or ")),
			object(py.NewObject("file", oneOf(append(answers, "none")...)))) {
			agreed = value.String("file") == chosen.answer
		}
	}
	if !agreed {
		return ""
	}
	w.keep(append(keepIf(chosen.inputs, w.isText), chosen.answer))
	return sameAs(chosen.command, py.Quote(chosen.answer))
}
