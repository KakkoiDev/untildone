package worker

import (
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
)

// What a made-up case hides in its shape: commands in a script of its own, and a file that the program makes itself.

// Only where a command begins: `return` and `exit` may be words that the program knows.
var notUnfolded = regexp.MustCompile(`(?m)<<|\$0|BASH_SOURCE|(?:^|[;&|({]|\b(?:then|do|else)\b)\s*(?:exit|exec|trap|set)\b`)

// unfolded, the rule case-script: the command of a case is `bash try.sh`, and try.sh came along with the case. Then the lines of the script are the
// commands. As one command that prints seven lines nobody could be asked what each of them must print: of a library that was right, two cases
// expected only what the last search prints, both stood, and the model was sent to repair it. nil: it is no such command, or the script
// would do something else line by line.
func unfolded(words []string, files map[string]string) (commands []string) {
	if len(words) != 2 || words[0] != "bash" && words[0] != "sh" || ruleOff("case-script") {
		return nil
	}
	text, ours := files[strings.TrimPrefix(words[1], "./")]
	if !ours || notUnfolded.MatchString(text) {
		return nil
	}
	held := ""
	for _, line := range strings.Split(text, "\n") {
		if bare := py.Strip(line); held == "" && (bare == "" || strings.HasPrefix(bare, "#")) {
			continue
		}
		held += line
		if strings.HasSuffix(held, "\\") || exec.Command("bash", "-n", "-c", held).Run() != nil {
			held += "\n" // a function, a loop or a text goes on
			continue
		}
		commands, held = append(commands, held), ""
	}
	if held != "" {
		return nil
	}
	return commands
}

// onlyPrinted is a text of several lines that a case only prints (the rule case-script): ["printf", "%s", "lib() {...}\nlib add-member anna\n"],
// with no sign that leads it into a file or a program. That is a file that was forgotten, or the answer that is expected. Taken for what
// the program prints, it sent a model for 32 turns to repair a right library.
func onlyPrinted(words []string) string {
	last := len(words) - 1
	if ruleOff("case-script") || !(last == 1 && words[0] == "echo" || last == 2 && words[0] == "printf" && strings.Contains(words[1], "%s")) {
		return ""
	}
	text := words[last]
	if len(text) > 1 && text[0] == '\'' && strings.IndexByte(text[1:], '\'') == len(text)-2 {
		text = text[1 : len(text)-1]
	}
	if !strings.Contains(py.Strip(text), "\n") {
		return ""
	}
	return text
}

// selfMade, the rule self-made: the program crashes on a case, and the case gave it an empty file, or a text with the name of a database. When it
// works as soon as that file is left out, it makes the file itself, and the case is tried without it: "no such table: books" came from
// `printf ” > db`, which no person would do. A file that the program needs is missed when it is not there, so it stays in the case.
func (w *Worker) selfMade(found *py.Object, start []string, printed, must string, try func(steps []string) (code int, printed string)) *py.Object {
	wrongKind := notItsKind.MatchString(printed)
	if ruleOff("self-made") || !wrongKind && !crashes.MatchString(printed) || crashes.MatchString(must) {
		return nil
	}
	files, _ := found.Get("files").([]any)
	var stay []any
	for _, one := range files {
		f, ok := one.(*py.Object)
		if !ok {
			continue
		}
		name := strings.TrimPrefix(f.String("name"), "./")
		if named := slices.ContainsFunc(w.caseSteps(withFiles(found, nil), start), func(step string) bool { return slices.Contains(caseWords(step), name) }); named &&
			!isProgramName(name) && !w.exists(name) && ( // without it the program would read the one of the project
		py.Strip(f.String("content")) == "" || wrongKind && !regexp.MustCompile(`\.(?:csv|txt|json|md|html|ini|toml|ya?ml|sh)$`).MatchString(name)) {
			continue
		}
		stay = append(stay, one)
	}
	if len(stay) == len(files) {
		return nil
	}
	now := withFiles(found, stay)
	steps := w.caseSteps(now, start)
	if len(steps) == 0 || w.cfg.Over(0) {
		return nil
	}
	if code, printed := try(steps); code != 0 || crashes.MatchString(printed) || notItsKind.MatchString(printed) || missesFile.MatchString(printed) {
		return nil
	}
	return now
}

// besideFolder, the rule case-in-folder: a file that the case makes, and the folder of the project that its commands read instead, with a file of
// that name in it. The case of a model had its own products.csv, and its command was `shop.py data stock`: the program printed what is right for
// data/products.csv, that was held against the answer for the other file, and no repair could help. Nothing of the case was ever tried.
func (w *Worker) besideFolder(found *py.Object) (name, folder string) {
	if ruleOff("case-in-folder") {
		return "", ""
	}
	var made, words []string
	files, _ := found.Get("files").([]any)
	for _, one := range files {
		if f, ok := one.(*py.Object); ok && f.String("name") != "" {
			made = append(made, filepath.Clean(f.String("name")))
		}
	}
	commands, _ := found.Get("commands").([]any)
	for _, one := range commands {
		said := stringsOf(one)
		if line, ok := one.(string); ok {
			said, _ = py.ShlexSplit(line)
		}
		for _, word := range said {
			words = append(words, filepath.Clean(word))
		}
	}
	// a command names the file, or a folder that it is in
	used := func(file string) bool {
		return slices.ContainsFunc(words, func(word string) bool { return word == "." || word == file || strings.HasPrefix(file, word+"/") })
	}
	if slices.ContainsFunc(made, used) {
		return "", ""
	}
	for _, word := range words {
		if !filepath.IsLocal(word) {
			continue
		}
		for _, file := range made {
			if isFile(under(w.space.Root, filepath.Join(word, filepath.Base(file)))) {
				return file, word
			}
		}
	}
	return "", ""
}

// withFiles is the case with these files only.
func withFiles(found *py.Object, files []any) *py.Object {
	now := py.NewObject()
	for _, key := range []string{"case", "files", "commands", "must_print"} {
		if value := found.Get(key); key == "files" {
			now.Set(key, files)
		} else if value != nil {
			now.Set(key, value)
		}
	}
	return now
}

func caseWords(step string) []string {
	words, err := py.ShlexSplit(step)
	if err != nil {
		return strings.Fields(step)
	}
	return words
}
