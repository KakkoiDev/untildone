package bench

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"github.com/KakkoiDev/untildone/internal/workspace"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// The files of a case. Everything else in its folder is for the hidden check, which finds it with $CASE.
const (
	taskFile   = "TASK.md"
	checkFile  = "hidden-check.txt"
	startDir   = "start"
	solution   = "solution"
	recordsDir = ".untildone"
	checkLog   = "hidden-check.log" // in the records of a finished run
)

// Case is one task with a hidden check.
type Case struct {
	Name, Dir, Hash string
	Lines           []line
}

// line is one command of the hidden check. All of them have to exit with 0.
type line struct {
	N    int // in the file, from 1
	Text string
}

// findCases takes folders of cases, folders that have a folder `cases`, and single cases.
func findCases(names []string) ([]string, error) {
	var found []string
	for _, name := range names {
		dir, err := filepath.Abs(name)
		if err != nil {
			return nil, err
		}
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			return nil, fmt.Errorf("%s is no folder. Make example cases with: untildone bench init", name)
		}
		if looksLikeCase(dir) {
			found = append(found, dir)
			continue
		}
		if isDir(filepath.Join(dir, "cases")) {
			dir = filepath.Join(dir, "cases")
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return nil, err
		}
		before := len(found)
		for _, e := range entries {
			if sub := filepath.Join(dir, e.Name()); !strings.HasPrefix(e.Name(), ".") && looksLikeCase(sub) {
				found = append(found, sub)
			}
		}
		if len(found) == before && isDir(filepath.Join(dir, "bench", "cases")) { // where `bench init` puts them
			return nil, fmt.Errorf("there are no cases in %s itself, but there is a folder bench with cases. Name it behind the command: untildone bench check %s", name, filepath.Join(name, "bench"))
		}
		if len(found) == before {
			where := name
			if name == "." { // nothing was named: "no cases in ." did not say that a folder is to be named
				where = "this folder"
			}
			return nil, fmt.Errorf("there are no cases in %s (a case is a folder with %s and %s). Name the folder that has them behind the command, or make examples with: untildone bench init", where, taskFile, checkFile)
		}
	}
	seen := map[string]string{}
	return slices.DeleteFunc(found, func(dir string) bool {
		_, twice := seen[dir]
		seen[dir] = dir
		return twice
	}), nil
}

// looksLikeCase is also true for half a case, so that it is reported and not passed over.
func looksLikeCase(dir string) bool {
	return exists(filepath.Join(dir, taskFile)) || exists(filepath.Join(dir, checkFile))
}

// readCase reads a case. problem: why it is broken, "" when nothing can be seen from the files.
func readCase(dir string) (c *Case, problem string, err error) {
	c = &Case{Name: filepath.Base(dir), Dir: dir}
	if c.Hash, err = hashOf(dir); err != nil {
		return c, "", err
	}
	task, err := os.ReadFile(filepath.Join(dir, taskFile))
	if err != nil {
		return c, taskFile + " is missing", nil
	}
	if strings.TrimSpace(string(task)) == "" {
		return c, taskFile + " is empty", nil
	}
	text, err := os.ReadFile(filepath.Join(dir, checkFile))
	if err != nil {
		return c, checkFile + " is missing", nil
	}
	for i, l := range strings.Split(string(text), "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "#") {
			c.Lines = append(c.Lines, line{i + 1, l})
		}
	}
	if len(c.Lines) == 0 {
		return c, checkFile + " has no command in it", nil
	}
	for _, l := range c.Lines {
		if out, err := exec.Command("bash", "-n", "-c", l.Text, "hidden-check").CombinedOutput(); err != nil {
			return c, fmt.Sprintf("line %d of %s cannot run: %s", l.N, checkFile, tail(string(out))), nil
		}
	}
	for _, name := range []string{taskFile, recordsDir} {
		if exists(filepath.Join(dir, startDir, name)) {
			return c, fmt.Sprintf("%s/ has a %s of its own; the bench puts it there", startDir, name), nil
		}
	}
	return c, linkOut(filepath.Join(dir, startDir)), nil
}

