package worker

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
)

func TestOnlyADocumentMayBeLeftUntested(t *testing.T) {
	proven := &task.Step{ID: 1, Status: "done", Check: "blood test", CheckFrom: "model"}
	made := func(check, from string, touched ...string) *task.Step {
		return &task.Step{ID: 2, Status: "done", Check: check, CheckFrom: from, Touched: touched}
	}
	for name, c := range map[string]struct {
		steps    []*task.Step
		untested int
		read     []string
	}{
		"a README":                   {[]*task.Step{proven, made("test -s README.md", "file", "README.md")}, 0, []string{"README.md"}},
		"in a folder, two of them":   {[]*task.Step{proven, made("test -s docs/readme.txt && test -s LICENSE", "file")}, 0, []string{"docs/readme.txt", "LICENSE"}},
		"nothing else was tested":    {[]*task.Step{made("test -s README.md", "file")}, 1, nil},
		"what a program can print":   {[]*task.Step{proven, made("test -s page.md", "file")}, 1, nil},
		"a result":                   {[]*task.Step{proven, made("test -s stats.txt", "file")}, 1, nil},
		"a program":                  {[]*task.Step{proven, made("test -s a.py && python3 -m py_compile a.py", "file")}, 1, nil},
		"a program was changed, too": {[]*task.Step{proven, made("test -s README.md", "file", "main.blood", "README.md")}, 1, nil},
		"a document and a result":    {[]*task.Step{proven, made("test -s README.md && test -s out.csv", "file")}, 1, nil},
		"only the word of the model": {[]*task.Step{proven, made("", "none", "README.md")}, 1, nil},
	} {
		steps, read := Untested(&task.State{Steps: c.steps})
		if len(steps) != c.untested || !slices.Equal(read, c.read) {
			t.Errorf("%s: %d untested, to read %v", name, len(steps), read)
		}
	}
}

func TestWhatWasTriedInWords(t *testing.T) {
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "roman_tests.blood"), []byte("namespace roman\n\ntest \"one\" {\n}\ntest nine {\n}\n"), 0o666)
	os.WriteFile(filepath.Join(root, "test_a.py"), []byte("class T:\n    def test_add(self):\n        pass\n"), 0o666)
	same := sameAs("blood run a.blood -- in.csv", "in.json")
	for check, want := range map[string][]string{
		same:                           {"`blood run a.blood -- in.csv` prints what is in in.json"},
		same + " && grep -q x out.txt": {"`blood run a.blood -- in.csv` prints what is in in.json", "this passes (the model thought this up): grep -q x out.txt"},
		"grep -q '^test ' roman_tests.blood && blood test":   {"the tests in roman_tests.blood pass: one, nine"},
		"python3 -m pytest -q -p no:cacheprovider test_a.py": {"the tests in test_a.py pass: test_add"},
		"grep -q '^test ' gone_tests.blood && blood test":    {"this passes (the model thought this up): grep -q '^test ' gone_tests.blood && blood test"},
		"blood run -- 1 | grep -q I && blood test":           {"this passes (the model thought this up): blood run -- 1 | grep -q I && blood test"},
	} {
		if got := Tried(root, &task.Step{Check: check, CheckFrom: "model"}); !slices.Equal(got, want) {
			t.Errorf("%s:\n%q", check, got)
		}
	}
}
