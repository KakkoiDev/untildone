package plan

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/actions"
	"github.com/KakkoiDev/untildone/internal/guard"
	"github.com/KakkoiDev/untildone/internal/llm"
	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/worker"
)

// What the model is asked. Every answer is an object of a fixed shape, and only a proposal.

func text(most int) *py.Object {
	return py.NewObject("type", "string", "minLength", 1, "maxLength", most)
}

func list(item *py.Object, least, most int) *py.Object {
	return py.NewObject("type", "array", "items", item, "minItems", least, "maxItems", most)
}

func object(pairs ...any) *py.Object {
	properties := py.NewObject(pairs...)
	return py.NewObject("type", "object", "properties", properties, "required", properties.Keys(), "additionalProperties", false)
}

// ask gives the first answer that take can use; false: there was none in three tries. The prompt gets the room there is for text from
// the web, which goes first when the server says that the question is too long.
func (e *Engine) ask(ctx context.Context, what string, shape *py.Object, prompt func(room int) string, take func(*py.Object) bool) (bool, error) {
	room := e.Room
	for try := range mostTries {
		said, err := e.Ask(ctx, prompt(room), shape, try)
		var long llm.ContextOverflow
		if errors.As(err, &long) {
			said, room = "(no answer: "+long.Reason+")", 0
		} else if err != nil {
			return false, err
		}
		e.State.Proposals = append(e.State.Proposals, Said{e.time(), what, said})
		if err := e.keep("proposal", "to", what, "text", said); err != nil {
			return false, err
		}
		if found := actions.FirstObject(said); found.Len() > 0 && take(found) {
			return true, nil
		}
	}
	return false, nil
}

// lines are the usable texts of a list: one line each, no empty ones, none twice, and not the "..." of the example in the question.
func lines(value any, most int) []string {
	out := []string{}
	items, _ := value.([]any)
	for _, item := range items {
		one, _ := item.(string)
		if one = py.Head(oneLine(one), 300); strings.Trim(one, ". …") != "" && !slices.Contains(out, one) && len(out) < most {
			out = append(out, one)
		}
	}
	return out
}

// about is what the person has said and confirmed so far. It comes first in every question.
func (e *Engine) about() string { return e.said(clip) }

func (e *Engine) said(clip func(text string, most int) string) string {
	s := e.State
	out := "THE PROBLEM, in the words of the person\n" + clip(s.Problem, 4000) + "\n"
	if len(s.Wrong) > 0 {
		out += "\nCORRECTIONS OF THE PERSON (where they differ from the text above, they are right)\n- " + clip(strings.Join(s.Wrong, "\n- "), 2000) + "\n"
	}
	if s.On != "" && s.Restated != nil && !s.OwnWords {
		out += "\nWHAT IS MEANT (the person has confirmed it)\n" + strings.Join(append(slices.Clone(s.Restated.Understanding), s.Restated.Assumptions...), "\n") + "\n"
	}
	for _, one := range s.Asked {
		if one.Answer != "" {
			out += fmt.Sprintf("\nQuestion: %s\nAnswer of the person: %s\n", one.Question, clip(one.Answer, 1000))
		}
	}
	if s.Chosen > 0 {
		out += fmt.Sprintf("\nTHE WAY THAT THE PERSON HAS CHOSEN\n%s: %s\n", s.Options[s.Chosen-1].Name, s.Options[s.Chosen-1].How)
	}
	return out + "\n"
}

