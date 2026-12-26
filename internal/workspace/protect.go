package workspace

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// frozen is a file of the check as it has to stay.
type frozen struct {
	body []byte
	mode fs.FileMode
}

var (
	testy      = py.Compile(`(^|/)(tests?|specs?|check|verify)([^/]*$|/)|(_test|_spec|\.test|\.spec)\.\w+$`, py.I)
	fileWords  = py.Compile(`[\w./-]+`)
	testRunner = py.Compile(`\b(pytest|unittest|(npm|pnpm|yarn|bun|cargo|go) (run )?test|node --test)\b`)
)

// Protect freezes the test files the checks use, and anything named by the user, so a check cannot be edited to pass.
func (s *Space) Protect(checks, patterns []string) { s.protect(checks, patterns, nil) }

// began: what the task began with; nil: not known. A test that came later is the work of the model, and perhaps not finished.
func (s *Space) protect(checks, patterns []string, began *snapshot) {
	all := strings.Join(checks, " ")
	words := map[string]bool{}
	for _, m := range fileWords.FindIter(all) {
		words[path.Clean(m.Group(0))] = true
	}
	runner := testRunner.Search(all) != nil
	for _, file := range s.Files() {
		rel := s.Rel(file)
		later := false
		if began != nil {
			_, old := began.kept[rel]
			later = !old && !began.unseen(rel)
		}
		if (words[rel] || runner) && !later && testy.Search(rel) != nil || slices.ContainsFunc(patterns, func(p string) bool { return fnmatch(rel, p) }) {
			if one, err := freeze(file); err == nil { // what cannot be read cannot be guarded, and the model cannot read it either
				s.protected[rel] = one
			}
		}
	}
}

func freeze(file string) (frozen, error) {
	info, err := os.Stat(file)
	if err != nil {
		return frozen{}, err
	}
	body, err := os.ReadFile(file)
	return frozen{body, info.Mode().Perm()}, err
}

// ProtectFrom is Protect for a worker that may not be the first: when an earlier one died, the model may have changed the files already.
// So they are kept in the folder kept, and taken from there the next time. What the task began with is in the folder original next to it.
func (s *Space) ProtectFrom(kept string, checks, patterns []string) error {
	list := filepath.Join(kept, "list.json")
	if names, ok := readNames(list); ok {
		all := map[string]frozen{}
		for _, rel := range names {
			one, err := freeze(filepath.Join(kept, "files", rel))
			if err != nil {
				ok = false
				break
			}
			all[rel] = one
		}
		if ok {
			s.protected = all
			return nil
		}
	}
	removeAll(kept)
	began, _ := readSnapshot(filepath.Join(filepath.Dir(kept), "original"))
	s.protect(checks, patterns, began)
	for _, rel := range s.Protected() {
		file, one := filepath.Join(kept, "files", rel), s.protected[rel]
		if err := os.MkdirAll(filepath.Dir(file), 0o777); err != nil {
			return err
		}
		if err := put(file, bytes.NewReader(one.body), one.mode, time.Now()); err != nil {
			return err
		}
	}
	if err := task.OpenFolder(kept); err != nil {
		return err
	}
	return writeWhole(list, []byte(namesToJSON(s.Protected()))) // written last: no list, no copy
}

func (s *Space) IsProtected(rel string) bool { _, ok := s.protected[rel]; return ok }

// Protected is the names, sorted.
func (s *Space) Protected() []string {
	names := []string{}
	for rel := range s.protected {
		names = append(names, rel)
	}
	slices.Sort(names)
	return names
}

// RestoreProtected brings back what was changed, and names it.
func (s *Space) RestoreProtected() ([]string, error) {
	changed := []string{}
	for _, rel := range s.Protected() {
		file, want := s.at(rel), s.protected[rel]
		if info, err := os.Lstat(file); err == nil && info.Mode().IsRegular() && info.Mode().Perm()&want.mode == want.mode && s.block(rel) == "" &&
			info.Size() == int64(len(want.body)) && sameAs(file, bytes.NewReader(want.body)) {
			continue
		}
		// Writing through a link would change another file.
		err := s.makeWay(rel, s.at(fmt.Sprintf(".untildone/set-aside/in-the-way-%d", time.Now().UnixNano())))
		if err == nil {
			err = put(file, bytes.NewReader(want.body), want.mode, time.Now())
		}
		if err != nil {
			return changed, err
		}
		changed = append(changed, rel)
	}
	return changed, nil
}

// fnmatch is Python's: * and ? also match a slash.
func fnmatch(name, pattern string) bool { return glob([]rune(name), []rune(pattern)) }

func glob(name, pattern []rune) bool {
	for len(pattern) > 0 {
		if pattern[0] == '*' {
			for i := 0; i <= len(name); i++ {
				if glob(name[i:], pattern[1:]) {
					return true
				}
			}
			return false
		}
		if len(name) == 0 {
			return false
		}
		size := 1
		switch pattern[0] {
		case '?':
		case '[':
			end := 1
			if end < len(pattern) && pattern[end] == '!' {
				end++
			}
			if end < len(pattern) && pattern[end] == ']' {
				end++
			}
			for end < len(pattern) && pattern[end] != ']' {
				end++
			}
			if end >= len(pattern) { // no end: a plain bracket
				if name[0] != '[' {
					return false
				}
				break
			}
			if !inSet(name[0], pattern[1:end]) {
				return false
			}
			size = end + 1
		default:
			if name[0] != pattern[0] {
				return false
			}
		}
		name, pattern = name[1:], pattern[size:]
	}
	return len(name) == 0
}

func inSet(c rune, set []rune) bool {
	not := set[0] == '!'
	if not {
		set = set[1:]
	}
	for i := 0; i < len(set); i++ {
		if i+2 < len(set) && set[i+1] == '-' {
			if set[i] <= c && c <= set[i+2] {
				return !not
			}
			i += 2
		} else if set[i] == c {
			return !not
		}
	}
	return not
}
