package worker

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
	"github.com/KakkoiDev/untildone/internal/workspace"
)

var (
	// "Translate notes.txt", "Rewrite the text of a.txt", not "Replace x with y in a.txt" or "Write a.txt": the old text was to go.
	anewIn = rule(`\b(?:rewrite|overwrite|replace|translate|regenerate|recreate|redo|reset|empty|clear|convert|shorten|summari[sz]e|wipe|truncate)\s+(?:the\s+)?(?:(?:whole|entire|complete|old)\s+)*`+
		`(?:(?:contents?|text|body)\s+(?:of|in)\s+)?(?:the\s+)?(?:files?\s+)?<Q>MANY|(MANY)<Q>\s+from\s+scratch`, py.I)
	anewInJa = rule("((?:FILE[`'\"」』]?[と、,]\\s*[`'\"「『]?)*FILE)[`'\"」』]?(?:の(?:内容|中身|文章|文|テキスト|本文))?を[^、。\\n]{0,15}?(?:書き直|書き換|置き換|翻訳|英訳|和訳|上書き|空に|作り直|要約|変換)")
	delAll   = rule(`\b(?:delete|remove|erase|clear|empty)\s+(?:(?:all|every|everything|the|any|of|files?|contents?)\s+)+(?:in|inside|from|of)\s+(?:the\s+)?(?:(?:folder|directory)\s+)?<Q>([\w.-]+(?:/[\w.-]+)*)/?<Q>(?=\s*(?:$|[.,;:!]|(?:folder|directory|and|but|then)\b))`, py.I)
)

// Unasked leaves out the losses that a step plainly asked for: "Delete old.txt", "remove the folder tmp", "Translate notes.txt".
func Unasked(losses []workspace.Loss, state *task.State, space *workspace.Space, original string) []workspace.Loss {
	if len(losses) == 0 {
		return nil
	}
	texts := []string{state.Goal}
	for _, step := range state.Steps {
		texts = append(texts, step.Text)
	}
	moved := map[string]bool{} // "Move old/a.txt to a.txt, then remove the folder old" does not ask to lose a.txt
	if began := space.Began(original); began != nil {
		for _, text := range texts {
			for _, a := range arrivals(text, began) {
				moved[a.from] = true
			}
		}
	}
	return slices.DeleteFunc(slices.Clone(losses), func(one workspace.Loss) bool {
		return !moved[one.Name] && slices.ContainsFunc(texts, func(text string) bool { return asksToLose(text, one.Name, one.Gone) })
	})
}

func asksToLose(text, name string, gone bool) (yes bool) {
	defer tooLong()
	if py.Len(text) > enough {
		return false
	}
	text = sentences(text)
	is := func(said string) bool {
		said = pathText(said)
		return said == name || !strings.Contains(said, "/") && said == filepath.Base(name)
	}
	if !gone {
		for _, re := range []*py.Regexp{anewIn, anewInJa} {
			for _, m := range re.FindIter(text) {
				if slices.ContainsFunc(fileName.FindAll(m.Group(0)), is) {
					return true
				}
			}
		}
	}
	for _, some := range stays.FindIter(text) {
		if slices.ContainsFunc(fileName.FindAll(some.Group(0)), is) {
			return false
		}
	}
	names := slices.ContainsFunc(fileName.FindAll(text), is)
	moves := says(saysMove, text) || says(saysCopy, text)
	for _, said := range toDelete(text) {
		if said = pathText(said); is(said) || strings.HasPrefix(name, said+"/") && !(names && moves) {
			return true
		}
	}
	for _, m := range delAll.FindIter(text) {
		if place := pathText(m.Group(1)); strings.HasPrefix(name, place+"/") && !(names && moves) {
			return true
		}
	}
	if names && moves {
		return false
	}
	for _, sentence := range split(sentenceEnd, text) {
		clauses := split(carryAgain, sentence)
		if kana.Search(sentence) != nil {
			clauses = split(jaClause, sentence)
		}
		for _, clause := range clauses { // "Delete all .tmp files"
			if says(saysDelete, clause) && !says(saysMove, clause) && !says(saysCopy, clause) && mayGo(clause, name) {
				return true
			}
		}
	}
	return false
}
