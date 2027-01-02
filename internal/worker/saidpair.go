package worker

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// The rule said-pair. Some tasks say to the letter what the example is: "example.out is what is printed for `bash example.sh`", "stock.txt for
// `python3 shop.py data stock`", "the folder expected has the pages that `python3 site.py source out` writes into the folder out". Nobody has to be
// asked about that. It was not seen in three of four projects, and the check was made up: one was so weak that nearly anything passed, one
// could never pass, and one looked for words in a part of the program.

const mostSaid = 8

// The rule wrapped-lines: an editor breaks a long line in the middle of a sentence. "want.txt is what is printed for" with the command on the next line said
// nothing, and a right program was UNPROVEN; "`python3 p.py` prints what is in notes.txt" with "sorted by name." on the next line was taken to its end
// at the break, and a right program was FAILED. A line goes on in the next one when that begins with a small word, or when it ends with one
// that ends no sentence, or within backticks.
var (
	goesOnWith = regexp.MustCompile(`^\s*[a-z]+(?:[\s,;:)]|\.?$|\.\s)`)
	endsOpen   = regexp.MustCompile(`(?i)(?:^|\s)(?:for|in|into|to|of|by|from|with|and|or|the|a|an|is|are|be|what|which|that|must|should|has|have|holds?|contains?|gets?|prints?|writes?|printed|written|exactly)\s*$`)
	notProse   = regexp.MustCompile("^\\s*(?:#|```)")
	endsThere  = regexp.MustCompile(`[.;:!?]\s*$`)
)

func unwrapped(text string) string {
	if ruleOff("wrapped-lines") {
		return text
	}
	var out []string
	fenced := false
	for _, line := range strings.Split(text, "\n") {
		fence := strings.HasPrefix(strings.TrimSpace(line), "```")
		if n := len(out) - 1; n >= 0 && !fenced && !fence && !notProse.MatchString(out[n]) && strings.TrimSpace(line) != "" && !itemBegins.MatchString(strings.TrimSpace(line)) {
			if last := out[n]; strings.Count(last, "`")%2 == 1 || endsOpen.MatchString(last) || strings.TrimSpace(last) != "" && !endsThere.MatchString(last) && goesOnWith.MatchString(line) {
				out[n] = strings.TrimRight(last, " \t") + " " + strings.TrimSpace(line)
				continue
			}
		}
		if out = append(out, line); fence {
			fenced = !fenced
		}
	}
	return strings.Join(out, "\n")
}

// In these patterns a name may have letters of every language: \w of Go's regexp is ASCII only, and no example was found in "größe.out is what is
// printed for `python3 total.py größe.txt`". \p{M}: an accent that is a character of its own, and the vowels of Hindi and Thai.
const (
	letter   = `\p{L}\p{M}\p{N}\x{200c}\x{200d}_`
	saidFile = `([` + letter + `./-]*[` + letter + `]\.\w{1,8})`
)

var (
	saidFor         = regexp.MustCompile(saidFile + "(?: (?:is|has|holds|shows) (?:what|the)\\b[^`.,;:]{0,50})? for `([^`\n]+)`")
	saidPrints      = regexp.MustCompile("`([^`\n]+)` (?:should |must |has to )?prints? (?:exactly )?(?:what is in |the text in |the content of )" + saidFile + "\\b")
	saidForNamed    = regexp.MustCompile("[`\"']" + saidFile + "[`\"'](?: (?:is|has|holds|shows) (?:what|the)\\b[^`.,;:]{0,50})? for `([^`\n]+)`")
	saidPrintsNamed = regexp.MustCompile("`([^`\n]+)` (?:should |must |has to )?prints? (?:exactly )?(?:what is in |the text in |the content of )[`\"']" + saidFile + "[`\"']")
	pathWhole       = regexp.MustCompile(`^[` + letter + `./-]+$`)
	isPrinted       = regexp.MustCompile(`(?i)\bprint(?:s|ed)?\b|\boutput\b`)
	// what a program writes into a folder is compared with a folder of the person
	folderRun = py.Compile(`rm -rf -- ('[^']*'|\S+) && (` + aStart + `) > /dev/null && diff -r ('[^']*'|\S+) \1(?= |$)`)
	// and what it writes into a file: "FILE is what must be in OUT", "`COMMAND` writes what is in FILE into OUT"
	saidInto = regexp.MustCompile(saidFile + ` is what (?:(?:must|should) be |is (?:written )?)(?:in|into|to) ` + saidFile + `\b|` +
		`\bwrites (?:exactly )?what is in ` + saidFile + ` (?:in)?to ` + saidFile + `\b`)
	writtenRun = py.Compile(`rm -f -- ('[^']*'|\S+) && (` + aStart + `) > /dev/null && (?:\{ cat \1 && echo; \} \|(?: sed| -e '[^']*')+ \| diff - <\(\{ cat |cat \1 \| diff -w -I '[^']*' - )('[^']*'|\S+?)(?:; echo; \}|(?= |$))`)
)

