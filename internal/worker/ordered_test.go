package worker

import "testing"

// TestWhatAStepAsksToLose, judged by hand. gone: the file was deleted; else it has another content.
func TestWhatAStepAsksToLose(t *testing.T) {
	for _, c := range []struct {
		step, name string
		gone, want bool
	}{
		{"Delete old.txt", "old.txt", true, true},
		{"Delete a.tmp, b.tmp and c/d.tmp", "c/d.tmp", true, true},
		{"Delete all .tmp files", "sub/x.tmp", true, true},
		{"Remove the folder old", "old/deep/x.txt", true, true},
		{"Delete everything in the folder cache", "cache/x.bin", true, true},
		{"Copy the .md files to backup, then delete notes/skip.tmp", "notes/skip.tmp", true, true},
		{"old.txtを削除する", "old.txt", true, true},
		{"Delete old.txt", "new.txt", true, false},
		{"Delete the debug line from app.ini", "app.ini", true, false},
		{"Delete the debug line from app.ini", "app.ini", false, false},
		{"Never delete a.txt", "a.txt", true, false},
		{"Delete all .txt files except notes.txt", "notes.txt", true, false},
		{"Delete config.old.json; config.json stays", "config.json", true, false},
		{"Move old/final.txt to final.txt, then remove the folder old", "old/final.txt", true, false},
		{"Move old/final.txt to final.txt, then remove the folder old", "old/draft.txt", true, true},
		{"Move the two .jpg files into a new folder photos", "a.jpg", true, false},
		{"Tidy up the folder", "a.txt", true, false},
		{"Clean up main.py", "main.py", true, false},
		{"Write index.txt that names every file", "todo.txt", true, false},
		{"Translate readme.md to Japanese", "readme.md", false, true},
		{"Rewrite the text of a.txt as a poem", "a.txt", false, true},
		{"Replace the contents of a.txt with one line", "a.txt", false, true},
		{"notes.txtの内容を英語に翻訳する", "notes.txt", false, true},
		{"Translate readme.md to Japanese", "readme.md", true, false}, // that is no reason to delete it
		{"Translate readme.md to Japanese", "other.md", false, false},
		{"Replace x with y in a.txt", "a.txt", false, false},
		{"Fix greet.py", "greet.py", false, false},
		{"Add a line to a.txt", "a.txt", false, false},
	} {
		if got := asksToLose(c.step, c.name, c.gone); got != c.want {
			t.Errorf("%q, %s, gone %v: %v", c.step, c.name, c.gone, got)
		}
	}
}
