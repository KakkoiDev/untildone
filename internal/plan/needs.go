package plan

import (
	"context"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

var nameOfTool = regexp.MustCompile(`^[A-Za-z0-9._+-]+$`)

// Only the first part of a.b is looked for: to find b, Python would run a. The name that `pip install` knows is looked up, too, because
// that is what a model writes: opencv-python, and not cv2.
const findModule = `import sys
from importlib import metadata, util
name = sys.argv[1]
def there():
    try:
        if util.find_spec(name.split(".")[0]):
            return True
    except (ImportError, ValueError):
        pass
    try:
        metadata.distribution(name)
        return True
    except Exception:
        return False
sys.exit(0 if there() else 1)`

// Look says what a name is on this machine: a program, a Python module, or "" when it is not there. Nothing of it is run.
func Look(ctx context.Context, name string) string {
	for _, same := range []string{name, strings.ToLower(name)} {
		if _, err := exec.LookPath(same); err == nil {
			return "program"
		}
	}
	limited, end := context.WithTimeout(ctx, 10*time.Second)
	defer end()
	cmd := exec.CommandContext(limited, "python3", "-c", findModule, name)
	cmd.Dir = "/" // Python would also take modules from the current folder, which is the project
	if cmd.Run() == nil {
		return "Python module"
	}
	return ""
}

// look checks what an option needs.
func (e *Engine) look(ctx context.Context, name string) Need {
	if !nameOfTool.MatchString(name) || strings.HasPrefix(name, "-") {
		return Need{Name: name}
	}
	return Need{Name: name, Checked: true, Found: e.Find(ctx, name)}
}
