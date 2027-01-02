package worker

import (
	"slices"
	"testing"
)

func TestEachRuleIsInOneGroup(t *testing.T) {
	count := map[string]int{}
	for _, g := range Groups {
		if g.Does == "" || isRule(g.Name) || g.Name == everyRule {
			t.Errorf("group %q needs a sentence and a name of its own", g.Name)
		}
		for _, rule := range g.Rules {
			count[rule]++
			if !isRule(rule) {
				t.Errorf("%s: %s is no rule", g.Name, rule)
			}
		}
	}
	for _, rule := range Rules {
		if count[rule] != 1 {
			t.Errorf("%s is in %d groups", rule, count[rule])
		}
	}
}

func isRule(name string) bool { return slices.Contains(Rules, name) }

func TestAGroupIsSwitchedAsAWhole(t *testing.T) {
	for _, c := range []struct {
		without         string
		act, one, proof bool // off: act-now, each-file (both of the group act), own-proof
	}{
		{"", false, false, false},
		{"act-now", true, false, false},
		{"act", true, true, false},
		{"all", true, true, true},
		{"all,+act", false, false, true},
		{"all,+each-file", true, false, true},
		{"act,+act-now", false, true, false},
	} {
		t.Setenv("UNTILDONE_WITHOUT", c.without)
		if got := [3]bool{ruleOff("act-now"), ruleOff("each-file"), ruleOff("own-proof")}; got != [3]bool{c.act, c.one, c.proof} {
			t.Errorf("%q: %v", c.without, got)
		}
		if _, unknown := Without(); len(unknown) > 0 {
			t.Errorf("%q: unknown %v", c.without, unknown)
		}
	}
	t.Setenv("UNTILDONE_WITHOUT", "+nothing,acts")
	if _, unknown := Without(); len(unknown) != 2 {
		t.Error(unknown)
	}
}
