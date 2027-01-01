package workspace

import (
	"cmp"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/KakkoiDev/untildone/internal/task"
)

// Safe is the files as they were, and the tests as the user wrote them. The copies in .untildone are within reach of every command:
// `git clean -fdx` deletes them, `sed -i` over all files changes them, and a new worker would take a changed test for the real one.
// So a second copy stays in an open file without a name, for as long as the supervisor lives.
type Safe struct {
	space *Space
	file  *os.File // nil: no room, then there is only the copy in .untildone
	rows  []stored
}

type stored struct {
	rel      string
	at, size int64
	mode     fs.FileMode
	when     time.Time
	gone     bool      // of set-aside: put back only when it is not there, see Keep
	seen     time.Time // when it was changed last, when PutBack found the right contents in it
}

// NewSafe makes both copies. Those in .untildone that are there already stay as they are.
func NewSafe(root string, state *task.State) (*Safe, error) { return NewSafeBut(root, state, nil) }

// NewSafeBut is NewSafe without the tests that the task orders to be changed, see Space.Ordered.
func NewSafeBut(root string, state *task.State, ordered func(rel string) bool) (*Safe, error) {
	safe := &Safe{space: New(root, nil, 0)}
	safe.space.Ordered, safe.space.Theirs = ordered, state.Theirs
	texts, checks := []string{}, []string{}
	for _, step := range state.Steps {
		texts = append(texts, step.Text, step.Check)
		if step.CheckFrom == "user" {
			checks = append(checks, step.Check)
		}
	}
	safe.space.LookAt(texts)
	original, kept := safe.space.at(".untildone/original"), safe.space.at(".untildone/protected")
	var problems []error
	if _, ok := readSnapshot(original); !ok {
		problems = append(problems, safe.space.SaveOriginal(original))
	} else {
		problems = append(problems, safe.space.keepSince(original))
	}
	problems = append(problems, safe.space.ProtectFrom(kept, checks, state.Protect))
	// The work of the person between two runs is only there, and `git clean -fdx` takes it with the rest.
	before, _ := filepath.Glob(globSafe(safe.space.at(".untildone/set-aside")) + "/before-*")
	return safe, errors.Join(append(problems, safe.fill(append(before, original, kept)...))...)
}

const mostBefore = 5 * copyAll // of all the copies that keepSince made, in all runs

// keepSince copies what is new or changed since the originals to set-aside, when a run begins that is not the first: the person may have
// repaired the program by hand, and the copy of a step is gone when the step is done. One start makes one folder, and small files go first:
// what a person writes is small, and the room must not be gone for what a program made.
func (s *Space) keepSince(original string) error {
	changed, _ := s.ChangedSince(original)
	aside, total := s.at(".untildone/set-aside"), int64(0)
	kept := map[string][]string{} // the copies of a file from before
	earlier, _ := filepath.Glob(globSafe(aside) + "/before-*")
	for _, folder := range earlier {
		filepath.WalkDir(folder, func(path string, e fs.DirEntry, err error) error {
			if err != nil || !e.Type().IsRegular() {
				return nil
			}
			if info, err := e.Info(); err == nil {
				total += info.Size()
			}
			rel, _ := filepath.Rel(folder, path)
			kept[rel] = append(kept[rel], path)
			return nil
		})
	}
	type found struct {
		rel  string
		size int64
	}
	var files []found
	for _, rel := range append(changed, s.NewSince(original)...) {
		info, err := os.Lstat(s.at(rel))
		if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o400 == 0 ||
			slices.ContainsFunc(kept[rel], func(old string) bool { return same(s.at(rel), old) }) {
			continue
		}
		files = append(files, found{rel, info.Size()})
	}
	slices.SortStableFunc(files, func(a, b found) int { return cmp.Compare(a.size, b.size) })
	var problems []error
	room, folder := min(copyAll, mostBefore-total), filepath.Join(aside, task.Dated("before"))
	for _, one := range files {
		if room -= one.size; room < 0 {
			break
		}
		problems = append(problems, copy2(s.at(one.rel), filepath.Join(folder, one.rel)))
	}
	return errors.Join(problems...)
}

