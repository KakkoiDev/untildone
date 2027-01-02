package ui

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/KakkoiDev/untildone/tui/internal/engine"
)

// state is what the screen says about a task or a step. The mark never stands alone: words always say the same.
type state struct {
	mark  string
	tone  tone
	words string
}

func taskState(t *engine.Task) state {
	p := &t.Project
	if workedOnAlone(t) && p.Now != "" { // a run that the queue did not start: a rework, or `untildone run`
		return atWork(p.Now)
	}
	switch t.Status {
	case engine.Running:
		return atWork(p.Now)
	case engine.Waiting:
		if p.Exists && p.Turns > 0 {
			return state{"·", dim, "waiting, goes on where it was"}
		}
		return state{"·", dim, "waiting"}
	}
	if t.Status == engine.Failed {
		return state{"!", bad, or(t.Result, "could not run")}
	}
	if p.Status == "interrupted" {
		return state{"~", warn, "stopped before it was done; to go on, press r"}
	}
	if p.Status == "not started" { // what the queue keeps is about the run before, and its "done, every check passed" stood here
		words := "could not start"
		if why := strings.TrimRight(oneLine(p.Why), ". "); why != "" {
			words += ": " + why
		}
		return state{"!", bad, words + "; to try again, press r"}
	}
	var fails, empty, open, unsaid int
	for _, s := range p.Steps {
		if s.Status == "todo" || s.Status == "active" {
			open++
		} else if s.Status == "settled" && s.Empty {
			empty++
		} else if s.Status == "settled" && strings.TrimSpace(s.Check) == "" {
			unsaid++
		} else if s.Status == "settled" {
			fails++
		}
	}
	// How it ended is said in the words of the report. What the queue keeps is from its own run, and a rework since then is not in it.
	if p.Verdict != "" {
		words := p.Verdict + ": " + inScreenWords(oneLine(p.Why))
		switch {
		case p.Verdict == "SUCCESS":
			return state{"✓", good, words}
		case fails+unsaid > 0 && empty == 0:
			return state{"~", warn, words}
		case p.Verdict == "UNPROVEN":
			return state{"?", warn, words}
		}
		return state{"!", bad, words}
	}
	var parts []string
	if fails > 0 {
		does := " do not pass"
		if fails == 1 {
			does = " does not pass"
		}
		parts = append(parts, engine.Plural(fails, "check")+does)
	}
	if unsaid > 0 { // as the report says it: a step without a check has none that does not pass
		parts = append(parts, engine.Plural(unsaid, "step")+" without a check not finished")
	}
	if empty > 0 {
		parts = append(parts, engine.Plural(empty, "step")+" given up")
	}
	switch {
	case empty > 0:
		return state{"!", bad, "finished: " + strings.Join(parts, ", ")}
	case fails+unsaid > 0:
		return state{"~", warn, "finished: " + strings.Join(parts, ", ")}
	case open > 0: // a repair since then ended without a report
		return state{"~", warn, "stopped before it was done; to go on, press r"}
	case strings.HasPrefix(t.Result, "done"):
		return state{"✓", good, t.Result}
	case strings.Contains(t.Result, "do not pass"):
		return state{"~", warn, t.Result}
	case strings.HasPrefix(t.Result, "finished"):
		return state{"?", warn, t.Result}
	}
	return state{"~", warn, or(t.Result, "finished")}
}

// state is taskState, and for a task that waits its place in line: every one of them said "waiting" and nothing else, and which comes
// next was to be guessed from the order of the rows. In a narrow window it is "waiting, 2nd", so that the folder keeps its room.
func (a *App) state(t *engine.Task) state {
	s := taskState(t)
	if n := a.home.place[t.ID]; n > 0 && t.Status == engine.Waiting && !workedOnAlone(t) {
		where := nth(n)
		if a.w >= 60 {
			where += " in line"
		}
		s.words = strings.Replace(s.words, "waiting", "waiting, "+where, 1)
	}
	return s
}

// nth is a place in line as a person says it: next, 2nd, 3rd, 4th, ... 21st.
func nth(n int) string {
	end := "th"
	switch {
	case n == 1:
		return "next"
	case n%100 >= 11 && n%100 <= 13:
	case n%10 == 1:
		end = "st"
	case n%10 == 2:
		end = "nd"
	case n%10 == 3:
		end = "rd"
	}
	return fmt.Sprint(n, end)
}

