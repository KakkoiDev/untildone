package workspace

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
)

func doing(protect []string, steps ...task.Step) *task.State {
	state := &task.State{Protect: protect}
	for _, step := range steps {
		state.Steps = append(state.Steps, &step)
	}
	return state
}

// readsEverything: root, unless its special rights were taken away (setpriv --inh-caps=-all --bounding-set=-all).
func readsEverything(t *testing.T) bool {
	path := t.TempDir() + "/x"
	os.WriteFile(path, nil, 0)
	_, err := os.ReadFile(path)
	return err == nil
}

func TestTheSecondCopyRepairsTheFirst(t *testing.T) {
	s := newSpace(t, "mkdir d; echo mine > d/a.txt; echo grep > test.sh; chmod 755 test.sh; ln -s d link; touch -t 202001020000 d/a.txt")
	os.WriteFile(s.at("caf\xe9.txt"), []byte("x"), 0o666) // a Mac refuses this name
	safe := must(NewSafe(s.Root, doing(nil, task.Step{Text: "x", Check: "./test.sh", CheckFrom: "user"})))
	defer safe.Close()
	good := func() string {
		all := ""
		for _, folder := range []string{"original", "protected"} {
			filepath.WalkDir(s.at(".untildone/"+folder), func(path string, e fs.DirEntry, err error) error {
				if err != nil {
					t.Error(err)
				} else if info, err := e.Info(); err != nil {
					t.Error(err)
				} else if info.Mode().IsRegular() {
					all += fmt.Sprintf("%s %o\n%s", s.Rel(path)[len(".untildone/"):], info.Mode().Perm(), read(t, path))
					if e.Name() == "a.txt" {
						all += info.ModTime().String() + "\n"
					}
				}
				return nil
			})
		}
		return all
	}
	before := good()
	has(t, before, "original/files/d/a.txt", "original/list.json", "protected/files/test.sh 755", "protected/list.json", "mine")
	if names := must(safe.PutBack()); len(names) != 0 {
		t.Error("nothing to repair:", names)
	}
	for _, harm := range []string{"rm -r .untildone", "rm -r .untildone/original; echo x > .untildone/original", "find . -type f -print0 | xargs -0 sed -i.bak s/mine/changed/; find . -name '*.bak' -delete", "chmod -R 0 .untildone/original || true",
		"mkdir -p ../outside; rm -r .untildone/original/files/d; ln -s \"$PWD/../outside\" .untildone/original/files/d", "rm -r .untildone/original/files; mkfifo .untildone/original/files",
		`rm -rf "$PWD"`} {
		bash(t, s.Root, harm)
		if names := must(safe.PutBack()); len(names) == 0 {
			t.Error(harm, "nothing repaired")
		}
		if after := good(); after != before {
			t.Errorf("%s\n%s\ninstead of\n%s", harm, after, before)
		}
		if exists(s.at("../outside/a.txt")) {
			t.Error("written through a link")
		}
	}
	// A new run keeps the originals of the first one.
	bash(t, s.Root, "mkdir -p d; echo later > d/a.txt")
	must(NewSafe(s.Root, doing(nil))).Close()
	if got := read(t, s.at(".untildone/original/files/d/a.txt")); got != "mine\n" {
		t.Error(got)
	}
}

func TestWhatHasNoCopyIsNamed(t *testing.T) {
	s := newSpace(t, "head -c 6000000 /dev/zero > data; truncate -s 210000000 huge; truncate -s 210000000 same; truncate -s 210000000 gone")
	if err := s.SaveOriginal(s.at(".untildone/original")); err != nil {
		t.Fatal(err)
	}
	bash(t, s.Root, "echo x >> data; echo x >> huge; rm gone")
	changed, lost := s.ChangedSince(s.at(".untildone/original"))
	if !reflect.DeepEqual(changed, []string{"data"}) || !reflect.DeepEqual(lost, []string{"gone", "huge"}) {
		t.Error(changed, lost)
	}
	// Those of a step are smaller, and BackTo leaves alone what it has no copy of.
	s = newSpace(t, "head -c 6000000 /dev/zero > data; echo 1 > a")
	s.Save(s.at(".untildone/s"))
	bash(t, s.Root, "echo x > data; echo 2 > a")
	if _, lost := s.ChangedSince(s.at(".untildone/s")); !reflect.DeepEqual(lost, []string{"data"}) {
		t.Error(lost)
	}
	if got := must(s.BackTo(s.at(".untildone/s"), s.at(".untildone/aside"), true)); !reflect.DeepEqual(got, []string{"a"}) || read(t, s.at("data")) != "x\n" {
		t.Error(got)
	}
}

