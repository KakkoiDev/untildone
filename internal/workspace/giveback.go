package workspace

import (
	"bytes"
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
	s := New(root, nil, 0)
	frozen := s.at(".untildone/protected")
	names, ok := readNames(filepath.Join(frozen, "list.json"))
	if !ok {
		RemoveAll(frozen)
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
		one, err := freeze(filepath.Join(frozen, "files", rel))
		if err != nil {
			whole = false
			continue
		}
		path := s.at(rel)
		if normal(path) && s.block(rel) == "" {
			if sameAs(path, bytes.NewReader(one.body)) {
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
			err = put(path, bytes.NewReader(one.body), one.mode, time.Now())
		}
		if err != nil {
			whole = false
			continue
		}
		undone = append(undone, rel)
	}
	made := s.at(Settings)
	if _, err := os.Lstat(made); err == nil && exists(filepath.Join(frozen, noSettings)) {
		if alive > 0 && changed(made) > alive {
			users = append(users, Settings)
		} else if s.newSettingsAside() == nil {
			undone = append(undone, Settings)
		} else {
			whole = false
		}
	}
	if whole { // else there is a next time
		RemoveAll(frozen)
	}
	return undone, users, s.in(folder, append(undone, Settings))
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
func changed(path string) int64 {
	var stat unix.Stat_t
	if unix.Lstat(path, &stat) != nil {
		return 0
	}
	return stat.Ctim.Nano()
}
