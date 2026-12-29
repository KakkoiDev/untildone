package worker

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestTheWordsOfTheTaskChooseTheCards(t *testing.T) {
	for _, c := range []struct {
		text string
		want []string
	}{
		{"Write big.blood: it prints the ten largest files in a folder and its subfolders.", []string{"folders"}},
		{"Write w.blood: it gets the weather as JSON from URL with the program curl.", []string{"programs", "json"}},
		{"Write hello.blood that prints hello.", nil},
		{"This folder is a package of the Blood programming language. Write main.blood that prints hello.", nil},
		{"Print how many mails each sender wrote, the most first. A missing file gives a message on stderr.", []string{"counts", "errors"}},
	} {
		if got := cardsFor(c.text); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, not %v", c.text, got, c.want)
		}
	}
	for _, name := range cards {
		if text := cardText(name.name); !strings.Contains(text, "fn main") || len(text) > 1000 {
			t.Errorf("%s: %d characters", name.name, len(text))
		}
	}
	if files, _ := cardFiles.ReadDir("cards"); len(files) != len(cards) {
		t.Errorf("%d files for %d cards", len(files), len(cards))
	}
}

// Every card is taken by the real compiler and prints what it should.
func TestEveryCardRuns(t *testing.T) {
	realBlood(t)
	for name, want := range map[string]string{"folders": "box/deep/two.txt\nbox/one.txt\n", "json": "T a 3\n", "programs": "two words\n", "counts": "b 3\na 2\nc 1\n",
		"characters": "téa\n", "lines": "size is 24\nwidth is 14\n", "errors": ""} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			folder := t.TempDir()
			os.MkdirAll(filepath.Join(folder, "box", "deep"), 0o777)
			for file, text := range map[string]string{"box/one.txt": "a", "box/deep/two.txt": "b", "d.json": `{"title":"T","more":1,"pages":[{"name":"a","size":3}]}`, "a.blood": cardText(name)} {
				write(filepath.Join(folder, file), text)
			}
			run := exec.Command("blood", "run", "a.blood", "--", "d.json")
			run.Dir = folder
			var said strings.Builder
			run.Stderr = &said
			if out, err := run.Output(); err != nil || string(out) != want {
				t.Errorf("%q, %v\n%s", out, err, said.String())
			}
		})
	}
}
