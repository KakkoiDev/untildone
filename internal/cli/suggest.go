package cli

import (
	"fmt"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
)

// What to say about a mistake: what was probably meant. It is only said, never done.

// other words that people type for our commands
var synonyms = map[string]map[string]string{
	"top": {"start": "run", "begin": "run", "go": "run", "continue": "run", "resume": "run", "init": "draft", "new": "draft", "plan": "draft",
		"create": "draft", "test": "check", "verify": "check", "validate": "check", "list": "queue", "ls": "queue", "tasks": "queue", "add": "queue add",
		"stop": "queue stop", "remove": "queue remove", "journal": "log", "history": "log", "show": "status", "report": "status", "progress": "status", "version": "--version"},
	"queue": {"list": "", "ls": "", "show": "", "status": "", "log": "", "new": "add", "put": "add", "push": "add", "start": "run", "work": "run",
		"continue": "run", "kill": "stop", "cancel": "stop", "rm": "remove", "delete": "remove", "del": "remove", "drop": "remove"},
}

// noCommand is said when there is no command of this name.
func (c *command) noCommand(name string) string {
	names := []string{}
	for _, s := range c.subs {
		if s.name[0] != '_' {
			names = append(names, s.name)
		}
	}
	text := fmt.Sprintf("there is no command %s. ", py.Repr(name))
	if meant, known := synonyms[c.file][strings.ToLower(name)]; known {
		return text + "Did you mean: " + strings.TrimSpace(c.prog+" "+meant)
	}
	if meant := nearest(name, names); meant != "" {
		return text + "Did you mean: " + c.prog + " " + meant
	}
	if c.file == "top" && (strings.Contains(name, " ") || strings.HasSuffix(name, ".md") || isFile(name)) {
		return text + "To work on a task: untildone run " + py.Quote(name)
	}
	return text + "There are: " + strings.Join(names, ", ")
}

// unknown is the error about what a command could not use. more are options that it knows, too.
func (c *command) unknown(rest []string, more []option) error {
	word := rest[0]
	if len(word) < 2 || word[0] != '-' {
		text := fmt.Sprintf("%s is one word too many", py.Repr(word))
		if c.file == "run" || c.file == "draft" || c.file == "queue-add" {
			text += ". A goal of more than one word needs quotes: " + c.prog + ` "make hello.txt"`
		}
		return c.fail("%s", text)
	}
	name, _, _ := strings.Cut(word, "=")
	names := []string{"--help"}
	for _, o := range append(slices.Clone(c.options), more...) {
		names = append(names, o.name)
	}
	text := "there is no option " + name
	if meant := nearest(name, names); meant != "" {
		text += ". Did you mean: " + meant
	}
	return c.fail("%s", text)
}

// nearest is the name that word was probably meant to be, or "".
func nearest(word string, names []string) string {
	best, least := "", max(1, len(strings.TrimLeft(word, "-"))/3)+1
	for _, name := range names {
		if len(strings.TrimLeft(word, "-")) > 1 && strings.HasPrefix(name, word) {
			return name
		}
		if n := distance(strings.ToLower(word), name); n < least {
			best, least = name, n
		}
	}
	return best
}

// distance counts the letters to add, drop, replace, or exchange with their neighbour.
func distance(a, b string) int {
	rows := make([][]int, len(a)+1)
	for i := range rows {
		rows[i] = make([]int, len(b)+1)
		rows[i][0] = i
		for j := range rows[i] {
			if i == 0 {
				rows[i][j] = j
				continue
			}
			if j == 0 {
				continue
			}
			change := 1
			if a[i-1] == b[j-1] {
				change = 0
			}
			rows[i][j] = min(rows[i-1][j]+1, rows[i][j-1]+1, rows[i-1][j-1]+change)
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				rows[i][j] = min(rows[i][j], rows[i-2][j-2]+1)
			}
		}
	}
	return rows[len(a)][len(b)]
}
