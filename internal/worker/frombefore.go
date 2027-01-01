package worker

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/task"
)

// The rule not-from-before. `python3 up.py one.txt one.out; grep -q AB one.out`, or a script of the person that starts the program and then shows
// the file: the program was right once, a later step broke it, and it died at its first line. The file that it had written before was still
// there, the check passed, and the run ended as SUCCESS.
//
// So when a check passes although something died in it, it is run once more in a copy of the project without the files that only running programs has
// made. A check that wants a crash passes there too.

// fromBefore says why a check that passed, and printed this, does not count: what it looked at is from an earlier run of a program that dies now. "" is fine.
func (w *Worker) fromBefore(step *task.Step, printed string, limit float64) string {
	died := diedOf(printed) // a refusal in its own words is no crash, as at the second start
	if died == "" || ruleOff("not-from-before") || w.store == nil || leavesFolder.MatchString(step.Check) || w.space.Leads(step.Check) {
		return ""
	}
	made, _ := w.leftOver()
	if len(made) == 0 {
		return ""
	}
	folder := filepath.Join(w.store.Dir, "from-before")
	defer os.RemoveAll(folder)
	twin := w.asItBegan(folder, nil, nil)
	if twin == nil {
		return ""
	}
	if code, _ := twin.Prove(step.Check, limit, false); code != 0 { // it needs something that is not in the copy
		return ""
	}
	if twin = w.asItBegan(folder, made, nil); twin == nil {
		return ""
	}
	code, said := twin.Prove(step.Check, limit, true)
	if code == 0 || stoppedLate(code, said) || diedOf(said) == "" {
		return ""
	}
	// Without the folders that programs have made as well it may be right: then it is no file that helped, the program dies of its own first run.
	if folders := w.leftFolders(made); len(folders) > 0 {
		if twin = w.asItBegan(folder, append(slices.Clone(made), folders...), nil); twin != nil {
			if code, _ := twin.Prove(step.Check, limit, false); code == 0 {
				command := step.Check
				if found := comparedIn(step); len(found) == 1 {
					command = found[0].command
				}
				w.log("from_before", "step", step.ID, "without", firstOf(made, 20), "died", died, "once", true)
				return fmt.Sprintf("It is right only once: the second time that `%s` is run, with nothing changed in between, it crashes: %s", command, died)
			}
		}
	}
	w.log("from_before", "step", step.ID, "without", firstOf(made, 20), "died", died)
	return "The program dies: " + died + "\nThe check passed only because of files that an earlier run had left: " + strings.Join(firstOf(made, 5), ", ") + ". Without them it says:\n" + said
}
