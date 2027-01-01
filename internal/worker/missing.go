package worker

import (
	"context"
	_ "embed"
	"os/exec"
	"strings"
	"time"

	"github.com/KakkoiDev/untildone/internal/py"
)

// The rule missing-names. Python finds a name that is not there when it comes to the line, one at a time and only on the way that this
// input takes. A compiler lists them all before the program runs. A 40B model put four files together, and its main program used three
// names that no file had: it saw the first, and read the files for the rest of its turns. So when a check fails, the Python files of
// the project are read as a compiler would read them, and what is certainly not there is shown with its line and with what is there.
//
// A type checker was tried too: on five programs it found nothing more, and had five complaints about one that was right.

//go:embed python/missing.py
var findMissing string

// The rule stale-name. A program printed the author of the last book for every book: a later loop read `author`, which only the loop
// before it set. Nothing stops such a program, and a 40B model that was told that the output differs needed six turns to find it.
//
//go:embed python/stale.py
var findStale string

const (
	mostToRead   = 60
	missingChars = 1200
)

// missingNames is what a compiler would say of the Python files, "" when it has nothing to say.
func (w *Worker) missingNames() string {
	if ruleOff("missing-names") {
		return ""
	}
	return w.seenInPython("NOT THERE (seen without running the program; it stops wherever it comes to one of these)", findMissing)
}

// staleNames are the names that a later loop reads and only an earlier, finished loop set.
func (w *Worker) staleNames() string {
	if ruleOff("stale-name") {
		return ""
	}
	return w.seenInPython("OLD VALUE (seen without running the program; nothing sets these again after that loop)", findStale)
}

// seenInPython is what a script that reads the Python files of the project says about them, under its title.
func (w *Worker) seenInPython(title, script string) string {
	files := keepIf(w.programs(), func(name string) bool {
		return strings.HasSuffix(name, ".py") && !strings.HasPrefix(name, "-") && name != "debug.py"
	})
	if len(files) == 0 || len(files) > mostToRead {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "python3", append([]string{"-I", "-S", "-W", "ignore", "-c", script}, files...)...)
	command.Dir = w.space.Root
	printed, err := command.Output() // a Python that is too old for this says nothing, and the run goes on as before
	said := strings.TrimRight(string(printed), "\n")
	if err != nil || said == "" {
		return ""
	}
	return "\n" + title + ":\n" + py.Head(said, missingChars)
}
