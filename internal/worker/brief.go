package worker

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/actions"
	"github.com/KakkoiDev/untildone/internal/llm"
	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
	"github.com/KakkoiDev/untildone/internal/workspace"
)

// What the model gets to read.

// guideShare is the part of a briefing that the guide of the language may take.
const guideShare = 0.4

const system = `You are a worker that completes a task by acting. Each reply is ONE JSON object: a short thought, then one tool.
Tools:
%s
Rules:
- Act now. Never describe what you will do later; do the next small thing.
- The step is finished only when its CHECK command exits 0. It runs automatically after you change something.
- When the check fails, read its output and fix the cause. Do not repeat an action that already failed.
- Paths are relative to the workspace. Commands cannot ask questions and must end by themselves.
- To write a file, only name it: you are asked for its content in the next message.
Example: {"thought":"The script is missing.","tool":"write_file","path":"hello.py"}`

// Reasoning is asked for as plain text for the same reason file content is: inside JSON, the first quote of quoted code ends the
// thought. "The function returns `greet(name).lower() + " was all a 1.7B model could say about the bug it had found.
const question = "Which line is wrong or what is missing, and what must it be instead?"

// Each of these is a short prompt of its own. Inside the conversation about JSON actions, a 0.8B model wrote its next action into
// config.json, and a 1.7B model copied its last wrong file; asked like this both got it right.
const (
	writer = "You write one file at a time. Reply with the complete content of the file you are asked for, in one ``` code block, " +
		"and nothing else. Keep it as short as the job allows."
	finder = "You find mistakes. Answer in one or two short plain sentences. No code block, no JSON."
	adder  = "You write the part of a file that is asked for. Reply with one ``` code block and nothing else."
)

const oneBlock = " Reply with one ``` code block and nothing else."

// contentOf asks for the text that belongs to an action.
func contentOf(action *actions.Action) string {
	path := action.Get("path")
	switch action.Tool {
	case "append_file":
		return "Now write only the text to add at the end of " + path + "."
	case "edit_lines":
		return fmt.Sprintf("Now write only the new text for lines %s to %s of %s, without line numbers.", action.Get("first"), action.Get("last"), path)
	}
	return "Now write the complete content of " + path + ": the whole file, not only the changed part."
}

// nudge is what the model hears after a reply that was stopped, by the reason.
var nudge = map[string]string{
	"thinking":  "You were thinking without acting, so the turn was stopped. Take one small action now.",
	"turn-time": "Your reply took too long, so it was stopped. Take one smaller action now.",
	"repetition": "Your reply repeated the same text over and over, so it was stopped. Do something different and shorter. " +
		"To produce repetitive content, run a command that generates it.",
	"long": "Your action was longer than an action can be, so nothing ran. A command is one short line; the content of a file " +
		"comes after write_file. Take one small action now.",
	"echo": "You copied your instructions instead of writing the file. Write only what belongs in the file.",
	"length": "Your reply was too long and was cut off before it was usable. Take a smaller action: " +
		"write the file in parts with write_file and append_file.",
}

var (
	pathWord    = py.Compile(`[\w./-]+`)
	anyFileName = py.Compile(`(?<![\w-])[\w-]+(?:[./][\w-]+)*\.\w{1,8}\b`)
	shownFile   = py.Compile(`^--- (?:[^\n(]+?)(?= \(part of|$)`, py.M)
	runsPython  = py.Compile(`\bpython3 -m (?:pytest|unittest)\b|\bblood test\b`)
	testLine    = py.Compile(`^(?:assert\b|from \w+ import|def test_|class Test).{8,}`, py.M)
	filesPart   = py.Compile(`^(?:CURRENT CONTENT OF THE )?FILES\n(.*?)(?=\n\n[A-Z][A-Z ]{6,}\n|\Z)`, py.M, py.S)
)

