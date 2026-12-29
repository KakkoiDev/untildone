package worker

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
)

// The rule where-it-stopped. A Blood program that ends with a failure says which one, and not where: `blood failure: std.sys.IoError`
// is all. A 40B model had listed a folder and read each entry as text; the entry that was a folder ended the program. Asked which
// line was wrong it said line 1, and two of three runs were spent on changes elsewhere.
//
// So the check runs once more on a copy of the project, where a `dbg` with its place stands before each statement that can fail.
// The last one that was printed before the failure is the place. When the copy cannot be compiled, or prints no place, nothing is said.

var (
	failsBare  = regexp.MustCompile(`^blood failure: [\w.]+$`)
	failsTest  = regexp.MustCompile(`blood failure: test (.+) returned error ([\w.]+)`)
	placeMark  = regexp.MustCompile(`@at ([\w./-]+):(\d+)$`)
	canFail    = regexp.MustCompile(`\?|\bfail `)
	noSentence = regexp.MustCompile(`^(?:pub|fn|test|namespace|use|struct|enum|impl|trait|const|type|else|catch|//|@|[^A-Za-z_])|^\w+: `)
	unended    = regexp.MustCompile(`[,(\[=+\-*/|&.<>]$`)
)

type stop struct {
	test, file string
	line       int
}

// saysOnlyWhat: the output ends with a failure that names no place, or a test ended with one.
func saysOnlyWhat(output string) bool {
	lines := py.Splitlines(py.Strip(output))
	return len(lines) > 0 && (failsBare.MatchString(lines[len(lines)-1]) || slices.ContainsFunc(lines, failsTest.MatchString))
}

// marked is a program with a `dbg` of its place before each statement that can fail, on the same line.
func marked(name, text string) string {
	lines, before := strings.Split(text, "\n"), "{"
	for n, line := range lines {
		code := py.Strip(line)
		if code == "" || strings.HasPrefix(code, "//") {
			continue
		}
		at := canFail.FindStringIndex(code)
		arm := strings.Index(code, "=>")
		if at != nil && (arm < 0 || arm > at[0]) && !noSentence.MatchString(code) && !unended.MatchString(before) {
			lines[n] = line[:strings.Index(line, code)] + fmt.Sprintf(`dbg("@at %s:%d"); `, name, n+1) + code
		}
		before = code
	}
	return strings.Join(lines, "\n")
}

// stopsIn reads the places where the marked copy failed: of each test, or else of the program that ran last.
func stopsIn(output string) (stops []stop) {
	var last, end *stop
	for _, line := range py.Splitlines(output) {
		if m := placeMark.FindStringSubmatch(line); m != nil {
			number, _ := strconv.Atoi(m[2])
			last = &stop{file: m[1], line: number}
		} else if m := failsTest.FindStringSubmatch(line); m != nil {
			if last != nil {
				stops = append(stops, stop{m[1], last.file, last.line})
			}
			last = nil
		} else if failsBare.MatchString(line) {
			end, last = last, nil
		}
	}
	if len(stops) == 0 && end != nil {
		stops = append(stops, *end)
	}
	return firstOf(stops, 3)
}

func (w *Worker) whereItStopped(check, output string) string {
	if ruleOff("where-it-stopped") || !saysOnlyWhat(output) || w.recheckCost > 5 ||
		strings.Contains(check, "..") || w.space.Leads(check) || slices.ContainsFunc(os.Environ(), w.leads) { // it would work on the real files
		return ""
	}
	folder := filepath.Join(w.store.Dir, "where") // the same each time: the compiler keeps a cache for each folder
	defer os.RemoveAll(folder)
	twin, err := w.space.Twin(folder)
	if err != nil {
		return ""
	}
	for _, path := range twin.Files() {
		if name := twin.Rel(path); isBlood(name) && !isTest(name) {
			if text, good := readStrict(path); good && os.WriteFile(path, []byte(marked(name, text)), 0o666) != nil {
				return ""
			}
		}
	}
	_, printed := twin.Prove(check, min(20, w.cfg.CheckTimeout), true)
	said := ""
	for _, at := range stopsIn(printed) {
		text, good := readStrict(filepath.Join(w.space.Root, at.file))
		lines := strings.Split(text, "\n")
		if !good || at.line > len(lines) {
			continue
		}
		who := "The program"
		if at.test != "" {
			who = "The test " + at.test
		}
		said += fmt.Sprintf("\n%s ended with this failure at line %d of %s: `%s`", who, at.line, at.file, clipHead(py.Strip(lines[at.line-1]), 200))
	}
	return said
}
