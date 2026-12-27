package worker

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// Which files can change what a check says.
//
// In 4 of 13 runs an 8B model was asked for other versions of a file, and for what is wrong in it, that the failing check never
// opens: the check looked into prices.in, and columns.py was written anew 31 times. What a check opens is known for certain only when it
// does nothing but look into files that it names. As soon as it runs a program, any file may matter: `python3 show.py | grep -q 4`
// names no config.json, and one changed line in config.json was what it needed. So of such a check nothing is said here.

// readers look into the files that they are given, and into nothing else.
var readers = wordSet("grep egrep fgrep test [ cat head tail wc ls diff cmp sort uniq cut tr echo printf true false")

// onlyReads lists the words of a check that is made of readers only: every file that it can look into is one of them, or in a
// folder that is one of them. False when the check does more than that, or is written in a way that is not understood here.
func onlyReads(check string) (words []string, only bool) {
	var command []string // the words of the command that is being read
	var outer [][]string // the commands around a $( ) or a ( )
	word, open := "", false
	only = true
	ends := func() { // of a word
		if open {
			command, words = append(command, word), append(words, word)
		}
		word, open = "", false
	}
	done := func() { // with a command
		ends()
		only = only && readsAlone(command)
		command = nil
	}
	inside := false // between " and "
	for at := 0; at < len(check) && only; at++ {
		switch c := check[at]; {
		case c == '\\', c == '`', c == '$' && !strings.HasPrefix(check[at:], "$("), !inside && strings.IndexByte("*?{}~#", c) >= 0,
			!inside && c == '[' && (word != "" || !strings.HasPrefix(check[at:], "[ ")): // what a pattern or a value stands for is not known here
			return nil, false
		case c == '"':
			inside, open = !inside, true
		case c == '$': // the command in it is read like any other; what it prints is a word that is no name
			end := strings.IndexByte(check[at:], ')')
			if end < 0 || strings.ContainsAny(check[at+2:at+end], "($") {
				return nil, false
			}
			within, reads := onlyReads(check[at+2 : at+end])
			if !reads {
				return nil, false
			}
			words, open = append(words, within...), true
			at += end
		case inside:
			word += string(c)
		case c == '\'':
			end := strings.IndexByte(check[at+1:], '\'')
			if end < 0 {
				return nil, false
			}
			word, open = word+check[at+1:at+1+end], true
			at += end + 1
		case c == ' ', c == '\t', c == '<', c == '>':
			ends()
		case c == '&' && at > 0 && check[at-1] == '>': // 2>&1
		case strings.IndexByte("&|;\n", c) >= 0:
			done()
		case c == '(':
			ends()
			outer, command = append(outer, command), nil
		case c == ')':
			if done(); len(outer) == 0 {
				return nil, false
			}
			command, outer = outer[len(outer)-1], outer[:len(outer)-1]
		default:
			word, open = word+string(c), true
		}
	}
	if done(); !only || inside || len(outer) > 0 {
		return nil, false
	}
	return words, true
}

// readsAlone: this one command only looks into files that it names. No command at all does no harm.
func readsAlone(command []string) bool {
	for len(command) > 0 && command[0] == "!" {
		command = command[1:]
	}
	if len(command) == 0 {
		return true
	}
	rest := command[1:]
	named := slices.ContainsFunc(rest, func(word string) bool { return !strings.HasPrefix(word, "-") })
	switch name := command[0]; {
	case name == "python3" || name == "python": // whether a file can be compiled is in that file alone
		return len(rest) > 2 && rest[0] == "-m" && rest[1] == "py_compile"
	case name == "bash" || name == "sh":
		return len(rest) == 2 && rest[0] == "-n"
	case name == "ls": // without a name: the project folder
		return named
	case readers[name] && strings.HasSuffix(name, "grep"): // -r without a folder: the project folder. Counted out also when there is one
		return !slices.ContainsFunc(rest, func(word string) bool {
			return strings.HasPrefix(word, "--") && word != "--" || strings.HasPrefix(word, "-") && strings.ContainsAny(word, "rRd")
		})
	default: // --files0-from: a list of more files
		return readers[name] && !slices.ContainsFunc(rest, func(word string) bool { return strings.HasPrefix(word, "--files0") })
	}
}

// cannotMatter: whatever is in this file, the check says the same. Only when that is certain.
func (w *Worker) cannotMatter(step *task.Step, name string) bool {
	if ruleOff("right-file") || step.Check == "" || w.misplaced != "" || name == "" {
		return false
	}
	words, only := onlyReads(step.Check)
	last := strings.ToLower(filepath.Base(name))
	if !only || strings.Contains(strings.ToLower(step.LastCheck), last) { // what the check itself speaks of has to do with it
		return false
	}
	path, err := filepath.EvalSymlinks(under(w.space.Root, name))
	if err != nil {
		return false
	}
	it, err := os.Stat(path)
	if err != nil {
		return false
	}
	for _, word := range words {
		if strings.Contains(strings.ToLower(word), last) {
			return false // also in `-f=a.txt`, in another folder, or as the text that is looked for
		}
		named, err := filepath.EvalSymlinks(under(w.space.Root, word))
		if err != nil || word == "" {
			continue
		}
		if info, err := os.Stat(named); err == nil && (os.SameFile(info, it) || strings.HasPrefix(path, strings.TrimSuffix(named, "/")+"/")) {
			return false // another name of the same file, or a folder that it is in
		}
	}
	return true
}

// notThereYet lists the files that the check looks into, and whose absence is what it says now.
func (w *Worker) notThereYet(step *task.Step) []string {
	words, only := onlyReads(step.Check)
	if ruleOff("right-file") || !only {
		return nil
	}
	var out []string
	for _, line := range py.Splitlines(step.LastCheck) {
		said, is := strings.CutSuffix(line, ": No such file or directory")
		if !is {
			continue
		}
		for _, word := range words {
			if (strings.HasSuffix(said, ": "+word) || strings.HasSuffix(said, " '"+word+"'")) && !w.exists(word) && !w.unwritable(word) {
				out = append(out, word)
			}
		}
	}
	return unique(out)
}

// absence says it in words, and what to do about it; "" when no file is missing.
func (w *Worker) absence(step *task.Step) string {
	missing := w.notThereYet(step)
	if len(missing) == 0 {
		return ""
	}
	names := strings.Join(firstOf(missing, 3), ", ")
	if len(missing) == 1 {
		return fmt.Sprintf("The check reads %s. That file is not there. Make it now: run the command that makes it, or write it.", names)
	}
	return fmt.Sprintf("The check reads %s. These files are not there. Make them now: run the command that makes them, or write them.", names)
}

// beside is what the model hears after it wrote a file that the check does not look into; "" for any other file.
func (w *Worker) beside(step *task.Step, name string) string {
	if !w.cannotMatter(step, name) {
		return ""
	}
	next := w.absence(step)
	if next == "" {
		next = "Look in the command of the check for the file that it reads: that one must become right."
	}
	return fmt.Sprintf("The check does not read %s and does not run it: to write %s again cannot make it pass. %s", name, name, next)
}
