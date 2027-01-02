package worker

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var (
	commandParts = regexp.MustCompile("\\|\\||&&|[;|&\n(`]")
	goesDown     = regexp.MustCompile(`^-[a-zA-Z]*[rR][a-zA-Z]*$|^--(dereference-)?recursive$`)
)

// quotedText is what the shell takes as one word. A command that runs inside double quotes is left as it is.
var quotedText = regexp.MustCompile("'[^']*'|\"[^\"`]*\"")

// plainWords: `grep -rn "run(" / ` has no part that ends at its bracket. It ran for two minutes.
func plainWords(quoted string) string {
	if strings.HasPrefix(quoted, `"`) && strings.Contains(quoted, "$(") {
		return quoted
	}
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune("|&;\n( ", r) {
			return '_'
		}
		return r
	}, quoted)
}

// searchesAbove gives the folder that a command searches with all that is in it, when the project itself is somewhere below that
// folder: `find / -name '*.x'`. That is the whole disk or the whole home of a person. A 40B model that had read the guide of a language
// wanted to see more programs in it; each such search ran into its limit of two minutes, and two of them were half of a run. What
// it finds is not of this task either: files of other projects, and answers. "" for a command that does not, for one that says how
// deep it goes, and for a folder that the task names.
func searchesAbove(command, root, task string) string {
	for _, part := range commandParts.Split(quotedText.ReplaceAllStringFunc(command, plainWords), -1) {
		words := strings.Fields(part)
		if len(words) == 0 {
			continue
		}
		down, places := false, []string{}
		switch rest := words[1:]; filepath.Base(words[0]) {
		case "find":
			down = !strings.Contains(part, "-maxdepth")
			for _, word := range rest {
				if strings.HasPrefix(word, "-") && len(places) > 0 {
					break
				}
				places = append(places, word)
			}
		case "grep", "egrep", "fgrep", "ls":
			for _, word := range rest {
				down = down || goesDown.MatchString(word) && (filepath.Base(words[0]) != "ls" || strings.Contains(word, "R"))
			}
			places = rest
		case "rg", "tree", "du":
			down, places = true, rest
		}
		if !down {
			continue
		}
		for _, word := range places {
			name := strings.Trim(word, `"'`)
			if above(name, root) && (name == "/" || !strings.Contains(task, name)) {
				return name
			}
		}
	}
	return ""
}

// above: the project folder is inside this one.
func above(name, root string) bool {
	switch {
	case name == "~", name == "~/", name == "$HOME", name == "$HOME/", name == "${HOME}":
		return true
	case strings.HasPrefix(name, "/"):
	case name == "..", strings.HasPrefix(name, "../"):
		name = filepath.Join(root, name)
	default:
		return false
	}
	inside, err := filepath.Rel(filepath.Clean(name), root)
	return err == nil && inside != "." && inside != ".." && !strings.HasPrefix(inside, "../")
}

// tooWide is what the model is told instead of the result of such a search, "" for any other command.
func (w *Worker) tooWide(command string) string {
	if ruleOff("search-here") {
		return ""
	}
	place := searchesAbove(command, w.space.Root, w.state.Goal+"\n"+w.asked())
	if place == "" {
		return ""
	}
	told := "REFUSED: this searches all of " + place + ", not the project. It takes minutes, and what is there does not belong to this task. " +
		"All files of the project are in this folder: `find .` lists them."
	if w.onlyBlood() {
		told += " How Blood is written: `blood guide language`, `blood guide std`, `blood guide traps`."
	}
	return told
}

// asked is what all steps say.
func (w *Worker) asked() string {
	texts := []string{}
	for _, step := range w.state.Steps {
		texts = append(texts, step.Text)
	}
	return strings.Join(texts, "\n")
}

// goesElsewhere gives the folder outside of the project that a command goes into before it tries something: `cd /tmp/tmpXYZ && python3
// x.py`. What it tries there is not what is in the project: such a check of "the sorting is wrong" failed because the folder was empty,
// so it was taken, the model copied the project there, and from then on the copy was tried: SUCCESS, whatever became of the program.
// Not one that the command itself has copied the work to, not a folder that the task names, and not a command that names the project
// (`cd /tmp && python3 /home/ann/work/x.py`). "" else.
func goesElsewhere(command, root, task string) string {
	if strings.Contains(command, root) || strings.Contains(command, "OLDPWD") {
		return ""
	}
	brought := []string{} // where the command itself has copied or linked something to
	for _, part := range commandParts.Split(quotedText.ReplaceAllStringFunc(command, plainWords), -1) {
		words := strings.Fields(part)
		for len(words) > 0 && slices.Contains([]string{"{", "then", "do", "else", "!"}, words[0]) {
			words = words[1:]
		}
		if len(words) < 2 {
			continue
		}
		last := strings.TrimRight(strings.Trim(words[len(words)-1], `"'`), "/")
		switch words[0] {
		case "cp", "ln", "rsync":
			brought = append(brought, last)
		case "cd", "pushd":
			name := strings.Trim(words[1], `"'`)
			if name == "--" && len(words) > 2 {
				name = strings.Trim(words[2], `"'`)
			}
			path, home := name, os.Getenv("HOME")
			for _, short := range []string{"~", "$HOME", "${HOME}"} {
				if path == short || strings.HasPrefix(path, short+"/") {
					path = home + strings.TrimPrefix(path, short)
				}
			}
			switch {
			case path == ".." || strings.HasPrefix(path, "../"):
				path = filepath.Join(root, path)
			case !filepath.IsAbs(path): // a folder of the project, or one that only the shell knows: `cd "$d"`
				continue
			}
			inside, err := filepath.Rel(root, filepath.Clean(path))
			if err == nil && inside != ".." && !strings.HasPrefix(inside, "../") || slices.Contains(brought, strings.TrimRight(name, "/")) ||
				name != "/" && strings.Contains(task, strings.TrimRight(name, "/")) {
				continue
			}
			return name
		}
	}
	return ""
}
