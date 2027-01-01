package workspace

import (
	"os"
	"regexp"
	"strings"
)

// Whole goes in front of a check. `python3 main.py | grep -q 42` fails by chance although 42 is there: grep ends at the first match, the program then
// writes into a closed pipe and dies, and pipefail reports that. So in a check the pipe of grep, sed and head is read to its end (50 MB of it), unless
// they were given a file or a folder. Then the pipe belongs to somebody else: in `program | while read -r line; do grep -qxF -- "$line" expected.txt ||
// exit 1; done` it has the lines that are still to be looked at, and a check that lost them passed. So the words are read as grep reads them: which one
// is the value of an option, and which one begins with a dash and is none. That happens in the background: a server may hold the pipe open. It says
// `if`, because with `[ ... ] && command &` the bash 3.2 of a Mac reads /dev/null instead. All on the line of the command: bash names lines in its errors.
//
// The other end of a pipe is the same: `yes | python3 setup.py` and `cat large.txt | python3 first.py` ended with 141, because the right program has
// read all that it wants. That a closed pipe ends yes, cat or seq is no mistake of anybody.
const Whole = `rest() { if [ -p /dev/stdin ]; then command head -c 50000000 <&0 > /dev/null 2>&1 & fi; }; ` +
	`looks() { command "$@"; local code=$? n=0 given=1 file= value= over= word; for word in "${@:2}"; do ` +
	`if [ -n "$value" ]; then value=; continue; fi; ` +
	`case "$over$word" in --) over=x ;; -) ;; --regexp=*|--expression=*|--file=*) given=0 ;; --regexp|--expression|--file) given=0 value=1 ;; ` +
	`--recursive|--dereference-recursive) file=1 ;; --max-count|--*-context|--context|--include|--exclude*) case "$word" in *=*) ;; *) value=1 ;; esac ;; --*) ;; ` +
	`-*) word=${word#-}; while [ -n "$word" ]; do case "$word" in [rR]*) file=1 ;; [ef]*) given=0; [ -n "${word#?}" ] || value=1; break ;; ` +
	`[mABCDd]*) [ -n "${word#?}" ] || value=1; break ;; esac; word=${word#?}; done ;; ` +
	`*) n=$((n + 1)) ;; esac; done; [ -n "$file" ] || [ $n -gt $given ] || rest; return $code; }; ` +
	`grep() { looks grep "$@"; }; egrep() { looks egrep "$@"; }; fgrep() { looks fgrep "$@"; }; sed() { looks sed "$@"; }; ` +
	`head() { command head "$@"; local code=$? file= value= word; for word; do if [ -n "$value" ]; then value=; continue; fi; ` +
	`case "$word" in --lines|--bytes) value=1 ;; -|--*) ;; -*[nc]) value=1 ;; -*) ;; *) file=1 ;; esac; done; [ -n "$file" ] || rest; return $code; }; ` +
	`feeds() { command "$@"; local code=$?; [ $code = 141 ] && code=0; return $code; }; yes() { feeds yes "$@"; }; cat() { feeds cat "$@"; }; seq() { feeds seq "$@"; }; `

// Prove is Run for a check.
func (s *Space) Prove(command string, timeout float64, explain bool) (int, string) {
	return s.Run(Whole+s.strictly(command), timeout, explain)
}

// oldBash makes Traced work as with a bash before 4.1, for the tests: the bash of a Mac is 3.2.
var oldBash = false

// traced is a line of the trace of an old bash: it starts with the plus signs and a character that no program prints. (Not
// \x01: bash 3.2 uses that one itself and takes it out of PS4. Tried on a Mac.)
var traced = regexp.MustCompile(`(?m)^(\++)\x1e (.*\n?)`)

// Traced runs a check and tells what it printed apart from which commands ran, both from the same run: a name that the check
// made up is then the same in both. A bash from 4.1 on writes its trace to a file of its own. An older one (the bash of a Mac)
// can only write it among what the commands print: there each line of the trace gets a mark, and is taken out by it.
func (s *Space) Traced(command string, timeout float64) (code int, output, trace string) {
	// The name must not hold a word of a command that can send a signal ("untildone", "kill", "stop"): a SIGTERM from a person
	// that came just after such a command would be blamed on the command, and the run would go on.
	file, err := os.CreateTemp("", "ran-")
	if err != nil {
		return NotStarted, "could not start: " + err.Error(), ""
	}
	file.Close()
	defer os.Remove(file.Name())
	newer := `[ "${BASH_VERSINFO[0]:-0}${BASH_VERSINFO[1]:-0}" -ge 41 ]`
	if oldBash {
		newer = "false"
	}
	code, output = s.Run("if "+newer+"; then exec 9>'"+strings.ReplaceAll(file.Name(), "'", `'\''`)+"'; BASH_XTRACEFD=9; else PS4=$'+\\036 '; fi; set -x; "+s.strictly(command), timeout, true)
	if ran, _ := os.ReadFile(file.Name()); len(ran) > 0 {
		return code, output, ownTrace.ReplaceAllString(string(ran), "")
	}
	for _, line := range traced.FindAllStringSubmatch(output, -1) {
		trace += line[1] + " " + line[2]
	}
	return code, strings.TrimLeft(traced.ReplaceAllString(output, ""), "\n"), ownTrace.ReplaceAllString(trace, "")
}

// Lines runs a check and gives the lines of Python that it ran, as PATH<tab>LINE; "" when nothing was noted: another language, or a Python before 3.12.
func (s *Space) Lines(command string, timeout float64) (code int, ran string) {
	file, err := os.CreateTemp("", "ran-")
	if err != nil {
		return NotStarted, ""
	}
	file.Close()
	defer os.Remove(file.Name())
	s.lines = file.Name()
	defer func() { s.lines = "" }()
	code, _ = s.Prove(command, timeout, true)
	noted, _ := os.ReadFile(file.Name())
	return code, string(noted)
}
