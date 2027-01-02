package worker

import "testing"

func TestOnlyWordsThatJustDeleteNeedNoTest(t *testing.T) {
	for text, want := range map[string]bool{
		"Delete old.txt.": true, "Please delete the file old.txt": true, "delete `b/a.txt`": true, "Remove a.txt, b.txt and c.txt!": true,
		"add is wrong; delete old.txt": false, "Delete old.txt. add has to add": false, "The sum is wrong": false, "Delete the line of a.txt that is empty": false, "": false,
	} {
		if got := onlyGone(text); got != want {
			t.Errorf("%q: %v, want %v", text, got, want)
		}
	}
}