// saidCheck is the check that the task itself says for a program, or "".
func (w *Worker) saidCheck(program string) string {
	if ruleOff("said-pair") {
		return ""
	}
	var checks, kept []string
	var said [][2]string      // an answer, and the command that the task says for it
	told := map[string]bool{} // for these the task says how they come about, also when that is no command that can be taken
	add := func(name, command string) {
		told[filepath.Base(name)] = true
		answer, command := name, inKnownForm(command)
		start, both := strings.CutSuffix(command, " 2>&1") // the person says that the messages for standard error are in the answer too
		if both = both && !ruleOff("said-commands"); both {
			command = py.Strip(start)
		}
		if !w.exists(answer) {
			answer = w.theOneCalled(name)
		}
		inputs, good := w.startsProgram(command, program)
		if !good || answer == "" || !w.isOfPerson(answer) || !isFile(under(w.space.Root, answer)) || slices.Contains(inputs, answer) || w.ordered(answer) {
			return
		}
		check := w.sameAsShown(command, answer)
		if both && !strings.Contains(check, command+" 2>&1") {
			check = strings.Replace(check, command, command+" 2>&1", 1)
		}
		if !slices.Contains(checks, check) && len(checks) < mostSaid {
			checks, kept = append(checks, check), append(append(kept, answer), inputs...)
			if !both {
				said = append(said, [2]string{answer, command})
			}
		}
	}
	for _, paragraph := range strings.Split(unwrapped(w.state.Goal), "\n\n") {
		if isPrinted.MatchString(paragraph) {
			for _, m := range saidFor.FindAllStringSubmatch(paragraph, -1) {
				add(m[1], m[2])
			}
			for _, m := range saidForNamed.FindAllStringSubmatch(paragraph, -1) {
				if !ruleOff("said-commands") {
					add(m[1], m[2])
				}
			}
			for _, pair := range w.listedPairs(paragraph) {
				add(pair[0], pair[1])
			}
		}
		for _, m := range saidPrintsNamed.FindAllStringSubmatch(paragraph, -1) {
			if !ruleOff("said-commands") {
				add(m[2], m[1])
			}
		}
		for _, m := range saidPrints.FindAllStringSubmatchIndex(paragraph, -1) {
			if saidAll(paragraph[m[1]:]) {
				add(paragraph[m[4]:m[5]], paragraph[m[2]:m[3]])
			}
		}
	}
	for _, pair := range w.saidFiles() {
		told[filepath.Base(pair[0])] = true
	}
	for _, pair := range w.sameWay(said) {
		if !told[filepath.Base(pair[0])] { // "customers.txt for `python3 shop.py data customers | sort`"
			add(pair[0], pair[1])
		}
	}
	written, its := w.saidWritten(program) // a program may print one thing and write another: both count
	checks, kept = append(checks, written...), append(kept, its...)
	if len(checks) == 0 {
		if check, folders := w.saidFolder(program); check != "" {
			checks, kept = []string{check}, folders
		}
	}
	w.keep(kept)
	return strings.Join(checks, " && ")
}

// listedPairs is the rule listed-pair: "stock.txt for `python3 shop.py data stock`, best-2.txt for `python3 shop.py data best 2`, months.txt and
// problems.txt". The command is shown for the first files of a list, and the others are named after what the command is asked for. They were never
// compared, and a right program of this kind was UNPROVEN in every run. Only when at least two commands of the sentence end in the name of their file
// and are alike before it, and only for a file that stands alone in the list and is called like a command that the task shows in backticks.
func (w *Worker) listedPairs(paragraph string) (pairs [][2]string) {
	if ruleOff("listed-pair") {
		return nil
	}
	for _, sentence := range split(sentenceEnd, paragraph) {
		shown := saidFor.FindAllStringSubmatch(sentence, -1)
		before, ending, folder, alike := "", "", "", len(shown) > 1
		for n, m := range shown {
			ext := filepath.Ext(m[1])
			prefix, ends := strings.CutSuffix(m[2], " "+strings.ReplaceAll(strings.TrimSuffix(filepath.Base(m[1]), ext), "-", " "))
			answer := m[1]
			if !w.exists(answer) {
				answer = w.theOneCalled(answer)
			}
			if n == 0 {
				before, ending, folder = prefix, ext, filepath.Dir(answer)
			}
			alike = alike && ends && answer != "" && prefix == before && ext == ending && filepath.Dir(answer) == folder
		}
		if !alike {
			continue
		}
		for _, item := range listItem.Split(saidFor.ReplaceAllString(sentence, ","), -1) {
			name := strings.TrimRight(strings.TrimSpace(item), ".;:!?")
			stem := strings.TrimSuffix(name, ending)
			if stem == name || !commandWord.MatchString(stem) || !regexp.MustCompile("`"+stem+"(?: [A-Z<\\[][^`\n]*)?`").MatchString(w.state.Goal) {
				continue
			}
			if answer := filepath.Join(folder, name); w.exists(answer) {
				pairs = append(pairs, [2]string{answer, before + " " + stem})
			}
		}
	}
	return pairs
}

