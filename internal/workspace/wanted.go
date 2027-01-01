package workspace

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

var pathWords = py.Compile(`(?<![\w./-])[\w./-]*/[\w./-]*`)

// LookAt is told the text and the check of every step. dist/, build/ and the like are left out of the work, but not what a step
// names there: dist/app.js, or all of dist/.
func (s *Space) LookAt(texts []string) {
	for _, m := range pathWords.FindIter(strings.Join(texts, " ")) {
		word := path.Clean(m.Group(0))
		names := parts(word)
		left := slices.ContainsFunc(names, func(name string) bool { return skip[name] })
		if left && !strings.HasPrefix(word, "/") && !slices.ContainsFunc(names, func(name string) bool { return name == ".git" || name == ".untildone" || name == ".." }) && !slices.Contains(s.wanted, word) {
			s.wanted = append(s.wanted, word)
			slices.Sort(s.wanted)
		}
	}
}

// inWanted are the files and folders there, absolute.
func (s *Space) inWanted(limit int) (files, folders []string) {
	var enter func(at string)
	enter = func(at string) {
		folders = append(folders, at)
		entries, _ := os.ReadDir(at)
		inside := []string{}
		for _, e := range entries {
			if len(files) >= limit {
				return
			}
			if e.IsDir() && !skip[e.Name()] {
				inside = append(inside, filepath.Join(at, e.Name()))
			} else if normal(filepath.Join(at, e.Name())) {
				files = append(files, filepath.Join(at, e.Name()))
			}
		}
		for _, one := range inside {
			enter(one)
		}
	}
	for _, rel := range s.wanted {
		if info, err := os.Lstat(s.at(rel)); err != nil || s.block(rel) != "" {
			continue
		} else if info.IsDir() {
			enter(s.at(rel))
		} else if info.Mode().IsRegular() {
			files = append(files, s.at(rel))
		}
	}
	return files, folders
}

// normal: no link, no pipe, no socket.
func normal(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode().IsRegular()
}

// unseen says that rel lies where nobody looked when the snapshot was made: it is not known to be new.
func (saved *snapshot) unseen(rel string) bool {
	under := func(folder string) bool { return rel == folder || strings.HasPrefix(rel, folder+"/") }
	if slices.ContainsFunc(saved.closed, under) {
		return true
	}
	names := parts(rel)
	return slices.ContainsFunc(names, func(name string) bool { return skip[name] }) && !slices.ContainsFunc(saved.wanted, under)
}

// union is a, then what only b has.
func union(a, b []string) []string {
	known := map[string]bool{}
	for _, one := range a {
		known[one] = true
	}
	for _, one := range b {
		if !known[one] {
			known[one] = true
			a = append(a, one)
		}
	}
	return a
}

// open makes the folder path usable for us, below a root that we own.
func open(folder string) error {
	info, err := os.Lstat(folder)
	if err != nil {
		if err := os.Mkdir(folder, 0o777); err != nil {
			return err
		}
		if info, err = os.Lstat(folder); err != nil {
			return err
		}
	}
	if info.Mode().Perm()&0o700 != 0o700 {
		return os.Chmod(folder, info.Mode().Perm()|0o700)
	}
	return nil
}

// makeWay makes the folders of rel, whatever a command has put there: a file or a link where a folder was, missing rights.
// What was in the way, also at rel itself unless it is a normal file, is moved to aside.
func (s *Space) makeWay(rel, aside string) error {
	for _, own := range []string{s.Root, s.at(".untildone")} {
		if err := task.OpenFolder(own); err != nil {
			return err
		}
	}
	names := parts(rel)
	for i := 1; i <= len(names); i++ {
		place := filepath.Join(names[:i]...)
		info, err := os.Lstat(s.at(place))
		last := i == len(names)
		if err == nil && (last && !info.Mode().IsRegular() || !last && !info.IsDir()) {
			name := place
			if last && info.IsDir() {
				name += ".folder"
			}
			if err := setAside(s.at(place), aside, name); err != nil {
				return err
			}
		}
		if !last {
			if err := open(s.at(place)); err != nil {
				return err
			}
		}
	}
	return nil
}

// RemoveAll is os.RemoveAll, also for folders that somebody has made read-only.
func RemoveAll(path string) error {
	err := os.RemoveAll(path)
	if err == nil {
		return nil
	}
	filepath.WalkDir(path, func(at string, e fs.DirEntry, _ error) error {
		if e != nil && e.IsDir() {
			os.Chmod(at, 0o700)
		}
		return nil
	})
	return os.RemoveAll(path)
}
