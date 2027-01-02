package workspace

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

const (
	copyFile  = 5_000_000 // bytes; a larger file is not copied, and only comes back when it is as in the originals
	copyAll   = 200_000_000
	copyMany  = 20_000  // files, of the originals
	knownMany = 200_000 // of which at least a change can be told
)

// Save copies the files as they are, taken when a step starts. Covers what shell commands change, too.
//
// It knows as many files as the originals copy. It took the first 4000 and knew nothing of the rest: behind a folder of data the program of the
// model was in no snapshot, "the best version was kept" left the last one, and finished work that a later step broke did not come back. Of
// what comes after the first 4000 it copies what is not as in the originals, which is the work of the model; the rest comes back from there.
func (s *Space) Save(where string) error { return s.save(where, copyFile, mostFiles, copyMany, true) }

// SaveOriginal is for the copy that stays: whatever the model does to a file of the user can be undone, or is at least told.
func (s *Space) SaveOriginal(where string) error {
	return s.save(where, copyAll, copyMany, knownMany, false)
}

// alive gives a sign of life after every 20 MB or 2000 files that it is told of, as Try does: a snapshot of thousands of files, on a slow
// disk, takes longer than a worker may be silent.
func (s *Space) alive() func(size int64) {
	unsaid := int64(0)
	return func(size int64) {
		if unsaid += size + 10_000; unsaid > 20_000_000 {
			s.Beat(15, "tool")
			unsaid = 0
		}
	}
}

// asBegan: the copy of the originals has this file as it is now, by size and time.
func (s *Space) asBegan(rel string, info fs.FileInfo) bool {
	was, err := os.Lstat(s.at(filepath.Join(".untildone/original/files", rel)))
	return err == nil && was.Mode().IsRegular() && slices.Equal(stamp(was), stamp(info))
}

// step: of the files after the first `many`, up to as many again are copied when they are not as in the originals, and it gives signs of
// life. The copy of the originals is made under the promise of a worker that begins, which is longer.
func (s *Space) save(where string, largest int64, many, known int, step bool) error {
	// The list goes first: files without a list are no snapshot, a list without files would be a wrong one.
	if err := os.Remove(filepath.Join(where, "list.json")); err != nil && !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, fs.ErrPermission) {
		return err
	}
	RemoveAll(where)
	files, closed, err := s.files(known)
	if err != nil && (!errors.Is(err, fs.ErrPermission) || slices.Contains(closed, ".")) {
		return err // files that were not seen would later pass for new ones
	}
	files = union(files, s.likeFolders())
	rows, without, total, more, alive := py.NewObject(), py.NewObject(), int64(0), 0, s.alive()
	for n, path := range files {
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		rel := s.Rel(path)
		if step {
			alive(info.Size())
		}
		wanted := n < many || step && more < many && !s.asBegan(rel, info)
		// It can be gone meanwhile, not readable, or there is no room: then it is never brought back, and named when it changes.
		kept := wanted && info.Size() <= largest && total+info.Size() <= copyAll && copy2(path, filepath.Join(where, "files", rel)) == nil
		if kept && n >= many {
			more++
		}
		if kept {
			total += info.Size()
		} else if exists(path) {
			without.Set(bytesToText(rel), stamp(info))
		} else {
			continue
		}
		rows.Set(bytesToText(rel), kept)
	}
	if err := task.OpenFolder(where); err != nil {
		return err
	}
	list := py.NewObject("files", rows, "folders", namesToText(s.Folders()), "without", without)
	if len(closed) > 0 {
		list.Set("closed", namesToText(closed))
	}
	if len(s.wanted) > 0 {
		list.Set("wanted", namesToText(s.wanted))
	}
	if _, err := os.Lstat(s.at(".git")); err == nil { // no copy is made of it, but that it is gone can be told, see ChangedSince
		list.Set("git", true)
	}
	return writeWhole(filepath.Join(where, "list.json"), []byte(toJSON(list))) // written last: no list, no snapshot
}

// likeFolders are the files with the name of a folder that is left out, such as a script called build. They are no part of the listed work,
// but they are the person's: without a copy one that a command deleted was gone without a trace.
func (s *Space) likeFolders() (found []string) {
	s.walk(func(folder string, _, names []string) bool {
		for _, name := range names {
			if path := filepath.Join(folder, name); skip[name] && name != ".git" && name != ".DS_Store" && normal(path) {
				found = append(found, path)
			}
		}
		return true
	})
	return found
}

