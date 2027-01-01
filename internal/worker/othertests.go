package worker

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/task"
)

// The rule other-tests. Only the tests of Python and Blood were known as tests. Where add.test.js of the person was there from the beginning and passed,
// the report said that "the model thought them up itself", and the run was UNPROVEN. `go test ./...` was not even taken as a check: "it says nothing of
// add.go", so the tests of the person were not run at all, and a wrong program was no worse than a right one.

type testTool struct {
	starts  *regexp.Regexp
	endings []string
}

var (
	otherTest  = regexp.MustCompile(`(?:^|/)(?:[^/]*(?:[._-]test|[._-]spec)|[^/]*Tests?|(?:test|spec)(?:[._-][^/]*)?)\.\w+$`)
	testFolder = regexp.MustCompile(`(?:^|/)(?:__tests__|tests?|spec)/`)
	hasTests   = regexp.MustCompile(`\b(?:test|it|describe|suite)\s*\(|#\[(?:\w+::)?test\]`) // in such a folder there are helpers too
	// what starts all tests of a project, and the endings of the files that it finds them in
	testTools = []testTool{
		{regexp.MustCompile(`\bgo\s+test\b`), []string{".go"}},
		{regexp.MustCompile(`\bcargo\s+test\b`), []string{".rs"}},
		{regexp.MustCompile(`\bnode\s+(?:-\S+\s+)*--test\b|\b(?:npm|pnpm|yarn|bun)\s+(?:run\s+)?test\b|\b(?:jest|vitest|mocha)\b`), []string{".js", ".mjs", ".cjs", ".ts", ".jsx", ".tsx", ".mts", ".cts"}},
		{regexp.MustCompile(`\brspec\b`), []string{".rb"}},
		{regexp.MustCompile(`\bphpunit\b`), []string{".php"}},
	}
	byPackage  = regexp.MustCompile(`\b(?:npm|pnpm|yarn|bun)\s`) // what `npm test` starts stands in package.json
	startsTest = regexp.MustCompile(`(?:^|[\s;&|(])(?:node|bash|sh|ruby|perl|php|lua|bun|ts-node|deno\s+run|npx\s+(?:tsx|ts-node))\s+(?:-\S+\s+)*([` + letter + `./-]+\.\w+)`)
)

// testsOfLanguage are the files with tests, in other languages than Python and Blood, that a check starts.
func (w *Worker) testsOfLanguage(check string) (names []string) {
	if ruleOff("other-tests") {
		return nil
	}
	isOne := func(name string) bool {
		if !isSource(name) || !w.exists(name) || otherTest.MatchString(name) || !testFolder.MatchString(name) {
			return isSource(name) && w.exists(name) && otherTest.MatchString(name)
		}
		text, _ := readStrict(under(w.space.Root, name))
		return hasTests.MatchString(text)
	}
	for _, m := range startsTest.FindAllStringSubmatch(check, -1) {
		if name := filepath.Clean(m[1]); isOne(name) {
			names = append(names, name)
		}
	}
	named := keepIf(pathWord.FindAll(check), func(name string) bool { return isOne(filepath.Clean(name)) })
	for _, tool := range testTools {
		if !tool.starts.MatchString(check) {
			continue
		}
		found := named
		if len(named) == 0 {
			for _, path := range w.space.Files() {
				found = append(found, w.space.Rel(path))
			}
		}
		for _, name := range found {
			if name = filepath.Clean(name); isOne(name) && slices.Contains(tool.endings, filepath.Ext(name)) && (filepath.Ext(name) != ".go" || strings.HasSuffix(name, "_test.go")) {
				names = append(names, name)
			}
		}
	}
	return unique(names)
}

// runsItsTests: the check starts all tests of the project, and this file is one, or the person has tests in the language of this program.
func (w *Worker) runsItsTests(name, check string) bool {
	if ruleOff("other-tests") {
		return false
	}
	made := w.madeHere()
	ofPerson := slices.ContainsFunc(w.testsOfLanguage(check), func(test string) bool { return !made(test) })
	return slices.ContainsFunc(testTools, func(tool testTool) bool {
		return tool.starts.MatchString(check) && slices.Contains(tool.endings, filepath.Ext(name)) && (ofPerson || otherTest.MatchString(name))
	})
}

// madeHere says of a file whether this run made or changed it: a step, or a command that made it or wrote it anew: `cat > test_stack.py`.
// A test that the person wrote or changed between two runs came later as well, and is theirs.
func (w *Worker) madeHere() func(name string) bool {
	began := w.space.Began(filepath.Join(w.store.Dir, "original"))
	return func(name string) bool {
		return began != nil && !slices.Contains(w.state.Theirs, filepath.Clean(name)) && (!began.File(name) || !began.Is(name, name)) ||
			slices.ContainsFunc(w.state.Steps, func(s *task.Step) bool { return slices.Contains(s.Creates, name) || slices.Contains(s.Touched, name) })
	}
}