// linkOut finds a link that would show the model where the case is.
func linkOut(root string) (problem string) {
	filepath.WalkDir(root, func(path string, e fs.DirEntry, err error) error {
		if err != nil || e.Type()&fs.ModeSymlink == 0 || problem != "" {
			return nil
		}
		to, _ := os.Readlink(path)
		here, _ := filepath.Rel(root, path)
		if filepath.IsAbs(to) || !filepath.IsLocal(filepath.Join(filepath.Dir(here), to)) {
			problem = fmt.Sprintf("%s/%s is a link that leads out of the folder", startDir, here)
		}
		return nil
	})
	return problem
}

// hashOf says whether two cases are the same. The solution does not count: no run sees it.
func hashOf(dir string) (string, error) {
	sum := sha256.New()
	dir, err := filepath.EvalSymlinks(dir) // a walk does not go into a link, and every case that is one would be the same
	if err != nil {
		return "", err
	}
	err = filepath.WalkDir(dir, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name, _ := filepath.Rel(dir, path)
		switch {
		case e.IsDir() && (name == solution || e.Name() == "__pycache__"):
			return filepath.SkipDir
		case strings.HasSuffix(name, ".pyc") || e.Name() == ".DS_Store" || name == ".":
			return nil
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		kind, size, content := "file", info.Size(), io.Reader(nil)
		switch {
		case e.IsDir():
			kind, size = "folder", 0
		case e.Type()&fs.ModeSymlink != 0:
			to, _ := os.Readlink(path)
			kind, size, content = "link", int64(len(to)), strings.NewReader(to)
		case !e.Type().IsRegular():
			return fmt.Errorf("%s is no normal file", path)
		default:
			f, err := os.Open(path)
			if err != nil {
				return err
			}
			defer f.Close()
			content = f
		}
		fmt.Fprintf(sum, "%s %q %d %v\n", kind, filepath.ToSlash(name), size, info.Mode()&0o100 != 0 && kind == "file")
		if content != nil {
			_, err = io.Copy(sum, content)
		}
		return err
	})
	return hex.EncodeToString(sum.Sum(nil))[:16], err
}

// tryOut finds what is wrong with a case before a model works on it: the hidden check has to fail on the folder as it is at the start,
// and to pass on the solution, if there is one.
func (c *Case) tryOut(temp string, limit seconds, stop <-chan struct{}) (problem string, err error) {
	defer workspace.RemoveAll(temp)
	if err := workspace.RemoveAll(temp); err != nil { // half of it may be there, from a crash
		return "", err
	}
	if err := c.lay(filepath.Join(temp, "start")); err != nil {
		return "", err
	}
	before := c.check(filepath.Join(temp, "start"), limit, stop)
	switch {
	case before.stopped:
		return "", errStopped
	case before.problem != "" && !isDir(filepath.Join(c.Dir, solution)): // else the solution says whether it is the check, or what the model is to write
		return before.problem, nil
	case before.late > 0:
		return fmt.Sprintf("line %d of %s does not end within %g s, before any work", before.late, checkFile, limit), nil
	case len(before.failed) == 0:
		return "the hidden check passes before any work, so it cannot tell a good result from none", nil
	}
	if !isDir(filepath.Join(c.Dir, solution)) {
		return "", nil
	}
	if err := copyTree(filepath.Join(c.Dir, solution), filepath.Join(temp, solution)); err != nil {
		return "", err
	}
	after := c.check(filepath.Join(temp, solution), limit, stop)
	switch {
	case after.stopped:
		return "", errStopped
	case after.problem != "":
		return after.problem, nil
	case len(after.failed) > 0:
		return fmt.Sprintf("its own solution does not pass line %s of %s: %s", numbers(after.failed), checkFile, tail(after.said)), nil
	}
	return "", nil
}

// lay puts the folder there as the model finds it.
func (c *Case) lay(folder string) error {
	if err := os.MkdirAll(folder, 0o777); err != nil {
		return err
	}
	if from := filepath.Join(c.Dir, startDir); isDir(from) {
		if err := copyTree(from, folder); err != nil {
			return err
		}
	}
	return copyFile(filepath.Join(c.Dir, taskFile), filepath.Join(folder, taskFile), 0o644)
}
