package worker

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// The rule rules-go-on. A round of the look at the rules takes up to 20 minutes, and what it had found was written down at its end. In a night in
// which the machine was switched off now and then the round began again each time: two mistakes that had been found and judged were forgotten, and
// after the second time the rules counted as not tried. So each rule that had its turn is written down at once, and the next worker goes on behind it.

// round is how far a round is. It counts only for the same program and the same rules.
type round struct {
	path, program string
	rules         []string
	checks, told  []string
	broken        map[string]bool
	known         map[string]bool // rules that were judged by a case, by the name that the report has for them
	waiting       []caseLater
	tried         int // rules that had their turn
	judged        int // of the cases in waiting
	places        bool
	done, seen    int // how often something was written down, now and when the last worker began
}

func (w *Worker) roundPath() string { return filepath.Join(w.store.Dir, "rules.json") }

// goneOn is the round that a killed worker left, or a new one.
func (w *Worker) goneOn(rules []string) *round {
	var programs []any // without the scripts of the cases, which come along with the round
	for _, name := range w.programs() {
		if !caseFile.MatchString(filepath.Base(name)) {
			text, _ := readStrict(under(w.space.Root, name))
			programs = append(programs, name, text)
		}
	}
	r := &round{program: digest(programs...), rules: rules, broken: map[string]bool{}, known: map[string]bool{}}
	if w.store == nil || ruleOff("rules-go-on") {
		return r
	}
	r.path = w.roundPath()
	old := task.ReadObject(r.path)
	w.untried, w.doubted, w.unclear, w.unjudged = nil, nil, nil, nil
	if w.state.RulesBegan == 0 || old.String("program") != r.program || !slices.Equal(stringsOf(old.Get("rules")), rules) {
		return r
	}
	checks, told := stringsOf(old.Get("checks")), stringsOf(old.Get("told"))
	// The cases that stood come with their files: a new worker takes away what no check uses, for the look may not come again (forgetCases).
	files, _ := old.Get("files").(*py.Object)
	names := filesOf(checks)
	for _, name := range names {
		if now, there := asItIs(under(w.space.Root, name)); files == nil || !slices.Contains(files.Keys(), name) || w.exists(name) && !(there && now == files.String(name)) {
			return r
		}
	}
	for _, name := range names {
		if os.WriteFile(under(w.space.Root, name), []byte(files.String(name)), 0o666) != nil {
			return r
		}
	}
	number := func(key string) int { n, _ := old.Get(key).(int64); return int(n) }
	places, _ := old.Get("places").(bool)
	r.checks, r.told, r.places = checks, told, places
	r.tried, r.judged, r.done, r.seen = min(number("tried"), len(rules)), number("judged"), number("done"), number("seen")
	for _, rule := range stringsOf(old.Get("broken")) {
		r.broken[rule] = true
	}
	for _, rule := range stringsOf(old.Get("known")) {
		r.known[rule] = true
	}
	w.untried, w.doubted = stringsOf(old.Get("untried")), stringsOf(old.Get("doubted"))
	w.unclear, w.unjudged = stringsOf(old.Get("open")), stringsOf(old.Get("unjudged"))
	rows, _ := old.Get("waiting").([]any)
	for _, one := range rows {
		row, _ := one.(*py.Object)
		if found, ok := row.Get("found").(*py.Object); ok {
			spare, _ := row.Get("spare").(int64)
			r.waiting = append(r.waiting, caseLater{row.String("rule"), found, int(spare)})
		}
	}
	r.judged = min(r.judged, len(r.waiting))
	return r
}

// filesOf are the scripts of the cases in these checks, and what each must print.
func filesOf(checks []string) (names []string) {
	for _, script := range unique(ruleCase.FindAllString(strings.Join(checks, " "), -1)) {
		names = append(names, script, strings.TrimSuffix(script, ".sh")+".out")
	}
	return names
}

// asItIs is readStrict with each carriage return where it was: a case may be about one.
func asItIs(path string) (string, bool) {
	if !isFile(path) {
		return "", false
	}
	raw, err := os.ReadFile(path)
	return string(raw), err == nil && utf8.Valid(raw)
}

// farther says whether the worker before this one got farther than the one before that, and remembers how far that was.
func (r *round) farther() bool {
	more := r.done > r.seen
	r.seen = r.done
	return more
}

// keep writes the round down. When the disk has no room, the next worker begins where it was written down last.
func (w *Worker) keepRound(r *round) {
	if r.path == "" {
		return
	}
	var broken []string
	for _, rule := range r.rules {
		if r.broken[rule] {
			broken = append(broken, rule)
		}
	}
	var known []string
	for rule, is := range r.known {
		if is {
			known = append(known, rule)
		}
	}
	slices.Sort(known)
	files := py.NewObject()
	for _, name := range filesOf(r.checks) {
		if text, good := asItIs(under(w.space.Root, name)); good {
			files.Set(name, text)
		}
	}
	waiting := []any{}
	for _, c := range r.waiting {
		waiting = append(waiting, py.NewObject("rule", c.rule, "found", c.found, "spare", c.spare))
	}
	list := func(of []string) []string { return append([]string{}, of...) }
	_ = task.WriteJSON(r.path, py.NewObject("program", r.program, "rules", list(r.rules), "checks", list(r.checks), "files", files, "told", list(r.told), "broken", list(broken), "known", list(known),
		"untried", list(w.untried), "doubted", list(w.doubted), "open", list(w.unclear), "unjudged", list(w.unjudged), "waiting", waiting, "tried", r.tried, "judged", r.judged, "places", r.places, "done", r.done, "seen", r.seen))
}

// further writes down that something had its turn. Not when the time is over: then it was perhaps cut off.
func (w *Worker) further(r *round) {
	if !w.cfg.Over(0) {
		r.done++
		w.keepRound(r)
	}
}

func (w *Worker) endRound(r *round) {
	if r.path != "" {
		os.Remove(r.path)
	}
}

// RoundSoFar is how often something was written down in the round of the look at the rules that a killed run has left in this folder of records.
func RoundSoFar(records string) int {
	done, _ := task.ReadObject(filepath.Join(records, "rules.json")).Get("done").(int64)
	return int(done)
}
