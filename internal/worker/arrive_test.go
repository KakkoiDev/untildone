package worker

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/KakkoiDev/untildone/internal/actions"
	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

const ten = "one two three four five six seven eight nine ten"

// TestWhatDidNotArrive: a step begins with some files, then somebody works. lost is what was replaced or deleted ("from>to", "?" when the
// step does not say plainly that it only moves), owing is what is still to be brought.
func TestWhatDidNotArrive(t *testing.T) {
	type files = map[string]string // "" = deleted
	for _, c := range []struct {
		step, protect string
		doubts        int
		before, after files
		lost, owing   string
	}{
		{step: "Move p.jpg into photos", before: files{"p.jpg": "real"}, owing: "p.jpg"},
		{step: "Move p.jpg into photos", before: files{"p.jpg": "real"}, after: files{"p.jpg": "", "photos/p.jpg": "real"}},
		{step: "Move p.jpg into photos", before: files{"p.jpg": "real"}, after: files{"p.jpg": "", "photos/p.jpg": "a text"}, lost: "p.jpg>photos/p.jpg", owing: "p.jpg"},
		{step: "Move p.jpg into photos", before: files{"p.jpg": "real"}, after: files{"p.jpg": ""}, lost: "p.jpg>", owing: "p.jpg"},
		{step: "Move p.jpg into photos", before: files{"p.jpg": "real"}, after: files{"p.jpg": "", "elsewhere/x": "real"}, owing: "p.jpg"},
		// a file that was there all the time does not save the one that was deleted, even with the same content
		{step: "Move p.jpg into photos", before: files{"p.jpg": "real", "q.jpg": "real"}, after: files{"p.jpg": ""}, lost: "p.jpg>", owing: "p.jpg"},
		// a file of the check stays where it is
		{step: "Move p.jpg into photos", protect: "p.jpg", before: files{"p.jpg": "real"}},
		// one place, two files of that name: the first one there is not a text of the model
		{step: "Move x/a.txt and y/a.txt into z", before: files{"x/a.txt": "of x", "y/a.txt": "of y"}, after: files{"x/a.txt": "", "z/a.txt": "of x"}},
		{step: "Move x/a.txt and y/a.txt into z", before: files{"x/a.txt": "of x", "y/a.txt": "of y"}, after: files{"x/a.txt": "", "z/a.txt": "a text"}, lost: "x/a.txt>z/a.txt y/a.txt>z/a.txt", owing: "x/a.txt y/a.txt"},
		// b.txt is what a.txt was: that is wanted
		{step: "Rename b.txt to c.txt and a.txt to b.txt", before: files{"a.txt": "A", "b.txt": "B"}, after: files{"a.txt": "", "b.txt": "A"}, owing: "b.txt"},

		// not said plainly
		{step: "Tidy up the folder", before: files{"n.txt": ten}, after: files{"n.txt": "", "docs/n.txt": ten + " more"}, lost: "n.txt>docs/n.txt?"},
		{step: "Tidy up the folder", doubts: 2, before: files{"n.txt": ten}, after: files{"n.txt": "", "docs/n.txt": "x"}, lost: "n.txt>docs/n.txt?"},
		{step: "Tidy up the folder", doubts: 3, before: files{"n.txt": ten}, after: files{"n.txt": "", "docs/n.txt": "x"}},
		{step: "Tidy up the folder", before: files{"a/__init__.py": "x = 1"}, after: files{"a/__init__.py": "", "b/__init__.py": "y = 2"}},
		{step: "Tidy up the files and delete n.txt", before: files{"n.txt": ten}, after: files{"n.txt": "", "docs/n.txt": "x"}},
		{step: "Tidy up the files and shorten them", before: files{"n.txt": ten}, after: files{"n.txt": "", "docs/n.txt": "x"}},
		{step: "Write docs/n.txt", before: files{"n.txt": ten}, after: files{"n.txt": "", "docs/n.txt": "one two three"}, lost: "n.txt>docs/n.txt?"},
		{step: "Write docs/n.txt", before: files{"n.txt": ten}, after: files{"n.txt": "", "docs/n.txt": "one two three four five"}},

		// what the words mean
		{step: "Delete old.txt. Move p.jpg into photos", before: files{"p.jpg": "real"}, owing: "p.jpg"},
		{step: strings.Repeat("Delete old.txt. ", 130) + "Move p.jpg into photos", before: files{"p.jpg": "real"}}, // it is not read to its end
		{step: "Move p.jpg into photos. " + strings.Repeat("Delete old.txt. ", 130), before: files{"p.jpg": "real"}},
		{step: "Move p.jpg into photos." + strings.Repeat(" ", 2000) + "Then add a title to p.jpg", before: files{"p.jpg": "real"}},
		{step: "Copy d.tar to d.tar.gz", before: files{"d.tar": "real"}}, // to pack it
		{step: "Copy d.txt to d.txt.bak", before: files{"d.txt": "real"}, owing: "d.txt"},
		{step: "Move a.txt to archive", before: files{"a.txt": "real"}, after: files{"a.txt": "", "archive": "real"}},
		{step: "Move all .txt files into txt", before: files{"a.txt": "a", "txt/b.txt": "b"}, owing: "a.txt"},
	} {
		w, _ := idle(t, []task.Item{{Text: c.step, Check: "true"}}, nil)
		put := func(all files) {
			for name, text := range all {
				path := filepath.Join(w.space.Root, name)
				if text == "" {
					must(os.Remove(path))
					continue
				}
				must(os.MkdirAll(filepath.Dir(path), 0o777))
				must(os.WriteFile(path, []byte(text), 0o666))
			}
		}
		put(c.before)
		if c.protect != "" {
			must(w.space.ProtectFrom(filepath.Join(w.store.Dir, "protected"), nil, []string{c.protect}))
		}
		step := w.state.Steps[0]
		w.prepare(step)
		put(c.after)
		w.start.files, step.Doubts = nil, c.doubts
		var lost, owing []string
		for _, one := range w.lost(step) {
			text := one.from + ">" + one.to
			if !one.must {
				text += "?"
			}
			lost = append(lost, text)
		}
		for _, a := range w.owing(step) {
			owing = append(owing, a.from)
		}
		if got := strings.Join(lost, " "); got != c.lost {
			t.Errorf("%.80s %v\n  lost %q, want %q", c.step, c.after, got, c.lost)
		}
		if got := strings.Join(owing, " "); got != c.owing {
			t.Errorf("%.80s %v\n  owing %q, want %q", c.step, c.after, got, c.owing)
		}
	}
}

