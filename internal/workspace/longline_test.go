package workspace

import (
	"strings"
	"testing"
)

func TestALineThatIsCutSaysSo(t *testing.T) {
	text := "short\n" + strings.Repeat("x", 1000)
	want := "1| short\n2| " + strings.Repeat("x", 400) + " ... [600 more characters of this line are not shown]"
	if got := page(text, 1, 4000, true); got != want {
		t.Errorf("%q", got)
	}
}