// brief is everything a fresh conversation needs, bounded.
func (w *Worker) brief(step *task.Step, way string) briefing {
	return func(ledger []string, budget int) string {
		part := func(size float64) int { return share(budget, size) }
		guide := ""
		if speaksBlood(step.Text, step.Check, w.state.Goal) { // it stands first, so that a server keeps what it has read of it
			if guide = w.bloodGuide(share(budget, guideShare)); guide != "" {
				part = func(size float64) int { return share(budget, size*(1-guideShare)) }
			}
		}
		out := []string{"TASK\n" + clipHead(w.state.Goal, part(0.18))}
		if guide != "" {
			out = append(out, guide)
			if shown := w.jobCards(share(budget, guideShare) - len(guide)); shown != "" {
				out = append(out, shown)
			}
		}
		// Steps that come later are not shown: a small model starts on them and forgets the one it is in.
		var rows []string
		for _, s := range w.state.Steps {
			if ended(s) && s.NoWork == "" {
				row := append([]string{fmt.Sprintf("[x] %d. %s", s.ID, py.Head(firstLine(s.Text), 110))}, s.Prints...)
				rows = append(rows, strings.Join(row, "\n    "))
			}
		}
		finished, known := "ALREADY FINISHED (leave it as it is)", w.forTests(step)
		if !ruleOff("not-as-it-is") && w.worksOnFinished(step) {
			finished = "ALREADY FINISHED (it has to stay right: change it only as far as YOUR STEP says)"
		}
		if _, program := w.partsOf(step); program == step && program != nil {
			finished = "ALREADY FINISHED (change it only where the check shows a mistake in it)"
		}
		if len(w.madeEarlier(step, w.named(step))) > 0 {
			finished = "ALREADY FINISHED (change it only where the check shows a mistake in it)"
		}
		if runsPython.Search(step.Check) != nil { // the tests are there to find its mistakes
			finished = "ALREADY FINISHED (change it only where a test shows a mistake in it)"
		}
		if len(rows) > 0 {
			out = append(out, finished+"\n"+strings.Join(lastOf(rows, 8), "\n"))
		}
		check := step.Check
		if check == "" {
			check = "none; use done when finished"
		}
		out = append(out, fmt.Sprintf("YOUR STEP NOW (%d)\n%s\nCHECK: %s", step.ID, clipHead(step.Text, part(0.12)), check))
		if told := personSays(step); told != "" {
			out = append(out, told)
		}
		if parts := w.partsSaid(step); parts != "" {
			out = append(out, parts)
		}
		if known != "" {
			out = append(out, known)
		}
		if broke := w.brokeIt(step, part(0.12)); broke != "" {
			out = append(out, "CHECK OUTPUT NOW\nexit 0\n\n"+broke)
		} else if step.LastCheck != "" {
			out = append(out, "CHECK OUTPUT NOW\n"+clip(step.LastCheck, part(0.12)))
		}
		if missing := w.missing(step); len(missing) > 0 {
			out = append(out, "STILL MISSING: "+strings.Join(missing, ", "))
		}
		if len(w.state.Notes) > 0 {
			out = append(out, "NOTES\n"+clip(bullets(lastOf(w.state.Notes, 15)), part(0.08)))
		}
		out = append(out, "FILES\n"+clipMostHead(w.space.Listing(30), part(0.07)))
		if later := w.laterExamples(step); len(later) > 0 {
			out = append(out, "Only for later steps, not needed now: "+strings.Join(firstOf(later, 12), ", "))
		}
		shown := 0.26
		if len(w.partFiles(step)) > 0 {
			shown = 0.42
			if !ruleOff("parts-in-sight") {
				shown = 0.5
			}
		}
		sources := w.sources
		// The rule all-in-sight: the same for a step of a person about a program that steps before have made. Of 21,000 characters of an interpreter
		// its prompt had room for 19,000. lexer.py was left out without a word, and there the mistake could be seen: 26 turns. runner.py was left out
		// of five attempts, and each began with reading it in three pages.
		if !ruleOff("all-in-sight") && shown < 0.5 && len(w.madeEarlier(step, w.named(step))) > 0 {
			shown, sources = 0.5, w.sourcesSaid
		}
		if sources := sources(step, part(shown)); len(sources) > 0 {
			out = append(out, "CURRENT CONTENT OF THE FILES\n"+strings.Join(sources, "\n"))
		}
		if len(step.Tried) > 0 {
			out = append(out, "EARLIER ATTEMPTS THAT DID NOT WORK\n"+clip(bullets(lastOf(step.Tried, 4)), part(0.08)))
		}
		if len(ledger) > 0 {
			out = append(out, "DONE SO FAR IN THIS ATTEMPT\n"+clip(strings.Join(lastOf(ledger, 20), "\n"), part(0.09)))
		}
		if way == "command" && len(ledger) == 0 {
			out = append(out, "This time do it with one shell command (cp, mv, mkdir, grep, sed, python3 ...).")
		}
		// half of the room stays for the turns: a brief that fills it is packed again at every turn
		return w.wholeTask(step, append(out, "Reply with your next action."), part(0.18), part(0.12), share(budget, 0.5))
	}
}