func (e *Engine) restate(ctx context.Context) (bool, error) {
	shape := object("understanding", list(text(250), 1, 5), "assumptions", list(text(250), 0, 5), "questions", list(text(250), 0, 3))
	return e.ask(ctx, "understanding", shape, func(int) string {
		return e.about() + "Say back what the person wants, so that they can see whether you understood it. Do not solve it yet.\n" +
			"`understanding`: at most 5 short sentences in plain words. What goes in, what comes out, what it is for.\n" +
			"`assumptions`: what you take for granted although the person did not say it.\n" +
			"`questions`: at most 3, only those whose answer changes what has to be built. An empty list when all is clear.\n" +
			"Write in the language of the person. Reply like this:\n" +
			`{"understanding": ["..."], "assumptions": ["..."], "questions": ["..."]}`
	}, func(found *py.Object) bool {
		r := Restated{lines(found.Get("understanding"), 5), lines(found.Get("assumptions"), 5), lines(found.Get("questions"), 3)}
		if len(r.Understanding) == 0 {
			return false
		}
		e.State.Restated = &r
		return true
	})
}

// queries are the words that are sent to the search engine.
func (e *Engine) queries(ctx context.Context) (out []string, err error) {
	good, err := e.ask(ctx, "queries", object("queries", list(text(60), 1, mostQueries)), func(int) string {
		hint := ""
		if e.State.Hint != "" {
			hint = "The person wants other ways than those found before. They say: " + e.State.Hint + "\n"
		}
		return e.about() + hint + "Which keywords find ready projects that solve this? Give 1 to 3 searches in English, each about another way. A search is 2 or 3 plain keywords: " +
			"the thing, and the language or platform, as `ocr python`. No sentences, no filler such as library, tool, best or how to, no year. " +
			"No names of persons and nothing private.\nReply like this:\n" + `{"queries": ["..."]}`
	}, func(found *py.Object) bool {
		out = nil
		for _, query := range lines(found.Get("queries"), mostQueries) {
			if query = keywords(query); query != "" && !slices.Contains(out, query) {
				out = append(out, query)
			}
		}
		return len(out) > 0
	})
	if err == nil && !good {
		e.Say("The model gave no words to search for, so I search with yours.")
		if query := keywords(e.State.Hint + " " + e.State.Problem); query != "" {
			out = []string{query}
		}
	}
	return out, err
}

var filler = strings.Fields("a an the and or of to for from in on with that this it is are be i we you my our me have has want wants need needs please can how what " +
	"best good library libraries tool tools simple easy write make create build")

var year = regexp.MustCompile(`^20\d\d$`)

// keywords are the first four words of a search that say something. The search for projects on GitHub wants few: "ocr python" finds the
// big ones, "ocr python library" hides them, and a sentence finds nothing.
func keywords(query string) string {
	var out []string
	for _, word := range strings.Fields(query) {
		word = strings.Trim(word, `.,;:!?"'()`+"`")
		if word != "" && !slices.Contains(filler, strings.ToLower(word)) && !year.MatchString(word) && len(out) < 4 {
			out = append(out, word)
		}
	}
	return strings.Join(out, " ")
}

