// Package actions is what the model may do in a turn, and turning whatever it wrote into exactly one valid action.
//
// The schema is sent to the server, which constrains sampling to it: a turn cannot be prose, a plan or a broken call.
// File content is never part of the JSON: a small model forgets to escape a quote, the quote ends the string, and the file
// is silently cut there. The action names the file; the content follows as plain text in a second reply (Body).
// Parse is the second line of defence, for servers that ignore the schema and for replies cut off half way.
package actions

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
)

// Tool is one thing the model can do.
type Tool struct {
	Name string
	Args []string
	What string
}

// Tools in the order in which the model sees them.
var Tools = []Tool{
	{"run", []string{"command"}, "run a shell command in the current folder"},
	{"read_file", []string{"path"}, "read a file"},
	{"write_file", []string{"path"}, "create a file, or replace the whole file"},
	{"change_file", []string{"path"}, "change some lines of a file that is there; all its other lines stay. Quicker and safer than to write it again"},
	{"edit_lines", []string{"path", "first", "last"}, "replace lines first..last of a long file (last = first - 1 inserts)"},
	{"append_file", []string{"path"}, "add text to the end of a file"},
	{"move", []string{"path", "to"}, "move or rename a file or folder; its content stays as it is"},
	{"copy", []string{"path", "to"}, "copy a file or folder as it is"},
	{"delete", []string{"path"}, "remove a file or folder"},
	{"note", []string{"text"}, "remember one fact for later; notes survive when old messages are dropped"},
	{"done", nil, "say the step is finished; the check decides"},
}

// Args of a tool; false when there is no such tool.
func Args(tool string) ([]string, bool) {
	for _, t := range Tools {
		if t.Name == tool {
			return t.Args, true
		}
	}
	return nil, false
}

// Writes says whether the content comes in a second reply.
func Writes(tool string) bool {
	return tool == "write_file" || tool == "change_file" || tool == "edit_lines" || tool == "append_file"
}

// Carries says whether it brings a file to another place, with the content that it has.
func Carries(tool string) bool { return tool == "move" || tool == "copy" }

// Schema has one object per tool. allowed narrows it (nil: all): a tool left out cannot be sampled this turn. thought: room
// to reason. paths: the only files a write may name (none: any). gone: the only one that may be deleted ("": any).
func Schema(allowed []string, thought int, longFiles bool, paths []string, gone string) *py.Object {
	options := []any{}
	for _, tool := range Tools {
		if allowed != nil && !slices.Contains(allowed, tool.Name) {
			continue
		}
		props := py.NewObject("thought", py.NewObject("type", "string", "maxLength", thought), "tool", py.NewObject("const", tool.Name))
		for _, arg := range tool.Args {
			switch arg {
			case "first", "last":
				props.Set(arg, py.NewObject("type", "integer"))
			case "path", "to":
				props.Set(arg, py.NewObject("type", "string", "minLength", 1, "maxLength", 200))
			default:
				props.Set(arg, py.NewObject("type", "string"))
			}
		}
		if len(paths) > 0 && Writes(tool.Name) {
			props.Set("path", py.NewObject("type", "string", "enum", paths))
		}
		if gone != "" && tool.Name == "delete" {
			props.Set("path", py.NewObject("type", "string", "enum", []string{gone}))
		}
		if tool.Name == "read_file" && longFiles {
			props.Set("from_line", py.NewObject("type", "integer"))
		}
		options = append(options, py.NewObject("type", "object", "properties", props, "required", props.Keys(), "additionalProperties", false))
	}
	return py.NewObject("anyOf", options)
}

// Only narrows the files that one tool of a schema may name.
func Only(schema *py.Object, tool string, paths []string) *py.Object {
	options, _ := schema.Get("anyOf").([]any)
	for _, option := range options {
		props, _ := option.(*py.Object).Get("properties").(*py.Object)
		if name, _ := props.Get("tool").(*py.Object); name != nil && name.Get("const") == tool {
			props.Set("path", py.NewObject("type", "string", "enum", paths))
		}
	}
	return schema
}

