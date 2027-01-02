package workspace

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/KakkoiDev/untildone/internal/py"
)

// Commands write in the project folder and nowhere else (the rule `confined`). A reader of the design had a command of the model write over a file
// in the home folder, and no report mentioned it. Reading stays free everywhere: a program needs its interpreter and its libraries.
const bySandbox = "sandbox-exec" // macOS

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
		return slices.Concat(front, []string{"-p", rule + ")"}, words)
	}
	return words
}

// Confinement tries, once for a run, whether this system keeps a command from writing outside of a folder, and says how; or "", and why not.
func Confinement() (how, why string) {
	if how = bySandbox; runtime.GOOS != "darwin" {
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