// brokeIt, the rule broke-stays-said: the check of the step passes, and a finished step is broken by it. Only the answer to that turn said so. Who was then
// asked for the file read "It is right when this command succeeds: ... Now it fails: exit 0", and no word of what was broken.
// "" when it is not so.
func (w *Worker) brokeIt(step *task.Step, room int) string {
	if ruleOff("broke-stays-said") || step.Check == "" || !w.passesAndBreaks(step) {
		return ""
	}
	out := "But the last change BROKE finished work. Repair that, and keep what is right now."
	for _, b := range firstOf(w.broke, 3) {
		out += fmt.Sprintf("\nStep %d (%s) is right when this command succeeds: %s", b.ID, clip(firstLine(b.Text), 80), clip(b.Check, 300))
	}
	if said := py.Strip(w.brokeSays[w.broke[0].ID]); said != "" {
		out += fmt.Sprintf("\nNow the check of step %d fails:\n%s", w.broke[0].ID, clip(said, room))
	}
	return out
}

// worksOnFinished, the rule not-as-it-is: the step names a file, or is to repair one, that a finished step made. "Add the command `late` to
// reports.py and library.py" stood below "ALREADY FINISHED (leave it as it is): Write library.py", in 54 of 195 briefs of a 40B model. Told
// so of mentions.py, which it was to repair, it wrote that file again as it was, and then its repair into debug.py.
func (w *Worker) worksOnFinished(step *task.Step) bool {
	files := append(w.spoken(step.Text), w.partFiles(step)...)
	return slices.ContainsFunc(w.state.Steps, func(s *task.Step) bool {
		return s != step && ended(s) && s.NoWork == "" && slices.ContainsFunc(slices.Concat(s.Creates, s.Touched, w.spoken(s.Text)), func(name string) bool {
			return slices.Contains(files, name) && w.exists(name)
		})
	})
}

func bullets(rows []string) string { return "- " + strings.Join(rows, "\n- ") }

func ended(s *task.Step) bool { return s.Status == "done" || s.Status == "settled" }

// job is the user message of a prompt without conversation: files, what to do, how it fails now, one request.
func (w *Worker) job(step *task.Step, last, path string) string {
	room := w.jobRoom()
	// who writes a file cannot read it: it is shown before there is room for any other, and may take more of it
	files := strings.Join(w.sourcesSaid(step, share(room, 0.5), path), "\n")
	if files == "" {
		files = "(none yet)"
	}
	out := []string{"TASK\n" + clipHead(w.state.Goal, share(room, 0.12))}
	if speaksBlood(step.Text, step.Check, path) {
		if guide := w.bloodGuide(share(room, guideShare)); guide != "" {
			out = append(out, guide)
			if shown := w.jobCards(share(room, guideShare) - len(guide)); shown != "" {
				out = append(out, shown)
			}
		}
	}
	if len(w.state.Notes) > 0 {
		out = append(out, "NOTES\n"+clip(bullets(lastOf(w.state.Notes, 15)), share(room, 0.06)))
	}
	out = append(out, "FILES\n"+files)
	var prints []string
	for _, s := range w.state.Steps {
		prints = append(prints, s.Prints...)
	}
	if len(prints) > 0 {
		out = append(out, "RESULTS SO FAR\n"+clip(strings.Join(lastOf(prints, 6), "\n"), share(room, 0.08)))
	}
	out = append(out, "WHAT TO DO\n"+clipHead(step.Text, share(room, 0.12)))
	if told := personSays(step); told != "" {
		out = append(out, told)
	}
	if parts := w.partsSaid(step); parts != "" {
		out = append(out, parts)
	}
	if also := w.also(step, path); also != "" {
		out = append(out, also)
	}
	if known := w.forTests(step); known != "" {
		out = append(out, known)
	}
	if step.Check != "" && w.unseen != "" { // how the file that is not shown fails says nothing to who has not seen it
		out = append(out, "It is right when this command succeeds: "+step.Check)
	} else if broke := w.brokeIt(step, share(room, 0.1)); broke != "" {
		out = append(out, "This command succeeds now, and has to go on doing so: "+step.Check+"\n"+broke)
	} else if step.Check != "" {
		out = append(out, fmt.Sprintf("It is right when this command succeeds: %s\nNow it fails:\n%s", step.Check, clip(step.LastCheck, share(room, 0.1))))
		if known := w.library(step.LastCheck); known != "" {
			out = append(out, known)
		}
	}
	return w.wholeTask(step, append(out, last), share(room, 0.12), share(room, 0.12), room)
}

