package workspace

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/KakkoiDev/untildone/internal/proc"
	"github.com/KakkoiDev/untildone/internal/py"
)

// The tools move and copy. Without them a small model "moves" photo.jpg by writing a new file photos/photo.jpg with some text in it, and
// deletes the real one.

const mostAtOnce = 200 // files of one "*.jpg"

// carry brings a file or folder to another place. A file that was there is not lost: it goes to set-aside.
func (s *Space) carry(tool, from, to string) (bool, string) {
	names := s.matching(from)
	if names == nil {
		names = s.several(from, to)
	}
	if len(names) == 0 {
		return s.carryOne(tool, from, to, false)
	} else if len(names) == 1 && !strings.Contains(from, "*") {
		return s.carryOne(tool, names[0], to, false)
	}
	var out []string
	for n, name := range names {
		ok, text := s.carryOne(tool, name, to, true)
		out = append(out, text)
		if !ok {
			return false, strings.Join(out, "\n")
		}
		if n == mostAtOnce-1 && len(names) > mostAtOnce {
			return false, strings.Join(out, "\n") + "\nThere are more: do it again."
		}
	}
	return true, strings.Join(out, "\n")
}

// matching lists the files of a name like *.jpg, nil when it is a plain name.
func (s *Space) matching(name string) []string {
	name = strings.Trim(py.Strip(name), "`'\"")
	if !strings.ContainsAny(name, "*?") || strings.HasPrefix(name, "/") || slices.Contains(parts(name), "..") {
		return nil
	}
	if _, err := os.Lstat(s.at(name)); err == nil {
		return nil
	}
	found, _ := filepath.Glob(strings.NewReplacer(`\`, `\\`, "*", `\*`, "?", `\?`, "[", `\[`).Replace(s.Root) + "/" + name)
	var out []string
	for _, path := range found {
		if hidden := strings.HasPrefix(filepath.Base(path), "."); normal(path) && (!hidden || strings.HasPrefix(filepath.Base(name), ".")) {
			out = append(out, s.Rel(path))
		}
	}
	return out
}

// several: a 1.7B model gives "photo1.jpg,photo2.jpg" as the path, or "photo1.jpg,photos/photo1.jpg". Those that are there count.
func (s *Space) several(from, to string) []string {
	if !strings.ContainsAny(from, ", ") || strings.Contains(from, "..") {
		return nil
	}
	if path, err := s.Resolve(from); err != nil || exists(path) {
		return nil
	}
	var out []string
	for _, name := range strings.FieldsFunc(from, func(r rune) bool { return strings.ContainsRune(", \t\n`'\"[]", r) }) {
		path, err := s.Resolve(name)
		if goal, wrong := s.Resolve(to); err == nil && exists(path) && (wrong != nil || goal != path) && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out
}

func (s *Space) carryOne(tool, from, to string, many bool) (bool, string) {
	path, err := s.Resolve(from)
	if err != nil {
		return false, "error: " + err.Error()
	}
	rel := shown(s.Rel(path))
	target, folder, err := s.target(path, to, many)
	if err != nil {
		return false, "error: " + err.Error()
	}
	goal := shown(s.Rel(target))
	info, err := os.Lstat(path)
	switch {
	case err != nil && exists(target):
		return false, fmt.Sprintf("error: %s does not exist, but %s does. Nothing was done.", rel, goal)
	case err != nil:
		return false, fmt.Sprintf("error: %s does not exist, so nothing was done. These files are there:\n%s", rel, s.Listing(25))
	case !info.IsDir() && !info.Mode().IsRegular():
		return false, "error: " + rel + " is a pipe, a socket or a link to nothing, not a file"
	case s.isLink(from):
		return false, fmt.Sprintf("error: %s is a link. Use run with mv or cp for it.", strings.Trim(py.Strip(from), "`'\""))
	case target == path:
		return false, fmt.Sprintf("error: %s is already there. Give the new place in \"to\".", rel)
	case strings.HasPrefix(target+"/", path+"/"):
		return false, fmt.Sprintf("error: %s cannot go into itself", rel)
	case tool == "move" && (s.IsProtected(s.Rel(path)) || s.holdsProtected(path)):
		return false, refused(rel, "moved", "")
	case s.IsProtected(s.Rel(target)) || s.holdsProtected(target):
		return false, refused(goal, "changed", "")
	}
	kept := ""
	if old, err := os.Lstat(target); err == nil {
		switch {
		case old.IsDir():
			return false, fmt.Sprintf("error: there is a folder %s already", goal)
		case info.IsDir():
			return false, fmt.Sprintf("error: there is a file %s already, and %s is a folder", goal, rel)
		case !same(target, path):
			kept = fmt.Sprintf("\nThe file %s that was there before is kept in .untildone/set-aside.", goal)
		}
	}
	if err := s.place(tool, path, target, kept != ""); err != nil {
		return false, "error: " + proc.Error(err)
	}
	did := map[string]string{"move": "moved", "copy": "copied"}[tool]
	if folder {
		goal += " (into the folder " + shown(filepath.Dir(s.Rel(target))) + ")"
	}
	return true, fmt.Sprintf("%s %s to %s", did, rel, goal) + kept
}

func (s *Space) place(tool, path, target string, keep bool) error {
	if err := mkdir(filepath.Dir(target)); err != nil {
		return err
	}
	if tool == "copy" { // ready beside it first: a full disk must not cost the old file
		half := s.at(fmt.Sprintf(".untildone/copy-%d.tmp", time.Now().UnixNano()))
		defer removeAll(half)
		if err := copyTree(path, half); err != nil {
			return err
		}
		path = half
	}
	if keep {
		if err := setAside(target, s.at(fmt.Sprintf(".untildone/set-aside/replaced-%d", time.Now().UnixNano())), s.Rel(target)); err != nil {
			return err
		}
	}
	return move(path, target)
}

// target is where it goes: the name itself, or that name in the folder. folder tells that it is the second.
func (s *Space) target(path, to string, many bool) (string, bool, error) {
	name := strings.Trim(py.Strip(to), "`'\"")
	if len(parts(Unrooted(name))) == 0 && !strings.HasPrefix(Unrooted(name), "/") { // "." and "./"
		if name == "" {
			return "", false, errors.New("\"to\" is empty: give the new place")
		}
		return filepath.Join(s.Root, filepath.Base(path)), false, nil
	}
	full, err := s.Resolve(name)
	if err != nil {
		return "", false, err
	}
	switch {
	case isDir(full) && full != path, many, strings.HasSuffix(name, "/"), meantAsFolder(path, full):
		full, err = s.Resolve(s.Rel(filepath.Join(full, filepath.Base(path)))) // there may be a link of that name
		return full, true, err
	}
	return full, false, nil
}

// meantAsFolder: "move photo1.jpg to photos" when there is no folder photos yet. Not "move LICENSE.txt to LICENSE" and "x.mk to Makefile".
func meantAsFolder(path, to string) bool {
	name, base := filepath.Base(to), filepath.Base(path)
	return !exists(to) && !isDir(path) && filepath.Ext(base) != "" && !strings.HasPrefix(base, ".") && !strings.Contains(name, ".") &&
		name == strings.ToLower(name) && !strings.EqualFold(name, strings.TrimSuffix(base, filepath.Ext(base)))
}

func (s *Space) isLink(name string) bool {
	info, err := os.Lstat(s.at(strings.TrimSuffix(strings.Trim(py.Strip(Unrooted(name)), "`'\""), "/")))
	return err == nil && info.Mode()&os.ModeSymlink != 0
}
