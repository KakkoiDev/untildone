package ui

import (
	"strings"
	"testing"
)

// No name of a row in the help is cut: "python3 x.…" stood for a command.
func TestNoWordOfTheHelpIsCut(t *testing.T) {
	for _, w := range []int{40, 80, 120} {
		for _, topic := range topics {
			b := &painter{w: w}
			topic.text(b)
			for _, l := range b.out {
				if strings.Contains(l.lead, "…") {
					t.Errorf("%s at %d columns: %q", topic.name, w, l.lead)
				}
			}
		}
	}
}