func stamp(info fs.FileInfo) []any { return []any{info.Size(), info.ModTime().UnixNano()} }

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
	return namesIn(data)
}

func namesIn(data []byte) ([]string, bool) {
	value, err := fromJSON(data)
	list, ok := value.([]any)
	names := []string{}
	for _, item := range list {
		name, text := item.(string)
		ok = ok && text && filepath.IsLocal(textToBytes(name))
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
	kept    map[string]bool  // name: was it copied?
	without map[string][]any // size and time of those without a copy
	folders []string
	closed  []string // folders that could not be read
	wanted  []string // see LookAt
	git     bool     // there was a .git
}

// readSnapshot takes no list that names something outside of the project: we wrote no such list, the folder came from somebody else or a
// command changed it, and what it names would be written or moved away.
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
	out := &snapshot{kept: map[string]bool{}, without: map[string][]any{}}
	out.git, _ = list.Get("git").(bool)
	for _, name := range rows.Keys() {
		kept, _ := rows.Get(name).(bool)
		out.kept[textToBytes(name)] = kept
	}
	if without, ok := list.Get("without").(*py.Object); ok {
		for _, name := range without.Keys() {
			out.without[textToBytes(name)], _ = without.Get(name).([]any)
		}
	}
	for key, names := range map[string]*[]string{"folders": &out.folders, "closed": &out.closed, "wanted": &out.wanted} {
		values, _ := list.Get(key).([]any)
		for _, value := range values {
			if name, ok := value.(string); ok {
				*names = append(*names, textToBytes(name))
			}
		}
	}
	for _, name := range slices.Concat(slices.Collect(maps.Keys(out.kept)), slices.Collect(maps.Keys(out.without)), out.folders, out.closed, out.wanted) {
		if !filepath.IsLocal(name) {
			return nil, false
		}
	}
	return out, true
}

// same compares in pieces: they can be large.
func same(a, b string) bool {
	one, err := os.Stat(a)
	two, err2 := os.Stat(b)
	if err != nil || err2 != nil || !one.Mode().IsRegular() || one.Size() != two.Size() {
		return false
	}
	file, err := os.Open(b)
	if err != nil {
		return false
	}
	defer file.Close()
	return sameAs(a, file)
}

func sameAs(path string, body io.Reader) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	x, y := make([]byte, 1<<16), make([]byte, 1<<16)
	for {
		n, err := io.ReadFull(file, x)
		m, err2 := io.ReadFull(body, y)
		if !bytes.Equal(x[:n], y[:m]) {
			return false
		}
		if err != nil || err2 != nil {
			ends := func(err error) bool { return err == io.EOF || err == io.ErrUnexpectedEOF }
			return ends(err) && ends(err2)
		}
	}
}

// ChangedSince names the files of the snapshot that are different or gone now: those with a copy, and those without (lost).
func (s *Space) ChangedSince(where string) (changed, lost []string) {
	changed, lost = []string{}, []string{}
	saved, ok := readSnapshot(where)
	if !ok {
		return changed, lost
	}
	for rel, kept := range saved.kept {
		if kept && !same(s.at(rel), filepath.Join(where, "files", rel)) {
			changed = append(changed, rel)
		}
	}
	for rel, was := range saved.without {
		if info, err := os.Stat(s.at(rel)); err != nil || !slices.Equal(stamp(info), was) {
			lost = append(lost, rel)
		}
	}
	// The history of the project. It is in no copy, and `rm -rf .git` by the model went unnoticed: the report said nothing.
	if _, err := os.Lstat(s.at(".git")); saved.git && err != nil {
		lost = append(lost, ".git")
	}
	slices.Sort(changed)
	slices.Sort(lost)
	return changed, lost
}

// NewSince are the files that were not there before; none when the list of then is not complete, because nobody can tell.
func (s *Space) NewSince(where string) (names []string) {
	saved, ok := readSnapshot(where)
	if !ok {
		return nil
	}
	now := s.Files()
	if len(now) >= mostFiles || len(saved.kept) >= mostFiles {
		return nil
	}
	for _, path := range now {
		if rel := s.Rel(path); !saved.has(rel) {
			names = append(names, rel)
		}
	}
	slices.Sort(names)
	return names
}

