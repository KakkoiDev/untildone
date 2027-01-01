package workspace

import (
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"
)

// GiveBack undoes what the model did to protected files since the last check, after the last worker of a run. The next run takes them as
// they are then, because the user may change them in between. The changed version goes to .untildone/set-aside.
//
// When everything was killed at once, this happens at the start of the next run: with later, a file that was changed after the last sign
// of life is the user's and stays. Both are named, and kept
// is where the changed versions are.
func GiveBack(root string, later bool) (undone, users, kept []string) {
	UndoTrial(root, later)
	s := New(root, nil, 0)
	from := s.at(".untildone/protected")
	names, ok := readNames(filepath.Join(from, "list.json"))
	if !ok {
		RemoveAll(from)
		return nil, nil, nil
	}
	alive := int64(0) // without a sign of life nobody can say whose a change is. Then it is undone: nothing is lost
	if later {
		if last := changed(s.at(".untildone/heartbeat.json")); last > 0 {
			alive = last + int64(2*time.Second)
		}
	}
	folder := aside("protected")
	aside, whole := s.at(folder), true
	for _, rel := range names {
		copied := filepath.Join(from, "files", rel)
		info, err := os.Stat(copied)
		if err != nil || !info.Mode().IsRegular() {
			whole = false
			continue
		}
		one := frozen{onDisk(copied), info.Size(), info.Mode().Perm()}
		path := s.at(rel)
		if normal(path) && s.block(rel) == "" {
			if sameAs(path, one.read()) {
				continue
			}
			if alive > 0 && changed(path) > alive {
				users = append(users, rel)
				continue
			}
			err = setAside(path, aside, rel)
		}
		if err == nil {
			err = s.makeWay(rel, aside)
		}
		if err == nil {
			err = put(path, one.read(), one.mode, time.Now())
		}
		if err != nil {
			whole = false
			continue
		}
		undone = append(undone, rel)
	}
	made := s.at(Settings)
	if _, err := os.Lstat(made); err == nil && exists(filepath.Join(from, noSettings)) {
		if alive > 0 && changed(made) > alive {
			users = append(users, Settings)
		} else if s.newSettingsAside() == nil {
			undone = append(undone, Settings)
		} else {
			whole = false
		}
	}
	if whole { // else there is a next time
		RemoveAll(from)
	}
	return undone, users, s.in(folder, append(undone, Settings))
}

// Trying holds the files as they were while a check that the model proposed is tried in a run: the run can be stopped or killed in the middle.
const Trying = ".untildone/trying"

// UndoTrial undoes what such a trial did when it was cut off. With later, what was changed after the last sign of life is the user's (Between).
func UndoTrial(root string, later bool) {
	s := New(root, nil, 0)
	where := s.at(Trying)
	if _, ok := readSnapshot(where); !ok {
		return
	}
	if later {
		s.Renew(where, s.Between(true))
	}
	if _, err := s.BackTo(where, s.at(aside("trial")), true); err == nil { // else there is a next time
		RemoveAll(where)
	}
}

// In are those of the names that are in this folder of the project, each with it.
func (s *Space) in(folder string, names []string) []string {
	found := []string{}
	for _, name := range names {
		if path := filepath.Join(folder, name); exists(s.at(path)) {
			found = append(found, path)
		}
	}
	return found
}

// changed is when the file last changed, 0 if it is not there. Not the time that `touch` and `cp -p` can set.
// Changed is the time of the last change of any kind to a file; no command can set it.
func Changed(path string) int64 { return changed(path) }

func changed(path string) int64 {
	var stat unix.Stat_t
	if unix.Lstat(path, &stat) != nil {
		return 0
	}
	return stat.Ctim.Nano()
}
