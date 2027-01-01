package bench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The hidden check may change files, and works on a copy for that. A solution that is a link was no copy: the files of the person were changed.
func TestASolutionThatIsALinkIsCopied(t *testing.T) {
	b := newBed(t)
	b.simple("a")
	b.put("cases/a/hidden-check.txt", "grep -qx right out.txt && echo spoiled > out.txt\n")
	b.put("mine/out.txt", "right\n")
	if err := os.Symlink(filepath.Join(b.dir, "mine"), filepath.Join(b.dir, "cases/a/solution")); err != nil {
		t.Fatal(err)
	}
	b.says(0, "check", "cases")
	if got := b.text("mine/out.txt"); got != "right\n" {
		t.Errorf("the file of the person is now %q", got)
	}
	b.put("mine/out.txt", "right\n")
	os.Remove(filepath.Join(b.dir, "cases/a/solution"))
	if err := os.Symlink("../../mine", filepath.Join(b.dir, "cases/a/solution")); err != nil {
		t.Fatal(err)
	}
	b.says(0, "check", "cases")
	if got := b.text("mine/out.txt"); got != "right\n" {
		t.Errorf("the file of the person is now %q", got)
	}
}

// A model makes links with the whole path, too. In the copy they led back into the folder of the run, and the hidden check changed that (P703).
func TestALinkWithTheWholePathStaysInTheCopy(t *testing.T) {
	b := newBed(t)
	b.simple("a")
	b.put("cases/a/hidden-check.txt", "grep -qx right out.txt && echo spoiled > out.txt && grep -qx spoiled real.txt\n")
	b.act = func(string, string) string { return `echo right > real.txt; ln -s "$PWD/real.txt" out.txt` }
	b.says(0, "run", "--model", "good", "--runs", "1")
	if r := b.rows(); len(r) != 1 || !r[0].Passed {
		t.Errorf("%+v", r)
	}
	if got := b.text("bench-results.runs/good--a--1/real.txt"); strings.TrimSpace(got) != "right" {
		t.Errorf("the folder of the run has %q", got)
	}
}
