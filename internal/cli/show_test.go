package cli

import (
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
)

// There is no way to provoke this from the outside: a known one would be repaired.
func TestAMistakeOfOurOwnIsExplained(t *testing.T) {
	file, err := os.Create(filepath.Join(t.TempDir(), "err"))
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stderr
	os.Stderr = file
	code := withoutTrace(func() int { panic("broken") })
	os.Stderr = old
	text, _ := os.ReadFile(file.Name())
	for _, words := range []string{"show_test.go", "not in what you did", "/issues", "What went wrong: broken\n"} {
		if !strings.Contains(string(text), words) {
			t.Errorf("%q is missing in\n%s", words, text)
		}
	}
	if code != 3 {
		t.Error(code)
	}
}

func TestAFolderThatCannotBeWritten(t *testing.T) {
	for _, code := range []syscall.Errno{syscall.EACCES, syscall.EROFS} {
		read, write, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		old := os.Stderr
		os.Stderr = write
		exit := noRoom(&fs.PathError{Op: "mkdir", Path: "/there/.untildone", Err: code})
		os.Stderr = old
		write.Close()
		said, _ := io.ReadAll(read)
		if exit != 3 || !strings.Contains(string(said), "/there/.untildone") || !strings.Contains(string(said), "--dir my-project") {
			t.Errorf("%v: exit %d, %s", code, exit, said)
		}
	}
}

// TestTheReportShowsTheCheckThatWasDropped: only a person can say whether the check was impossible or the result is wrong.
func TestTheReportShowsTheCheckThatWasDropped(t *testing.T) {
	const line = "DROPPED CHECK: it never passed"
	for _, c := range []struct {
		name string
		step task.Step
		want bool
	}{
		{"given up with it", task.Step{Status: "settled", Check: "pytest", Dropped: "pytest", LastCheck: "exit 1\nE no"}, true},
		{"done by another one", task.Step{Status: "done", Check: "grep x f", Dropped: "pytest"}, true},
		{"it passed in the end", task.Step{Status: "done", Check: "pytest", Dropped: "pytest"}, false},
		{"still worked on", task.Step{Status: "todo", Dropped: "pytest"}, false},
		{"none was dropped", task.Step{Status: "done", Check: "pytest"}, false},
	} {
		store, err := task.Open(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		store.Create("g", nil, nil, task.Config{})
		store.State.Steps = []*task.Step{&c.step}
		if text := report(store, false); strings.Contains(text, line) != c.want {
			t.Errorf("%s:\n%s", c.name, text)
		}
	}
}
