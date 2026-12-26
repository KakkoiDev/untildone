package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
)

// story shows the journal, one line per event, or with full every word of the transcript.
func story(a *Args, root string) int {
	full, last := a.Full, a.Last
	name := "journal.jsonl"
	if full {
		name = "transcript.jsonl"
	}
	data, err := os.ReadFile(filepath.Join(root, ".untildone", name))
	if err != nil {
		return nothingHere(root)
	}
	var rows []*py.Object
	for _, line := range strings.Split(py.Decode(data), "\n") {
		value, _ := py.Loads(line)
		if row, good := value.(*py.Object); good { // else the last line, cut off by a crash
			rows = append(rows, row)
		}
	}
	switch {
	case last > 0:
		rows = rows[max(0, len(rows)-last):]
	case last < 0:
		rows = rows[min(len(rows), -last):]
	}
	var out []string
	for _, row := range rows {
		if a.JSON {
			out = append(out, py.Dumps(row, false))
			continue
		}
		when := clock(number64(row.Get("t")))
		row.Delete("t")
		if full {
			out = append(out, words(when, row))
		} else {
			out = append(out, event(when, row))
		}
	}
	if len(out) > 0 {
		page(a, strings.Join(out, "\n"))
	}
	return 0
}

func number64(value any) float64 {
	switch n := value.(type) {
	case int64:
		return float64(n)
	case float64:
		return n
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
