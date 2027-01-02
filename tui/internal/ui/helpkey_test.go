package ui

import (
	"strings"
	"testing"
)

// In a window of 80 columns the line of keys on the page of a task ended before "? help": on the tab Result it was "... s stop the queue
// f files …", and a newcomer who did not understand a verdict was not told how to ask. The help and the files come before what is
// for the practised.
func TestThePageOfATaskAlwaysNamesTheHelp(t *testing.T) {
	for _, goal := range []string{"counts", "recipe", "three lang", "diary"} { // at work, ended badly, ended well, waiting
		x := start(t, fakeAt(), 80, 24)
		open(goal)(x)
		for _, tab := range []string{"1", "2", "3", "4"} {
			x.press(tab)
			screen := strings.TrimRight(x.still(), "\n")
			keys := screen[strings.LastIndex(screen, "\n")+1:]
			if !strings.Contains(keys, "? help") || !strings.Contains(keys, "esc back") || !strings.Contains(keys, "f files") {
				t.Errorf("%s, tab %s: %q", goal, tab, keys)
			}
		}
	}
}
