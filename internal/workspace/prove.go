package workspace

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
