package workspace

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/KakkoiDev/untildone/internal/py"
)

// Commands write in the project folder and nowhere else (the rule `confined`). A reader of the design had a command of the model write over a file
// in the home folder, and no report mentioned it. Reading stays free everywhere: a program needs its interpreter and its libraries.
const (
	bySandbox  = "sandbox-exec" // macOS
	byLandlock = "landlock"     // Linux
	Helper     = "_confine"     // the hidden command of untildone that is Confine
)

// Writable are the folders that a confined command may write in: the project, and for a copy of it (Twin) also the project that it is a copy of;
// where temporary files go; the devices, for /dev/null and /dev/tty; and the caches of the person, which pip and compilers fill and anybody may
// empty. Without links, as the system compares them. What is not there is left out.
func Writable(roots ...string) (places []string) {
	for _, place := range named(roots...) {
		if real, err := filepath.EvalSymlinks(place); place != "" && err == nil && isDir(real) && !slices.Contains(places, real) {
			places = append(places, real)
		}
	}
	return places
}

// named are those folders as people and programs name them, links and all. A cache that the person has put elsewhere is one of them: GOCACHE,
// PIP_CACHE_DIR, npm_config_cache. (`go run` in a project ended with "operation not permitted" where GOCACHE was not the cache of the system.)
func named(roots ...string) []string {
	cache, _ := os.UserCacheDir()
	places := append(roots, os.TempDir(), "/tmp", "/var/tmp", "/var/folders", "/dev", cache)
	for _, pair := range os.Environ() {
		if name, value, _ := strings.Cut(pair, "="); strings.Contains(strings.ToUpper(name), "CACHE") && filepath.IsAbs(value) && filepath.Clean(value) != "/" {
			places = append(places, value)
		}
	}
	return places
}

// confining is the command with that in front of it which lets it write only in places.
func confining(how string, places, words []string) []string {
	switch how {
	case bySandbox: // all is allowed, then no writing, then writing in the places. They are parameters, so that no name of a folder is read as a rule
		front, rule := []string{"/usr/bin/sandbox-exec"}, "(version 1)(allow default)(deny file-write* (with no-log))(allow file-write*"
		for n, place := range places {
			front, rule = append(front, "-D", fmt.Sprintf("W%d=%s", n, place)), rule+fmt.Sprintf(` (subpath (param "W%d"))`, n)
		}
		// A program that gets rights from its file (setuid) does not start in there at all: `ps` was "Operation not permitted", also for a program that
		// lists processes. These two only read, and what they print goes through the shell, which is confined. Not sudo, at or crontab.
		rule += `) (allow process-exec (literal "/bin/ps") (literal "/usr/bin/top") (with no-sandbox))`
		return slices.Concat(front, []string{"-p", rule}, words)
	case byLandlock: // this program, also when its file was replaced meanwhile: it gives up the right and becomes the command, see Confine
		return slices.Concat([]string{fmt.Sprintf("/proc/%d/exe", os.Getpid()), Helper}, places, []string{"--"}, words)
	}
	return words
}

// Confinement tries, once for a run, whether this system keeps a command from writing outside of a folder, and says how; or "", and why not.
func Confinement() (how, why string) {
	switch runtime.GOOS {
	case "darwin":
		how = bySandbox
	case "linux":
		how = byLandlock
		if why := noLandlock(landlockVersion()); why != "" {
			return "", why
		}
	default:
		return "", "untildone cannot do that on " + runtime.GOOS
	}
	folder, err := os.MkdirTemp("", "untildone-confine-")
	if err != nil {
		return "", "it could not be tried (" + err.Error() + ")"
	}
	defer os.RemoveAll(folder)
	in, out := filepath.Join(folder, "in"), filepath.Join(folder, "out")
	os.Mkdir(in, 0o777)
	os.Mkdir(out, 0o777)
	limit, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	// A command that may write in one folder writes there, and is refused in the folder beside it.
	words := confining(how, Writable(in)[:1], []string{"/bin/sh", "-c", `echo > "$0" && { echo > "$1"; test ! -e "$1"; }`, filepath.Join(in, "written"), filepath.Join(out, "written")})
	if said, err := exec.CommandContext(limit, words[0], words[1:]...).CombinedOutput(); err != nil {
		return "", fmt.Sprintf("%s does not work here (%s)", how, py.Head(strings.Join(strings.Fields(string(said)+" "+err.Error()), " "), 160))
	}
	return how, ""
}

// noLandlock says why the Landlock of this Linux cannot be used, or "". Version 3 (Linux 6.2) is the first that knows every way to change a
// file: 2 brought moving it to another folder, 3 cutting it short.
func noLandlock(version int, err error) string {
	switch {
	case errors.Is(err, syscall.EOPNOTSUPP):
		return "Landlock is switched off in this Linux"
	case err != nil:
		return "this Linux has no Landlock (" + err.Error() + ")"
	case version < 3:
		return fmt.Sprintf("the Landlock of this Linux is version %d, and version 3 is needed (Linux 6.2)", version)
	}
	return ""
}

// Confine is `untildone _confine PLACE... -- COMMAND...`: it gives up the right to write outside of the places, for itself and all that it
// starts, and becomes the command. So only the command is confined, and never untildone. A command that cannot be confined does not begin.
func Confine(args []string) int {
	at := slices.Index(args, "--")
	err := errors.New("usage: PLACE... -- COMMAND...")
	if at >= 0 && at+1 < len(args) {
		runtime.LockOSThread() // the right is given up by this thread, and the command has to begin in it
		if err = restrict(args[:at]); err == nil {
			var path string
			if path, err = exec.LookPath(args[at+1]); err == nil {
				err = syscall.Exec(path, args[at+1:], os.Environ())
			}
		}
	}
	fmt.Fprintln(os.Stderr, "untildone: the command was not started, because it could not be kept inside the project folder:", err)
	return NotStarted
}

// refusal is what this system says to a write that the confinement refuses. macOS says "Permission denied" only for its own rights.
var refusal = regexp.MustCompile(map[bool]string{true: `(?i)operation not permitted`, false: `(?i)permission denied`}[runtime.GOOS == "darwin"])

// refusedName is the name in quotes, as Python and GNU print it, or before a colon, as bash and the tools of macOS do.
var refusedName = regexp.MustCompile(`['"‘](/[^'"’\n]+)['"’]|(?:^|\s)(/[^:'"\n]*[^:'"\s]):`)

// refused is one line for the model when a command was refused a write outside of the project folder: "Operation not permitted" alone does not
// say that a rule of the harness is the reason, and that the same file inside the project would do. It is said when the refusal names a full
// path that is in none of the places. A name without its folders is not looked for: nobody knows where the command was at that moment. And
// nothing is asked of the system about the file: that question itself did not come back for a file of the system.
func (s *Space) refused(said string) string {
	if !refusal.MatchString(said) {
		return ""
	}
	places := append(Writable(s.Root, s.home), named(s.Root, s.home)...)
	for line := range strings.Lines(said) {
		if !refusal.MatchString(line) {
			continue
		}
		for _, found := range refusedName.FindAllStringSubmatch(line, -1) {
			name := filepath.Clean(cmp.Or(found[1], found[2]))
			if !slices.ContainsFunc(places, func(place string) bool {
				return place != "" && (name == place || strings.HasPrefix(name, strings.TrimSuffix(place, "/")+"/"))
			}) {
				return fmt.Sprintf("\n[refused: commands can write only inside the project folder and in /tmp, and %s is outside. Use a file inside the project folder]", name)
			}
		}
	}
	return ""
}
