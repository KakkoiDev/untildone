package engine

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
	"time"
)

const (
	largest   = 16 << 20 // of a file that is read as a whole
	chunk     = 256 << 10
	journalMB = 1 << 20 // of the journal and of the transcript on the first call; later up to twice as much per call
	talkMB    = 4 << 20
)

// same: nothing was written since. The engine replaces its files, so the file itself counts too.
func same(a, b os.FileInfo) bool {
	return a != nil && b != nil && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime()) && os.SameFile(a, b)
}

// stat is nil without error for a file that is not there. Only real files: opening a pipe would wait for ever.
func stat(path string) (os.FileInfo, error) {
	info, err := os.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist) || err != nil && strings.HasSuffix(err.Error(), "not a directory"):
		return nil, nil
	case err != nil:
		return nil, problem(path, err)
	case !info.Mode().IsRegular():
		return nil, fmt.Errorf("%s is not a file", path)
	}
	return info, nil
}

func readAll(path string, most int64) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, problem(path, err)
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, most+1))
	if err != nil {
		return nil, problem(path, err)
	}
	if int64(len(data)) > most {
		return nil, fmt.Errorf("%s is too large to be read (more than %d MB)", path, most>>20)
	}
	return data, nil
}

func problem(path string, err error) error {
	if errors.Is(err, fs.ErrPermission) {
		return fmt.Errorf("no permission for %s", path)
	}
	var inner *fs.PathError
	if errors.As(err, &inner) {
		err = inner.Err
	}
	return fmt.Errorf("%s: %w", path, err)
}

// lines is what lines() found: whole lines and where the next call goes on.
type lines struct {
	data    []byte
	next    int64
	skipped int64 // bytes left out at the start of a long file
	long    int64 // the length of one line that is too long to be read
}

type quiet struct {
	info  os.FileInfo
	after int64
}

// lines reads the complete lines from `after` on, but only the last `most` bytes on the first call and never more than twice that.
func (l *Local) lines(path string, after, most int64) (lines, error) {
	info, err := stat(path)
	if err != nil {
		return lines{next: after}, err
	}
	if info == nil || info.Size() == 0 {
		return lines{}, nil
	}
	size := info.Size()
	if after < 0 || after > size {
		after = 0
	}
	if q := l.quiet[path]; after == size || q.after == after && same(q.info, info) {
		return lines{next: after}, nil
	}
	file, err := os.Open(path)
	if err != nil {
		return lines{next: after}, problem(path, err)
	}
	defer file.Close()

	out, start := lines{next: after}, after
	if after > 0 {
		one := []byte{0}
		if _, err := file.ReadAt(one, after-1); err != nil || one[0] != '\n' {
			return lines{}, nil // another file than the one this position belongs to
		}
	} else if size > most {
		start = size - most
	}
	data := make([]byte, min(size-start, 2*most))
	n, err := file.ReadAt(data, start)
	if err != nil && err != io.EOF {
		return out, problem(path, err)
	}
	data = data[:n]
	if after == 0 && start > 0 {
		cut := bytes.IndexByte(data, '\n') + 1
		data, start = data[cut:], start+int64(cut)
		out.skipped = start
	}
	if end := bytes.LastIndexByte(data, '\n'); end >= 0 {
		out.data, out.next = data[:end+1], start+int64(end)+1
		return out, nil
	}
	at := start + int64(len(data))
	for buf := make([]byte, chunk); at < size; at += int64(n) {
		n, _ = file.ReadAt(buf, at)
		if end := bytes.IndexByte(buf[:n], '\n'); end >= 0 {
			out.next = at + int64(end) + 1
			out.long = out.next - start
			return out, nil
		}
		if n == 0 {
			break
		}
	}
	l.quiet[path] = quiet{info, after} // the line is still being written
	return lines{next: after}, nil
}

// tally counts the rescues of a journal a little at a time, and only what is new.
type tally struct {
	info     os.FileInfo
	at       int64
	n        int
	skipping bool // inside a line that is too long
	whole    bool // all there was then is counted
}

func (l *Local) rescues(path string) int {
	info, err := stat(path)
	if err != nil || info == nil {
		delete(l.tallies, path)
		return 0
	}
	t := l.tallies[path]
	if t == nil || !os.SameFile(t.info, info) || info.Size() < t.at {
		t = &tally{}
		l.tallies[path] = t
	}
	if t.whole && same(t.info, info) {
		return t.n
	}
	if l.spent > l.patience {
		return t.n // the next call goes on
	}
	started, before := time.Now(), l.spent
	defer func() { l.spent = before + time.Since(started) }()
	file, err := os.Open(path)
	if err != nil {
		return t.n
	}
	defer file.Close()
	t.info, t.whole = info, false
	for {
		n, err := file.ReadAt(l.buffer, t.at)
		data := l.buffer[:n]
		for {
			end := bytes.IndexByte(data, '\n')
			if end < 0 {
				break
			}
			if !t.skipping {
				t.n += rescuesIn(data[:end])
			}
			t.skipping = false
			t.at += int64(end) + 1
			data = data[end+1:]
		}
		if len(data) == len(l.buffer) {
			t.skipping = true
			t.at += int64(len(data))
		}
		if err != nil {
			t.whole = true
			return t.n
		}
		if before+time.Since(started) > l.patience {
			return t.n
		}
	}
}
