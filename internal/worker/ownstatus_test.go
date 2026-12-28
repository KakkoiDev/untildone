package worker

import (
	"os/exec"
	"testing"
)

func TestAnExitCodeIsThatOfTheCommandBefore(t *testing.T) {
	for _, c := range []struct{ check, want string }{
		{"a | grep -q I && b -- 0; test $? -eq 1 && b -- abc; test $? -eq 1 && c", "a | grep -q I && { b -- 0; test $? -eq 1; } && { b -- abc; test $? -eq 1; } && c"},
		{"a && b; [ $? -ne 0 ]", "a && { b; [ $? -ne 0 ]; }"},
		{"a && b 'x && y; z' 2>&1; test \"$?\" -eq 2", "a && { b 'x && y; z' 2>&1; test \"$?\" -eq 2; }"},
		{"a; test $? -eq 1", "a; test $? -eq 1"},                               // nothing stands before it
		{"a && { b; test $? -eq 1; }", "a && { b; test $? -eq 1; }"},           // it is right already
		{"a && ( b; test $? -eq 1 )", "a && ( b; test $? -eq 1 )"},             //
		{"a || b; test $? -eq 1", "a || b; test $? -eq 1"},                     // what is meant cannot be told
		{"bash -c 'a && b; test $? -eq 1'", "bash -c 'a && b; test $? -eq 1'"}, //
		{"a && b; c; test $? -eq 1", "a && b; c; test $? -eq 1"},               //
		{"a && b -- 0; test ! -e old.txt", "a && b -- 0; test ! -e old.txt"},   // no exit code
	} {
		if got := ownStatus(c.check); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.check, got, c.want)
		}
	}
	// the hole itself: nothing is printed, the grep fails with 1, and that is what the test sees
	check := "true | grep -q I && false; test $? -eq 1"
	if exec.Command("bash", "-c", check).Run() != nil || exec.Command("bash", "-c", ownStatus(check)).Run() == nil {
		t.Error("the hole is not there, or not closed")
	}
}
