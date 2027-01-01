package workspace

import (
	"path/filepath"
	"strings"
	"testing"
)

// A project with its own .venv: its checks ran the python3 of the system, which has none of the packages of the project.
func TestTheVirtualEnvironmentOfTheProjectIsUsed(t *testing.T) {
	t.Setenv("VIRTUAL_ENV", "")
	s := newSpace(t, `mkdir -p .venv/bin; : > .venv/pyvenv.cfg; printf '#!/bin/sh\necho of the project\n' > .venv/bin/python3; chmod +x .venv/bin/python3`)
	says := func(s *Space) string { _, out := s.Run("python3 -c 'print(1)'", 30, false); return out }
	if got := says(s); got != "of the project" {
		t.Errorf("%q", got)
	}
	if _, out := s.Run(`echo "$VIRTUAL_ENV"`, 30, false); out != ".venv" { // the folder of the project is left out of what is printed
		t.Errorf("VIRTUAL_ENV=%q", out)
	}
	twin, err := s.Twin(filepath.Join(t.TempDir(), "twin")) // .venv is not copied, and is the project's all the same
	if err != nil {
		t.Fatal(err)
	}
	if got := says(twin); got != "of the project" {
		t.Errorf("in a copy: %q", got)
	}
	s.NoVenv = true
	if got := says(s); strings.Contains(got, "of the project") {
		t.Errorf("switched off: %q", got)
	}
	s.NoVenv = false
	t.Setenv("VIRTUAL_ENV", "/somewhere/else") // the person has chosen one
	if got := says(s); strings.Contains(got, "of the project") {
		t.Errorf("with another one active: %q", got)
	}
}
