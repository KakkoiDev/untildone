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

const (
	mostToRead   = 60
	missingChars = 1200
)

// missingNames is what a compiler would say of the Python files, "" when it has nothing to say.
func (w *Worker) missingNames() string {
	if ruleOff("missing-names") {
		return ""
	}
	files := keepIf(w.programs(), func(name string) bool {
		return strings.HasSuffix(name, ".py") && !strings.HasPrefix(name, "-") && name != "debug.py"
	})
	if len(files) == 0 || len(files) > mostToRead {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "python3", append([]string{"-I", "-S", "-W", "ignore", "-c", findMissing}, files...)...)
	command.Dir = w.space.Root
	printed, err := command.Output() // a Python that is too old for this says nothing, and the run goes on as before
	said := strings.TrimRight(string(printed), "\n")
	if err != nil || said == "" {
		return ""
	}
	return "\nNOT THERE (seen without running the program; it stops wherever it comes to one of these):\n" + py.Head(said, missingChars)
}
