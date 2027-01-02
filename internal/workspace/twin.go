package workspace

import (
	"cmp"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
)

const (
	twinFiles = 1000
	twinBytes = 50_000_000
)

// Twin copies the project to another folder, to try something there that must not happen to the files of the user.
func (s *Space) Twin(where string) (*Space, error) {
	if err := RemoveAll(where); err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	if s.TooManyToCopy() {
		return nil, errors.New("too many files")
	}
	files := s.FilesN(twinFiles)
	if err := os.MkdirAll(where, 0o777); err != nil {
		return nil, err
	}
	twin := New(where, s.Prefix, s.Timeout)
	twin.Named, twin.NoVenv, twin.OwnCat, twin.OwnSed, twin.OwnWords, twin.OldNot, twin.home = s.Named, s.NoVenv, s.OwnCat, s.OwnSed, s.OwnWords, s.OldNot, cmp.Or(s.home, s.Root)
	twin.Confine, twin.NoReason = s.Confine, s.NoReason
	twin.Beat, twin.Running, twin.OnChild, twin.Left = s.Beat, s.Running, s.OnChild, s.Left
	for _, folder := range s.Folders() {
		if err := os.MkdirAll(twin.at(folder), 0o777); err != nil {
			return nil, err
		}
	}
	total := int64(0)
	for _, path := range files {
		info, err := os.Stat(path)
		if err != nil {
			return nil, err
		}
		if total += info.Size(); total > twinBytes {
			return nil, errors.New("too large")
		}
		if err := copy2(path, twin.at(s.Rel(path))); err != nil {
			return nil, err
		}
		if text, err := os.ReadFile(twin.at(s.Rel(path))); err != nil || s.Leads(string(text)) {
			return nil, errors.New("a file here leads back to the project")
		}
	}
	return twin, nil
}

// TooManyToCopy: there is no Twin of this project.
func (s *Space) TooManyToCopy() bool { return len(s.FilesN(twinFiles+1)) > twinFiles }

// Leads: does this text name the project by a full path, or by one like ~/project? What does so works on the real files, also from a copy.
func (s *Space) Leads(text string) bool {
	const before, after = `(^|[^\w./-])`, `($|[^\w.-])`
	root, name := py.Literal(s.Root), py.Literal(filepath.Base(s.Root))
	return regexp.MustCompile(before+root+after).MatchString(text) || regexp.MustCompile(before+`[~$/][^\s:;]*/`+name+after).MatchString(text)
}

// LinksOut are the links that `cp -R` leaves as links, and that lead out of the copy: to a place outside of the project, or by a full path back into
// it. Not those to more than a twin may hold, to nothing, or below a name with a dot in front.
func (s *Space) LinksOut() (names []string) {
	for _, folder := range append([]string{"."}, s.Folders()...) {
		entries, _ := os.ReadDir(s.at(folder))
		for _, e := range entries {
			name := filepath.Join(folder, e.Name())
			if e.Type()&fs.ModeSymlink == 0 || strings.HasPrefix(name, ".") || skip[e.Name()] {
				continue
			}
			to, _ := os.Readlink(s.at(name))
			real := realpath(s.at(name))
			if _, inside := s.under(real); (filepath.IsAbs(to) || !inside) && small(real) {
				names = append(names, name)
			}
		}
	}
	return names
}

func small(path string) bool {
	files, room := 0, int64(twinBytes)
	return filepath.WalkDir(path, func(_ string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		if files++; e.Type().IsRegular() {
			room -= info.Size()
		} else if !e.IsDir() && e.Type()&fs.ModeSymlink == 0 {
			return errors.New("a pipe or a socket")
		}
		if room < 0 || files > twinFiles {
			return errors.New("too large")
		}
		return nil
	}) == nil
}

// Holds: is this a file in here, and no link?
func (s *Space) Holds(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode().IsRegular() && realpath(path) == filepath.Join(realpath(s.Root), s.Rel(path))
}

// Same says whether two files have the same content.
func Same(a, b string) bool { return same(a, b) }