var (
	listItem    = regexp.MustCompile(`,|\band\b`)
	commandWord = regexp.MustCompile(`^[a-z][a-z_]*$`)
)

// saidAll is the rule said-to-its-end: rest is what follows on "`COMMAND` prints what is in FILE". "`python3 p.py` prints what is in notes.txt, sorted" names
// what goes in, and not what comes out: no right program could print the file as it is, and the run was FAILED. Only what changes nothing may follow.
func saidAll(rest string) bool { return ruleOff("said-to-its-end") || saysNoMore.MatchString(rest) }

var saysNoMore = regexp.MustCompile("^(?:\\s*$|\\s*[.;:!)](?:\\s|$)|\n|,? (?:and|but) (?:`|nothing (?:else|more)|(?:it )?(?:writes|ends|exits)\\b)|,? (?:when|if)\\b|" +
	",? exactly\\b|,? for (?:the |this |that )?(?:example|input|`|[" + letter + "./-]*[" + letter + "]\\.\\w{1,8}\\b)|,? (?:on|to) (?:the )?(?:standard output|stdout|screen)\\b)")

// saidWritten: the task says what the command writes into a file. The file is taken away before each run, so that nothing old counts;
// and for that reason it is never one that is there already, unless a check of this kind made it.
func (w *Worker) saidWritten(program string) (checks, kept []string) {
	goal := unwrapped(w.state.Goal)
	for _, said := range w.saidFiles() {
		answer, out := said[0], said[1]
		var commands, inputs []string
		for _, shown := range inBackticks.FindAllStringSubmatch(goal, -1) {
			words, err := py.ShlexSplit(shown[1])
			command := inKnownForm(shown[1])
			if in, good := w.startsProgram(command, program); err == nil && good && slices.Contains(words, out) && !slices.Contains(words, answer) {
				commands, inputs = unique(append(commands, command)), in
			}
		}
		if len(commands) != 1 || !filepath.IsLocal(out) || isProgramName(out) || w.exists(out) && !w.writtenByCheck(out) ||
			!w.isOfPerson(answer) || !isFile(under(w.space.Root, answer)) || w.ordered(answer) || len(checks) >= mostSaid {
			continue
		}
		check := "rm -f -- " + py.Quote(out) + " && " + commands[0] + " > /dev/null && " + sameAs("cat "+py.Quote(out), py.Quote(answer))
		checks, kept = append(checks, check), append(append(kept, answer), keepIf(inputs, func(in string) bool { return in != out })...)
	}
	return unique(checks), kept
}

// The rule said-otherwise: the same promise in other plain words, and with the names in backticks, as most people write them. Only what
// was printed was compared then, and a program that wrote half of the file was a SUCCESS. The new forms end where the clause ends: "must
// hold the content of in.txt in upper case" does not say that the file is in.txt.
const (
	quoted   = "[`\"']?"
	saidName = quoted + saidFile + quoted
	saidEnd  = `(?:[.;!](?:\s|$)|\n|$)`
)

var saidOtherwise = []struct {
	words       *regexp.Regexp
	answer, out int // the groups that hold the two names
}{
	{regexp.MustCompile(saidName + ` is what (?:(?:must|should) be |is (?:written )?)(?:in|into|to) ` + saidName), 1, 2},
	{regexp.MustCompile(`\bwrites (?:exactly )?what is in ` + saidName + ` (?:in)?to ` + saidName), 1, 2},
	{regexp.MustCompile(saidName + ` is what ` + saidName + ` (?:must|should|has to) (?:hold|contain|have|be)` + saidEnd), 1, 2},
	{regexp.MustCompile(saidName + ` (?:(?:must|should|has to) (?:hold|contain|have|be|get)|holds|contains|gets) (?:exactly )?(?:what is in|the same as|the content of) ` + saidName + saidEnd), 2, 1},
}

