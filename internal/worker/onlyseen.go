package worker

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/task"

	"github.com/KakkoiDev/untildone/internal/py"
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

// The rule other-languages. The rule only-seen knew the programs of the languages that the harness grew up with: a wrong program in Rust, C,
// Java or TypeScript with the check `test -s main.rs` was a SUCCESS, where `test -s app.py` was UNPROVEN. So was a program that was only
// compiled, with `gcc -fsyntax-only main.c`, `go build main.go` or `tsc --noEmit app.ts`, or started with `go run main.go` and never looked at.
var (
	otherSource = regexp.MustCompile(`\.(?:c|cc|cpp|cxx|h|hpp|rs|java|kt|scala|swift|cs|mjs|cjs|jsx|tsx|mts|cts|bash|zsh|awk|dart|zig|hs|ml|ex|exs|erl|jl|nim)$`)
	compiles    = regexp.MustCompile(`^(go\s+(?:build|vet)|gofmt|gcc|g\+\+|cc|c\+\+|clang\+\+|clang|rustc|cargo\s+(?:build|check|clippy)|(?:npx\s+)?tsc|javac|kotlinc|swiftc|shellcheck|deno\s+check)(?:\s+(.*))?$`)
	startsOther = regexp.MustCompile(`^(go\s+run|cargo\s+run|deno\s+run|bun(?:\s+run)?|ts-node|npx\s+(?:tsx|ts-node))(?:\s+(.*))?$`)
)

// isSource: a program, also in a language whose programs the harness cannot start itself.
func isSource(name string) bool {
	return isProgramName(name) || !ruleOff("other-languages") && otherSource.MatchString(name)
}

// sources are the programs that a command of another language is about. One that names none builds the whole project (`cargo build`,
// `go build ./...`): then a name stands in for it. known is false for a command with a test among its files, which may try something.
func sources(command string) (names []string, known bool) {
	m, starts := compiles.FindStringSubmatch(command), false
	if m == nil {
		m, starts = startsOther.FindStringSubmatch(command), true
	}
	if m == nil || ruleOff("other-languages") {
		return nil, false
	}
	for n, word := range strings.Fields(m[2]) {
		if isSource(word) {
			if testLike.MatchString(filepath.Base(word)) {
				return nil, false
			}
			names = append(names, word)
		} else if starts && n == 0 && testLike.MatchString(word) {
			return nil, false
		}
	}
	if len(names) == 0 {
		ending := ".c"
		for word, of := range map[string]string{"go": ".go", "gofmt": ".go", "rustc": ".rs", "cargo": ".rs", "tsc": ".ts", "npx": ".ts", "ts-node": ".ts", "bun": ".ts",
			"deno": ".ts", "javac": ".java", "kotlinc": ".kt", "swiftc": ".swift", "shellcheck": ".sh"} {
			if slices.Contains(strings.Fields(m[1]), word) {
				ending = of
			}
		}
		names = []string{"main" + ending}
	}
	return names, true
}

// seen are the programs that a check is about, when it proves nothing of what they do. there: it only looks whether they are there and can be read.
func seen(check string) (programs []string, there bool) {
	programs, there, _ = seenHow(check)
	return programs, there
}

// seenHow is seen, and more: some part of the check does more than look whether a file is there or has words in it: it reads the program as
// one, compiles it or starts it.
func seenHow(check string) (programs []string, there, more bool) {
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
		return nil, false, false
	}
	there = true
	add := func(name string) {
		if name = filepath.Clean(name); isSource(name) && !slices.Contains(programs, name) {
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
			more = true
		} else if m := searchesIn.FindStringSubmatch(part); m != nil && isSource(m[1]) {
			add(m[1])
			there = false
		} else if m := startsAlone.FindStringSubmatch(part); m != nil && !testLike.MatchString(filepath.Base(m[1]+m[2])) {
			add(m[1] + m[2])
			there, more = false, true
		} else if names, known := sources(part); known {
			for _, name := range names {
				add(name)
			}
			there, more = there && !startsOther.MatchString(part), true
		} else {
			return nil, false, false
		}
	}
	return programs, there, more
}

