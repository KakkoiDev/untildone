package task

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func lineOf(t *testing.T, rows string) *Queue {
	q, err := OpenQueue(filepath.Join(t.TempDir(), "queue.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(q.Path, []byte("["+rows+"]"), 0o666); err != nil {
		t.Fatal(err)
	}
	return q
}

// entry is a row as an older version writes it, with something more.
func entry(id int, dir, more string) string {
	return fmt.Sprintf(`{"id": %d, "task": "t%d", "dir": "%s", "status": "waiting"%s}`, id, id, dir, more)
}

func ids(rows []*Row) string {
	out := []string{}
	for _, r := range rows {
		out = append(out, fmt.Sprint(r.ID))
	}
	return strings.Join(out, " ")
}

// taken is the order in which a runner takes them when each one finishes.
func taken(q *Queue) string {
	out := []*Row{}
	for row := must(q.Take()); row != nil; row = must(q.Take()) {
		out = append(out, row)
		q.Update(row, func(r *Row) { r.Status = "finished" })
	}
	return ids(out)
}

func atWork(*Row) bool { return true }
func nobody(*Row) bool { return false }

func TestMove(t *testing.T) {
	four := []string{entry(1, "/a", ""), entry(2, "/b", ""), entry(3, "/c", ""), entry(4, "/d", "")}
	running, over, urgent, back := `, "status": "running"`, `, "status": "finished"`, `, "first": true`, `, "rounds": 2`
	for _, c := range []struct {
		rows  []string
		id    int
		where string
		other int
		want  string // the order in which they run, or why not
	}{
		{four, 3, "first", 0, "3 1 2 4"},
		{four, 2, "last", 0, "1 3 4 2"},
		{four, 3, "up", 0, "1 3 2 4"},
		{four, 2, "down", 0, "1 3 2 4"},
		{four, 4, "before", 2, "1 4 2 3"},
		{four, 1, "before", 4, "2 3 1 4"},
		{four, 4, "after", 1, "1 4 2 3"},
		{four, 1, "after", 3, "2 3 1 4"},
		{four, 1, "first", 0, "same"},
		{four, 1, "up", 0, "same"},
		{four, 4, "last", 0, "same"},
		{four, 4, "down", 0, "same"},
		{four, 2, "after", 1, "same"},
		{four, 2, "before", 3, "same"},
		{four, 9, "first", 0, "0 9"},
		{four, 1, "after", 9, "0 9"},
		{four, 1, "after", 1, "3 1"},
		// before an urgent one, too, and before those that had fewer turns
		{[]string{entry(1, "/a", urgent), entry(2, "/b", back), entry(3, "/c", "")}, 2, "first", 0, "2 1 3"},
		{[]string{entry(1, "/a", back), entry(2, "/b", ""), entry(3, "/c", urgent)}, 3, "last", 0, "2 1 3"},
		// what runs keeps its place, and one that is over has none
		{[]string{entry(1, "/a", over), entry(2, "/b", running), entry(3, "/c", ""), entry(4, "/d", "")}, 4, "first", 0, "2 4 3"},
		{[]string{entry(2, "/b", running), entry(3, "/c", ""), entry(4, "/d", "")}, 4, "after", 2, "2 4 3"},
		{[]string{entry(2, "/b", running), entry(3, "/c", ""), entry(4, "/d", "")}, 3, "up", 0, "same"},
		{[]string{entry(2, "/b", running), entry(3, "/c", "")}, 2, "last", 0, "1 2"},
		{[]string{entry(2, "/b", running), entry(3, "/c", "")}, 3, "before", 2, "1 2"},
		{[]string{entry(1, "/a", over), entry(3, "/c", "")}, 1, "last", 0, "2 1"},
		{[]string{entry(1, "/a", over), entry(3, "/c", "")}, 3, "after", 1, "2 1"},
		// in one folder a person may change the order, as long as nothing has begun there
		{[]string{entry(1, "/a", ""), entry(2, "/b", ""), entry(3, "/a", "")}, 3, "first", 0, "3 1 2"},
		{[]string{entry(1, "/a", ""), entry(2, "/a", "")}, 1, "down", 0, "2 1"},
		{[]string{entry(1, "/a", `, "begun": true`), entry(2, "/b", ""), entry(3, "/a", "")}, 3, "first", 0, "4 1"},
		{[]string{entry(1, "/a", `, "rounds": 1`), entry(2, "/b", ""), entry(3, "/a", "")}, 1, "last", 0, "4 1"}, // it is behind 2 already, and 3 has to wait for it
	} {
		q := lineOf(t, strings.Join(c.rows, ", "))
		before := string(must(os.ReadFile(q.Path)))
		done, err := q.Move(c.id, c.where, c.other, atWork)
		var no *Unmoved
		got := "same"
		if errors.As(err, &no) {
			got = fmt.Sprint(no.Why, no.Row)
		} else if err != nil {
			t.Fatal(err)
		}
		if same := string(must(os.ReadFile(q.Path))) == before; same == done.Changed && err == nil || err != nil && !same {
			t.Errorf("%d %s %d: the file is as it was: %v", c.id, c.where, c.other, same)
		}
		if err == nil && done.Changed {
			shown := []*Row{}
			for _, r := range must(q.Rows()) {
				if r.open() {
					shown = append(shown, r)
				}
			}
			if got = taken(q); got != ids(shown) {
				t.Errorf("%d %s %d: they run as %s, and the file says %s", c.id, c.where, c.other, got, ids(shown))
			}
		}
		if got != c.want {
			t.Errorf("%d %s %d: %s, want %s", c.id, c.where, c.other, got, c.want)
		}
	}
}

func TestATaskThatWasMovedHasOneTurnInFront(t *testing.T) {
	q := lineOf(t, strings.Join([]string{entry(1, "/a", ""), entry(2, "/b", ""), entry(3, "/c", "")}, ", "))
	q.Move(3, "first", 0, atWork)
	row := must(q.Take())
	q.Update(row, (*Row).Back) // no answer in its time: now the others
	if got := taken(q); row.ID != 3 || got != "1 2 3" {
		t.Error(row.ID, got)
	}
}

func TestNewTasksAfterAMove(t *testing.T) {
	q := lineOf(t, strings.Join([]string{entry(1, "/a", ""), entry(2, "/b", ""), entry(3, "/c", "")}, ", "))
	q.Move(3, "first", 0, atWork)
	q.Add("late", "/d", "", false)
	q.Add("urgent", "/e", "", true)
	q.Add("urgent, too", "/f", "", true)
	q.Add("urgent, but in the folder of 2", "/b", "", true)
	if got := ids(InLine(must(q.Rows()))); got != "5 6 3 1 2 7 4" || taken(q) != got {
		t.Error(got)
	}
}

// The runner was killed, so its task says that it runs, and nobody works on it.
func TestATaskOfAKilledRunnerCanBeMoved(t *testing.T) {
	q := lineOf(t, entry(1, "/a", `, "status": "running"`)+", "+entry(2, "/b", ""))
	if done, err := q.Move(1, "last", 0, nobody); err != nil || !done.Changed || done.Running {
		t.Fatal(done, err)
	}
	if got := taken(q); got != "2 1" {
		t.Error(got)
	}
}

func TestManyMovesAtOnceLoseNothing(t *testing.T) {
	q := lineOf(t, "")
	for i := range 12 {
		q.Add("x", fmt.Sprint("/", i), "", false)
	}
	var all sync.WaitGroup
	for i := range 48 {
		all.Go(func() {
			mine, _ := OpenQueue(q.Path)
			if _, err := mine.Move(i%12+1, []string{"first", "last", "up", "down"}[i%4], 0, atWork); err != nil {
				t.Error(err)
			}
			if i%6 == 0 {
				mine.Add("new", fmt.Sprint("/new", i), "", i%12 == 0)
			}
		})
	}
	all.Wait()
	seen := map[int]bool{}
	for _, r := range must(q.Rows()) {
		seen[r.ID] = true
	}
	if len(seen) != 20 || len(must(q.Rows())) != 20 {
		t.Error(ids(must(q.Rows())))
	}
}
