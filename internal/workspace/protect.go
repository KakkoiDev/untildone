package workspace

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// Settings is the file in the project folder with the user's settings for `untildone run`. The model neither changes it nor makes one: the
// next run would read it.
const Settings = "untildone.conf"

const noSettings = "no-settings" // in the folder with the protected files: the run began without that file

// frozen is a file of the check as it has to stay.
type frozen struct {
	body io.ReaderAt
	size int64
	mode fs.FileMode
}

func (one frozen) read() io.Reader { return io.NewSectionReader(one.body, 0, one.size) }

// onDisk is a file that is only open while it is read: there can be thousands.
type onDisk string

func (name onDisk) ReadAt(into []byte, from int64) (int, error) {
	file, err := os.Open(string(name))
	if err != nil {
		return 0, err
	}
	defer file.Close()
	return file.ReadAt(into, from)
}

const mostHeld = 20_000_000 // bytes of protected files in memory

// held is what the protected files have to be. It is out of reach of every command: in memory, and what is too much for that in an open file
// without a name. With a file of 1 GB among the tests the worker and the supervisor took 1 GB each, and the model had no room.
type held struct {
	inMemory int64
	file     *os.File
	end      int64
}

var (
	testy      = py.Compile(`(^|/)(tests?|specs?|check|verify)([^/]*$|/)|(_test|_spec|-test|\.test|\.spec)\.\w+$|(^|/)__tests__/`, py.I)
	testStart  = py.Compile(`(^|/)(run|all)[-_]?(tests?|specs?|checks?)\.\w+$`, py.I) // only when a check names it
	fileWords  = py.Compile(`[\w./-]+`)
	testRunner = py.Compile(`\b(pytest|unittest|(npm|pnpm|yarn|bun|cargo|go) (run )?test|node --test|(make|gmake|just)( -\S+| \w+=\S*)* (test|tests|check)|jest|vitest|mocha|bats|rspec|phpunit|tox|nox|(deno|dotnet|mvn|gradle|gradlew)( -\S+| \w+=\S*| clean)* test|blood test)\b`)
)

// Protect freezes the test files the checks use, and anything named by the user, so a check cannot be edited to pass.
func (s *Space) Protect(checks, patterns []string) { s.protect(checks, patterns, nil) }

// began: what the task began with; nil: not known. A test that came later is the work of the model, and perhaps not finished.
func (s *Space) protect(checks, patterns []string, began *snapshot) {
	isTest, linked := s.testsOf(checks), s.behindLinks(checks)
	if one, err := s.freeze(s.at(Settings)); err == nil && normal(s.at(Settings)) {
		s.protected[Settings] = one
	}
	for _, file := range s.FilesN(knownMany) { // not only the first 4000: with more data than that before it, the test of the person was free to change
		rel := s.Rel(file)
		later := false
		if began != nil {
			_, old := began.kept[rel]
			later = !old && !began.unseen(rel) && !slices.Contains(s.Theirs, rel)
		}
		link, behind := linked[rel]
		ofCheck := !later && (behind || isTest(rel))
		if slices.ContainsFunc(patterns, func(p string) bool { return fits(rel, p) }) ||
			ofCheck && !(s.Ordered != nil && (s.Ordered(rel) || behind && s.Ordered(link))) { // asked last: it reads each step, and with 50,000 files and 100 steps that took 20 s
			if one, err := s.freeze(file); err == nil { // what cannot be read cannot be guarded, and the model cannot read it either
				s.protected[rel] = one
			}
		}
	}
}

// Tests are those of the names that look like a test, and can be protected for it.
func Tests(names []string) []string {
	return slices.DeleteFunc(slices.Clone(names), func(rel string) bool { return testy.Search(rel) == nil && testStart.Search(rel) == nil })
}

// NamedTests are the tests in the project that these checks name.
func (s *Space) NamedTests(checks ...string) []string {
	out, named := []string{}, s.named(checks)
	for _, file := range s.FilesN(knownMany) {
		if rel := s.Rel(file); named(rel) {
			out = append(out, rel)
		}
	}
	return Tests(out)
}