// onlySeen: the step made a program, and its check says nothing of what the program does.
func onlySeen(step *task.Step) bool {
	if ruleOff("only-seen") || step.CheckFrom != "user" && step.CheckFrom != "model" {
		return false
	}
	if step.NoTests {
		return true
	}
	programs, there, more := seenHow(step.Check)
	if makesRunnable.MatchString(step.Text) && asksRunnable.MatchString(step.Check) { // "Make tool.sh executable": that is what it does
		return false
	}
	// The rule words-in-source. `untildone plan` writes `grep -qF -- enumerate number.py` when the person has nothing to compare and the program is
	// there already, and says in PLAN.md that nothing is checked but the word. In the TASK.md it was a check of the person, and a number.py with the
	// word in a remark was a SUCCESS. Nobody can tell there who typed it: a look for words in the text of a program, with nothing run, proves as
	// little as the look whether it is there, whoever wrote it. Only in these shapes, `grep WORDS PROGRAM` alone or beside `test -s FILE`, and not
	// when the check came with --check of `run` or `rework`: then it is known that somebody typed it, and what they look for is their decision.
	words := !there && !more && !step.OwnCheck && !step.Added && !step.Typed && !ruleOff("words-in-source")
	return len(programs) > 0 && !slices.ContainsFunc(programs, isTest) && (there || words || step.CheckFrom == "model")
}

// OnlyWords: the check of this step looks for words in the text of a program, and does nothing else with it.
func OnlyWords(step *task.Step) bool {
	programs, there, more := seenHow(step.Check)
	return len(programs) > 0 && !slices.ContainsFunc(programs, isTest) && !there && !more
}

// provenElsewhere: a later step proves something with the program in it. The person who gives a part `test -s part.py` and the whole a real
// check has the part proven by the whole, also when no name says so. An earlier step says nothing of what came after it: what a person missed in
// a finished program was "proven" by the example that it had passed before.
//
// A later step that only looks whether a file is there tests nothing, and so proves no part. `untildone plan` writes `test -s sum.py` and
// `test -s README.md` when the person has no example: the look for the README counted as the test of the whole, and any program was SUCCESS.
func provenElsewhere(state *task.State, step *task.Step) bool {
	if !onlySeen(step) {
		return false
	}
	programs, _ := seen(step.Check)
	return slices.ContainsFunc(state.Steps, func(s *task.Step) bool {
		return testsLater(step, s) && (step.CheckFrom == "user" && !step.Unused || slices.ContainsFunc(programs, func(name string) bool {
			stem := strings.TrimSuffix(filepath.Base(name), filepath.Ext(name))
			return regexp.MustCompile(`(?:^|[^a-zA-Z0-9])` + py.Literal(stem) + `(?:$|[^a-zA-Z0-9])`).MatchString(s.Text + "\n" + s.Check)
		}))
	})
}

// notLoaded is the rule loaded-later. The whole proves a part that the person only looks for, "also when no name says so": with a helper words.py,
// `test -s words.py`, and after it number.py with an example, a words.py that held `garbage = 1` and that number.py never loaded was proven by
// the example, and the run a SUCCESS. The same two steps the other way round were UNPROVEN. Now that all is there, it can be seen, as for the
// parts of a plan (partsApart): a program that no later check which tests something runs or loads is not proven by it.
func (w *Worker) notLoaded() {
	reached := map[*task.Step]map[string]bool{}
	for _, s := range w.state.Steps {
		unused := false
		if programs, _ := seen(s.Check); !ruleOff("loaded-later") && s.CheckFrom == "user" && onlySeen(s) {
			programs = keepIf(programs, func(name string) bool { return w.exists(name) && !isTest(name) })
			later := slices.DeleteFunc(slices.Clone(w.state.Steps), func(l *task.Step) bool { return !testsLater(s, l) })
			// Where nothing is tested later, nothing is said to prove it either.
			unused = len(later) > 0 && slices.ContainsFunc(programs, func(name string) bool {
				return !slices.ContainsFunc(later, func(l *task.Step) bool {
					if _, known := reached[l]; !known {
						reached[l] = w.reachedBy(l)
					}
					return w.exercises(l, reached[l], name)
				})
			})
		}
		if unused != s.Unused {
			s.Unused = unused
			w.log("not_loaded", "step", s.ID, "unused", unused)
		}
	}
}

// testsLater: this step comes after the other one, is done, and its check tests something.
func testsLater(step, later *task.Step) bool {
	if later.ID <= step.ID || later.Status != "done" || later.Check == "" || Unproven(later) || later.CheckFrom != "user" && later.CheckFrom != "model" {
		return false
	}
	_, there := seen(later.Check) // `test -s README.md`, `true`: it is passed by any content
	return !there
}

// Provable: a test can be written for a step that nothing tested. The check of the person stays as it is; they say themselves what proves it.
func Provable(step *task.Step) bool { return step.CheckFrom != "user" }

// Testable: and it names a program of a kind whose tests can be run, as failFirst wants it. For a page or a list of data none is ever written: the
// report offered it, the `rework` asked the model nothing, and the report offered the same again.
func Testable(step *task.Step) bool {
	return Provable(step) && slices.ContainsFunc(fileNames(step.Text), func(name string) bool { return tested(name) && !isTest(name) })
}
