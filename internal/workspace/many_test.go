package workspace

import (
	"fmt"
	"os"
	"slices"
	"testing"
)

// manyFiles is a project whose data comes before everything else, and is more than a snapshot of a step copies.
func manyFiles(t *testing.T) *Space {
	t.Helper()
	s := New(t.TempDir(), nil, 0)
	for _, folder := range []string{".untildone", "data", "src", "zz"} {
		if err := os.Mkdir(s.at(folder), 0o777); err != nil {
			t.Fatal(err)
		}
	}
	for n := range mostFiles + 10 {
		if err := os.WriteFile(s.at(fmt.Sprintf("data/%05d.txt", n)), nil, 0o666); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func write(t *testing.T, s *Space, name, text string) {
	t.Helper()
	if err := os.WriteFile(s.at(name), []byte(text), 0o666); err != nil {
		t.Fatal(err)
	}
}

// The snapshot of a step took the first 4000 files and knew nothing of the rest. With a folder of data before it, the program of the model
// was no part of any snapshot: "the best version was kept" left the last one, and finished work that a later step broke did not come back.
func TestWorkBehindThousandsOfFilesComesBack(t *testing.T) {
	s := manyFiles(t)
	write(t, s, "zz/mine.csv", "of the person")
	if err := s.SaveOriginal(s.at(".untildone/original")); err != nil {
		t.Fatal(err)
	}
	write(t, s, "src/app.py", "the best version")
	snap := s.at(".untildone/snapshot/step1-best")
	if err := s.Save(snap); err != nil {
		t.Fatal(err)
	}
	if exists(snap + "/files/zz/mine.csv") {
		t.Error("a file that is as in the originals was copied once more")
	}
	write(t, s, "src/app.py", "a worse one")
	write(t, s, "zz/mine.csv", "ruined")
	os.Remove(s.at("data/04005.txt"))
	got := must(s.BackTo(snap, s.at(".untildone/aside"), false))
	if want := []string{"data/04005.txt", "src/app.py", "zz/mine.csv"}; !slices.Equal(got, want) {
		t.Errorf("put back: %v, want %v", got, want)
	}
	if app, mine := read(t, s.at("src/app.py")), read(t, s.at("zz/mine.csv")); app != "the best version" || mine != "of the person" {
		t.Errorf("src/app.py: %q, zz/mine.csv: %q", app, mine)
	}
	if kept := read(t, s.at(".untildone/aside/src/app.py")); kept != "a worse one" {
		t.Errorf("set aside: %q", kept)
	}
}

// What a person changes between two runs is theirs also behind the first 4000 files: else the next run puts the version of the model back.
func TestBetweenBehindThousandsOfFiles(t *testing.T) {
	s := manyFiles(t)
	if err := s.SaveOriginal(s.at(".untildone/original")); err != nil {
		t.Fatal(err)
	}
	write(t, s, "src/app.py", "of the model")
	if err := s.Leave(); err != nil {
		t.Fatal(err)
	}
	if got := s.Between(false); len(got) > 0 {
		t.Fatalf("nothing changed: %q", got)
	}
	write(t, s, "data/04005.txt", "mine as well") // as in the originals until now: such a file is not read, its size and time do
	write(t, s, "src/app.py", "mine")
	write(t, s, "zz/new.txt", "new")
	if got, want := s.Between(false), []string{"data/04005.txt", "src/app.py", "zz/new.txt"}; !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// A worker that is silent for longer than it promised is taken for frozen and killed. A snapshot of thousands of files, and the way back
// to it, said nothing until they were done: on a slow disk the next worker began with the same snapshot, and was killed as well.
func TestASnapshotOfThousandsOfFilesGivesSignsOfLife(t *testing.T) {
	s := manyFiles(t)
	beats := 0
	s.Beat = func(float64, string) { beats++ }
	snap := s.at(".untildone/snapshot/step1")
	if err := s.Save(snap); err != nil {
		t.Fatal(err)
	}
	if beats == 0 {
		t.Error("no sign of life while the snapshot was made")
	}
	beats = 0
	must(s.BackTo(snap, s.at(".untildone/aside"), true))
	if beats == 0 {
		t.Error("no sign of life on the way back to it")
	}
}