func TestAFolderLikeDistCountsWhenAStepNamesIt(t *testing.T) {
	names := func(s *Space) string {
		out := []string{}
		for _, path := range s.Files() {
			out = append(out, s.Rel(path))
		}
		return strings.Join(out, " ") + " | " + strings.Join(s.Folders(), " ")
	}
	setup := "mkdir -p dist/sub dist/node_modules src build ../outside; touch a dist/app.js dist/sub/x dist/node_modules/m build/b src/s ../outside/o; ln -s ../../outside dist/link; ln -s ../outside target"
	const none = "a src/s | src"
	for text, want := range map[string]string{
		"write dist/app.js":                         "a src/s dist/app.js | src",
		"grep -rq ok dist/":                         "a src/s dist/app.js dist/sub/x | src dist dist/sub",
		"cat ./dist/sub/../sub/x":                   "a src/s dist/sub/x | src",
		"look at target/ and /dist/x and ../dist/x": none,
		".git/x .untildone/dist/x dist/none":        none,
	} {
		s := newSpace(t, setup)
		if got := names(s); got != none {
			t.Error("before:", got)
		}
		s.LookAt([]string{text, ""})
		if got := names(s); got != want {
			t.Errorf("%s: %s, not %s", text, got, want)
		}
	}
	// What was there when nobody looked is not new.
	s := newSpace(t, setup)
	s.Save(s.at(".untildone/s"))
	s.LookAt([]string{"dist/"})
	bash(t, s.Root, "echo new > dist/app.js; echo new > n")
	if got := must(s.BackTo(s.at(".untildone/s"), s.at(".untildone/aside"), true)); !reflect.DeepEqual(got, []string{"n"}) {
		t.Error(got)
	}
	// Now it is known.
	s.Save(s.at(".untildone/s2"))
	bash(t, s.Root, "echo newer > dist/app.js; echo new > dist/n")
	if got := must(s.BackTo(s.at(".untildone/s2"), s.at(".untildone/aside"), true)); !reflect.DeepEqual(got, []string{"dist/app.js", "dist/n"}) || read(t, s.at("dist/app.js")) != "new\n" {
		t.Error(got)
	}
}

func TestWhatWasInAClosedFolderIsNotNew(t *testing.T) {
	saved := &snapshot{closed: []string{"locked"}}
	for rel, want := range map[string]bool{"locked/x": true, "locked": true, "lockedx": false, "a": false, "dist/x": true} {
		if saved.unseen(rel) != want {
			t.Error(rel, !want)
		}
	}
	if readsEverything(t) {
		return
	}
	s := newSpace(t, "mkdir locked; touch a locked/x; chmod 0 locked")
	s.Save(s.at(".untildone/s"))
	bash(t, s.Root, "chmod 755 locked; touch b")
	if got := must(s.BackTo(s.at(".untildone/s"), s.at(".untildone/aside"), true)); !slices.Equal(got, []string{"b"}) {
		t.Error(got)
	}
}

