package worker

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"

	"github.com/KakkoiDev/untildone/internal/actions"
	"github.com/KakkoiDev/untildone/internal/py"
)

// The rule second-programs. What a case must print is worked out by a model in its thoughts. Where the task has a formula in it, that is arithmetic
// by hand: two answers of a 40B model agreed that (8 * 114) / 1000 is at least 128, and a right program was worked on for ten minutes. So
// the model writes the program three times more, from the task alone and without thinking (5 s each), and these do the sum. When two of them
// print what the program printed, the case was wrong.
//
// Only for tasks that calculate. A second program has the same idea of the task as the first: of 23 cases that were right it would have thrown
// away 7 (names sorted with their ending, a `<` in the text of a link), and not one of them was about a number.

// onlyPrepares: a command that makes files for a case prints nothing, and that is no mistake of the program. Judges gave the answer of the program for
// the `printf` in front of it; the rest was cut off, and no program could pass what was left.
var onlyPrepares = regexp.MustCompile(`^(?:printf|echo|mkdir|touch|rm|cp|mv|cd)\b`)

const secondPrograms = 3

var calculates = regexp.MustCompile(`(?i)[\w)] [*×÷/] [\w(]|\b(?:average|mean|median|percent|percentage|per cent|rounded)\b`)

// othersAgree: other programs for the same task print the same as this one after these commands. blind is the task without the program.
func (w *Worker) othersAgree(blind, commands, printed string, limit float64) bool {
	start := startOf(blind)
	if ruleOff("second-programs") || start == nil || py.Strip(printed) == "" || !calculates.MatchString(w.state.Goal) {
		return false
	}
	// A program of several files is not written anew. The script of the case itself, rule-1.sh, is none of them.
	if parts := keepIf(w.programs(), func(name string) bool { return !isTest(name) && filepath.Ext(name) == filepath.Ext(start[1]) }); len(parts) != 1 || parts[0] != start[1] {
		return false
	}
	if w.seconds == nil {
		prompt := blind + fmt.Sprintf("Write %s. Keep to every word of the TASK, not only to the example. Reply with the whole file in one ``` block.", start[1])
		for n := range secondPrograms {
			if w.cfg.Over(0) {
				return false
			}
			reply, err := w.ask(request{messages: dialog("You write programs.", prompt, ""), quiet: true, temperature: []float64{0.1, 0.8, 0.8}[n], seed: int64(n + 1)})
			if text, partial := actions.Body(reply.Text, false, ""); err == nil && !partial && py.Strip(text) != "" {
				w.seconds = append(w.seconds, actions.Unescaped(start[1], text))
			}
		}
	}
	folder, same := filepath.Join(w.store.Dir, "second-program"), 0
	defer os.RemoveAll(folder)
	for _, text := range w.seconds {
		twin, err := w.space.Twin(folder)
		if err != nil || os.WriteFile(under(twin.Root, start[1]), []byte(text), 0o666) != nil {
			return false
		}
		if _, said := twin.Run("exec 2>&1\n"+commands, limit, false); py.Strip(said) == py.Strip(printed) {
			same++
		}
	}
	w.log("second_programs", "programs", len(w.seconds), "same", same)
	return same >= 2
}