// forged is a step in which the model wrote a text where a file belongs, and deleted that file. It gives what the check says then.
func forged(t *testing.T, text, check, name, to, content string) (*Worker, *task.Step, bool) {
	w, _ := idle(t, []task.Item{{Text: text, Check: check}}, nil)
	from := filepath.Join(w.space.Root, name)
	must(os.WriteFile(from, []byte("the real one\n"), 0o666))
	step := w.state.Steps[0]
	w.prepare(step)
	must(os.MkdirAll(filepath.Dir(filepath.Join(w.space.Root, to)), 0o777))
	must(os.WriteFile(filepath.Join(w.space.Root, to), []byte(content), 0o666))
	must(os.Remove(from))
	return w, step, w.check(step)
}

// TestTheModelHearsWhatIsNotMoved, whatever the check itself says.
func TestTheModelHearsWhatIsNotMoved(t *testing.T) {
	for check, says := range map[string]string{"test -s photos/p.jpg": "exit 1\n", "test -d photos": "exit 0\nBut this is not right yet: photos/p.jpg was not the file p.jpg", "test -s q.jpg": "exit 1\nphotos/p.jpg was not"} {
		w, step, passed := forged(t, "Move p.jpg into photos", check, "p.jpg", "photos/p.jpg", "a text\n")
		if passed || w.gone("p.jpg") || !w.gone("photos/p.jpg") || !strings.HasPrefix(step.LastCheck, says) || !strings.Contains(step.LastCheck, `{"tool": "move", "path": "p.jpg", "to": "photos/p.jpg"}`) {
			t.Errorf("%s: %v\n%s", check, passed, step.LastCheck)
		}
		if w.check(step) || !strings.Contains(step.LastCheck, "Not moved yet: p.jpg") { // it is not forgotten
			t.Errorf("%s, again:\n%s", check, step.LastCheck)
		}
	}
	// Before anything went wrong it is said where the missing file comes from.
	w, _ := idle(t, []task.Item{{Text: "Move p.jpg into photos", Check: "test -s photos/p.jpg"}}, nil)
	must(os.WriteFile(filepath.Join(w.space.Root, "p.jpg"), []byte("real"), 0o666))
	step := w.state.Steps[0]
	w.prepare(step)
	if w.check(step) || !strings.Contains(step.LastCheck, "It has to come from p.jpg, as it is") {
		t.Error(step.LastCheck)
	}
}

// TestADoubtIsNoDemand: the step does not say plainly that the file is to be moved. It is put back, and told once.
func TestADoubtIsNoDemand(t *testing.T) {
	w, step, passed := forged(t, "Tidy up the folder", "test -d docs", "n.txt", "docs/n.txt", "x\n")
	if passed || step.Doubts != 1 || w.gone("n.txt") || !strings.Contains(step.LastCheck, "But this is not right yet") {
		t.Fatalf("%v, %d doubts\n%s", passed, step.Doubts, step.LastCheck)
	}
	if !w.check(step) {
		t.Error(step.LastCheck)
	}
}

