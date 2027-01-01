package worker

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// The rules that need no model and no state: text in, decision out. What a step says about files is in steprules.go.

var (
	notThere  = py.Compile(`(! *-|! *test +-|! *\[ +-)[efsd]\b`) // a check for something that must be gone
	blockHead = py.Compile("^\\s*```\\w*\n")
	unsteady  = py.Compile(`\d{1,2}:\d{2}(:\d{2})?|\d+(\.\d+)?\s?(ms|s|seconds)\b|0x[0-9a-f]+|\d{6,}|\btmp[a-z0-9_]{8}\b|\btmp\.\w{6,}`)

	checkGone  = py.Compile(`(?:! *test +-|(?:test|\[) +! +-|! *\[ +-)[efsdr]\s+(\S+)|! *(?:ls|cat|stat) +(\S+)`)
	errorLine  = py.Compile(`^\s*(E\s+)?[\w.]*(Error|Exception)\b|^It ended with exit code|\berror:|\brejected \w+:|^\s*hint:`)
	special    = py.Compile(`[\[\\*^$|]`)
	intoGrep   = py.Compile(`\|\s*grep\b`)
	commandEnd = py.Compile(`&&|\|\||;`)
	cannotRun  = py.Compile(`bash: -c: |command not found|unexpected EOF|invalid option|usage:`, py.I)
	shellSays  = py.Compile(`(?<![^\n])(?:bash: -c: |bash: line \d+: \S+: command not found)`)
)

func digest(parts ...any) string {
	texts := make([]string, len(parts))
	for n, part := range parts {
		texts[n] = fmt.Sprint(part)
	}
	sum := sha256.Sum256([]byte(strings.Join(texts, "\x00")))
	return hex.EncodeToString(sum[:])[:16]
}

// bare is the text without the line that opens a code block.
func bare(text string) string { return py.Lstrip(blockHead.Sub("", text)) }

// steady makes times, durations, addresses and long numbers equal: they do not make an output new; counts do.
func steady(text string) string { return unsteady.Sub("#", text) }

// contains gives the command that proves a file is there, holds these words and, for Python, can be compiled. The words come
// from the model: anything that is not a list of words counts as none.
func contains(name string, words any) string {
	var parts []string
	list, _ := words.([]any)
	if name == "" || strings.HasPrefix(name, "-") {
		return ""
	}
	for _, one := range list {
		word, ok := one.(string)
		if !ok || strings.Contains(word, "\n") {
			continue
		}
		if word = strings.Trim(word, " '\"`,;:."); py.Len(word) < 2 || word == name && isProgramName(name) { // that a program contains its own name proves nothing
			continue
		}
		if part := "grep -qiF -- " + py.Quote(word) + " " + py.Quote(name); !slices.Contains(parts, part) {
			parts = append(parts, part)
		}
	}
	if len(parts) == 0 {
		return ""
	}
	if strings.HasSuffix(name, ".py") {
		parts = append(parts, "python3 -m py_compile "+py.Quote(name))
	}
	return strings.Join(parts, " && ")
}

// wantsGone lists the existing files that this check wants to disappear.
func wantsGone(check, root string) []string {
	var out []string
	for _, m := range checkGone.FindIter(check) {
		name := m.Group(1)
		if name == "" {
			name = m.Group(2)
		}
		if name = strings.Trim(name, "'\"`;)]"); name != "" && exists(under(root, name)) {
			out = append(out, name)
		}
	}
	return out
}