// testsOf says which files are tests that these checks use.
func (s *Space) testsOf(checks []string) func(rel string) bool {
	named, runner := s.named(checks), testRunner.Search(strings.Join(checks, " ")) != nil
	return func(rel string) bool {
		return (named(rel) || runner) && testy.Search(rel) != nil || named(rel) && testStart.Search(rel) != nil
	}
}

func (s *Space) freeze(name string) (frozen, error) {
	file, err := os.Open(name)
	if err != nil {
		return frozen{}, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return frozen{}, err
	}
	mode := info.Mode().Perm()
	if h := &s.held; h.inMemory+info.Size() > mostHeld {
		if h.file == nil {
			h.file, _ = nameless()
		}
		if h.file != nil {
			if size, err := io.Copy(io.NewOffsetWriter(h.file, h.end), s.beating(file)); err == nil {
				h.end += size
				return frozen{io.NewSectionReader(h.file, h.end-size, size), size, mode}, nil
			}
			file.Seek(0, io.SeekStart) // no room on the disk: then in memory
		}
	}
	body, err := io.ReadAll(file)
	s.held.inMemory += int64(len(body))
	return frozen{bytes.NewReader(body), int64(len(body)), mode}, err
}

// beating gives signs of life while a large file is read.
func (s *Space) beating(from io.Reader) io.Reader { return beating{from, s} }

type beating struct {
	io.Reader
	s *Space
}

func (b beating) Read(into []byte) (int, error) {
	b.s.Beat(15, "tool")
	return b.Reader.Read(into)
}

// ProtectFrom is Protect for a worker that may not be the first: when an earlier one died, the model may have changed the files already.
// So they are kept in the folder kept, and taken from there the next time. What the task began with is in the folder original next to it.
func (s *Space) ProtectFrom(kept string, checks, patterns []string) error {
	s.keptIn = kept
	list := filepath.Join(kept, "list.json")
	if names, ok := readNames(list); ok {
		all := map[string]frozen{}
		for _, rel := range names {
			one, err := s.freeze(filepath.Join(kept, "files", rel))
			if err != nil {
				ok = false
				break
			}
			all[rel] = one
		}
		if ok {
			s.protected = all
			s.noSettings = exists(filepath.Join(kept, noSettings))
			return nil
		}
	}
	RemoveAll(kept)
	began, _ := readSnapshot(filepath.Join(filepath.Dir(kept), "original"))
	s.protect(checks, patterns, began)
	for _, rel := range s.Protected() {
		file, one := filepath.Join(kept, "files", rel), s.protected[rel]
		if err := os.MkdirAll(filepath.Dir(file), 0o777); err != nil {
			return err
		}
		if err := put(file, one.read(), one.mode, time.Now()); err != nil {
			return err
		}
	}
	if err := task.OpenFolder(kept); err != nil {
		return err
	}
	if _, err := os.Lstat(s.at(Settings)); os.IsNotExist(err) {
		s.noSettings = true
		if err := os.WriteFile(filepath.Join(kept, noSettings), []byte("\n"), 0o666); err != nil {
			return err
		}
	}
	return writeWhole(list, []byte(namesToJSON(s.Protected()))) // written last: no list, no copy
}

func (s *Space) IsProtected(rel string) bool {
	_, there := s.protected[rel]
	return there || isSettings(rel)
}

// ProtectsIn: a file in this folder is protected.
func (s *Space) ProtectsIn(folder string) bool {
	for rel := range s.protected {
		if strings.HasPrefix(rel, strings.TrimSuffix(folder, "/")+"/") {
			return true
		}
	}
	return false
}

// isSettings also of a file in a folder of that name, which would be made for it. A Mac does not know Untildone.conf from untildone.conf.
func isSettings(rel string) bool {
	first, _, _ := strings.Cut(rel, "/")
	return strings.EqualFold(first, Settings)
}

