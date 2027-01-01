package worker

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/task"
)

// The rule their-script. The person had a script t.sh that starts age.py, and t.out with what it prints. `bash t.sh 2>&1 | cmp -s - t.out` is the best
// check there is, and it was refused twice because it "says nothing of age.py". The third proposal was one that nothing could pass, and a right
// program was worked on until its step was given up.

var (
	startsMake = regexp.MustCompile(`(?:^|[\s;&|(])make(?:$|[\s;&|)])`)
	makefiles  = []string{"Makefile", "makefile", "GNUmakefile"}
)

// startsWhatStarts: the check starts a script, a test or a Makefile of the person in which the program is named.
func (w *Worker) startsWhatStarts(program, check string) bool {
	if ruleOff("their-script") {
		return false
	}
	var started []string
	for _, m := range startsOne.FindAllStringSubmatch(check, -1) {
		started = append(started, filepath.Clean(m[1]))
	}
	if startsMake.MatchString(check) {
		started = append(started, makefiles...)
	}
	if anyTests.Search(check) != nil {
		for _, path := range w.space.Files() {
			if name := w.space.Rel(path); isTest(name) {
				started = append(started, name)
			}
		}
	}
	stem := strings.TrimSuffix(filepath.Base(program), filepath.Ext(program))
	named := regexp.MustCompile(`(?:^|[^\pL\pN_])` + regexp.QuoteMeta(stem) + `(?:$|[^\pL\pN_])`)
	return slices.ContainsFunc(started, func(name string) bool {
		if !filepath.IsLocal(name) || slices.ContainsFunc(w.state.Steps, func(s *task.Step) bool { return slices.Contains(s.Creates, name) || slices.Contains(s.Touched, name) }) {
			return false
		}
		text, err := os.ReadFile(under(w.space.Root, name))
		return err == nil && named.Match(text)
	})
}
