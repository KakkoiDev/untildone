package task

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/tables"
)

func stored(t *testing.T, name string, into any) {
	if err := json.Unmarshal(tables.Read(t, "testdata/"+name+".bz2"), into); err != nil {
		t.Fatal(err)
	}
}

func cases(t *testing.T, kind string) [][]any {
	var all map[string][][]any
	stored(t, "cases.json", &all)
	t.Log(kind, len(all[kind]))
	return all[kind]
}

// testdata/markdown.json.bz2: [the file, its goal, its steps], most of them put together by chance.
func TestMarkdown(t *testing.T) {
	var rows [][]any
	stored(t, "markdown.json", &rows)
	for _, row := range rows {
		goal, steps := ParseMarkdown(row[0].(string))
		got := []any{}
		row[2] = slices.DeleteFunc(row[2].([]any), func(s any) bool { // the Python version made steps without a word of them
			step := s.(map[string]any)
			step["text"] = py.Strip(step["text"].(string)) // nor is there an empty line before the words
			return step["check"] == "" && slices.Contains([]string{"", "[ ]", "[x]", "[X]", "[]"}, step["text"].(string))
		})
		for _, s := range steps {
			got = append(got, map[string]any{"text": s.Text, "check": s.Check})
		}
		if goal != row[1] || !reflect.DeepEqual(got, row[2]) {
			t.Errorf("%q\n got %q %q\nwant %q %q", row[0], goal, got, row[1], row[2])
		}
	}
}

func TestSuffixOfPython(t *testing.T) {
	for _, row := range cases(t, "suffix") {
		if got := WithSuffix(row[0].(string), ".x"); got != row[1] {
			t.Error(row, got)
		}
	}
}

func TestQueueOfPython(t *testing.T) {
	for _, row := range cases(t, "queue") {
		q, err := OpenQueue(filepath.Join(t.TempDir(), "deep", "q.json"))
		if err != nil {
			t.Fatal(err)
		}
		text, _ := json.Marshal(row[0])
		os.WriteFile(q.Path, text, 0o666)
		number := 0
		if next := must(q.Next()); next != nil {
			number = next.ID
		}
		if float64(number) != row[1] || must(q.Show()) != row[2] {
			t.Errorf("%s\n got %v %s\nwant %v %s", text, number, must(q.Show()), row[1], row[2])
		}
	}
}

func TestQueueIsChangedByManyAtOnce(t *testing.T) {
	t.Setenv("UNTILDONE_QUEUE", filepath.Join(t.TempDir(), "queue.json"))
	var all sync.WaitGroup
	for range 30 {
		all.Go(func() {
			q, _ := OpenQueue("")
			if _, err := q.Add("x", "/d", "", false); err != nil {
				t.Error(err)
			}
		})
	}
	all.Wait()
	q, _ := OpenQueue("")
	ids := map[int]bool{}
	for _, r := range must(q.Rows()) {
		ids[r.ID] = true
	}
	if len(ids) != 30 {
		t.Error(len(ids))
	}
	for _, r := range must(q.Rows()) {
		if r.ID == 7 {
			q.Update(r, func(r *Row) { r.Status, r.Rounds = "finished", 2 })
		}
	}
	if gone, err := q.Remove(8); gone != 1 || err != nil || len(must(q.Rows())) != 29 {
		t.Error(gone, err)
	}
	if gone, _ := q.Remove(8); gone != 0 {
		t.Error(gone)
	}
	if !strings.Contains(must(q.Show()), "[x] 7. x  in /d  finished, 2 times back in line") {
		t.Error(must(q.Show()))
	}
}

func TestTheResultOfARemovedTaskIsNotThatOfTheNextOne(t *testing.T) {
	q, _ := OpenQueue(filepath.Join(t.TempDir(), "queue.json"))
	q.Add("old", "/a", "", false)
	old := must(q.Next())
	q.Remove(old.ID)
	if n, _ := q.Add("new", "/b", "", false); n != old.ID {
		t.Fatal(n)
	}
	q.Update(old, func(r *Row) { r.Status = "finished" })
	if rows := must(q.Rows()); rows[0].Status != "waiting" {
		t.Error(rows[0])
	}
	os.WriteFile(q.Path, []byte(`[{"id": 1, "task": "by an older version", "dir": "/a", "status": "waiting"}]`), 0o666)
	q.Update(must(q.Next()), func(r *Row) { r.Status = "finished" })
	if rows := must(q.Rows()); rows[0].Status != "finished" {
		t.Error(rows[0])
	}
}

func quickly(t *testing.T, d time.Duration) {
	old := settle
	settle = d
	t.Cleanup(func() { settle = old })
}

