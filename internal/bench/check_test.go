package bench

import (
	"slices"
	"testing"
)

// What a hidden check says is the number that a measurement is judged by.
func TestAHiddenCheckFailsWhatARunWouldFail(t *testing.T) {
	c := &Case{Dir: t.TempDir(), Lines: []line{
		{N: 1, Text: "false"},
		{N: 2, Text: "true"},
		{N: 3, Text: `bash -c 'echo 42; exit 1' | grep -q 42`}, // a program that prints the answer and then fails (pipefail, as in a run)
		{N: 4, Text: `printf '42\n43\n' | grep -q 42`},
		{N: 5, Text: "exit 7"},
	}}
	if v := c.check(t.TempDir(), 60, nil); !slices.Equal(v.failed, []int{1, 3, 5}) { // every line is tried, and every one that fails is named
		t.Errorf("failed lines: %v\n%s", v.failed, v.log)
	}
}