// nameless is an open file that no command can find.
func nameless() (*os.File, error) {
	file, err := os.CreateTemp("/var/tmp", "untildone-") // /tmp can be memory
	if err != nil {
		if file, err = os.CreateTemp("", "untildone-"); err != nil {
			return nil, err
		}
	}
	os.Remove(file.Name())
	return file, nil
}

func (safe *Safe) fill(folders ...string) error {
	file, err := nameless()
	if err != nil {
		return err
	}
	at := int64(0)
	for _, folder := range folders {
		err := filepath.WalkDir(folder, func(path string, e fs.DirEntry, err error) error {
			if err != nil || !e.Type().IsRegular() {
				return err
			}
			in, err := os.Open(path)
			if err != nil {
				return err
			}
			defer in.Close()
			info, err := in.Stat()
			if err != nil {
				return err
			}
			size, err := io.Copy(file, in)
			safe.rows = append(safe.rows, stored{rel: safe.space.Rel(path), at: at, size: size, mode: info.Mode().Perm(), when: info.ModTime()})
			at += size
			return err
		})
		if err != nil {
			file.Close()
			return err
		}
	}
	safe.file = file
	return nil
}

// PutBack repairs the copies in .untildone, and names what it repaired.
func (safe *Safe) PutBack() ([]string, error) {
	repaired, problems := []string{}, []error{}
	if safe == nil || safe.file == nil {
		return repaired, nil
	}
	aside := safe.space.at(aside("in-the-way"))
	for i, row := range safe.rows {
		path := safe.space.at(row.rel)
		if row.rel == ".untildone/protected/list.json" && safe.longer(path, row) {
			continue
		}
		if _, err := os.Lstat(path); row.gone && err == nil {
			continue
		}
		body := func() io.Reader { return io.NewSectionReader(safe.file, row.at, row.size) }
		if info, err := os.Lstat(path); err == nil && info.Mode() == row.mode && safe.space.block(row.rel) == "" && sameAs(path, body()) {
			safe.rows[i].seen = info.ModTime()
			continue
		}
		err := safe.space.makeWay(row.rel, aside)
		if err == nil {
			err = put(path, body(), row.mode, row.when)
		}
		if err != nil {
			problems = append(problems, err)
			continue
		}
		repaired = append(repaired, row.rel)
	}
	return repaired, errors.Join(problems...)
}

// Touched says whether a copy in .untildone may need PutBack. It reads no contents, so it can be asked every second.
func (safe *Safe) Touched() bool {
	return safe != nil && safe.file != nil && slices.ContainsFunc(safe.rows, func(row stored) bool {
		path := safe.space.at(row.rel)
		info, err := os.Lstat(path)
		if row.gone {
			return os.IsNotExist(err)
		}
		if err == nil && info.Mode() == row.mode && info.Size() == row.size && (info.ModTime().Equal(row.when) || info.ModTime().Equal(row.seen)) {
			return false
		}
		return row.rel != ".untildone/protected/list.json" || !safe.longer(path, row)
	})
}

// longer: the list at path has all the names that we know, and more: a worker protects files also later, see ProtectAlso. Cut back to our
// names, the next worker took an answer that the model had just changed for the one of the person.
func (safe *Safe) longer(path string, row stored) bool {
	now, good := readNames(path)
	data := make([]byte, row.size)
	if _, err := safe.file.ReadAt(data, row.at); err != nil || !good || !normal(path) || safe.space.block(row.rel) != "" {
		return false
	}
	ours, _ := namesIn(data)
	return !slices.ContainsFunc(ours, func(name string) bool { return !slices.Contains(now, name) })
}

// Close gives the room back.
func (safe *Safe) Close() {
	if safe != nil && safe.file != nil {
		safe.file.Close()
		safe.file = nil
	}
}
