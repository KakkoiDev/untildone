package worker

import (
	"context"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/KakkoiDev/untildone/internal/py"
)

// Blood is the one language that programs are written in here.
//
// The harness grew up with Python: it knew how a Python program is started, compared with an example, compiled and tested. A file
// in a language it did not know was only "a file": the plan gave it the check `test -s name`, and a 4B model that was asked for
// columns.blood wrote seven lines of pseudo-code and was told "done". So a language is three things that the harness must know, and
// one that the model must be told:
//
//   - how a program in one file is started, and what stands between it and its arguments: `blood run a.blood -- x`
//   - which files are tests, and what runs them: `*_tests.blood`, `blood test`
//   - what proves that it can be read at all: `blood check`, in a package
//   - how it is written. No small model has seen Blood; its own tools print a guide that was made for agents (`blood guide`).
//
// Two rules, each with a switch: runs-blood (the first three) and only-blood (the guide in the briefing, and no program in another
// language is written).
const (
	bloodEnding = ".blood"
	bloodStart  = "blood run"
)

func runsBlood() bool { return !ruleOff("runs-blood") }
func onlyBlood() bool { return !ruleOff("only-blood") }

func isBlood(name string) bool { return strings.HasSuffix(name, bloodEnding) }

// runnerOf is what starts a program in one file, told by its ending; "" when it is none that can be started here.
func runnerOf(name string) string {
	if isBlood(name) {
		if runsBlood() {
			return bloodStart
		}
		return ""
	}
	return runners[filepath.Ext(name)]
}

// beforeArgs stands between a program and its arguments: `blood run` takes what follows for its own until "--".
func beforeArgs(name string) string {
	if isBlood(name) {
		return " -- "
	}
	return " "
}

// isProgramName: a file that is a program, by its ending.
func isProgramName(name string) bool {
	return program.Search(name) != nil || runsBlood() && isBlood(name)
}

// tested: a program of a kind whose tests the harness knows how to run.
func tested(name string) bool {
	return strings.HasSuffix(name, ".py") || runsBlood() && isBlood(name)
}

var bloodTest = py.Compile(`(^|/)[^/]*_tests?\.blood$`)

// inPackage runs a command of Blood where the package of the file is.
func inPackage(name, command string) string {
	if folder := filepath.Dir(name); folder != "." {
		return "(cd " + py.Quote(folder) + " && " + command + ")"
	}
	return command
}

// otherLanguages are the endings of programs that are not written where only Blood is.
var otherLanguages = []string{".py", ".js", ".mjs", ".ts", ".rb", ".pl", ".php", ".lua", ".go", ".rs", ".c", ".cpp", ".java", ".sh"}

// notBlood: a program in another language, that does not exist yet, where only Blood is written. A file that is there already
// belongs to the person, and may be worked on.
func (w *Worker) notBlood(name string) bool {
	return onlyBlood() && w.hasBlood() && slices.Contains(otherLanguages, strings.ToLower(filepath.Ext(name))) && !w.exists(name)
}

func refusedLanguage(rel string) string {
	blood := strings.TrimSuffix(rel, filepath.Ext(rel)) + bloodEnding
	return "error: programs are written in the Blood language here, not in another one. Write " + blood +
		" (it is started with `blood run " + blood + " -- ARGUMENTS`)."
}

// hasBlood: the tools of Blood are on this machine. Asked once.
func (w *Worker) hasBlood() bool {
	if w.blood == nil {
		_, err := exec.LookPath("blood")
		there := err == nil
		w.blood = &there
	}
	return *w.blood
}

// bloodGuide is what the model must read before it writes Blood: what the tools of the language print for agents. The parts of the
// standard library that small programs seldom need are left out, so that it fits a context of 8,000 tokens; the model can ask for
// them with a command.
func (w *Worker) bloodGuide(room int) string {
	if !onlyBlood() || !w.hasBlood() {
		return ""
	}
	if w.guide == "" {
		w.guide = "-"
		short, long := printed("blood", "guide"), printed("blood", "guide", "std")
		if short != "" {
			w.guide = strings.TrimSpace(short + "\n" + trimmed(long))
		}
	}
	if w.guide == "-" {
		return ""
	}
	return "PROGRAMS ARE WRITTEN IN THE BLOOD LANGUAGE ONLY (files end in .blood; no Python, no shell scripts, no JavaScript).\n" +
		"A program in one file is started with `blood run NAME.blood -- ARGUMENTS`. Tests are `test \"name\" { assert ... }` blocks.\n" +
		"Blood is not Python and not Rust. Use only what this guide shows; `blood guide language` and `blood guide traps` print more.\n" +
		"When the compiler rejects a line, it says where and often gives a hint: follow the hint.\n\n" + clipHead(w.guide, room)
}

// trimmed leaves out the blocks of `blood guide std` that small programs seldom need. A block is a line that is not indented and the
// indented lines after it.
func trimmed(guide string) string {
	seldom := []string{"std.bytes.Bytes", "std.json", "std.path", "tests:"}
	var out []string
	skip := false
	for _, line := range strings.Split(guide, "\n") {
		if !strings.HasPrefix(line, " ") {
			skip = slices.ContainsFunc(seldom, func(start string) bool { return strings.HasPrefix(line, start) })
		}
		if !skip && !strings.Contains(line, "OrderedMap") {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}

func printed(name string, args ...string) string {
	limit, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	out, err := exec.CommandContext(limit, name, args...).Output()
	if err != nil {
		return ""
	}
	return string(out)
}

// speaksBlood: the step is about a Blood file, so the guide belongs in its briefing.
func speaksBlood(texts ...string) bool {
	return slices.ContainsFunc(texts, func(text string) bool { return strings.Contains(text, bloodEnding) || strings.Contains(text, "blood ") })
}

// inBlood names a Blood file in the example of the instructions: a small model copies the example, hello.py and all.
func (w *Worker) inBlood(instructions string) string {
	if !onlyBlood() || !w.hasBlood() {
		return instructions
	}
	return strings.Replace(instructions, `"The script is missing.","tool":"write_file","path":"hello.py"`,
		`"The program is missing.","tool":"write_file","path":"hello.blood"`, 1)
}
