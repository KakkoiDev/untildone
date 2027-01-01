package task

import (
	"errors"
	"slices"
)

// Why a task was not moved.
const (
	NoSuchTask = iota
	RunsNow
	IsOver
	Itself
	HasBegun // Row has begun in the folder in which Other works, too, and Other would overtake it
)

// Unmoved says why a move is refused. Nothing was changed.
type Unmoved struct{ Why, Row, Other int }

func (u *Unmoved) Error() string { return "the task was not moved" }

// Moved is the place that a task has after a move: Number 1 is the first of the Waiting tasks. Running: another one runs now, before it.
type Moved struct {
	Row             *Row
	Number, Waiting int
	Running         bool
	Changed         bool
}

var errSame = errors.New("it is there already")

// inOrder are the tasks that are not over, in the order in which they run as far as one knows now: what runs, then what waits.
func inOrder(rows []*Row) []*Row {
	line, wait := []*Row{}, []*Row{}
	for _, row := range rows {
		if row.Status == "running" {
			line = append(line, row)
		} else if row.open() {
			wait = append(wait, row)
		}
	}
	for len(wait) > 0 {
		row := next(wait)
		line = append(line, row)
		wait = slices.DeleteFunc(wait, func(r *Row) bool { return r == row })
	}
	return line
}

// InLine is the list for people and programs: those that are over stay where they are, the others stand in the order in which they run.
func InLine(rows []*Row) []*Row { return seated(rows, inOrder(rows)) }

// seated is rows with the tasks that are not over in the order of line.
func seated(rows, line []*Row) []*Row {
	out := slices.Clone(rows)
	for i, row := range out {
		if row.open() {
			out[i], line = line[0], line[1:]
		}
	}
	return out
}

// places writes this order down. A task that is added later has place 0, so it comes after all of them.
func places(line []*Row) {
	for i, row := range line {
		row.Place = i - len(line)
	}
}

// Move gives a waiting task another place: first, last, up, down, or before or after the task other. What runs now keeps its place.
// atWork says whether somebody really works on a row that says so; after a kill of the runner nobody does.
func (q *Queue) Move(id int, where string, other int, atWork func(*Row) bool) (Moved, error) {
	var done Moved
	err := q.changeIf(func(rows *[]*Row) error {
		// Everything is decided on a copy: when the answer is no, the rows are as they were.
		all := make([]*Row, len(*rows))
		for i, row := range *rows {
			again := *row
			if all[i] = &again; again.Status == "running" && !atWork(row) {
				again.Status, again.Begun = "waiting", true
			}
		}
		line := inOrder(all)
		ahead := 0 // tasks that run now; nobody goes before them
		for ahead < len(line) && line[ahead].Status == "running" {
			ahead++
		}
		find := func(id int, mayRun bool) (int, error) {
			at := slices.IndexFunc(all, func(r *Row) bool { return r.ID == id })
			switch {
			case at < 0:
				return 0, &Unmoved{Why: NoSuchTask, Row: id}
			case !all[at].open():
				return 0, &Unmoved{Why: IsOver, Row: id}
			case all[at].Status == "running" && !mayRun:
				return 0, &Unmoved{Why: RunsNow, Row: id}
			}
			return slices.Index(line, all[at]), nil
		}
		from, err := find(id, false)
		if err != nil {
			return err
		}
		row, to := line[from], from
		switch where {
		case "first":
			to = ahead
		case "last":
			to = len(line) - 1
		case "up":
			to = max(ahead, from-1)
		case "down":
			to = min(len(line)-1, from+1)
		case "before", "after":
			if other == id {
				return &Unmoved{Why: Itself, Row: id}
			}
			beside, err := find(other, where == "after")
			if err != nil {
				return err
			}
			if to = max(beside, ahead-1); where == "after" { // behind one that runs is behind all that run
				to++
			}
			if from < to { // it leaves a gap behind
				to--
			}
		default:
			return errors.New("there is no place " + where)
		}
		done = Moved{Row: row, Number: to - ahead + 1, Waiting: len(line) - ahead, Running: ahead > 0, Changed: to != from}
		if !done.Changed {
			return errSame
		}
		line = slices.Insert(slices.Delete(line, from, from+1), to, row)
		// The records of a task that has begun are in its folder. Another one that starts there puts them away, and the first would begin again.
		for i, late := range all {
			for _, early := range all[:i] {
				if early.Dir == late.Dir && early.open() && late.open() && early.begun() && slices.Index(line, late) < slices.Index(line, early) {
					return &Unmoved{Why: HasBegun, Row: early.ID, Other: late.ID}
				}
			}
		}
		places(line)
		*rows = seated(all, line) // next asks the file which task of a folder comes first
		return nil
	})
	if err == errSame {
		err = nil
	}
	return done, err
}

// BehindBegun is rows with a task that comes back behind those that have begun in its folder and are not over: of one folder the task that
// stands first in the file is the next, and it would put their records away, so that they begin again.
func BehindBegun(rows []*Row, back *Row) []*Row {
	from, to := slices.Index(rows, back), -1
	for i, row := range rows {
		if row != back && row.Dir == back.Dir && row.open() && row.begun() {
			to = i
		}
	}
	if from < 0 || to < from {
		return rows
	}
	out := slices.Delete(slices.Clone(rows), from, from+1)
	return slices.Insert(out, to, back) // to is one less now: this is behind it
}

// AheadOfWaiting is rows with a task whose record is in its folder before those that wait for the same folder: the first of them to run would
// put this record away, with what a person has just said about it.
func AheadOfWaiting(rows []*Row, own *Row) []*Row {
	from := slices.Index(rows, own)
	to := slices.IndexFunc(rows, func(r *Row) bool { return r != own && r.Dir == own.Dir && r.Status == "waiting" })
	if to < 0 || from < to {
		return rows
	}
	return slices.Insert(slices.Delete(slices.Clone(rows), from, from+1), to, own)
}

// begun is also true for a task that an older version has worked on, as far as its row tells.
func (r *Row) begun() bool { return r.Begun || r.Rounds > 0 || r.Status == "running" }
