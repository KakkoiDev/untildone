package worker

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// Blood is a language that no model has seen, and the harness must bring what it needs for it.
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
// language is written, where the person asks for Blood).
const (
	bloodEnding = ".blood"
	bloodStart  = "blood run"
)

func runsBlood() bool { return !ruleOff("runs-blood") }

// onlyBlood: programs are written in Blood and in nothing else. That is so where the person asks for Blood; the tools of the language on
// the machine are not enough. Of 50 small apps a 40B model finished 28 in Blood and 47 to 49 in Python, in the same harness, so Python is
// written when the task names no language (the rule python-first).
func (w *Worker) onlyBlood() bool {
	return !ruleOff("only-blood") && w.hasBlood() && (ruleOff("python-first") || w.wantsBlood())
}

var (
	namesBlood    = regexp.MustCompile("\\.blood\\b|`blood (?:run|test|check|build)\\b|(?i:\\bblood (?:programming )?language\\b)|\\b(?:[Ii]n|[Ww]ith|[Uu]sing) Blood\\b")
	runsBloodTool = regexp.MustCompile(`\bblood (?:run|test|check|build)\b`) // in a check; in a text a blood test is one of a doctor
	namesLanguage = regexp.MustCompile(`(?i)\.(?:py|sh|bash|js|mjs|ts|tsx|jsx|rb|go|pl|php|lua|rs|c|cc|cpp|h|java|kt|swift|cs|sql|html?|css|blood)\b|` +
		`\b(?:python3?|bash|shell|javascript|typescript|node(?:js|\.js)?|ruby|golang|perl|php|lua|rust|java|kotlin|swift|sql|html|css|c\+\+|c#|blood (?:programming )?language|in blood)\b`)
)

// wantsBlood: the task or a step speaks of the Blood language, or the project has a program in it. "blood pressure" is no language.
func (w *Worker) wantsBlood() bool {
	if namesBlood.MatchString(w.state.Goal) || slices.ContainsFunc(w.state.Steps, func(s *task.Step) bool { return namesBlood.MatchString(s.Text) || runsBloodTool.MatchString(s.Check) }) {
		return true
	}
	return slices.ContainsFunc(w.space.FilesN(300), isBlood)
}

