package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAPictureIsNoLongText(t *testing.T) {
	long := strings.Repeat("a line of text\n", 1000)
	for name, c := range map[string]struct {
		body string
		want bool
	}{
		"note.png":  {"\x89PNG\r\n\x1a\n" + strings.Repeat("\x00\xff\x81", 4000), false},
		"data.bin":  {strings.Repeat("abc\x00", 4000), false},
		"latin.txt": {strings.Repeat("caf\xe9 ", 4000), false}, // the tools cannot edit it either
		"story.txt": {long, true},
		"kana.txt":  {strings.Repeat("日本語の行\n", 1000), true},
		"short.txt": {"short\n", false},
	} {
		s := New(t.TempDir(), nil, 30)
		if err := os.WriteFile(filepath.Join(s.Root, name), []byte(c.body), 0o666); err != nil {
			t.Fatal(err)
		}
		if got := s.LongFiles(); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}
