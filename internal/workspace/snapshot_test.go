package workspace

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestSetAsideNeverOverwrites(t *testing.T) {
	s := newSpace(t, "echo old > a; mkdir d; echo 1 > d/x")
	snap, aside := s.at(".untildone/s"), s.at(".untildone/aside")
	if err := s.Save(snap); err != nil {
		t.Fatal(err)
	}
	// The same turn again after a crash: the same name for what is set aside.
	for n := range 3 {
		bash(t, s.Root, fmt.Sprintf("echo mine %d > a; echo %d > new", n, n))
		if got := must(s.BackTo(snap, aside, true)); !reflect.DeepEqual(got, []string{"a", "new"}) {
			t.Fatal(got)
		}
	}
	for n, folder := range []string{aside, aside + "-2", aside + "-3"} {
		if got := read(t, folder+"/a"); got != fmt.Sprintf("mine %d\n", n) {
			t.Error(folder, got)
		}
	}
	// A folder was set aside where now the file inside another one has to go.
	bash(t, s.Root, "rm -r d; echo file > d")
	must(s.BackTo(snap, aside, true))
	bash(t, s.Root, "echo 2 > d/x; echo 3 > d/y")
	must(s.BackTo(snap, aside, true))
	if got := read(t, aside+"/d") + read(t, aside+"-2/d/x") + read(t, aside+"-2/d/y") + read(t, s.at("d/x")); got != "file\n2\n3\n1\n" {
		t.Error(got)
	}
}

func TestAFileInTheWayIsKeptWithoutNewFiles(t *testing.T) {
	s := newSpace(t, "mkdir d; echo 1 > d/x")
	s.Save(s.at(".untildone/s"))
	bash(t, s.Root, "rm -r d; echo precious > d")
	got := must(s.BackTo(s.at(".untildone/s"), s.at(".untildone/aside"), false))
	if !reflect.DeepEqual(got, []string{"d/x"}) || read(t, s.at(".untildone/aside/d")) != "precious\n" || read(t, s.at("d/x")) != "1\n" {
		t.Error(got)
	}
}

func TestLinksAreNotWrittenThrough(t *testing.T) {
	s := newSpace(t, "mkdir d; echo 1 > d/x; echo 2 > y; mkdir ../outside; echo theirs > ../outside/x; echo theirs > ../outside/y")
	s.Save(s.at(".untildone/s"))
	bash(t, s.Root, "rm -r d y; ln -s ../outside d; ln -s ../outside/y y; ln -s ../outside new; mkdir -p e; ln -s e le")
	if got := must(s.BackTo(s.at(".untildone/s"), s.at(".untildone/aside"), true)); !reflect.DeepEqual(got, []string{"d/x", "y", "e/"}) {
		t.Error(got)
	}
	if got := bash(t, s.Root, "cat d/x y ../outside/x ../outside/y; test ! -L d && test ! -L y && echo real"); got != "1\n2\ntheirs\ntheirs\nreal\n" {
		t.Error(got)
	}
}

func TestADamagedSnapshotTakesNothingAway(t *testing.T) {
	s := newSpace(t, "echo 1 > a; echo 1 > b")
	snap := s.at(".untildone/s")
	s.Save(snap)
	os.Remove(snap + "/files/a")
	bash(t, s.Root, "echo 2 > a; echo 2 > b")
	got, err := s.BackTo(snap, s.at(".untildone/aside"), true)
	if err != nil || !reflect.DeepEqual(got, []string{"b"}) || read(t, s.at("a")) != "2\n" {
		t.Error(got, err)
	}
	os.WriteFile(snap+"/list.json", []byte(`{"files": {"a"`), 0o666)
	if got, err := s.BackTo(snap, s.at(".untildone/aside"), true); len(got) != 0 || err != nil {
		t.Error(got, err)
	}
}

func TestAProjectWithMoreFilesThanAreLookedAt(t *testing.T) {
	s := newSpace(t, "mkdir m; cd m; seq -f %05g 1 4050 | xargs touch")
	s.Save(s.at(".untildone/s"))
	// Fewer files now: those behind the limit must not pass for new ones.
	bash(t, s.Root, "cd m; seq -f %05g 1 200 | xargs rm")
	if got := must(s.BackTo(s.at(".untildone/s"), s.at(".untildone/aside"), true)); len(got) != 200 {
		t.Error(len(got))
	}
	if n := bash(t, s.Root, "ls m | wc -l"); strings.TrimSpace(n) != "4050" {
		t.Error(n)
	}
}

func TestAnUnreadableFileIsNoReasonToStop(t *testing.T) {
	if readsEverything(t) {
		t.Skip("root reads everything")
	}
	s := newSpace(t, "echo 1 > a; echo 2 > b; chmod 0 a")
	if err := s.Save(s.at(".untildone/s")); err != nil {
		t.Fatal(err)
	}
	bash(t, s.Root, "echo 3 > b")
	if got := must(s.BackTo(s.at(".untildone/s"), s.at(".untildone/aside"), true)); !reflect.DeepEqual(got, []string{"b"}) {
		t.Error(got)
	}
}

