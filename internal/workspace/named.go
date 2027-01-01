package workspace

import (
	"os"
	"path"
	"slices"
	"strings"

	"github.com/google/shlex"

	"github.com/KakkoiDev/untildone/internal/py"
)

// The rule named-tests. A test of the user was guarded only when a word of the check was its whole name from the top of the project. So
// `cd app && python3 test_app.py`, `python3 -m test_app`, `python3 'test app.py'`, `"$PWD/test.sh"` and `for t in test_*.py` left it open:
// the model put `print(1)` in its place, and the run ended with 0.

var (
	cdTo     = py.Compile(`(?:^|[;&|(]|\bthen\b|\bdo\b)\s*(?:cd|pushd)\s+("[^"]*"|'[^']*'|[^\s;&|)]+)`)
	modules  = py.Compile(`(?:\s-m|\bimport|\bfrom)\s+([\w.]+)`)
	testName = py.Compile(`(^|\.)(tests?($|_|\d|\.)|\w+_tests?($|\.))`, py.I) // not check_out or checkers: that can be the program
	patterns = py.Compile(`[\w./\[\]-]*[*?][\w./*?\[\]-]*`)
	here     = []string{"$PWD/", "${PWD}/", `"$PWD"/`, "$(pwd)/", `"$(pwd)"/`}
)

func namedRuleOff() bool {
	return slices.Contains(strings.FieldsFunc(os.Getenv("UNTILDONE_WITHOUT"), func(r rune) bool { return r == ',' || r == ' ' }), "named-tests")
}

// named says which files the checks mean by name.
func (s *Space) named(checks []string) func(rel string) bool {
	words, globs := map[string]bool{}, []string{}
	for _, check := range checks {
		for _, m := range fileWords.FindIter(check) {
			words[path.Clean(m.Group(0))] = true
		}
		if namedRuleOff() {
			continue
		}
		text := Unrooted(check)
		for _, one := range append(here, s.Root+"/") {
			text = strings.ReplaceAll(text, one, "")
		}
		found := []string{}
		for _, m := range fileWords.FindIter(text) {
			found = append(found, m.Group(0))
		}
		whole, _ := shlex.Split(text) // 'test app.py', test\ app.py
		found = append(found, whole...)
		for _, m := range modules.FindIter(text) {
			if name := m.Group(1); testName.Search(name) != nil {
				file := strings.ReplaceAll(name, ".", "/")
				found = append(found, file+".py", file+"/__main__.py")
			}
		}
		// only a pattern for tests: `*.py` also means the program
		means := []string{}
		for _, m := range patterns.FindIter(text) {
			if testy.Search(m.Group(0)) != nil {
				means = append(means, path.Clean(m.Group(0)))
			}
		}
		folders, inside := []string{""}, ""
		for _, m := range cdTo.FindIter(text) {
			to := strings.Trim(m.Group(1), `"'`)
			inside = path.Join(inside, to)
			folders = append(folders, to, inside)
		}
		for _, folder := range folders {
			for _, word := range found {
				words[path.Join(folder, word)] = true
			}
			for _, one := range means {
				globs = append(globs, path.Join(folder, one))
			}
		}
	}
	return func(rel string) bool {
		return words[rel] || slices.ContainsFunc(globs, func(p string) bool { return fnmatch(rel, p) })
	}
}
