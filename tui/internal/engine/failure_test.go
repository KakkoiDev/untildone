package engine

import (
	"strings"
	"testing"
)

// A command says which model it takes when none was chosen, and then fails for another reason. The screen showed both as the reason: "No
// steps came. No --model given: taking fake-small, the first of the server (it has: ...). Another one: --model NAME the model server keeps
// failing". The note is no reason, and it speaks of an option that nobody sees in the screen.
func TestANoteOfTheCommandIsNotTheReasonOfAFailure(t *testing.T) {
	out := "No --model given: taking fake-small, the first of the server (it has: fake-small, fake-large). Another one: --model NAME\n" +
		"the model server keeps failing: HTTP 500: {\"error\":\"Compute error\"}. Its own output may say why\n"
	got := failure(out, 3).Error()
	if strings.Contains(got, "--model") || !strings.HasPrefix(got, "the model server keeps failing: HTTP 500") {
		t.Errorf("%q", got)
	}
	if got := failure("No --model given: taking x, the first of the server (it has: x). Another one: --model NAME\n", 3).Error(); !strings.Contains(got, "exit code 3") {
		t.Errorf("a note alone is no reason either: %q", got)
	}
}
