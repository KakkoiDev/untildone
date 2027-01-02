package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
)

func formKeys() *huh.KeyMap {
	k := huh.NewDefaultKeyMap()
	k.Quit.SetEnabled(false)
	k.Select.Filter.SetEnabled(false)
	k.Text.Editor.SetEnabled(false)
	return k
}

func formError(f *huh.Form) string {
	if list := f.Errors(); len(list) > 0 {
		return list[0].Error()
	}
	return ""
}

// passOn gives a message to a form of one group, whose fields have the keys first to last. Huh moves on with a command, so keys
// that are there already would still go to the old field; here the move is complete when the next key comes.
func passOn(f *huh.Form, msg tea.Msg, first, last string) tea.Cmd {
	at := f.GetFocusedField()
	_, cmd := f.Update(msg)
	press, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return cmd
	}
	k := press.String()
	forward := k == "enter" || k == "tab" && at.GetKey() != last
	back := k == "shift+tab" && at.GetKey() != first
	switch {
	case !forward && !back:
		return cmd
	case at.Error() != nil: // from here on cmd is dropped: it holds the late move
		return nil
	case back:
		return f.PrevField()
	case at.GetKey() != last:
		return f.NextField()
	}
	f.NextField() // keeps the value
	f.NextGroup()
	if f.State != huh.StateCompleted {
		return f.GetFocusedField().Focus()
	}
	return nil
}

// hinted is an input field with a line of advice, which gives way when the window is very low.
type hinted struct {
	field *huh.Input
	hint  string
}

func newHinted(hint string) hinted { return hinted{huh.NewInput().Prompt("").Description(hint), hint} }

// hints shows or hides them, for a page of w cells. The lines are broken here, at spaces: the form library breaks them twice, first into
// lines that are too long and then those again, and so "http://127.0.0." stood at the end of one line and "1:11434/v1" on the next.
func hints(show bool, w int, fields ...hinted) {
	for _, f := range fields {
		if show {
			f.field.Description(strings.Join(wrap(f.hint, max(12, w-4)), "\n"))
		} else {
			f.field.Description("")
		}
	}
}

// oneLiner says whether the field in use has one line only. Pasted lines were joined with spaces there, without a word.
func oneLiner(f *huh.Form) bool {
	_, yes := f.GetFocusedField().(*huh.Input)
	return yes
}

// choosing says whether the field in use is a list of choices.
func choosing(f *huh.Form) bool {
	switch f.GetFocusedField().(type) {
	case *huh.Select[string], *huh.Select[int], *huh.Select[bool]:
		return true
	}
	return false
}

// firstLine is the first line with something in it. more: there are others.
func firstLine(text string) (first string, more bool) {
	for l := range strings.Lines(text) {
		if l = strings.TrimSpace(l); l == "" {
			continue
		}
		if first != "" {
			return first, true
		}
		first = l
	}
	return first, false
}
