package worker

import (
	"regexp"
	"strings"
)

// The rule no-tests-ran. `go test ./...`, `node --test` and `cargo test` end with 0 when there is not one test. A program that took one number from the
// other instead of adding them was a SUCCESS with each of them. pytest fails then, and so does unittest from Python 3.12 on; with the one of a Mac (3.9)
// it was a SUCCESS too.

var (
	startsTests = regexp.MustCompile(`^(?:\w+=\S*\s+)*(?:go\s+test|cargo\s+test|node\s+(?:-\S+\s+)*--test|(?:npm|pnpm|yarn|bun)\s+(?:run\s+)?test|python3?\s+-m\s+unittest)\b`)
	onlyGoes    = regexp.MustCompile(`^(?:cd|pushd)\s+\S+$`)
	noTest      = regexp.MustCompile(`\[no test files\]|\[no tests to run\]|^(?:#|ℹ) tests 0$|^running 0 tests$|^Ran 0 tests in `)
	someTest    = regexp.MustCompile(`^ok\s+\S|^(?:#|ℹ) tests [1-9]|^running [1-9]\d* tests?$|^Ran [1-9]\d* tests? in `)
)

// noTestsRan: a check that passed does nothing but start tests, or look whether something is there, and what it printed says that there were none.
func noTestsRan(check, output string) bool {
	if ruleOff("no-tests-ran") {
		return false
	}
	runs := false
	for _, part := range joins.Split(toNowhere.ReplaceAllString(check, ""), -1) {
		if part = strings.Trim(part, " \t(){}"); startsTests.MatchString(part) {
			runs = true
		} else if _, there := seen(part); !there && !onlyGoes.MatchString(part) {
			return false // this may try something
		}
	}
	none := false
	for _, line := range strings.Split(output, "\n") {
		if line = strings.TrimRight(line, " \t\r"); noTest.MatchString(line) {
			none = true
		} else if someTest.MatchString(line) {
			return false
		}
	}
	return runs && none
}
