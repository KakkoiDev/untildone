package workspace

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Began is how the files were when a step began.
type Began struct {
	s     *Space
	where string
	saved *snapshot
	names []string
}

// Began reads a snapshot, nil if there is none.
func (s *Space) Began(where string) *Began {
	saved, ok := readSnapshot(where)
	if !ok {
		return nil
	}
	b := &Began{s: s, where: where, saved: saved}
	for name := range saved.kept {
		b.names = append(b.names, name)
	}
	slices.Sort(b.names)
	return b
}

// Files are the names of the files that were there, sorted.
func (b *Began) Files() []string { return b.names }

func (b *Began) File(name string) bool { _, there := b.saved.kept[name]; return there }

func (b *Began) Folder(name string) bool {
	return slices.Contains(b.saved.folders, name) || slices.ContainsFunc(b.names, func(file string) bool { return strings.HasPrefix(file, name+"/") })
}

// Kept is the path of a file with the content that name had, "" if there is none any more. What is too large for a snapshot is in the copy of the
// originals, or in what was deleted.
func (b *Began) Kept(name string) string {
	if b.saved.kept[name] {
		if path := filepath.Join(b.where, "files", name); normal(path) {
			return path
		}
		return ""
	}
	was := b.saved.without[name]
	found, _ := filepath.Glob(strings.NewReplacer(`\`, `\\`, "*", `\*`, "?", `\?`, "[", `\[`).Replace(b.s.at(".untildone/set-aside")) + "/*")
	for _, place := range append([]string{b.s.at(".untildone/original/files")}, found...) {
		path := filepath.Join(place, name)
		if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() && slices.Equal(stamp(info), was) {
			return path
		}
	}
	return ""
}

// Is says whether the file at path has the content that name had. Without a copy the size has to do.
func (b *Began) Is(path, name string) bool {
	if from := b.Kept(name); from != "" {
		return same(b.s.at(path), from)
	}
	info, err := os.Stat(b.s.at(path))
	was := b.saved.without[name]
	return err == nil && (len(was) == 0 || was[0] == any(info.Size()))
}

// GiveBack puts one file back as it was; when it was not there, it goes. What is in the way goes to aside.
func (b *Began) GiveBack(name, aside string) error {
	if !b.File(name) {
		if !normal(b.s.at(name)) {
			return nil
		}
		return setAside(b.s.at(name), aside, name)
	}
	from := b.Kept(name)
	if from == "" || normal(b.s.at(name)) && b.s.block(name) == "" && same(b.s.at(name), from) {
		return nil
	}
	return b.s.restore(name, from, aside, b.s.at(".untildone/ready.tmp"))
}

// Copy puts the content that name had at the end of path in the workspace: for a moment, to see what the check says to it.
func (b *Began) Copy(name, path string) error { return copy2(b.Kept(name), b.s.at(path)) }
