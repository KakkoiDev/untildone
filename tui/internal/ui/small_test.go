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
