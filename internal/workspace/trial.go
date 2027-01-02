package workspace

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Trial is the project as it is now, so that a command can be tried in it and leaves nothing behind.
//
// Why not something that is there already: in a Twin a check has other answers than in the project (no .git, no node_modules, none at
// all above 1000 files), so good checks would be refused. Save and BackTo are for the work of a step: they pass over links, rights and
// dist/ or .pytest_cache/ that is new, copy nothing above 5 MB, take back no new file above 4000 files, and keep their copy in
// .untildone, which the command can reach. RestoreProtected knows only the files of the checks.
//
// The copy is made before every trial, for nobody knows what a command will write. It costs about as much as one more Fingerprint. That
// nothing was changed, the usual case, is seen from sizes and times, without reading a file again.
type Trial struct {
	s      *Space
	where  string // the copies; outside the project, out of reach of `git clean -fdx`
	began  time.Time
	was    map[string]found
	names  []string // of was: a folder before what is in it
	closed []string // folders that could not be read
	whole  bool     // was has every name; else nobody can say what is new
	lock   sync.Mutex
	over   bool
}

// found is one name in the project.
type found struct {
	info   fs.FileInfo
	time   int64  // of the last change of any kind; no command can set it
	link   string // where it leads
	copied bool
}

// rights that chmod sets
const rights = fs.ModePerm | fs.ModeSetuid | fs.ModeSetgid | fs.ModeSticky

// trials is where the copies are made. Nobody empties it, so each trial clears what dead ones left there.
var trials = "/var/tmp" // /tmp can be memory

// Try copies the project aside. The trial has to be ended with End. OnTrial hears of it before the copying.
func (s *Space) Try() (*Trial, error) {
	where, err := os.MkdirTemp(trials, "untildone-")
	if err != nil {
		if where, err = os.MkdirTemp("", "untildone-"); err != nil {
			return nil, err
		}
	}
	if filepath.Dir(where) == trials { // elsewhere other folders of ours have such names, and live for days
		os.WriteFile(filepath.Join(where, "owner"), []byte(owner(os.Getpid())), 0o666)
		clearDead(where)
	}
	t := &Trial{s: s, where: where, began: time.Now()}
	t.lock.Lock() // who stops the program meanwhile waits until the copy is whole
	defer t.lock.Unlock()
	s.OnTrial(t)
	t.was, t.names, t.closed, t.whole = s.everything()
	room, files, unsaid := int64(copyAll), 0, int64(0)
	for _, rel := range t.names {
		one := t.was[rel]
		if !one.info.Mode().IsRegular() || files >= copyMany || one.info.Size() > room {
			continue
		}
		if copy2(s.at(rel), t.copy(rel)) != nil { // not readable, or no room: named when it changes
			continue
		}
		one.copied = true
		t.was[rel] = one
		files, room = files+1, room-one.info.Size()
		if unsaid += one.info.Size() + 10_000; unsaid > 20_000_000 { // or the worker is silent for too long
			s.Beat(15, "tool")
			unsaid = 0
		}
	}
	return t, nil
}

func (t *Trial) copy(rel string) string { return filepath.Join(t.where, "files", rel) }

var trialName = regexp.MustCompile(`^untildone-[0-9]+$`)

// owner is what a copy says about who made it: the process, and the machine, as two containers can share a folder and not their processes.
func owner(pid int) string {
	host, _ := os.Hostname()
	return strconv.Itoa(pid) + "\n" + host + "\n"
}

// clearDead removes the copies of trials whose process is gone: a worker that is killed in the middle of one cannot end it, and left up
// to 200 MB each time. A copy that does not say whose it is comes from an older version, when it is a day old and holds nothing but files/.
func clearDead(own string) {
	entries, _ := os.ReadDir(filepath.Dir(own))
	for _, e := range entries {
		path := filepath.Join(filepath.Dir(own), e.Name())
		if !e.IsDir() || !trialName.MatchString(e.Name()) || path == own {
			continue
		}
		if whose, err := os.ReadFile(filepath.Join(path, "owner")); err == nil {
			pid, _ := strconv.Atoi(strings.SplitN(string(whose), "\n", 2)[0])
			if pid <= 0 || string(whose) != owner(pid) || syscall.Kill(pid, 0) != syscall.ESRCH {
				continue // it lives, or it is of another machine, or one cannot tell
			}
		} else if info, bad := e.Info(); !errors.Is(err, fs.ErrNotExist) || bad != nil || time.Since(info.ModTime()) < 24*time.Hour || !onlyFiles(path) {
			continue
		}
		RemoveAll(path)
	}
}

