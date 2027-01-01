package worker

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const alreadyPasses = "it already passes, before any work"

// looksAtFile: a command of a check that fails when this file is not there.
var looksAtFile = regexp.MustCompile(`(?:^|[;&|({]\s*)(?:ls|cat|test\s+-[efsrx]|\[\s+-[efsrx])\s+["']?([` + letter + `./-]+\.\w{1,6})["']?(?:\s|$|[;&|)])`)

// startsScript: a script that a check starts, by itself or with its language.
var startsScript = regexp.MustCompile(`(?:^|[;&|({]\s*)(?:(?:bash|sh|python3?|blood run)\s+)?["']?((?:[` + letter + `.-]*/)*[` + letter + `.-]+\.(?:sh|bash|py|blood|js|rb|pl))["']?(?:\s|$|[;&|)])`)

// invented is the rule known-files: a file that a proposed check looks at, that is not there, and that neither the task nor a step
// names. Nobody will make it. A 40B model proposed `ls step1.sh && cat step1.sh`, and then looked for that file on the whole disk until its
// time was over: 400 seconds, with the work done.
func (w *Worker) invented(check string) string {
	if ruleOff("known-files") {
		return ""
	}
	told := w.state.Goal
	for _, s := range w.state.Steps {
		told += "\n" + s.Text
	}
	for _, m := range looksAtFile.FindAllStringSubmatch(check, -1) {
		if name := strings.TrimPrefix(m[1], "./"); !filepath.IsAbs(name) && !w.exists(name) && !strings.Contains(told, filepath.Base(name)) {
			return name
		}
	}
	for _, m := range startsScript.FindAllStringSubmatch(check, -1) {
		if _, err := os.Stat(under(w.space.Root, m[1])); err != nil && !(filepath.IsAbs(m[1]) && isFile(m[1])) && !strings.Contains(told, filepath.Base(m[1])) {
			return m[1]
		}
	}
	return ""
}

// madeBefore is the rule made-before: the files that a step says to make, when all of them are there and came in this run. An earlier step
// made them on its way, so a check of them that passes at once is a good one, and there may be nothing left to do. nil otherwise.
func (w *Worker) madeBefore(text string) []string {
	if ruleOff("made-before") || w.store == nil {
		return nil
	}
	var names []string
	for _, sentence := range split(sentenceEnd, text) {
		names = append(names, asksFor(sentence)...)
	}
	names = unique(names)
	if len(names) == 0 {
		return nil
	}
	fresh := w.space.NewSince(filepath.Join(w.store.Dir, "original"))
	if slices.ContainsFunc(names, func(name string) bool { return !slices.Contains(fresh, filepath.Clean(name)) }) {
		return nil
	}
	return names
}