// inWhatLanguage is said when a plan is made for a task that names no language, in a project without a program.
func (w *Worker) inWhatLanguage() string {
	if ruleOff("python-first") || namesLanguage.MatchString(w.state.Goal) || slices.ContainsFunc(w.space.FilesN(300), isProgramName) {
		return ""
	}
	return "If a program is needed, it is written in Python, with only its standard library.\n\n"
}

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
	return w.onlyBlood() && slices.Contains(otherLanguages, strings.ToLower(filepath.Ext(name))) && !w.exists(name)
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
	if !w.onlyBlood() {
		return ""
	}
	if w.guide == "" {
		w.guide = "-"
		short, long := printed("blood", "guide"), printed("blood", "guide", "std")
		if short != "" {
			w.guide = strings.TrimSpace(short + "\n" + trimmed(long))
		}
		if short != "" && !ruleOff("shown-program") && exampleRuns() {
			w.guide = strings.TrimSpace(shownProgram + strings.TrimSpace(laws(short)) + "\n" + trimmed(long))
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

// The rule shown-program. A small model writes what it has seen written. The guide of Blood begins with a package of two files,
// a struct, an enum and a test: a 4B model put the names of those files into the first lines of its own program, and wrote the
// rest as Rust, with the frame of Blood around it. Shown one whole program of the kind it has to write (arguments, a file or the
// standard input, lines and words, two lists, loops, a text that is built up, the exit code), its drafts began with the right
// frame and built their lists and their output as Blood does; the package was no longer copied.
//
// So the program stands first, and of the guide's overview only the laws follow: its package is left out, and its skeleton of
// a command-line program is what the example is. The program is run once before it is shown: a compiler that no longer takes
// it shows the guide as before.
const bloodExample = `// wordfreq.blood: counts the words of a text and prints the most frequent first.
// Run: blood run wordfreq.blood -- FILE      or: blood run wordfreq.blood < FILE
pub fn main() -> u8 fails { std.sys.IoError, std.Malformed } {
    provide { std.sys.Host } {
        let args = std.os.args()
        let text = ""
        if args.len() > 0 {
            text = std.sys.Fs.read_text(args[0])?
        } else {
            text = std.sys.Stdio.read_all_bytes(std.u64.MAX)?.to_str()?
        }
        let words: Vec<str> = []
        let counts: Vec<u64> = []
        for line in text.lines() {
            for part in line.split(" ") {
                let word = part.trim()
                if word.is_empty() { continue }
                let found = false
                let i: u64 = 0
                while i < words.len() {
                    if words[i] == word { counts[i] = counts[i] + 1; found = true }
                    i = i + 1
                }
                if !found { words.push(word.clone()); counts.push(1) }
            }
        }
        if words.len() == 0 {
            std.sys.Stdio.eprintln("no words")
            return 1
        }
        let out = ""
        let left = words.len()
        while left > 0 {
            let best: u64 = 0
            let i: u64 = 1
            while i < words.len() {
                if counts[i] > counts[best] { best = i }
                i = i + 1
            }
            if counts[best] > 0 { out.push("${words[best]} ${counts[best]}\n") }
            counts[best] = 0
            left = left - 1
        }
        std.sys.Stdio.write_out(out)?
        0
    }
}
`

const shownProgram = "A COMPLETE PROGRAM IN BLOOD, for how the language is written (it is not your task):\n```blood\n" + bloodExample + "```\n\n"

// exampleRuns: the compiler that is installed takes the example, and it does what it says.
func exampleRuns() bool {
	folder, err := os.MkdirTemp("", "untildone-blood-")
	if err != nil {
		return false
	}
	defer os.RemoveAll(folder)
	if os.WriteFile(filepath.Join(folder, "wordfreq.blood"), []byte(bloodExample), 0o666) != nil {
		return false
	}
	limit, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	run := exec.CommandContext(limit, "blood", "run", "wordfreq.blood")
	run.Dir, run.Stdin = folder, strings.NewReader("a b a\n")
	out, err := run.Output()
	return err == nil && string(out) == "a 2\nb 1\n"
}

// laws is the overview of the guide from its laws on, without the lines that only list commands and libraries.
func laws(overview string) string {
	_, rest, found := strings.Cut(overview, "\n5 core laws:")
	if !found {
		return overview
	}
	var out []string
	for _, line := range strings.Split("5 core laws:"+rest, "\n") {
		if !slices.ContainsFunc([]string{"CLI:", "Run:", "Stdlib:", "Verbs"}, func(start string) bool { return strings.HasPrefix(line, start) }) {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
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
	if !w.onlyBlood() {
		return instructions
	}
	return strings.Replace(instructions, `"The script is missing.","tool":"write_file","path":"hello.py"`,
		`"The program is missing.","tool":"write_file","path":"hello.blood"`, 1)
}

// checkExamples are the commands that the model is shown when it is asked for one that proves a step. Models copy them: for programs
// in Blood, which has no `def`, a 40B model looked for `def` in 5 of 15 replies, in four tasks of six, and a check like that can
// never pass. With examples in Blood it did so in none of 15 (the rule blood-checks).
func (w *Worker) checkExamples(step *task.Step) string {
	if !ruleOff("blood-checks") && strings.Contains(w.state.Goal+"\n"+step.Text, bloodEnding) {
		return "`blood run -- in.txt | grep -qi hello`, `blood test`, `test ! -e old.txt`."
	}
	return "`grep -q 'def add' calc.py`, `python3 hello.py | grep -qi hello`, `test ! -e old.txt`."
}
