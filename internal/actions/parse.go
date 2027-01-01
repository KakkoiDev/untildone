package actions

import (
	"regexp"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
)

const space = `[\s\v\x1c-\x1f\x{85}\p{Z}]` // Python's \s

var (
	thinking   = regexp.MustCompile(`(?s)\A(?:[\s\p{Z}]*<think>.*?(?:</think>|\z))+`)
	jsonOrCode = regexp.MustCompile("(?m)\\{|^[ \t]*(?:`{3,}|~{3,})")
	halfEscape = regexp.MustCompile(`\\u[0-9a-fA-F]{0,3}\z`)
	shellBlock = regexp.MustCompile("(?s)```(?:bash|sh|shell)" + space + "*\n(.*?)```")
	aCall      = regexp.MustCompile(`"tool"\s*:|"(?:name|action)"\s*:\s*"(?:run|read_file|write_file|edit_lines|append_file|move|copy|delete|note|done)"`)
)

// withoutThought leaves out what the model thought before its answer: at the beginning, or behind some words, as long as the answer
// (begins) has not started. In the answer itself <think> is only text: a program that takes the thoughts out of the replies of a model
// lost everything from that word on, and was saved like that.
func withoutThought(text string, begins *regexp.Regexp) string {
	const open, shut = "<think>", "</think>"
	text = thinking.ReplaceAllLiteralString(text, "")
	for begins != nil {
		from := strings.Index(text, open)
		if from < 0 {
			break
		}
		answer, length := begins.FindStringIndex(text), strings.Index(text[from:], shut)
		if answer == nil || answer[0] < from {
			break
		}
		if length < 0 {
			// A thought that never ends, on a line of its own: what looks like an action in it was only thought about.
			if strings.HasPrefix(strings.TrimLeft(text[from+len(open):], "\r"), "\n") {
				text = text[:from]
			}
			break
		}
		text = text[:from] + text[from+length+len(shut):]
	}
	return text
}

// FirstObject is the first JSON object anywhere in the text, nil if there is none.
func FirstObject(text string) *py.Object {
	value, _ := firstObject(text)
	return value
}

// firstObject says also where it begins.
func firstObject(text string) (*py.Object, int) {
	for at := strings.IndexByte(text, '{'); at >= 0; {
		if value, _, err := py.RawDecode(text[at:]); err == nil {
			return value.(*py.Object), at
		}
		next := strings.IndexByte(text[at+1:], '{')
		if next < 0 {
			break
		}
		at += 1 + next
	}
	return nil, 0
}

// closed makes a reply that was cut in the middle of an object usable: it closes the open string and brackets.
func closed(text string) *py.Object {
	at := strings.IndexByte(text, '{')
	if at < 0 {
		return nil
	}
	text = text[at:]
	var stack []byte
	quote, escaped := false, false
scan:
	for _, c := range []byte(text) {
		switch {
		case quote && escaped:
			escaped = false
		case quote && c == '\\':
			escaped = true
		case c == '"':
			quote = !quote
		case quote:
		case c == '{':
			stack = append(stack, '}')
		case c == '[':
			stack = append(stack, ']')
		case c == '}' || c == ']':
			if stack = stack[:len(stack)-1]; len(stack) == 0 {
				break scan
			}
		}
	}
	if len(stack) == 0 {
		return nil
	}
	slices.Reverse(stack)
	end := string(stack)
	if quote {
		if escaped {
			text = text[:len(text)-1]
		} else if at := halfEscape.FindStringIndex(text); at != nil && active(text[:at[0]+1]) {
			text = text[:at[0]]
		}
		end = `"` + end
	} else {
		text = strings.TrimRight(py.Rstrip(text), ",:")
	}
	for _, tail := range []string{end, `":""` + string(stack)} {
		if value, err := py.Loads(text + tail); err == nil {
			object, _ := value.(*py.Object)
			return object
		}
	}
	return nil
}

