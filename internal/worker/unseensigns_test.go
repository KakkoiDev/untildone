package worker

import (
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/py"
)

func TestWhatCannotBeSeenIsSpelledAndReadBack(t *testing.T) {
	for _, text := range []string{"a\fb", "a\u2028b\x1b[1m", "a\u00a0b\ufeff", "x\U000E0041y", "Zoe\u0308 Zoë", "a\u2009b"} {
		shown, back := spelled(text)
		first, _, _ := strings.Cut(shown, "\n\n`")
		if strings.ContainsFunc(shown, unseeable) || back(first) != text {
			t.Errorf("%q: %q, back %q", text, shown, back(first))
		}
	}
	for _, text := range []string{"", "a\tb\nc\r\n", "日本\u3000語 é", "👩\u200d💻", `"\u000c"`, "a\f" + `\u000c`} {
		if shown, back := spelled(text); shown != text || back(`\u000c`) != `\u000c` {
			t.Errorf("%q: %q", text, shown)
		}
	}
	answer := readBack(py.NewObject("1", py.NewObject("prints", []any{`a\u000Cb`, "c"}, "n", int64(2))), func(s string) string { return strings.ReplaceAll(s, `\u000C`, "\f") }).(*py.Object)
	if got := py.Dumps(answer, false); got != `{"1": {"prints": ["a\fb", "c"], "n": 2}}` {
		t.Error(got)
	}
	if out, same := eachPrints(2, func(n int) (string, bool) { return []string{"", "a\fb\n", "a\fb\nc\r\nd\u2028e\n"}[n], true }); !same || out[0] != "a\fb" || out[1] != "c\nd\u2028e" {
		t.Errorf("%q %v", out, same)
	}
}
