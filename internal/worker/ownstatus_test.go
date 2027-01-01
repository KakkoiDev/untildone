package worker

import (
	"os/exec"
	"strings"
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

// A kill in brackets, or before the end of a group, decided the check like one at the very end: a wrong server passed.
func TestAKillInBracketsDoesNotDecideACheck(t *testing.T) {
	for _, check := range []string{
		"(sleep 5 & false; kill $!)",
		"( sleep 5 & false\n kill $! 2>/dev/null\n)",
		"{ sleep 5 & false; kill $!; }",
		"true && (sleep 5 & false; kill $!; wait $! 2>/dev/null)",
		"sleep 5 & false; (kill $!)",
		"(sleep 5 & false; (kill $! 2>&1))",
	} {
		got := ownStatus(check)
		if code := exec.Command("bash", "-c", got+"\n").Run(); code == nil || strings.Contains(got, "kill") {
			t.Errorf("%q became %q: %v", check, got, code)
		}
		right := strings.Replace(check, "false", "true", 1)
		if err := exec.Command("bash", "-c", ownStatus(right)).Run(); err != nil {
			t.Errorf("%q became %q: %v", right, ownStatus(right), err)
		}
	}
}

// `test $? = 1` asks what `test $? -eq 1` asks, and so do the other ways to write it: each passed when the command before it did not run.
func TestEveryFormOfAnExitCodeLooksAtTheCommandBefore(t *testing.T) {
	for _, ask := range []string{
		"[ $? = 1 ]", `[ "$?" == 1 ]`, "test $? = 1", "test $? != 0", "[[ $? -eq 1 ]]", `[[ "$?" == "1" ]]`, "(( $? == 1 ))", "test 1 -eq $?", `[ 0 != "$?" ]`,
	} {
		for _, between := range []string{"; ", "\n"} {
			check := "false && false" + between + ask // what comes before fails with 1, so the second command never ran
			if err := exec.Command("bash", "-c", ownStatus(check)).Run(); err == nil {
				t.Errorf("%q became %q and passes", check, ownStatus(check))
			}
			right := "true && false" + between + ask
			if err := exec.Command("bash", "-c", ownStatus(right)).Run(); err != nil {
				t.Errorf("%q became %q: %v", right, ownStatus(right), err)
			}
		}
	}
}
