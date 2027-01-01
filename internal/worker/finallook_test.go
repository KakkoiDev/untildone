package worker

import (
	"slices"
	"testing"
)

func TestVariationsOfAnExample(t *testing.T) {
	var got []string
	for _, v := range variations("a 1\nb 2\n") {
		got = append(got, v.text)
	}
	want := []string{"", "a 1\n", "a 1\nb 2\n\n", "a 1\nb 2\nb 2\n", "a 1\nb\n"}
	if len(got) != len(want) {
		t.Fatalf("%q", got)
	}
	for n := range want {
		if got[n] != want[n] {
			t.Errorf("%q, want %q", got[n], want[n])
		}
	}
	if n := len(variations("one\n")); n != 3 {
		t.Errorf("one line has %d variations", n)
	}
}

func TestACrashIsNoMessage(t *testing.T) {
	for said, crash := range map[string]bool{
		"blood trap: bounds_check in main at main.blood:6: index 1 out of bounds": true,
		"Traceback (most recent call last):\nValueError: max() arg is empty":      true,
		"usage: top.py FILE":                   false,
		"error: the file has no numbers in it": false,
		"no such file: x.txt":                  false,
	} {
		if crashes.MatchString(said) != crash {
			t.Errorf("%q: %v", said, !crash)
		}
	}
}

// P731: a program that types the answer in is not told apart from a right one by the first line of a text of one line.
func TestALineIsChangedInWhatItSays(t *testing.T) {
	text := func(vs []variation) (out []string) {
		for _, v := range vs {
			out = append(out, v.text)
		}
		return out
	}
	for line, want := range map[string][]string{
		"add 7 39\n": {"add 8 40\n", "39\n", "add 7 39 add 7 39\n", "add 7 3\n", "add \n", "93 7 dda\n"},
		"Zoe\n":      {"Apf\n", "Zoe Zoe\n", "Zo\n", "Z\n", "eoZ\n"},
		"a 1\nb 2\n": nil,
		"\n":         nil,
	} {
		if got := text(otherLines(line)); !slices.Equal(got, want) {
			t.Errorf("%q: %q, want %q", line, got, want)
		}
	}
}