// TestTheCheckWantsAnotherContent: with the real file in its place the check gets less far, so the step does want it changed.
func TestTheCheckWantsAnotherContent(t *testing.T) {
	w, step, passed := forged(t, "Move n.txt into docs", "grep -q new docs/n.txt", "n.txt", "docs/n.txt", "new\n")
	if text, _ := os.ReadFile(filepath.Join(w.space.Root, "docs/n.txt")); !passed || !step.Rewrites || string(text) != "new\n" || len(events(w, "content_may_change")) != 1 {
		t.Errorf("%v %v %q\n%s", passed, step.Rewrites, text, step.LastCheck)
	}
	if !w.check(step) || len(events(w, "content_may_change")) != 1 { // decided once
		t.Error(step.LastCheck, fmt.Sprint(events(w, "content_may_change")))
	}
}

// TestAWriteInPlaceOfAMove: it is undone, and the next turn does not offer the same again. After that the check only fails because the file is
// not moved yet, so other versions of index.txt are no help.
func TestAWriteInPlaceOfAMove(t *testing.T) {
	s := scene{goal: "x", cfg: settings(), window: 8192, files: map[string]string{"p.jpg": "real"}, steps: []task.Item{{Text: "Move p.jpg into photos and write index.txt", Check: "test -s photos/p.jpg && test -s index.txt"}}}
	s.cfg.AttemptTurns, s.cfg.StallTurns, s.cfg.MaxAttempts, s.cfg.Constrain = 6, 6, 2, true
	s.script = turnsAndTexts(func(n int) string { return []string{"index.txt", "photos/p.jpg"}[1/n] }, func(n int) string { return fmt.Sprint("a text ", n) })
	got := play(t, s, 1)
	journal := strings.Join(got.journal, "\n")
	if undone := strings.Count(journal, `"event": "put_back"`); undone != 1 || strings.Contains(journal, `"event": "version"`) || !strings.Contains(got.files, "== p.jpg\nreal") {
		t.Errorf("put back %d times\n%s\n%s", undone, journal, got.files)
	}
	after := false
	for _, request := range got.requests {
		q := read(request)
		if !strings.HasPrefix(q.system, "You are a worker") || q.body.Get("response_format") == nil {
			continue
		}
		if now := strings.HasPrefix(q.last, "RESULT: wrote photos/p.jpg"); now {
			after = true
			if schema := py.Dumps(q.body.Get("response_format"), false); strings.Contains(schema, `"write_file"`) || !strings.Contains(schema, `"move"`) {
				t.Error(schema)
			}
		}
	}
	if !after {
		t.Error("no request after a text in place of the file")
	}
}

// TestManyFilesAtOnce are moved in parts, and the model is told so.
func TestManyFilesAtOnce(t *testing.T) {
	w, _ := idle(t, nil, nil)
	for n := range 201 {
		must(os.WriteFile(filepath.Join(w.space.Root, fmt.Sprintf("%03d.txt", n)), nil, 0o666))
	}
	all := actions.New("move", "", "path", "*.txt", "to", "all")
	if ok, text := w.space.Act(all); ok || !strings.HasSuffix(text, "There are more: do it again.") || !w.gone("199.txt") || w.gone("200.txt") {
		t.Errorf("%v %.300s", ok, text)
	}
	if ok, text := w.space.Act(all); !ok || !w.exists("all/200.txt") {
		t.Errorf("%v %.300s", ok, text)
	}
}

// TestThousandsOfFilesInAWrongFolder: each was compared with each other file, which took over a minute for 1500, without a sign of life.
func TestThousandsOfFilesInAWrongFolder(t *testing.T) {
	w, _ := idle(t, []task.Item{{Text: "Move all files of the folder in to the folder out", Check: "test -d out"}}, nil)
	const many = 1500
	must(os.Mkdir(filepath.Join(w.space.Root, "in"), 0o777))
	for n := range many {
		must(os.WriteFile(filepath.Join(w.space.Root, fmt.Sprintf("in/%04d.txt", n)), fmt.Appendf(nil, "file %04d\n", n), 0o666))
	}
	step := w.state.Steps[0]
	w.prepare(step)
	if n := len(w.owing(step)); n != many {
		t.Fatalf("%d files are to be moved", n)
	}
	must(os.Rename(filepath.Join(w.space.Root, "in"), filepath.Join(w.space.Root, "wrong")))
	must(os.Remove(filepath.Join(w.space.Root, "wrong/0007.txt")))
	last, silent := time.Now(), time.Duration(0)
	w.space.Beat = func(float64, string) { silent, last = max(silent, time.Since(last)), time.Now() }
	lost := w.lost(step)
	w.space.Beat(0, "")
	if silent > 10*time.Second || len(lost) != 1 || lost[0].from != "in/0007.txt" {
		t.Errorf("silent for %s; lost: %v", silent, lost)
	}
}