func TestADamagedQueueComesBackWithEveryTask(t *testing.T) {
	quickly(t, 50*time.Millisecond)
	path := filepath.Join(t.TempDir(), "queue.json")
	var told []string
	runner, _ := OpenQueue(path)
	runner.Say = func(text string) { told = append(told, text) }
	other, _ := OpenQueue(path)
	runner.Add("one", "/a", "", false)
	one, _ := runner.Next()
	other.Add("two", "/b", "", false) // the runner has not seen this one
	os.WriteFile(path, []byte("[{"), 0o666)
	if err := runner.Update(one, func(r *Row) { r.Status = "finished" }); err != nil {
		t.Fatal(err)
	}
	if next, err := runner.Next(); err != nil || next == nil || next.Task != "two" || len(told) != 1 {
		t.Fatal(next, err, told)
	}
	kept, _ := filepath.Glob(filepath.Join(filepath.Dir(path), "queue.damaged-*"))
	if len(kept) != 1 || string(must(os.ReadFile(kept[0]))) != "[{" || !strings.Contains(told[0], filepath.Base(kept[0])) {
		t.Error(kept, told)
	}
	// a person added a third by hand, the runner saw it, and then the file broke
	time.Sleep(20 * time.Millisecond)
	os.WriteFile(path, []byte(`[{"id": 2, "task": "two", "dir": "/b", "status": "waiting"}, {"id": 7, "task": "by hand", "dir": "/c", "status": "waiting"}]`), 0o666)
	runner.Next()
	os.WriteFile(path, nil, 0o666)
	if rows, err := runner.Rows(); err != nil || len(rows) != 2 || rows[1].Task != "by hand" {
		t.Error(rows, err)
	}
	os.Remove(path)
	if err := runner.Update(&Row{ID: 7}, func(r *Row) { r.Status = "finished" }); err != nil {
		t.Error(err)
	}
	if rows, err := other.Rows(); err != nil || len(rows) != 2 || rows[1].Status != "finished" {
		t.Error(rows, err)
	}
}

func TestAHalfWrittenQueueHealsByItself(t *testing.T) {
	quickly(t, 5*time.Second)
	q, _ := OpenQueue(filepath.Join(t.TempDir(), "queue.json"))
	q.Say = func(text string) { t.Error(text) }
	q.Add("one", "/a", "", false)
	os.WriteFile(q.Path, []byte(`[{"id": 1, `), 0o666)
	time.AfterFunc(300*time.Millisecond, func() {
		os.WriteFile(q.Path, []byte(`[{"id": 1, "task": "edited", "dir": "/a", "status": "waiting"}]`), 0o666)
	})
	if next, err := q.Next(); err != nil || next == nil || next.Task != "edited" {
		t.Error(next, err)
	}
}

func TestADamagedQueueIsLeftAlone(t *testing.T) {
	quickly(t, 10*time.Millisecond)
	q, _ := OpenQueue(filepath.Join(t.TempDir(), "queue.json"))
	for _, text := range []string{`[{"id": 1, "task": "a"`, "", `{"id": 1}`, `[1]`, `[{"id": "1", "task": "a", "dir": "/", "status": "waiting"}]`} {
		os.WriteFile(q.Path, []byte(text), 0o666)
		_, rows := q.Rows()
		_, next := q.Next()
		_, show := q.Show()
		_, add := q.Add("x", "/", "", false)
		if rows == nil || next == nil || show == nil || add == nil || q.Update(&Row{ID: 1}, func(*Row) {}) == nil || string(must(os.ReadFile(q.Path))) != text {
			t.Error(text)
		}
	}
}

func TestAStateThatCannotBeWorkedWith(t *testing.T) {
	for _, text := range []string{"", "[]", "{}", `{"goal": "g", "status": "running", "protect": [], "config": {}, "turns": 0, "notes": [], "steps": [{"id": 1}]}`, `{"goal": "g", "status": "running", "protect": [], "config": {}, "turns": "0", "notes": [], "steps": []}`} {
		s, _ := Open(t.TempDir())
		os.WriteFile(s.Path, []byte(text), 0o666)
		if ReadState(s.Path) != nil {
			t.Error(text)
		}
	}
}

func TestTheFolderMayBeDeleted(t *testing.T) {
	s, _ := Open(t.TempDir())
	s.Create("g", nil, nil, Config{})
	os.RemoveAll(s.Dir)
	if err := errors.Join(s.Save(), s.Log("x")); err != nil {
		t.Error(err)
	}
	os.RemoveAll(s.Dir)
	if s.Log("x") != nil || len(s.Journal()) != 1 {
		t.Error("no journal")
	}
}

func TestLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "l")
	one, err := Lock(path, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Lock(path, false); !errors.Is(err, ErrLocked) {
		t.Error(err)
	}
	one.Close()
	two, err := Lock(path, false)
	if err != nil {
		t.Fatal(err)
	}
	two.Close()
}

func flat(value any) any {
	var out any
	json.Unmarshal([]byte(py.Dumps(value, true)), &out)
	return out
}

func TestWhatItDoesNotKnowStays(t *testing.T) {
	const text = `{"new_first": {"a": [1, 2.5, null]}, "goal": "g\u00e9", "created": 1766737000.25, "status": "running", "protect": ["x"], "config": {"url": "u", "later": true, "deadline": 1000000000000.0, "command_s": 120, "temperature": 0.2, "think": 0},
 "seed": 2147483646, "turns": 3, "notes": [], "steps": [{"id": 1, "text": "t", "check": "c", "check_from": "user", "status": "active", "attempts": 1, "turns": 2, "tried": ["a"], "last_check": "exit 1\n",
 "future": 12345678901234567890, "best": [1, 0, 2], "aim": {"file": "f", "text": "x"}, "creates": [], "line": 0, "draws": 1.25, "saved": 1, "prints": ["p"], "empty": true}], "why": "w"}`
	folder := t.TempDir()
	s, _ := Open(folder)
	os.WriteFile(s.Path, []byte(text), 0o666)
	s, err := Open(folder)
	if err != nil || s.Save() != nil {
		t.Fatal(err)
	}
	was, _ := py.Loads(text)
	now, _ := py.Loads(string(must(os.ReadFile(s.Path))))
	want := flat(was).(map[string]any)
	got := flat(now).(map[string]any)
	config := got["config"].(map[string]any)
	for key := range config { // the settings it misses are written with what is used
		if _, there := want["config"].(map[string]any)[key]; !there {
			delete(config, key)
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%v\n%v", got, want)
	}
	if keys := now.(*py.Object).Keys(); !reflect.DeepEqual(keys, was.(*py.Object).Keys()) {
		t.Error(keys)
	}
	step := s.State.Steps[0]
	if step.Creates == nil || *step.Line != 0 || step.Aim.File != "f" || step.Draws != 1.25 || !step.Empty || s.State.Config.MaxWait != 300 || s.State.Seed != 2147483646 {
		t.Errorf("%+v", step)
	}
	step.Saved, step.Creates, step.Best, step.Aim, step.Empty = 0, nil, nil, Aim{}, false
	s.State.Notes = append(s.State.Notes, "n")
	s.AddStep(2, "two", "", "")
	s.Save()
	s, _ = Open(folder)
	read := ReadObject(s.Path).Get("steps").([]any)[0].(*py.Object)
	if read.Has("saved") || read.Has("creates") || read.Has("best") || read.Has("aim") || read.Has("empty") || !read.Has("future") {
		t.Error(read.Keys())
	}
	if len(s.State.Steps) != 2 || s.State.Notes[0] != "n" {
		t.Errorf("%+v", s.State)
	}
}

func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}

func TestJournal(t *testing.T) {
	folder := t.TempDir()
	s, _ := Open(folder)
	if s.State != nil || len(s.Journal()) != 0 {
		t.Error("not empty")
	}
	s.Log("turn", "z", 1, "a", 2.0, "b", nil, "c", []string{}, "d", "é\u2028\n")
	line := string(must(os.ReadFile(s.Dir + "/journal.jsonl")))
	if !strings.HasSuffix(line, `, "event": "turn", "z": 1, "a": 2.0, "b": null, "c": [], "d": "\u00e9\u2028\n"}`+"\n") || strings.Count(line, "\n") != 1 {
		t.Error(line)
	}
	os.WriteFile(s.Dir+"/journal.jsonl", []byte(line+`{"t": 1, "event": "cut`), 0o666)
	s, _ = Open(folder)
	s.Log("next")
	s.Log("last")
	rows := s.Journal()
	if len(rows) != 3 || rows[1].String("event") != "next" || rows[0].Get("a") != 2.0 {
		t.Error(rows)
	}
}

