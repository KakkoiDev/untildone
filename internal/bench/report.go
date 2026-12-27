package bench

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
)

// Report is what a results file says. Models are never mixed.
type Report struct {
	Models  []Group      `json:"models"`
	Broken  []BrokenCase `json:"broken_cases"`
	Setup   *Setup       `json:"setup"`
	Machine []Machine    `json:"machines"`
	OldRows int          `json:"rows_of_older_cases"` // left out: the case has changed since
	CutRows int          `json:"unreadable_lines"`    // left out: cut off by a crash
	NotRun  []string     `json:"could_not_run,omitempty"`
}

type BrokenCase struct {
	Case string `json:"case"`
	Why  string `json:"why"`
}

// Group is one model.
type Group struct {
	Model     string         `json:"model"`
	Finished  Rate           `json:"finished"`
	Answered  Rate           `json:"answered"`
	Passed    Rate           `json:"passed"`
	FalseDone Rate           `json:"said_done_but_check_fails"` // of the runs that said done
	Unchecked int            `json:"of_these_with_a_warning"`   // exit 4: the report itself said that nobody had checked
	Helped    Rate           `json:"harness_stepped_in"`
	SteppedIn map[string]int `json:"stepped_in"`
	Broke     int            `json:"untildone_broke_down"` // how often the bench had to start it again
	SawCheck  int            `json:"saw_the_hidden_check"` // these do not count as passed
	Median    float64        `json:"median_seconds"`
	Longest   float64        `json:"longest_seconds"`
	Cases     []CaseResult   `json:"cases"`
	rows      []Row
}

type CaseResult struct {
	Case      string  `json:"case"`
	Hash      string  `json:"case_hash"`
	Runs      int     `json:"runs"`
	Passed    int     `json:"passed"`
	FalseDone int     `json:"said_done_but_check_fails"`
	Finished  int     `json:"finished"`
	Median    float64 `json:"median_seconds"`
}

func (r Row) good() bool { return r.Passed && !r.SawCheck }

func reportOf(rows []Row, cut int) *Report {
	rows, old := newest(rows)
	report := &Report{Models: []Group{}, Broken: []BrokenCase{}, Machine: []Machine{}, OldRows: old, CutRows: cut}
	last := map[string]Row{}
	for _, r := range rows {
		last[r.Case] = r
	}
	broken := map[string]bool{} // when the last thing known about a case is that it is broken, its earlier runs count no more
	for _, r := range rows {
		if l := last[r.Case]; l.Broken != "" && !broken[r.Case] {
			broken[r.Case] = true
			report.Broken = append(report.Broken, BrokenCase{r.Case, l.Broken})
		}
	}
	models := map[string][]Row{}
	names := []string{}
	for _, r := range rows {
		if r.Broken != "" || broken[r.Case] {
			continue
		}
		if models[r.Model] == nil {
			names = append(names, r.Model)
		}
		models[r.Model] = append(models[r.Model], r)
		if report.Setup == nil {
			setup := r.Setup
			report.Setup = &setup
		}
		if !slices.Contains(report.Machine, r.Machine) {
			report.Machine = append(report.Machine, r.Machine)
		}
	}
	for _, name := range names {
		report.Models = append(report.Models, groupOf(name, models[name]))
	}
	return report
}

func groupOf(model string, rows []Row) Group {
	g := Group{Model: model, SteppedIn: map[string]int{}, Cases: []CaseResult{}, rows: rows}
	n := struct{ finished, answered, passed, said, wrong, helped int }{}
	times, byCase, order := []float64{}, map[string][]Row{}, []string{}
	add := func(to *int, yes bool) {
		if yes {
			*to++
		}
	}
	for _, r := range rows {
		add(&n.finished, r.Finished)
		add(&n.answered, r.Answered)
		add(&n.passed, r.good())
		add(&n.said, r.SaidDone)
		add(&n.wrong, r.SaidDone && !r.Passed)
		add(&g.Unchecked, r.SaidDone && !r.Passed && r.Exit == 4)
		add(&n.helped, len(r.SteppedIn) > 0)
		add(&g.SawCheck, r.SawCheck)
		g.Broke += r.Restarts
		for what, times := range r.SteppedIn {
			g.SteppedIn[what] += times
		}
		times = append(times, r.Seconds)
		if byCase[r.Case] == nil {
			order = append(order, r.Case)
		}
		byCase[r.Case] = append(byCase[r.Case], r)
	}
	all := len(rows)
	g.Finished, g.Answered, g.Passed, g.Helped = rate(n.finished, all), rate(n.answered, all), rate(n.passed, all), rate(n.helped, all)
	g.FalseDone = rate(n.wrong, n.said)
	g.Median, g.Longest = median(times), slices.Max(times)
	for _, name := range order {
		c := CaseResult{Case: name, Hash: byCase[name][0].Hash, Runs: len(byCase[name])}
		times := []float64{}
		for _, r := range byCase[name] {
			add(&c.Passed, r.good())
			add(&c.Finished, r.Finished)
			add(&c.FalseDone, r.SaidDone && !r.Passed)
			times = append(times, r.Seconds)
		}
		c.Median = median(times)
		g.Cases = append(g.Cases, c)
	}
	return g
}

// ---- for people ----

func (r Rate) String() string {
	if r.Of == 0 {
		return "none"
	}
	return fmt.Sprintf("%-7s %4s   %s", fmt.Sprintf("%d/%d", r.N, r.Of), percent(r.Rate), r.between())
}

