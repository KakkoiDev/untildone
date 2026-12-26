package worker

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// The rules that need no model and no state: text in, decision out. The patterns are those of the Python version, letter by letter.

const file = `[\w-]+(?:[./][\w-]+)*\.[A-Za-z]\w{0,7}\b`

var (
	notThere  = py.Compile(`(! *-|! *test +-|! *\[ +-)[efsd]\b`) // a check for something that must be gone
	fileName  = py.Compile(file)
	blockHead = py.Compile("^\\s*```\\w*\n")
	unsteady  = py.Compile(`\d{1,2}:\d{2}(:\d{2})?|\d+(\.\d+)?\s?(ms|s|seconds)\b|0x[0-9a-f]+|\d{6,}`)

	goVerb    = py.Compile(`\b(delet\w*|remov\w*|eras\w*|purg\w*|mov(e|es|ing)|renam\w*|clean\w*|clear\w*|tidy\w*|sort\w*|get rid)\b`, py.I)
	placeOf   = py.Compile(`\b(?:from|in|into|inside|of|to)\s+(?:the\s+)?(?:files?\s+)?`+file+`(?:\s*(?:,|and|,\s*and)\s*`+file+`)*`, py.I)
	fileOrExt = py.Compile(file + `|(?<!\w)\.\w+`)
	plainWord = py.Compile(`[\w-]+`)

	deleteVerb  = py.Compile(`\b(?:delet|remov|eras)(?:e|es|ing)\s+(?:the\s+)?`, py.I)
	denied      = py.Compile(`(?:\bnot|n't|\bnever|\bwithout)\s+(?:\w+\s+)?$`, py.I)
	deleteThing = py.Compile(`(?:old\s+|empty\s+)?(?:files?\s+)?(`+file+`(?:\s*(?:,\s*and|,|and)\s*`+file+`)*)|(?:empty\s+)?(?:folder|directory)\s+([\w-][\w/-]*)`, py.I)
	outOf       = py.Compile(`\s+(?:from|in|out of)\b`, py.I)

	checkGone  = py.Compile(`(?:! *test +-|(?:test|\[) +! +-|! *\[ +-)[efsdr]\s+(\S+)|! *(?:ls|cat|stat) +(\S+)`)
	special    = py.Compile(`[\[\\*^$|]`)
	traceTest  = py.Compile(`\+ (?:test|\[) ('!' |! )?-([efsd]) (\S+)(?: \])?`)
	intoGrep   = py.Compile(`\|\s*grep\b`)
	commandEnd = py.Compile(`&&|\|\||;`)
	cannotRun  = py.Compile(`bash: -c: .*|.*(command not found|unexpected EOF|invalid option|usage:).*`, py.I)
)

var noName = map[string]bool{"for": true, "with": true, "in": true, "and": true, "that": true, "of": true, "where": true, "to": true, "from": true, "which": true, "the": true, "a": true,
	"an": true, "next": true, "structure": true, "called": true, "named": true, "if": true, "or": true, "on": true, "at": true}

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
		if word = strings.Trim(word, " '\"`,;:."); py.Len(word) < 2 {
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

// mayGo tells whether the step itself asks for this file to disappear. "Delete old.txt" and "Move the .jpg files" do; "Remove the
// function x from main.py" and "Rename get_px in shop.py and main.py" do not.
func mayGo(text, name string) bool {
	if goVerb.Search(text) == nil {
		return false
	}
	kept := placeOf.Sub(" ", text)
	parts := pathParts(name)
	path, last := py.Lower(pathText(name)), ""
	if len(parts) > 0 && parts[len(parts)-1] != "/" {
		last = parts[len(parts)-1]
	}
	for _, named := range fileName.FindAll(kept) { // whole names: "Move old/final.txt to final.txt" says nothing against final.txt
		if named = py.Lower(named); named == path || named == py.Lower(last) {
			return true
		}
	}
	ending := suffix(last)
	if ending != "" && py.Compile(`(?<!\w)`+py.Escape(ending)+`\b`, py.I).Search(kept) != nil {
		return true
	}
	folders := map[string]bool{}
	for _, part := range parts[:max(0, len(parts)-1)] {
		folders[py.Lower(part)] = true
	}
	if ending == "" {
		folders[py.Lower(last)] = true
	}
	for _, word := range plainWord.FindAll(py.Lower(kept)) {
		if folders[word] {
			return fileOrExt.Search(kept) == nil
		}
	}
	return false
}

// toDelete lists what the step says to delete, in so many words: "Delete a.tmp and b.tmp", "remove the folder old". Only the thing
// right after the verb: "Remove the debug line from app.ini", "Remove a.txt from list.md" and "Never delete a.txt" name nothing.
func toDelete(text string) []string {
	var names []string
	for _, verb := range deleteVerb.FindIter(text) {
		if denied.Search(text[:verb.Start(0)]) != nil {
			continue
		}
		rest := text[verb.End(0):]
		thing := deleteThing.Match(rest)
		if thing == nil || outOf.Match(rest[thing.End(0):]) != nil {
			continue
		}
		if thing.Has(1) {
			names = append(names, fileName.FindAll(thing.Group(1))...)
		} else if name := strings.TrimRight(thing.Group(2), "/"); !noName[py.Lower(name)] {
			names = append(names, name)
		}
	}
	return names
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
		if len(names) == 2 && special.Search(names[0]) == nil && !strings.ContainsAny(flags, "vc") && isFile(under(root, names[1])) {
			return fmt.Sprintf("\nIn words: the file %s must contain the text \"%s\". Now it does not.", names[1], names[0]), task.Aim{File: names[1], Text: names[0]}
		}
	}
	found := traceTest.Fullmatch(last)
	if found == nil {
		return "", task.Aim{}
	}
	not, name := found.Has(1), found.Group(3)
	plain := strings.Trim(name, "'")
	info, err := os.Stat(under(root, plain))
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
			aim.Gone = plain
		}
	}
	must := map[string]string{"e": "exist", "f": "exist as a file", "s": "exist as a file with content", "d": "exist as a folder"}[found.Group(2)]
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
			words, err := py.ShlexSplit(command) // an error: cut inside a quoted string, so take a longer piece
			if err == nil && len(words) > 0 && !slices.Contains(out, command) {
				out = append(out, command)
				break
			}
		}
	}
	return out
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
