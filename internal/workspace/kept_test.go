package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/KakkoiDev/untildone/internal/task"
)

// The person may write in a test while the run goes on. It is put back like a change of the model, and what stood there is kept.
func TestWhatStoodInAProtectedFileIsKept(t *testing.T) {
	s := newSpace(t, "echo old > test_a.sh")
	s.Protect([]string{"bash test_a.sh"}, nil)
	for _, text := range []string{"an hour of work", "an hour of work", "more"} { // what comes again is kept once
		bash(t, s.Root, "echo '"+text+"' > test_a.sh")
		if got := must(s.RestoreProtected()); len(got) != 1 || read(t, s.at("test_a.sh")) != "old\n" {
			t.Error(got)
		}
	}
	if got := bash(t, s.Root, "cat .untildone/set-aside/changed-*/test_a.sh"); got != "an hour of work\nmore\n" {
		t.Errorf("%q", got)
	}
}

// What the person makes or changes between two runs is not among the originals of the first.
func TestWhatThePersonChangedBetweenTwoRunsIsKept(t *testing.T) {
	s := newSpace(t, "echo 1 > a.txt; echo same > b.txt")
	run := func() { must(NewSafe(s.Root, doing(nil, task.Step{Text: "x"}))).Close() }
	kept := func() string {
		out := ""
		found, _ := filepath.Glob(s.at(".untildone/set-aside/before-*/*"))
		for _, path := range found {
			out += filepath.Base(path) + "=" + read(t, path)
		}
		return strings.ReplaceAll(out, "\n", " ")
	}
	run()
	if got := kept(); got != "" {
		t.Error("the originals are enough:", got)
	}
	bash(t, s.Root, "echo mine > a.txt; echo new > c.txt")
	run()
	run() // nothing is new: nothing more is kept
	if got := kept(); got != "a.txt=mine c.txt=new " {
		t.Error(got)
	}
	bash(t, s.Root, "echo better > c.txt")
	run()
	if got := kept(); got != "a.txt=mine c.txt=new c.txt=better " {
		t.Error(got)
	}
}

// A program can have made thousands of files. The next run begins at once, with one more folder and not one for each file, and what the
// person wrote is kept also when there is no room for all.
func TestARunBeginsAtOnceAfterThousandsOfNewFiles(t *testing.T) {
	s := newSpace(t, "echo 1 > a.txt")
	run := func() { must(NewSafe(s.Root, doing(nil, task.Step{Text: "x"}))).Close() }
	run()
	bash(t, s.Root, "mkdir out; for i in {1..1500}; do echo $i > out/$i.txt; done; echo mine > z.txt")
	if err := os.WriteFile(s.at("big"), nil, 0o666); err != nil || os.Truncate(s.at("big"), copyAll) != nil {
		t.Fatal(err)
	}
	began := time.Now()
	run()
	run()
	if took := time.Since(began); took > 2*time.Minute { // alone it takes 2 s; next to all other tests it took 59
		t.Error("two starts took", took)
	}
	folders, _ := filepath.Glob(s.at(".untildone/set-aside/before-*"))
	if len(folders) != 2 { // the big file fits only into the room of the second start
		t.Fatal(len(folders), "folders")
	}
	if read(t, folders[0]+"/z.txt") != "mine\n" || read(t, folders[0]+"/out/1500.txt") != "1500\n" {
		t.Error("not kept")
	}
}