func (r Rate) between() string { return fmt.Sprintf("%.0f to %.0f%%", 100*r.Low, 100*r.High) }

// percent never says 0 or 100 when it is not.
func percent(p float64) string {
	n := math.Round(100 * p)
	if n == 100 && p < 1 {
		n = 99
	}
	if n == 0 && p > 0 {
		n = 1
	}
	return fmt.Sprintf("%.0f%%", n)
}

func duration(s float64) string {
	switch n := int(s + 0.5); {
	case s < 9.95:
		return fmt.Sprintf("%.1f s", s)
	case n < 60:
		return fmt.Sprintf("%d s", n)
	case n < 3600:
		return fmt.Sprintf("%d min %d s", n/60, n%60)
	default:
		return fmt.Sprintf("%d h %d min", n/3600, n%3600/60)
	}
}

func (g Group) header() string {
	return fmt.Sprintf("%s: %s, %s", g.Model, count(len(g.rows), "run", "runs"), count(len(g.Cases), "case", "cases"))
}

func (r *Report) String() string {
	out := &strings.Builder{}
	for _, g := range r.Models {
		fmt.Fprintf(out, "%s\n\n%-48sruns    rate   probably (95%%)\n", g.header(), "")
		for _, m := range []struct {
			what string
			rate Rate
		}{
			{"Finished by itself", g.Finished}, {"Every step answered", g.Answered}, {"Hidden check passed", g.Passed},
			{`Said "done", but the hidden check fails`, g.FalseDone}, {"The harness had to step in", g.Helped},
		} {
			said := strings.TrimSpace(m.rate.String())
			if m.rate.Of == 0 {
				said = `(no run said "done")`
			}
			fmt.Fprintf(out, "  %-46s%s\n", m.what, said)
		}
		fmt.Fprintf(out, "  %-46smedian %s, longest %s\n", "Time", duration(g.Median), duration(g.Longest))
		if g.Unchecked > 0 {
			fmt.Fprintf(out, "  %d of %s with \"done\" and a failing hidden check came with the warning that nobody had checked every step (exit 4)\n", g.Unchecked, count(g.FalseDone.N, "run", "runs"))
		}
		if g.Broke > 0 {
			fmt.Fprintf(out, "  WARNING: untildone itself broke down and had to be started again: %s. That is not the model's fault.\n", count(g.Broke, "time", "times"))
		}
		if g.SawCheck > 0 {
			fmt.Fprintf(out, "  WARNING: in %s the model came across the hidden check. They do not count as passed.\n", count(g.SawCheck, "run", "runs"))
		}
		if len(g.SteppedIn) > 0 {
			fmt.Fprintf(out, "\n  Why the harness stepped in, all runs together:\n")
			why := slices.Clone(kinds)
			slices.SortStableFunc(why, func(a, b struct{ event, one, more string }) int {
				return cmp.Compare(g.SteppedIn[b.event], g.SteppedIn[a.event])
			})
			for _, k := range why {
				if n := g.SteppedIn[k.event]; n > 0 {
					fmt.Fprintf(out, "  %5s\n", count(n, k.one, k.more))
				}
			}
		}
		wide := len("Case")
		for _, c := range g.Cases {
			wide = max(wide, len([]rune(c.Case)))
		}
		fmt.Fprintf(out, "\n  %-*s  passed  \"done\", but fails  median time\n", wide, "Case")
		for _, c := range g.Cases {
			fmt.Fprintf(out, "  %-*s  %-6s  %-18d  %s\n", wide, c.Case, fmt.Sprintf("%d/%d", c.Passed, c.Runs), c.FalseDone, duration(c.Median))
		}
		out.WriteString("\n")
	}
	if len(r.Models) == 0 {
		out.WriteString("No finished run yet.\n\n")
	}
	if len(r.Broken) > 0 {
		out.WriteString("Broken cases, not counted for any model:\n")
		for _, b := range r.Broken {
			fmt.Fprintf(out, "  %s: %s\n", b.Case, b.Why)
		}
		out.WriteString("\n")
	}
	if r.OldRows > 0 {
		fmt.Fprintf(out, "Left out: %s of a case that has changed since.\n", count(r.OldRows, "run", "runs"))
	}
	if r.CutRows > 0 {
		fmt.Fprintf(out, "Left out: %s that a crash had cut off.\n", count(r.CutRows, "line", "lines"))
	}
	if len(r.Models) > 0 {
		out.WriteString("\"Probably\" is about these cases only. More runs make it narrower; what it is like on other tasks, only more cases tell.\n")
		if len(r.Models) > 1 {
			out.WriteString("Which model is better? Ask `untildone bench compare`: a higher number alone does not say it.\n")
		}
		s := r.Setup
		fmt.Fprintf(out, "Setup: untildone %s (build %s), server %s, options: %s", s.Version, s.Build, s.URL, shown(s.Options))
		if s.Hours > 0 {
			fmt.Fprintf(out, ", at most %g h for a run", s.Hours)
		}
		if s.Without != "" {
			fmt.Fprintf(out, ", WITHOUT the rules %s", s.Without)
		}
		if s.Jobs > 1 {
			fmt.Fprintf(out, ", %d runs at a time", s.Jobs)
		}
		for i, m := range r.Machine {
			fmt.Fprintf(out, "%s%s, %s, %d GB", map[bool]string{true: "\nMachine: ", false: " and "}[i == 0], m.OS+"/"+m.Arch, count(m.Cores, "core", "cores"), m.Memory)
		}
		out.WriteString("\n")
	}
	return out.String()
}
