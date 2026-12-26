package workspace

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"

	"github.com/KakkoiDev/untildone/internal/py"
)

const (
	copyFile = 5_000_000 // bytes; a larger file is not copied, and never touched by BackTo
	copyAll  = 200_000_000
)

// Save copies the files as they are, taken when a step starts. Covers what shell commands change, too.
func (s *Space) Save(where string) error {
	// The list goes first: files without a list are no snapshot, a list without files would be a wrong one.
	if err := os.Remove(filepath.Join(where, "list.json")); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	os.RemoveAll(where)
	files, err := s.files(mostFiles)
	if err != nil && !errors.Is(err, fs.ErrPermission) && !errors.Is(err, fs.ErrNotExist) {
		return err // files that were not seen would later pass for new ones
	}
	rows, total := py.NewObject(), int64(0)
	for _, path := range files {
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		rel := s.Rel(path)
		total += info.Size()
		kept := info.Size() <= copyFile && total <= copyAll
		if kept {
			err := copy2(path, filepath.Join(where, "files", rel))
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if errors.Is(err, fs.ErrPermission) {
				kept = false // it cannot be read, so it can never be brought back
			} else if err != nil {
				return err
			}
		}
		rows.Set(bytesToText(rel), kept)
	}
	if err := os.MkdirAll(where, 0o777); err != nil {
		return err
	}
	list := py.NewObject("files", rows, "folders", namesToText(s.Folders()))
	return writeWhole(filepath.Join(where, "list.json"), []byte(toJSON(list))) // written last: no list, no snapshot
}

// A name that is not UTF-8 is in the list as Python writes it: \udce9 for the byte e9. On the way it is \x01\x02e9.
var (
	escaped = regexp.MustCompile(`\\u0001\\u0002([0-9a-f]{2})`)
	byteIn  = regexp.MustCompile(`\\\\|\\u[dD][89abAB][0-9a-fA-F]{2}\\u[0-9a-fA-F]{4}|\\udc[89a-f][0-9a-f]`)
	marked  = regexp.MustCompile("\x01\x02[0-9a-f]{2}")
)

func toJSON(value any) string { return escaped.ReplaceAllString(py.Dumps(value, true), `\udc$1`) }

func fromJSON(text []byte) (any, error) {
	return py.Loads(byteIn.ReplaceAllStringFunc(string(text), func(m string) string {
		if strings.HasPrefix(m, `\udc`) && len(m) == 6 {
			return `\u0001\u0002` + m[4:]
		}
		return m
	}))
}

func namesToText(names []string) []string {
	out := make([]string, len(names))
	for i, name := range names {
		out[i] = bytesToText(name)
	}
	return out
}

func namesToJSON(names []string) string { return toJSON(namesToText(names)) }

func readNames(path string) ([]string, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	value, err := fromJSON(data)
	list, ok := value.([]any)
	names := []string{}
	for _, item := range list {
		name, text := item.(string)
		ok = ok && text
		names = append(names, textToBytes(name))
	}
	return names, ok && err == nil
}

func bytesToText(name string) string {
	var out strings.Builder
	for i, r := range name {
		if r == '\uFFFD' && !strings.HasPrefix(name[i:], "\uFFFD") {
			fmt.Fprintf(&out, "\x01\x02%02x", name[i])
		} else {
			out.WriteRune(r)
		}
	}
	return out.String()
}

func textToBytes(name string) string {
	return marked.ReplaceAllStringFunc(name, func(m string) string {
		var b byte
		fmt.Sscanf(m[2:], "%02x", &b)
		return string([]byte{b})
	})
}

type snapshot struct {
	kept    map[string]bool // name: was it copied?
	folders []string
}

func readSnapshot(where string) (*snapshot, bool) {
	data, err := os.ReadFile(filepath.Join(where, "list.json"))
	if err != nil {
		return nil, false
	}
	value, err := fromJSON(data)
	list, _ := value.(*py.Object)
	rows, _ := list.Get("files").(*py.Object)
	if err != nil || rows == nil {
		return nil, false
	}
	out := &snapshot{kept: map[string]bool{}}
	for _, name := range rows.Keys() {
		kept, _ := rows.Get(name).(bool)
		out.kept[textToBytes(name)] = kept
	}
	folders, _ := list.Get("folders").([]any)
	for _, f := range folders {
		if name, ok := f.(string); ok {
			out.folders = append(out.folders, textToBytes(name))
		}
	}
	return out, true
}

func same(a, b string) bool {
	one, err := os.Stat(a)
	two, err2 := os.Stat(b)
	if err != nil || err2 != nil || !one.Mode().IsRegular() || one.Size() != two.Size() {
		return false
	}
	x, err := os.ReadFile(a)
	y, err2 := os.ReadFile(b)
	return err == nil && err2 == nil && bytes.Equal(x, y)
}

// ChangedSince names the files of the snapshot that are different or gone now.
func (s *Space) ChangedSince(where string) []string {
	out := []string{}
	if saved, ok := readSnapshot(where); ok {
		for rel, kept := range saved.kept {
			if kept && !same(s.at(rel), filepath.Join(where, "files", rel)) {
				out = append(out, rel)
			}
		}
	}
	slices.Sort(out)
	return out
}

