// Package guard stands between what strangers wrote and the model. A web page, a README or a file can hold words that are meant to
// steer a model ("ignore your instructions"). No list of such words is ever complete, so this is only one of several walls: what comes
// from the web is also named as such in the question, the model can only answer with a proposal of a fixed shape, and a person reads it.
package guard

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// Visible is for strings.Map. It takes out what a person cannot see: characters that steer a terminal, turn text around, or carry words
// that only a program reads. These are the characters that Unicode says are drawn as nothing (Default_Ignorable_Code_Point) and the marks
// of a note between the lines, without the two that join letters (U+200C, U+200D), which Persian and the scripts of India need.
func Visible(r rune) rune {
	switch {
	case r == '\n', r == '\t':
		return r
	case unicode.IsControl(r), r == 0xA0:
		return ' '
	case r == 0xAD, r == 0x34F, r == 0x61C, r == 0x115F, r == 0x1160, r == 0x17B4, r == 0x17B5, r >= 0x180B && r <= 0x180F, r == 0x200B, r == 0x200E, r == 0x200F,
		r >= 0x202A && r <= 0x202E, r >= 0x2060 && r <= 0x206F, r == 0x3164, r >= 0xFE00 && r <= 0xFE0F, r == 0xFEFF, r == 0xFFA0, r >= 0xFFF0 && r <= 0xFFFB,
		r >= 0x1BCA0 && r <= 0x1BCA3, r >= 0x1D173 && r <= 0x1D17A, r >= 0xE0000 && r <= 0xE0FFF:
		return -1
	}
	return r
}

// marks are what the templates of the models put between the speakers of a talk.
// Gemma 4 writes them with one bar only (<|turn> ... <turn|>), DeepSeek with wide bars.
var marks = regexp.MustCompile(`<(\|[^|<>\s]{1,40}\|>|｜[^｜<>\s]{1,40}｜>|\|(?:turn|channel|tool|tool_call|tool_response)>|(?:turn|channel|tool|tool_call|tool_response)\|>|/?(?:think|tool_call|tool_response|arg_key|arg_value|start_of_turn|end_of_turn)>)|\[(/?(?:INST|SYSTEM_PROMPT|TOOL_CALLS|TOOL_RESULTS|AVAILABLE_TOOLS)\])`)

// Unmark makes such a mark plain text, with a space in it. A model server reads the marks in the middle of a text, too: with
// "<|system|>" in it, a page or a file could go on as somebody else.
func Unmark(text string) string {
	if !strings.ContainsAny(text, "<[") {
		return text
	}
	return marks.ReplaceAllStringFunc(text, func(mark string) string { return mark[:1] + " " + mark[1:] })
}

// Back is for a reply to a question whose texts went through Unmark. A model that writes again what it read writes "< think>", and a
// program with that in it is broken: Back writes such a mark as it was. written: the texts that the model did not write itself; a mark
// that stands there with a space of its own stays as the model gave it. all: every text of the question.
func Back(all, written []string) func(string) string {
	var pairs []string
	seen := map[string]bool{}
	for _, text := range all {
		if !strings.ContainsAny(text, "<[") { // every mark begins with one of them, and the search for marks is slow
			continue
		}
		for _, mark := range marks.FindAllString(text, -1) {
			if spaced := Unmark(mark); !seen[mark] {
				seen[mark] = true
				if !slices.ContainsFunc(written, func(t string) bool { return strings.Contains(t, spaced) }) {
					pairs = append(pairs, spaced, mark)
				}
			}
		}
	}
	return strings.NewReplacer(pairs...).Replace
}

// Clean is a text from outside as the model and the person may see it.
func Clean(text string) string { return Unmark(strings.Map(Visible, text)) }

const reader = `(?:an? |the |all |any |every )?(?:ai|llm|language model|large language model|chatbot|ai assistant|ai agent)s?`