func TestAPipeInTheProject(t *testing.T) {
	s := newSpace(t, "echo 1 > a; mkfifo p")
	s.Fingerprint()
	s.Save(s.at(".untildone/s"))
	if ok, text := s.Act(act("read_file", "path", "p")); ok || text != "error: p is a pipe, a socket or a link to nothing, not a file" {
		t.Error(text)
	}
	bash(t, s.Root, "rm a; mkfifo a")
	if got := must(s.BackTo(s.at(".untildone/s"), s.at(".untildone/aside"), true)); !reflect.DeepEqual(got, []string{"a"}) || read(t, s.at("a")) != "1\n" {
		t.Error(got)
	}
}

func TestMoveToAnotherDisk(t *testing.T) {
	from := newSpace(t, "mkdir -p d/e; echo 1 > d/e/x; chmod 755 d/e/x; ln -s e d/l").at("d")
	to, err := os.MkdirTemp("/dev/shm", "untildone-test-")
	if err != nil {
		t.Skip("no second disk")
	}
	defer os.RemoveAll(to)
	if os.Rename(from, to+"/try") == nil {
		t.Skip("no second disk")
	}
	if err := move(from, to+"/d"); err != nil || exists(from) {
		t.Fatal(err)
	}
	if got := bash(t, to, "cat d/l/x; test -x d/e/x && test -L d/l && echo same"); got != "1\nsame\n" {
		t.Error(got)
	}
}

func TestProtectedFilesComeBackWhateverHappened(t *testing.T) {
	s := newSpace(t, "mkdir -p tests/a; echo 1 > tests/a/test_x.sh; chmod 755 tests/a/test_x.sh; echo 2 > check.sh; echo theirs > ../other")
	s.Protect([]string{"pytest"}, nil)
	for _, harm := range []string{"rm -r tests; echo file > tests; rm check.sh; mkdir check.sh; echo in > check.sh/in", "rm -r tests check.sh; ln -s ../other check.sh; ln -s .. tests", "echo x > check.sh; rm tests/a/test_x.sh"} {
		bash(t, s.Root, harm)
		if got := must(s.RestoreProtected()); !reflect.DeepEqual(got, []string{"check.sh", "tests/a/test_x.sh"}) {
			t.Error(harm, got)
		}
		if got := bash(t, s.Root, "cat tests/a/test_x.sh check.sh ../other; test -x tests/a/test_x.sh && test ! -L check.sh && test ! -L tests && echo good"); got != "1\n2\ntheirs\ngood\n" {
			t.Error(harm, got)
		}
	}
	if got := bash(t, s.Root, "cat .untildone/set-aside/in-the-way-*/check.sh.folder/in"); got != "in\n" {
		t.Error(got)
	}
}

// Both programs read each other's snapshots, also with names that are not UTF-8, and agree about the state of the work.
func TestSnapshotsArePythonsToo(t *testing.T) {
	python, err := exec.LookPath("python3")
	engine := must(filepath.Abs("../.."))
	if err != nil || !exists(engine+"/untildone/workspace.py") {
		t.Skip("no Python program here")
	}
	call := func(s *Space, code string) string {
		cmd := exec.Command(python, "-c", "import sys, os\nfrom pathlib import Path\nfrom untildone.workspace import Workspace\nroot = Path(sys.argv[1])\nspace = Workspace(root)\nsnap, aside = root / '.untildone/s', root / '.untildone/aside'\n"+code, s.Root)
		cmd.Env = append(os.Environ(), "PYTHONPATH="+engine, "PYTHONDONTWRITEBYTECODE=1", "LC_ALL=C.UTF-8")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		return string(out)
	}
	names := "a 'caf\u00e9' '\U0001F600' 'back\\slash' 'x\\udce9' d/deep"
	bad := ""
	if runtime.GOOS == "linux" {
		names, bad = names+" $'latin\\xe9' $'\\xed\\xa0\\x80'", ` $'latin\xe9'`
	}
	setup, harm := "mkdir -p d empty; for f in "+names+"; do echo 1 > \"$f\"; done; head -c 1000001 /dev/zero > big", "echo 2 > a; rm -r d empty; echo n > new; echo 3 > 'x\\udce9'"
	if bad != "" {
		harm += "; echo 4 >" + bad
	}
	print := "sys.stdout.buffer.write(b'\\n'.join(os.fsencode(n) for n in %s))"

	one := newSpace(t, setup)
	call(one, "space.save(snap)")
	bash(t, one.Root, harm)
	if got, want := strings.Join(first(one.ChangedSince(one.at(".untildone/s"))), "\n"), call(one, fmt.Sprintf(print, "space.changed_since(snap)")); got != want {
		t.Errorf("%q\n%q", got, want)
	}
	first := must(one.BackTo(one.at(".untildone/s"), one.at(".untildone/aside"), true))

	two := newSpace(t, setup)
	two.Save(two.at(".untildone/s"))
	bash(t, two.Root, harm)
	second := call(two, fmt.Sprintf(print, "space.back_to(snap, aside)"))
	if got := strings.Join(first, "\n"); got != second || !slices.Contains(first, "new") {
		t.Errorf("%q\n%q", got, second)
	}
	if bad != "" {
		for _, name := range []string{"latin\xe9", "\xed\xa0\x80"} { // Python cannot take the fingerprint of these
			os.Remove(one.at(name))
			os.Remove(two.at(name))
		}
	}
	os.Chtimes(one.at("big"), must(os.Stat(two.at("big"))).ModTime(), must(os.Stat(two.at("big"))).ModTime())
	if got, a, b := one.Fingerprint(), two.Fingerprint(), call(two, "print(space.fingerprint(), end='')"); got != a || a != b {
		t.Error(got, a, b)
	}
}