// BackTo undoes everything since the snapshot, keeping what is undone in aside. It returns the names.
//
// Nothing of the user can get lost here: whatever is in the way is moved to aside, never deleted and never on top of something else, and
// only after the copy that takes its place is ready. What cannot be done is left out and told in the error; the rest is still done.
func (s *Space) BackTo(where, aside string, newFiles bool) ([]string, error) {
	saved, ok := readSnapshot(where)
	if !ok {
		return []string{}, nil
	}
	var problems []error
	undone, names, now := []string{}, []string{}, s.Files()
	for rel := range saved.kept {
		names = append(names, rel)
	}
	// When the snapshot or this list is cut short, a file that is missing in it may be an old one.
	if newFiles && len(now) < mostFiles && len(saved.kept) < mostFiles {
		for _, path := range now {
			if _, old := saved.kept[s.Rel(path)]; !old {
				names = append(names, s.Rel(path))
			}
		}
	}
	slices.Sort(names)
	for _, rel := range names {
		path, copied := s.at(rel), filepath.Join(where, "files", rel)
		kept, old := saved.kept[rel]
		if old && (!kept || same(path, copied) && s.block(rel) == "") {
			continue
		}
		if !old {
			if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() {
				continue // went along with something else
			}
			if err := setAside(path, aside, rel); err != nil {
				problems = append(problems, err)
			} else {
				undone = append(undone, rel)
			}
			continue
		}
		if err := s.restore(rel, copied, aside, filepath.Join(where, "ready")); err != nil {
			problems = append(problems, err)
		} else {
			undone = append(undone, rel)
		}
	}
	if newFiles && len(saved.folders) < mostFolders {
		folders := s.Folders()
		slices.Reverse(folders) // deepest first; only empty ones can go
		for _, rel := range folders {
			info, err := os.Lstat(s.at(rel))
			if err != nil || !info.IsDir() || slices.Contains(saved.folders, rel) || !empty(s.at(rel)) {
				continue
			}
			if os.Remove(s.at(rel)) == nil {
				undone = append(undone, rel+"/")
			}
		}
	}
	for _, rel := range saved.folders {
		if isDir(s.at(rel)) {
			continue
		}
		wrong := s.block(rel)
		if _, err := os.Lstat(s.at(rel)); err == nil {
			wrong = rel
		}
		if wrong != "" && !newFiles {
			continue // a new file has its place, and that one stays
		}
		var err error
		if wrong != "" {
			err = setAside(s.at(wrong), aside, wrong)
		}
		if err == nil {
			err = os.MkdirAll(s.at(rel), 0o777)
		}
		if err != nil {
			problems = append(problems, err)
		}
	}
	return undone, errors.Join(problems...)
}

// block is the parent of rel that is no real folder (a file, or a link to somewhere else), or "".
func (s *Space) block(rel string) string { return blockIn(s.Root, rel) }

func blockIn(root, rel string) string {
	names := parts(rel)
	for i := 1; i < len(names); i++ {
		parent := filepath.Join(names[:i]...)
		info, err := os.Lstat(filepath.Join(root, parent))
		if err != nil {
			return ""
		}
		if !info.IsDir() {
			return parent
		}
	}
	return ""
}

func (s *Space) restore(rel, copied, aside, ready string) error {
	os.RemoveAll(ready)
	if err := copy2(copied, ready); err != nil {
		return err
	}
	if parent := s.block(rel); parent != "" {
		if err := setAside(s.at(parent), aside, parent); err != nil {
			return err
		}
	}
	path := s.at(rel)
	if info, err := os.Lstat(path); err == nil {
		name := rel
		if info.IsDir() {
			name += ".folder"
		}
		if err := setAside(path, aside, name); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o777); err != nil {
		return err
	}
	return move(ready, path)
}

// setAside moves path to aside/rel. When there is something already, from before a crash, it takes aside-2/rel and so on.
func setAside(path, aside, rel string) error {
	for n := 1; n < 1000; n++ {
		base := aside
		if n > 1 {
			base = fmt.Sprintf("%s-%d", aside, n)
		}
		target := filepath.Join(base, rel)
		if _, taken := os.Lstat(target); taken == nil || blockIn(base, rel) != "" {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o777); err != nil {
			return err
		}
		return move(path, target)
	}
	return errors.New("no place to set " + rel + " aside")
}

// move renames, or copies and then deletes when the target is on another disk.
func move(from, to string) error {
	err := os.Rename(from, to)
	if !errors.Is(err, syscall.EXDEV) {
		return err
	}
	if err := copyTree(from, to); err != nil {
		os.RemoveAll(to)
		return err
	}
	return os.RemoveAll(from)
}

func copyTree(from, to string) error {
	info, err := os.Lstat(from)
	switch {
	case err != nil:
		return err
	case info.Mode()&fs.ModeSymlink != 0:
		target, err := os.Readlink(from)
		if err != nil {
			return err
		}
		return os.Symlink(target, to)
	case info.IsDir():
		if err := os.MkdirAll(to, 0o777); err != nil {
			return err
		}
		entries, err := os.ReadDir(from)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if err := copyTree(filepath.Join(from, e.Name()), filepath.Join(to, e.Name())); err != nil {
				return err
			}
		}
		return os.Chmod(to, info.Mode().Perm())
	case !info.Mode().IsRegular():
		return fmt.Errorf("%s is not a normal file", from)
	}
	return copy2(from, to)
}

// copy2 copies a file with its permissions and times, and makes the folders it needs.
func copy2(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o777); err != nil {
		return err
	}
	out, err := os.Create(to)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if closing := out.Close(); err == nil {
		err = closing
	}
	if err == nil {
		err = os.Chmod(to, info.Mode().Perm())
	}
	if err == nil {
		err = os.Chtimes(to, info.ModTime(), info.ModTime())
	}
	if err != nil {
		os.Remove(to)
	}
	return err
}

func writeWhole(path string, data []byte) error {
	if err := os.WriteFile(path+".tmp", data, 0o666); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}
