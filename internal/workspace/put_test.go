package workspace

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// looks is a body that looks at the file it is to become while it is read: what a kill at that moment would leave.
type looks struct {
	path string
	saw  []string
	fail bool
	read bool
}

func (l *looks) Read(p []byte) (int, error) {
	text, _ := os.ReadFile(l.path)
	l.saw = append(l.saw, string(text))
	if l.read {
		if l.fail {
			return 0, errors.New("cut off")
		}
		return 0, io.EOF
	}
	l.read = true
	return copy(p, "new "), nil
}

// A file is the old one until the new one is whole: a copy or a test of the person is never left empty or cut off.
func TestPutLeavesNoHalfFile(t *testing.T) {
	for _, fail := range []bool{false, true} {
		folder := t.TempDir()
		path := filepath.Join(folder, "test_it.py")
		if err := os.WriteFile(path, []byte("old"), 0o666); err != nil {
			t.Fatal(err)
		}
		body := &looks{path: path, fail: fail}
		err := put(path, body, 0o640, time.Unix(1000, 0))
		for _, saw := range body.saw {
			if saw != "old" {
				t.Fatalf("while it was written the file was %q", saw)
			}
		}
		want := "new "
		if fail {
			want = "old"
		}
		text, _ := os.ReadFile(path)
		if (err != nil) != fail || string(text) != want {
			t.Fatalf("fail %v: %v, %q", fail, err, text)
		}
		if left, _ := os.ReadDir(folder); len(left) != 1 {
			t.Fatalf("left beside it: %v", left)
		}
	}
}
