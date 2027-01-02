package worker

import "testing"

// What a program is to delete at times is no order to delete it now.
func TestAnOrderWithAConditionIsNoOrderForNow(t *testing.T) {
	for text, want := range map[string]bool{
		"add has to add. Delete old.txt.":                                                           false,
		"Write main.py when you can. Delete old.txt":                                                false,
		"Write todo.py. Remove old.txt when it is empty.":                                           true,
		"Write todo.py.\n- On exit, delete old.txt\n- Print ok":                                     true,
		"Write clean.py. Delete old.txt if --all is given.":                                         true,
		"Write clean.py. With --all delete old.txt.":                                                true,
		"Write clean.py. Delete old.txt if it is older than a day. Later: old.txt is not read here": true,
	} {
		if got := onlyAtTimes(text, "old.txt"); got != want {
			t.Errorf("%q: %v", text, got)
		}
	}
}
