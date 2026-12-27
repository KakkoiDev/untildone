package worker

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
)

// The text of a planned step, in the words of the user.

const enoughSaid = 500 // characters of the goal in one step: the goal itself is shown beside it

// inUsersWords gives each step whose file the goal speaks of what the goal says of it, whatever the model wrote. What the user says of
// a file is the truth about it. What the model says in a plan is a paraphrase at best, and at worst a program that nobody has run: an
// 8B model wrote the start of md2html.py there, cut off in the middle of a line, and the worker, who is shown its step in every
// turn, copied it word for word. Telling the two apart by how they look would be guessing.
func (w *Worker) inUsersWords(steps []part) []part {
	if ruleOff("users-words") {
		return steps
	}
	steps = slices.Clone(steps)
	for n, step := range steps {
		if step.key == step.do { // a step without a file
			continue
		}
		if said := passage(w.state.Goal, step.key); said != "" {
			steps[n].do = stepOn(step.key, said)
		}
	}
	return steps
}

// stepOn is the text of a step that makes this file and no other, for all the rules that read a step.
func stepOn(name, said string) string {
	alone := "Write " + name
	for _, form := range []string{
		said,
		alone + ": " + said,        // "The file access.log is a log" is no order
		alone + ".\nAlso: " + said, // "finds files in a folder" would hide which file is to be made
		alone + ".\nAlso: it is a part of this, which the task says: " + said, // "Write a.html and a.css about tea": the other has its own step
	} {
		if slices.Equal(asksFor(form), asksFor(alone)) {
			return form
		}
	}
	return alone + " as the task says" // "Write a.py and tests for it in test_a.py" would make the tests the check of a.py
}

// passage is what the goal says of a file: each sentence about it, and those after that one which name no file: "It must know
// headings" is about the program of the sentence before. "" when the goal does not name the file.
func passage(goal, name string) string {
	type piece struct {
		text  string
		line  int
		names bool // the file; else it goes on from the sentence before
	}
	// The whole name: results/story.txt is not the story.txt that the goal speaks of, and docs/index.html not the index.html at the top.
	itself := py.Compile(`(?<![\w./-])(?:\./)?` + py.Escape(filepath.Clean(name)) + `(?![\w/-]|\.\w)`)
	speaks := func(text string) bool { return itself.Search(text) != nil || slices.Contains(fileNames(text), name) } // 結果をresult.txtに書く
	var own, others []piece
	about := false
	for n, line := range strings.Split(goal, "\n") {
		for _, sentence := range split(sentenceEnd, line) {
			if sentence = py.Strip(sentence); sentence == "" {
				continue
			}
			names, asked := speaks(sentence), asksFor(sentence)
			switch {
			case names && len(asked) > 0 && !slices.ContainsFunc(asked, speaks): // "Write tests for a.py in test_a.py" is about the tests
				others = append(others, piece{sentence, n, true})
				about = false
			case names:
				if len(asked) > 1 { // "Write tests in test_a.py and explain it in README.md" is two orders
					sentence = strings.TrimRight(strings.Join(keepIf(split(nextOrder, sentence), speaks), " and "), " .,;:") + "."
				}
				own = append(own, piece{sentence, n, true})
				about = true
			case len(fileNames(sentence)) > 0:
				about = false
			case about:
				own = append(own, piece{sentence, n, false})
			}
		}
	}
	if len(own) == 0 {
		own = others
	}
	// The sentences that name it come first when there is not room for all, also one that stands far below the others.
	take, size := make([]bool, len(own)), 0
	for _, names := range []bool{true, false} {
		for n, p := range own {
			if p.names == names && (size == 0 || size+py.Len(p.text) <= enoughSaid) && (names || take[n-1]) {
				take[n] = true
				size += py.Len(p.text)
			}
		}
	}
	out, line := "", 0
	for n, p := range own {
		if !take[n] {
			continue
		}
		if out != "" && p.line != line {
			out += "\n"
		} else if out != "" {
			out += " "
		}
		out, line = out+p.text, p.line
	}
	return out
}
