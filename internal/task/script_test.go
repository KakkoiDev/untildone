package task

import (
	"os/exec"
	"strings"
	"testing"
)

// P250: every line of a code block that is a command of its own has to pass.
func TestEveryLineOfABlockCounts(t *testing.T) {
	for _, block := range []string{
		"sleep 1 &\nfalse\nkill %1",
		"sleep 1 &\nfalse\ntrue",
		"false\nfor f in a b; do true; done",
		"false\nif true; then true; fi",
		"false\nwhile false; do :; done",
		"for f in a; do false; done\ntrue",
		"for a in 1; do for b in 2; do false; done; done\ntrue",
	} {
		if check := script(strings.Split(block, "\n")); exec.Command("bash", "-c", check).Run() == nil {
			t.Errorf("%q passes as %q", block, check)
		}
	}
	for _, block := range []string{ // what goes over several lines is still one script that bash can read
		"for f in a b\ndo\n  true\ndone",
		"for a in done; do\n  true\ndone",
		"if true; then\n  true\nfi",
		"true &&\ntrue",
		"echo a |\ngrep a",
		"true |&\ncat",
	} {
		if strings.Contains(block, "|&") && exec.Command("bash", "-c", "true |& cat").Run() != nil {
			continue // the bash of macOS is from before that sign
		}
		if check := script(strings.Split(block, "\n")); exec.Command("bash", "-c", check).Run() != nil {
			t.Errorf("%q fails as %q", block, check)
		}
	}
}
