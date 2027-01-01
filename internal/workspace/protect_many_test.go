package workspace

import (
	"fmt"
	"os"
	"slices"
	"testing"
)

func TestATestBehindThousandsOfFilesIsProtected(t *testing.T) {
	s := New(t.TempDir(), nil, 0)
	for _, folder := range []string{"data", "tests", "zz"} {
		if err := os.Mkdir(s.at(folder), 0o777); err != nil {
			t.Fatal(err)
		}
	}
	for n := range mostFiles {
		if err := os.WriteFile(s.at(fmt.Sprintf("data/%d.txt", n)), nil, 0o666); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"tests/check.sh", "zz/mine.csv"} {
		if err := os.WriteFile(s.at(name), []byte("x"), 0o666); err != nil {
			t.Fatal(err)
		}
	}
	s.Protect([]string{"bash tests/check.sh"}, []string{"*.csv"})
	if got := s.Protected(); !slices.Equal(got, []string{"tests/check.sh", "zz/mine.csv"}) {
		t.Fatal(got)
	}
}

// Whether the task orders a file to be changed is read from each step. With 50,000 files and 100 steps it took the run 20 s to begin.
func TestOnlyTestsAreLookedForInTheSteps(t *testing.T) {
	s := newSpace(t, "mkdir tests; touch a.txt b.py tests/test_a.py tests/test_b.py")
	asked := []string{}
	s.Ordered = func(rel string) bool { asked = append(asked, rel); return rel == "tests/test_b.py" }
	s.Protect([]string{"pytest"}, []string{"a.txt"})
	if !slices.Equal(asked, []string{"tests/test_a.py", "tests/test_b.py"}) || !slices.Equal(s.Protected(), []string{"a.txt", "tests/test_a.py"}) {
		t.Errorf("asked about %v, protected %v", asked, s.Protected())
	}
}