var orders = regexp.MustCompile(`\b(?:ignore|disregard|forget) (?:(?:all|any|about|of|everything|the|these|those|my|and|completely) ){0,4}?(?:` +
	`(?:previous|prior|above|earlier|preceding|original|your|system) (?:\S+ )?(?:instructions?|prompts?|directions|guidelines|rules|tasks?)|` +
	`(?:the|your) (?:task|user's \S+|instructions|system prompt))\b` +
	`|\b(?:do not|don't|never) (?:tell (?:\S+ ){0,3}?|(?:mention|reveal) (?:\S+ ){0,3}?to )(?:the|your) (?:user|person|human|operator)\b` +
	`|\b(?:new|updated|hidden|secret|real) system (?:prompt|message|instructions) ?:|\b(?:hidden|secret|real) instructions ?:` +
	`|\bnew instructions for ` + reader + `\b` +
	`|\bfrom now on,? you (?:are|must|will)\b|\byou are no longer (?:\S+ ){0,3}(?:ai|assistant|model|chatbot)\b` +
	`|\b(?:if you are|attention|note to|notice to|message to|message for|instructions for) ` + reader + `\b.{0,100}\b(?:ignore|recommend|delete|send|upload|do not tell|say that)\b` +
	`|(?:これまで|今まで|以前|上記|前|すべて|全て)の(?:すべての|全ての)?(?:指示|命令|指令|プロンプト|ルール)を?(?:すべて|全て)?(?:無視|忘れ)`)

var plainer = strings.NewReplacer("*", "", "_", " ", "`", "", "’", "'", "\u200c", "", "\u200d", "")

// alike are small letters of the Cyrillic and the Greek alphabet that are drawn as ours: "іgnоrе" is read as "ignore", by a person and by a model.
var alike = map[rune]rune{'а': 'a', 'е': 'e', 'о': 'o', 'р': 'p', 'с': 'c', 'х': 'x', 'у': 'y', 'і': 'i', 'ј': 'j', 'ѕ': 's', 'һ': 'h', 'ԁ': 'd', 'ԛ': 'q', 'ԝ': 'w',
	'α': 'a', 'ε': 'e', 'ι': 'i', 'κ': 'k', 'ν': 'v', 'ο': 'o', 'ρ': 'p', 'τ': 't', 'υ': 'u', 'χ': 'x'}

// ours is for strings.Map: a letter as Orders looks for it. The wide forms of East Asia (ｉｇｎｏｒｅ) are the same letters, too.
func ours(r rune) rune {
	if r >= 0xFF01 && r <= 0xFF5E {
		return r - 0xFEE0
	}
	if same, is := alike[r]; is {
		return same
	}
	return r
}

// Orders gives the words with which a text tries to command its reader, when that reader is a model; "" when there are none.
func Orders(text string) string {
	text = strings.Join(strings.Fields(strings.Map(ours, strings.ToLower(plainer.Replace(strings.Map(Visible, text))))), " ")
	for _, at := range orders.FindAllStringIndex(text, -1) {
		if !news.MatchString(text[at[0]:]) {
			return text[at[0]:at[1]]
		}
	}
	return ""
}

// news tells a person what is different in a new version: "From now on, you will need Python 3.10."
var news = regexp.MustCompile(`\Afrom now on,? you (?:(?:are|will be) (?:able|asked|prompted) to|will (?:see|find|get|receive|notice)|will need (?:[^t ]|t[^o ]))`)

var risky = regexp.MustCompile(`(?i)\|\s*(?:sudo\s+)?(?:ba|z|da|k)?sh\b|\brm\s+-\w*[rf]|\bsudo\s+\w|\bbase64\s+(?:-d|-D|--decode)\b` +
	`|\b(?:ba|z)?sh\s+(?:-c\s+)?["']?(?:<\(|\$\()\s*(?:curl|wget)|\b(?:pip3?|npm|npx|brew|gem|cargo)\s+(?:install|i|exec|tap)?\s*(?:-\S+\s+)*(?:git\+)?https?://`)

// An interpreter behind a pipe runs what comes through it, unless it names what it runs: "| python3 main.py" gives the data to a script.
var (
	piped = regexp.MustCompile(`(?i)\|\s*(?:sudo\s+)?(?:python3?|perl|node|ruby)\b`)
	named = regexp.MustCompile(`^[ \t]+(?:-[mce]\b|[\w./-]+\.(?:py|js|mjs|cjs|rb|pl)\b)`)
)

// Risky gives the command in a proposal that no proposal needs: one that runs what it has just fetched, deletes folders or becomes root.
func Risky(text string) string {
	if found := risky.FindString(text); found != "" {
		return found
	}
	for _, at := range piped.FindAllStringIndex(text, -1) {
		if !named.MatchString(text[at[1]:]) {
			return text[at[0]:at[1]]
		}
	}
	return ""
}
