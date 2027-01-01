package task

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

// Held is the project folder of the run in this process, see proc.HoldFolder; "": no run holds one.
var Held string

// Insist does action, which writes the file path. The model's commands reach .untildone too: after `git clean -fdx`, `chmod -R a-w .` or
// `mkdir state.json` the way is cleared, and the action has a second try.
//
// A link in the place of the file goes out of the way first: the folder may come from somebody else, and through a link we would write into
// a file of the person that has nothing to do with the project.
func Insist(path string, action func() error) error {
	if info, err := os.Lstat(path); err == nil && info.Mode()&fs.ModeSymlink != 0 {
		clearWay(filepath.Dir(path), path)
	}
	return insist(action, path)
}

// clearWay moves what has the name of a file of ours to set-aside, or gives it another name.
func clearWay(folder, path string) {
	if aside := filepath.Join(folder, "set-aside", inTheWay()); os.MkdirAll(aside, 0o777) != nil || os.Rename(path, filepath.Join(aside, filepath.Base(path))) != nil {
		os.Rename(path, path+"-"+inTheWay())
	}
}

func insist(action func() error, paths ...string) error {
	err := action()
	var code syscall.Errno
	wrong := errors.As(err, &code) && (code == syscall.ENOTDIR || code == syscall.EISDIR || code == syscall.EEXIST || code == syscall.ENOTEMPTY)
	if !wrong && !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, fs.ErrPermission) {
		return err
	}
	folder := filepath.Dir(paths[0])
	if Held != "" && strings.HasPrefix(paths[0], Held+string(filepath.Separator)) {
		if _, gone := os.Stat(Held); errors.Is(gone, fs.ErrNotExist) { // a new, empty project folder is not made in its place
			return err
		}
	}
	for _, one := range []string{filepath.Dir(folder), folder} {
		if OpenFolder(one) != nil {
			return err
		}
	}
	for _, path := range paths {
		if info, bad := os.Lstat(path); bad != nil {
			continue
		} else if info.Mode().IsRegular() {
			os.Chmod(path, info.Mode().Perm()|0o600)
		} else {
			clearWay(folder, path)
		}
	}
	return action()
}

func inTheWay() string { return Dated("in-the-way") }

// Dated is a name with the time on the clock of the person, who may look for what was there at a quarter past eight: changed-2027-01-01-08.15.02.417
// No two names of a process are the same: two files that were moved in the same millisecond had one name, and the second took the place of the first.
func Dated(why string) string {
	for {
		last, now := dated.Load(), time.Now().UnixMilli()
		if now = max(now, last+1); dated.CompareAndSwap(last, now) {
			return why + "-" + time.UnixMilli(now).Format("2006-01-02-15.04.05.000")
		}
	}
}

var dated atomic.Int64 // the time in the last name, in milliseconds

// OpenAll gives the owner back the rights in .untildone that `chmod -R a-w .` took: all rights on its folders, or `rm -r .untildone` would
// fail, and writing on our own files, which are directly in it. Deeper files are copies, and keep the rights of the user's file.
func OpenAll(dir string) {
	ClearWay(dir)
	filepath.WalkDir(dir, func(path string, e fs.DirEntry, err error) error {
		if e == nil {
			return nil
		}
		want := fs.FileMode(0o700) // before it is read
		if !e.IsDir() {
			want = 0o600
			if !e.Type().IsRegular() || filepath.Dir(path) != dir {
				return nil
			}
		}
		if info, bad := e.Info(); err == nil && bad == nil && info.Mode().Perm()&want != want {
			os.Chmod(path, info.Mode()|want)
		}
		return nil
	})
}

// ClearWay gives another name to a file that a command put in the place of a folder of the worker: every copy failed, and the worker crashed
// at every step until the run was given up.
func ClearWay(dir string) {
	for _, name := range []string{"snapshot", "set-aside"} {
		if info, err := os.Lstat(filepath.Join(dir, name)); err == nil && !info.IsDir() {
			OpenFolder(filepath.Join(dir, name))
		}
	}
}

// OpenFolder makes the folder when it is not there, and gives its owner all rights. A file in its place gets another name.
func OpenFolder(path string) error {
	info, err := os.Stat(path)
	if there, _ := os.Lstat(path); there != nil && (err != nil && !errors.Is(err, fs.ErrPermission) || err == nil && !info.IsDir()) {
		if err := os.Rename(path, path+"-"+inTheWay()); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(path, 0o777); err != nil {
		return err
	}
	if info, err = os.Stat(path); err != nil || info.Mode().Perm()&0o700 == 0o700 {
		return err
	}
	return os.Chmod(path, info.Mode().Perm()|0o700)
}
