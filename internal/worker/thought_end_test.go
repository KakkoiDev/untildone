package worker

import "testing"

func TestAfterThought(t *testing.T) {
	for reply, want := range map[string]string{
		"I could run it.\n</think>\n\nok":              "ok",
		"</think>\r\n\r\nok":                           "ok",
		"<think>\na\n</think>\n\nok":                   "<think>\na\n</think>\n\nok", // Parse and Body know this one
		`{"tool":"run","command":"grep '</think>' a"}`: `{"tool":"run","command":"grep '</think>' a"}`,
		"a = 1\n</think>\nb = 2\n":                     "a = 1\n</think>\nb = 2\n",
	} {
		if got := afterThought(reply); got != want {
			t.Errorf("%q: got %q, want %q", reply, got, want)
		}
	}
}