const writesWhat = 1 // of saidOtherwise: "writes what is in FILE into OUT", which may go on with ", sorted"

// saidFiles are the pairs of a file of the person and the file that the task says gets the same.
func (w *Worker) saidFiles() (pairs [][2]string) {
	goal := unwrapped(w.state.Goal)
	if ruleOff("said-otherwise") {
		for _, m := range saidInto.FindAllStringSubmatch(goal, -1) {
			pairs = append(pairs, [2]string{m[1] + m[3], m[2] + m[4]})
		}
		return pairs
	}
	for n, form := range saidOtherwise {
		for _, at := range form.words.FindAllStringSubmatchIndex(goal, -1) {
			if m := func(n int) string { return goal[at[2*n]:at[2*n+1]] }; n != writesWhat || saidAll(goal[at[1]:]) {
				pairs = append(pairs, [2]string{m(form.answer), m(form.out)})
			}
		}
	}
	return pairs
}

// writtenByCheck: a check of this run takes the file away and has the program write it: it is no file of the person.
func (w *Worker) writtenByCheck(name string) bool {
	return slices.ContainsFunc(w.state.Steps, func(s *task.Step) bool {
		return strings.Contains(s.Check, "rm -f -- "+py.Quote(name)+" && ") || s.CheckFrom == "user" && slices.ContainsFunc(plainWritten(s.Check), func(p seenWritten) bool {
			return filepath.Clean(fileOf(p.to)) == filepath.Clean(name)
		})
	})
}

// startsProgram: the command can be run as it stands, and it starts the program, itself or through a script of the person. inputs are the files and folders of the person in it.
func (w *Worker) startsProgram(command, program string) (inputs []string, good bool) {
	if start, from, piped := strings.Cut(command, " < "); piped { // "hi.out is what is printed for `python3 hi.py < name.txt`"
		if from = py.Strip(from); !pathWhole.MatchString(from) || !w.isOfPerson(from) || !filepath.IsLocal(from) {
			return nil, false
		}
		inputs, good = w.startsProgram(start, program)
		return append(inputs, from), good
	}
	words, err := py.ShlexSplit(command)
	bare := command
	if !ruleOff("said-commands") {
		bare = asItStands.ReplaceAllString(command, "x")
	}
	if err != nil || len(words) < 2 || strings.ContainsAny(bare, "|&;{}$<>\\") {
		return nil, false
	}
	if asIs := !ruleOff("said-commands") && (words[0] == "./"+filepath.Clean(program) || asModule(words, program)); asIs {
		good = true
	} else if at := startsOtherwise(words, program); at > 0 {
		good, words = true, words[at:] // what is left begins with the program
	} else if !strings.HasPrefix(command, runnerOf(program)+" ") && words[0] != "bash" {
		return nil, false
	}
	for _, word := range words[1:] {
		switch path := under(w.space.Root, word); {
		case filepath.Clean(word) == filepath.Clean(program):
			good = true
		case filepath.IsAbs(word) || !filepath.IsLocal(word):
			return nil, false
		case w.exists(word):
			inputs = append(inputs, word)
			if text, err := os.ReadFile(path); err == nil && word == words[1] && isProgramName(word) && strings.Contains(string(text), filepath.Base(program)) {
				good = true
			}
		case placeholder.MatchString(word):
			return nil, false
		}
	}
	return inputs, good
}

// startsOtherwise, the rule other-starts: `go run sum.go in.txt`, `go run . in.txt`, `node sum.mjs in.txt` and `sh sum.sh in.txt` start the program too. It
// gives the place of the program in the words, 0 when the command is none of these.
func startsOtherwise(words []string, program string) int {
	at := 1
	if first := strings.Join(firstOf(words, 2), " "); first == "go run" || first == "deno run" || first == "bun run" || first == "npx tsx" || first == "npx ts-node" {
		at = 2
	}
	ending := filepath.Ext(program)
	starts := map[string][]string{"go run": {".go"}, "node": {".js", ".mjs", ".cjs", ".ts"}, "sh": {".sh"}, "deno run": {".js", ".mjs", ".ts"}, "bun run": {".js", ".mjs", ".ts"},
		"bun": {".js", ".mjs", ".ts"}, "ts-node": {".ts"}, "npx tsx": {".ts", ".tsx"}, "npx ts-node": {".ts"}, "java": {".java"}, "lua": {".lua"}}[strings.Join(firstOf(words, at), " ")]
	if ruleOff("other-starts") || len(words) <= at || !slices.Contains(starts, ending) {
		return 0
	}
	if word := filepath.Clean(words[at]); word == filepath.Clean(program) || ending == ".go" && word == filepath.Dir(filepath.Clean(program)) {
		return at
	}
	return 0
}

