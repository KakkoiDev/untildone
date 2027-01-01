package ui

import (
	"strings"
	"testing"
)

// Japanese text with a hyphen came out a column or two too wide, and the end of the line was cut off on the screen.
func TestAWrappedLineIsNeverTooWide(t *testing.T) {
	was := graphemes.Load()
	defer graphemes.Store(was)
	for _, joined := range []bool{false, true} {
		graphemes.Store(joined)
		for text, w := range map[string]int{
			"a漢、-字b、- -": 8, "、、漢b。b字a字。、 ba 漢-- 、 a 、漢、a。、-a漢、-字b、- - ": 12,
			"✅🎉 ✅-a✅- aa-": 15, "漢 漢a …-漢漢  -漢🎉漢✅ a🎉-🎉漢漢-a-a-漢漢- ✅…a  ✅漢✅-…  -✅漢": 9,
		} {
			lines := wrap(text, w)
			for _, line := range lines {
				if width(line) > w {
					t.Errorf("%q in %d: the line %q is %d wide", text, w, line, width(line))
				}
			}
			bare := func(s string) string { return strings.ReplaceAll(s, " ", "") }
			if got := bare(strings.Join(lines, "")); got != bare(text) {
				t.Errorf("%q in %d: only %q", text, w, got)
			}
		}
	}
}
