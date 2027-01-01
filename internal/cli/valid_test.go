package cli

import (
	"os"
	"path/filepath"
	"testing"
	"unicode/utf8"
)

func TestWhatIsPrintedIsText(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	printLine(&file, "new files: caf\xe9.txt")
	file.Close()
	if got, _ := os.ReadFile(path); !utf8.Valid(got) || string(got) != "new files: caf\uFFFD.txt\n" {
		t.Errorf("%q", got)
	}
}
