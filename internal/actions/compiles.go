package actions

import (
	"context"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// The text comes on standard input, so that its length does not matter.
const compiler = `import sys
try:
    compile(sys.stdin.buffer.read().decode("utf-8", "replace"), "x", "exec")
    print("yes")
except BaseException:
    print("no")`

// How long python3 may take. Usually it is 10 to 100 ms.
const compileTime = 20 * time.Second

var python struct {
	sync.Mutex
	works, missing bool
}

// Compiles says whether this is valid Python, asked of python3 itself. True when there is no python3 to ask.
func Compiles(text string) bool {
	python.Lock()
	defer python.Unlock()
	if python.missing {
		return true
	}
	answer := compile(text)
	if answer == "" && !python.works { // no python3, or one that only says how to install it; or was it this text?
		python.missing = compile("1") != "yes"
	}
	python.works = python.works || !python.missing
	return answer == "yes" || python.missing
}

// compile is "yes", "no" or "", when nothing answered.
func compile(text string) string {
	ctx, cancel := context.WithTimeout(context.Background(), compileTime)
	defer cancel()
	command := exec.CommandContext(ctx, "python3", "-I", "-S", "-W", "ignore", "-c", compiler)
	command.Stdin = strings.NewReader(text)
	command.WaitDelay = time.Second
	out, _ := command.Output()
	return strings.TrimSpace(string(out))
}