func TestTranscript(t *testing.T) {
	s, _ := Open(t.TempDir())
	say := func(texts ...string) []*py.Object {
		out := []*py.Object{}
		for _, x := range texts {
			out = append(out, py.NewObject("role", "user", "content", x))
		}
		return out
	}
	Transcript(s, say("a", "b"), "reply", "r", "cut", "")
	Transcript(s, say("a", "b", "c"), "reply", "r", "cut", "")
	Transcript(s, say("a", "x"), "reply", "r", "cut", "")
	kept := []string{}
	for _, line := range strings.Split(strings.TrimSpace(string(must(os.ReadFile(s.Dir+"/transcript.jsonl")))), "\n") {
		row := must(py.Loads(line)).(*py.Object)
		kept = append(kept, py.Dumps([]any{row.Get("kept"), len(row.Get("new").([]any))}, true))
	}
	if !reflect.DeepEqual(kept, []string{"[0, 2]", "[2, 1]", "[1, 1]"}) {
		t.Error(kept)
	}
	defer func(old int64) { TranscriptLimit = old }(TranscriptLimit)
	TranscriptLimit = 10
	Transcript(s, say("a"), "reply", "r")
	if data := must(os.ReadFile(s.Dir + "/transcript.jsonl")); strings.Count(string(data), "\n") != 1 || ReadJSON(s.Dir+"/transcript.old.jsonl") != nil {
		t.Error(string(data))
	}
}

func TestTheKeyIsInNoFile(t *testing.T) {
	for _, key := range []string{"sk-0123456789", `sk-"quoted"\<&>-é`} {
		s, _ := Open(t.TempDir())
		s.Key = key
		s.Create("g", nil, nil, Config{APIKey: key})
		s.State.Trouble = "wrong key: " + key
		s.Save()
		s.Log("server_error", "error", "wrong key: "+key)
		Transcript(s, []*py.Object{py.NewObject("role", "user", "content", "wrong key: "+key)}, "reply", key)
		for _, name := range []string{"state.json", "journal.jsonl", "transcript.jsonl"} {
			text := string(must(os.ReadFile(filepath.Join(s.Dir, name))))
			if strings.Contains(text, "0123456789") || strings.Contains(text, "quoted") || !strings.Contains(text, "wrong key: ***") {
				t.Errorf("%s: %s", name, text)
			}
		}
	}
}

func TestAFailedSaveKeepsTheOldState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	WriteJSON(path, []int{1})
	var before syscall.Rlimit
	syscall.Getrlimit(syscall.RLIMIT_NOFILE, &before)
	none := syscall.Rlimit{Cur: 0, Max: before.Max} // no file can be opened
	syscall.Setrlimit(syscall.RLIMIT_NOFILE, &none)
	err := WriteJSON(path, []int{2})
	syscall.Setrlimit(syscall.RLIMIT_NOFILE, &before)
	if err == nil || !reflect.DeepEqual(ReadJSON(path), []any{int64(1)}) {
		t.Error("lost")
	}
	if ReadJSON(path+"x") != nil || ReadObject(path).Len() != 0 {
		t.Error("not there, or no object")
	}
}

// testdata/old-state.json was written by the first version (in Python): a task that began with it goes on, and the file stays the same byte for byte.
func TestAnOldStateIsRead(t *testing.T) {
	before := must(os.ReadFile("testdata/old-state.json"))
	folder := t.TempDir()
	os.Mkdir(folder+"/.untildone", 0o777)
	os.WriteFile(folder+"/.untildone/state.json", before, 0o666)
	os.WriteFile(folder+"/.untildone/journal.jsonl", []byte(`{"t": 1766764800.123, "event": "x", "a": 1}`+"\n"), 0o666)
	s := must(Open(folder))
	s.Save()
	if after := must(os.ReadFile(s.Path)); string(before) != string(after) {
		t.Errorf("%s\n%s", before, after)
	}
	again := &Store{Dir: s.Dir, Path: s.Path + "2"}
	again.Create(s.State.Goal, []Item{{Text: "a", Check: "b"}, {Text: "c"}}, s.State.Protect, s.State.Config)
	again.State.Created, again.State.Seed = s.State.Created, s.State.Seed
	one, zero := again.State.Steps[0], 0
	one.Score, one.Draws, one.Cost, one.Line, one.Creates, one.Aim, one.Tried = []int{1, 0, 2}, 1.25, 0.123, &zero, []string{}, Aim{File: "f", Text: "x"}, []string{"é"}
	if !reflect.DeepEqual(flat(again.State), flat(s.State)) {
		t.Errorf("%s\n%s", py.Dumps(again.State, true), before)
	}
	if s.State.Config.TurnS != 300.5 || s.State.Config.Deadline != 1e12 || !s.State.Config.Constrain || s.State.Goal != "gé" {
		t.Error(s.State)
	}
	if rows := s.Journal(); len(rows) != 1 || rows[0].Get("a") != int64(1) {
		t.Error(rows)
	}
}

