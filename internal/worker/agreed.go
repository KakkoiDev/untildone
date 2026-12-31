package worker

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/actions"
	"github.com/KakkoiDev/untildone/internal/py"
)

// The rule agreed-parts. The parts of a program are written one after the other, each from one sentence of the plan. A 40B model wrote a
// parser whose first line said that it takes the tokens, and whose code took the text; the main program gave it the tokens, and 55 turns
// did not mend it. Now the model is asked once, before anything is written, what each file has for the others: the line that begins each
// function, what goes in, what comes out. Every step of the program sees that, and the check of a part looks whether the names are there.
//
// Only with a window that has room for it: a small model keeps the short plan.

const (
	roomToAgree  = 16384
	mostAgreed   = 5000 // characters
	mostOffers   = 8
	manyParts    = 8
	agreedHeader = "WHAT THE PARTS AGREED ON (keep to these names, to what goes in and to what comes out)\n"
)

// numberInFront: asked for "the line that begins it", a 40B model gave "1 def tokenize(source)", with the number of the line.
var numberInFront = regexp.MustCompile(`^\d+[:.)]?\s+`)

var (
	beginsPython = regexp.MustCompile(`^(?:async )?(?:def|class) (\w+)`)
	beginsMethod = regexp.MustCompile(`^(?:async )?def (\w+)\(\s*(?:self|cls)\b`)
)

type agreement struct {
	text  string
	names map[string][]string // for each file what it must define
	in    map[string]bool     // those of the names that are methods: they stand in a class
}

// agree asks how the parts fit together. The zero value when the model does not say it for every part.
func (w *Worker) agree(parts []part, program string) (a agreement) {
	if ruleOff("agreed-parts") || w.cfg.Ctx < roomToAgree || len(parts) == 0 || len(parts) > manyParts {
		return a
	}
	var files, rows []string
	for _, p := range parts {
		files = append(files, p.key)
		rows = append(rows, py.Head(firstLine(p.do), 200))
	}
	offer := object(py.NewObject("line", text(5, 120), "takes", text(2, 160), "gives", text(2, 160)))
	one := object(py.NewObject("file", oneOf(files...), "offers", py.NewObject("type", "array", "items", offer, "minItems", 1, "maxItems", mostOffers)))
	shape := object(py.NewObject("data", text(20, 1200), "parts", py.NewObject("type", "array", "items", one, "minItems", len(files), "maxItems", len(files))))
	begins := "`function area(width, height)`"
	if strings.HasSuffix(program, ".py") {
		begins = "`def area(width, height):`"
	}
	prompt := fmt.Sprintf("TASK\n%s\n\nThe program is made in these files, one after the other, and each is written by somebody who sees only the task and this agreement:\n%s\n"+
		"- Write %s: it is started by the user, and calls the others.\n\nAgree on how the files fit together. `data` says what the things look like that go from one file to "+
		"another: the exact name of every field, and every kind there is. In `parts`, give for each file in `offers` every function or class that another file uses: `line` is "+
		"the line of code that begins it, like "+begins+", `takes` is what goes in, `gives` is what comes out or how it says that something is wrong. What one file gives must "+
		"be just what the next one takes. A function knows only what goes in: when it needs the database, an open file or anything else, that is one of its "+
		"parameters. As few functions as will do. Do not write the code.", clipHead(w.state.Goal, 6000), bullets(rows), program)
	for value := range w.forms(request{brief: true}, prompt, shape, 3) {
		if a = agreementOf(value, files); a.text != "" {
			break
		}
	}
	w.log("agreed", "parts", files, "text", a.text)
	return a
}

