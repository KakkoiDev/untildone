package worker

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// What the report says of the proof: a person who reads what was tried sees what was not. A program of a 40B model passed every check
// and was wrong for a comma between quotes; neither the task nor its example had one, and the report said only "every check passes".

// document are texts about the work, for people. Only names that say so: page.md or stats.txt can be what a program printed.
var document = regexp.MustCompile(`(?i)^(readme|changelog|changes|license|licence|copying|contributing|authors|notice)(\.(md|markdown|txt|rst|adoc))?$`)

var isThereOnly = regexp.MustCompile(`^test -s (\S+|'[^']+')$`)

// documents are the names of the texts that a step made, when it made nothing else and nobody looked at more than that they are there.
func documents(step *task.Step) (names []string) {
	if step.CheckFrom != "file" {
		return nil
	}
	for _, part := range strings.Split(step.Check, " && ") {
		m := isThereOnly.FindStringSubmatch(strings.TrimSpace(part))
		if m == nil {
			return nil
		}
		names = append(names, strings.Trim(m[1], "'"))
	}
	for _, name := range slices.Concat(names, step.Touched) {
		if !document.MatchString(filepath.Base(name)) {
			return nil
		}
	}
	return names
}

// Untested are the finished steps that nothing tested, and the documents that a person has to read. A document alone does not make the
// work unproven, because no test can tell whether a text is good; but something else must have been tested, else nothing was.
func Untested(state *task.State) (steps []*task.Step, read []string) {
	tested := slices.ContainsFunc(state.Steps, func(s *task.Step) bool {
		return s.Status == "done" && s.Check != "" && (s.CheckFrom == "user" || s.CheckFrom == "model") && !Unproven(s)
	})
	for _, s := range state.Steps {
		if !Unproven(s) || provenByProgram(state, s) || provenElsewhere(state, s) {
			continue
		}
		if names := documents(s); tested && len(names) > 0 {
			read = append(read, names...)
			continue
		}
		steps = append(steps, s)
	}
	return steps, read
}

var (
	testFile   = regexp.MustCompile(`(?:^|/)(?:test_[^/]*\.py|[^/]*_tests?\.(?:py|blood))$`)
	onlyTests  = regexp.MustCompile(`^(?:grep -q '\^test ' \S+ && [^|;]*\bblood test\b[^|;&]*|python3 -m (?:pytest|unittest)\b[^|;&]*)$`)
	byUnittest = regexp.MustCompile(`^out=\$\((python3 -m unittest [^|;&]*?) 2>&1\); echo "\$out"; echo "\$out" \| grep -qx OK && ! echo "\$out" \| grep -q '\^Ran 0 tests'$`)
	aTest      = regexp.MustCompile(`(?m)^(?:test\s+"([^"\n]+)"|test\s+(\w+)|\s*(?:async )?def (test\w*))`)
)

// Tried says in words what the check of a finished step tried. What it has no words for it shows as it is.
func Tried(root string, step *task.Step) (out []string) {
	rest := step.Check
	for _, form := range []*py.Regexp{exactRun, strictRun, exampleRun, refusedRun} {
		for _, m := range form.FindIter(step.Check) {
			out = append(out, "`"+strings.TrimSpace(m.Group(1))+"` prints what is in "+m.Group(2))
			rest = strings.Replace(rest, m.Group(0), "", 1)
		}
	}
	for _, m := range folderRun.FindIter(step.Check) {
		out = append(out, "`"+strings.TrimSpace(m.Group(2))+"` writes just what is in the folder "+m.Group(3))
		rest = strings.Replace(rest, m.Group(0), "", 1)
	}
	for _, m := range writtenRun.FindIter(step.Check) {
		out = append(out, "`"+strings.TrimSpace(m.Group(2))+"` writes into "+m.Group(1)+" what is in "+m.Group(3))
		rest = "" // the rest of it is the comparison
	}
	rest = strings.Trim(rest, " &")
	if m := byUnittest.FindStringSubmatch(rest); m != nil { // as runsTests writes it where there is no pytest
		rest = m[1]
	}
	if rest == "" {
		return out
	}
	if programs, there := seen(rest); there && len(programs) == 0 && isThereOnly.MatchString(rest) {
		return append(out, "only that "+strings.Trim(isThereOnly.FindStringSubmatch(rest)[1], "'")+" is there and not empty. What is in it was NOT tested")
	}
	if onlyTests.MatchString(rest) {
		for _, word := range strings.Fields(rest) {
			name := strings.Trim(word, `'"()`)
			if !testFile.MatchString(name) {
				continue
			}
			text, err := os.ReadFile(filepath.Join(root, name))
			var names []string
			for _, m := range aTest.FindAllStringSubmatch(string(text), -1) {
				names = append(names, m[1]+m[2]+m[3])
			}
			if err == nil && len(names) > 0 {
				from := ""
				if WrittenFromWords(step) {
					from = " (the model wrote this test from your words. If it is not what you meant, say one input and the output that you want)"
				}
				return append(out, "the tests in "+name+" pass: "+strings.Join(names, ", ")+from)
			}
		}
	}
	by := ""
	if step.CheckFrom == "model" {
		by = " (the model thought this up)"
	}
	return append(out, "this passes"+by+": "+rest)
}