// wholeTask joins the parts of a prompt. The task and the step have fixed shares of the room, and what is over them was cut out of their middle also
// when most of the room was left: of a task of 3,900 characters in a window of 8,192 tokens, who wrote the file saw 18 of 40 rules, and three
// quarters of the prompt were empty. What no other part has used goes to the step, then to the task (the rule whole-task).
//
// It is counted in bytes: a letter that is more than one is about a token, and a prompt that is too long makes the window smaller for good.
func (w *Worker) wholeTask(step *task.Step, parts []string, goalHas, stepHas, room int) string {
	spare := room - 2*(len(parts)-1)
	for _, part := range parts {
		spare -= len(part)
	}
	give := func(at int, text string, has int) {
		if ruleOff("whole-task") || at < 0 || py.Len(text) <= has || spare <= 0 {
			return
		}
		cut, more := clipHead(text, has), text
		if len(text)-len(cut) > spare {
			more = clipHead(text, has+spare*py.Len(text)/len(text))
		}
		parts[at] = strings.Replace(parts[at], cut, more, 1)
		spare -= len(more) - len(cut)
	}
	begins := func(head string) int {
		return slices.IndexFunc(parts, func(part string) bool { return strings.HasPrefix(part, head) })
	}
	give(max(begins("WHAT TO DO\n"), begins("YOUR STEP NOW (")), step.Text, stepHas)
	if step.Text != w.state.Goal { // the same words need to be whole only once
		give(begins("TASK\n"), w.state.Goal, goalHas)
	}
	return strings.Join(parts, "\n\n")
}

// sourcesSaid is sources, and the names of the files that there was no room for. It is for who writes a file: that message has no
// list of the files, so one without room was silently not there ("FILES (none yet)"). The rule left-out-said.
func (w *Worker) sourcesSaid(step *task.Step, room int, written ...string) []string {
	out, left := w.sourcesAndLeft(step, room, written...)
	if len(left) == 0 || ruleOff("left-out-said") {
		return out
	}
	if len(left) > 10 {
		left = append(left[:10], fmt.Sprintf("and %d more", len(left)-10))
	}
	return append(out, "These files exist too; there was no room to show them: "+strings.Join(left, ", "))
}

// jobRoom is how many characters a prompt without conversation may use for what it shows.
func (w *Worker) jobRoom() int { return share(w.cfg.Ctx-w.cfg.ReplyTokens-256, w.perToken(2.6)) }

// writerShows is how much of that room the one file that is to be written may take.
func writerShows(room int) int { return room * 7 / 5 }

// longerThan: a text in this file has more characters than that, as its size says: a character has 4 bytes at most. To learn it by reading, the
// worker took 2 GB of memory for a result of 1 GB, in every turn.
func longerThan(full string, characters int) bool {
	info, err := os.Stat(full)
	return err == nil && info.Size() > 4*int64(characters)
}