// refused is what the model hears when it would change a protected file.
func refused(rel, what, instead string) string {
	if isSettings(rel) {
		return "error: " + rel + " is for the settings of the user, so you cannot write, move or delete it. Leave it out."
	}
	return fmt.Sprintf("error: %s is part of the check and cannot be %s", rel, what) + instead
}

// ProtectAlso freezes more files as they are now, also for the workers to come.
func (s *Space) ProtectAlso(kept string, names []string) error {
	for _, rel := range names {
		if s.IsProtected(rel) {
			continue
		}
		one, err := s.freeze(s.at(rel))
		if err != nil {
			return err
		}
		file := filepath.Join(kept, "files", rel)
		if err := os.MkdirAll(filepath.Dir(file), 0o777); err != nil {
			return err
		}
		if err := put(file, one.read(), one.mode, time.Now()); err != nil {
			return err
		}
		s.protected[rel] = one
	}
	return writeWhole(filepath.Join(kept, "list.json"), []byte(namesToJSON(s.Protected())))
}

// Correct writes a protected file anew, and protects it as it is then.
func (s *Space) Correct(kept, rel, text string) error {
	was := s.IsProtected(rel)
	delete(s.protected, rel)
	if err := writeWhole(s.at(rel), []byte(text)); err != nil || !was {
		return err
	}
	return s.ProtectAlso(kept, []string{rel})
}

// Protected is the names, sorted.
func (s *Space) Protected() []string {
	names := []string{}
	for rel := range s.protected {
		names = append(names, rel)
	}
	slices.Sort(names)
	return names
}

// RestoreProtected brings back what was changed, and names it.
func (s *Space) RestoreProtected() ([]string, error) {
	changed := []string{}
	for _, rel := range s.Protected() {
		file, want := s.at(rel), s.protected[rel]
		if info, err := os.Lstat(file); err == nil && info.Mode().IsRegular() && info.Mode().Perm()&want.mode == want.mode && s.block(rel) == "" &&
			info.Size() == want.size && sameAs(file, s.beating(want.read())) {
			continue
		}
		delete(s.setAside, rel)
		// Writing through a link would change another file.
		err := s.makeWay(rel, s.at(aside("in-the-way")))
		if err == nil {
			err = s.keepChanged(rel, want)
		}
		if err == nil {
			err = put(file, want.read(), want.mode, time.Now())
		}
		if err != nil {
			return changed, err
		}
		changed = append(changed, rel)
	}
	if _, err := os.Lstat(s.at(Settings)); err == nil && s.noSettings { // a command made it
		if err := s.newSettingsAside(); err != nil {
			return changed, err
		}
		changed = append(changed, Settings)
	}
	return changed, s.mendKept()
}

// mendKept repairs the copies of the protected files in .untildone: what changed these files had them within reach too, and at the end of the
// run GiveBack puts the copies over the files. The supervisor has no other copy of those that ProtectAlso added.
func (s *Space) mendKept() error {
	if s.keptIn == "" {
		return nil
	}
	inTheWay := s.at(aside("in-the-way"))
	for _, rel := range s.Protected() {
		file, want := filepath.Join(s.keptIn, "files", rel), s.protected[rel]
		if info, err := os.Lstat(file); err == nil && info.Mode() == want.mode && s.block(s.Rel(file)) == "" && sameAs(file, want.read()) {
			continue
		}
		if err := s.makeWay(s.Rel(file), inTheWay); err != nil {
			return err
		}
		if err := put(file, want.read(), want.mode, time.Now()); err != nil {
			return err
		}
	}
	list := filepath.Join(s.keptIn, "list.json")
	if names, ok := readNames(list); ok && normal(list) && slices.Equal(names, s.Protected()) {
		return nil
	}
	if err := s.makeWay(s.Rel(list), inTheWay); err != nil {
		return err
	}
	return writeWhole(list, []byte(namesToJSON(s.Protected())))
}

const mostChanged = 100 // versions of one file: a program can write another text at every check

