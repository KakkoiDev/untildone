package task

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/KakkoiDev/untildone/internal/py"
)

// Row is one task in line.
type Row struct {
	ID     int     `json:"id"`
	Added  float64 `json:"added"` // when; 0 in a file of an older version
	Task   string  `json:"task"`
	Dir    string  `json:"dir"`
	Check  string  `json:"check"`
	Status string  `json:"status"` // waiting, running, finished, failed
	Rounds int     `json:"rounds"`
	Errors int     `json:"errors"`
	Result string  `json:"result"`
	First  bool    `json:"first"`
	Place  int     `json:"place"`  // set by a move, below 0; 0: behind those, in the order of the other fields
	Begun  bool    `json:"begun"`  // a runner has taken it at least once
	Record float64 `json:"record"` // when the record in the folder began that its last run wrote; 0: none yet, or an older version

	read *py.Object
}

// Queue is the file with the tasks that wait in line for one model.
type Queue struct {
	Path string
	Say  func(string) // hears of a repair; may be nil

	known []byte // the file as this process last saw it whole, and its time
	when  time.Time
}

// settle is how long a file that cannot be read may still be on its way.
var settle = 2 * time.Second

// OpenQueue uses UNTILDONE_QUEUE or ~/.untildone/queue.json when no path is given.
func OpenQueue(path string) (*Queue, error) {
	if path == "" {
		path = os.Getenv("UNTILDONE_QUEUE")
	}
	if path == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, errors.New("there is no home folder, where the queue would be; name a file for it in UNTILDONE_QUEUE")
		}
		path = filepath.Join(home, ".untildone", "queue.json")
	}
	return &Queue{Path: path}, os.MkdirAll(filepath.Dir(path), 0o777)
}

// ErrLocked means that another process holds the lock.
var ErrLocked = errors.New("locked by another process")

// Lock opens the file and locks it for this process until it is closed. Without wait it gives ErrLocked at once.
// It is the lock the Python program uses, so both see each other.
func Lock(path string, wait bool) (*os.File, error) {
	how := syscall.LOCK_EX
	if !wait {
		how |= syscall.LOCK_NB
	}
	return flock(path, os.O_CREATE, how)
}

// IsHeld says whether a process holds the lock. Who asks shares it for a moment with all others who ask, so nobody takes one of them for the
// holder: the number in the file of a killed runner was then taken for that of a living one, and `queue stop` ended whoever had got it since.
func IsHeld(path string) bool {
	file, err := flock(path, 0, syscall.LOCK_SH|syscall.LOCK_NB)
	if err == nil {
		file.Close()
	}
	return errors.Is(err, ErrLocked)
}

