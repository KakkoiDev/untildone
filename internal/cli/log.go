package cli

import (
	"fmt"
	"github.com/KakkoiDev/untildone/internal/supervisor"
	"os"
	"path/filepath"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// story shows the journal, one line per event, or with full every word of the transcript.
func story(a *Args, root string) int {
	full, last := a.Full, a.Last
	name := "journal.jsonl"
	if full {
		name = "transcript.jsonl"
	}
	path := filepath.Join(root, ".untildone", name)
	file, err := os.Open(path)
	if err != nil {
		if full && isFile(filepath.Join(root, ".untildone", "journal.jsonl")) { // a run was here, but it never came to speak with a model
			tell("No prompt was sent to a model here, so there is no prompt and no reply to show. What happened instead: untildone log" + at(root))
			return 0
		}
		return nothingHere(root)
	}
	file.Close()
	line := func(row *py.Object) string {
		if a.JSON {
			return py.Dumps(row, false)
		}
		when := clock(supervisor.Float(row.Get("t")))
		row.Delete("t")
		if full {
			return words(when, row)
		}
		return event(when, row)
	}
	// One row at a time, and of the rows not asked for nothing is kept: see task.Rows.
	var out []string
	var tail []*py.Object // the last `last` rows
	n := 0
	for row := range task.Rows(path) {
		switch {
		case last > 0:
			if tail = append(tail, row); len(tail) > last {
				tail = tail[1:]
			}
		case n >= -last:
			out = append(out, line(row))
		}
		n++
	}
	for _, row := range tail {
		out = append(out, line(row))
	}
	if len(out) > 0 {
		page(a, strings.Join(out, "\n"))
	}
	return 0
}

func event(when string, row *py.Object) string {
	var pairs []string
	for _, key := range row.Keys() {
		value := row.Get(key)
		if list, isList := value.([]any); key == "event" || value == nil || value == "" || isList && len(list) == 0 {
			continue
		}
		pairs = append(pairs, key+"="+py.Head(oneLine(py.Str(value)), 160))
	}
	return when + " " + py.Str(row.Get("event")) + " " + strings.Join(pairs, " ")
}

func words(when string, row *py.Object) string {
	out := []string{fmt.Sprintf("===== %s  (%s earlier messages unchanged)", when, py.Str(row.Get("kept")))}
	messages, _ := row.Get("new").([]any)
	for _, message := range messages {
		if m, good := message.(*py.Object); good {
			out = append(out, "--- "+m.String("role")+"\n"+m.String("content"))
		}
	}
	if thinking := row.String("thinking"); thinking != "" {
		out = append(out, "--- THINKING\n"+thinking)
	}
	cut := row.String("cut")
	if cut != "" {
		cut = " (cut: " + cut + ")"
	}
	return strings.Join(append(out, "--- REPLY"+cut+"\n"+row.String("reply")+"\n"), "\n")
}
