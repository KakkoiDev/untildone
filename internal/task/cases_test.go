package task

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"unicode/utf16"
)

// The table of SPEC.md, the same for every implementation.
func TestTableTaskMD(t *testing.T) {
	data, err := os.ReadFile("../../tests/cases/task_md.json")
	if err != nil {
		t.Fatal(err)
	}
	var all struct {
		Cases []struct {
			In  string
			Out struct {
				Goal  string
				Steps []Item
			}
		}
	}
	if err := json.Unmarshal(data, &all); err != nil {
		t.Fatal(err)
	}
	for _, c := range all.Cases {
		if goal, steps := ParseMarkdown(c.In); goal != c.Out.Goal || !reflect.DeepEqual(steps, c.Out.Steps) {
			t.Errorf("%q: %q %+v\nwant %+v", c.In, goal, steps, c.Out)
		}
	}
	t.Log(len(all.Cases))
}

// What a person sees in a file, however it was saved: the first line of each step and its check, as `untildone check` prints them.
func TestTableTaskFiles(t *testing.T) {
	data, err := os.ReadFile("../../tests/cases/task_files.json")
	if err != nil {
		t.Fatal(err)
	}
	var all []struct {
		Why, File, Encoding string
		Steps               [][2]string
	}
	if err := json.Unmarshal(data, &all); err != nil {
		t.Fatal(err)
	}
	for _, c := range all {
		raw := []byte(c.File)
		switch c.Encoding {
		case "":
		case "utf-8-sig":
			raw = append([]byte("\ufeff"), raw...)
		case "utf-16":
			raw = []byte{0xff, 0xfe}
			for _, unit := range utf16.Encode([]rune(c.File)) {
				raw = append(raw, byte(unit), byte(unit>>8))
			}
		case "latin-1":
			raw = nil
			for _, letter := range c.File {
				raw = append(raw, byte(letter))
			}
		default:
			t.Fatal(c.Encoding)
		}
		path := filepath.Join(t.TempDir(), "TASK.md")
		os.WriteFile(path, raw, 0o666)
		text, err := ReadText(path)
		if err != nil {
			t.Fatal(err)
		}
		_, steps := ParseMarkdown(text)
		got := [][2]string{}
		for _, s := range steps {
			first, _, _ := strings.Cut(s.Text, "\n")
			got = append(got, [2]string{first, s.Check})
		}
		if !reflect.DeepEqual(got, c.Steps) {
			t.Errorf("%s:\n got %q\nwant %q", c.Why, got, c.Steps)
		}
	}
	t.Log(len(all))
}
