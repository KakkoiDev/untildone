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

// Look finds the contents from the beginning in the files of now.
type Look struct {
	b     *Began
	names []string
	held  *contents
}

// Look is good as long as these files are not changed.
func (b *Began) Look(names []string) *Look {
	paths := make([]string, len(names))
	for i, name := range names {
		paths[i] = b.s.at(name)
	}
	return &Look{b, names, contentsOf(paths, b.s.Beat)}
}

// Has: is the content that name had in one of the files, without those in but? As with Is, the size has to do without a copy.
func (l *Look) Has(name string, but []string) bool {
	if from := l.b.Kept(name); from != "" {
		return slices.ContainsFunc(l.held.like(from), func(path string) bool { return !slices.Contains(but, l.b.s.Rel(path)) })
	}
	return slices.ContainsFunc(l.names, func(found string) bool { return !slices.Contains(but, found) && l.b.Is(found, name) })
}

// Holds is Began.Holds for all these files. One of the same name is most likely it, so those are read first.
func (l *Look) Holds(name string, but []string) bool {
	try := func(alike bool) bool {
		return slices.ContainsFunc(l.names, func(found string) bool {
			if (filepath.Base(found) == filepath.Base(name)) != alike || slices.Contains(but, found) {
				return false
			}
			l.b.s.Beat(15, "tool")
			return l.b.Holds(found, name)
		})
	}
	return try(true) || try(false)
}

// contents tells which of many files hold the same as another one. Each is read at most once: compared with each other, 1500 files of one size
// took longer than a worker may be silent.
type contents struct {
	sizes map[int64][]string
	holds map[int64]map[string][]string // the files of a size that was asked for, by digest
	beat  func(due float64, note string)
}

func contentsOf(paths []string, beat func(due float64, note string)) *contents {
	c := &contents{map[int64][]string{}, map[int64]map[string][]string{}, beat}
	for _, path := range paths {
		if info, err := os.Stat(path); err == nil {
			c.sizes[info.Size()] = append(c.sizes[info.Size()], path)
		}
	}
	return c
}

// like are the files with the content of from.
func (c *contents) like(from string) []string {
	info, err := os.Stat(from)
	if err != nil || len(c.sizes[info.Size()]) == 0 {
		return nil
	}
	size := info.Size()
	if c.holds[size] == nil {
		c.holds[size] = map[string][]string{}
		for _, path := range c.sizes[size] {
			c.beat(15, "tool")
			if digest := digestOf(path); digest != "" {
				c.holds[size][digest] = append(c.holds[size][digest], path)
			}
		}
	}
	return c.holds[size][digestOf(from)]
}