// MaxCommand and MaxNote are the most characters of a command and of a note in a Short schema. Of 124 commands that models
// ran in recorded runs the longest had 149 characters; what is longer than a command can be is prose in the wrong place.
const (
	MaxCommand = 1000
	MaxNote    = 500
)

// Short gives the texts of an action that have no limit of their own one: the command of run and the text of note. File content
// is not in an action, so with it an action has a largest size (command: the most characters of a command), and a model that talks on inside a field is ended by the format.
func Short(schema *py.Object, command int) *py.Object {
	options, _ := schema.Get("anyOf").([]any)
	for _, option := range options {
		props, _ := option.(*py.Object).Get("properties").(*py.Object)
		for name, most := range map[string]int{"command": command, "text": MaxNote} {
			if field, there := props.Get(name).(*py.Object); there {
				field.Set("maxLength", most)
			}
		}
	}
	return schema
}

// Action is a valid one: Tool is one of Tools and all its arguments are there. The keys keep the order in which they came.
type Action struct {
	Tool    string
	Partial bool // the content was cut off
	fields  *py.Object
}

// New makes an action from key, value, key, value, ...
func New(tool, thought string, pairs ...string) *Action {
	a := &Action{Tool: tool, fields: py.NewObject("tool", tool, "thought", thought)}
	for i := 0; i+1 < len(pairs); i += 2 {
		a.Set(pairs[i], pairs[i+1])
	}
	return a
}

// Get is an argument, "thought" or "content"; "" when it is not there. Numbers are text too.
func (a *Action) Get(name string) string { return a.fields.String(name) }

func (a *Action) Has(name string) bool { return a.fields.Has(name) }

func (a *Action) Set(name, value string) { a.fields.Set(name, value) }

// Int is false when the argument is missing or no whole number.
func (a *Action) Int(name string) (int, bool) {
	n, err := strconv.Atoi(py.Strip(a.Get(name)))
	return n, err == nil
}

// JSONValue is the action as the model could have written it, without Partial.
func (a *Action) JSONValue() any { return a.fields }

var aliases = map[string]string{
	"bash": "run", "shell": "run", "sh": "run", "execute": "run", "exec": "run", "run_command": "run", "terminal": "run",
	"execute_bash": "run", "read": "read_file", "cat": "read_file", "open": "read_file", "view": "read_file", "view_file": "read_file",
	"write": "write_file", "create": "write_file", "create_file": "write_file", "save_file": "write_file", "edit": "write_file",
	"edit_file": "write_file", "remove": "delete", "rm": "delete", "delete_file": "delete", "remove_file": "delete",
	"replace_lines": "edit_lines", "append": "append_file", "remember": "note", "finish": "done", "complete": "done", "stop": "done",
	"submit": "done",
	"mv":     "move", "rename": "move", "move_file": "move", "rename_file": "move", "move_folder": "move", "cp": "copy", "copy_file": "copy", "duplicate": "copy",
}

// Writing finds a call that may bring the content of a file with it, in any of the shapes and names that Parse takes. A file can be long.
var Writing = regexp.MustCompile(calls(Writes))

// calls is the pattern of a call of one of these tools, in quotes of either kind.
func calls(of func(tool string) bool) string {
	var names []string
	for _, tool := range Tools {
		if of(tool.Name) {
			names = append(names, tool.Name)
		}
	}
	for other, name := range aliases {
		if of(name) {
			names = append(names, other)
		}
	}
	slices.Sort(names)
	return `["'](?:tool|name|tool_name|action|function)["']\s*:\s*["']\s*(?i:` + strings.Join(names, "|") + `)\s*["']`
}

var fieldNames = map[string]string{
	"cmd": "command", "code": "content", "file": "path", "file_path": "path", "filename": "path", "filepath": "path",
	"text": "content", "contents": "content", "start": "first", "end": "last", "note": "text", "script": "command",
	"from": "path", "src": "path", "source": "path", "from_path": "path", "old": "path", "old_path": "path", "source_path": "path", "old_name": "path",
	"dest": "to", "destination": "to", "dst": "to", "target": "to", "to_path": "to", "new": "to", "new_path": "to", "new_name": "to", "destination_path": "to",
	"target_path": "to",
}
