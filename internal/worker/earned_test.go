package worker

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
)

// A check of the model that keeps failing is dropped. What that says about the step, and what later steps are told of its files.

// wordChecks brings back the checks made of words that the model guesses (the rule honest-words took them away): they are the
// shortest way to a check of the model that nothing can pass. With a program and a proposed command the same is shown from outside,
// in the spec test of P54.
const wordChecks = "honest-words"

// neverRight is a model whose check for out.txt cannot be passed by what it writes. Its other files are as they should be.
func neverRight(_ int, q *asked) answer {
	switch {
	case strings.HasPrefix(q.system, "You plan work"):
		return answer{text: `{"file":"out.txt","contains":["never"]}`}
	case strings.HasPrefix(q.system, "You are a worker") && strings.Contains(q.last, "YOUR STEP NOW (2)"):
		return answer{text: `{"thought":"","tool":"run","command":"echo never > out.txt; echo fine > two.txt"}`}
	case strings.HasPrefix(q.system, "You are a worker"):
		return answer{text: writeOK}
	}
	return answer{text: "ok\n```"}
}

// TestADroppedCheckDoesNotMakeAStepDone: `test -s FILE` took the place of the check that failed, and the step was "done". Five
// steps in five of thirteen runs ended so, each with a file that was wrong or that nobody had proven. Now the step is given up:
// at the same moment, after the same requests, with the check that failed and what it said.
func TestADroppedCheckDoesNotMakeAStepDone(t *testing.T) {
	asked := map[string]int{}
	for _, c := range []struct{ off, status, step, from, check string }{
		{wordChecks, "finished", "settled", "model", "grep -qiF -- never out.txt"},
		{"earned-done," + wordChecks, "done", "done", "file", "test -s out.txt"},
	} {
		t.Setenv("UNTILDONE_WITHOUT", c.off)
		w, model := idle(t, []task.Item{{Text: "Write out.txt with ok"}}, neverRight)
		w.cfg.Effort, w.cfg.Versions, w.cfg.AttemptTurns = 6, 0, 2
		w.cfg.EndIn(3600) // with time left a step that was given up is taken up again (P128): this one is not, the run would get longer
		status, step := w.Run(), w.state.Steps[0]
		if status != c.status || step.Status != c.step || step.CheckFrom != c.from || step.Check != c.check {
			t.Errorf("without %q: %s, step %s, check from %s: %s", c.off, status, step.Status, step.CheckFrom, step.Check)
		}
		if c.off == wordChecks && (step.Empty || !strings.HasPrefix(step.LastCheck, "exit 1\n") || !strings.Contains(step.LastCheck, "never")) {
			t.Errorf("what is kept of the check: empty %v, %q", step.Empty, step.LastCheck)
		}
		asked[c.off] = len(model.requests)
	}
	if asked[wordChecks] != asked["earned-done,"+wordChecks] {
		t.Errorf("%d requests, and %d without the rule: the run must not get longer", asked[wordChecks], asked["earned-done,"+wordChecks])
	}
}

// TestADroppedCheckThatPassesInTheEnd: the last look runs it once more, and later work had repaired the file.
func TestADroppedCheckThatPassesInTheEnd(t *testing.T) {
	t.Setenv("UNTILDONE_WITHOUT", wordChecks+",straight-to-file") // the second step begins with a command that repairs the file of the first
	w, _ := idle(t, []task.Item{{Text: "Write out.txt with ok"}, {Text: "Write two.txt with fine", Check: "grep -q fine two.txt"}}, neverRight)
	w.cfg.Effort, w.cfg.Versions, w.cfg.AttemptTurns = 6, 0, 2
	if status, step := w.Run(), w.state.Steps[0]; status != "done" || step.Status != "done" || step.CheckFrom != "model" || step.Check != "grep -qiF -- never out.txt" {
		t.Errorf("%s, step %s, check from %s: %s", status, step.Status, step.CheckFrom, step.Check)
	}
}

// TestAFileThatCameAfterItsCheckWasDropped: the check failed because there was no file at all. Once there is one, the check is
// asked before the step is given up, and what it says is about the file as it is.
func TestAFileThatCameAfterItsCheckWasDropped(t *testing.T) {
	t.Setenv("UNTILDONE_WITHOUT", wordChecks+",straight-to-file") // the model begins with commands, so for three turns there is no file
	for wants, want := range map[string]string{"ok": "done", "never": "settled"} {
		turns := 0
		w, _ := idle(t, []task.Item{{Text: "Write out.txt with ok"}}, func(n int, q *asked) answer {
			switch {
			case strings.HasPrefix(q.system, "You plan work"):
				return answer{text: `{"file":"out.txt","contains":["` + wants + `"]}`}
			case strings.HasPrefix(q.system, "You are a worker"):
				if turns++; turns <= 3 {
					return answer{text: fmt.Sprintf(`{"thought":"","tool":"run","command":"echo %d > other.txt"}`, turns)}
				}
				return answer{text: writeOK}
			}
			return answer{text: "ok\n```"}
		})
		w.cfg.Effort, w.cfg.Versions, w.cfg.AttemptTurns = 6, 0, 2
		w.Run()
		if gaveUp := strings.Contains(strings.Join(rows(w.space.Root, "journal.jsonl"), "\n"), `"event": "settled"`); gaveUp != (want == "settled") {
			t.Errorf("%s: given up %v", wants, gaveUp)
		}
		if step := w.state.Steps[0]; step.Dropped == "" || step.Status != want || strings.Contains(step.LastCheck, "No such file") {
			t.Errorf("%s: dropped %q, step %s, the check said %q", wants, step.Dropped, step.Status, step.LastCheck)
		}
	}
}