// onlyFiles: the folder holds what a trial of an older version left, and nothing else. Other folders of ours have such names, too.
func onlyFiles(path string) bool {
	inside, err := os.ReadDir(path)
	return err == nil && (len(inside) == 0 || len(inside) == 1 && inside[0].Name() == "files" && inside[0].IsDir())
}

// End gives the room back.
func (t *Trial) End() {
	t.lock.Lock()
	defer t.lock.Unlock()
	t.over = true
	RemoveAll(t.where)
}

// leftOut: a folder that is no part of the work. That it is there counts, what is in it does not.
func leftOut(name string) bool { return skip[name] || strings.HasSuffix(name, ".egg-info") }

// everything is each name in the project, except our own records.
func (s *Space) everything() (all map[string]found, names, closed []string, whole bool) {
	all, whole = map[string]found{}, true
	add := func(rel string) (info fs.FileInfo) {
		info, err := os.Lstat(s.at(rel))
		if _, known := all[rel]; err != nil || known {
			return info
		}
		if len(names) >= knownMany {
			whole = false
			return nil
		}
		one := found{info: info, time: changed(s.at(rel))}
		if info.Mode()&fs.ModeSymlink != 0 {
			one.link, _ = os.Readlink(s.at(rel))
		}
		all[rel], names = one, append(names, rel)
		return info
	}
	var enter func(rel string)
	enter = func(rel string) {
		entries, err := os.ReadDir(s.at(rel))
		if err != nil {
			closed = append(closed, rel)
		}
		for _, e := range entries {
			name := filepath.Join(rel, e.Name())
			if name == ".untildone" {
				continue
			}
			if info := add(name); info != nil && info.IsDir() && !leftOut(e.Name()) {
				enter(name)
			}
		}
	}
	add(".")
	enter(".")
	for _, rel := range s.wanted { // see LookAt
		if s.block(rel) == "" {
			if info := add(rel); info != nil && info.IsDir() {
				enter(rel)
			}
		}
	}
	return all, names, closed, whole
}

// touched: may this be another than before? A file that was written in the last seconds before the trial can be written again without
// a new time, because the clock of a disk goes in steps.
func (t *Trial) touched(was, now found) bool {
	if was.info.IsDir() {
		return !os.SameFile(was.info, now.info) || was.info.Mode() != now.info.Mode()
	}
	return !os.SameFile(was.info, now.info) || was.time != now.time || was.info.Mode() != now.info.Mode() || was.info.Size() != now.info.Size() ||
		!was.info.ModTime().Equal(now.info.ModTime()) || now.time > t.began.Add(-2*time.Second).UnixNano()
}

