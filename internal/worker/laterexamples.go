package worker

import (
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/task"
)

// The rule later-examples. Steps that come later are not shown, but the files that their checks compare with were: in the first of nine
// steps, two commands of a program, a 40B model saw the examples of all nine, said "I need to implement the whole program", thought up to
// the limit in seven of eight turns and needed 9 minutes. What a step is not measured with waits for its step.
//
// Only a file of the person that no word of this step or of the task names is left out: the example of the whole program stays.

// laterExamples are the files of the person that only the checks of later steps name.
func (w *Worker) laterExamples(step *task.Step) []string {
	if ruleOff("later-examples") {
		return nil
	}
	now, later := pathWord.FindAll(w.state.Goal+" "+step.Text+" "+step.Check), []string{}
	for _, s := range w.state.Steps {
		if s.ID <= step.ID {
			now = append(now, w.namedByScripts(s.Check)...)
		}
	}
	for _, s := range w.state.Steps {
		if s.ID <= step.ID {
			continue
		}
		for _, word := range append(pathWord.FindAll(s.Check), w.namedByScripts(s.Check)...) {
			word = strings.TrimPrefix(word, "./")
			named := slices.ContainsFunc(now, func(other string) bool { return strings.TrimRight(strings.TrimPrefix(other, "./"), ".") == word })
			if !named && w.space.IsProtected(word) && !slices.Contains(later, word) {
				later = append(later, word)
			}
		}
	}
	return later
}

// namedByScripts are the words for files in the scripts that a check runs. `bash names.sh | diff - names.out` compares what the program makes of
// small/names.mini, which only names.sh names: a 40B model saw 17 examples of later steps and not that one, looked for it, and wrote the program
// in its head, in all seven stuck moments of a step.
func (w *Worker) namedByScripts(check string) (words []string) {
	for _, text := range w.scriptsOf(check) {
		words = append(words, pathWord.FindAll(text)...)
	}
	return words
}
