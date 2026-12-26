package worker

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/KakkoiDev/untildone/internal/task"
	"github.com/KakkoiDev/untildone/internal/workspace"
)

// put makes files (x) and folders (a name that ends in /).
func put(t *testing.T, root string, names []string) {
	t.Helper()
	for _, name := range names {
		path := filepath.Join(root, name)
		if strings.HasSuffix(name, "/") {
			must(os.MkdirAll(path, 0o777))
			continue
		}
		must(os.MkdirAll(filepath.Dir(path), 0o777))
		text := "x\n"
		if base := filepath.Base(name); base == "__init__.py" || base == ".keep" {
			text = ""
		}
		if !exists(path) {
			write(path, text)
		}
	}
}

// tests/cases/step_rules.json: what must be there and what must be gone when a step is done. In that state the rule that the harness
// makes of the step has to hold, and no check may want a file gone that has to stay. No rule is fine, except that most steps that
// plainly write a file should get one. "odd" rows: a check may want more gone than is right.
func TestNoStepGetsAWrongRule(t *testing.T) {
	raw, err := os.ReadFile("../../tests/cases/step_rules.json")
	must(err)
	var all []struct {
		Step                                  string
		Files_there, Must_exist, Must_be_gone []string
		Odd                                   bool
	}
	must(json.Unmarshal(raw, &all))
	rules := 0
	for _, c := range all {
		root := folder(t)
		put(t, root, c.Files_there)
		w := &Worker{space: workspace.New(root, nil, 120)}
		_, rule := w.makes(&task.Step{ID: 1, Text: c.Step})
		for _, name := range c.Must_be_gone {
			must(os.RemoveAll(filepath.Join(root, name)))
		}
		put(t, root, c.Must_exist)
		if rule != "" {
			rules++
			command := exec.Command("bash", "-c", rule)
			command.Dir = root
			if command.Run() != nil {
				t.Errorf("%q: %s", c.Step, rule)
			}
		}
		for _, name := range c.Files_there {
			name = strings.TrimSuffix(name, "/")
			gone := slices.ContainsFunc(c.Must_be_gone, func(g string) bool {
				g = strings.TrimSuffix(g, "/")
				return name == g || strings.HasPrefix(name, g+"/")
			})
			if !gone && !c.Odd && mayGo(c.Step, name) {
				t.Errorf("%q: %s may go", c.Step, name)
			}
		}
	}
	if rules*10 < len(all)*4 {
		t.Errorf("only %d rules", rules)
	}
	t.Logf("%d sentences, %d rules", len(all), rules)
}

// The matcher tries every way; no text may keep the worker from saying that it is alive.
func TestNoStepTakesLong(t *testing.T) {
	for name, text := range map[string]string{"list": "Write " + strings.Repeat("a.txt, ", 600), "a": strings.Repeat("a", 4000), "x-": "delete " + strings.Repeat("x-", 2000), "with": "Write a.txt with " + strings.Repeat("1 and b.txt with ", 200),
		"と": strings.Repeat("a.txtと", 600) + "を作る", "lines": strings.Repeat("\n", 4000), "a/": "keep " + strings.Repeat("a/", 2000), "the": "Write " + strings.Repeat("the ", 1000), "a.": strings.Repeat("a.", 2000),
		"漢字": strings.Repeat("漢字", 2000) + ".txt", "move": "Move " + strings.Repeat("a.txt and ", 500), "save": "Save x to " + strings.Repeat("the ", 900), "commas": strings.Repeat(", ", 2000), "and": strings.Repeat("and ", 1000),
		"spaces": "Write" + strings.Repeat(" ", 4000), "quotes": strings.Repeat("`", 4000), "words": strings.Repeat("write the file and ", 250), "colons": strings.Repeat(": , ", 1000), "either": strings.Repeat("a.txtとb/", 500),
		"dots": strings.Repeat("remove a.b.", 400), "from": strings.Repeat("remove x from ", 300)} {
		for what, rule := range map[string]func(){"toMake": func() { toMake(text) }, "toDelete": func() { toDelete(text) }, "mayGo": func() { mayGo(text, "a.txt") }} {
			started := time.Now()
			rule()
			took := time.Since(started)
			t.Log(name, what, took.Round(time.Millisecond))
			if took > 10*time.Second {
				t.Errorf("%s %s: %s", name, what, took)
			}
		}
	}
}
