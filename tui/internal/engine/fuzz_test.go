package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

// go test -fuzz=FuzzJournal -fuzztime=30s ./internal/engine

func clean(t *testing.T, texts ...string) {
	t.Helper()
	for _, text := range texts {
		if !utf8.ValidString(text) || strings.ContainsFunc(text, unicode.IsControl) {
			t.Fatalf("not fit for one line on a screen: %q", text)
		}
	}
}

func seed(f *testing.F, name string, most int) {
	f.Helper()
	for _, s := range samples {
		data, err := os.ReadFile(filepath.Join("testdata", s, "record", name))
		if err != nil {
			f.Fatal(err)
		}
		f.Add(data[:min(most, len(data))])
	}
	for _, text := range []string{"", "{}", "null", "[]", "{\"t\":1e999}", "{\"t\":-1}", "\xff\xfe\x00", "{\"event\":\"turn\",\"tool\":\"\\u0000\\ud800\"}", "{\"event\": \"end\", \"cut\": [1]}\n\n{"} {
		f.Add([]byte(text))
	}
}

func FuzzJournal(f *testing.F) {
	for _, s := range samples {
		data, _ := os.ReadFile(filepath.Join("testdata", s, "record", "journal.jsonl"))
		for _, line := range strings.Split(string(data), "\n")[:20] {
			f.Add([]byte(line))
		}
	}
	seed(f, "journal.jsonl", 2000)
	f.Fuzz(func(t *testing.T, data []byte) {
		for line := range strings.Lines(string(data)) {
			e := eventOf([]byte(line))
			clean(t, e.Kind, e.Text)
			if e.Text == "" || utf8.RuneCountInString(e.Text) > 400 || !utf8.ValidString(e.Raw) {
				t.Fatalf("%q: %+v", line, e)
			}
			if r, ok := decodeRow([]byte(line)); ok && len(line) < 120 && rescuesIn([]byte(line)) != r.rescues() && strings.Count(line, `"event"`) < 2 && strings.Count(line, `"cut"`) < 2 {
				t.Fatalf("%q: the quick count says %d, the slow one %d", line, rescuesIn([]byte(line)), r.rescues())
			}
		}
	})
}

func FuzzTranscript(f *testing.F) {
	seed(f, "transcript.jsonl", 6000)
	f.Fuzz(func(t *testing.T, data []byte) {
		for line := range strings.Lines(string(data)) {
			e, _ := exchangeOf([]byte(line))
			clean(t, e.Cut)
			for _, text := range append([]string{e.Reply, e.Thinking}, func() (all []string) {
				for _, m := range e.New {
					all = append(all, m.Role, m.Content)
				}
				return
			}()...) {
				if !utf8.ValidString(text) {
					t.Fatalf("%q", text)
				}
			}
		}
	})
}

func FuzzState(f *testing.F) {
	seed(f, "state.json", 1<<20)
	l, dir := local(f), f.TempDir()
	write(f, under(dir, "journal.jsonl"), "{}\n")
	f.Fuzz(func(t *testing.T, data []byte) {
		write(t, under(dir, "state.json"), string(data))
		p, _ := l.Project(dir)
		clean(t, p.Status, p.Model, p.Now)
		if !p.Exists || p.Alive || !utf8.ValidString(p.Goal) {
			t.Fatalf("%+v", p)
		}
		for _, s := range p.Steps {
			clean(t, s.Status)
		}
	})
}

func FuzzHeartbeat(f *testing.F) {
	seed(f, "heartbeat.json", 1000)
	l, dir := local(f), f.TempDir()
	write(f, under(dir, "state.json"), `{"goal":"x","status":"running"}`)
	f.Fuzz(func(t *testing.T, data []byte) {
		write(t, under(dir, "heartbeat.json"), string(data))
		p, err := l.Project(dir)
		clean(t, p.Now)
		if err != nil || p.Alive != (p.Now != "") {
			t.Fatalf("%+v %v", p, err)
		}
	})
}

func FuzzQueue(f *testing.F) {
	for _, text := range []string{"", "[]", `[{"id": 1, "task": "make x", "dir": "/p", "check": "", "status": "waiting", "rounds": 0, "errors": 0, "result": "", "first": false}]`,
		`[{"task":"/etc/hosts","status":"running"},{"task":"\u001b[2J","dir":"\u0000"},3]`, `{"a":[]}`, "[[[["} {
		f.Add([]byte(text))
	}
	l := local(f)
	f.Fuzz(func(t *testing.T, data []byte) {
		write(t, l.queue, string(data))
		list, _ := l.Tasks()
		for _, task := range list {
			clean(t, task.Goal, string(task.Status), task.Result)
			if task.Goal == "" || task.Status == "" {
				t.Fatalf("%+v", task)
			}
		}
	})
}

func FuzzTaskFile(f *testing.F) {
	f.Add(oneStep)
	f.Add("- [ ] a\n  b\r\n\x00check: x\n#\n## Steps\n1) x\n   y\u2028")
	f.Fuzz(func(t *testing.T, text string) {
		text = strings.ToValidUTF8(text, "?")
		goal, steps := parseTask(text)
		clean(t, title(goal))
		for _, s := range steps {
			clean(t, title(s))
		}
	})
}

func FuzzCheckOutput(f *testing.F) {
	f.Add("1. a\n   check: x\n   PROBLEM: it cannot run: one\nmore\n2. b\n   ok: it runs\n2 steps, ready to run\n")
	f.Fuzz(func(t *testing.T, text string) {
		if n := len(checksIn(text)); n > strings.Count(text, "\n")+1 {
			t.Fatal(n)
		}
	})
}

// Whatever happens to the file between two calls, reading goes on, ends, and gives whole lines only.
func FuzzFollow(f *testing.F) {
	f.Add([]byte("a\nb\nc"), []byte("a\nb\nc\nd\n"), int64(4))
	f.Add([]byte("a\nb\n"), []byte("a"), int64(4))
	f.Add([]byte(""), []byte("\n\n\n"), int64(-1))
	l := local(f)
	path := filepath.Join(l.home, "file")
	f.Fuzz(func(t *testing.T, before, now []byte, after int64) {
		const most = 8
		write(t, path, string(before))
		found, err := l.lines(path, after, most)
		if err != nil {
			t.Fatal(err)
		}
		write(t, path, string(now))
		at, still := found.next, 0
		for range 2*len(now) + 4 {
			found, err = l.lines(path, at, most)
			if err != nil || found.next < 0 || found.next > int64(len(now)) {
				t.Fatal(found, err)
			}
			if len(found.data) > 0 && (found.data[len(found.data)-1] != '\n' || !strings.Contains(string(now), string(found.data))) {
				t.Fatalf("%q", found.data)
			}
			if found.next == at {
				if still++; still == 2 {
					break
				}
			}
			at = found.next
		}
		if rest := string(now[at:]); still < 2 || strings.Contains(rest, "\n") && at > 0 {
			t.Fatalf("stopped at %d of %q (from %q)", at, now, before)
		}
	})
}
