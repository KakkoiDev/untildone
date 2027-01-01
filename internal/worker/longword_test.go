package worker

import (
	"strings"
	"testing"
	"time"

	"github.com/KakkoiDev/untildone/internal/workspace"
)

// A long text without a blank in it (data in a script, a key in a task) is looked through for file names in one pass. It was searched
// from each of its characters to its end: minutes for 60,000 of them, in which the worker looked frozen.
func TestALongWordIsSearchedInOnePass(t *testing.T) {
	text := strings.Repeat("a", 40_000)
	from := time.Now()
	anyFileName.FindAll(text + " b.py")
	(&workspace.Space{}).LookAt([]string{text})
	if took := time.Since(from); took > 5*time.Second {
		t.Errorf("%v", took)
	}
}
