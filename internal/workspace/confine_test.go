package workspace

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// confined is a project whose commands are confined, and a folder beside this package that is in none of the places they may write in: the folders
// of the tests are temporary ones, and those a command may write in. On GitHub both systems can do it, so there nothing is skipped.
func confined(t *testing.T) (s *Space, outside string) {
	t.Helper()
	how, why := Confinement()
	if how == "" && os.Getenv("GITHUB_ACTIONS") != "" {
		t.Fatal(why)
	} else if how == "" {
		t.Skip(why)
	}
	s = newSpace(t, ":")
	s.Confine = how
	here, _ := os.Getwd()
	outside, err := os.MkdirTemp(here, ".outside-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(outside) })
	if outside = realpath(outside); slices.ContainsFunc(Writable(), func(place string) bool { return strings.HasPrefix(outside, place+"/") }) {
		t.Skip("this clone is in a folder for temporary files")
	}
	return s, outside
}

// A reader of the design had a command write over a file in the home folder. Now a command writes in the project and in the folder for temporary
// files, and a file outside of them is neither made, changed, deleted nor replaced.
func TestACommandWritesInTheProjectAndNotOutsideOfIt(t *testing.T) {
	s, outside := confined(t)
	kept, made := filepath.Join(outside, "kept.txt"), filepath.Join(outside, "made.txt")
	os.WriteFile(kept, []byte("of the person\n"), 0o666)
	code, said := s.Run(`echo in > in.txt && mkdir sub && mv in.txt sub/ && echo t > "$(mktemp)" && echo n > /dev/null && echo all inside`, 0, false)
	if code != 0 || said != "all inside" || !exists(filepath.Join(s.Root, "sub/in.txt")) {
		t.Error(code, said)
	}
	code, said = s.Run("echo out > "+made, 0, false)
	if code == 0 || exists(made) {
		t.Error("written outside", code, said)
	}
	has(t, said, "\n[refused: commands can write only inside the project folder and in /tmp, and "+made+" is outside. Use a file inside the project folder]")
	for _, command := range []string{"echo more >> " + kept, "rm " + kept, "echo new > new.txt; mv new.txt " + kept, "mkdir " + outside + "/folder",
		"ln -s " + outside + " link; echo by a link > link/made.txt", "python3 -c 'open(\"" + made + "\", \"w\")'", "cp sub/in.txt " + made} {
		code, said := s.Run(command, 0, false)
		text, _ := os.ReadFile(kept)
		if names, _ := os.ReadDir(outside); code == 0 || len(names) != 1 || string(text) != "of the person\n" {
			t.Errorf("%s: %d %s; outside there is %v, and the file says %q", command, code, said, names, text)
		}
	}
	if code, said := s.Run("cat "+kept, 0, false); code != 0 || said != "of the person" {
		t.Error("reading is free", code, said)
	}
	s.NoReason = true
	if _, said := s.Run("echo out > "+made, 0, false); strings.Contains(said, "[refused") || exists(made) {
		t.Error("switched off:", said)
	}
	s.Confine = ""
	if code, _ := s.Run("echo out > "+made, 0, false); code != 0 || !exists(made) {
		t.Error("not confined: as ever", code)
	}
}

// The line is not said for a file in the project or in the folder for temporary files, for a name that does not say where the file is, and for
// the words that this system has for its own rights.
func TestARefusalIsOnlyExplainedWhenTheFolderIsTheReason(t *testing.T) {
	s, outside := confined(t)
	if os.Getuid() == 0 {
		t.Skip("nothing is closed to root")
	}
	os.WriteFile(filepath.Join(s.Root, "closed.txt"), nil, 0o444)
	other := "/etc/hosts: Permission denied"
	if runtime.GOOS != "darwin" {
		other = "/etc/hosts: Operation not permitted"
	}
	for _, command := range []string{"echo x > closed.txt", "echo x > " + s.Root + "/closed.txt", "echo 'cat: " + other + "'; false",
		"echo '/tmp/x: Operation not permitted, Permission denied'; echo 'x: Operation not permitted, Permission denied'; false"} {
		if code, said := s.Run(command, 0, false); code == 0 || strings.Contains(said, "[refused") {
			t.Errorf("%s: %d %s", command, code, said)
		}
	}
	beside, _ := filepath.Rel(s.Root, filepath.Join(outside, "made.txt")) // refused for the folder, but the name does not say where it is
	if code, said := s.Run("echo x > "+beside, 0, false); code == 0 || strings.Contains(said, "[refused") || exists(filepath.Join(outside, "made.txt")) {
		t.Error(code, said)
	}
	for said, name := range map[string]string{"touch: cannot touch ‘/home/a b/x’: Permission denied": "/home/a b/x", "PermissionError: [Errno 1] Operation not permitted: '/Users/a/x.txt'": "/Users/a/x.txt",
		"bash: line 1: /Users/a b/x.txt: Operation not permitted": "/Users/a b/x.txt", "open /srv/x: permission denied": "/srv/x"} {
		if got := s.refused(said); refusal.MatchString(said) && !strings.Contains(got, "and "+name+" is outside.") {
			t.Errorf("%s: %q", said, got)
		}
	}
}

// A copy of the project is confined like the project, and may write in the project that it is a copy of, as it always could.
func TestACopyOfTheProjectIsConfinedToo(t *testing.T) {
	s, outside := confined(t)
	twin, err := s.Twin(filepath.Join(s.Root, ".untildone", "copy"))
	if err != nil {
		t.Fatal(err)
	}
	made := filepath.Join(outside, "made.txt")
	if code, said := twin.Run("echo here > here.txt && echo there > "+s.Root+"/there.txt; echo out > "+made, 0, false); code == 0 || exists(made) ||
		!exists(filepath.Join(twin.Root, "here.txt")) || !exists(filepath.Join(s.Root, "there.txt")) {
		t.Error(code, said)
	}
}

// Nothing of what ends a command is lost: the time limit, and the end of what it left in the background or in a session of its own.
func TestAConfinedCommandEndsAsEver(t *testing.T) {
	s, _ := confined(t)
	started := time.Now()
	code, said := s.Run("sleep 30 & echo $!; python3 -c 'import subprocess, sys\nprint(subprocess.Popen([sys.executable, \"-c\", \"import time; time.sleep(30)\"], start_new_session=True).pid, flush=True)'; sleep 30 | cat", 3, false)
	if code != TimedOut || time.Since(started) > 10*time.Second {
		t.Fatal(code, said, time.Since(started))
	}
	has(t, said, "[stopped after 3s: ")
	for _, number := range strings.Fields(said)[:2] {
		pid, err := strconv.Atoi(number)
		if err != nil {
			t.Fatal(said)
		}
		defer syscall.Kill(pid, syscall.SIGKILL)
		for until := time.Now().Add(2 * time.Second); syscall.Kill(pid, 0) == nil; time.Sleep(20 * time.Millisecond) {
			if time.Now().After(until) {
				t.Fatal(pid, "lives on")
			}
		}
	}
	if code, said := s.Run("exit 7", 0, false); code != 7 || said != "" {
		t.Error(code, said)
	}
	if code, said := s.Run("kill -9 $$", 0, false); code != -9 {
		t.Error(code, said)
	}
}

// What can be tried of the part for Linux on every system: the words that begin a command, when Landlock is too old, and that a command which
// cannot be confined does not begin.
func TestTheHelperOfLinux(t *testing.T) {
	words := confining(byLandlock, []string{"/p", "/tmp"}, []string{"bash", "-c", "echo"})
	if want := []string{"/proc/" + strconv.Itoa(os.Getpid()) + "/exe", "_confine", "/p", "/tmp", "--", "bash", "-c", "echo"}; !slices.Equal(words, want) {
		t.Error(words)
	}
	for _, c := range []struct {
		version int
		err     error
		want    string
	}{
		{0, syscall.ENOSYS, "this Linux has no Landlock (function not implemented)"}, {0, syscall.EOPNOTSUPP, "Landlock is switched off in this Linux"},
		{1, nil, "the Landlock of this Linux is version 1, and version 3 is needed (Linux 6.2)"}, {2, nil, "the Landlock of this Linux is version 2, and version 3 is needed (Linux 6.2)"},
		{3, nil, ""}, {7, nil, ""},
	} {
		if got := noLandlock(c.version, c.err); got != c.want {
			t.Errorf("%d %v: %q", c.version, c.err, got)
		}
	}
	cases := [][]string{nil, {"/tmp"}, {"/tmp", "--"}}
	if runtime.GOOS != "linux" { // there it would confine this test
		cases = append(cases, []string{"/tmp", "--", "true"})
	}
	for _, args := range cases {
		if code := Confine(args); code != NotStarted {
			t.Error(args, code)
		}
	}
}

// The places: the project first, each one once and without links, and none that is not there.
func TestThePlacesACommandMayWriteIn(t *testing.T) {
	root := realpath(t.TempDir())
	t.Setenv("HOME", filepath.Join(root, "home"))
	t.Setenv("XDG_CACHE_HOME", "")
	places := Writable(root, "", filepath.Join(root, "gone"))
	if places[0] != root || !slices.Contains(places, realpath("/tmp")) || !slices.Contains(places, "/dev") || !slices.Contains(places, realpath(os.TempDir())) {
		t.Error(places)
	}
	for n, place := range places {
		if real, err := filepath.EvalSymlinks(place); err != nil || real != place || slices.Contains(places[:n], place) || strings.HasPrefix(place, filepath.Join(root, "home")) {
			t.Error(place, places)
		}
	}
	cache, _ := os.UserCacheDir()
	os.MkdirAll(cache, 0o777)
	t.Setenv("GOCACHE", filepath.Join(root, "elsewhere")) // a cache that the person has put elsewhere, when it is there
	t.Setenv("CACHE_OF_ALL", "/")
	t.Setenv("PIP_NO_CACHE_DIR", "1")
	if places := Writable(root); !slices.Contains(places, cache) || slices.Contains(places, "/") || slices.Contains(places, filepath.Join(root, "elsewhere")) {
		t.Error(places, cache)
	}
	os.Mkdir(filepath.Join(root, "elsewhere"), 0o777)
	if places := Writable(root); !slices.Contains(places, filepath.Join(root, "elsewhere")) {
		t.Error(places)
	}
}

// `ps` gets rights from its file, and macOS starts no such program in a sandbox: a program that lists processes could not be built, and a command that
// looked for a process was told "Operation not permitted". It starts, and what it prints still goes nowhere outside.
func TestAConfinedCommandMayListProcesses(t *testing.T) {
	s, outside := confined(t)
	if code, said := s.Run(`test "$(ps -o pid= -p $$ | tr -d ' ')" = $$ && echo listed`, 0, false); code != 0 || said != "listed" {
		t.Error(code, said)
	}
	made := filepath.Join(outside, "made.txt")
	if code, said := s.Run("ps -p $$ > "+made, 0, false); code == 0 || exists(made) {
		t.Error("written outside", code, said)
	}
}
