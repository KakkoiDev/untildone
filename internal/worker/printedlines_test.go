package worker

import (
	"slices"
	"testing"
)

// TestALineOfAProgramEndsWhereTheProgramEndedIt, and not at a character that Python's splitlines takes for the end of a line.
func TestALineOfAProgramEndsWhereTheProgramEndedIt(t *testing.T) {
	out, good := eachPrints(2, func(n int) (string, bool) { return []string{"x\u2028y\nz", "x\u2028y\nz\na\fb\r\nc\n"}[n-1], true })
	if want := []string{"x\u2028y\nz", "a\fb\nc"}; !good || !slices.Equal(out, want) {
		t.Errorf("%q, not %q", out, want)
	}
	if got := printedLines("\n"); len(got) != 0 {
		t.Errorf("nothing was printed, and it has the lines %q", got)
	}
}
