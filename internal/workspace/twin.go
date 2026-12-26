package workspace

import (
	"errors"
	"os"
)

const (
	twinFiles = 1000
	twinBytes = 50_000_000
)

// Twin copies the project to another folder, to try something there that must not happen to the files of the user.
func (s *Space) Twin(where string) (*Space, error) {
	if err := removeAll(where); err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	files := s.FilesN(twinFiles + 1)
	if len(files) > twinFiles {
		return nil, errors.New("too many files")
	}
	if err := os.MkdirAll(where, 0o777); err != nil {
		return nil, err
	}
	twin := New(where, s.Prefix, s.Timeout)
	twin.Beat, twin.Running, twin.OnChild = s.Beat, s.Running, s.OnChild
	for _, folder := range s.Folders() {
		if err := os.MkdirAll(twin.at(folder), 0o777); err != nil {
			return nil, err
		}
	}
	total := int64(0)
	for _, path := range files {
		info, err := os.Stat(path)
		if err != nil {
			return nil, err
		}
		if total += info.Size(); total > twinBytes {
			return nil, errors.New("too large")
		}
		if err := copy2(path, twin.at(s.Rel(path))); err != nil {
			return nil, err
		}
	}
	return twin, nil
}

// Same says whether two files have the same content.
func Same(a, b string) bool { return same(a, b) }
