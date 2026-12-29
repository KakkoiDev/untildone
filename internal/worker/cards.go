package worker

import (
	"embed"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
)

// The rule job-cards. The program that every briefing shows reads one text and counts its words. For another job the model has the
// signatures of the library and no line that uses them: asked for a program that looks through a folder, Flint gave the folder to
// read_text in 2 of 3 runs, and none of the 3 passed. (little-coder, another harness for small models, picks such cards by the words
// of the task; the idea is taken from there.)
//
// A card is a small whole program for one everyday job, and each is run with the real compiler by the tests. The words of the task
// choose at most two. They are jobs of any program, and none of them is one of the tasks that are measured.
//
//go:embed cards/*.blood
var cardFiles embed.FS

var cards = []struct {
	name, title string
	when        *py.Regexp
}{
	{"folders", "every file in a folder and in the folders below it (a folder is listed; only a file can be read)",
		py.Compile(`\b(?:sub-?(?:folders?|director(?:y|ies))|recursive(?:ly)?|(?:files?|everything) (?:in|under|inside|below|of) (?:an?|the|each|every|that) (?:folder|directory)|(?:folders?|directory) tree)\b|-- FOLDER\b`, py.I)},
	{"json", "JSON read into structs (a field that they do not name is left out)", py.Compile(`\b(?:reads?|gets?|parses?|takes?) (?:[\w-]+ ){0,4}JSON\b|\b(?:from|as) (?:an? |the )?JSON (?:file|text|from)\b|\bJSON from\b`, py.I)},
	{"programs", "another program started with its arguments, and what it prints", py.Compile(`\bwith the (?:program|command)\b|\bcurl\b|\b(?:calls?|starts?|runs?) (?:the|another|an external) (?:program|command)\b`, py.I)},
	{"counts", "counts in a Map, then sorted: the highest first, equal ones by name", py.Compile(`\b(?:counts?|how many|most (?:often|frequent)|totals?|sort(?:s|ed)?|ranking|(?:largest|highest|most) first)\b`, py.I)},
	{"characters", "a text gone through byte by byte, and a new one built ('[' is the number of a character)", py.Compile(`\b(?:character by character|escap\w+|quote[sd]?|brackets?|markdown|markup|bold|encod\w+|decod\w+)\b`, py.I)},
	{"lines", "lines of `name: value`, and a text read as a number", py.Compile(`\bkey ?[:=] ?value\b|\b(?:settings|config\w*|amounts?)\b|\bon each line\b`, py.I)},
	{"errors", "a message on stderr with exit code 1, and a file written", py.Compile(`\bstderr\b|\bexit code\b|\b(?:save|saves|write it to)\b`, py.I)},
}

const mostCards = 2

// cardsFor are the names of the cards for a task: those that its words name most often, in the order of the list when it is equal.
func cardsFor(text string) []string {
	type hit struct {
		name  string
		times int
	}
	var hits []hit
	for _, c := range cards {
		if n := len(c.when.FindAll(text)); n > 0 {
			hits = append(hits, hit{c.name, min(n, 3)})
		}
	}
	slices.SortStableFunc(hits, func(a, b hit) int { return b.times - a.times })
	var out []string
	for _, h := range hits[:min(len(hits), mostCards)] {
		out = append(out, h.name)
	}
	return out
}

func cardText(name string) string {
	text, _ := cardFiles.ReadFile("cards/" + name + ".blood")
	return string(text)
}

// jobCards stand behind the guide, as many as fit in the room that it leaves. They are chosen by the task, which stays, so that a server
// keeps what it has read of the prompt.
func (w *Worker) jobCards(room int) string {
	if ruleOff("job-cards") || !strings.Contains(w.guide, "A COMPLETE PROGRAM IN BLOOD") { // this compiler did not take the first example either
		return ""
	}
	var out []string
	for _, name := range cardsFor(w.state.Goal) {
		for _, c := range cards {
			if c.name == name {
				card := "HOW IT IS DONE IN BLOOD: " + c.title + "\n```blood\n" + cardText(name) + "```"
				if room -= len(card) + 2; room >= 0 {
					out = append(out, card)
				}
			}
		}
	}
	return strings.Join(out, "\n\n")
}
