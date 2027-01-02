package cli

import (
	"fmt"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/meant"
	"github.com/KakkoiDev/untildone/internal/py"
)

// What to say about a mistake: what was probably meant. It is only said, never done.

// other words that people type for our commands
var synonyms = map[string]map[string]string{
	"top": {"start": "run", "begin": "run", "go": "run", "continue": "run", "resume": "run", "fix": "rework", "repair": "rework", "retry": "rework", "redo": "rework", "accept": "queue rework", "init": "draft", "new": "plan", "think": "plan",
		"create": "draft", "test": "check", "verify": "check", "validate": "check", "list": "queue", "ls": "queue", "tasks": "queue", "add": "queue add",
		"stop": "queue stop", "pause": "queue stop", "remove": "queue remove", "journal": "log", "history": "log", "show": "status", "report": "status", "progress": "status", "version": "--version",
		"benchmark": "bench", "measure": "bench", "compare": "bench compare", "tui": "ui", "gui": "ui", "screen": "ui", "open": "ui"},
	"queue": {"retry": "rework", "redo": "rework", "again": "rework", "repair": "rework", "fix": "rework", "reopen": "rework", "accept": "rework", "list": "", "ls": "", "show": "", "status": "", "log": "", "new": "add", "put": "add", "push": "add", "start": "run", "work": "run",
		"continue": "run", "resume": "run", "pause": "stop", "kill": "stop", "cancel": "stop", "rm": "remove", "delete": "remove", "del": "remove", "drop": "remove",
		"mv": "move", "reorder": "move", "order": "move", "sort": "move", "up": "move", "down": "move", "first": "move", "last": "move"},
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
	if ours, known := synonyms[c.file][strings.ToLower(name)]; known {
		return text + "Did you mean: " + strings.TrimSpace(c.prog+" "+ours)
	}
	if near := meant.For(name, names); near != "" {
		return text + "Did you mean: " + c.prog + " " + near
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
		if c.file == "rework" {
			text += `. What is wrong needs quotes: untildone rework "the seconds are missing"`
		}
		if c.file == "queue-rework" {
			text += `. What is wrong needs quotes: untildone queue rework 3 "the seconds are missing"`
		}
		if c.file == "log" { // status takes its folder as a word, log does not
			text += ". The folder is given with --dir: untildone log --dir " + py.Quote(word)
		}
		if c.file == "plan" {
			text += `. A problem of more than one word needs quotes: untildone plan "sum sales.csv by month"`
		}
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
	if near := meant.For(name, names); near != "" {
		text += ". Did you mean: " + near
	}
	return c.fail("%s", text)
}