func TestOddFilesForTheTools(t *testing.T) {
	s := newSpace(t, "mkfifo p; ln -s self self; truncate -s 10000001 big; echo 1 > ../theirs; ln ../theirs both")
	for _, name := range []string{"p", "self"} {
		for _, tool := range []string{"read_file", "append_file", "edit_lines"} {
			if ok, text := s.Act(act(tool, "path", name, "content", "x", "first", "1", "last", "1")); ok || text != "error: "+name+" is a pipe, a socket or a link to nothing, not a file" {
				t.Error(tool, text)
			}
		}
		if ok, text := s.Act(act("write_file", "path", name, "content", "x\n")); !ok || read(t, s.at(name)) != "x\n" {
			t.Error(text)
		}
	}
	for _, tool := range []string{"read_file", "edit_lines"} {
		if ok, text := s.Act(act(tool, "path", "big", "content", "x", "first", "1", "last", "1")); ok || text != "error: big is too large for this (10000001 bytes). Use run with head, tail or grep." {
			t.Error(text)
		}
	}
	if ok, text := s.Act(act("write_file", "path", "big", "content", "small\n")); !ok || !strings.HasPrefix(text, "wrote big (1 lines)") || read(t, s.at("big")) != "small\n" {
		t.Error(text)
	}
	// A file with a second name outside: what is put back is a new file.
	s.Save(s.at(".untildone/s"))
	bash(t, s.Root, "echo 2 > both")
	must(s.BackTo(s.at(".untildone/s"), s.at(".untildone/aside"), true))
	if read(t, s.at("both")) != "1\n" || read(t, s.at("../theirs")) != "2\n" {
		t.Error("the other name got the text")
	}
}

func TestATestThatCameLaterIsNotFrozen(t *testing.T) {
	s := newSpace(t, "echo 1 > test_a.py")
	step := task.Step{Text: "x", Check: "pytest", CheckFrom: "user"}
	for _, c := range []struct {
		protect []string
		want    []string
	}{{nil, []string{"test_a.py"}}, {nil, []string{"test_a.py"}}, {[]string{"test_b*"}, []string{"test_a.py", "test_b.py"}}} {
		must(NewSafe(s.Root, doing(c.protect, step))).Close()
		worker := New(s.Root, nil, 0)
		if err := worker.ProtectFrom(s.at(".untildone/protected"), []string{"pytest"}, c.protect); err != nil || !slices.Equal(worker.Protected(), c.want) {
			t.Error(worker.Protected(), err)
		}
		bash(t, s.Root, "echo 2 > test_b.py; rm -r .untildone/protected")
	}
}

func TestATestIsPutBackWithItsRights(t *testing.T) {
	s := newSpace(t, "mkdir tests; echo 1 > tests/run.sh; chmod 755 tests/run.sh")
	s.Protect([]string{"tests/run.sh"}, nil)
	for _, harm := range []string{"chmod 000 tests/run.sh", "chmod 644 tests/run.sh", "chmod 000 tests", "chmod -R a-w .", "rm tests/run.sh; mkfifo tests/run.sh"} {
		bash(t, s.Root, harm)
		if _, err := s.RestoreProtected(); err != nil {
			t.Error(harm, err)
		}
		if info, err := os.Stat(s.at("tests/run.sh")); err != nil || info.Mode() != 0o755 || read(t, s.at("tests/run.sh")) != "1\n" {
			t.Error(harm, info, err)
		}
		bash(t, s.Root, "chmod 755 . tests tests/run.sh")
	}
}

// A worker protects more files while it works. The second copy does not know them; to put it back must not take them off the list.
func TestWhatWasProtectedLaterStaysProtected(t *testing.T) {
	s := newSpace(t, "echo mine > test.sh; echo right > answer")
	safe := must(NewSafe(s.Root, doing(nil, task.Step{Text: "x", Check: "bash test.sh", CheckFrom: "user"})))
	defer safe.Close()
	kept := s.at(".untildone/protected")
	if err := s.ProtectFrom(kept, nil, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.ProtectAlso(kept, []string{"answer"}); err != nil {
		t.Fatal(err)
	}
	bash(t, s.Root, "echo wrong > answer")
	if names := must(safe.PutBack()); len(names) != 0 {
		t.Error("nothing to repair:", names)
	}
	next := New(s.Root, nil, 0)
	if err := next.ProtectFrom(kept, nil, nil); err != nil {
		t.Fatal(err)
	}
	if got := must(next.RestoreProtected()); !slices.Equal(got, []string{"answer"}) || read(t, s.at("answer")) != "right\n" {
		t.Error(got, next.Protected())
	}
	bash(t, s.Root, `echo '["answer"]' > .untildone/protected/list.json`) // one of ours is missing: repaired
	if names := must(safe.PutBack()); !slices.Equal(names, []string{".untildone/protected/list.json"}) {
		t.Error(names)
	}
}
