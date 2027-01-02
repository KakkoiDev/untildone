package worker

import (
	"context"
	_ "embed"
	"encoding/json"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/KakkoiDev/untildone/internal/task"
)

// The rule unrun-lines. An example proves the lines that it runs. Four runs of one project ended with a false SUCCESS, each time over a
// message that no example ever made the program print, and three ways of asking the model for the missing case did not find it. Python
// knows it for certain: it notes each line that the checks run, and what the program could say and never said is named in the report.
//
// A program of several files mostly hands its messages back (`return`, `raise`) and prints them in one place. Those count when the task
// quotes their words (the rule returned-messages): a run ended with SUCCESS while a `return` that no check had run said the wrong thing.
//
// Only places with words in them count. What the program does silently, and what it does wrongly on a line that was run, is not seen.

//go:embed python/unrun.py
var findUnrun string

// startsPython: the check starts a program of the project with some Python, or a script that may do so.
var startsPython = regexp.MustCompile(`\bpython[\d.]*["']?\s+(?:-[a-zA-Z]+\s+)*(?:["']?[` + letter + `./-]+\.py\b|(?:pytest|unittest)\b)|\bpytest\b|\b(?:ba|z)?sh\s+["']?[` + letter + `./-]+\.sh\b`)

const unrunSeconds = 60.0 // for all checks together

// notRun are the places where the program says something and that no check has run. known is false when that cannot be said.
func (w *Worker) notRun() (places []task.Place, known bool) {
	files := keepIf(w.programs(), func(name string) bool {
		return strings.HasSuffix(name, ".py") && !strings.HasPrefix(name, "-") && name != "debug.py" && !isTest(name) && !w.space.IsProtected(name)
	})
	if ruleOff("unrun-lines") || len(files) == 0 || len(files) > mostToRead || w.cfg.Left() < 2*unrunSeconds {
		return nil, false
	}
	until, ran := time.Now().Add(unrunSeconds*time.Second), ""
	for _, s := range w.state.Steps {
		if s.Status != "done" || s.Check == "" {
			continue
		}
		left := time.Until(until).Seconds()
		if left < 1 {
			return nil, false // what the other checks run is not known
		}
		code, lines := w.space.Lines(s.Check, min(left, w.cfg.CheckTimeout))
		if code != 0 || lines == "" && startsPython.MatchString(s.Check) {
			return nil, false // it ran the program where nobody could look: with a PYTHONPATH of its own, or a Python that notes nothing
		}
		ran += lines
	}
	if ran == "" {
		return nil, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "python3", append([]string{"-I", "-S", "-W", "ignore", "-c", findUnrun}, files...)...)
	quoted := "" // the rule returned-messages: the whole task, and what the person has said since
	if !ruleOff("returned-messages") {
		quoted = w.state.Goal + "\n" + w.goalNow()
	}
	first, _ := json.Marshal(quoted)
	command.Dir, command.Stdin = w.space.Root, strings.NewReader(string(first)+"\n"+ran)
	printed, err := command.Output()
	if err != nil {
		return nil, false
	}
	for _, row := range strings.Split(strings.TrimRight(string(printed), "\n"), "\n") {
		if part := strings.SplitN(row, "\t", 3); len(part) == 3 {
			places = append(places, task.Place{File: part[0], Line: part[1], Text: part[2]})
		}
	}
	return places, true
}

// noteUnrun keeps for the report what no check has run.
func (w *Worker) noteUnrun() {
	places, known := w.notRun()
	w.state.Unrun = places
	if known {
		w.log("unrun", "places", len(places))
	}
	w.save()
}