// blind, the rule blind-write: the file is to be written again whole, and who writes it would not be shown it. What was there when
// the step began is then replaced by whatever comes: a file of 500 lines by the one line that the step asked to add, and a check for
// that line passed. The lines of such a file are changed or added to instead.
func (w *Worker) blind(step *task.Step, path string) bool {
	full, err := w.space.Resolve(path)
	if ruleOff("blind-write") || err != nil || !isFile(full) {
		return false
	}
	files, rel := w.began(step), w.space.Rel(full)
	if files == nil || !files.File(rel) { // what this step made is written again as the model likes
		return false
	}
	room := writerShows(share(w.jobRoom(), 0.5))
	if longerThan(full, max(workspace.Long, room)) {
		return w.isText(rel)
	}
	body, isText := readStrict(full)
	return isText && py.Len(body) > workspace.Long && py.Len(body)+py.Len(rel)+40 > room
}

// sources are the file contents for the brief: changed ones first, then those the step or its check names, then the small ones.
//
// A tiny model often edits a file it has not read. Showing the files costs less than hoping it looks.
func (w *Worker) sources(step *task.Step, room int, written ...string) []string {
	out, _ := w.sourcesAndLeft(step, room, written...)
	return out
}

// sourcesAndLeft says also which texts did not fit, as "name (N bytes)". What is hidden on purpose is not among them.
func (w *Worker) sourcesAndLeft(step *task.Step, room int, written ...string) (out, left []string) {
	type source struct {
		rank, order int
		rel, path   string
	}
	// The examples were shown first and left no room: a 40B model opened seven of ten conversations without one line of the program that
	// it was to repair, read it in pages, and had no turn left when it had found the mistake (the rule parts-in-sight).
	words, parts, later := map[string]bool{}, w.partFiles(step), w.laterExamples(step)
	if len(parts) == 0 { // a repair needs to see what it may repair: ten small examples stood before the program, and it was left out
		if focus := w.named(step); len(focus) > 0 {
			if earlier := w.madeEarlier(step, focus); len(earlier) > 0 {
				parts = append(slices.Clone(focus), earlier...)
			}
		}
	}
	inParts := len(parts) > 0
	for _, word := range pathWord.FindAll(step.Text + " " + step.Check) {
		words[word] = true
	}
	for _, word := range w.namedByScripts(step.Check) {
		words[strings.TrimPrefix(word, "./")] = true
	}
	kept := "" // the file that is to be written: it may take up to 7/5 of the room, and the others have what it leaves
	for _, name := range written {
		if full, err := w.space.Resolve(name); name != "" && name != w.unseen && err == nil && isFile(full) && !longerThan(full, writerShows(room)) {
			body, isText := readStrict(full)
			if cost := py.Len(body) + py.Len(w.space.Rel(full)) + 40; isText && cost <= writerShows(room) {
				kept, room = w.space.Rel(full), room-cost
			}
		}
	}
	var rows []source
	// The files that matter here are looked at also when they stand behind 300 others: a writer that was not shown the file it was to
	// write again replaced it with what was new.
	paths := w.space.FilesN(300)
	for _, name := range slices.Concat([]string{kept}, parts, step.Touched, w.spoken(step.Text+" "+step.Check)) {
		if full, err := w.space.Resolve(name); name != "" && err == nil && isFile(full) && !slices.Contains(paths, full) {
			paths = append(paths, full)
		}
	}
	for _, path := range paths {
		rel, size := w.space.Rel(path), 0
		if info, err := os.Stat(path); err == nil {
			size = int(info.Size())
		}
		if size <= 0 || slices.Contains(w.state.Protect, rel) || rel == w.unseen || slices.Contains(later, rel) {
			continue
		}
		// size is in bytes and room in characters, of up to 4 bytes each: whether it fits is decided below, by its characters
		if size > 4*room && rel != kept {
			if size >= 1_000_000 || w.isText(rel) { // a picture is not left out for lack of room
				left = append(left, fmt.Sprintf("%s (%d bytes)", rel, size))
			}
			continue
		}
		row := source{2, size, rel, path}
		if inParts && strings.Contains(step.LastCheck, `"`+rel+`"`) { // the part that a traceback names
			row.rank, row.order = -2, 0
		} else if at := slices.Index(parts, rel); at >= 0 && !ruleOff("parts-in-sight") {
			row.rank, row.order = -1, at
		} else if at := slices.Index(step.Touched, rel); at >= 0 {
			row.rank, row.order = 0, -at
		} else if words[rel] || words[filepath.Base(path)] {
			row.rank, row.order = 1, 0
		}
		rows = append(rows, row)
	}
	slices.SortFunc(rows, func(a, b source) int {
		return cmp.Or(cmp.Compare(a.rank, b.rank), cmp.Compare(a.order, b.order), cmp.Compare(a.rel, b.rel))
	})
	for _, row := range rows {
		body, isText := readStrict(row.path)
		cost := py.Len(body) + py.Len(row.rel) + 40
		if !isText {
			continue
		}
		if cost > room && row.rel != kept {
			left = append(left, fmt.Sprintf("%s (%d bytes)", row.rel, len(body)))
			continue
		}
		if row.rel != kept {
			room -= cost
		}
		note := ""
		if w.space.IsProtected(row.rel) {
			note = " (part of the check: cannot be changed)"
		}
		out = append(out, fmt.Sprintf("--- %s%s\n%s", row.rel, note, body))
	}
	return out, left
}

