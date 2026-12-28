package worker

import (
	"os/exec"
	"strings"
	"testing"
)

// With the real tools: how `blood show` prints a type may change.
func TestWhatATypeIsMadeOf(t *testing.T) {
	if _, err := exec.LookPath("blood"); err != nil {
		t.Skip("no blood here")
	}
	got := strings.Join(shapes("[check] rejected dot_call: no method `.is_dir` on `std.sys.DirEntry` (script.main) at a.blood:1:2"), "\n")
	for _, want := range []string{"written `x.name` without ()", "kind: std.sys.FileKind", "std.sys.FileKind.Dir"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}
	if got := shapes("[check] rejected type_mismatch: expected `std.bytes.Bytes`, found `str`"); len(got) != 0 {
		t.Error("its fields are private", got)
	}
}
