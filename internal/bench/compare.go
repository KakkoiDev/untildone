package bench

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Comparison is one pair of models, or one model with two setups.
type Comparison struct {
	A          Group    `json:"a"`
	B          Group    `json:"b"`
	Cases      []string `json:"cases"`
	LeftOutA   int      `json:"runs_left_out_a"` // so that both sides have the same cases as often
	LeftOutB   int      `json:"runs_left_out_b"`
	Difference Interval `json:"passed_b_minus_a"`
	Verdict    string   `json:"verdict"` // "a", "b" or "not shown"
	Differs    []string `json:"setup_differs"`
}

// Interval is a difference of two rates, with its 95 % range.
type Interval struct {
	Value float64 `json:"value"`
	Low   float64 `json:"low"`
	High  float64 `json:"high"`
}

// compare pairs what is in both files under the same name of a model; or, when each has one model, these two.
func compare(a, b *Report) ([]Comparison, error) {
	type pair struct{ a, b Group }
	pairs := []pair{}
	for _, g := range a.Models {
		if i := slices.IndexFunc(b.Models, func(o Group) bool { return o.Model == g.Model }); i >= 0 {
			pairs = append(pairs, pair{g, b.Models[i]})
		}
	}
	switch {
	case len(a.Models) == 0 || len(b.Models) == 0:
		return nil, errors.New("there is a file without a finished run")
	case len(pairs) == 0 && len(a.Models) == 1 && len(b.Models) == 1:
		pairs = append(pairs, pair{a.Models[0], b.Models[0]})
	case len(pairs) == 0:
		return nil, fmt.Errorf("no model is in both files (A: %s; B: %s). Give files with one model each, or with the same models", names(a), names(b))
	}
	out := []Comparison{}
	for _, p := range pairs {
		c, err := comparison(p.a, p.b)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

// compareInside compares the first model of a file with each of the others.
func compareInside(r *Report) (out []Comparison, err error) {
	if len(r.Models) < 2 {
		return nil, errors.New("this file has not two models in it; give a second file")
	}
	for _, g := range r.Models[1:] {
		c, err := comparison(r.Models[0], g)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

func names(r *Report) string {
	list := []string{}
	for _, g := range r.Models {
		list = append(list, g.Model)
	}
	return strings.Join(list, ", ")
}

func comparison(a, b Group) (c Comparison, err error) {
	keepA, keepB := []Row{}, []Row{}
	for _, one := range a.Cases {
		i := slices.IndexFunc(b.Cases, func(o CaseResult) bool { return o.Case == one.Case && o.Hash == one.Hash })
		if i < 0 {
			continue
		}
		n := min(one.Runs, b.Cases[i].Runs) // else a side with more runs of the easy cases would look better
		keepA, keepB = append(keepA, first(a.rows, one.Case, n)...), append(keepB, first(b.rows, one.Case, n)...)
		c.Cases = append(c.Cases, one.Case)
	}
	if len(c.Cases) == 0 {
		return c, fmt.Errorf("%s and %s have no case in common (a case that was changed between the two is another one)", a.Model, b.Model)
	}
	c.A, c.B = groupOf(a.Model, keepA), groupOf(b.Model, keepB)
	c.LeftOutA, c.LeftOutB = len(a.rows)-len(keepA), len(b.rows)-len(keepB)
	c.Differs = append([]string{}, a.rows[0].Setup.differences(b.rows[0].Setup)...)
	if a.rows[0].Machine != b.rows[0].Machine {
		c.Differs = append(c.Differs, "machine: the times cannot be compared")
	}
	d := &c.Difference
	d.Value, d.Low, d.High = difference(c.A.Passed, c.B.Passed)
	switch {
	case d.Low > 0:
		c.Verdict = "b"
	case d.High < 0:
		c.Verdict = "a"
	default:
		c.Verdict = "not shown"
	}
	return c, nil
}

func first(rows []Row, name string, n int) (out []Row) {
	for _, r := range rows {
		if r.Case == name && len(out) < n {
			out = append(out, r)
		}
	}
	return out
}

func (c Comparison) String() string {
	out := &strings.Builder{}
	fmt.Fprintf(out, "A: %s\nB: %s\n%s, %s on each side", c.A.Model, c.B.Model, count(len(c.Cases), "case", "cases"), count(len(c.A.rows), "run", "runs"))
	if c.LeftOutA+c.LeftOutB > 0 {
		fmt.Fprintf(out, " (left out, so that both have the same cases as often: %d of A, %d of B)", c.LeftOutA, c.LeftOutB)
	}
	fmt.Fprintf(out, "\n\n  %-42s%-24s%s\n", "", "A", "B")
	for _, m := range []struct {
		what string
		a, b Rate
	}{
		{"Finished by itself", c.A.Finished, c.B.Finished}, {"Every step answered", c.A.Answered, c.B.Answered}, {"Hidden check passed", c.A.Passed, c.B.Passed},
		{`Said "done", but the hidden check fails`, c.A.FalseDone, c.B.FalseDone}, {"The harness had to step in", c.A.Helped, c.B.Helped},
	} {
		fmt.Fprintf(out, "  %-42s%-24s%s\n", m.what, m.a.short(), m.b.short())
	}
	fmt.Fprintf(out, "  %-42s%-24s%s\n", "Median time", duration(c.A.Median), duration(c.B.Median))
	wide := 0
	for _, name := range c.Cases {
		wide = max(wide, len([]rune(name)))
	}
	unlike := []string{}
	for i, one := range c.A.Cases {
		if other := c.B.Cases[i]; one.Passed != other.Passed {
			unlike = append(unlike, fmt.Sprintf("  %-*s  A %d/%d, B %d/%d", wide, one.Case, one.Passed, one.Runs, other.Passed, other.Runs))
		}
	}
	if len(unlike) > 0 {
		fmt.Fprintf(out, "\nHidden check passed, where they are not the same:\n%s\n", strings.Join(unlike, "\n"))
	}
	d := c.Difference
	points := fmt.Sprintf("B passed %+.0f points, probably between %+.0f and %+.0f", 100*d.Value, 100*d.Low, 100*d.High)
	switch c.Verdict {
	case "a", "b":
		fmt.Fprintf(out, "\n%s is better on these cases: %s.\n", strings.ToUpper(c.Verdict), points)
	default:
		fmt.Fprintf(out, "\nNo winner: %s. That can be chance.\n", points)
		if d.Value != 0 {
			fmt.Fprintf(out, "If the difference is really that big, it takes about %d runs on each side to show it.\n", max(needed(c.A.Passed, c.B.Passed), len(c.A.rows)+1))
		}
	}
	if len(c.Differs) > 0 {
		fmt.Fprintf(out, "\nNot the same (A, and B):\n  %s\n", strings.Join(c.Differs, "\n  "))
	}
	return out.String()
}

func (r Rate) short() string {
	if r.Of == 0 {
		return "-"
	}
	return fmt.Sprintf("%d/%d (%s)", r.N, r.Of, r.between())
}
