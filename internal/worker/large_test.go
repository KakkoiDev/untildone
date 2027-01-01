package worker

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/workspace"
)

// Whether a file is text is asked of the inputs of an example, which can be large.
func TestWhetherALargeFileIsTextIsAskedWithLittleMemory(t *testing.T) {
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "data.csv"), []byte(strings.Repeat("1,é\r\n", 5_000_000)), 0o666)
	os.WriteFile(filepath.Join(root, "cut"), []byte("a\xc3"), 0o666)
	w := &Worker{space: workspace.New(root, nil, 10)}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	is := w.isText("data.csv")
	runtime.ReadMemStats(&after)
	if used := after.TotalAlloc - before.TotalAlloc; !is || used > 1_000_000 {
		t.Errorf("text: %v, %d bytes taken", is, used)
	}
	if w.isText("cut") || w.isText("none") {
		t.Error("that is no text")
	}
}