func TestTheFolderIsMadeAgain(t *testing.T) {
	root := filepath.Join(t.TempDir(), "proj")
	s, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	s.Create("goal", nil, nil, Config{})
	write := func() {
		t.Helper()
		if err := errors.Join(s.Log("x"), s.Save(), Transcript(s, []string{"a"})); err != nil {
			t.Error(err)
		}
	}
	os.RemoveAll(s.Dir)
	write()
	os.RemoveAll(root)
	write()
	if len(s.Journal()) != 1 || ReadState(s.Path) == nil {
		t.Error("not written")
	}
	for _, path := range []string{filepath.Join(s.Dir, "journal.jsonl"), s.Dir, root} {
		os.Chmod(path, 0)
	}
	write() // root may do it anyway
	if len(s.Journal()) != 2 {
		t.Error("not written")
	}
	// Something of another kind in the place of ours: it gets another name.
	journal := filepath.Join(s.Dir, "journal.jsonl")
	for _, path := range []string{journal, s.Path, s.Path[:len(s.Path)-len("json")] + "tmp", filepath.Join(s.Dir, "transcript.jsonl")} {
		os.Remove(path)
		os.MkdirAll(filepath.Join(path, "sub"), 0o777)
	}
	write()
	if left, _ := filepath.Glob(filepath.Join(s.Dir, "set-aside/in-the-way-*/*/sub")); len(left) != 4 || ReadState(s.Path) == nil || len(s.Journal()) != 1 {
		t.Error(left)
	}
	os.RemoveAll(s.Dir)
	os.WriteFile(s.Dir, []byte("mine"), 0o666)
	write()
	os.RemoveAll(s.Dir)
	os.WriteFile(s.Dir, []byte("mine"), 0o666)
	if _, err := Open(root); err != nil {
		t.Error(err)
	}
	if left, _ := filepath.Glob(s.Dir + "-in-the-way-*"); len(left) != 2 {
		t.Error(left)
	}
	calls := 0
	if err := Insist(s.Path, func() error { calls++; return fs.ErrPermission }); err != fs.ErrPermission || calls != 2 {
		t.Error(err, calls)
	}
	if err := Insist(s.Path, func() error { calls++; return fs.ErrClosed }); err != fs.ErrClosed || calls != 3 {
		t.Error(err, calls)
	}
}

func TestOpenAllGivesTheRightsBack(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".untildone")
	deep := filepath.Join(dir, "original/files")
	os.MkdirAll(deep, 0o755)
	outside, copied, own := filepath.Join(root, "outside"), filepath.Join(deep, "a.txt"), filepath.Join(dir, ".gitignore")
	for _, path := range []string{outside, copied, own} {
		os.WriteFile(path, []byte("x"), 0o444)
	}
	os.Symlink(outside, filepath.Join(dir, "link"))
	os.Chmod(deep, 0o555)
	os.Chmod(filepath.Dir(deep), 0)
	os.Chmod(dir, 0o555)
	OpenAll(dir)
	for path, want := range map[string]fs.FileMode{outside: 0o444, copied: 0o444, own: 0o644, deep: 0o755, filepath.Dir(deep): 0o700, dir: 0o755} {
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != want {
			t.Error(path, info, err)
		}
	}
	OpenAll(filepath.Join(root, "not there"))
}

// TestAnEmptyBoxIsNoStep: an editor makes the next "- [ ]" by itself, and the model got a step without a word.
func TestAnEmptyBoxIsNoStep(t *testing.T) {
	for _, last := range []string{"- [ ]", "- [ ] ", "- [x]", "- [ ]  \n\n- [ ]"} {
		_, steps := ParseMarkdown("# Goal\n## Steps\n- [ ] Write a.txt\n  check: `test -s a.txt`\n" + last + "\n")
		if len(steps) != 1 || steps[0].Text != "Write a.txt" || steps[0].Check != "test -s a.txt" {
			t.Errorf("%q: %+v", last, steps)
		}
	}
	if _, steps := ParseMarkdown("## Steps\n- [ ]\n  Write b.txt\n- [ ] \n  check: `true`\n"); len(steps) != 2 || steps[0].Text != "Write b.txt" || steps[1].Check != "true" {
		t.Errorf("what stands below the box counts: %+v", steps)
	}
}

func TestNoTwoThingsAreSetAsideUnderOneName(t *testing.T) {
	seen := map[string]bool{}
	for range 500 {
		name := Dated("changed")
		if seen[name] {
			t.Fatalf("%s is given twice: the second file would take the place of the first", name)
		}
		seen[name] = true
	}
}
