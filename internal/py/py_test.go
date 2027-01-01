package py

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/KakkoiDev/untildone/internal/tables"
)

// testdata/cases.json.bz2 is what Python answered (testdata/cases.py).
type cases struct {
	Regex []struct {
		Pattern, Flags, Text, Sub string
		All                       [][][2]int
		Match, Full               [][2]int
	}
	Texts []struct {
		Text                                                   string
		N, Len                                                 int
		Lines, Keep, Split, Shlex                              []string
		Strip, Lstrip, Rstrip, Head, Tail, Quote, Repr, Escape string
	}
	Numbers [][2]any
}

func load(t *testing.T) (out cases) {
	if err := json.Unmarshal(tables.Read(t, "testdata/cases.json.bz2"), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func spans(m *Match) (out [][2]int) {
	if m != nil {
		for n := range len(m.spans) / 2 {
			out = append(out, [2]int{m.Start(n), m.End(n)})
		}
	}
	return out
}

func TestRegexpAsInPython(t *testing.T) {
	flags := map[rune]int{'I': I, 'M': M, 'S': S}
	bad := 0
	for _, c := range load(t).Regex {
		all := asPython
		for _, f := range c.Flags {
			all |= flags[f]
		}
		re := Compile(c.Pattern, all)
		found := [][][2]int{}
		for _, m := range re.FindIter(c.Text) {
			found = append(found, spans(m))
		}
		if !reflect.DeepEqual(found, c.All) || !reflect.DeepEqual(spans(re.Match(c.Text)), c.Match) ||
			!reflect.DeepEqual(spans(re.Fullmatch(c.Text)), c.Full) || re.Sub("#", c.Text) != c.Sub {
			t.Errorf("%q %s on %q:\n got %v\nwant %v", c.Pattern, c.Flags, c.Text, found, c.All)
			if bad++; bad > 10 {
				t.FailNow()
			}
		}
	}
}

// A name ended at the first vowel sign of Hindi, and at an accent that is a character of its own.
func TestAWordHasItsMarks(t *testing.T) {
	for _, name := range []string{"हिन्दी.py", "gro\u0308ße.txt", "می\u200cخواهم.txt", "ผู้ใช้.csv"} {
		if got := Compile(`[\w./-]+`).FindAll("make " + name + " now"); !reflect.DeepEqual(got, []string{"make", name, "now"}) {
			t.Errorf("%q: %q", name, got)
		}
		if Compile(`\b`+Escape(name)+`\b`).Search("make "+name+" now") == nil {
			t.Errorf("%q has no end or no beginning", name)
		}
	}
}

func TestASignBeforeANameIsNoPartOfIt(t *testing.T) {
	if got := Compile(`[\w./-]+`).FindAll("⚙\ufe0fmain.py 1\ufe0f\u20e3a.py"); !reflect.DeepEqual(got, []string{"main.py", "1", "a.py"}) {
		t.Errorf("%q", got)
	}
}

func TestTextAsInPython(t *testing.T) {
	data := load(t)
	for _, c := range data.Texts {
		same := func(what string, got, want any) {
			a, b := reflect.ValueOf(got), reflect.ValueOf(want)
			if !(a.Kind() == reflect.Slice && a.Len() == 0 && b.Len() == 0) && !reflect.DeepEqual(got, want) {
				t.Errorf("%s of %q:\n got %q\nwant %q", what, c.Text, got, want)
			}
		}
		same("Splitlines", Splitlines(c.Text), c.Lines)
		same("SplitlinesKeep", SplitlinesKeep(c.Text), c.Keep)
		same("Split", Split(c.Text), c.Split)
		same("Strip", Strip(c.Text), c.Strip)
		same("Lstrip", Lstrip(c.Text), c.Lstrip)
		same("Rstrip", Rstrip(c.Text), c.Rstrip)
		same("Head", Head(c.Text, c.N), c.Head)
		same("Tail", Tail(c.Text, c.N), c.Tail)
		same("Quote", Quote(c.Text), c.Quote)
		same("Repr", Repr(c.Text), c.Repr)
		same("Escape", Escape(c.Text), c.Escape)
		if Len(c.Text) != c.Len {
			t.Errorf("Len of %q: %d, not %d", c.Text, Len(c.Text), c.Len)
		}
		words, err := ShlexSplit(c.Text)
		if (err != nil) != (c.Shlex == nil) {
			t.Errorf("ShlexSplit of %q: %v, Python says %q", c.Text, err, c.Shlex)
		}
		same("ShlexSplit", words, c.Shlex)
	}
	for _, c := range data.Numbers {
		if G(c[0].(float64)) != c[1] {
			t.Errorf("G(%v) = %s, not %s", c[0], G(c[0].(float64)), c[1])
		}
	}
}

func TestALimitedSearchGivesUp(t *testing.T) {
	bad := Compile(`(?:a|a)*b`)
	if re := bad.Limited(1000); re.Search("xxaab") == nil || re.Search("xx") != nil {
		t.Error("the limit is too low")
	}
	defer func() {
		if why, _ := recover().(TooLong); why.Pattern != `(?:a|a)*b` {
			t.Errorf("%v", why)
		}
	}()
	bad.Limited(1000).Search("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
	t.Error("it came to an end")
}
