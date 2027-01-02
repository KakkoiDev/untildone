package worker

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
)

// A test that came during the work is the model's, also when only a command made it; one that came between two runs is the person's.
func TestWhoseTestItIs(t *testing.T) {
	w, _ := idle(t, []task.Item{{Text: "Write add.py"}}, nil)
	putFiles(t, w, map[string]string{"test_first.py": "pass\n"})
	if err := w.space.SaveOriginal(filepath.Join(w.store.Dir, "original")); err != nil {
		t.Fatal(err)
	}
	putFiles(t, w, map[string]string{"test_command.py": "pass\n", "test_between.py": "pass\n"})
	w.state.Yours = []string{"test_between.py"}
	w.yoursStays()
	step := w.state.Steps[0]
	step.Status, step.CheckFrom = "done", "model"
	for name, own := range map[string]bool{"test_first.py": false, "test_command.py": true, "./test_command.py": true, "test_between.py": false} {
		if step.Check = "python3 -m unittest " + name; w.onlyOwnTests() != own {
			t.Errorf("%s: only the model's own: %v", name, !own)
		}
	}
}

// Proof is a matter of each step: a step that made a program, and that only a test of the model proves, is named, unless a later check of the
// person runs that program. One check of the person for out.txt made a SUCCESS of any median.py beside it.
func TestAProgramThatOnlyTheModelProves(t *testing.T) {
	w, _ := idle(t, []task.Item{{Text: "x"}}, nil)
	putFiles(t, w, map[string]string{"n.txt": "1\n2\n3\n", "n.out": "2\n", "in.sh": "python3 median.py n.txt\n", "test_person.py": "from part import middle\n"})
	if err := w.space.SaveOriginal(filepath.Join(w.store.Dir, "original")); err != nil {
		t.Fatal(err)
	}
	putFiles(t, w, map[string]string{"median.py": "import sys\nfrom part import middle\nprint(middle(sys.argv[1]))\n", "part.py": "def middle(n):\n    return 2\n",
		"alone.py": "print(2)\n", "test_model.py": "import alone\n", "main.rs": "fn main() {}\n", "out.txt": "ok\n"})
	step := func(id int, from, text, check string, made ...string) *task.Step {
		return &task.Step{ID: id, Text: text, Check: check, CheckFrom: from, Status: "done", Creates: made}
	}
	whole, median := "python3 median.py n.txt | diff - n.out", "python3 median.py n.txt | grep -qx 2"
	part, text := step(1, "model", "Write part.py", "python3 -c 'import part; assert part.middle([3, 1, 2]) == 2'", "part.py"), step(2, "user", "Write out.txt", "grep -q ok out.txt")
	changed, added, accepted := step(2, "model", "Add a mode", median), step(2, "model", "The mode is missing", median), step(2, "model", "Write median.py", median, "median.py")
	changed.Touched, added.Touched, added.Added, accepted.OwnCheck = []string{"median.py"}, []string{"median.py"}, true, true
	for name, one := range map[string]struct {
		steps []*task.Step
		want  []int
		off   string
	}{
		"the case of the review":                 {[]*task.Step{step(1, "user", "Write out.txt", "grep -q ok out.txt"), step(2, "model", "Write median.py", median, "median.py")}, []int{2}, ""},
		"and without the rule":                   {[]*task.Step{step(1, "user", "Write out.txt", "grep -q ok out.txt"), step(2, "model", "Write median.py", median, "median.py")}, nil, "own-step"},
		"nor when the model may prove all":       {[]*task.Step{step(1, "user", "Write out.txt", "grep -q ok out.txt"), step(2, "model", "Write median.py", median, "median.py")}, nil, "own-proof"},
		"a later look at a text":                 {[]*task.Step{step(1, "model", "Write median.py", median, "median.py"), text}, []int{1}, ""},
		"a later look whether it is there":       {[]*task.Step{step(1, "model", "Write median.py", median, "median.py"), step(2, "user", "Write median.py", "test -s median.py")}, []int{1}, ""},
		"the whole program uses the part":        {[]*task.Step{part, step(2, "user", "Write median.py", whole, "median.py")}, nil, ""},
		"a script of the person starts it":       {[]*task.Step{part, step(2, "user", "Try it", "bash in.sh | diff - n.out")}, nil, ""},
		"the tests of the person use it":         {[]*task.Step{part, step(2, "model", "Test it", "python3 -m pytest -q test_person.py")}, nil, ""},
		"the later check names it":               {[]*task.Step{step(1, "model", "Write alone.py", "python3 alone.py | grep -qx 2", "alone.py"), step(2, "user", "Try it", "python3 alone.py | diff - n.out")}, nil, ""},
		"the whole program does not use it":      {[]*task.Step{step(1, "model", "Write alone.py", "python3 alone.py | grep -qx 2", "alone.py"), step(2, "user", "Write median.py", whole, "median.py")}, []int{1}, ""},
		"only a test of the model uses it":       {[]*task.Step{step(1, "model", "Write alone.py", "python3 alone.py | grep -qx 2", "alone.py"), step(2, "model", "Test it", "python3 -m pytest -q")}, []int{1}, ""},
		"an earlier proof says nothing of it":    {[]*task.Step{step(1, "user", "Write median.py", whole, "median.py"), changed}, []int{2}, ""},
		"what came with a rework is as it was":   {[]*task.Step{step(1, "user", "Write median.py", whole, "median.py"), added}, nil, ""},
		"the person has said yes to the test":    {[]*task.Step{step(1, "user", "Write out.txt", "grep -q ok out.txt"), accepted}, nil, ""},
		"no program was made":                    {[]*task.Step{step(1, "model", "Write out.txt", "grep -q ok out.txt", "out.txt"), step(2, "user", "Write median.py", whole, "median.py")}, nil, ""},
		"a test is no program to be proven":      {[]*task.Step{step(1, "model", "Write test_model.py", "python3 -m pytest -q test_model.py", "test_model.py"), text}, nil, ""},
		"another language, and a look at a text": {[]*task.Step{step(1, "model", "Write main.rs", "cargo run | grep -qx 2", "main.rs"), text}, []int{1}, ""},
		"another language, and it is started":    {[]*task.Step{step(1, "model", "Write main.rs", "cargo run | grep -qx 2", "main.rs"), step(2, "user", "Try it", "cargo run -- n.txt | diff - n.out")}, nil, ""},
		"nothing is the person's":                {[]*task.Step{step(1, "model", "Write median.py", median, "median.py")}, []int{1}, ""},
	} {
		t.Setenv("UNTILDONE_WITHOUT", one.off)
		if w.state.Steps = one.steps; !slices.Equal(w.onlyOwnSteps(), one.want) {
			t.Errorf("%s: steps %v, want %v", name, w.onlyOwnSteps(), one.want)
		}
	}
}