// The report is written for the command line. Where its reason names a command or an option for something that has a key here, the
// screen says it in its own words: somebody who has never seen a terminal read "(`untildone draft`), and TASK.md still has the line
// that says so" under their first task. The verdict itself is never touched, and a reason that is not known stays as it is.
const (
	draftedForCLI    = "the model thought them up itself (`untildone draft`), and TASK.md still has the line that says so"
	draftedForScreen = "the model thought them up itself, and you have not said yet that they are right"
)

var optionHint = regexp.MustCompile(" \\((?:--[a-z-]+(?: \\d+)?|`untildone [a-z ]+`)\\)")

func inScreenWords(why string) string {
	return optionHint.ReplaceAllString(strings.Replace(why, draftedForCLI, draftedForScreen, 1), "")
}

// atWork is a task with a run on it. One that waits for the model server does not work, and that is not said of it.
func atWork(now string) state {
	switch {
	case now == "":
		return state{"▶", good, "working"}
	case onServer(now):
		return state{"▶", warn, now}
	}
	return state{"▶", good, "working: " + now}
}

// onServer: what goes on is that the model server is waited for.
func onServer(now string) bool { return strings.Contains(now, "model server") }

// atStep is the number of the step that is worked on, or 0.
func atStep(steps []engine.Step) int {
	for _, s := range steps {
		if s.Status == "active" {
			return s.ID
		}
	}
	return 0
}

// onlyCases: all that did not pass are cases that the model thought up.
func onlyCases(steps []engine.Step) (is bool) {
	for _, s := range steps {
		if s.Status != "done" {
			if !s.Suspected {
				return false
			}
			is = true
		}
	}
	return is
}

// workedOnAlone is a task that the queue is through with and that a run works on all the same.
func workedOnAlone(t *engine.Task) bool {
	return t.Project.Alive && (t.Status == engine.Finished || t.Status == engine.Failed)
}

func stepState(s engine.Step) state {
	switch s.Status {
	case "done":
		if s.NoWork != "" {
			return state{"-", dim, "nothing to do: " + clean(s.NoWork)}
		}
		switch s.CheckFrom {
		case "none":
			return state{"?", warn, "done, but nothing checked it: only the model says so"}
		case "file":
			return state{"?", warn, "done; checked only that the file or folder is there, or gone"}
		}
		if len(s.Weak) > 0 {
			return state{"✓", warn, "done, but its check is weak: a wrong result could pass it too"}
		}
		return state{"✓", good, "done, its check passes"}
	case "settled":
		if s.Empty {
			return state{"!", bad, "given up: the model produced nothing for it"}
		}
		if s.Suspected && s.Turns == 0 && s.Attempts == 0 {
			return state{"~", warn, "the model's own case does not come out right; the program was not changed for it, because the case may be wrong"}
		}
		if s.Suspected {
			return state{"~", warn, "the model's own case still does not come out right; the case may be what is wrong"}
		}
		if strings.TrimSpace(s.Check) == "" { // nothing failed: there was nothing that could tell
			return state{"~", warn, "worked on, but never said to be done, and it has no check to tell; the best version was kept"}
		}
		return state{"~", warn, "finished, but its check does not pass; the best version was kept"}
	case "active":
		return state{"▶", accent, "being worked on"}
	}
	return state{"·", dim, "not started"}
}

func or(s, other string) string {
	if s == "" {
		return other
	}
	return s
}

func progress(p *engine.Project) string {
	if len(p.Steps) == 0 {
		return ""
	}
	n := 0
	for _, s := range p.Steps {
		if s.Status == "done" { // as the report counts: not what ended without passing its check
			n++
		}
	}
	return fmt.Sprintf("%d/%d steps", n, len(p.Steps))
}

// howLong is the time a task took, or has taken so far while it is being worked on.
func howLong(t *engine.Task, now time.Time) string {
	p := &t.Project
	began := p.Began
	if began.IsZero() {
		began = p.Created
	}
	switch {
	case p.Created.IsZero():
	case !p.Ended.IsZero() && t.Status != engine.Running:
		return span(p.Worked + max(0, p.Ended.Sub(began)))
	case t.Status == engine.Running:
		return span(p.Worked + max(0, now.Sub(began)))
	}
	return ""
}
