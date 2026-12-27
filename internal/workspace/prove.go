package workspace

import (
	"os"
	"strings"
)

// `python3 main.py | grep -q 42` fails by chance although 42 is there: grep ends at the first match, the program then writes into a closed
// pipe and dies, and pipefail reports that. So in a check the pipe of grep and head is read to its end (50 MB of it), unless they were given
// a file. That happens in the background: a server may hold the pipe open. It says `if`, because with `[ ... ] && command &` the bash 3.2 of a
// Mac reads /dev/null instead. All on the line of the command: bash names lines in its errors.
const whole = `rest() { if [ -p /dev/stdin ]; then command head -c 50000000 <&0 > /dev/null 2>&1 & fi; }; ` +
	`grep() { command grep "$@"; local code=$? n=0 word; for word; do case "$word" in -*) ;; *) n=$((n + 1)) ;; esac; done; [ $n -lt 2 ] && rest; return $code; }; ` +
	`head() { command head "$@"; local code=$?; [ -f "${!#}" ] || rest; return $code; }; `

// Prove is Run for a check.
func (s *Space) Prove(command string, timeout float64, explain bool) (int, string) {
	return s.Run(whole+command, timeout, explain)
}

// Traced runs a check and tells what it printed apart from which commands ran, both from the same run: a name that the check
// made up is then the same in both. A bash before 4.1 cannot write its trace elsewhere: the trace is "" then, and it is among
// the output.
func (s *Space) Traced(command string, timeout float64) (code int, output, trace string) {
	// The name must not hold a word of a command that can send a signal ("untildone", "kill", "stop"): a SIGTERM from a person
	// that came just after such a command would be blamed on the command, and the run would go on.
	file, err := os.CreateTemp("", "ran-")
	if err != nil {
		return NotStarted, "could not start: " + err.Error(), ""
	}
	file.Close()
	defer os.Remove(file.Name())
	code, output = s.Run("exec 9>'"+strings.ReplaceAll(file.Name(), "'", `'\''`)+"'; BASH_XTRACEFD=9; set -x; "+command, timeout, true)
	ran, _ := os.ReadFile(file.Name())
	return code, output, string(ran)
}
