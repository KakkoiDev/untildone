package worker

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"time"
)

// wantsTyping: the task itself speaks of what comes from the person at the keyboard, or from a pipe.
var wantsTyping = regexp.MustCompile(`(?i)\bstdin\b|standard input|keyboard|interactive|\btyped\b|\b(?:user|person|people|somebody|someone|who) types?\b|\bprompts?\b|asks (?:the|a) (?:user|person)`)

// waitsForTyping is a check that also fails when it only passes after the standard input has ended.
//
// A check runs with a closed standard input. A 40B model wrote a program that first read all of sys.stdin and then its file: right in every
// check, a SUCCESS, and in the terminal of a person it stands still for ever. Here the standard input is open and silent, and ends
// later than the program should.
func waitsForTyping(check string, seconds int) string {
	return fmt.Sprintf("exec < <(sleep %d); SECONDS=0; ( %s\n) && { [ $SECONDS -lt %d ] || { echo 'right, but only after its standard input had ended: in a terminal it stands still "+
		"until somebody types something'; false; }; }", seconds+1, check, seconds)
}

// asksForTerminal: a program that looks whether its standard input is a terminal reads what is piped into it and nothing else. The open pipe of
// this look is no terminal, so it says nothing about such a program.
var asksForTerminal = regexp.MustCompile(`\bisatty\b|\bisTTY\b|\[\[? -t 0 `)

func (w *Worker) knowsTerminals() bool {
	return slices.ContainsFunc(w.programs(), func(name string) bool {
		text, _ := readStrict(under(w.space.Root, name))
		return asksForTerminal.MatchString(text)
	})
}

// handsFree tries every finished program that was compared with an example once more, with an open and silent standard input (the rule
// hands-free). It adds a step for the first one that waits for it.
func (w *Worker) handsFree() bool {
	if ruleOff("hands-free") || wantsTyping.MatchString(w.state.Goal) || w.knowsTerminals() {
		return false
	}
	last := 0
	for _, s := range w.state.Steps {
		last = max(last, s.ID)
		if s.Waits { // looked at already
			return false
		}
	}
	for _, s := range slices.Clone(w.state.Steps) {
		if s.Status != "done" || len(comparedIn(s)) == 0 || wantsTyping.MatchString(s.Text) || w.cfg.Left() < allLooks {
			continue
		}
		started := time.Now()
		if code, _ := w.space.Prove(s.Check, w.cfg.CheckTimeout, false); code != 0 {
			continue
		}
		pause := max(5, int(math.Ceil(5*time.Since(started).Seconds())))
		check := waitsForTyping(s.Check, pause)
		waits := true
		for range 2 { // a busy machine is slow once
			code, _ := w.space.Prove(check, w.cfg.CheckTimeout, false)
			waits = waits && code != 0
		}
		w.log("hands_free", "step", s.ID, "waits", waits)
		if !waits {
			continue
		}
		w.store.AddStep(last+1, fmt.Sprintf("The program of step %d waits for its standard input, which the task does not speak of: in a terminal it stands still. "+
			"Find where it reads the standard input and take that out; everything else stays as it is.", s.ID), check, "model")
		added := w.state.Steps[len(w.state.Steps)-1]
		added.Added, added.Waits, added.Creates = true, true, slices.Clone(s.Creates)
		w.save()
		return true
	}
	return false
}