func (e *Engine) propose(ctx context.Context) (bool, error) {
	before := []string{}
	for _, option := range e.State.Options {
		before = append(before, option.Name)
	}
	fields := []any{"name", text(80), "how", text(300), "needs", list(text(40), 0, 5), "risk", text(250)}
	example := `{"options": [{"name": "...", "how": "...", "needs": ["python3"], "risk": "..."`
	sources := ""
	if len(e.State.Research.Found) > 0 {
		addresses := []string{}
		for _, one := range e.State.Research.Found {
			addresses = append(addresses, one.URL)
		}
		fields = append(fields, "sources", list(py.NewObject("type", "string", "enum", addresses), 0, 3))
		example += `, "sources": ["` + addresses[0] + `"]`
		sources = "Stars and the date of the last change say how alive a project is: prefer one with many stars and a change this year, and none that is archived.\n" +
			"`sources`: the addresses from the text above that say so. No other addresses.\n"
	}
	return e.ask(ctx, "options", object("options", list(object(fields...), 1, 3)), func(room int) string {
		out := e.about() + e.fromWeb(room)
		if e.State.Hint != "" {
			out += "The person wants other ways than these: " + strings.Join(before, ", ") + ". They say: " + e.State.Hint + "\n"
		}
		return out + "Propose 2 or 3 different ways to solve the problem on the computer of the person, the simplest first.\n" +
			"`name`: a few words. `how`: one sentence that says how it works.\n" +
			"`needs`: the names of the programs and Python modules that have to be installed for it, each name alone, as `tesseract`.\n" +
			"`risk`: one sentence that says what could go wrong.\n" + sources + "Reply like this:\n" + example + "}]}"
	}, func(found *py.Object) bool {
		var options []Option
		items, _ := found.Get("options").([]any)
		for _, item := range items {
			row, _ := item.(*py.Object)
			o := Option{Name: py.Head(oneLine(row.String("name")), 100), How: py.Head(oneLine(row.String("how")), 400), Risk: py.Head(oneLine(row.String("risk")), 400),
				Sources: []string{}, Needs: []Need{}}
			if strings.Trim(o.Name, ". ") == "" || strings.Trim(o.How, ". ") == "" || len(options) == 3 {
				continue
			}
			if risky := guard.Risky(o.Name + "\n" + o.How); risky != "" {
				e.Say("One way was left out, because it had a dangerous command in it: " + risky)
				continue
			}
			for _, name := range lines(row.Get("needs"), 8) {
				if one(name, []string{"none", "nothing", "n/a"}) {
					continue
				}
				o.Needs = append(o.Needs, e.look(ctx, name))
			}
			for _, address := range lines(row.Get("sources"), 5) {
				if e.known(address) {
					o.Sources = append(o.Sources, address)
				} else {
					o.Dropped++
				}
			}
			options = append(options, o)
		}
		if len(options) > 0 {
			e.State.Options = options
		}
		return len(options) > 0
	})
}

func (e *Engine) steps(ctx context.Context) (bool, error) {
	shape := object("steps", list(object("text", text(300), "file", text(80)), 1, 8))
	tries := 0
	return e.ask(ctx, "checklist", shape, func(int) string {
		// No name of a file as an example here: an 8B model took the `sum.py` of this question as the answer, for a program that counts
		// words, and its step said only "Create a file named sum.py."
		again := ""
		if tries++; tries > 1 {
			again = "Your last reply had a step that only named its file. Say in each `text` what the file must do.\n"
		}
		return e.about() + "FILES NOW\n" + e.Files() + "\n\n" +
			"Split the work into small steps for a beginner who does them one after the other. Each step makes ONE file; as few steps as possible.\n" +
			"`file`: a short name of your own for the file that the step writes, one that fits THIS problem, with its ending.\n" +
			"`text`: one sentence that says what this file must do, in the words of the problem: what it takes in and what it gives out.\n" +
			"No steps for planning, for reading, for testing or for installing.\n" + again + "Reply like this:\n" + `{"steps": [{"text": "...", "file": "..."}]}`
	}, func(found *py.Object) bool {
		var steps []Step
		items, _ := found.Get("steps").([]any)
		for _, item := range items {
			row, _ := item.(*py.Object)
			step := Step{Text: py.Head(oneLine(row.String("text")), 500)}
			if strings.Trim(step.Text, ". ") == "" || len(steps) == 12 {
				continue
			}
			if file := filepath.Clean(oneLine(row.String("file"))); isName(file) {
				if step.File = file; !strings.Contains(step.Text, file) {
					step.Text = "Write " + file + ": " + step.Text
				}
			} else {
				step.File = e.fileIn(step.Text, "")
			}
			steps = append(steps, step)
		}
		steps = onePerFile(steps)
		// A step that says nothing but the name of its file is asked for once more. If it stays so, it gets the words of the way that the
		// person has chosen: a checklist is read by a person, and "Create a file named x.py" tells them nothing to say yes to.
		for n, step := range steps {
			if !saysNothing(step) {
				continue
			}
			if tries < mostTries {
				return false
			}
			if e.State.Chosen > 0 && step.File != "" {
				steps[n].Text = "Write " + step.File + ": " + e.State.Options[e.State.Chosen-1].How
			}
		}
		if len(steps) > 0 {
			e.State.Steps = steps
		}
		return len(steps) > 0
	})
}

