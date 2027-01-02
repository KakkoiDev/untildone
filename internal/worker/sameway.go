package worker

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
)

// The rule same-way: "expected has what is printed for it: stock.txt for `python3 shop.py data stock`, best-2.txt for `python3 shop.py data best 2`,
// customers.txt and months.txt". A person writes the command out until the way is clear, and names the rest. Nothing was compared with the rest: a
// right program was UNPROVEN, and a wrong one was not repaired.
//
// The way has to be plain: each example of that folder whose command is said is called like the last words of its command, all commands are the
// same before these words, and there are two of them at least. The words of another example have to be a command that the task shows in backticks.

// sameWay gives the examples of the person whose command follows from those that are said: pairs of an answer and its command.
func (w *Worker) sameWay(said [][2]string) (more [][2]string) {
	if ruleOff("same-way") {
		return nil
	}
	var folders []string
	known := map[string]bool{}
	for _, pair := range said {
		if folder := filepath.Dir(pair[0]); folder != "." && !slices.Contains(folders, folder) {
			folders = append(folders, folder)
		}
		known[filepath.Clean(pair[0])] = true
	}
	for _, folder := range folders {
		begins, ending, files := "", "", []string{}
		plain := true
		for _, pair := range said {
			if filepath.Dir(pair[0]) != folder {
				continue
			}
			before := beforeName(pair[1], pair[0])
			if plain = before != "" && (begins == "" || before == begins && filepath.Ext(pair[0]) == ending); !plain {
				break
			}
			begins, ending = before, filepath.Ext(pair[0])
			if !slices.Contains(files, filepath.Clean(pair[0])) {
				files = append(files, filepath.Clean(pair[0]))
			}
		}
		if !plain || len(files) < 2 {
			continue
		}
		inside, _ := os.ReadDir(under(w.space.Root, folder))
		for _, f := range inside {
			name := filepath.Join(folder, f.Name())
			named := regexp.MustCompile(`(?:^|[^\w.-])` + py.Literal(f.Name()) + `(?:[^\w.-]|[.-]?(?:\W|$))`)
			if !f.Type().IsRegular() || filepath.Ext(name) != ending || known[name] || !named.MatchString(w.state.Goal) {
				continue
			}
			if words := w.commandCalled(name); words != nil {
				more = append(more, [2]string{name, begins + " " + quotedWords(words)})
			}
		}
	}
	return more
}

// nameWords are the ways to read the name of an example as the words of a command: "best-2.txt" is `best-2` or `best 2`.
func nameWords(name string) (ways [][]string) {
	stem := strings.TrimSuffix(filepath.Base(name), filepath.Ext(name))
	ways = append(ways, []string{stem})
	for _, between := range []string{"-", "_"} {
		if words := strings.Split(stem, between); len(words) > 1 && !slices.Contains(words, "") {
			ways = append(ways, words)
		}
	}
	return ways
}

// beforeName is what stands in the command before the words that the example is called after, or "".
func beforeName(command, name string) string {
	words, err := py.ShlexSplit(command)
	if err != nil {
		return ""
	}
	for _, way := range nameWords(name) {
		if at := len(words) - len(way); at >= 2 && slices.Equal(words[at:], way) {
			return quotedWords(words[:at])
		}
	}
	return ""
}

// commandCalled reads the name of an example as a command that the task shows, `months` or `best COUNT`, with as many words. Nil when it is none, or
// more than one.
func (w *Worker) commandCalled(name string) (found []string) {
	for _, way := range nameWords(name) {
		if !slices.ContainsFunc(inBackticks.FindAllStringSubmatch(w.state.Goal, -1), func(shown []string) bool {
			words := strings.Fields(shown[1])
			return len(words) == len(way) && words[0] == way[0]
		}) {
			continue
		}
		if found != nil {
			return nil
		}
		found = way
	}
	return found
}

func quotedWords(words []string) string {
	out := make([]string, len(words))
	for n, word := range words {
		out[n] = py.Quote(word)
	}
	return strings.Join(out, " ")
}
