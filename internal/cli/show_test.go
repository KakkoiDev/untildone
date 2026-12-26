package cli

import (
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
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
