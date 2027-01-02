package worker

import (
	"fmt"
	"testing"
	"time"

	"github.com/KakkoiDev/untildone/internal/task"
)

// sameAlways runs the look at the other arguments for one program and one example, and gives what it noted as always the same.
func sameAlways(t *testing.T, goal, program, command, answer string) string {
	w, _ := idle(t, nil, nil)
	w.state.Goal = goal
	script := "rm -f kept\npython3 p.py add tea\npython3 p.py add jam\npython3 p.py list\n"
	putFiles(t, w, map[string]string{"p.py": program, "nums.txt": "3\n4\n5\n", "want.out": answer, "try.sh": script, "count.sh": script})
	step := &task.Step{ID: 1, Status: "done", Check: command + " | diff - want.out", CheckFrom: "user", Creates: []string{"p.py"}}
	w.state.Steps = []*task.Step{step}
	found := comparedIn(step)
	if len(found) != 1 {
		t.Fatalf("%s: %v", command, found)
	}
	w.otherArguments(step, found, time.Now().Add(time.Minute))
	return append(w.state.SameAlways, "")[0]
}

// P1231: the arguments beside a file are tried with other values.
func TestArgumentsBesideAFile(t *testing.T) {
	later := "import sys\nfor line in open(sys.argv[1]):\n    print(int(line) + %s)\n"
	for _, one := range []struct {
		what, goal, program, command, answer, want string
	}{
		{"an argument that is used", "`python3 p.py FILE DAYS` adds.", fmt.Sprintf(later, "int(sys.argv[2])"), "python3 p.py nums.txt 3", "6\n7\n8\n", ""},
		{"an argument that is typed in", "`python3 p.py FILE DAYS` adds.", fmt.Sprintf(later, "3"), "python3 p.py nums.txt 3", "6\n7\n8\n", "the place of `3` in `python3 p.py nums.txt 3`"},
	} {
		if got := sameAlways(t, one.goal, one.program, one.command, one.answer); got != one.want {
			t.Errorf("%s: %q, want %q", one.what, got, one.want)
		}
	}
	t.Setenv("UNTILDONE_WITHOUT", "beside-files")
	if got := sameAlways(t, "`python3 p.py FILE DAYS` adds. `python3 p.py add WORD` keeps a word.", "print('tea jam')\n", "python3 p.py nums.txt 3", "tea jam\n"); got != "" {
		t.Errorf("without the rule: %q", got)
	}
}
