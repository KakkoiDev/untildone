package task

import (
	"path/filepath"
	"slices"
	"testing"
)

// An urgent task goes behind the urgent ones that were there, also when a task runs (or says so, after a kill) and somebody has moved tasks.
func TestAnUrgentTaskDoesNotOvertakeAnUrgentOne(t *testing.T) {
	q, err := OpenQueue(filepath.Join(t.TempDir(), "queue.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a", "n", "m"} {
		if _, err := q.Add(name, "/"+name, "", false); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := q.Move(3, "up", 0, func(*Row) bool { return false }); err != nil { // a, m, n
		t.Fatal(err)
	}
	if row, err := q.Take(); err != nil || row.Task != "a" {
		t.Fatal(row, err)
	}
	for _, name := range []string{"u", "v"} {
		if _, err := q.Add(name, "/"+name, "", true); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := q.Rows()
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows { // the runner was killed, and the next one puts it back
		if row.Status == "running" {
			row.Status = "waiting"
		}
	}
	got := []string{}
	for _, row := range inOrder(rows) {
		got = append(got, row.Task)
	}
	if want := []string{"u", "v", "a", "m", "n"}; !slices.Equal(got, want) {
		t.Fatalf("order %v, want %v", got, want)
	}
}
