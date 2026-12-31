package ui

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/KakkoiDev/untildone/tui/internal/engine"
)

func TestClean(t *testing.T) {
	for in, want := range map[string]string{
		"plain\ntext":                    "plain\ntext",
		"\x1b[31mred\x1b[0m":             "red",
		"\x1b[2J\x1b[Hgone":              "gone",
		"\x1b]0;title\x07 after":         "]0;title after",
		"\x1b]8;;http://x never ends":    "]8;;http://x never ends", // what follows an unfinished sequence stays readable
		"\x1b\x1b[31m[2J":                "[2J",
		"a\r\nb\rc":                      "a\nb\nc",
		"a\tb":                           "a    b",
		"nul\x00 del\x7f c1\u009b31m":    "nul del c131m",
		"\u202eevil\u202c \u2066x\u2069": "evil x",
		"broken \xff bytes":              "broken \uFFFD bytes",
		"日本 👩‍🍳":                         "日本 👩‍🍳",
	} {
		if got := clean(in); got != want {
			t.Errorf("clean(%q) = %q, want %q", in, got, want)
		}
	}
}

func FuzzClean(f *testing.F) {
	for _, s := range nasty {
		f.Add(s, 10)
	}
	f.Fuzz(func(t *testing.T, s string, w int) {
		w = 1 + (w%200+200)%200
		got := clean(s)
		if strings.ContainsFunc(got, func(r rune) bool { return r != '\n' && (r < 0x20 || r >= 0x7f && r < 0xa0) }) {
			t.Fatalf("control characters in %q", got)
		}
		if n := width(cut(oneLine(s), w)); n > w {
			t.Fatalf("cut to %d gives %d", w, n)
		}
		if n := width(fit(oneLine(s), w)); n != w {
			t.Fatalf("fit to %d gives %d", w, n)
		}
	})
}

func TestCutCountsLikeTheTerminal(t *testing.T) {
	family := "👩‍👩‍👧‍👦"
	if got := cut(family+" at home", 6); width(got) > 6 {
		t.Fatalf("%q is %d wide", got, width(got))
	}
	if got := cut(family, 5); width(got) > 5 { // the library takes it for 2 cells
		t.Fatalf("%q is %d wide", got, width(got))
	}
	if got := cut("日本語", 5); got != "日本…" {
		t.Fatal(got)
	}
}

func TestWrap(t *testing.T) {
	got := wrap("    keep the indent of code\n\nand empty lines", 14)
	want := []string{"    keep the", "indent of code", "", "and empty", "lines"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("%q", got)
	}
	for _, l := range wrap(strings.Repeat("語", 50)+strings.Repeat("x", 50), 9) {
		if width(l) > 9 {
			t.Fatalf("%q", l)
		}
	}
}

func TestSpan(t *testing.T) {
	for d, want := range map[time.Duration]string{
		0: "0 s", 59 * time.Second: "59 s", 61 * time.Second: "1 min", 90 * time.Minute: "1 h 30 min", 2 * time.Hour: "2 h", 72 * time.Hour: "3 days", -time.Hour: "0 s",
	} {
		if got := span(d); got != want {
			t.Errorf("span(%v) = %q, want %q", d, got, want)
		}
	}
}

func TestPaths(t *testing.T) {
	const home = "/home/ada"
	for in, want := range map[string]string{
		"/home/ada": "~", "/home/ada/x/y": "~/x/y", "/home/adam/x": "/home/adam/x", "/srv/x": "/srv/x",
	} {
		if got := shortPath(in, home, 0); got != want {
			t.Errorf("shortPath(%q) = %q", in, got)
		}
	}
	for w := 1; w < 30; w++ {
		if got := shortPath("/home/ada/👩‍👩‍👧‍👦 🇯🇵 ✌🏽 日本/yGk3", home, w); width(got) > w {
			t.Errorf("%q is %d wide, not %d", got, width(got), w)
		}
	}
	if got := shortPath("/srv/a/very/long/path", home, 10); got != "…long/path" {
		t.Error(got)
	}
	for in, want := range map[string]string{
		"": "", "~": home, "~/x": home + "/x", "x": "/work/x", "/a/../b": "/b", " y/ ": "/work/y", "..": "/",
	} {
		if got := fullPath(in, home, "/work"); got != want {
			t.Errorf("fullPath(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSentence(t *testing.T) {
	for in, want := range map[string]string{
		"permission denied":    "Permission denied.",
		"untildone is too old": "untildone is too old.",
		"see https://x.y/z":    "See https://x.y/z",
		"":                     "Something went wrong, and there is no message about it.",
		"\x1b[31mécole\x1b[0m": "École.",
		"Is it there?":         "Is it there?",
	} {
		if got := sentence(errors.New(in)); got != want {
			t.Errorf("sentence(%q) = %q", in, got)
		}
	}
}

func TestFind(t *testing.T) {
	lines := []line{{text: "The first Line"}, {text: "goes on", cont: true}, {text: "line"}, {text: "nothing"}}
	for q, want := range map[string]int{"line": 2, "line goes": 1, "linegoes": 1, "on line": 0, "zzz": 0, "": 0} {
		if got := find(lines, q); len(got) != want {
			t.Errorf("find(%q) = %v", q, got)
		}
	}
}

func TestPagerFollowsUntilTheReaderScrolls(t *testing.T) {
	p := pager{live: true, follow: true}
	p.resize(20, 3)
	add := func(n int) { p.set(append(p.lines, make([]line, n)...)) }
	add(10)
	if p.top != 7 {
		t.Fatal("does not start at the end")
	}
	add(5)
	if p.top != 12 {
		t.Fatal("does not follow")
	}
	p.key(press("up"))
	add(5)
	if p.top != 11 {
		t.Fatal("jumps away from the reader", p.top)
	}
	p.key(press("G"))
	add(1)
	if p.top != 18 {
		t.Fatal("G does not follow again", p.top)
	}
}

func TestAWeakCheckIsShown(t *testing.T) {
	why := "it also passes when a.txt is empty"
	p := taskPage{task: engine.Task{Project: engine.Project{Exists: true, Steps: []engine.Step{
		{ID: 1, Text: "one", Check: "test -f a.txt", CheckFrom: "user", Status: "done", Weak: []string{why + "\x1b[2J"}},
		{ID: 2, Text: "two", Check: "true", CheckFrom: "user", Status: "done"},
		{ID: 3, Text: "three", Check: "true", CheckFrom: "user", Status: "active", Weak: []string{"from an earlier look"}}}}}}
	out := fmt.Sprint(p.stepLines(100))
	for text, times := range map[string]int{"weak: " + why: 1, "but its check is weak": 1, "done, its check passes": 1, "earlier look": 0, "\x1b": 0} {
		if n := strings.Count(out, text); n != times {
			t.Errorf("%q: %d times, want %d\n%s", text, n, times, out)
		}
	}
}

func TestAStepWithoutWorkIsNotCalledChecked(t *testing.T) {
	got := stepState(engine.Step{Status: "done", NoWork: "a.in is what step 1 is checked against"})
	if got.mark != "-" || got.words != "nothing to do: a.in is what step 1 is checked against" {
		t.Errorf("%+v", got)
	}
}

func TestWithoutColoursTheExampleInAFieldIsFaint(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	if !newTheme(true).form.Focused.TextInput.Placeholder.GetFaint() {
		t.Error("the example looks like typed text")
	}
}
