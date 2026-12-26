package worker

import (
	"bytes"
	"compress/gzip"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

var record = flag.Bool("record", false, "write testdata/recorded.txt.gz again, from what the worker does now")

// story is a run as a text that a person can read: what is new in every request, the journal, the files and the state at the end.
func story(r played) string {
	var out strings.Builder
	seen := map[string]string{}
	// once gives a text the first time, and then only where it was.
	once := func(where, text string) string {
		if first := seen[text]; first != "" && len(text) > 60 {
			start, _, _ := strings.Cut(py.Head(text, 40), "\n")
			return "(" + first + ": " + start + " ...)"
		}
		seen[text] = where
		return text
	}
	last, settings, saved := []string{}, py.NewObject(), ""
	for n, request := range r.requests {
		value, err := py.Loads(request)
		must(err)
		body, where := value.(*py.Object), "as in request "+strconv.Itoa(n)
		fmt.Fprintf(&out, "======== request %d", n)
		if r.saved[n] != saved { // what a worker that is killed here leaves
			fmt.Fprintf(&out, "\nstate.json:%s", news(saved, r.saved[n]))
			saved = r.saved[n]
		}
		for _, name := range body.Keys() {
			if text := py.Dumps(body.Get(name), false); name != "messages" && text != py.Dumps(settings.Get(name), false) {
				fmt.Fprintf(&out, "\n%s: %s", name, once(where, text))
			}
		}
		for _, name := range settings.Keys() {
			if !body.Has(name) {
				fmt.Fprintf(&out, "\n%s: left out", name)
			}
		}
		var now []string
		for _, one := range body.Get("messages").([]any) {
			m := one.(*py.Object)
			now = append(now, m.String("role")+"\n"+m.String("content"))
		}
		same := 0
		for same < min(len(last), len(now)) && last[same] == now[same] {
			same++
		}
		fmt.Fprintf(&out, "\n%d messages as before\n", same)
		for _, message := range now[same:] {
			parts := strings.Split(message, "\n\n")
			for i, part := range parts {
				parts[i] = once(where, part)
			}
			fmt.Fprintf(&out, "-------- %s\n", strings.Join(parts, "\n\n"))
		}
		last, settings = now, body
	}
	var history []string
	for _, line := range r.history {
		history = append(history, once("as before", line))
	}
	fmt.Fprintf(&out, "======== journal\n%s\n======== transcript\n%s\n======== files\n%s======== state\n%s\n======== %s\n", strings.Join(r.journal, "\n"), strings.Join(history, "\n"), r.files, r.state, r.status)
	return bashLine.ReplaceAllString(out.String(), "bash: ")
}

var bashLine = regexp.MustCompile(`bash: line \d+: `) // bash 3.2 leaves the line out

// news are the lines that were not there.
func news(before, now string) string {
	old, out := map[string]int{}, ""
	for line := range strings.Lines(before + "\n") {
		old[strings.TrimSpace(line)]++
	}
	for line := range strings.Lines(now + "\n") {
		if line = strings.TrimSpace(line); old[line] > 0 {
			old[line]--
		} else if line != "" {
			out += " " + line
		}
	}
	for line := range strings.Lines(before + "\n") {
		if line = strings.TrimSpace(line); old[line] > 0 && line != "" {
			old[line]--
			out += " (gone: " + py.Head(line, 60) + ")"
		}
	}
	return out
}

// recorded are the scenes of testdata/recorded.txt.gz: those in which every program says the same on every system, and nothing depends on time.
func recorded() map[string]scene {
	calm := []scene{projects[0], projects[2], projects[3], projects[6], projects[8],
		{goal: "Count the words of story.txt and save the result in out.txt", files: map[string]string{"story.txt": "once upon a time there\n", "TASK.md": "x\n"}, protect: []string{"TASK.md"}},
		{goal: "Words", files: map[string]string{"story.txt": "once upon a time there\n"}, steps: []task.Item{{Text: "Write words.txt with the number of words in story.txt"}, {Text: "Create an empty file done.log"}, {Text: "Delete story.txt"}, {Text: "Think about it"}}}}
	out := map[string]scene{}
	for seed := range 21 {
		out[fmt.Sprintf("seed %02d", seed)] = sceneIn(plain, calm, uint64(seed))
	}
	for name, s := range allAccidents(plain) {
		if s.cfg.FirstTokenS >= 60 && s.cfg.CheckTimeout > 1 && !strings.Contains(fmt.Sprint(s.steps), "python3") && !strings.Contains(fmt.Sprint(s.steps), "sleep") {
			out[name] = s
		}
	}
	return out
}

// TestRecorded plays scenes and compares all that was asked and written with what is recorded. The first record was written by the worker in
// Python that this one took the place of, so it also shows that the two did the same. After a change that is meant (a sentence of a prompt),
// look at the differences, and then write the record again: go test ./internal/worker -run Recorded -record
func TestRecorded(t *testing.T) {
	const file = "testdata/recorded.txt.gz"
	const next = "\n######## "
	now, want := map[string]string{}, map[string]string{}
	if !*record {
		packed, err := os.Open(file)
		must(err)
		defer packed.Close()
		reader, err := gzip.NewReader(packed)
		must(err)
		raw, err := io.ReadAll(reader)
		must(err)
		for _, one := range strings.Split(string(raw), next)[1:] {
			name, text, _ := strings.Cut(one, "\n")
			want[name] = text
		}
	}
	scenes := recorded()
	names := slices.Sorted(maps.Keys(scenes))
	if known := slices.Sorted(maps.Keys(want)); !*record && !slices.Equal(names, known) {
		t.Errorf("the scenes are\n%q\nrecorded are\n%q", names, known)
	}
	var lock sync.Mutex
	t.Run("scenes", func(t *testing.T) {
		for _, name := range names {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				seed := 7
				fmt.Sscanf(name, "seed %d", &seed)
				got := story(play(t, scenes[name], seed))
				lock.Lock()
				now[name] = got
				lock.Unlock()
				if old, there := want[name]; there && got != old {
					t.Error(firstDifference(old, got))
				}
			})
		}
	})
	if *record && !t.Failed() {
		var packed bytes.Buffer
		writer, _ := gzip.NewWriterLevel(&packed, gzip.BestCompression)
		for _, name := range names {
			fmt.Fprint(writer, next, name, "\n", now[name])
		}
		must(writer.Close())
		must(os.WriteFile(file, packed.Bytes(), 0o666))
	}
}
