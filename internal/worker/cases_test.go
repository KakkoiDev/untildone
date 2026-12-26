package worker

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/KakkoiDev/untildone/internal/py"
)

// repaired are the rows of the tables that say what was an accident of the first version, and what this one does better.
var repaired = map[string]bool{"the shell quotes [, so this form is not explained": true}

// The tables that every implementation shares (tests/cases).
func TestSharedCases(t *testing.T) {
	rules := map[string]func(*testing.T, any) any{
		"piped_into_grep": func(_ *testing.T, in any) any { return searched(in.(string)) },
		"check_from_words": func(_ *testing.T, in any) any {
			return contains(in.(*py.Object).String("file"), in.(*py.Object).Get("contains"))
		},
		"explain_check": func(t *testing.T, in any) any {
			given, root := in.(*py.Object), folder(t)
			files, _ := given.Get("files").(*py.Object)
			for _, name := range files.Keys() {
				must(os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0o777))
				must(os.WriteFile(filepath.Join(root, name), []byte(files.String(name)), 0o666))
			}
			for _, name := range strs(given.Get("folders")) {
				must(os.MkdirAll(filepath.Join(root, name), 0o777))
			}
			said, aim := plainly(given.String("trace"), root)
			out := py.NewObject()
			if aim.Gone != "" {
				out = py.NewObject("gone", aim.Gone)
			} else if aim.File != "" {
				out = py.NewObject("file", aim.File, "text", aim.Text)
			}
			return py.NewObject("words", py.Strip(said), "aim", out)
		},
	}
	for name, rule := range rules {
		raw, err := os.ReadFile("../../tests/cases/" + name + ".json")
		if err != nil {
			t.Fatal(err)
		}
		table, err := py.Loads(string(raw))
		if err != nil {
			t.Fatal(err)
		}
		for _, one := range table.(*py.Object).Get("cases").([]any) {
			c := one.(*py.Object)
			if odd, _ := c.Get("odd").(bool); odd && repaired[c.String("name")] {
				continue
			}
			if got, want := py.Dumps(rule(t, c.Get("in")), false), py.Dumps(c.Get("out"), false); got != want {
				t.Errorf("%s: %s\n got %s\nwant %s", name, py.Dumps(c.Get("in"), false), got, want)
			}
		}
	}
}
