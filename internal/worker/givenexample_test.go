package worker

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
)

func TestAFileCalledAnExampleIsNoWork(t *testing.T) {
	for goal, want := range map[string]string{
		"Write page.py: it prints a page. site.txt is an example. Save the page for site.txt in index.html.": "site.txt is an example that you gave",
		"Write page.py: it prints a page for site.txt.":                                                      "",
		"Write page.py. site.txt is an example. Add a line with a phone number to it.":                       "",
		"Write page.py. Write site.txt as an example.":                                                       "",
	} {
		w, _ := idle(t, []task.Item{{Text: "Write site.txt: site.txt is an example."}}, func(int, *asked) answer { return answer{} })
		w.state.Goal = goal
		fill(t, w, map[string]string{"site.txt": "name: A\n"})
		step := w.state.Steps[0]
		step.Given = []string{"site.txt"}
		if by, got := w.NoWork(step); got != want || by != 0 {
			t.Errorf("%s: %q by %d, want %q", goal, got, by, want)
		}
		t.Setenv("UNTILDONE_WITHOUT", "given-example")
		if _, got := w.NoWork(step); got != "" {
			t.Errorf("switched off: %q", got)
		}
		t.Setenv("UNTILDONE_WITHOUT", "")
	}
}

func TestAProgramForAURLGetsAURL(t *testing.T) {
	w, _ := idle(t, []task.Item{{Text: "Write w.py"}}, func(int, *asked) answer { return answer{} })
	for goal, want := range map[string]string{
		"Write w.py: `python3 w.py URL` prints the weather.":        `"file://$PWD/a.json"`,
		"Write w.py: `python3 w.py <BASE_URL>` prints it.":          `"file://$PWD/a.json"`,
		"Write w.py: `python3 w.py FILE` prints the URL in FILE.":   "a.json",
		"Write w.py: `python3 w.py FILE`. Later `curl URL` is used": "a.json",
	} {
		w.state.Goal = goal
		if got := w.inputWord("w.py", "a.json"); got != want {
			t.Errorf("%s: %s, want %s", goal, got, want)
		}
	}
	// the check is one that the harness knows again, holds its input, and works in a real shell
	check := sameAs(`python3 w.py "file://$PWD/a.json"`, "a.txt")
	if got := comparisons(check); len(got) != 1 || got[0].answer != "a.txt" {
		t.Error(got)
	}
	folder := t.TempDir()
	write(folder+"/w.py", "import sys, urllib.request\nprint(urllib.request.urlopen(sys.argv[1]).read().decode().strip())\n")
	write(folder+"/a.json", "sun\n")
	write(folder+"/a.txt", "sun\n")
	run := exec.Command("bash", "-c", "set -x -o pipefail; "+check)
	run.Dir = folder
	trace, err := run.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, trace)
	}
	if got := failedExamples(check, string(trace), ""); len(got) != 1 || !strings.Contains(got[0], "a.txt") {
		t.Errorf("%q\n%s", got, trace)
	}
}