// onePerFile joins the steps that the model gave for one file. Real, with an 8B model: eight steps for one program, "Converts all words
// to lowercase", "Uses a dictionary to count": parts of one piece of work, and none of them can be tested alone, because a test runs the
// whole program. The person can still add a second step for a file by hand.
func onePerFile(steps []Step) (out []Step) {
	at := map[string]int{}
	for _, step := range steps {
		n, seen := at[step.File]
		if step.File == "" || !seen {
			at[step.File] = len(out)
			out = append(out, step)
			continue
		}
		more := strings.TrimLeft(strings.TrimPrefix(strings.TrimPrefix(step.Text, "Write "), step.File), ": ")
		if joined := strings.TrimRight(out[n].Text, " ") + " " + more; more != "" && !strings.Contains(out[n].Text, more) && len(joined) <= 500 {
			out[n].Text = joined
		}
	}
	return out
}

var onlyMakes = regexp.MustCompile(`(?i)\b(?:write|create|make|add|build|generate|save|a|an|the|new|file|script|program|named|called|python|code|for|it|this)\b`)

// saysNothing: without the name of its file and the words for making one, fewer than three words are left.
func saysNothing(step Step) bool {
	rest := step.Text
	if step.File != "" {
		rest = strings.ReplaceAll(rest, step.File, " ")
	}
	words := 0
	for _, word := range regexp.MustCompile(`[\pL\pM\pN]{2,}`).FindAllString(onlyMakes.ReplaceAllString(rest, " "), -1) {
		words++
		if noBlanks.MatchString(word) { // about three letters are a word there
			words += (py.Len(word) - 1) / 3
		}
	}
	return words < 3
}

// noBlanks: writing without blanks between the words. A whole sentence in Japanese counted as one word, so it "said nothing".
var noBlanks = regexp.MustCompile(`[\p{Han}\p{Hiragana}\p{Katakana}\p{Thai}\p{Lao}\p{Khmer}\p{Myanmar}]`)

var (
	ending    = regexp.MustCompile(`^[^\s*?"'<>|]*\.[A-Za-z][A-Za-z0-9]{0,9}$|^([^\s]*/)?(Makefile|Dockerfile|LICENSE)$`)
	fileNames = regexp.MustCompile(`[\pL\pM\pN_./-]*\.[A-Za-z][A-Za-z0-9]{0,9}\b|\b(?:Makefile|Dockerfile|LICENSE)\b`)
	toWrite   = regexp.MustCompile(`(?i)\b(?:write|create|make|add|change|update|extend|build|save|put|generate)\b(?:\s+[\pL\pM\pN_-]+){0,3}[\s` + "`" + `'"]+$`)
)

// isName: the text is the name of a file in the project, and nothing else.
func isName(name string) bool {
	return ending.MatchString(name) && filepath.IsLocal(name) && !strings.HasPrefix(name, "-") && !strings.HasPrefix(name, ".untildone")
}

// fileIn is the file that a step makes, told by its words: the one it had before, the first after a word such as "write", else the
// first that is not there yet, else the first.
func (e *Engine) fileIn(words, before string) string {
	if before != "" && names(words, before) {
		for _, at := range fileNames.FindAllStringIndex(words, -1) {
			name := words[at[0]:at[1]]
			if filepath.Clean(name) == filepath.Clean(before) {
				break
			}
			if isName(name) && toWrite.MatchString(words[:at[0]]) && !e.there(name) { // "Write total.py: prints the sum as sum.py did"
				return name
			}
		}
		return before
	}
	var names []string
	for _, at := range fileNames.FindAllStringIndex(words, -1) {
		if name := words[at[0]:at[1]]; isName(name) && name != "e.g" && name != "i.e" {
			if toWrite.MatchString(words[:at[0]]) {
				return name
			}
			names = append(names, name)
		}
	}
	for _, name := range names {
		if !e.there(name) {
			return name
		}
	}
	if len(names) > 0 {
		return names[0]
	}
	return ""
}