// keepChanged copies what stands in a protected file now to set-aside: it may be the work of the person, who has it open in an editor.
func (s *Space) keepChanged(rel string, want frozen) error {
	file := s.at(rel)
	if !normal(file) || sameAs(file, want.read()) {
		return nil
	}
	if info, err := os.Lstat(file); err != nil || info.Size() > copyAll || info.Mode().Perm()&0o400 == 0 {
		return nil
	}
	found, _ := filepath.Glob(globSafe(s.at(".untildone/set-aside/changed-")) + "*/" + globSafe(rel))
	if n := slices.IndexFunc(found, func(old string) bool { return same(file, old) }); n >= 0 {
		s.isKept(rel, s.Rel(found[n]))
		return nil
	}
	if len(found) >= mostChanged {
		return nil
	}
	folder := aside("changed")
	for n := 2; exists(s.at(filepath.Join(folder, rel))); n++ { // twice at the same moment
		folder = fmt.Sprintf("%s-%d", aside("changed"), n)
	}
	err := copy2(file, s.at(filepath.Join(folder, rel)))
	if err == nil {
		s.isKept(rel, filepath.Join(folder, rel))
	}
	return err
}

func (s *Space) isKept(rel, where string) {
	if s.setAside == nil {
		s.setAside = map[string]string{}
	}
	s.setAside[rel] = where
}

// aside is a new folder in set-aside.
func aside(why string) string { return ".untildone/set-aside/" + task.Dated(why) }

// SetAside is where the contents are that RestoreProtected took these files from, each as a name in the project; none for a file that was gone.
func (s *Space) SetAside(names []string) []string {
	kept := []string{}
	for _, rel := range names {
		if where := s.setAside[rel]; where != "" {
			kept = append(kept, where)
		}
	}
	return kept
}

func globSafe(path string) string {
	return strings.NewReplacer(`\`, `\\`, "*", `\*`, "?", `\?`, "[", `\[`).Replace(path)
}

func (s *Space) newSettingsAside() error {
	folder := aside("settings")
	s.isKept(Settings, filepath.Join(folder, Settings))
	return setAside(s.at(Settings), s.at(folder), Settings)
}

// fits also takes a name as it is: [1] in a pattern means the letter 1, so "TASK [1].md" did not fit itself, and neither did ./data/keep.csv.
func fits(rel, pattern string) bool {
	return fnmatch(rel, pattern) || rel == path.Clean(pattern) || fnmatch(rel, strings.TrimPrefix(pattern, "./"))
}

// fnmatch is Python's: * and ? also match a slash.
func fnmatch(name, pattern string) bool { return glob([]rune(name), []rune(pattern)) }

func glob(name, pattern []rune) bool {
	for len(pattern) > 0 {
		if pattern[0] == '*' {
			for i := 0; i <= len(name); i++ {
				if glob(name[i:], pattern[1:]) {
					return true
				}
			}
			return false
		}
		if len(name) == 0 {
			return false
		}
		size := 1
		switch pattern[0] {
		case '?':
		case '[':
			end := 1
			if end < len(pattern) && pattern[end] == '!' {
				end++
			}
			if end < len(pattern) && pattern[end] == ']' {
				end++
			}
			for end < len(pattern) && pattern[end] != ']' {
				end++
			}
			if end >= len(pattern) { // no end: a plain bracket
				if name[0] != '[' {
					return false
				}
				break
			}
			if !inSet(name[0], pattern[1:end]) {
				return false
			}
			size = end + 1
		default:
			if name[0] != pattern[0] {
				return false
			}
		}
		name, pattern = name[1:], pattern[size:]
	}
	return len(name) == 0
}

func inSet(c rune, set []rune) bool {
	not := set[0] == '!'
	if not {
		set = set[1:]
	}
	for i := 0; i < len(set); i++ {
		if i+2 < len(set) && set[i+1] == '-' {
			if set[i] <= c && c <= set[i+2] {
				return !not
			}
			i += 2
		} else if set[i] == c {
			return !not
		}
	}
	return not
}
