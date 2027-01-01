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
