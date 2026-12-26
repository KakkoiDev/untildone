package task

import (
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
)

// Item is one step of a TASK.md.
type Item struct{ Text, Check string }

var (
	listItem   = py.Compile(`^\s*(?:[-*]|\d+[.)])\s+(?:\[[ xX]\]\s*)?(.+)$`)
	checkLine  = py.Compile(`^\s*(?:[-*]\s+)?check\s*:\s*(.+)$`, py.I)
	anySteps   = py.Compile(`^#+\s*steps\b`, py.I, py.M)
	heading    = py.Compile(`^#+\s`)
	stepsTitle = py.Compile(`^#+\s*steps\b`, py.I)
	hashes     = py.Compile(`^#+\s*`)
	box        = py.Compile(`^\s*[-*]\s+\[[ xX]\]`)
	indented   = py.Compile(`^\s{2,}`)
)

// ParseMarkdown reads a TASK.md: prose is the goal; each list item under `## Steps` is a step; an indented `check: command` proves it.
//
// With no Steps heading, only `- [ ]` items are steps, so ordinary bullets stay part of the goal.
func ParseMarkdown(text string) (string, []Item) {
	var goal []string
	steps, inSteps, seen := []Item{}, false, anySteps.Search(text) != nil
	for _, line := range py.Splitlines(text) {
		if heading.Match(line) != nil {
			inSteps = stepsTitle.Match(line) != nil
			if !inSteps {
				goal = append(goal, hashes.Sub("", line))
			}
			continue
		}
		if check := checkLine.Match(line); check != nil && len(steps) > 0 {
			steps[len(steps)-1].Check = py.Strip(strings.Trim(py.Strip(check.Group(1)), "`"))
			continue
		}
		var item *py.Match
		if inSteps || !seen && box.Match(line) != nil {
			item = listItem.Match(line)
		}
		switch {
		case item != nil && (len(steps) == 0 || indented.Match(line) == nil):
			steps = append(steps, Item{Text: py.Strip(item.Group(1))})
		case len(steps) > 0 && (strings.HasPrefix(line, "  ") || strings.HasPrefix(line, "\t")) && py.Strip(line) != "":
			steps[len(steps)-1].Text += "\n" + py.Strip(line)
		case !inSteps:
			goal = append(goal, line)
		}
	}
	return py.Strip(strings.Join(goal, "\n")), steps
}
