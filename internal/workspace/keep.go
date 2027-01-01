package workspace

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// What was replaced, undone or deleted is in set-aside, and `git clean -fdx` deletes that with all that git ignores. So what comes there goes
// into the second copy too. It is put back when it is gone, and never over what is there.

const mostKept = 5000 // files

// Keep takes into the second copy what came into set-aside since the last look.
func (safe *Safe) Keep() error {
	if safe == nil || safe.file == nil {
		return nil
	}
	known, total := map[string]int{}, int64(0)
	for i, row := range safe.rows {
		known[row.rel] = i
		if row.gone {
			total += row.size
		}
	}
	var problems []error
	filepath.WalkDir(safe.space.at(".untildone/set-aside"), func(path string, e fs.DirEntry, err error) error {
		if err != nil || !e.Type().IsRegular() {
			return nil
		}
		info, err := e.Info()
		if err != nil {
			return nil
		}
		rel := safe.space.Rel(path)
		at, old := known[rel]
		if old && (!safe.rows[at].gone || safe.rows[at].size == info.Size() && safe.rows[at].when.Equal(info.ModTime())) ||
			!old && len(safe.rows) >= mostKept || total+info.Size() > copyAll {
			return nil
		}
		row, err := safe.add(path)
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				problems = append(problems, err)
			}
			return nil
		}
		row.gone, total = true, total+row.size
		if old {
			safe.rows[at] = row
		} else {
			safe.rows = append(safe.rows, row)
		}
		return nil
	})
	return errors.Join(problems...)
}

// add copies a file to the end of the second copy.
func (safe *Safe) add(path string) (stored, error) {
	in, err := os.Open(path)
	if err != nil {
		return stored{}, err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return stored{}, err
	}
	at, err := safe.file.Seek(0, io.SeekEnd)
	if err != nil {
		return stored{}, err
	}
	size, err := io.Copy(safe.file, in)
	return stored{rel: safe.space.Rel(path), at: at, size: size, mode: info.Mode().Perm(), when: info.ModTime()}, err
}
