package workspace

import (
	"fmt"
	"os"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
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

// A snapshot of the first version (in Python) is still read: a run that began with it goes on. What it answered is written here.
func TestOldSnapshotsAreRead(t *testing.T) {
	const print = "b971144fd7d8e24932be848c44c0d2fce00d493b14379cb080823b937f1ac1c9"
	const list = `{"files": {"a": true, "back\\slash": true, "big": true, "caf\u00e9": true, "x\\udce9": true, "\ud83d\ude00": true, "d/deep": true}, "folders": ["d", "empty"]`
	s := newSpace(t, `mkdir -p d empty; for f in a 'café' '😀' 'back\slash' 'x\udce9' d/deep; do echo 1 > "$f"; done; head -c 1000001 /dev/zero > big; TZ=UTC touch -t 202601020304.05 big`)
	snap := s.at(".untildone/s")
	if got := s.Fingerprint(); got != print {
		t.Error(got)
	}
	s.Save(snap)
	if got := read(t, snap+"/list.json"); got != list+`, "without": {}}` {
		t.Error(got)
	}
	if err := os.WriteFile(snap+"/list.json", []byte(list+"}"), 0o666); err != nil {
		t.Fatal(err)
	}
	bash(t, s.Root, `echo 2 > a; rm -r d empty; echo n > new; echo 3 > 'x\udce9'`)
	if got := first(s.ChangedSince(snap)); !slices.Equal(got, []string{"a", "d/deep", `x\udce9`}) {
		t.Errorf("%q", got)
	}
	if got := must(s.BackTo(snap, s.at(".untildone/aside"), true)); !slices.Equal(got, []string{"a", "d/deep", "new", `x\udce9`}) {
		t.Errorf("%q", got)
	}
	if got := s.Fingerprint(); got != print || bash(t, s.Root, "cat a d/deep; ls -d empty; cat .untildone/aside*/new") != "1\n1\nempty\nn\n" {
		t.Error(got, bash(t, s.Root, "ls -R .untildone"))
	}
}

func TestNamesThatAreNotUTF8(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the file systems of a Mac refuse such names")
	}
	s := newSpace(t, `for f in $'latin\xe9' $'\xed\xa0\x80'; do echo 1 > "$f"; done`)
	before := s.Fingerprint()
	s.Save(s.at(".untildone/s"))
	bash(t, s.Root, `echo 4 > $'latin\xe9'; rm $'\xed\xa0\x80'`)
	want := []string{"latin\xe9", "\xed\xa0\x80"}
	if got := first(s.ChangedSince(s.at(".untildone/s"))); !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
	if got := must(s.BackTo(s.at(".untildone/s"), s.at(".untildone/aside"), true)); !slices.Equal(got, want) || s.Fingerprint() != before {
		t.Errorf("%q", got)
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

// A file too large for the snapshot of a step has no copy. A command moved it: going back set it aside as a new file, and it was gone from the
// project, with every check that reads it failing from then on.
func TestAMovedFileWithoutACopyIsMovedBack(t *testing.T) {
	big := "head -c 6000000 /dev/urandom"
	for how, command := range map[string]string{
		"moved":                 "mkdir data; mv big.bin data/big.bin",
		"renamed":               "mv big.bin other.bin",
		"moved and written":     "mv big.bin big.bak; echo model > big.bin",
		"copied with its time":  "cp -p big.bin big.bak; echo model > big.bin",
		"its folder is renamed": "mv d e",
	} {
		t.Run(how, func(t *testing.T) {
			name := "big.bin"
			if strings.HasPrefix(command, "mv d ") {
				name = "d/big.bin"
			}
			s := newSpace(t, "mkdir d; "+big+" > "+name)
			was := read(t, s.at(name))
			snap := s.at(".untildone/s")
			if err := s.Save(snap); err != nil {
				t.Fatal(err)
			}
			bash(t, s.Root, command)
			undone := must(s.BackTo(snap, s.at(".untildone/aside"), true))
			if got, err := os.ReadFile(s.at(name)); err != nil || string(got) != was {
				t.Fatal("the file is not back:", err, undone)
			}
			if changed, lost := s.ChangedSince(snap); len(changed)+len(lost) > 0 {
				t.Error(changed, lost)
			}
			if new := s.NewSince(snap); len(new) > 0 {
				t.Error(new)
			}
			if strings.Contains(command, "echo model") && read(t, s.at(".untildone/aside/big.bin")) != "model\n" {
				t.Error("what stood there is not kept")
			}
		})
	}
}

// Finished work that a later step broke comes back while the new files stay: a file without a copy can only come back by being moved.
func TestAMovedFileWithoutACopyIsMovedBackWhenNewFilesStay(t *testing.T) {
	s := newSpace(t, "head -c 6000000 /dev/urandom > big.bin")
	snap := s.at(".untildone/s")
	if err := s.Save(snap); err != nil {
		t.Fatal(err)
	}
	bash(t, s.Root, "mv big.bin other.bin; echo new > new")
	must(s.BackTo(snap, s.at(".untildone/aside"), false))
	if !exists(s.at("big.bin")) || !exists(s.at("new")) {
		t.Error("not back")
	}
}

// Two files of one size and time: which is which cannot be told by that, unless the name says it.
func TestOfTwoAlikeTheNameDecides(t *testing.T) {
	s := newSpace(t, "head -c 6000000 /dev/zero > a.bin; head -c 6000000 /dev/urandom > b.bin; touch -t 200109090146.40 a.bin b.bin")
	a, b := read(t, s.at("a.bin")), read(t, s.at("b.bin"))
	snap, aside := s.at(".untildone/s"), s.at(".untildone/aside")
	if err := s.Save(snap); err != nil {
		t.Fatal(err)
	}
	bash(t, s.Root, "mkdir d; mv a.bin b.bin d")
	must(s.BackTo(snap, aside, true))
	if read(t, s.at("a.bin")) != a || read(t, s.at("b.bin")) != b {
		t.Error("not where they were")
	}
	bash(t, s.Root, "mv a.bin x; mv b.bin y")
	must(s.BackTo(snap, aside, true))
	if read(t, aside+"/x") == "" || read(t, aside+"/y") == "" || exists(s.at("a.bin")) {
		t.Error("guessed")
	}
}

// A command takes the right to run a script away and changes nothing in it: going back has to give it back, or `./run.sh` fails for good.
func TestGoingBackGivesBackTheRightToRun(t *testing.T) {
	s := newSpace(t, "echo 'echo hi' > run.sh; chmod 755 run.sh; echo s > secret; chmod 644 secret")
	snap := s.at(".untildone/s")
	if err := s.Save(snap); err != nil {
		t.Fatal(err)
	}
	// What the person took from others stays taken, and what they added stays, too.
	bash(t, s.Root, "chmod 600 run.sh; chmod 700 secret")
	if got := must(s.BackTo(snap, s.at(".untildone/aside"), false)); !reflect.DeepEqual(got, []string{"run.sh"}) {
		t.Fatal(got)
	}
	for name, want := range map[string]os.FileMode{"run.sh": 0o700, "secret": 0o700} {
		if info := must(os.Stat(s.at(name))); info.Mode().Perm() != want {
			t.Error(name, info.Mode().Perm())
		}
	}
}

// `make` goes by the time of a file. With its old time a source that was put back was older than the program that had been built from what was
// undone: nothing was built, and the check passed on a program that no source in the project makes.
func TestWhatIsPutBackIsNewerThanWhatWasBuiltFromTheUndone(t *testing.T) {
	s := newSpace(t, "echo one > main.c; echo gen > made.c; printf 'a\\0b' > tool; touch -t 202001020000 main.c; touch -t 202001010000 made.c tool; : > Makefile")
	snap := s.at(".untildone/s")
	if err := s.Save(snap); err != nil {
		t.Fatal(err)
	}
	bash(t, s.Root, "echo two > main.c; echo other > made.c; printf 'a\\0c' > tool; mkdir build; cp main.c build/prog")
	must(s.BackTo(snap, s.at(".untildone/aside"), false))
	when := func(name string) time.Time { return must(os.Stat(s.at(name))).ModTime() }
	if read(t, s.at("main.c")) != "one\n" || when("main.c").Unix() <= when("build/prog").Unix() {
		t.Error("make would not build it again")
	}
	if !when("main.c").After(when("made.c")) {
		t.Error("what was older is newer now")
	}
	if when("tool").Year() != 2020 {
		t.Error("what is no text may have been built from a file that is newer")
	}
}

// A file that is too large for the copy of a step is in the copy of the originals. Cut to one line by a command it stayed so for every later try.
func TestALargeFileComesBackFromTheOriginals(t *testing.T) {
	s := newSpace(t, "yes 1,2 | head -c 6000000 > big.csv; yes 3,4 | head -c 6000000 > mine.csv")
	if err := s.SaveOriginal(s.at(".untildone/original")); err != nil {
		t.Fatal(err)
	}
	bash(t, s.Root, "echo new >> mine.csv") // the work of a step that is done: the original is not what was there
	snap := s.at(".untildone/s")
	if err := s.Save(snap); err != nil {
		t.Fatal(err)
	}
	bash(t, s.Root, "echo cut > big.csv; echo cut > mine.csv")
	for _, want := range [][]string{{"big.csv"}, {}} {
		if got := must(s.BackTo(snap, s.at(".untildone/aside"), true)); !reflect.DeepEqual(got, want) {
			t.Fatal(got, want)
		}
	}
	if must(os.Stat(s.at("big.csv"))).Size() != 6000000 || read(t, s.at("mine.csv")) != "cut\n" || read(t, s.at(".untildone/aside/big.csv")) != "cut\n" {
		t.Error("not as it was")
	}
}

// `chmod -R a-w`, or the folder of modules that Go makes: nothing can be moved out of such a folder, and the worker ended for it each time.
func TestNewFilesInAFolderThatIsReadOnlyGoAside(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root may write everywhere")
	}
	s := newSpace(t, "echo x > x")
	snap := s.at(".untildone/s")
	if err := s.Save(snap); err != nil {
		t.Fatal(err)
	}
	bash(t, s.Root, "mkdir -p mod/a; echo f > mod/a/f; chmod -R a-w mod")
	must(s.BackTo(snap, s.at(".untildone/aside"), true))
	if exists(s.at("mod")) || read(t, s.at(".untildone/aside/mod/a/f")) != "f\n" {
		t.Error("still there")
	}
}