// PutBack makes the project what it was before the trial and names what was new, changed or gone. What a command wrote goes to aside and
// is not deleted, because the user may have saved a file in the same moment. lost is what could not be put back: a file without a copy
// (above 200 MB or 20,000 files in all, not readable), and dist/, node_modules/ and the like when they are gone.
func (t *Trial) PutBack(aside string) (undone, lost []string) {
	t.lock.Lock()
	defer t.lock.Unlock()
	if t.over {
		return nil, nil
	}
	t.over = true
	now, _, _, _ := t.s.everything()
	same := len(now) == len(t.was)
	for rel, one := range t.was {
		later, there := now[rel]
		same = same && there && !t.touched(one, later)
	}
	if same {
		return nil, nil
	}
	note := func(err error, rel string) bool {
		list := &undone
		if err != nil {
			list = &lost
		}
		if !slices.Contains(*list, rel) {
			*list = append(*list, rel)
		}
		return err == nil
	}

	// The folders first, so that everything has its place, and with all rights for the owner as long as this takes.
	for _, rel := range t.names {
		if one := t.was[rel]; one.info.IsDir() {
			info, err := os.Lstat(t.s.at(rel))
			if err == nil && !info.IsDir() {
				note(t.away(rel, aside), rel)
			}
			if leftOut(filepath.Base(rel)) {
				continue // an empty one would be a lie, see the end
			}
			if err != nil || !info.IsDir() {
				note(os.Mkdir(t.s.at(rel), 0o777), rel)
			} else if info.Mode() != one.info.Mode() {
				note(nil, rel)
			}
			if err := open(t.s.at(rel)); err != nil {
				note(err, rel)
			}
		}
	}
	now, names, _, _ := t.s.everything()

	// What has no copy was perhaps only moved.
	for _, rel := range t.names {
		one := t.was[rel]
		if _, there := now[rel]; there || one.copied || one.info.Mode()&fs.ModeSymlink != 0 || one.info.IsDir() && !leftOut(filepath.Base(rel)) {
			continue
		}
		for _, name := range names {
			if _, old := t.was[name]; !old && os.SameFile(one.info, now[name].info) {
				os.MkdirAll(filepath.Dir(t.s.at(rel)), 0o777)
				note(os.Rename(t.s.at(name), t.s.at(rel)), rel)
				break
			}
		}
	}

	var folders []string // new ones that had to be emptied one by one
	gone := ""
	for _, rel := range names {
		_, old := t.was[rel]
		info, err := os.Lstat(t.s.at(rel))
		if old || !t.whole || err != nil || gone != "" && strings.HasPrefix(rel, gone+"/") || slices.ContainsFunc(t.closed, func(folder string) bool {
			return folder == "." || strings.HasPrefix(rel, folder+"/")
		}) {
			continue
		}
		if err = t.away(rel, aside); err == nil {
			gone = rel
		} else if info.IsDir() {
			folders = append(folders, rel)
			continue
		} else if !info.Mode().IsRegular() {
			err = os.Remove(t.s.at(rel)) // a pipe does not go to another disk
		}
		note(err, rel)
	}
	slices.Reverse(folders)
	for _, rel := range folders {
		note(os.Remove(t.s.at(rel)), rel)
	}

	for _, rel := range t.names {
		one, path := t.was[rel], t.s.at(rel)
		if later, there := now[rel]; one.info.IsDir() || there && !t.touched(one, later) {
			continue
		}
		info, err := os.Lstat(path)
		switch {
		case one.info.Mode()&fs.ModeSymlink != 0:
			if to, bad := os.Readlink(path); bad == nil && to == one.link {
				continue
			}
			if err == nil && !note(t.away(rel, aside), rel) {
				continue
			}
			note(os.Symlink(one.link, path), rel)
			continue
		case one.copied:
			if (err != nil || !info.Mode().IsRegular() || !t.sameAsCopy(rel)) && !note(t.bring(rel, aside), rel) {
				continue
			}
		case err != nil || !os.SameFile(one.info, info) || info.Size() != one.info.Size() || !info.ModTime().Equal(one.info.ModTime()):
			note(fs.ErrNotExist, rel)
			continue
		}
		if info, err = os.Lstat(path); err == nil && info.Mode() != one.info.Mode() {
			note(os.Chmod(path, one.info.Mode()&rights), rel)
		}
		if err == nil && !info.ModTime().Equal(one.info.ModTime()) { // `make` goes by it
			os.Chtimes(path, one.info.ModTime(), one.info.ModTime())
		}
	}
	for _, rel := range slices.Backward(t.names) { // the rights of the folders at the end: in one that is read-only nothing can be put back
		if one := t.was[rel]; one.info.IsDir() {
			info, err := os.Lstat(t.s.at(rel))
			if err != nil {
				note(err, rel)
			} else if info.Mode() != one.info.Mode() {
				if err := os.Chmod(t.s.at(rel), one.info.Mode()&rights); err != nil {
					note(err, rel)
				}
			}
		}
	}
	slices.Sort(undone)
	slices.Sort(lost)
	return slices.DeleteFunc(undone, func(rel string) bool { return slices.Contains(lost, rel) }), lost
}

// away moves what a command left to aside.
func (t *Trial) away(rel, aside string) error {
	if info, err := os.Lstat(t.s.at(rel)); err == nil && info.IsDir() {
		open(t.s.at(rel)) // a folder without rights cannot be moved
	}
	return setAside(t.s.at(rel), aside, rel)
}

func (t *Trial) sameAsCopy(rel string) bool {
	path := t.s.at(rel)
	if same(path, t.copy(rel)) {
		return true
	}
	info, err := os.Lstat(path)
	if err != nil || info.Mode().Perm()&0o400 != 0 {
		return false
	}
	os.Chmod(path, info.Mode().Perm()|0o600) // it could not be read; its rights are put back after this
	return same(path, t.copy(rel))
}

// bring puts the copy in its place. What is there goes aside only when the new file is ready.
func (t *Trial) bring(rel, aside string) error {
	path := t.s.at(rel)
	os.MkdirAll(filepath.Dir(path), 0o777) // in dist/, which is not looked at as a whole
	ready, err := os.CreateTemp(filepath.Dir(path), ".untildone-")
	if err != nil {
		return err
	}
	ready.Close()
	defer os.Remove(ready.Name())
	if err := copy2(t.copy(rel), ready.Name()); err != nil {
		return err
	}
	if _, err := os.Lstat(path); err == nil {
		if err := t.away(rel, aside); err != nil {
			return err
		}
	}
	return os.Rename(ready.Name(), path)
}