// has: was this file there? One that could not be looked at counts, too.
func (saved *snapshot) has(rel string) bool {
	_, kept := saved.kept[rel]
	return kept || saved.unseen(rel)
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
	whole := len(now) < mostFiles && len(saved.kept) < mostFiles
	if newFiles && whole {
		respelled := s.respelled(saved, now)
		for _, path := range now {
			if saved.has(s.Rel(path)) {
				continue
			}
			if name := sameFile(path, respelled); name == "" {
				names = append(names, s.Rel(path))
			} else if err := os.Rename(path, name); err != nil {
				problems = append(problems, err)
			} else {
				undone = append(undone, s.Rel(path))
			}
		}
	}
	// Also when the new files stay: what was there before comes back, and for these that is the only way.
	if whole {
		moved, wrong := s.movedBack(saved, now, aside)
		undone, problems = append(undone, moved...), append(problems, wrong...)
	}
	slices.Sort(names)
	began, texts, alive := Began{s: s, where: where, saved: saved}, []string{}, s.alive()
	for _, rel := range names {
		alive(0)
		path, copied := s.at(rel), filepath.Join(where, "files", rel)
		kept, old := saved.kept[rel]
		if old && !kept {
			if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() && slices.Equal(stamp(info), saved.without[rel]) {
				continue
			}
			copied = began.Kept(rel)
		}
		if old && !normal(copied) {
			continue // there is none, or a command deleted it
		}
		if old && normal(path) && same(path, copied) && s.block(rel) == "" {
			if given, err := giveRights(path, copied); err != nil {
				problems = append(problems, err)
			} else if given {
				undone = append(undone, rel)
			}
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
			if info, err := os.Stat(path); kept && err == nil && info.Size() < 1_000_000 && isText(path) {
				texts = append(texts, rel)
			}
		}
	}
	s.renewTimes(texts)
	if newFiles && len(saved.folders) < mostFolders {
		folders := s.Folders()
		slices.Reverse(folders) // deepest first; only empty ones can go
		for _, rel := range folders {
			info, err := os.Lstat(s.at(rel))
			if err != nil || !info.IsDir() || slices.Contains(saved.folders, rel) || saved.unseen(rel) || !empty(s.at(rel)) {
				continue
			}
			if os.Remove(s.at(rel)) == nil || open(filepath.Dir(s.at(rel))) == nil && os.Remove(s.at(rel)) == nil {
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

// renewTimes: these texts were put back just now, and that is their time, in the order in which they were written. `make` and cargo go by it: with its
// old time a source is older than the program that was built from what is undone, which then stays and is what the check runs. A file that is no
// text may itself be built from one that is newer, so it keeps its time.
func (s *Space) renewTimes(names []string) {
	was := map[string]time.Time{}
	for _, rel := range names {
		if info, err := os.Stat(s.at(rel)); err == nil {
			was[rel] = info.ModTime()
		}
	}
	slices.SortStableFunc(names, func(a, b string) int { return was[a].Compare(was[b]) })
	now := time.Now()
	if len(names) > 0 && slices.ContainsFunc([]string{"Makefile", "makefile", "GNUmakefile"}, func(name string) bool { _, err := os.Stat(s.at(name)); return err == nil }) {
		// The make of macOS (3.81) sees whole seconds: what is put back in the second of the undone build is not newer for it. A time that
		// is still to come would make it warn, in the output that is compared.
		time.Sleep(now.Truncate(time.Second).Add(time.Second).Sub(now))
		now = time.Now()
	}
	for n, rel := range names {
		at := now.Add(time.Duration(n) * time.Microsecond)
		os.Chtimes(s.at(rel), at, at)
	}
}

// giveRights gives the owner back what a command took of the right to read, write and run the file. Nothing is taken, and others get nothing.
func giveRights(path, copied string) (bool, error) {
	info, err := os.Stat(path)
	was, err2 := os.Stat(copied)
	if err = errors.Join(err, err2); err != nil {
		return false, err
	}
	lost := was.Mode().Perm() & 0o700 &^ info.Mode().Perm()
	if lost == 0 {
		return false, nil
	}
	return true, os.Chmod(path, info.Mode().Perm()|lost)
}

// movedBack brings a file without a copy back to its place, when a command moved it, or moved it away and wrote another there: it is the new
// file with its size and time. To set that one aside as new would take the file out of the project. Of several such files the name decides.
func (s *Space) movedBack(saved *snapshot, now []string, aside string) (undone []string, problems []error) {
	at := func(path string, was []any) bool {
		info, err := os.Lstat(path)
		return err == nil && info.Mode().IsRegular() && slices.Equal(stamp(info), was)
	}
	var gone []string
	for rel, was := range saved.without {
		if !at(s.at(rel), was) || s.block(rel) != "" {
			gone = append(gone, rel)
		}
	}
	slices.Sort(gone)
	for _, rel := range gone {
		was, found, named := saved.without[rel], []string{}, []string{}
		for _, path := range now {
			if !saved.has(s.Rel(path)) && at(path, was) {
				found = append(found, path)
				if filepath.Base(path) == filepath.Base(rel) {
					named = append(named, path)
				}
			}
		}
		alike := 0
		for _, other := range gone {
			if slices.Equal(saved.without[other], was) {
				alike++
			}
		}
		if len(named) == 1 {
			found = named
		} else if alike > 1 {
			continue
		}
		if len(found) != 1 {
			continue
		}
		err := s.makeWay(rel, aside)
		if err == nil {
			if _, there := os.Lstat(s.at(rel)); there == nil {
				err = setAside(s.at(rel), aside, rel)
			}
		}
		if err == nil {
			err = move(found[0], s.at(rel))
		}
		if err != nil {
			problems = append(problems, err)
		} else {
			undone = append(undone, rel)
		}
	}
	return undone, problems
}

// respelled are the files of the snapshot that are there, but under another name: on a Mac README.md is the same file as readme.md, and é can
// be one character or two. A command may have changed that. To set readme.md aside as a new file would take away README.md.
func (s *Space) respelled(saved *snapshot, now []string) map[string]fs.FileInfo {
	listed, out := map[string]bool{}, map[string]fs.FileInfo{}
	for _, path := range now {
		listed[path] = true
	}
	for rel := range saved.kept {
		if path := s.at(rel); !listed[path] {
			if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() && s.block(rel) == "" {
				out[path] = info
			}
		}
	}
	return out
}

// sameFile is the one of these names that means the file at path, or "".
func sameFile(path string, names map[string]fs.FileInfo) string {
	if len(names) == 0 {
		return ""
	}
	info, err := os.Lstat(path)
	for name, one := range names {
		if err == nil && os.SameFile(info, one) {
			return name
		}
	}
	return ""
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
	if err := s.makeWay(rel, aside); err != nil {
		return err
	}
	path := s.at(rel)
	if exists(path) {
		if err := setAside(path, aside, rel); err != nil {
			return err
		}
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
		err := move(path, target)
		if errors.Is(err, fs.ErrPermission) && open(filepath.Dir(path)) == nil { // a command made the folder read-only
			err = move(path, target)
		}
		return err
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
	return put(to, in, info.Mode().Perm(), info.ModTime())
}

// put makes a new file: what had this name before may be a link, or have a second name. It is filled beside its place and then moved there, so
// that a run that is killed here leaves what was there, and no half of a file.
func put(path string, body io.Reader, mode fs.FileMode, when time.Time) error {
	out, err := os.CreateTemp(filepath.Dir(path), ".untildone-")
	if err != nil {
		return err
	}
	defer os.Remove(out.Name()) // not there any more when all went well
	_, err = io.Copy(out, body)
	if closing := out.Close(); err == nil {
		err = closing
	}
	if err == nil {
		err = os.Chmod(out.Name(), mode)
	}
	if err == nil {
		err = os.Chtimes(out.Name(), when, when)
	}
	if err == nil {
		err = os.Rename(out.Name(), path)
	}
	return err
}

func writeWhole(path string, data []byte) error {
	os.Remove(path + ".tmp") // left by a kill, or a link that leads out of the project
	if err := os.WriteFile(path+".tmp", data, 0o666); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}
