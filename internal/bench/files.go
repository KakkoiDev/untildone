package bench

import (
	"errors"
	"fmt"
	"github.com/KakkoiDev/untildone/internal/workspace"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

func exists(name string) bool {
	_, err := os.Lstat(name)
	return err == nil
}

func isDir(name string) bool {
	info, err := os.Stat(name)
	return err == nil && info.IsDir()
}

func copyFile(from, to string, mode fs.FileMode) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// copyTree copies files, folders and links. skip: names in the top folder that stay behind. What nobody can read, or is no file (a pipe), is left
// out: a model may have made it, and the check then does not find it. The copy is a folder of its own: also when from is a link, and a link with the
// whole path of something in from leads to the same thing in the copy.
func copyTree(from, to string, skip ...string) error {
	named := from
	from, err := filepath.EvalSymlinks(from)
	if err != nil {
		return err
	}
	return filepath.WalkDir(from, func(path string, e fs.DirEntry, err error) error {
		name, _ := filepath.Rel(from, path)
		for _, s := range skip {
			if name == s {
				if e.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
		}
		if err != nil {
			if errors.Is(err, fs.ErrPermission) && name != "." {
				return nil
			}
			return err
		}
		target := filepath.Join(to, name)
		info, err := e.Info()
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		switch {
		case err != nil:
			return err
		case e.IsDir():
			return os.MkdirAll(target, 0o777)
		case e.Type()&fs.ModeSymlink != 0:
			link, err := os.Readlink(path)
			if err != nil {
				return err
			}
			for _, root := range []string{named, from} {
				if inside, err := filepath.Rel(root, link); filepath.IsAbs(link) && err == nil && filepath.IsLocal(inside) {
					if link, err = filepath.Rel(filepath.Dir(name), inside); err != nil {
						return err
					}
					break
				}
			}
			return os.Symlink(link, target)
		case !e.Type().IsRegular():
			return nil
		}
		if err := copyFile(path, target, info.Mode().Perm()|0o600); err != nil && !errors.Is(err, fs.ErrPermission) {
			return err
		}
		return nil
	})
}

// move also works from one disk to another. to is complete, or not there.
func move(from, to string) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o777); err != nil {
		return err
	}
	if err := os.Rename(from, to); err == nil || !errors.Is(err, syscall.EXDEV) {
		return err
	}
	workspace.RemoveAll(to + ".new")
	if err := copyTree(from, to+".new"); err != nil {
		return err
	}
	if err := os.Rename(to+".new", to); err != nil {
		return err
	}
	return workspace.RemoveAll(from)
}

// replace writes a file that is never seen half written.
func replace(name string, data []byte) error {
	if err := os.WriteFile(name+".new", data, 0o666); err != nil {
		return err
	}
	return os.Rename(name+".new", name)
}

// locked says whether a run is at work in this project folder (SPEC.md 5).
func locked(project string) bool {
	f, err := os.Open(filepath.Join(project, recordsDir, "lock"))
	if err != nil {
		return false
	}
	defer f.Close()
	return errors.Is(unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB), unix.EWOULDBLOCK)
}

// tail is the last line that says something, not too long.
func tail(text string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	last := []rune(strings.TrimSpace(lines[len(lines)-1]))
	if len(last) == 0 {
		return "(it printed nothing)"
	}
	if len(last) > 200 {
		last = append(last[:200], []rune(" ...")...)
	}
	return string(last)
}

func numbers(list []int) string {
	words := make([]string, len(list))
	for i, n := range list {
		words[i] = strconv.Itoa(n)
	}
	return strings.Join(words, ", ")
}

func count(n int, one, more string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, more)
}
