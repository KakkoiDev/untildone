package worker

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/task"
)

// The rule only-seen. "It can be read as a program" was the least that the harness looks for, and no proof (compiles-is-weak). The same command
// proposed by the model was one: `python3 -m py_compile app.py`, `grep -q 'def subtract' calc.py`, or `python3 app.py` with nobody looking at what
// it prints. The run ended with SUCCESS for a program that printed "hello wrld" in place of ten prime numbers.
//
// Of the person's own checks only the ones that look whether a program is there, or can be read, count as no proof; `untildone draft` writes
// such a check too, when the model had nothing better, and in TASK.md nobody can tell any more whose it is. What the person runs or looks for is
// their decision.

var (
	quotedPart    = regexp.MustCompile(`'[^']*'|"(?:[^"\\]|\\.)*"`)
	toNowhere     = regexp.MustCompile(`\s*(?:[12&]?>>?\s*/dev/null|2>&1|<\s*/dev/null)`)
	joins         = regexp.MustCompile(`&&|;|\n`)
	isThere       = regexp.MustCompile(`^(?:test|\[\[?)\s+-[efsrx]\s+(\S+)(?:\s+\]\]?)?$`)
	isReadable    = regexp.MustCompile(`^(?:python3?\s+-m\s+(?:py_compile|compileall)(?:\s+-\w+)*|(?:ba|z)?sh\s+-n|node\s+(?:--check|-c)|(?:ruby|perl)\s+-c|php\s+-l|blood\s+check)(?:\s+(\S+))?$`)
	bareImport    = regexp.MustCompile(`\bpython3?\s+-c\s+(?:'(?:from\s+[\w.]+\s+)?import\s+[\w., ]+;?\s*'|"(?:from\s+[\w.]+\s+)?import\s+[\w., ]+;?\s*")`)
	searchesIn    = regexp.MustCompile(`^[ef]?grep\s.*?\s(\S+)$`)
	startsAlone   = regexp.MustCompile(`^(?:python3?|bash|sh|zsh|node|ruby|perl|php|blood\s+run)\s+([^\s-]\S*)(?:\s+[^<>]*)?$|^(\./\S+)(?:\s+[^<>]*)?$`)
	asksRunnable  = regexp.MustCompile(`(?:^|[\s;&(])(?:test|\[\[?)\s+-x\s`)
	makesRunnable = regexp.MustCompile(`(?i)^\W*(?:make|set|mark)\b[^\n]*\bexecutable\b|\bchmod\b`)
	onlyAsks      = regexp.MustCompile(`^(?:sleep\s+[\d.]+|(?:curl|wget)\s.*)$`) // a server that was started, and an answer that nobody looks at
	testLike      = regexp.MustCompile(`(?i)test|spec|check|verif`)
)

// seen are the programs that a check is about, when it proves nothing of what they do. there: it only looks whether they are there and can be read.
func seen(check string) (programs []string, there bool) {
	check = bareImport.ReplaceAllString(check, "python3 -m py_compile a.py")
	check = quotedPart.ReplaceAllStringFunc(check, func(text string) string {
		if strings.ContainsAny(text, "$`") && text[0] == '"' {
			return "$"
		}
		return strings.Map(func(r rune) rune {
			if strings.ContainsRune("'\"$`|&;<>(){}! \t\n", r) {
				return '_'
			}
			return r
		}, strings.Trim(text, `'"`))
	})
	check = toNowhere.ReplaceAllString(check, "")
	if strings.ContainsAny(check, "$`|!<>") {
		return nil, false
	}
	there = true
	add := func(name string) {
		if name = filepath.Clean(name); isProgramName(name) && !slices.Contains(programs, name) {
			programs = append(programs, name)
		}
	}
	for _, part := range joins.Split(check, -1) {
		if part = strings.Trim(part, " \t(){}"); part == "" || part == "true" || onlyAsks.MatchString(part) {
			continue
		}
		if m := isThere.FindStringSubmatch(part); m != nil {
			add(m[1])
		} else if m := isReadable.FindStringSubmatch(part); m != nil {
			add(m[1])
		} else if m := searchesIn.FindStringSubmatch(part); m != nil && isProgramName(m[1]) {
			add(m[1])
			there = false
		} else if m := startsAlone.FindStringSubmatch(part); m != nil && !testLike.MatchString(filepath.Base(m[1]+m[2])) {
			add(m[1] + m[2])
			there = false
		} else {
			return nil, false
		}
	}
	return programs, there
}

// onlySeen: the step made a program, and its check says nothing of what the program does.
func onlySeen(step *task.Step) bool {
	if ruleOff("only-seen") || step.CheckFrom != "user" && step.CheckFrom != "model" {
		return false
	}
	programs, there := seen(step.Check)
	if makesRunnable.MatchString(step.Text) && asksRunnable.MatchString(step.Check) { // "Make tool.sh executable": that is what it does
		return false
	}
	return len(programs) > 0 && !slices.ContainsFunc(programs, isTest) && (there || step.CheckFrom == "model")
}

// provenElsewhere: a later step proves something with the program in it. The person who gives a part `test -s part.py` and the whole a real
// check has the part proven by the whole, also when no name says so. An earlier step says nothing of what came after it: what a person missed in
// a finished program was "proven" by the example that it had passed before.
func provenElsewhere(state *task.State, step *task.Step) bool {
	if !onlySeen(step) {
		return false
	}
	programs, _ := seen(step.Check)
	return slices.ContainsFunc(state.Steps, func(s *task.Step) bool {
		if s.ID <= step.ID || s.Status != "done" || s.Check == "" || Unproven(s) || s.CheckFrom != "user" && s.CheckFrom != "model" {
			return false
		}
		return step.CheckFrom == "user" || slices.ContainsFunc(programs, func(name string) bool {
			stem := strings.TrimSuffix(filepath.Base(name), filepath.Ext(name))
			return regexp.MustCompile(`(?:^|[^a-zA-Z0-9])` + regexp.QuoteMeta(stem) + `(?:$|[^a-zA-Z0-9])`).MatchString(s.Text + "\n" + s.Check)
		})
	})
}

// Provable: a test can be written for a step that nothing tested. The check of the person stays as it is; they say themselves what proves it.
func Provable(step *task.Step) bool { return step.CheckFrom != "user" }
