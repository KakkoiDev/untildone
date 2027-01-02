package worker

import (
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
)

const listedGoal = "`python3 shop.py FOLDER COMMAND` prints what COMMAND asks for.\n\nThe commands:\n- `stock`: what is left.\n- `months`: the months.\n- `best COUNT`: the best.\n- `problems`: what is wrong.\n\n" +
	"The folder expected has what is printed for it: stock.txt for `python3 shop.py data stock`, best-2.txt for `python3 shop.py data best 2`, months.txt, notes.txt and problems.txt."

func listedWorker(t *testing.T, goal string) *Worker {
	w, _ := idle(t, []task.Item{{Text: "Write shop.py"}}, func(int, *asked) answer { return answer{} })
	putFiles(t, w, map[string]string{"data/x.csv": "x\n", "expected/stock.txt": "x\n", "expected/best-2.txt": "x\n", "expected/months.txt": "x\n", "expected/notes.txt": "x\n", "expected/problems.txt": "x\n"})
	w.state.Goal = goal
	return w
}

// A task shows the command for the first files and lists the others by name alone: they were never compared, and a right program was UNPROVEN.
func TestAFileListedBehindShownCommandsIsComparedWithItsCommand(t *testing.T) {
	check := listedWorker(t, listedGoal).saidCheck("shop.py")
	for _, want := range []string{"python3 shop.py data months", "expected/months.txt", "python3 shop.py data problems", "python3 shop.py data stock"} {
		if !strings.Contains(check, want) {
			t.Errorf("%q is not in %s", want, check)
		}
	}
	if strings.Contains(check, "notes") { // no command of the task is called so
		t.Error(check)
	}
	for _, goal := range []string{
		strings.Replace(listedGoal, "best-2.txt for `python3 shop.py data best 2`, ", "", 1),              // one pair shows no pattern
		strings.Replace(listedGoal, "`python3 shop.py data best 2`", "`python3 shop.py small best 2`", 1), // the shown ones do not agree
		strings.Replace(listedGoal, "`python3 shop.py data best 2`", "`python3 shop.py data top 2`", 1),   // a name is not what its command says
	} {
		if check := listedWorker(t, goal).saidCheck("shop.py"); strings.Contains(check, "data months") {
			t.Error(goal, "\n", check)
		}
	}
}
