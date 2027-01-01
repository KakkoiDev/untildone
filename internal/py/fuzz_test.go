package py

import (
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

// FuzzJSON: what is read can be written, and reads as the same again.
func FuzzJSON(f *testing.F) {
	for _, text := range []string{"", "{", `{"a":1,"a":[null,true,-0.0,1e400,NaN,-Infinity]}`, `"\ud800\udc00\ud800x\udfff"`, `"\u00`, `123456789012345678901234567890`, "[[[[]]]]", `{"":{}}`, "1.", "-", "1e+", "\"\t\n\""} {
		f.Add(text)
	}
	f.Fuzz(func(t *testing.T, text string) {
		JoinHalves(text)
		RawDecode(text)
		LoadsHalves(text)
		value, err := Loads(text)
		if err != nil {
			return
		}
		for _, ascii := range []bool{true, false} {
			once := Dumps(value, ascii)
			again, err := Loads(once)
			if err != nil || Dumps(again, ascii) != once || !utf8.ValidString(once) {
				t.Errorf("%q is written as %q: %v", text, once, err)
			}
		}
		Str(value)
		DumpsIndent(value, 2)
	})
}

// FuzzRegexp: on patterns that mean the same to Go's own matcher, both find the same.
func FuzzRegexp(f *testing.F) {
	patterns := []string{`a*b+c?`, `(a|ab)(c|bcd)(d*)`, `(?:a+?b)*c`, `[^a-c.]{2,3}x*?`, `x(y(z)?)+`, `^(?:ab|a)*$`, `a{0,2}b{1,}`, `[0-9]+(?:\.[0-9]+)?:([0-9]+)`, `(a*)*b`, `(a|b*)+c`, `.*?,`, `[\]\[^-]+`}
	var ours []*Regexp
	var theirs []*regexp.Regexp
	for _, p := range patterns {
		ours = append(ours, Compile(p).Limited(100_000))
		theirs = append(theirs, regexp.MustCompile(p))
	}
	for _, text := range []string{"", "abcd", "aaabbbc", "xyzyy", "ab\nab", "12.5:7", "[]^-,"} {
		for n := range patterns {
			f.Add(uint8(n), text)
		}
	}
	f.Fuzz(func(t *testing.T, n uint8, text string) {
		k := int(n) % len(patterns)
		if len(text) > 30 || !utf8.ValidString(text) || strings.HasSuffix(text, "\n") { // Python's $ is also before the last line break
			return
		}
		defer func() {
			if wrong := recover(); wrong != nil {
				if _, long := wrong.(TooLong); !long {
					panic(wrong)
				}
			}
		}()
		var got []int
		if m := ours[k].Search(text); m != nil {
			got = m.spans
		}
		want := theirs[k].FindStringSubmatchIndex(text)
		// Go forgets the group of a round that a later round went without; Python keeps it. Where the whole match differs, one is wrong.
		if got != nil && want != nil {
			got, want = got[:2], want[:2]
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s on %q: %v, Go has %v", patterns[k], text, got, want)
		}
	})
}
