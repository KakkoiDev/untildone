package worker

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/KakkoiDev/untildone/internal/py"
)

// The rule looked-up. Once the spelling of a Blood program is right, what stops a small model is the library: of 25 refusals that
// a 4B model was asked to repair, 9 were a type that did not fit, 7 a method that does not exist (`.pad_left`, `.collect`) and 4 a
// name that is not bound (`std.mem.repeat`). It guessed, the compiler refused, it guessed again: for `std.text.repeat(' ', pad)` it
// went round six times in two runs, and never saw how the function is declared.
//
// The tools of the language know that: `blood show --sig NAME` prints the declaration in a tenth of a second, and for a name that
// does not exist the names that are near. So the harness looks up what the refused line and the words of the compiler name, and
// shows the declarations with the refusal. The model is not asked to remember a library that it has never seen.

var (
	stdName  = py.Compile(`\bstd(?:\.[A-Za-z_]\w*)+`)
	noMethod = py.Compile("no method `\\.(\\w+)` on `([^`]+)`")
	declared = py.Compile(`^(?:\s*\d+ \| )?(pub fn \S.*)$`)
	noSuch   = py.Compile("^error: not found: definition `([^`]+)`")
	nearest  = py.Compile(`did you mean:? ([^?]+)\?`)
	numeric  = py.Compile(`^[iuf](?:8|16|32|64|size)$`)
	wordOnly = py.Compile(`\w+`)
)

// What the compiler says without saying how. "expected `str`, found `u64`" was 15 of 88 refusals that a 4B model was asked to
// repair, more than any other: it wrote `text + number` and `out.push(number)` as in other languages, and the compiler names the
// two types and no way from one to the other. These two ways were run with Blood 0.0.25 before they were written here.
var (
	textWanted   = py.Compile("expected `str`, found `[iuf](?:8|16|32|64|size)`")
	byteFound    = py.Compile("expected `str`, found `u8`")
	numberWanted = py.Compile("expected `[iu](?:8|16|32|64|size)`, found `str`")
)

const (
	numberToText = "In Blood a number becomes text inside a string: `\"${n}\"`. So `out.push(\"${n}\")`, and `\"${name} ${n}\"` joins a text and a number (there is no `+` for text)."
	// "${c}" was the advice here too, and it compiles: of `x, y` it made 1204432121. A 40B model that had the right idea followed it.
	byteToText = "A `u8` is one byte of a text, as `s.byte(i)` gives it. Do not write `\"${c}\"`: that is its number (120 for x). `s.push_byte(c)` appends it as the character, " +
		"but only ASCII. So that every text is right: `let s = std.bytes.Bytes.new()`, `s.push_byte(c)`, and at the end `s.to_str()?`."
	textToNumber = "In Blood a text is read as a number with `std.num.parse_u64(s)?`."
)

// mostLooked: so many names are looked up for one refusal, and so many lines are shown.
const mostLooked, mostShown = 6, 8

// homeOf is where the functions of a type live: `line.pad_left(3)` on a str is `std.text.pad_left(line, 3)`.
func homeOf(kind string) string {
	kind, _, _ = strings.Cut(kind, "<")
	switch {
	case kind == "str":
		return "std.text"
	case numeric.Fullmatch(kind) != nil:
		return "std." + kind
	case kind == "Vec" || kind == "Map" || kind == "Set":
		return "std." + kind
	case strings.HasPrefix(kind, "std."):
		return kind
	}
	return ""
}

// namesIn: what the words of the compiler and the line that it refused name of the library.
func namesIn(says, line string) []string {
	var names []string
	add := func(name string) {
		if !slices.Contains(names, name) && strings.Count(name, ".") >= 2 && len(names) < mostLooked {
			names = append(names, name)
		}
	}
	if method := noMethod.Search(says); method != nil {
		if home := homeOf(method.Group(2)); home != "" {
			add(home + "." + method.Group(1))
		}
	}
	first, _, _ := strings.Cut(says, "\n")
	before, meant, _ := strings.Cut(first, "did you mean")
	for _, name := range append(stdName.FindAll(before), firstOf(stdName.FindAll(meant), 2)...) { // and what the compiler itself thinks of
		add(name)
	}
	var code strings.Builder // not what a string or a comment of the line says
	inCode(line, func(part string) string { code.WriteString(part + " "); return part })
	for _, name := range stdName.FindAll(code.String()) {
		add(name)
	}
	return names
}

// shows asks the tools of Blood for declarations. A name that does not exist is answered with the names that are near.
func shows(names []string) (found []string, near map[string][]string) {
	if len(names) == 0 {
		return nil, nil
	}
	near = map[string][]string{}
	for _, line := range py.Splitlines(inBook(append([]string{"show", "--sig"}, names...)...)) {
		if is := declared.Search(line); is != nil {
			found = append(found, py.Head(is.Group(1), 200))
		} else if no := noSuch.Search(line); no != nil {
			near[no.Group(1)] = []string{}
			if like := nearest.Search(line); like != nil {
				home := no.Group(1)[:strings.LastIndex(no.Group(1), ".")]
				for _, name := range strings.Split(like.Group(1), ",") {
					if name = py.Strip(name); strings.HasPrefix(name, home+".") { // what is near in another corner of the library is noise
						near[no.Group(1)] = append(near[no.Group(1)], name)
					}
				}
			}
		}
	}
	return found, near
}