func flock(path string, create, how int) (*os.File, error) {
	file, err := os.OpenFile(path, os.O_RDWR|os.O_APPEND|create, 0o666)
	if err != nil {
		return nil, err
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

// LockSoon is Lock for who means to keep it. Somebody who only looks whether it is held takes it for a moment, too: `untildone queue` does
// that with the lock of the runner and of a run, and a runner that started just then was refused.
func LockSoon(path string) (*os.File, error) {
	for end := time.Now().Add(500 * time.Millisecond); ; time.Sleep(10 * time.Millisecond) {
		if file, err := Lock(path, false); !errors.Is(err, ErrLocked) || time.Now().After(end) {
			return file, err
		}
	}
}

// WriteRows writes the file of a queue. A test puts a full disk here.
var WriteRows = WriteJSON

// Change reads, edits and writes under a lock, so `add` and a running queue never overwrite each other.
func (q *Queue) Change(edit func(rows *[]*Row)) error {
	return q.changeIf(func(rows *[]*Row) error { edit(rows); return nil })
}

// changeIf is Change that writes nothing when edit gives an error. Then edit must leave the rows as they are.
func (q *Queue) changeIf(edit func(rows *[]*Row) error) error {
	lock, err := q.lock()
	if err != nil {
		return err
	}
	defer lock.Close()
	rows, repaired, err := q.settled()
	if err != nil {
		return err
	}
	no := edit(&rows)
	if no != nil && !repaired {
		return no
	}
	if err := q.write(rows); err != nil {
		return err
	}
	return no
}

// Rows is empty when there is no file yet. A damaged file is repaired, or it is an error: taken as empty, the next change would delete every task.
func (q *Queue) Rows() ([]*Row, error) {
	if rows, err := q.read(); !errors.As(err, new(*damaged)) {
		return rows, err
	}
	lock, err := q.lock()
	if err != nil {
		return nil, err
	}
	defer lock.Close()
	rows, repaired, err := q.settled()
	if err == nil && repaired {
		err = q.write(rows)
	}
	return rows, err
}

func (q *Queue) lock() (*os.File, error) {
	os.MkdirAll(filepath.Dir(q.Path), 0o777) // somebody can delete the folder while the queue runs
	return Lock(WithSuffix(q.Path, ".lock"), true)
}

// write keeps a second copy for settled. That one goes first: it is never older than the file.
func (q *Queue) write(rows []*Row) error {
	if err := WriteRows(WithSuffix(q.Path, ".last"), rows); err != nil {
		return err
	}
	return WriteRows(q.Path, rows)
}

type damaged struct {
	path string
	data []byte
}

func (d *damaged) Error() string {
	return d.path + " is damaged; repair it, or move it away to begin with an empty line"
}

// read remembers what it saw: a running queue goes on when its file is gone.
func (q *Queue) read() ([]*Row, error) {
	data, when, err := readWithTime(q.Path)
	if errors.Is(err, fs.ErrNotExist) {
		if q.known == nil {
			return []*Row{}, nil
		}
		if rows := q.lastGood(); rows != nil {
			return rows, nil
		}
		return []*Row{}, nil
	} else if err != nil {
		return nil, err
	}
	rows := parseRows(data)
	if rows == nil {
		return nil, &damaged{q.Path, data}
	}
	q.known, q.when = data, when
	return rows, nil
}

// settled gives an editor that is still writing a moment. After that the line is what it was before the damage, and the damaged file
// stays under another name. It says whether it did that. Only under the lock.
func (q *Queue) settled() ([]*Row, bool, error) {
	for end := time.Now().Add(settle); ; time.Sleep(settle / 40) {
		rows, err := q.read()
		var bad *damaged
		if !errors.As(err, &bad) {
			return rows, false, err
		}
		if time.Now().Before(end) {
			continue
		}
		if rows = q.lastGood(); rows == nil {
			return nil, false, err
		}
		aside := WithSuffix(q.Path, fmt.Sprintf(".damaged-%d", time.Now().UnixNano()))
		if err := os.WriteFile(aside, bad.data, 0o600); err != nil {
			return nil, false, err
		}
		if now, err := os.ReadFile(q.Path); err == nil && !bytes.Equal(now, bad.data) { // somebody is at work on it
			os.Remove(aside)
			end = time.Now().Add(settle)
			continue
		}
		if q.Say != nil {
			q.Say(fmt.Sprintf("%s was damaged. It is kept as %s; the line is back as it was before.", q.Path, filepath.Base(aside)))
		}
		return rows, true, nil
	}
}

// lastGood is the newer one of what this process saw and what any process wrote, or nil.
func (q *Queue) lastGood() []*Row {
	if data, when, err := readWithTime(WithSuffix(q.Path, ".last")); err == nil && !when.Before(q.when) {
		if rows := parseRows(data); rows != nil {
			return rows
		}
	}
	return parseRows(q.known)
}

func readWithTime(path string) ([]byte, time.Time, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, time.Time{}, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, time.Time{}, err
	}
	data, err := io.ReadAll(file)
	return data, info.ModTime(), err
}

// parseRows gives nil when it is not a list of tasks.
func parseRows(data []byte) []*Row {
	value, err := py.Loads(string(data))
	list, ok := value.([]any)
	if err != nil || !ok {
		return nil
	}
	rows := []*Row{}
	for _, item := range list {
		read, _ := item.(*py.Object)
		if !fits(read, "id", int64(0), "task", "", "dir", "", "status", "") {
			return nil
		}
		row := &Row{}
		fill(reflect.ValueOf(row).Elem(), read)
		rows = append(rows, row)
	}
	return rows
}

func (q *Queue) Add(task, folder, check string, first bool) (int, error) {
	number := 1
	err := q.Change(func(rows *[]*Row) {
		for _, row := range *rows {
			number = max(number, row.ID+1)
		}
		row := &Row{ID: number, Added: Now(), Task: task, Dir: folder, Check: check, Status: "waiting", First: first}
		before := *rows
		*rows = append(*rows, row)
		if first && slices.ContainsFunc(before, func(r *Row) bool { return r.open() && r.Place != 0 }) { // somebody has moved tasks: an urgent one still goes before all but the urgent ones
			urgentIn(before, row)
		}
	})
	return number, err
}

// urgentIn gives row its place in a line that somebody has put in order: behind the urgent ones, before all others. The order is the one that
// counts when no runner is there, or a task that says it runs stood before all urgent ones, and the new one overtook them.
func urgentIn(before []*Row, row *Row) {
	of, ran := map[*Row]*Row{}, map[*Row]bool{}
	wait := []*Row{}
	for _, old := range before {
		again := *old
		if again.Status == "running" {
			again.Status, ran[&again] = "waiting", true
		}
		of[&again], wait = old, append(wait, &again)
	}
	line, at := inOrder(wait), 0
	for i, r := range line {
		if r.First && r.Rounds == 0 {
			at = i + 1
		} else if !ran[r] {
			break
		}
	}
	line = slices.Insert(line, at, row)
	places(line)
	for again, old := range of {
		if again.open() {
			old.Place = again.Place
		}
	}
}

// Update changes this task, not any with its number: after a remove, a new one can have the number of the one that is running.
func (q *Queue) Update(which *Row, edit func(*Row)) error {
	return q.Change(func(rows *[]*Row) {
		for _, row := range *rows {
			if row.ID == which.ID && row.Added == which.Added {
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
	rows, err := q.Rows()
	return next(rows), err
}

// Take is Next for the runner: the task is marked as running under the same lock, so nobody moves or removes it in between.
func (q *Queue) Take() (row *Row, err error) {
	if row, err = q.Next(); row == nil || err != nil { // --watch asks every 2 s: nothing is written for that
		return nil, err
	}
	err = q.Change(func(rows *[]*Row) {
		if row = next(*rows); row != nil {
			row.Status, row.Begun = "running", true
		}
	})
	return row, err
}

func (r *Row) open() bool { return r.Status == "waiting" || r.Status == "running" }

// Back puts it behind the others, also when somebody had moved it to the front: it had its turn.
func (r *Row) Back() { r.Status, r.Rounds, r.Place = "waiting", r.Rounds+1, 0 }

func next(rows []*Row) *Row {
	busy := map[string]bool{}
	var best *Row
	for _, row := range rows {
		if !row.open() {
			continue
		}
		if !busy[row.Dir] && (best == nil || before(row, best)) {
			best = row
		}
		busy[row.Dir] = true
	}
	return best
}

func before(a, b *Row) bool {
	if a.Place != b.Place {
		return a.Place < b.Place
	}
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
	return Text(rows), nil
}

// Name is what a task is called in a list: its goal in one line, or its file. A file in the project folder is named from there:
// the folder is in the same line, and with the whole path twice, cut off after 80 characters, six tasks all looked the same.
// Before such a file stands the first line of the goal in it: a line of five "TASK.md" does not say which project is which.
func (r *Row) Name() string {
	name := strings.Join(py.Split(r.Task), " ")
	if inside, err := filepath.Rel(r.Dir, r.Task); err == nil && filepath.IsAbs(r.Task) && filepath.IsLocal(inside) {
		name = inside
		text, _ := ReadText(r.Task)
		if goal, _ := ParseMarkdown(text); goal != "" {
			name = fmt.Sprintf("%s (%s)", py.Head(strings.Split(goal, "\n")[0], 50), inside)
		}
	}
	return py.Head(name, 80)
}

// NotDone begins what the line says of a task that ended FAILED without a check that fails: a step without a check has none that does not pass.
const NotDone = "finished, not done: "

// Text is the line for people.
func Text(rows []*Row) string {
	finished := 0
	out := []string{""}
	for _, r := range rows {
		mark, again, result := " ", "", r.Result
		switch r.Status {
		case "finished":
			mark = "x"
			finished++
			if strings.Contains(r.Result, "do not pass") || strings.HasPrefix(r.Result, NotDone) { // as in the report of a run
				mark = "~"
			}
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
		out = append(out, fmt.Sprintf("  [%s] %d. %s  in %s  %s%s", mark, r.ID, r.Name(), r.Dir, result, again))
	}
	out[0] = fmt.Sprintf("%d/%d tasks finished", finished, len(rows))
	return strings.Join(out, "\n")
}