// The rule said-commands: the command that the person shows is the check in the other forms that people use too. `cat in.txt | python3 top.py`,
// `python top.py in.txt`, `./top.sh in.txt`, `python3 -m top in.txt` and `python3 cut.py ';' in.txt` were not taken, so the report said of their own
// words that the model had thought them up, and no right program could be a SUCCESS.
var (
	asItStands = regexp.MustCompile("'[^'\n]*'|\"[^\"$`\\\\\n]*\"") // what the shell takes as it stands
	fromCat    = regexp.MustCompile(`^cat ([` + letter + `./-]+) \| ([^|<>]+)$`)
	pythonOnly = regexp.MustCompile(`^python `)
)

// inKnownForm writes a command that the person shows in the form that the harness knows: what goes in through cat with a <, and python as python3.
func inKnownForm(command string) string {
	if ruleOff("said-commands") {
		return command
	}
	if m := fromCat.FindStringSubmatch(command); m != nil {
		command = strings.TrimSpace(m[2]) + " < " + m[1]
	}
	return pythonOnly.ReplaceAllString(command, "python3 ")
}

// asModule: `python3 -m tools.top` starts tools/top.py.
func asModule(words []string, program string) bool {
	return len(words) > 2 && words[0] == "python3" && words[1] == "-m" && strings.ReplaceAll(words[2], ".", "/")+".py" == filepath.Clean(program)
}

// saidProgram is the program of a step that a command in the task can start: also one of a language that the harness cannot start by itself,
// when a script of the person does.
func (w *Worker) saidProgram(step *task.Step) string {
	name := w.programOf(step, "")
	if first := firstOf(w.named(step), 1); name == "" && len(first) > 0 && (slices.Contains(otherLanguages, filepath.Ext(first[0])) || !ruleOff("other-starts") && isSource(first[0])) && !isTest(first[0]) && !ruleOff("said-commands") {
		return first[0]
	}
	return name
}

// saidFolder: one sentence calls a folder an example, and shows the command that writes such a folder.
func (w *Worker) saidFolder(program string) (check string, kept []string) {
	for _, sentence := range split(sentenceEnd, unwrapped(w.state.Goal)) {
		shown := inBackticks.FindAllStringSubmatch(sentence, -1)
		if len(shown) != 1 || !callsExample.MatchString(sentence) {
			continue
		}
		command := shown[0][1]
		inputs, good := w.startsProgram(command, program)
		if !good || len(inputs) == 0 {
			continue
		}
		words, _ := py.ShlexSplit(command)
		around := pathWord.FindAll(strings.Replace(sentence, shown[0][0], " ", 1))
		for n, word := range around {
			around[n] = strings.Trim(word, ".") // the end of the sentence
		}
		isNew := func(word string) bool {
			return !w.exists(word) && !strings.HasPrefix(word, "-") && filepath.Ext(word) == "" && filepath.Clean(word) == word && slices.Contains(around, word)
		}
		made := keepIf(words[1:], isNew) // the sentence speaks of it too: "stock" in `shop.py data stock` is no folder
		var answers []string
		for _, word := range unique(around) {
			if isFolder(under(w.space.Root, word)) && word != "" && !slices.Contains(inputs, word) && !slices.Contains(answers, word) {
				answers = append(answers, word)
			}
		}
		if len(made) == 1 && len(answers) == 1 && len(w.filesOf(answers)) > 0 {
			to, answer := py.Quote(made[0]), py.Quote(answers[0])
			return "rm -rf -- " + to + " && " + command + " > /dev/null && diff -r " + answer + " " + to, append(answers, inputs...)
		}
	}
	return "", nil
}

func isFolder(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// filesOf are the files among the names, and those in the folders among them.
func (w *Worker) filesOf(names []string) (files []string) {
	for _, name := range unique(names) {
		if !isFolder(under(w.space.Root, name)) {
			files = append(files, name)
			continue
		}
		for _, path := range w.space.FilesN(300) {
			if rel := w.space.Rel(path); strings.HasPrefix(rel, filepath.Clean(name)+"/") {
				files = append(files, rel)
			}
		}
	}
	return unique(files)
}
