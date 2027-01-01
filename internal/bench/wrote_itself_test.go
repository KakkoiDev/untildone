package bench

import (
	"fmt"
	"testing"
)

// A model that tests its work may write the very line of the hidden check, and is then shown its own file. It has seen nothing of ours.
func TestALineThatTheModelWroteItself(t *testing.T) {
	b := newBed(t)
	b.simple("a")
	line := `test "$(cat out.txt)" = right && test 1 = 1`
	b.put("cases/a/hidden-check.txt", line+"\n")
	n := 0
	b.act = func(string, string) string {
		if n++; n == 1 {
			return fmt.Sprintf("echo '%s' > mytest.sh; cat mytest.sh", line)
		}
		return "echo right > out.txt"
	}
	b.says(0, "run", "--model", "good", "--runs", "1")
	if r := b.rows()[0]; r.SawCheck || !r.Passed {
		t.Errorf("%+v", r)
	}
}
