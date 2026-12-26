package task

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"syscall"

	"github.com/KakkoiDev/untildone/internal/py"
)

// Row is one task in line.
type Row struct {
	ID     int    `json:"id"`
	Task   string `json:"task"`
	Dir    string `json:"dir"`
	Check  string `json:"check"`
	Status string `json:"status"` // waiting, running, finished, failed
	Rounds int    `json:"rounds"`
	Errors int    `json:"errors"`
	Result string `json:"result"`
	First  bool   `json:"first"`

	read *py.Object
}

// Queue is the file with the tasks that wait in line for one model.
type Queue struct{ Path string }

// OpenQueue uses UNTILDONE_QUEUE or ~/.untildone/queue.json when no path is given.
func OpenQueue(path string) (*Queue, error) {
	if path == "" {
		path = os.Getenv("UNTILDONE_QUEUE")
	}
	if path == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		path = filepath.Join(home, ".untildone", "queue.json")
	}
	return &Queue{path}, os.MkdirAll(filepath.Dir(path), 0o777)
}

// ErrLocked means that another process holds the lock.
var ErrLocked = errors.New("locked by another process")

// Lock opens the file and locks it for this process until it is closed. Without wait it gives ErrLocked at once.
// It is the lock the Python program uses, so both see each other.
func Lock(path string, wait bool) (*os.File, error) {
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_APPEND, 0o666)
	if err != nil {
		return nil, err
	}
	how := syscall.LOCK_EX
	if !wait {
		how |= syscall.LOCK_NB
	}
	for {
		err = syscall.Flock(int(file.Fd()), how)
		if err != syscall.EINTR {
			break
		}
	}
	if err != nil {
		file.Close()
		if err == syscall.EWOULDBLOCK {
			err = ErrLocked
		}
		return nil, err
	}
	return file, nil
}

// Change reads, edits and writes under a lock, so `add` and a running queue never overwrite each other.
func (q *Queue) Change(edit func(rows *[]*Row)) error {
	lock, err := Lock(WithSuffix(q.Path, ".lock"), true)
	if err != nil {
		return err
	}
	defer lock.Close()
	rows, err := q.Rows()
	if err != nil {
		return err
	}
	edit(&rows)
	return WriteJSON(q.Path, rows)
}

// Rows is empty when there is no file yet. A damaged file is an error: taken as empty, the next change would delete every task.
func (q *Queue) Rows() ([]*Row, error) {
	data, err := os.ReadFile(q.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return []*Row{}, nil
	} else if err != nil {
		return nil, err
	}
	value, err := py.Loads(string(data))
	list, ok := value.([]any)
	rows := []*Row{}
	for _, item := range list {
		read, _ := item.(*py.Object)
		if !fits(read, "id", int64(0), "task", "", "dir", "", "status", "") {
			ok = false
			break
		}
		row := &Row{}
		fill(reflect.ValueOf(row).Elem(), read)
		rows = append(rows, row)
	}
	if err != nil || !ok {
		return nil, fmt.Errorf("%s is damaged; repair it, or move it away to begin with an empty line", q.Path)
	}
	return rows, nil
}

func (q *Queue) Add(task, folder, check string, first bool) (int, error) {
	number := 1
	err := q.Change(func(rows *[]*Row) {
		for _, row := range *rows {
			number = max(number, row.ID+1)
		}
		*rows = append(*rows, &Row{ID: number, Task: task, Dir: folder, Check: check, Status: "waiting", First: first})
	})
	return number, err
}

func (q *Queue) Update(number int, edit func(*Row)) error {
	return q.Change(func(rows *[]*Row) {
		for _, row := range *rows {
			if row.ID == number {
				edit(row)
			}
		}
	})
}

// Remove says how many rows are gone.
func (q *Queue) Remove(number int) (int, error) {
	gone := 0
	err := q.Change(func(rows *[]*Row) {
		before := len(*rows)
		*rows = slices.DeleteFunc(*rows, func(r *Row) bool { return r.ID == number })
		gone = before - len(*rows)
	})
	return gone, err
}

// Next is the waiting task with the fewest turns in line so far, or nil. Tasks of one folder never overtake each other.
func (q *Queue) Next() (*Row, error) {
	busy := map[string]bool{}
	var best *Row
	rows, err := q.Rows()
	for _, row := range rows {
		if row.Status != "waiting" && row.Status != "running" {
			continue
		}
		if !busy[row.Dir] && (best == nil || before(row, best)) {
			best = row
		}
		busy[row.Dir] = true
	}
	return best, err
}

func before(a, b *Row) bool {
	if a.Rounds != b.Rounds {
		return a.Rounds < b.Rounds
	}
	if a.First != b.First {
		return a.First
	}
	return a.ID < b.ID
}

func (q *Queue) Show() (string, error) {
	rows, err := q.Rows()
	if err != nil {
		return "", err
	}
	finished := 0
	out := []string{""}
	for _, r := range rows {
		mark, again, result := " ", "", r.Result
		switch r.Status {
		case "finished":
			mark = "x"
			finished++
		case "failed":
			mark = "!"
		case "running":
			mark = ">"
		}
		if r.Rounds != 0 {
			again = fmt.Sprintf(", %d times back in line", r.Rounds)
		}
		if result == "" {
			result = r.Status
		}
		out = append(out, fmt.Sprintf("  [%s] %d. %s  in %s  %s%s", mark, r.ID, py.Head(strings.Join(py.Split(r.Task), " "), 80), r.Dir, result, again))
	}
	out[0] = fmt.Sprintf("%d/%d tasks finished", finished, len(rows))
	return strings.Join(out, "\n"), nil
}
