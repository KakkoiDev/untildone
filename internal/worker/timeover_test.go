package worker

import (
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// jumps gives the run a limit in 1000 seconds and a clock that can be put behind it.
func jumps(t *testing.T, w *Worker) (over func()) {
	var ahead atomic.Int64
	was := task.Clock
	t.Cleanup(func() { task.Clock = was })
	task.Clock = func() time.Time { return time.Now().Add(time.Duration(ahead.Load())) }
	w.cfg.Until, w.cfg.Deadline = 0, task.Now()+1000
	w.space.Left = w.cfg.Left
	return func() { ahead.Store(int64(time.Hour)) }
}

// The limit of the run came while the model said what a case must print, and its answer never came. The case "held", all rules had been tried,
// and a program that broke one of them was a SUCCESS.
func TestARuleWhoseJudgeWasCutOffByTheLimitWasNotTried(t *testing.T) {
	var over func()
	w, _ := idle(t, nil, func(_ int, q *asked) answer {
		if text := py.Dumps(q.body, false); strings.Contains(text, "It may still break this rule") {
			return answer{text: `{"case": "a word twice", "files": [], "commands": [["python3", "show.py", "c", "c"]], "must_print": ["c"]}`}
		}
		over()
		return answer{how: "hang"}
	})
	over = jumps(t, w)
	w.cfg.Ctx = 16384
	w.state.Goal = "`python3 show.py WORDS` shows words.\n\n- It prints each word once.\n- The words are sorted.\n- Each word is on a line of its own."
	write(under(w.space.Root, "show.py"), "import sys\nprint(*sorted(sys.argv[1:]), sep='\\n')\n")
	write(under(w.space.Root, "example.out"), "a\nb\n")
	w.state.Steps = []*task.Step{{ID: 1, Status: "done", Check: "python3 show.py a b | diff - example.out", CheckFrom: "user", Creates: []string{"show.py"}}}
	w.state.RulesTried, w.state.RulesLeft = true, []string{"It prints each word once."} // the last one
	if w.tryRules() {
		t.Error("a repair of a case that nobody judged")
	}
	if len(w.state.RulesLeft) != 1 || w.state.Unsure == "" {
		t.Errorf("left %q, unsure %q, %q", w.state.RulesLeft, w.state.Unsure, w.state.Looked)
	}
}

// The example was run five times more, and the limit of the run came in the middle of one: "the program does not always give the same answer",
// and a right program was FAILED.
func TestARunOfTheExampleThatTheLimitCutOffDoesNotMakeAProgramUnsteady(t *testing.T) {
	w, _ := idle(t, nil, func(int, *asked) answer { return answer{} })
	over := jumps(t, w)
	mark := filepath.Join(t.TempDir(), "ran")
	write(under(w.space.Root, "p.py"), "import os, sys, time\nif os.path.exists('"+mark+"'):\n    time.sleep(40)\nopen('"+mark+"', 'w')\nprint(open(sys.argv[1]).read(), end='')\n")
	write(under(w.space.Root, "in.txt"), "a\nb\n")
	write(under(w.space.Root, "in.out"), "a\nb\n")
	step := &task.Step{ID: 1, Status: "done", Check: "python3 p.py in.txt | diff - in.out", CheckFrom: "user", LastCheck: "exit 0\n"}
	w.state.Steps = []*task.Step{step}
	go func() {
		for range 200 {
			if _, err := os.Stat(mark); err == nil {
				time.Sleep(time.Second)
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		over()
	}()
	unsteady, why := w.finalLook()
	if !w.state.LookSkipped { // it was not tried on other input: no SUCCESS
		t.Error("nothing says that the look was not finished")
	}
	if said := strings.Join(w.state.Looked, "\n"); unsteady != nil || strings.Contains(said, "not always") || !strings.Contains(said, "no time for the other 4") || step.LastCheck != "exit 0\n" {
		t.Errorf("%q, %q, %q", why, said, step.LastCheck)
	}
}
