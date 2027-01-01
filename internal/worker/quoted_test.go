package worker

import (
	"slices"
	"testing"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// The name of a file of the person may have a sign of a shell: between quotes it joins no second command, and the answer stays guarded.
func TestAnExampleWithASignInAFileName(t *testing.T) {
	for _, name := range []string{"Q&A.txt", "a;b.txt", "set{1}.txt", "a|b.txt", "bob's.txt", "bob's & co.txt"} {
		command := "python3 sum.py " + py.Quote(name)
		for _, answer := range []string{"examples/step1-1.out", name} {
			check, known := Compare(command, answer)
			if !known {
				t.Errorf("%s with %s is not known as a comparison: %s", command, answer, check)
				continue
			}
			if got := answersIn(check); !slices.Equal(got, []string{answer}) {
				t.Errorf("the answers of %s are %q, not %q", check, got, answer)
			}
		}
		check, _ := Compare(command, "examples/step1-1.out")
		if got := Examples([]task.Item{{Text: "Write sum.py", Check: check}}); !slices.Equal(got, []string{"examples/step1-1.out"}) {
			t.Errorf("the examples of %s are %q", check, got)
		}
	}
	for _, command := range []string{"python3 sum.py x & rm y", "python3 sum.py 'x' ; rm y", `python3 sum.py "x" | cat`, "python3 sum.py 'x"} {
		if _, known := Compare(command, "x.out"); known {
			t.Errorf("%s is not one command", command)
		}
	}
}