// plainly says the last `test` or `grep` of a shell trace in words: small models misread `test '!' -e x`, and a silent grep.
//
// Also what that says about the next action: Gone must be removed, or File lacks Text.
func plainly(trace, root string) (string, task.Aim) {
	last := ""
	if py.Strip(trace) != "" {
		rows := py.Splitlines(trace)
		last = rows[len(rows)-1]
	}
	words, _ := py.ShlexSplit(strings.TrimLeft(last, "+ "))
	if len(words) > 0 && words[0] == "grep" {
		var names []string
		flags := ""
		for _, word := range words[1:] {
			if strings.HasPrefix(word, "-") {
				flags += word
			} else {
				names = append(names, word)
			}
		}
		if len(names) == 2 && special.Search(names[0]) == nil && !strings.ContainsAny(flags, "vcL") && isFile(under(root, names[1])) {
			text, _ := py.ReadText(under(root, names[1]))
			word := names[0]
			if strings.Contains(flags, "i") {
				text, word = py.Lower(text), py.Lower(word)
			}
			if strings.Contains(text, word) { // the trace of `! grep -q x a.txt` does not show the `!`
				if strings.ContainsAny(flags, "xw") {
					return "", task.Aim{}
				}
				return fmt.Sprintf("\nIn words: the file %s must NOT contain the text \"%s\". Now it does: take it out.", names[1], names[0]), task.Aim{}
			}
			return fmt.Sprintf("\nIn words: the file %s must contain the text \"%s\". Now it does not.", names[1], names[0]), task.Aim{File: names[1], Text: names[0]}
		}
	}
	if len(words) > 0 && words[0] == "[" { // bash shows it as '[' -f x ']'
		words = append([]string{"test"}, words[1:max(1, len(words)-1)]...)
	}
	not := len(words) > 1 && words[1] == "!"
	if not {
		words = slices.Delete(words, 1, 2)
	}
	if len(words) != 3 || words[0] != "test" || !slices.Contains([]string{"-e", "-f", "-s", "-d"}, words[1]) {
		return "", task.Aim{}
	}
	name := words[2]
	info, err := os.Stat(under(root, name))
	now, aim := "exists", task.Aim{}
	switch {
	case err != nil:
		now = "does not exist"
	case info.IsDir():
		now = "exists, but it is a FOLDER"
	case info.Size() == 0:
		now = "exists, but it is EMPTY"
	}
	no := ""
	if not {
		no, now = "NOT ", strings.ReplaceAll(now, ", but it is", " and is")
		if err == nil {
			aim.Gone = name
		}
	}
	must := map[string]string{"e": "exist", "f": "exist as a file", "s": "exist as a file with content", "d": "exist as a folder"}[words[1][1:]]
	return fmt.Sprintf("\nIn words: %s must %s%s. Now it %s.", name, no, must, now), aim
}

// searched lists the commands whose output a check pipes into grep: their real output explains a silent failure best.
func searched(check string) []string {
	var out []string
	for _, pipe := range intoGrep.FindIter(check) {
		before := check[:pipe.Start(0)]
		starts := []int{0}
		for _, m := range commandEnd.FindIter(before) {
			starts = append(starts, m.End(0))
		}
		for _, start := range slices.Backward(starts) {
			command := strings.Trim(before[start:], " !")
			if !ruleOff("whole-commands") {
				command = strings.Trim(shellWord.Sub("", command), " !")
				if inner := strings.TrimLeft(command, "({ "); inner != command && !isCommand(command) && isCommand(inner) {
					command = inner // `( ./a | grep x )`: the bracket closes behind the grep
				}
			}
			words, err := py.ShlexSplit(command) // an error: cut inside a quoted string, so take a longer piece
			if err == nil && len(words) > 0 && (ruleOff("whole-commands") || isCommand(command)) {
				if !slices.Contains(out, command) {
					out = append(out, command)
				}
				break
			}
		}
	}
	return out
}

// The rule whole-commands. `{ blood run a.blood || true; } | grep …` cut at its last `;` leaves `}`. That was run, and a model that had not
// written a line yet was told, as the reason why its program is wrong: syntax error near unexpected token `}'.
var shellWord = py.Compile(`^(?:\s*(?:then|else|elif|do|if|while|until|!)\s+)+`)

// isCommand asks bash whether it can read this; -n: nothing is run.
func isCommand(text string) bool {
	return exec.Command("bash", "-n", "-c", text).Run() == nil
}

// ---- paths as Python's pathlib sees them ----

// pathParts are the parts of a name, without empty ones and ".", with a leading "/" for an absolute one.
func pathParts(name string) []string {
	var out []string
	if strings.HasPrefix(name, "/") {
		out = append(out, "/")
	}
	for part := range strings.SplitSeq(name, "/") {
		if part != "" && part != "." {
			out = append(out, part)
		}
	}
	return out
}

func pathText(name string) string {
	parts := pathParts(name)
	if len(parts) == 0 {
		return "."
	}
	if parts[0] == "/" {
		return "/" + strings.Join(parts[1:], "/")
	}
	return strings.Join(parts, "/")
}

// suffix is the ending of a file name with its dot, "" for .bashrc and for "a.".
func suffix(name string) string {
	if at := strings.LastIndexByte(name, '.'); at > 0 && at < len(name)-1 {
		return name[at:]
	}
	return ""
}

func under(root, name string) string {
	if strings.HasPrefix(name, "/") {
		return name
	}
	return strings.TrimSuffix(root, "/") + "/" + name // as it is: a/../b needs a folder a
}

func exists(path string) bool { _, err := os.Stat(path); return err == nil }

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func unique(names []string) []string {
	var out []string
	for _, name := range names {
		if !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out
}
