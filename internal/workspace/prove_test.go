package workspace

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// egrep and fgrep end at the first match as grep does: a right program that went on printing died of the closed pipe, and pipefail made that a
// failed check.
func TestAProgramMayGoOnPrintingAfterTheMatch(t *testing.T) {
	s := newSpace(t, "true")
	for _, search := range []string{"grep -q 6", "egrep -q '^(6|7)$'", "fgrep -q 6", "head -n 1"} {
		program := `python3 -c "import time; print(6, flush=True); time.sleep(0.3); print('end', flush=True)" | `
		if code, output := s.Prove(program+search, 20, false); code != 0 {
			t.Errorf("%s: %d %s", search, code, output)
		}
	}
	for _, search := range []string{"egrep -q '^(8|9)$'", "fgrep -q 9"} {
		if code, _ := s.Prove("echo 6 | "+search, 20, false); code != 1 {
			t.Errorf("%s: %d", search, code)
		}
	}
}

// A pipe that is not that of grep or head holds what a loop has still to look at. It was read away when a line began with a dash, when the words to
// look for were glued to their option, or when grep looked through the folder: the loop ended early, and the check of a wrong program passed.
func TestALoopOverTheOutputSeesEveryLine(t *testing.T) {
	s := newSpace(t, `mkdir right; printf '%s\n' -1 - 2 3 > right/expected.txt`)
	for _, search := range []string{
		`grep -qxF -- "$l" right/expected.txt`, `grep -qxF "$l" right/expected.txt`, `grep -qxF -e "$l" right/expected.txt`, `grep -qxFe "$l" right/expected.txt`,
		`grep -qx --regexp="$l" right/expected.txt`, `grep -qx -e"$l" right/expected.txt`, `grep -rqxF -- "$l"`, `grep -qxF -m 1 -- "$l" right/expected.txt`,
		`egrep -qx -- "$l" right/expected.txt`, `{ head -n 1 "no/$l" 2>/dev/null; [ "$l" != WRONG ]; }`, `{ head right/expected.txt -n 1; [ "$l" != WRONG ]; } >/dev/null`,
		`[ -n "$(sed -n -e "/^$l\$/p" right/expected.txt)" ]`,
	} {
		for program, want := range map[string]int{`printf '%s\n' -1 2 3 -1 WRONG`: 7, `printf '%s\n' -1 2 3 -1 2`: 0} {
			if strings.HasPrefix(search, `grep -qxF "$l"`) { // without -- a line with a dash is an option, for grep too
				program = strings.ReplaceAll(program, " -1", " 2")
			}
			for range 5 {
				if code, output := s.Prove(program+` | while read -r l; do `+search+` || exit 7; done`, 20, false); code != want {
					t.Errorf("%s | %s: %d %s", program, search, code, output)
					break
				}
			}
		}
	}
}

// known says whether the head of this machine knows the option: that of macOS has no `-q` and no `-` for the pipe.
func known(search string) bool {
	return !strings.HasPrefix(search, "head") || exec.Command("bash", "-c", "echo 6 | "+search).Run() == nil
}

// The value of an option is no file: `grep -m 1 6` reads the pipe. And sed can end early like head.
func TestAProgramMayGoOnPrintingWhateverTheOptions(t *testing.T) {
	var all sync.WaitGroup
	for _, search := range []string{"grep -m 1 6", "grep -q -m 1 6", "grep -qe 6", "grep -q -A 2 -- 6", "grep -q --max-count 1 6", "grep -q 6 -", "sed 1q", "sed -n -e '1{p;q;}'",
		"head -1", "head -n1", "head -c 1", "head -", "head --lines 1", "head --lines=1"} {
		if !known(search) {
			continue
		}
		root := t.TempDir() // a command ends all that began after it in its folder
		all.Go(func() {
			program := `set -eu; (echo 6; sleep 0.3; echo end) | `
			if code, output := New(root, nil, 0).Prove(program+search, 20, false); code != 0 {
				t.Errorf("%s: %d %s", search, code, output)
			}
		})
	}
	all.Wait()
}

// With an option that takes a word the pipe was taken for a file, and was not read to its end.
func TestTheWordOfAnOptionIsNoFileOfGrep(t *testing.T) {
	s := newSpace(t, "true")
	program := `python3 -c "import time; print(6, flush=True); time.sleep(0.15); print('end', flush=True)" | `
	for _, search := range []string{"grep -q -e 6 -e 7", "grep -m 1 6", "grep -qm1 6", "grep -q -A 1 6", "grep -q --max-count 1 6", "grep -qe 6", "grep -q -- 6", "grep -q 6 -", "head -qn 1", "head -1", "head --lines 1"} {
		if !known(search) {
			continue
		}
		if code, output := s.Prove(program+search, 20, false); code != 0 {
			t.Errorf("%s: %d %s", search, code, output)
		}
		if code, _ := s.Prove("! "+program+search, 20, false); code == 0 {
			t.Errorf("%s: found, and the negation passes too", search)
		}
	}
}

// What a loop reads is not the pipe of a grep or head in it that reads files: the loop ended after its first turn, and the check passed.
func TestALoopKeepsWhatItReads(t *testing.T) {
	s := newSpace(t, "true")
	if err := os.WriteFile(filepath.Join(s.Root, "a.txt"), []byte("one\n"), 0o666); err != nil {
		t.Fatal(err)
	}
	for _, search := range []string{`grep -rq "$w"`, `grep -q --regexp="$w" a.txt`, `grep -q -- "$w" a.txt`, `grep -qe "$w" a.txt`, `grep -q "$w" a.txt`, `grep -Rq -e "$w"`} {
		check := `printf 'one\ntwo\n' | while read -r w; do ` + search + ` || exit 1; sleep 0.1; done`
		if code, output := s.Prove(check, 20, false); code != 1 {
			t.Errorf("%s: two is in no file, and the check ended with %d %s", search, code, output)
		}
	}
	for _, look := range []string{"head -n 1 a.txt", "head -n 1 none.txt", "grep -q -- -x a.txt"} {
		if code, output := s.Prove(`printf 'one\ntwo\n' | while read -r w; do `+look+` > /dev/null 2>&1; echo "$w"; sleep 0.1; done | grep -qx two`, 20, false); code != 0 {
			t.Errorf("%s: the loop lost its second line: %d %s", look, code, output)
		}
	}
}

// A program that has read all that it wants is right, and what fed it dies of the closed pipe: pipefail made that a failed check, always.
func TestAProgramNeedNotReadAllThatItIsFed(t *testing.T) {
	s := newSpace(t, `printf 'print("Name? " + input())\n' > ask.py; seq 300000 > large.txt`)
	for _, fed := range []string{"yes | python3 ask.py | grep -q y", "cat large.txt | python3 ask.py | grep -q 1", "seq 300000 | python3 ask.py"} {
		if code, output := s.Prove(fed, 20, false); code != 0 {
			t.Errorf("%s: %d %s", fed, code, output)
		}
	}
	for _, wrong := range []string{"yes | python3 none.py", "cat none.txt | python3 -c 'print(1)'", "yes | python3 -c 'raise SystemExit(141)'", "cat none.txt"} {
		if code, _ := s.Prove(wrong, 20, false); code == 0 {
			t.Errorf("%s: passes", wrong)
		}
	}
}
