package task

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/KakkoiDev/untildone/internal/py"
)

// FuzzState: whatever is in state.json, it is refused or read, and what was read can be written and read again.
func FuzzState(f *testing.F) {
	whole := `{"goal":"g","status":"running","protect":[],"config":{},"turns":1,"notes":[],"steps":[{"id":1,"text":"t","check":"c","check_from":"user","status":"todo","attempts":0,"turns":0,"tried":[],"last_check":""}]}`
	for _, text := range []string{"", "{}", "null", whole, `{"goal":"g","status":"","protect":[null],"config":{"deadline":1e400,"ctx":"x"},"turns":9999999999999999999999,"notes":[1],"steps":[],"unrun":[null],"seed":NaN}`} {
		f.Add(text)
	}
	f.Fuzz(func(t *testing.T, text string) {
		path := filepath.Join(t.TempDir(), "state.json")
		if err := os.WriteFile(path, []byte(text), 0o666); err != nil {
			t.Fatal(err)
		}
		state := ReadState(path)
		if state == nil {
			return
		}
		once := py.Dumps(state, false)
		if err := os.WriteFile(path, []byte(once), 0o666); err != nil {
			t.Fatal(err)
		}
		if again := ReadState(path); again == nil {
			t.Errorf("%q is read and written as %q, which is refused", text, once)
		} else if twice := py.Dumps(again, false); twice != once {
			t.Errorf("%q is written as %q, and then as %q", text, once, twice)
		}
	})
}
