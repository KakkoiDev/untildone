package worker

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
	"github.com/KakkoiDev/untildone/internal/workspace"
)

// Every way in which the trial of a proposal can end, each with something written on the way. An 8B model proposed
// `python3 logstats.py access.log > stats.txt && ...` before there was a program: the empty stats.txt stayed in the project.
var thatWrite = []struct {
	command string
	seconds float64
	reason  string // how it begins
}{
	{"python3 logstats.py access.log > stats.txt && grep -q '^[0-9]' stats.txt", 30, "it changes files; "},
	{"echo x > stats.txt; true", 30, "it changes files; "},
	{"rm access.log; mkdir -p out/deep; echo x > out/deep/a; sleep 60", 0.5, "it changes files; "},
	{"echo x >> access.log; nosuchcommand x", 30, "it changes files; "},
	{"(sleep 0.3; echo late > late.txt) & echo x > stats.txt; exit 1", 30, "it changes files; "},
	// What the list of files does not show is no reason to refuse, and is taken away all the same.
	{"mkdir dist; echo x > dist/x; true", 30, "it already passes"},
	{"mkdir .pytest_cache; echo x > .pytest_cache/x; false", 30, ""},
	{"ln -s access.log link; nosuchcommand x", 30, "it cannot run"},
	{"chmod 777 access.log; sleep 60", 0.5, "it did not end within 0.5 seconds"},
	{"ln -s access.log link; yes", 60, "stopped: "},
}

func TestATriedProposalLeavesNothing(t *testing.T) {
	for _, off := range []string{"", "clean-proposals"} {
		t.Setenv("UNTILDONE_WITHOUT", off)
		for _, c := range thatWrite {
			space := workspace.New(folder(t), nil, 120)
			look := func() string {
				_, out := shellExit(t, space.Root, `find . | sort; ls -l access.log | cut -c1-10; cat access.log`)
				return out
			}
			must(os.WriteFile(filepath.Join(space.Root, "access.log"), []byte("200 /\n"), 0o644))
			before := look()
			judged := Judge(space, c.command, c.seconds, filepath.Join(t.TempDir(), "aside"))
			if c.reason == "" && judged.Useless != "" || !strings.HasPrefix(judged.Useless, c.reason) {
				t.Errorf("without %q: %s: %q, want %q", off, c.command, judged.Useless, c.reason)
			}
			if after := look(); (after == before) != (off == "") || (len(judged.Undone) > 0) != (off == "") || len(judged.Lost) > 0 {
				t.Errorf("without %q: %s: undone %q, lost %q, before\n%s\nafter\n%s", off, c.command, judged.Undone, judged.Lost, before, after)
			}
		}
	}
}

// The real pair, one after the other: the second proposal "already passed" only because of the file that the first had left.
func TestAProposalDoesNotMeetWhatTheOneBeforeItLeft(t *testing.T) {
	for off, want := range map[string]string{"": "it changes files; ", "clean-proposals": "it already passes"} {
		t.Setenv("UNTILDONE_WITHOUT", off)
		store, err := task.Open(folder(t))
		must(err)
		must(store.Create("Write logstats.py", nil, []string{}, task.Config{}))
		w := &Worker{store: store, state: store.State, space: workspace.New(filepath.Dir(store.Dir), nil, 120)}
		w.judge("python3 logstats.py access.log > stats.txt && grep -q '^[0-9]' stats.txt && echo 'done' || exit 1")
		if got := w.judge("python3 logstats.py access.log > stats.txt && grep -q '^' stats.txt || exit 0"); !strings.HasPrefix(got, want) {
			t.Errorf("without %q: %q, want %q", off, got, want)
		}
		journal, _ := py.ReadText(filepath.Join(store.Dir, "journal.jsonl"))
		if off == "" {
			if strings.Count(journal, `"proposal_undone"`) != 2 || !strings.Contains(journal, `"files": ["stats.txt"]`) || !isFile(filepath.Join(store.Dir, "set-aside/proposal-2/stats.txt")) {
				t.Error(journal)
			}
		} else if strings.Contains(journal, "proposal_undone") {
			t.Error(journal)
		}
	}
}