// names says whether the words have this name in them, and not only a longer one: sum.py is not in src/sum.py, checksum.py or sum.pyw.
func names(words, name string) bool {
	return regexp.MustCompile(`(?:^|[^\pL\pN_./-])(?:\./)?` + py.Literal(name) + `(?:$|[^\pL\pN_./]|\.(?:$|[^\pL\pN]))`).MatchString(words)
}

// what a proposed command may be written with: no second command, nothing that the shell replaces
var plainCommand = regexp.MustCompile(`^[\pL\pN_./=:,@%+ '"<-]+$`)

// started is the command that the simple case needs.
func started(program, input string) string {
	command := worker.Runner(program) + " " + py.Quote(program)
	if input != "" {
		command += " " + py.Quote(input)
	}
	return command
}

// gives says whether a command hands this file to the program: `sum.py my orders.csv` names two others.
func gives(command, file string) bool {
	words, err := py.ShlexSplit(command)
	return err == nil && slices.ContainsFunc(words, func(word string) bool { return strings.Contains(word, file) })
}

// again is the command of an earlier example with another input; "" when the input is no word of its own in it.
func again(command, input, other string) string {
	all := regexp.MustCompile(`(?:^|[\s=<]|\./)(`+regexp.QuoteMeta(py.Quote(input))+`)(?:$|\s)`).FindAllStringSubmatchIndex(command, -1)
	if len(all) == 0 {
		return ""
	}
	at := all[len(all)-1]
	return command[:at[2]] + py.Quote(other) + command[at[3]:]
}

var (
	quotedPart = regexp.MustCompile(`'[^']*'|"(?:\\.|[^"\\])*"|\\.`)
	intoFile   = regexp.MustCompile(`(?:^|[^0-9>])1?>`) // 2> is only what goes wrong
)

// cannotStart says why no finished program could pass a test with this command: it fails before the work, as it must, and ever after.
func (e *Engine) cannotStart(command string) string {
	if intoFile.MatchString(quotedPart.ReplaceAllString(command, "x")) {
		return "with > the answer goes into a file, and only what is printed is compared"
	}
	words, err := py.ShlexSplit(command)
	if err != nil || len(words) == 0 {
		return ""
	}
	info := func(name string) (os.FileInfo, error) {
		if !filepath.IsAbs(name) {
			name = filepath.Join(e.root, name)
		}
		return os.Stat(name)
	}
	if strings.HasPrefix(words[0], "./") {
		if file, err := info(words[0]); err != nil || file.Mode()&0o111 == 0 {
			return words[0] + " is no file that can be started by its name alone"
		}
		return ""
	}
	if words = words[1:]; len(words) > 0 && words[0] == "run" { // blood run
		words = words[1:]
	}
	for n, word := range words {
		if word == "-m" || word == "-c" || word == "-e" {
			return ""
		}
		// what stands behind an option may be its value
		if strings.HasPrefix(word, "-") || n > 0 && worker.Runner(word) == "" {
			continue
		}
		program := filepath.Clean(word)
		if _, err := info(program); err == nil || slices.ContainsFunc(e.State.Steps, func(s Step) bool {
			return filepath.Clean(s.File) == program || strings.HasPrefix(filepath.Clean(s.File), program+"/")
		}) {
			return ""
		}
		return program + " is not there, and no step makes it"
	}
	return ""
}