func agreementOf(value *py.Object, files []string) agreement {
	a, said := agreement{names: map[string][]string{}, in: map[string]bool{}}, map[string][]string{}
	list, _ := value.Get("parts").([]any)
	for _, one := range list {
		row, _ := one.(*py.Object)
		name := words(row.Get("file"))
		offers, _ := row.Get("offers").([]any)
		for _, o := range offers {
			offer, _ := o.(*py.Object)
			line := numberInFront.ReplaceAllString(strings.TrimRight(oneLine(words(offer.Get("line"))), " :"), "")
			if line == "" || !slices.Contains(files, name) {
				continue
			}
			if strings.HasSuffix(name, ".py") {
				m := beginsPython.FindStringSubmatch(line)
				if m == nil {
					continue // "tokenizer" says neither how it is called nor what it gets
				}
				if !slices.Contains(a.names[name], m[1]) {
					a.names[name] = append(a.names[name], m[1])
					a.in[name+" "+m[1]] = beginsMethod.MatchString(line)
				}
			}
			said[name] = append(said[name], fmt.Sprintf("  %s\n    takes: %s\n    gives: %s", line, oneLine(words(offer.Get("takes"))), oneLine(words(offer.Get("gives")))))
		}
	}
	rows := []string{"The data: " + words(value.Get("data"))}
	for _, name := range files {
		if len(said[name]) == 0 {
			return agreement{} // half an agreement misleads
		}
		rows = append(rows, name+"\n"+strings.Join(said[name], "\n"))
	}
	a.text = clipHead(strings.Join(rows, "\n"), mostAgreed)
	return a
}

// defines is the part of a check that looks whether a file has what was agreed on.
func (a agreement) defines(file string) (check string) {
	for _, name := range a.names[file] {
		before := ""
		if a.in[file+" "+name] {
			before = "[[:space:]]*"
		}
		check += fmt.Sprintf(" && grep -qE '^%s(async )?(def|class) %s([^[:alnum:]_]|$)' %s", before, name, py.Quote(file))
	}
	return check
}

const modulesOfPython = `import sys
known = getattr(sys, "stdlib_module_names", None)
if known is None: # before Python 3.10, which a Mac has
    import os, pkgutil
    home = os.path.dirname(os.__file__)
    known = {m.name for m in pkgutil.iter_modules([home, os.path.join(home, "lib-dynload")])} | set(sys.builtin_module_names)
print(*known)`

// ownNames gives another name to a new Python file that is called like a module of Python (the rule own-names). In a folder with an
// ast.py even `python3 -m py_compile` breaks: a 40B model wrote that file 15 times in 13 minutes, and at last one that loads the real one.
// A name that the task says stays.
func (w *Worker) ownNames(steps []part, program string) {
	if ruleOff("own-names") || program == "" || !strings.HasSuffix(program, ".py") {
		return
	}
	printed, err := exec.Command("python3", "-I", "-c", modulesOfPython).Output()
	if err != nil {
		return
	}
	taken := strings.Fields(string(printed))
	for n, s := range steps {
		stem, isPython := strings.CutSuffix(s.key, ".py")
		if !isPython || s.given != "" || s.key == program || strings.Contains(stem, "/") || !slices.Contains(taken, stem) || strings.Contains(w.state.Goal, s.key) {
			continue
		}
		name := strings.TrimSuffix(filepath.Base(program), ".py") + "_" + s.key
		old := py.Compile(`(?<![\w./-])` + py.Escape(s.key) + `(?![\w/-])`)
		for at := range steps {
			steps[at].do = old.Sub(name, steps[at].do)
		}
		w.log("renamed", "from", s.key, "to", name)
		steps[n].key = name
	}
}

// leaked is the end of a tool call as some models were trained to write it. Asked for JSON, a 40B model wrote it into the values
// ("path": "parser.py</arg_value></tool_call><tool_call>read_file"), 20 times in one run, and no such file was found.
var leaked = regexp.MustCompile(`(?s)</?(?:arg_value|arg_key|tool_call)>.*`)

// unleaked takes that off (the rule own-markup). The content of a file stays as it is.
func unleaked(action *actions.Action) {
	if action == nil || ruleOff("own-markup") {
		return
	}
	names, _ := actions.Args(action.Tool)
	for _, name := range names {
		if value := action.Get(name); name != "content" && leaked.MatchString(value) {
			if value = strings.TrimSpace(leaked.ReplaceAllString(value, "")); value != "" {
				action.Set(name, value)
			}
		}
	}
}

func oneLine(text string) string { return strings.Join(strings.Fields(text), " ") }