// active: the backslash at the end is not itself escaped by one before it.
func active(text string) bool {
	return (len(text)-len(strings.TrimRight(text, `\`)))%2 == 1
}

// normal accepts the usual shapes: {tool, ...}, {name, arguments}, {action: {...}}, {function: {...}}.
func normal(value *py.Object) *Action {
	if value.Len() == 0 {
		return nil
	}
	for _, key := range []string{"action", "function", "tool_call"} {
		if inner, good := value.Get(key).(*py.Object); good {
			outer := value
			value = py.NewObject()
			if outer.Has("thought") {
				value.Set("thought", outer.Get("thought"))
			}
			merge(value, inner)
		}
	}
	var named any
	for _, key := range []string{"tool", "name", "tool_name", "action", "function"} {
		if named = value.Get(key); py.Truthy(named) {
			break
		}
	}
	name, good := named.(string)
	if !good {
		return nil
	}
	flat := value.Copy()
	for _, key := range []string{"arguments", "args", "parameters", "input"} {
		if value.Has(key) {
			args := value.Get(key)
			if text, good := args.(string); good {
				args, _ = py.Loads(text)
			}
			if args, good := args.(*py.Object); good {
				merge(flat, args)
			}
			break
		}
	}
	name = strings.ToLower(py.Strip(name))
	if other, good := aliases[name]; good {
		name = other
	}
	want, good := Args(name)
	if !good {
		return nil
	}
	thought := ""
	if flat.Has("thought") {
		thought = py.Head(py.Str(flat.Get("thought")), 400)
	}
	out := New(name, thought)
	for _, key := range flat.Keys() {
		field := key
		if other, good := fieldNames[key]; good && !slices.Contains(want, key) {
			field = other
		}
		if name == "note" && (key == "content" || key == "text" || key == "fact") {
			field = "text"
		}
		if flat.Get(key) == nil && (field == "path" || field == "to" || field == "command") {
			continue // null is the name of nothing: a file "null" was written, and "null" was run
		}
		if (slices.Contains(want, field) || field == "from_line" || field == "content" && Writes(name)) && !out.Has(field) {
			text, good := flat.Get(key).(string)
			if !good {
				text = py.Dumps(flat.Get(key), true)
			}
			out.Set(field, text)
		}
	}
	return out
}

func merge(into, from *py.Object) {
	for _, key := range from.Keys() {
		into.Set(key, from.Get(key))
	}
}

// Parse gives the action, or nil and what was wrong. Action.Partial marks content that was cut off.
func Parse(text string) (*Action, string) {
	text = py.Strip(withoutThought(text, jsonOrCode))
	if text == "" {
		return nil, "the reply was empty"
	}
	partial := false
	action := normal(FirstObject(text))
	if action == nil {
		action, partial = normal(closed(text)), true
	}
	if action == nil {
		// A block of a reply is a command. Not one inside or behind a call of a tool that cannot be read: there it is part of the text of a file,
		// and "rm -rf build" from a README was run.
		if at := shellBlock.FindStringSubmatchIndex(text); at != nil && !aCall.MatchString(text[:at[0]]) {
			if command := py.Strip(text[at[2]:at[3]]); command != "" {
				return New("run", "", "command", command), ""
			}
		}
		return nil, "the reply was not an action"
	}
	want, _ := Args(action.Tool)
	var missing []string
	for _, arg := range want {
		if !action.Has(arg) {
			missing = append(missing, arg)
		}
	}
	if len(missing) > 0 {
		return nil, action.Tool + " needs " + strings.Join(missing, ", ")
	}
	if partial {
		if action.Tool != "write_file" && action.Tool != "append_file" || !action.Has("content") {
			return nil, "the " + action.Tool + " call was cut off before it was complete"
		}
		lines := py.SplitlinesKeep(action.Get("content"))
		if len(lines) < 4 {
			return nil, "the file content was cut off almost immediately"
		}
		action.Set("content", strings.Join(lines[:len(lines)-1], ""))
		action.Partial = true
	}
	if action.Has("content") {
		action.Set("content", Unescaped(action.Get("path"), action.Get("content")))
	}
	return action, ""
}
