package worker

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/KakkoiDev/untildone/internal/task"
	"github.com/KakkoiDev/untildone/internal/workspace"
)

// P687: with no time left for them, the variations were left out without a word.
func TestVariationsThatThereWasNoTimeForAreNamed(t *testing.T) {
	root := t.TempDir()
	must(os.WriteFile(filepath.Join(root, "in.txt"), []byte("a\nb\n"), 0o666))
	store, err := task.Open(root)
	must(err)
	must(store.Create("x", nil, []string{}, task.Config{}))
	w := &Worker{store: store, state: store.State, space: workspace.New(root, nil, 30)}
	c := compared{command: "cat in.txt", answer: "in.out"}
	for name, until := range map[string]time.Time{"no time": time.Now(), "time": time.Now().Add(time.Minute)} {
		said := strings.Join(w.vary(1, "cat in.txt | diff - in.out", c, until), "\n")
		if strings.Contains(said, "no time") != (name == "no time") {
			t.Errorf("%s: %q", name, said)
		}
	}
	// and so for the runs of the example itself
	must(os.WriteFile(filepath.Join(root, "in.out"), []byte("a\nb\n"), 0o666))
	must(os.WriteFile(filepath.Join(root, "p.py"), []byte("import sys\nprint(open(sys.argv[1]).read(), end='')\n"), 0o666))
	w.cfg = &task.Config{Deadline: 1e12, CheckTimeout: 30}
	w.state.Steps = []*task.Step{{ID: 1, Status: "done", Check: "python3 p.py in.txt | diff - in.out", CheckFrom: "user"}}
	defer func(was float64) { allLooks = was }(allLooks)
	allLooks = 0
	w.finalLook()
	if said := strings.Join(w.state.Looked, "\n"); !strings.Contains(said, "no time to run the example again") || !strings.Contains(said, "not all variations") {
		t.Errorf("%q", said)
	}
}

// A program that slept for eleven seconds and then printed a typed answer was a SUCCESS: the look that finds such an answer gave it ten.
func TestASlowProgramHasTimeToShowWhetherItUsesItsInput(t *testing.T) {
	for cost, want := range map[float64]float64{0.1: 10, 11: 22, 300: 60} {
		if got := (&Worker{recheckCost: cost}).lookFor(); got != want {
			t.Errorf("a check of %v s: %v s, want %v", cost, got, want)
		}
	}
}

// One command out of a loop had no value for its variable when it ran alone, and ended with an error at once. The report of a check that took 0.3 s
// said that it "does not come to its end in 10 s". It has the value of the first turn now (inLoop); one that fails with that as well is not slow either.
func TestACommandThatFailsInTheCopyIsNotCalledSlow(t *testing.T) {
	root := t.TempDir()
	must(os.WriteFile(filepath.Join(root, "in.txt"), []byte("a\n"), 0o666))
	store, err := task.Open(root)
	must(err)
	must(store.Create("x", nil, []string{}, task.Config{}))
	w := &Worker{store: store, state: store.State, space: workspace.New(root, nil, 30)}
	for first, fails := range map[string]bool{"a": false, "b": true} {
		said := strings.Join(w.vary(1, "for c in "+first+"; do grep $c in.txt | diff - $c.out; done", compared{command: "grep $c in.txt", answer: "$c.out"}, time.Now().Add(time.Minute)), "\n")
		if strings.Contains(said, "come to its end") || strings.Contains(said, "`grep $c in.txt` ends with exit code 1") != fails || strings.Contains(said, "could not be tried") != fails {
			t.Errorf("%s: %s", first, said)
		}
	}
}

// TestACommandThatFailsByItselfIsNotCalledSlow: the command of a loop had no $c outside of it. It failed at once, and the report said that it "does
// not come to its end in 10 s". With the value of its loop it is tried; where that does not help, the report names the command and how it ended.
func TestACommandThatFailsByItselfIsNotCalledSlow(t *testing.T) {
	for first, fails := range map[string]bool{"x": false, "none": true} {
		w, _ := idle(t, nil, nil)
		putFiles(t, w, map[string]string{"up.py": "import sys\nprint(open(sys.argv[2]).read().upper() + open(sys.argv[1] + '.txt').read())\n", "in.txt": "a\n", "x.txt": "x\n", "x.out": "A\nx\n"})
		check := "for c in " + first + "; do python3 up.py $c in.txt | diff - $c.out || exit 1; done"
		until := time.Now().Add(time.Minute)
		said := strings.Join(w.vary(7, check, compared{command: "python3 up.py $c in.txt", answer: "$c.out"}, until), "\n")
		if strings.Contains(said, "`python3 up.py $c in.txt` ends with exit code 1") != fails || strings.Contains(said, "come to its end") || fails && strings.Count(said, "Step 7: ") != 1 {
			t.Errorf("%s: %q", first, said)
		}
	}
}

// The program of a check in a loop (for n in 1 4; do python3 p.py data $n | diff - $n.out || exit 1; done) was run alone: without its $n it ended
// at once with an error. The report said that it does not come to its end in 10 s.
func TestAProgramThatEndsWithAnErrorInTheCopyIsNotCalledSlow(t *testing.T) {
	root := t.TempDir()
	must(os.WriteFile(filepath.Join(root, "in.txt"), []byte("a\nb\n"), 0o666))
	store, err := task.Open(root)
	must(err)
	must(store.Create("x", nil, []string{}, task.Config{}))
	w := &Worker{store: store, state: store.State, space: workspace.New(root, nil, 30), cfg: &task.Config{Deadline: 1e12, CheckTimeout: 1}}
	for command, want := range map[string]string{"cat in.txt none$n": "ends with exit code 1", "sleep 30 < in.txt": "does not come to its end"} {
		said := strings.Join(w.vary(1, "for n in 1; do "+command+" | diff - in.out; done", compared{command: command, answer: "in.out"}, time.Now().Add(time.Minute)), "\n")
		if !strings.Contains(said, want) || !strings.Contains(said, "could not be tried on other input") {
			t.Errorf("%s: %q", command, said)
		}
	}
}

// The runs of the example took all the 90 seconds of the look, so a program of 14 seconds was not tried on any other input: one with a typed answer was a
// SUCCESS, and the same one without its sleep UNPROVEN. That it was not looked at said nothing against it.
func TestTheRunsOfTheExampleLeaveTimeForOtherInput(t *testing.T) {
	defer func(was float64) { allLooks = was }(allLooks)
	allLooks = 1
	for name, prints := range map[string]string{"typed": "open(sys.argv[1]).read(); print('a\\nb')", "right": "print(open(sys.argv[1]).read(), end='')"} {
		root := t.TempDir()
		for file, text := range map[string]string{"in.txt": "a\nb\n", "in.out": "a\nb\n", "p.py": "import sys, time\ntime.sleep(0.4)\n" + prints + "\n"} {
			must(os.WriteFile(filepath.Join(root, file), []byte(text), 0o666))
		}
		store, err := task.Open(root)
		must(err)
		must(store.Create("It prints the lines.", nil, []string{}, task.Config{}))
		w := &Worker{store: store, state: store.State, space: workspace.New(root, nil, 30), cfg: &task.Config{Deadline: 1e12, CheckTimeout: 30}}
		w.state.Steps = []*task.Step{{ID: 1, Status: "done", Check: "python3 p.py in.txt | diff - in.out", CheckFrom: "user"}}
		w.finalLook()
		if same := len(w.state.SameAlways) > 0; same != (name == "typed") {
			t.Errorf("%s: %v %q", name, w.state.SameAlways, w.state.Looked)
		}
	}
}
