package workspace

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
)

// A file is filled beside its place and then moved there (put, Trial.bring). A kill in between leaves that file in the project.
var half = regexp.MustCompile(`^\.untildone-[0-9]+$`)

// Sweep removes them. Only where nobody else works: the caller holds the lock of the folder, and its worker is gone.
func Sweep(root string) {
	filepath.WalkDir(root, func(path string, e fs.DirEntry, err error) error {
		if e == nil || path == root {
			return nil
		}
		if e.IsDir() {
			if name := e.Name(); name == ".git" || name == ".untildone" || name == "node_modules" || name == ".venv" || name == "venv" {
				return fs.SkipDir
			}
		} else if e.Type().IsRegular() && half.MatchString(e.Name()) {
			os.Remove(path)
		}
		return nil
	})
}
