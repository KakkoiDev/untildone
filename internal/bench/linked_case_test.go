package bench

import (
	"os"
	"path/filepath"
	"testing"
)

// A folder of cases may be made of links to cases that lie elsewhere. Every one of them had the same hash, that of nothing: a changed hidden check
// was the same case, its old runs counted on, and after the first run no other case was tried out.
func TestACaseThatIsALink(t *testing.T) {
	b := newBed(t)
	b.simple("a", "b")
	b.put("cases/b/hidden-check.txt", "true\n")
	if err := os.Rename(filepath.Join(b.dir, "cases"), filepath.Join(b.dir, "all")); err != nil {
		t.Fatal(err)
	}
	os.Mkdir(filepath.Join(b.dir, "cases"), 0o777)
	link := func(name string) {
		if err := os.Symlink("../all/"+name, filepath.Join(b.dir, "cases", name)); err != nil {
			t.Fatal(err)
		}
	}
	link("a")
	args := []string{"run", "cases", "--model", "good", "--runs", "1"}
	out, _ := b.says(0, args...)
	b.has(out, "Hidden check passed                           1/1")
	b.put("all/a/hidden-check.txt", "grep -qx other out.txt\n")
	out, _ = b.says(0, args...)
	b.has(out, "Hidden check passed                           0/1", "Left out: 1 run of a case that has changed since.")
	link("b")
	out, _ = b.says(1, args...)
	b.has(out, "good: 1 run, 1 case\n", "b: the hidden check passes before any work")
}