// inBook runs one of the tools of Blood that read the library; they want a package around them.
func inBook(args ...string) string {
	folder, err := os.MkdirTemp("", "untildone-blood-")
	if err != nil {
		return ""
	}
	defer os.RemoveAll(folder)
	if os.WriteFile(filepath.Join(folder, "package.blood"), []byte("Package { name: \"book\" }\n"), 0o666) != nil {
		return ""
	}
	limit, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	ask := exec.CommandContext(limit, "blood", args...)
	ask.Dir = folder
	out, _ := ask.CombinedOutput() // `show` ends with 1 when one name is not found, and has printed the others
	return string(out)
}

// alike: what the home of a name that does not exist has with a word of that name in it: for `std.text.pad_left`, the functions of
// std.text with `pad` in their names. Each comes with the line that the library says of it, which often holds an example.
func alike(name string) []string {
	cut := strings.LastIndex(name, ".")
	home, last := name[:cut], name[cut+1:]
	for _, word := range strings.Split(last, "_") {
		if len(word) < 3 || wordOnly.Fullmatch(word) == nil {
			continue
		}
		var out []string
		here := false
		for _, line := range py.Splitlines(inBook("map", home+".*"+word+"*", "--limit", "4")) {
			if strings.HasPrefix(line, "// ") {
				here = strings.HasSuffix(line, " — "+home) // not the functions of a type inside it
			} else if here && strings.HasPrefix(line, "pub fn ") {
				out = append(out, py.Head("pub fn "+home+"."+strings.TrimPrefix(line, "pub fn "), 260))
			}
		}
		if len(out) > 0 {
			return firstOf(out, 3)
		}
	}
	return nil
}

// lookedUp is what the library of Blood says of the names in a refusal: to be shown with it. "" when there is nothing.
func (w *Worker) lookedUp(at *refusal, line string) string {
	if at == nil || ruleOff("looked-up") || !runsBlood() || !isBlood(at.file) || !w.hasBlood() {
		return ""
	}
	names := namesIn(at.says, line)
	way := waysOf(at.says, line)
	if way != "" {
		// said already
	} else if byteFound.Search(at.says) != nil && !ruleOff("byte-is-text") {
		way = byteToText
	} else if textWanted.Search(at.says) != nil {
		way = numberToText
	} else if numberWanted.Search(at.says) != nil {
		way = textToNumber
		if !slices.Contains(names, "std.num.parse_u64") {
			names = append(names, "std.num.parse_u64")
		}
	}
	key := way + strings.Join(calls.FindAll(line), " ") + strings.Join(names, " ") + strings.Join(libraryType.FindAll(at.says), " ")
	if text, known := w.looked[key]; known {
		return text
	}
	found, near := shows(names)
	for _, one := range signatures(at.says, line) {
		if !slices.Contains(found, one) {
			found = append(found, one)
		}
	}
	var out, others, there []string
	for _, name := range names {
		like, missing := near[name]
		if !missing {
			continue
		}
		out = append(out, "There is no `"+name+"` in Blood.")
		if len(like) == 0 {
			there = append(there, alike(name)...)
		}
		others = append(others, firstOf(like, 3)...)
	}
	more, _ := shows(firstOf(others, mostLooked))
	if there = append(more, there...); len(there) > 0 {
		out = append(out, "What there is:")
	}
	found = append(there, found...)
	out = append(out, found...)
	text := ""
	if len(found) > 0 || len(out) > 0 {
		text = "The library of Blood declares (`blood show --sig NAME` prints this):\n" + strings.Join(firstOf(out, mostShown), "\n")
	}
	if made := shapes(at.says); len(made) > 0 {
		text = py.Strip(text + "\n" + strings.Join(made, "\n"))
	}
	if way != "" {
		text = py.Strip(way + "\n\n" + text)
	}
	if w.looked == nil {
		w.looked = map[string]string{}
	}
	w.looked[key] = text
	return text
}

// library is lookedUp for what a check printed.
func (w *Worker) library(printed string) string {
	at := refusedAt(printed)
	if at == nil || !isBlood(at.file) {
		return ""
	}
	if filepath.IsAbs(at.file) {
		at.file = w.space.Rel(at.file)
	}
	full, err := w.space.Resolve(at.file)
	if err != nil {
		return ""
	}
	text, err := py.ReadText(full)
	lines := py.Splitlines(text)
	if err != nil || at.line > len(lines) {
		return ""
	}
	return w.lookedUp(at, lines[at.line-1])
}
