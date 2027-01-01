package actions

import (
	"regexp"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
)

var (
	fence    = regexp.MustCompile("(?m)^[ \t]*(?:`{3,}|~{3,})[^\n]*$")
	ownFence = regexp.MustCompile("\\A[^\n]{0,80}\n?[ \t]*```[\\p{L}\\p{N}_]*\n")
	// sentences, the last with a colon, and a block that says its language: the server did not go on in the block that was opened
	preamble  = regexp.MustCompile("\\A(?:(?:[A-Z][^\n`]{0,80}[.!:])?[ \t]*\n){0,3}[A-Z][^\n`]{0,80}:[ \t]*\n(?:[ \t]*\n)*[ \t]*```([a-z]+)\n")
	closedTop = regexp.MustCompile("\\A[^\n`]*[^\n`:.! \t][ \t]*\n[ \t]*```[ \t]*\n")             // a file of one line, and the fence behind it
	example   = regexp.MustCompile("\\A[A-Z][^\n`]{0,80}:[ \t]*\n(?:[ \t]*\n)*[ \t]*```[a-z]+\n") // "Run it with:" and a block
	fileEnd   = regexp.MustCompile("\\A[ \t]*```[ \t\r]*\n[ \t\r]*(?:\n|\\z)")                    // the lines may end as on Windows
	languages = map[string]string{"py": "python", "js": "javascript", "ts": "typescript", "sh": "bash", "md": "markdown", "yml": "yaml", "htm": "html", "txt": "text"}
)

const markdown = "```markdown\n" // the opening of a document, which can have code blocks of its own

// Unescaped: content that arrived escaped twice (one line full of literal \n) gets its line breaks back.
//
// For Python the compiler decides, so a legitimate "\n" inside a string is never touched.
func Unescaped(path, text string) string {
	if !strings.Contains(text, `\n`) {
		return text
	}
	fixed := strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(text, `\n`, "\n"), `\t`, "\t"), `\"`, `"`)
	if strings.HasSuffix(path, ".py") {
		if !Compiles(text) && Compiles(fixed) {
			return fixed
		}
		return text
	}
	if !strings.Contains(strings.Trim(text, "\n"), "\n") && strings.Count(text, `\n`) >= 2 && !quoted(text) {
		return fixed
	}
	return text
}

// quoted: each \n stands in a string of the text, and each string ends: `puts("one\ntwo\n");` is as it must be. Text that was escaped
// twice has its line breaks between the strings too.
func quoted(text string) bool {
	quote := byte(0)
	for i := 0; i < len(text); i++ {
		switch c := text[i]; {
		case c == '\\':
			i++
			if quote == 0 {
				return false
			}
		case quote == c:
			quote = 0
		case quote == 0 && (c == '"' || c == '\'' || c == '`'):
			quote = c
		}
	}
	return quote == 0
}

// Opening is the code block the model's reply is started with, so the only way to go on is the file itself.
func Opening(path string) string {
	kind := "text"
	if name := path[strings.LastIndexByte(path, '/')+1:]; strings.Contains(name, ".") {
		kind = py.Lower(name[strings.LastIndexByte(name, '.')+1:])
	}
	if language, good := languages[kind]; good {
		kind = language
	}
	return "```" + kind + "\n"
}