// TestWhatMakesUpForADroppedCheck: another check of the model does, as it always did, but not for tests that failed.
func TestWhatMakesUpForADroppedCheck(t *testing.T) {
	const words, tests = "grep -q 'x minus 32' f.py", "python3 -m pytest -q -p no:cacheprovider test_f.py"
	for _, c := range []struct {
		dropped, from string
		want          bool
	}{
		{"", "file", true}, {"", "none", true}, {"", "user", true}, {"", "model", true},
		{words, "file", false}, {words, "none", false}, {words, "model", true},
		{tests, "file", false}, {tests, "none", false}, {tests, "model", false},
	} {
		if got := earned(&task.Step{Dropped: c.dropped, Check: "x", CheckFrom: c.from}); got != c.want {
			t.Errorf("dropped %q, then a check from %s: %v", c.dropped, c.from, got)
		}
	}
	if !earned(&task.Step{Dropped: tests, Check: tests, CheckFrom: "model"}) {
		t.Error("the check that was dropped passes in the end, and does not count")
	}
}

// TestOnlyAProvenFileIsSaidToBeRight: "csvjson.py passed the checks of finished steps: the mistake is not there" was said three
// times of a program that nothing had proven, and the mistake was there.
func TestOnlyAProvenFileIsSaidToBeRight(t *testing.T) {
	const there = " passed the checks of finished steps: the mistake is not there."
	const old = "a.py" + there + " Look for it in own.py.\n"
	example := sameAs("python3 a.py < x.in", "x.out")
	for _, c := range []struct {
		name  string
		steps []*task.Step
		want  string
		off   string // what was said before the rule
	}{
		{"it is there", []*task.Step{{Status: "done", Check: "test -s a.py", CheckFrom: "file"}}, "", old},
		{"it can be read as a program", []*task.Step{{Status: "done", Check: "test -s a.py && python3 -m py_compile a.py", CheckFrom: "model"}}, "", old},
		{"a word is in it", []*task.Step{{Status: "done", Check: "grep -qiF -- main a.py", CheckFrom: "model"}}, "", old},
		{"it prints what the model expects", []*task.Step{{Status: "done", Check: "python3 a.py | grep -q 7", CheckFrom: "model"}}, "", old},
		{"the user only looks at it", []*task.Step{{Status: "done", Check: "bash -n a.sh", CheckFrom: "user"}}, "", old},
		{"it was given up", []*task.Step{{Status: "settled", Check: "python3 a.py", CheckFrom: "user"}}, "", ""},
		{"the user runs it", []*task.Step{{Status: "done", Check: "python3 a.py | grep -q 7", CheckFrom: "user"}}, old, old},
		{"an example of the user", []*task.Step{{Status: "done", Check: example, CheckFrom: "model"}}, old, old},
		{"tests pass", []*task.Step{{Status: "done", Check: "python3 -m pytest -q test_a.py", CheckFrom: "model"}}, old, old},
		{"one is proven and one is not", []*task.Step{{Status: "done", Check: "python3 a.py", CheckFrom: "user"}, {Status: "done", Check: "test -s b.py", CheckFrom: "file", Creates: []string{"b.py"}}},
			"a.py" + there + "\n", "a.py, b.py" + there + " Look for it in own.py.\n"},
		{"the other one is no program", []*task.Step{{Status: "done", Check: "python3 a.py", CheckFrom: "user"}, {Status: "done", Check: "grep -q a.py README.md", CheckFrom: "user", Creates: []string{"README.md"}}},
			old, "README.md, a.py" + there + " Look for it in own.py.\n"},
		{"the other one is gone", []*task.Step{{Status: "done", Check: "python3 a.py", CheckFrom: "user"}, {Status: "done", Check: "test ! -e c.py", CheckFrom: "file", Creates: []string{"c.py"}}},
			old, "a.py, c.py" + there + " Look for it in own.py.\n"},
	} {
		w, _ := idle(t, nil, func(int, *asked) answer { return answer{} })
		fill(t, w, map[string]string{"a.py": "a", "b.py": "b", "own.py": "o", "README.md": "r"})
		c.steps[0].Creates = []string{"a.py"}
		step := &task.Step{Status: "active", Creates: []string{"own.py"}}
		w.state.Steps = append(slices.Clone(c.steps), step)
		for off, want := range map[string]string{"": c.want, "proven-only": c.off} {
			t.Setenv("UNTILDONE_WITHOUT", off)
			if got := w.known(step); got != want {
				t.Errorf("%s, without %q:\n%q, want\n%q", c.name, off, got, want)
			}
		}
	}
}

func TestACheckThatOnlyLooks(t *testing.T) {
	for check, want := range map[string]bool{
		"test -s a.py":                              true,
		"[ -s a.py ] && ! grep -q TODO a.py":        true,
		"test -s a.sh && bash -n a.sh 2>&1":         true,
		"(python3 -m py_compile a.py) && test -f b": true,
		"cat out.txt | grep -q 'a; b && $(c)'":      true,
		`grep -q "a && b" a.py; test -s b.py`:       true,
		"python3 a.py":                              false,
		"test -s a.py && python3 a.py | grep -q 1":  false,
		`test "$(python3 a.py)" = 1`:                false,
		"diff <(python3 a.py) want.txt":             false,
		"./test.sh":                                 false,
		"bash a.sh":                                 false,
		`python3 -c "import a; assert a.f() == 1"`:  false,
		"grep -q x a.py && make test":               false,
	} {
		if got := onlyLooks(check); got != want {
			t.Errorf("%s: %v", check, got)
		}
	}
}
