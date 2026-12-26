package py

import (
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"strings"
	"testing"
)

func TestJSONSameAsPython(t *testing.T) {
	packed, err := os.ReadFile("testdata/json.jsonl.gz")
	if err != nil {
		t.Fatal(err)
	}
	in, err := gzip.NewReader(bytes.NewReader(packed))
	if err != nil {
		t.Fatal(err)
	}
	all, err := io.ReadAll(in)
	if err != nil {
		t.Fatal(err)
	}
	good := 0
	for _, line := range strings.Split(strings.TrimSpace(string(all)), "\n") {
		value, err := Loads(line)
		if err != nil {
			t.Fatal(err)
		}
		row := value.(*Object)
		text := row.String("text")
		got, err := Loads(text)
		if (err == nil) != row.Has("ascii") {
			t.Errorf("%q: %v, but Python has %v", text, err, row.Get("ascii"))
		} else if err == nil {
			good++
			if a, b, c := Dumps(got, true), Dumps(got, false), DumpsIndent(got, 1); a != row.String("ascii") || b != row.String("raw") || c != row.String("indent") {
				t.Errorf("%q:\n%s\n%s\n%s\nwant %s", text, a, b, c, row.String("indent"))
			}
		}
		if _, end, err := RawDecode(text); (err == nil) != row.Has("end") || err == nil && int64(end) != row.Get("end") {
			t.Errorf("%q ends at %d, %v, want %v", text, end, err, row.Get("end"))
		}
	}
	t.Log(good, "good ones")
	if good < 1000 {
		t.Error("where are the cases?")
	}
}

func TestObjectIsADict(t *testing.T) {
	o := NewObject("a", 1, "b", 2)
	o.Set("a", 3)
	o.Set("c", []string{"x"})
	other := o.Copy()
	o.Delete("b")
	o.Set("b", nil)
	if got := Dumps(o, true) + Dumps(other, true); got != `{"a": 3, "c": ["x"], "b": null}{"a": 3, "b": 2, "c": ["x"]}` {
		t.Error(got)
	}
	var none *Object
	if none.Has("a") || none.Get("a") != nil || none.Len() != 0 || none.Keys() != nil || none.Copy().Len() != 0 {
		t.Error("nil is an empty one")
	}
}

func TestHalvesOfAPair(t *testing.T) {
	joined, rest := "", ""
	for _, piece := range []string{`"a \ud83d"`, `"\ude00 b"`, `"\ude00"`, `"\ud83dx"`, `"é퟿\ud83d\ude00"`, `"\ud83d"`, `"\ud83d"`} {
		value, err := LoadsHalves(piece)
		if err != nil {
			t.Fatal(err)
		}
		var whole string
		whole, rest = JoinHalves(rest + value.(string))
		joined += whole
	}
	if want := "a 😀 b\uFFFD\uFFFDxé\uD7FF😀\uFFFD"; joined != want || rest != "\xED\xA0\xBD" {
		t.Errorf("%q %q", joined, rest)
	}
}
