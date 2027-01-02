package ui

import (
	"testing"
)

// In a small window a question and a warning are read to the end, and what they end with is what to do.
func TestASmallWindowSaysWhatToDo(t *testing.T) {
	f := fakeAt()
	f.TaskList[3].Goal = "日本語のテキストを数えるコマンドを書いて、合計も表示してください。とても長い説明です。"
	f.Running = false
	f.Servers = nil
	s := newSim(t, f, 40, 12)
	s.see("does not answer", "(press o).")
	s.press("down", "down", "down", "x")
	s.see("Its folder and all files stay.")
}

// A key that the page needs is named also in a window of 40 columns.
func TestASmallWindowNamesTheWayOut(t *testing.T) {
	s := newSim(t, fakeAt(), 40, 12)
	s.see("Server up")
	s.press("n")
	s.see("esc leave", "ctrl+g help") // until 3 January 2027 "ctrl+o" was asked for here: there is no room for both, and the help names it
	s.press("ctrl+o")
	s.see("esc back")
	s.press("esc")
	s.write("Count words")
	s.press("enter", "enter", "enter")
	s.see("## Steps")
	s.press("ctrl+s")
	s.see("Do these checks prove", "esc back")
}

// What was typed stays in sight when it goes over the end of the line.
func TestWhatWasTypedStaysInSight(t *testing.T) {
	s := newSim(t, fakeAt(), 40, 12)
	s.see("Server up")
	s.press("n")
	s.write("Sum the sales of every month and write a README")
	s.see("Sum the sales", "README")
}