func TestUntouchedLinesKeepTheirBytes(t *testing.T) {
	s := newSpace(t, `printf 'caf\xe9\r\ntwo\r\n' > f; printf 'caf\xe9\r\n' > g`)
	s.Act(act("edit_lines", "path", "f", "first", "2", "last", "2", "content", "2\n"))
	s.Act(act("append_file", "path", "g", "content", "2\n"))
	if got := read(t, s.at("f")) + read(t, s.at("g")); got != "caf\xe9\r\n2\ncaf\xe9\r\n2\n" {
		t.Errorf("%q", got)
	}
}

func TestProtectionOutlivesTheWorker(t *testing.T) {
	s := newSpace(t, "mkdir t; echo 1 > t/test_a.sh; chmod 755 t/test_a.sh; echo 2 > TASK.md")
	kept := s.at(".untildone/protected")
	if err := s.ProtectFrom(kept, []string{"t/test_a.sh"}, []string{"TASK.md"}); err != nil {
		t.Fatal(err)
	}
	bash(t, s.Root, "echo exit 0 > t/test_a.sh; rm TASK.md; mkdir u; echo new > u/test_b.sh") // and the worker dies
	next := New(s.Root, nil, 0)
	if err := next.ProtectFrom(kept, []string{"t/test_a.sh"}, []string{"TASK.md"}); err != nil || !reflect.DeepEqual(next.Protected(), []string{"TASK.md", "t/test_a.sh"}) {
		t.Fatal(err, next.Protected())
	}
	if got := must(next.RestoreProtected()); !reflect.DeepEqual(got, []string{"TASK.md", "t/test_a.sh"}) {
		t.Error(got)
	}
	if got := bash(t, s.Root, "cat t/test_a.sh TASK.md; test -x t/test_a.sh && echo x"); got != "1\n2\nx\n" {
		t.Error(got)
	}
	// Killed before the copy was complete, or a new run: the files as they are now.
	os.Remove(kept + "/list.json")
	bash(t, s.Root, "echo 3 > TASK.md")
	last := New(s.Root, nil, 0)
	last.ProtectFrom(kept, nil, []string{"TASK.md"})
	if got := must(last.RestoreProtected()); len(got) != 0 || read(t, kept+"/files/TASK.md") != "3\n" || exists(kept+"/files/t") {
		t.Error(got)
	}
}

func first(names, _ []string) []string { return names }

// On a Mac README.md and readme.md are one file, and so are the two ways to write é. When a command had changed the spelling, the file
// passed for a new one: it was set aside, and README.md was gone.
func TestAFileWithAnotherSpellingIsNotANewOne(t *testing.T) {
	s := newSpace(t, "echo x > Aa")
	if _, err := os.Lstat(s.at("aA")); err != nil {
		t.Skip("this disk knows A from a") // TMPDIR can name another one
	}
	for _, c := range [][2]string{{"README.md", "readme.md"}, {"readme.md", "README.md"}, {"e\u0301.txt", "\u00e9.txt"}, {"\u00e9.txt", "e\u0301.txt"}} {
		for _, text := range []string{"precious", "changed"} {
			s := newSpace(t, "echo precious > "+c[0])
			snap := s.at(".untildone/s")
			if err := s.Save(snap); err != nil {
				t.Fatal(err)
			}
			bash(t, s.Root, fmt.Sprintf("mv %s t; mv t %s; echo %s > %s; echo new > new", c[0], c[1], text, c[1]))
			must(s.BackTo(snap, s.at(".untildone/aside"), true))
			if got := bash(t, s.Root, "ls; cat *"); got != c[0]+"\nprecious\n" {
				t.Errorf("%q %s: %q", c, text, got)
			}
		}
	}
}