// also is what the other steps ask of the same file. Seen together it is written once; one by one, a 0.8B model cannot change a
// page it has written, or drops what an earlier step needed.
func (w *Worker) also(step *task.Step, path string) string {
	if path == "" {
		return ""
	}
	name := py.Compile(`(?<![\w./-])` + py.Escape(path) + `(?![\w/-])`)
	var rows []string
	for _, s := range w.state.Steps {
		if s == step || s.NoWork != "" || name.Search(s.Text) == nil && name.Search(s.Check) == nil {
			continue
		}
		word := "also"
		if ended(s) {
			word = "keep"
		}
		rows = append(rows, fmt.Sprintf("- %s: %s", word, py.Head(firstLine(s.Text), 200)))
	}
	if len(rows) == 0 {
		return ""
	}
	if len(rows) > 6 && !ruleOff("wishes-counted") { // cut without a word, six wishes of eight looked like all of them
		rows = append(rows[:6], fmt.Sprintf("- and %d more that are not listed here", len(rows)-6))
		return "OTHER WISHES FOR " + path + "\n" + strings.Join(rows, "\n")
	}
	return "OTHER WISHES FOR " + path + "\n" + strings.Join(firstOf(rows, 6), "\n")
}

// ends says where a reply starts to copy its prompt. A small model goes on after its file with the next one it was shown, or adds
// the lines of the test, which then fail as soon as the file is imported.
//
// Copying can be the job ("merge these files"). So such a reply runs on until it is longer than everything there was to copy, it is
// tried whole, and only when the check refuses it is it tried without the copied part (shorter).
func (w *Worker) ends(prompt string) []llm.Stop {
	shown := shownFile.FindAll(prompt)
	for _, rel := range w.space.Protected() {
		path := under(w.space.Root, rel)
		if !strings.HasSuffix(rel, ".py") || !isFile(path) {
			continue
		}
		text, _ := py.ReadText(path)
		for _, line := range firstOf(testLine.FindAll(text), 40) {
			shown = append(shown, py.Head(line, 60))
		}
	}
	toCopy := prompt
	if files := filesPart.Search(prompt); files != nil {
		toCopy = files.Group(1)
	}
	w.copied = nil
	var stops []llm.Stop
	for _, head := range unique(shown) {
		w.copied = append(w.copied, "\n"+head)
		stops = append(stops, llm.Stop{Text: "\n" + head, Cut: "copying", Room: 400 + py.Len(toCopy)})
	}
	for _, words := range []string{"It is right when this command succeeds:", "CHECK OUTPUT NOW", "Reply with your next action."} {
		stops = append(stops, llm.Stop{Text: "\n" + words, Cut: "echo"})
	}
	return stops
}

// shorter is the text without what was copied from the prompt after it; "" if nothing was.
func (w *Worker) shorter(text string) string {
	at := len(text)
	for _, mark := range w.copied {
		if found := strings.Index(text, mark); found >= 0 {
			at = min(at, found)
		}
	}
	if at == len(text) || py.Strip(text[:at]) == "" {
		return ""
	}
	return strings.TrimRight(text[:at], "\n") + "\n"
}