func (e *Engine) proposeCommand(ctx context.Context, step Step) error {
	d := &e.State.Draft
	usual := started(step.File, d.InputFile)
	if d.InputFile == "" { // nothing to decide
		d.Command = usual
		return nil
	}
	if n := len(step.Tests); n > 0 && step.Tests[n-1].Input != "" { // the second example is started as the first was
		if d.Command = again(step.Tests[n-1].Command, step.Tests[n-1].Input, d.InputFile); d.Command != "" {
			return nil
		}
	}
	good, err := e.ask(ctx, "command", object("command", text(200)), func(int) string {
		return e.about() + "STEP\n" + step.Text + "\n\nWhen the step is finished, which command runs " + step.File + " on the file " + d.InputFile +
			", so that it prints its answer? Mostly it is one of these two:\n" + usual + "\n" + started(step.File, "") + " < " + py.Quote(d.InputFile) +
			"\nReply like this:\n" + string(py.Dumps(py.NewObject("command", usual), false))
	}, func(found *py.Object) bool {
		command := oneLine(found.String("command"))
		if rest, old := strings.CutPrefix(command, "python "); old {
			command = "python3 " + rest
		}
		_, known := worker.Compare(command, "x.out")
		if !known || !plainCommand.MatchString(command) || !strings.HasPrefix(command, worker.Runner(step.File)+" ") || !strings.Contains(command, step.File) ||
			!gives(command, d.InputFile) || e.cannotStart(command) != "" || strings.Count(command, "<") > 1 {
			return false
		}
		d.Command = command
		return true
	})
	if err == nil && !good {
		e.note("The model gave no usable command, so this is the usual one.")
		d.Command = usual
	}
	return err
}

func (e *Engine) proposeExample(ctx context.Context, step Step) (bool, error) {
	d, session := &e.State.Draft, false
	return e.ask(ctx, "example", object("input", py.NewObject("type", "string", "maxLength", 600), "output", text(600)), func(int) string {
		out := e.about() + "STEP\n" + step.Text + "\n\n"
		if len(d.Rejected) > 0 {
			out += "The person said that these examples are wrong. Give another one:\n" + clip(strings.Join(d.Rejected, "\n"), 1500) + "\n\n"
		}
		if d.Shows != nil {
			out += fmt.Sprintf("The example must show this case, which no example shows yet: %s\nThe person said about it: %s\n\n", d.Shows.Case, d.Shows.Words)
		}
		if session {
			out += "Your last `input` was a command that starts " + step.File + ". `input` is only what stands in the file that the program reads, and no command. " +
				"It is empty when the program reads no file.\n\n"
		}
		return out + "Give one small example for " + step.File + ". `input`: the complete text that goes in, 2 to 5 lines; empty when the program needs no input. " +
			"`output`: exactly what the finished program must print for this input, and nothing else. Choose an input that is so small that a person can work out the output in their head.\n" +
			"Reply like this:\n" + `{"input": "...", "output": "..."}`
	}, func(found *py.Object) bool {
		input, output := typedBack(found.String("input")), typedBack(found.String("output"))
		if strings.Trim(output, ". \n") == "" || strings.Trim(input, ".") == "" && input != "" {
			return false
		}
		if session = isSession(input, step.File); session {
			return false
		}
		d.Input, d.Output = input, output
		return true
	})
}

// isSession: the text is what somebody types to start the program, `$ ./convert.sh docs`, and not what the program is given. It would go into a
// file, and the program be started with that file: no right program could pass.
func isSession(input, program string) bool {
	if worker.RuleOff("no-session") {
		return false
	}
	name := `(?:[\w./-]*/)?` + regexp.QuoteMeta(filepath.Base(program)) + `(?:\s|$)`
	return regexp.MustCompile(`(?m)^\s*(?:[$%>]\s+` + name + `|(?:[$%>]\s*)?(?:(?:python3?|bash|sh|node|ruby|perl|php)\s+|\./)` + name + `)`).MatchString(input)
}

// typedBack: a small model often writes \\n in its JSON where a new line is meant. The person sees what became of it.
func typedBack(value string) string {
	if !strings.Contains(value, "\n") {
		value = strings.ReplaceAll(value, `\n`, "\n")
	}
	return strings.Trim(value, "\n")
}
