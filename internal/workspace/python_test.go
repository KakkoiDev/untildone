package workspace

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/actions"
)

// load reads cases.json, what the Python program answered; cases.py makes it.
func load(t *testing.T) (stories []map[string]any, texts map[string]any) {
	data, err := os.ReadFile("testdata/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var all struct {
		Stories []map[string]any
		Texts   map[string]any
	}
	if err := json.Unmarshal(data, &all); err != nil {
		t.Fatal(err)
	}
	return all.Stories, all.Texts
}

func newSpace(t *testing.T, setup string) *Space {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	root := filepath.Join(t.TempDir(), "proj")
	if err := os.Mkdir(root, 0o777); err != nil {
		t.Fatal(err)
	}
	s := New(root, nil, 0)
	bash(t, s.Root, setup)
	return s
}

func bash(t *testing.T, folder, command string) string {
	t.Helper()
	cmd := exec.Command("bash", "-c", command)
	cmd.Dir = folder
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%s: %v", command, err)
	}
	return string(out)
}

func texts(value any) []string {
	out := []string{}
	for _, item := range value.([]any) {
		out = append(out, item.(string))
	}
	return out
}

func TestStoriesOfPython(t *testing.T) {
	stories, _ := load(t)
	steps := 0
	for _, story := range stories {
		name := story["name"].(string)
		if name == "linux" && runtime.GOOS != "linux" {
			continue
		}
		t.Run(name, func(t *testing.T) {
			s := newSpace(t, story["setup"].(string))
			for n, pair := range story["steps"].([]any) {
				step, want := pair.([]any)[0].([]any), pair.([]any)[1]
				got := play(t, s, step)
				text, _ := json.Marshal(got)
				var plain any
				json.Unmarshal([]byte(strings.ReplaceAll(string(text), s.Root, "{root}")), &plain)
				if !reflect.DeepEqual(plain, want) {
					t.Errorf("step %d %.300v\n got %.1500q\nwant %.1500q", n, step, plain, want)
				}
				steps++
			}
		})
	}
	t.Log(steps, "steps")
}

func play(t *testing.T, s *Space, step []any) any {
	arg := func(n int) string { return strings.ReplaceAll(step[n].(string), "{root}", s.Root) }
	inside := func(n int) string { return s.at(".untildone/" + arg(n)) }
	fail := func(err error) {
		if err != nil {
			t.Error(step, err)
		}
	}
	switch step[0] {
	case "act":
		fields := step[1].(map[string]any)
		a := actions.New(fields["tool"].(string), "")
		for key, value := range fields {
			if text, ok := value.(string); ok && key != "tool" {
				a.Set(key, text)
			}
		}
		a.Partial = fields["partial"] == true
		ok, text := s.Act(a)
		return []any{ok, text}
	case "resolve":
		path, err := s.Resolve(arg(1))
		if err != nil {
			return "error: " + err.Error()
		}
		return path
	case "run":
		code, text := s.Run(arg(1), step[2].(float64), false)
		return []any{code, text}
	case "bash":
		return bash(t, s.Root, arg(1))
	case "mkdir":
		fail(os.Mkdir(s.at(arg(1)), 0o777))
		return nil
	case "listing":
		return s.Listing(int(step[1].(float64)))
	case "fingerprint":
		return s.Fingerprint()
	case "long_files":
		return s.LongFiles()
	case "folders":
		return s.Folders()
	case "files":
		return s.Files()
	case "protect":
		s.Protect(texts(step[1]), texts(step[2]))
		return nil
	case "protected":
		return s.Protected()
	case "restore":
		names, err := s.RestoreProtected()
		fail(err)
		return names
	case "save":
		fail(s.Save(inside(1)))
		return nil
	case "changed":
		names, _ := s.ChangedSince(inside(1))
		return names
	case "back":
		names, err := s.BackTo(inside(1), inside(2), step[3].(bool))
		fail(err)
		return names
	}
	t.Fatal("unknown step", step)
	return nil
}

func TestTextsOfPython(t *testing.T) {
	_, all := load(t)
	try := map[string]func(a []any) any{
		"clip":       func(a []any) any { return Clip(a[0].(string), int(a[1].(float64)), a[2].(float64)) },
		"difference": func(a []any) any { return difference(a[0].(string), a[1].(string)) },
		"numbered":   func(a []any) any { return numbered(a[0].(string), int(a[1].(float64))) },
		"unrooted":   func(a []any) any { return Unrooted(a[0].(string)) },
		"fnmatch":    func(a []any) any { return fnmatch(a[0].(string), a[1].(string)) },
	}
	for kind, rows := range all {
		for _, row := range rows.([]any) {
			args, want := row.([]any)[0].([]any), row.([]any)[1]
			if got := try[kind](args); got != want {
				t.Errorf("%s %.300q\n got %.900q\nwant %.900q", kind, args, got, want)
			}
		}
		t.Log(kind, len(rows.([]any)))
	}
}
