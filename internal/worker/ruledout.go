package worker

import (
	"fmt"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
)

const doubtedWhy = "the task seems to rule out what goes in there, so the program was not changed for it"

// ruledOut says which sentence of the task the input of a case breaks, and with what; empty: none. Of the cases that stood against programs
// for small apps, a good third gave them what the task says does not occur, such as a question with a full stop where "all is in small letters
// without punctuation": right programs were repaired for it (the rule unasked-input). Such a case
// is doubted, not thrown away: it stays, without a repair, and the run is not a SUCCESS.
//
// What the model says counts only when it can be found: the sentence in the task, the value in the case. Only a model that may think is
// asked. Asked without thinking, a 40B model threw out 15 of 25 good cases, among them mistakes that were real.
func (w *Worker) ruledOut(commands string) (sentence, value string) {
	if w.cfg.Think == 0 || ruleOff("unasked-input") || w.cfg.Over(0) {
		return "", ""
	}
	shape := object(py.NewObject("says", text(0, 300), "has", text(0, 200), "compare", text(0, 400), "ruled_out", oneOf("yes", "no")))
	prompt := fmt.Sprintf("TASK\n%s\n\nA tester wrote these commands to try a program for this task. They make the files that go in, and run it:\n%s\n\n"+
		"The program only has to work for what the TASK describes. Does something go in here that the TASK rules out, such as a line with a part too many or a part missing, "+
		"or a value of a kind that the TASK says does not occur? Something unusual that still has the described form is no fault. The program and what it prints are not in question.\n"+
		"`says`: the sentence of the TASK about what goes in that matters most here, copied word for word. `has`: the line or value of the input that is furthest from it, copied. "+
		"`compare`: the parts that the sentence asks for, one by one, and what stands there in the input. `ruled_out`: yes only when the input clearly breaks the sentence, else no.",
		clipHead(w.state.Goal, 6000), commands)
	for said := range w.forms(request{}, prompt, shape, 1) {
		if said.Get("ruled_out") != "yes" {
			return "", ""
		}
		sentence, value := strings.Trim(said.String("says"), " ."), py.Strip(said.String("has"))
		there := value != "" && (strings.Contains(commands, value) || strings.Contains(commands, strings.ReplaceAll(value, `\n`, "\n")))
		if there && len(strings.Fields(sentence)) >= 3 && strings.Contains(bareWords(w.state.Goal), bareWords(sentence)) {
			return sentence, value
		}
	}
	return "", ""
}