// Body is the file content from the second reply: what is inside the outermost code block, else the whole text. cut: the
// reply did not end by itself; the second result says whether that cut the content.
//
// started is the opening we wrote for the model. A server that ignores it returns a whole block of its own.
func Body(text string, cut bool, started string) (string, bool) {
	begins := fence
	if started != "" { // the block is open already: words in it are the file
		begins = nil
	}
	text = strings.Trim(withoutThought(text, begins), "\n")
	if started != "" {
		own := ownFence.FindString(text)
		if found := preamble.FindStringSubmatch(text); own == "" && found != nil && (started != markdown || found[1] == "markdown" || found[1] == "md") {
			own = found[0]
		}
		if top := closedTop.FindString(text); top != "" && started != markdown && example.MatchString(text[len(top):]) {
			own, text, cut = "", text[:len(top)], false // what follows is talk and an example, not the file
		}
		if started == markdown && strings.HasPrefix(own, "#") {
			own = "" // "# Tool" and an example right below it are the file
		}
		if own == "" || fileEnd.MatchString(own[strings.LastIndexByte(strings.TrimSuffix(own, "\n"), '\n')+1:]+text[len(own):]) { // a file of one line, and its end
			text = started + text
		}
	}
	if value, at := firstObject(text); isAction(value) && !inside(text[:at], value) {
		return "", false // another action instead of the file: never save that as the file
	}
	content := text
	if fences := fencesIn(text); len(fences) > 0 {
		begin, end, even := min(fences[0][1]+1, len(text)), len(text), len(fences)%2 == 0
		if len(fences) > 1 && fileEnd.MatchString(text[fences[1][0]:]) {
			// Nobody begins a code block with an empty line, so this is the end of the file. What follows is a second answer.
			end, cut = max(begin, fences[1][0]), false
		} else if started == markdown && !even && len(fences) > 1 && !strings.Contains(text, "~~~") && py.Strip(text[fences[len(fences)-1][1]:]) != "" {
			// Each code block inside is closed and the text goes on after the last: only the end of the document has no mark. The rest of
			// the page would be lost.
		} else if len(fences) > 1 && (even || !cut) {
			// a file may hold code blocks of its own (markdown): the last fence is the end only when the count is even
			end = max(begin, fences[len(fences)-1][0])
		}
		content = text[begin:end]
		cut = cut && !even
	}
	if lines := py.SplitlinesKeep(content); cut && len(lines) > 0 {
		content = strings.Join(lines[:len(lines)-1], "")
	}
	if content != "" && !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	return content, cut
}

// fencesIn are the lines that open or close a code block. "~~~~~~~~~~" below a title that is not longer underlines it, as in the docstring
// of a Python module, and "~~~~^^^^" points at a place in the line above: a file with one of them ended there, and was saved as whole.
func fencesIn(text string) [][]int {
	return slices.DeleteFunc(fence.FindAllStringIndex(text, -1), func(at []int) bool {
		line := py.Strip(text[at[0]:at[1]])
		if line[0] != '~' {
			return false
		}
		above := strings.TrimSuffix(text[:at[0]], "\n")
		title := py.Strip(above[strings.LastIndexByte(above, '\n')+1:])
		underlines := len(line) > 3 && strings.Trim(line, "~") == "" && title != "" && py.Len(title) <= len(line)
		return underlines || strings.Trim(line, "~^") == "" && strings.Contains(line, "^")
	})
}

// givesBack: what stands before it hands it to somebody in a program.
var givesBack = regexp.MustCompile(`(?:\b(?:return|yield)|=>)\z`)

// isValue: it is the value of a key, `{1: {"name": "run"}`, or stands in a string of a program, `load('{"name": "run"}')`. A reply that
// is in quotes as a whole has nothing before them.
var isValue = regexp.MustCompile(`(?:["']\s*:|[{,]\s*\d+\s*:|[^"'\s]\s*["']+)\z`)

// inside: the object that begins here is a value in a program (`TOOLS = [{"name": "run", ...`, `return {"name": "done"}`), not a reply
// of its own. A list that is all there is, with a "tool" in it, is a list of actions.
func inside(before string, value *py.Object) bool {
	before = strings.TrimSpace(fence.ReplaceAllLiteralString(before, ""))
	if givesBack.MatchString(before) {
		return true
	}
	// With a thought in it, or behind a call, it is what is left of a broken call.
	if isValue.MatchString(before) && !value.Has("thought") && !aCall.MatchString(before) {
		return true
	}
	return before != "" && strings.ContainsRune("[(,=", rune(before[len(before)-1])) && !(before == "[" && value.Has("tool"))
}

func isAction(value *py.Object) bool {
	for _, key := range []string{"tool", "name"} {
		if _, good := Args(value.String(key)); good && (key == "tool" || !Carries(value.String(key)) && !value.Has("version") && !data(value)) { // {"name": "copy"} is a package.json
			return true
		}
	}
	if !value.Has("thought") {
		return false
	}
	for _, key := range value.Keys() {
		switch key {
		case "thought", "tool", "path", "command", "content", "name":
		default:
			return false
		}
	}
	return true
}

// data: it has the name of a tool and something else, but nothing that the tool needs: `{"name": "run", "km": 5}` in a file of sports.
func data(value *py.Object) bool {
	if value.Len() < 2 || slices.ContainsFunc([]string{"thought", "arguments", "args", "parameters", "input"}, value.Has) {
		return false
	}
	action := normal(value)
	if action == nil || Writes(action.Tool) {
		return false
	}
	want, _ := Args(action.Tool)
	return len(want) > 0 && !slices.ContainsFunc(want, action.Has)
}
