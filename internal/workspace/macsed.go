package workspace

import (
	"regexp"
	"runtime"
)

// linuxSed lets `sed -i 's/a/b/' FILE`, as it is written on Linux, work on a Mac, whose sed takes the word after -i for the ending of a copy
// and then reads the name of the file as a script. In 583 saved runs on a Mac models wrote it 34 times, and it never changed a file.
// A sed of GNU gets the words as they are. It is only for what the model types: in a script that it writes the person would not have it.
const linuxSed = `sed() { local a=() w n=; command sed --version >/dev/null 2>&1 && { command sed "$@"; return; }; for w in "$@"; do ` +
	`[ -n "$n" ] && case $w in ""|.*) ;; *) a+=("") ;; esac; n=; a+=("$w"); [ "$w" = -i ] && n=1; done; command sed "${a[@]}"; }; `

var changesInPlace = regexp.MustCompile(`\bsed\b[^|;&\n]* -i\s`)

func (s *Space) withSed(command string) string {
	if s.OwnSed || runtime.GOOS != "darwin" || !changesInPlace.MatchString(command) {
		return command
	}
	return linuxSed + command
}
