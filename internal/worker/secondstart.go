package worker

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// The rule second-start. Before every look at an example the input of the person is put back and the old output is taken away. A program that
// deletes what it reads, adds to its output in place of writing it, or crashes when the output is there already was right each of those times,
// and was a SUCCESS. A person types the same command twice, and nobody puts anything back in between.

var (
	// what the task says when the input is to be gone afterwards, or the output is to grow
	goesAway = regexp.MustCompile(`(?i)\b(?:delet|remov|mov(?:e|ing)|renam|clear|clean|empt|tak(?:e|ing)|pop|drop|eras|consum|archiv|trash|discard|purg|rid\b|in place|overwrit|rotat)|消|削除|移動|空に|上書き`)
	growsOn  = regexp.MustCompile(`(?i)\b(?:append|add(?:s|ed|ing)?\b|log(?:s|ged|ging)?\b|histor|journal|collect|(?:each|every) (?:time|run|start)|keep)|追加|追記|履歴`)
)

// outputOf is the file that the check takes away before the command of an example writes it, as it stands in the check; "" when it prints.
func (c compared) outputOf(check string) string {
	if to, folder := c.writes(check); !folder {
		return to
	}
	return ""
}

// stackBelow: the lines that node prints under the message of an error that nothing caught.
var stackBelow = regexp.MustCompile(`(?m)^[\w.]*(?:Error|Exception): .*\n\s+at `)

// noProgram: what Python says of a file that is no program at all, without the line that a traceback begins with.
var noProgram = regexp.MustCompile(`(?m)^[ \t]+File ".*", line \d+\n(?:[ \t].*\n)*((?:Syntax|Indentation|Tab)Error: .*)$`)

// diedOf is the line with which a program broke down, else "". `Error: out.txt is there already` is what a program says that refuses in its own words, and a
// right one was given up for it: a message alone is no crash, only one with the traceback that the language prints when nothing caught the error.
func diedOf(said string) string {
	if m := traceback.FindStringSubmatch(said); m != nil {
		return m[1]
	}
	if m := noProgram.FindStringSubmatch(said); m != nil {
		return m[1]
	}
	if m := stackBelow.FindString(said); m != "" {
		return strings.TrimSpace(strings.Split(m, "\n")[0])
	}
	for _, m := range crashes.FindAllString(said, -1) {
		if !ownMessage.MatchString(m) {
			return m
		}
	}
	return ""
}

var ownMessage = regexp.MustCompile(`^[\w.]*(?:Error|Exception): `)

// secondStart runs the command of each example twice in one copy of the project and says what is wrong after that, "" when nothing is.
func (w *Worker) secondStart(step *task.Step, found []compared, until time.Time) string {
	if ruleOff("second-start") {
		return ""
	}
	if _, err := w.space.RestoreProtected(); err != nil { // the last look may have left the input as the program left it
		return ""
	}
	for _, c := range found {
		if time.Now().After(until) {
			return ""
		}
		if said := w.startedTwice(step, c); said != "" {
			return said
		}
	}
	return ""
}

func (w *Worker) startedTwice(step *task.Step, c compared) string {
	folder := filepath.Join(w.store.Dir, "second-start")
	defer os.RemoveAll(folder)
	script := w.scriptOf(c.command) != ""
	twin, err := w.space.Twin(folder)
	code, first := 1, ""
	if script { // what its earlier runs have left in the project is no first time: there it may have died of it already, and nobody saw that
		made, changed := w.leftOver()
		if began := w.asItBegan(folder, slices.Concat(made, w.leftFolders(made)), changed); began != nil {
			if code, first = began.Run(c.shows(step.Check), w.lookFor(), false); code == 0 && diedOf(first) == "" {
				twin, err = began, nil
			} else {
				code = 1
				twin, err = w.space.Twin(folder)
			}
		}
	}
	if err != nil {
		return ""
	}
	_, texts := w.goesInto(c.command)
	texts = keepIf(texts, func(name string) bool { return !stillHas(under(w.space.Root, name), "") })
	if code != 0 {
		code, first = twin.Run(c.shows(step.Check), w.lookFor(), false)
	}
	if code != 0 {
		return ""
	}
	gone := keepIf(texts, func(name string) bool {
		text, err := os.ReadFile(under(twin.Root, name))
		return err != nil && os.IsNotExist(err) || err == nil && len(text) == 0
	})
	if len(gone) > 0 {
		if goesAway.MatchString(w.state.Goal + "\n" + step.Text) {
			return ""
		}
		return fmt.Sprintf("the program destroys what it reads: after one run of `%s`, %s is deleted or empty. It must leave that file as it is", c.command, gone[0])
	}
	again, output := c.command, c.outputOf(step.Check)
	if output != "" {
		again += " > /dev/null && cat " + output
	}
	code, second := twin.Run(again, w.lookFor(), false)
	// A script of the person ends with the code of its last command, so a command before that which dies is seen only in what it says.
	if m := diedOf(second); m != "" && (code != 0 || script && diedOf(first) == "") {
		return fmt.Sprintf("the second time that `%s` is run, with nothing changed in between, it crashes: %s", c.command, py.Head(m, 200))
	}
	if output != "" && code == 0 && second != first && !growsOn.MatchString(w.state.Goal+"\n"+step.Text) {
		return fmt.Sprintf("the second time that `%s` is run, %s is not what it was after the first time. It must be written anew each time", c.command, output)
	}
	return ""
}
