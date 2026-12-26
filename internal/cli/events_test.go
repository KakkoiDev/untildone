package cli

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Other programs read the journal by the table in SPEC.md. The tests from the outside see only the events of their own runs.
func TestEveryEventIsInTheContract(t *testing.T) {
	spec, err := os.ReadFile("../../SPEC.md")
	if err != nil {
		t.Fatal(err)
	}
	_, table, _ := strings.Cut(string(spec), "\n## 6. ")
	table, _, _ = strings.Cut(table, "\n## 7. ")
	events, count := regexp.MustCompile(`\.[lL]og\("(\w+)"`), 0
	filepath.WalkDir("..", func(path string, _ fs.DirEntry, _ error) error {
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		text, _ := os.ReadFile(path)
		for _, found := range events.FindAllStringSubmatch(string(text), -1) {
			if count++; !regexp.MustCompile("(?m)^\\| (`\\w+`, )*`" + found[1] + "`").MatchString(table) {
				t.Errorf("%s: the event %s is not in the table of SPEC.md", path, found[1])
			}
		}
		return nil
	})
	if count < 30 {
		t.Errorf("only %d events found", count)
	}
}
