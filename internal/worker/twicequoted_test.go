package worker

import (
	"slices"
	"testing"
)

// Real: ["printf", "'%s'", "'code,name\n...'", ">", "case/products.csv"]. The quotes went into the file, and a right shop was UNPROVEN for it.
func TestQuotesAroundAWordThatIsOneAlreadyAreNotWritten(t *testing.T) {
	start := []string{"python3", "shop.py"}
	for _, c := range []struct{ words, want []string }{
		{[]string{"printf", "'%s'", "'a,b\n1,2\n'", ">", "in.csv"}, []string{"printf", "%s", "a,b\n1,2\n", ">", "in.csv"}},
		{[]string{"printf", "%s", "it's 'so'", ">", "in.txt"}, []string{"printf", "%s", "it's 'so'", ">", "in.txt"}},
		{[]string{"echo", "'a' or 'b'"}, []string{"echo", "'a' or 'b'"}},
		{[]string{"echo", "'"}, []string{"echo", "'"}},
		{[]string{"python3", "shop.py", "'a b'"}, []string{"python3", "shop.py", "'a b'"}}, // may be what is asked of the program
	} {
		if _, got := shellWords(c.words, start); !slices.Equal(got, c.want) {
			t.Errorf("%q: %q", c.words, got)
		}
	}
}
