package workspace

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWhatIsGivenBack(t *testing.T) {
	put := func(root, name, text string) {
		path := filepath.Join(root, name)
		os.MkdirAll(filepath.Dir(path), 0o777)
		if err := os.WriteFile(path, []byte(text), 0o666); err != nil {
			t.Fatal(err)
		}
	}
	const beat = ".untildone/heartbeat.json"
	for _, one := range []struct {
		name              string
		later, beat, late bool // a change after the end may be the user's; there was a sign of life; the change came late
		undone, users     string
		text              string
	}{
		{"after a run", false, true, true, "[test_a.py]", "[]", "real"},
		{"killed, changed before", true, true, false, "[test_a.py]", "[]", "real"},
		{"killed, changed afterwards", true, true, true, "[]", "[test_a.py]", "changed"},
		{"killed, no sign of life", true, false, true, "[test_a.py]", "[]", "real"},
	} {
		t.Run(one.name, func(t *testing.T) {
			root := t.TempDir()
			put(root, "test_a.py", "real")
			put(root, "sub/test_b.py", "same")
			if err := New(root, nil, 0).ProtectFrom(filepath.Join(root, ".untildone/protected"), nil, []string{"*.py"}); err != nil {
				t.Fatal(err)
			}
			if one.beat {
				put(root, beat, "{}")
			}
			if one.late {
				time.Sleep(2200 * time.Millisecond)
			}
			put(root, "test_a.py", "changed")
			future := time.Now().Add(time.Hour)
			os.Chtimes(filepath.Join(root, "test_a.py"), future, future) // `touch -d` makes nobody the user
			undone, users, _ := GiveBack(root, one.later)
			text, _ := os.ReadFile(filepath.Join(root, "test_a.py"))
			if fmt.Sprint(undone) != one.undone || fmt.Sprint(users) != one.users || string(text) != one.text {
				t.Errorf("undone %v, the user's %v, %q", undone, users, text)
			}
			aside, _ := filepath.Glob(filepath.Join(root, ".untildone/set-aside/protected-*/test_a.py"))
			if (len(aside) == 1) != (one.text == "real") {
				t.Error(aside)
			}
			if exists(filepath.Join(root, ".untildone/protected")) {
				t.Error("the next run would take the old copy")
			}
		})
	}
}
