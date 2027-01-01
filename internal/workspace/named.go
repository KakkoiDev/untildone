package workspace

import (
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/google/shlex"

	"github.com/KakkoiDev/untildone/internal/py"
)

// The rule named-tests. A test of the user was guarded only when a word of the check was its whole name from the top of the project. So
// `cd app && python3 test_app.py`, `python3 -m test_app`, `python3 'test app.py'`, `"$PWD/test.sh"` and `for t in test_*.py` left it open:
// the model put `print(1)` in its place, and the run ended with 0.

var (
	cdTo     = py.Compile(`(?:^|[;&|(]|\bthen\b|\bdo\b)\s*(?:cd|pushd)\s+("[^"]*"|'[^']*'|(?:\\.|[^\s;&|)\\])+)`)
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
	words, globs := s.wordsOf(checks)
	return func(rel string) bool {
		return words[rel] || slices.ContainsFunc(globs, func(p string) bool { return fnmatch(rel, p) })
	}
}

// behindLinks are the files of the project that the checks mean by the name of a test that is a link, or is in a folder that is one: that name by
// the name of the file. Who writes to the link writes that file.
func (s *Space) behindLinks(checks []string) map[string]string {
	found := map[string]string{}
	words, _ := s.wordsOf(checks)
	for word := range words {
		if !filepath.IsLocal(word) || testy.Search(path.Base(word)) == nil && testStart.Search(word) == nil {
			continue
		}
		if rel, ok := s.under(realpath(s.at(word))); ok && rel != word && normal(s.at(rel)) {
			found[rel] = word
		}
	}
	return found
}

func (s *Space) wordsOf(checks []string) (words map[string]bool, globs []string) {
	words = map[string]bool{}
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
		found = append(append(found, whole...), shellWords(text)...)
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
			if to == m.Group(1) { // tests/a\ b
				to = strings.ReplaceAll(to, `\`, "")
			}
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
	return words, globs
}

// shellWords are the words of a command without their quotes, each ended where the shell ends it: shlex leaves the sign that follows at the word,
// so `python3 'test app.py'; echo` and `(python3 "test app.py")` named no file. What is in "$(...)" counts too.
func shellWords(text string) (words []string) {
	var word strings.Builder
	end := func() {
		if word.Len() > 0 {
			words = append(words, word.String())
			word.Reset()
		}
	}
	double := []bool{false} // in double quotes? One for each $( that is open
	for i := 0; i < len(text); i++ {
		in, c := &double[len(double)-1], text[i]
		switch {
		case c == '\\' && i+1 < len(text):
			i++
			word.WriteByte(text[i])
		case c == '"':
			*in = !*in
		case strings.HasPrefix(text[i:], "$("):
			end()
			double = append(double, false)
			i++
		case *in:
			word.WriteByte(c)
		case c == '\'':
			inside, _, closed := strings.Cut(text[i+1:], "'")
			if !closed {
				return words
			}
			word.WriteString(inside)
			i += len(inside) + 1
		case c == '#' && word.Len() == 0:
			line, _, _ := strings.Cut(text[i:], "\n")
			i += len(line) - 1
		case strings.IndexByte(" \t\r\n;&|()<>`", c) >= 0:
			end()
			if c == ')' && len(double) > 1 {
				double = double[:len(double)-1]
			}
		default:
			word.WriteByte(c)
		}
	}
	end()
	return words
}
