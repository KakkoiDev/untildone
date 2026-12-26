package workspace

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func table(t *testing.T, name string, rows any) {
	data, err := os.ReadFile("../../tests/cases/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, rows); err != nil {
		t.Fatal(err)
	}
}

// The tables of SPEC.md, the same for every implementation.
func TestTablePath(t *testing.T) {
	var all struct {
		Cases []struct {
			In struct {
				Name    string
				Folders []string
				Files   map[string]string
				Links   map[string]string
			}
			Out *string
		}
	}
	table(t, "path", &all)
	for _, c := range all.Cases {
		root := filepath.Join(t.TempDir(), "ws")
		os.Mkdir(root, 0o777)
		s := New(root, nil, 0)
		for _, name := range c.In.Folders {
			os.MkdirAll(s.at(name), 0o777)
		}
		for name, text := range c.In.Files {
			os.MkdirAll(filepath.Dir(s.at(name)), 0o777)
			os.WriteFile(s.at(name), []byte(text), 0o666)
		}
		for name, target := range c.In.Links {
			os.Symlink(target, s.at(name))
		}
		got, err := s.Resolve(strings.ReplaceAll(c.In.Name, "{ROOT}", s.Root))
		if (err != nil) != (c.Out == nil) || err == nil && s.Rel(got) != *c.Out {
			t.Errorf("%+v: %q %v", c.In, got, err)
		}
	}
	t.Log(len(all.Cases))
}

func TestTableWorkspaceFolder(t *testing.T) {
	var all struct{ Cases []struct{ In, Out string } }
	table(t, "workspace_folder", &all)
	for _, c := range all.Cases {
		if got := Unrooted(c.In); got != c.Out {
			t.Errorf("%q: %q, not %q", c.In, got, c.Out)
		}
	}
	t.Log(len(all.Cases))
}
