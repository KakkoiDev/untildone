package engine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/KakkoiDev/untildone/internal/task"
	"github.com/charmbracelet/x/ansi"
)

// oneLine makes text from a model or a file safe to show in one line.
func oneLine(text string) string {
	if simple(text) {
		return text
	}
	text = ansi.Strip(strings.ToValidUTF8(text, "\uFFFD"))
	text = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) && r != '\u200d' {
			return -1
		}
		return r
	}, text)
	return strings.Join(strings.Fields(text), " ")
}

// simple: ASCII that oneLine would not change, which most text is.
func simple(text string) bool {
	last := byte(' ')
	for i := range len(text) {
		if c := text[i]; c < ' ' || c > '~' || c == ' ' && last == ' ' {
			return false
		}
		last = text[i]
	}
	return text == "" || last != ' '
}

func clip(text string, most int) string {
	if text = oneLine(text); len(text) <= most {
		return text
	}
	if n := []rune(text); len(n) > most {
		return strings.TrimSpace(string(n[:most-1])) + "…"
	}
	return text
}

// row is one JSON object of which nothing is certain: a field of another type counts as missing.
type row map[string]any

func decodeRow(data []byte) (row, bool) {
	var r row
	if json.Unmarshal(data, &r) != nil || r == nil {
		return nil, false
	}
	return r, true
}

func (r row) str(key string) string {
	s, _ := r[key].(string)
	return s
}

func (r row) num(key string) float64 {
	n, _ := r[key].(float64)
	return n
}

func (r row) count(key string) int {
	return int(max(-1e9, min(1e9, r.num(key))))
}

func (r row) time(key string) time.Time {
	s := r.num(key)
	if s <= 0 || s > 253402300799 {
		return time.Time{}
	}
	whole, part := math.Modf(s)
	return time.Unix(int64(whole), int64(part*1e9))
}

func (r row) yes(key string) bool {
	switch v := r[key].(type) {
	case bool:
		return v
	case string:
		return v != ""
	case float64:
		return v != 0
	case []any:
		return len(v) > 0
	case map[string]any:
		return len(v) > 0
	}
	return false
}

func (r row) list(key string) []any {
	l, _ := r[key].([]any)
	return l
}

func (r row) rows(key string) []row {
	var out []row
	for _, v := range r.list(key) {
		if m, ok := v.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

// names joins a list for a sentence: "a, b and 3 more".
func (r row) names(key string, most int) string {
	var out []string
	for _, v := range r.list(key) {
		out = append(out, clip(plain(v), 60))
	}
	if len(out) > most {
		return strings.Join(out[:most], ", ") + fmt.Sprintf(" and %d more", len(out)-most)
	}
	return strings.Join(out, ", ")
}

func plain(v any) string {
	switch v := v.(type) {
	case string:
		return v
	case float64:
		return fmt.Sprintf("%g", v)
	case nil:
		return ""
	}
	text, _ := json.Marshal(v)
	return string(text)
}

// counted has the events that `untildone status` counts as "the harness stepped in"; a reply that was cut counts besides.
var counted = map[string]bool{
	"attempt_over": true, "repeat_refused": true, "no_action": true, "compact": true, "server_error": true, "no_first_token": true, "server_fails": true,
	"worker_restart": true, "protected_restored": true, "regressed": true, "finished_work_restored": true, "version": true,
}

func (r row) rescues() int {
	n, kind := 0, r.str("event")
	if counted[kind] || kind == "server_start" && r.yes("again") {
		n++
	}
	if r.yes("cut") {
		n++
	}
	return n
}

// rescuesIn is the same for a line of the journal, faster: a long journal has millions. Within a text the quotes are escaped.
func rescuesIn(line []byte) int {
	line = bytes.TrimSpace(line)
	if kind, ok := quickKind(line); ok {
		n := 0
		if counted[string(kind)] || string(kind) == "server_start" && startedAgain(line) {
			n++
		}
		if at := bytes.LastIndex(line, []byte(`"cut": "`)); at >= 0 && line[at+len(`"cut": "`)] != '"' {
			n++
		}
		return n
	}
	if r, ok := decodeRow(line); ok {
		return r.rescues()
	}
	return 0
}

// quickKind takes the kind out of a whole line as the engine writes it: {"t": 1798257079.91, "event": "turn", ...}
func quickKind(line []byte) ([]byte, bool) {
	rest, ok := bytes.CutPrefix(line, []byte(`{"t": `))
	if !ok || line[len(line)-1] != '}' {
		return nil, false
	}
	rest = bytes.TrimLeft(rest, "0123456789.")
	if rest, ok = bytes.CutPrefix(rest, []byte(`, "event": "`)); !ok {
		return nil, false
	}
	end := bytes.IndexAny(rest, `"\\`)
	return rest[:max(end, 0)], end >= 0 && rest[end] == '"'
}

var cutWords = map[string]string{
	"stall": "it went silent", "first-token": "it did not begin", "repetition": "it repeated itself", "length": "it got too long",
	"thinking": "it only thought and did not act", "turn-time": "it took too long", "echo": "it copied its instructions",
	"copying": "it copied other files", "server": "the server failed",
	"long": "it was longer than an action can be",
}

func why(cut string) string {
	if words := cutWords[cut]; words != "" {
		return words
	}
	return clip(cut, 80)
}

func eventOf(line []byte) Event {
	r, ok := decodeRow(line)
	if !ok {
		return Event{Kind: "damaged", Text: "An entry that cannot be read; probably the program was stopped while it wrote."}
	}
	text, bad := sentence(r)
	return Event{Time: r.time("t"), Kind: oneLine(r.str("event")), Step: r.count("step"), Text: clip(text, 400), Rescue: r.rescues() > 0, Bad: bad}
}

// sentence says in plain words what one entry of the journal means, and whether it is bad news.
func sentence(r row) (string, bool) {
	step, reason := fmt.Sprintf("Step %d", r.count("step")), clip(r.str("why"), 160)
	path, files := clip(r.str("path"), 80), r.names("files", 4)
	because := func(text string) string {
		if text == "" {
			return ""
		}
		return " (" + text + ")"
	}
	switch r.str("event") {
	case "worker_start":
		return "The work starts with the model " + modelName(r.str("model")) + ".", false
	case "confined":
		if r.str("how") == "" {
			return "Commands are NOT kept inside the project folder" + because(reason) + ": they can write wherever you can.", true
		}
		return "Commands can write only inside the project folder and in the folders for temporary files.", false
	case "worker_restart":
		return "The work stopped unexpectedly" + because(stopped(reason)) + " and is started again; nothing is lost.", false
	case "server_start":
		if r.yes("again") {
			return "The model server is started again.", false
		}
		return "The model server is started.", false
	case "server_error":
		return "The model server has a problem" + because(serverSays(r.str("error"))) + "; waiting for it.", true
	case "no_first_token":
		return fmt.Sprintf("The model did not begin to answer; asking again, and waiting up to %d seconds.", r.count("next_wait_s")), true
	case "request_given_up":
		return "The server fails on this request every time, so another one is tried.", true
	case "server_fails":
		return fmt.Sprintf("The model server answers, but fails every request%s; the next try is in %d seconds.", because(serverSays(r.str("error"))), r.count("wait_s")), true
	case "server_works":
		return "The model server works again.", false
	case "no_room":
		return fmt.Sprintf("The machine cannot start another program now%s; trying again in %d seconds.", because(clip(r.str("error"), 120)), r.count("wait_s")), true
	case "gave_up":
		return "The work cannot go on here" + because(reason) + ". See worker.log.", true
	case "interrupted":
		return "The work was stopped. Nothing is lost: it can go on later.", false
	case "end":
		switch status := r.str("status"); status {
		case "done":
			return "The work is over: every step is done.", false
		case "finished":
			return "The work is over, but some checks do not pass.", true
		case "incomplete":
			return "The time is up; the task is not finished yet" + because(reason) + ".", true
		default:
			return "The work is over: " + clip(status, 60) + because(reason) + ".", false
		}

	case "plan":
		if n := len(r.list("steps")); n > 0 && !r.yes("fallback") {
			return fmt.Sprintf("The model planned %s: %s.", Plural(n, "step"), r.names("steps", 6)), false
		}
		return "The model could not make a plan, so the whole task is one step.", false
	case "input_file":
		return path + " is only read in this task, so it gets no step.", false
	case "no_work":
		is := "is"
		if len(r.list("files")) > 1 {
			is = "are"
		}
		if r.count("held_by") == 0 {
			return fmt.Sprintf("%s has nothing to do: %s %s an example that you gave.", step, files, is), false
		}
		return fmt.Sprintf("%s has nothing to do: %s %s what step %d is checked against.", step, files, is, r.count("held_by")), false
	case "agreed":
		if r.str("text") == "" {
			return "The model did not say how the parts of the program fit together.", false
		}
		return "Agreed on how the parts of the program fit together: " + r.names("parts", 8) + ".", false
	case "rule_tried":
		if r["stands"] == true {
			return fmt.Sprintf("A rule of the task does not hold: %s (%s)", r.str("rule"), r.str("case")), true
		}
		switch r.str("why") {
		case "cannot be tried", "the program is not started":
			return fmt.Sprintf("No case could be run for a rule of the task: %s", r.str("rule")), false
		case "not judged":
			return fmt.Sprintf("A rule of the task was not tried to the end: %s", r.str("rule")), false
		case "the task does not speak of it":
			return fmt.Sprintf("The task says nothing about this message of the program, so it was not tried: %s", r.str("rule")), false
		}
		return fmt.Sprintf("A rule of the task was tried: %s", r.str("rule")), false
	case "case_refused":
		return fmt.Sprintf("The program refused `%s` without a word, so the model writes that case again.", r.str("command")), false
	case "second_programs":
		return fmt.Sprintf("%d other programs for the same task tried the case: %d of them print the same.", r.count("programs"), r.count("same")), false
	case "case_doubted":
		return fmt.Sprintf("The case %s may ask for something that the task rules out (%s): it stays, and the program is not changed for it.", r.str("script"), r.str("value")), true
	case "case_open":
		return fmt.Sprintf("It is not clear from the task what must be printed in the case %s: it stays, and the program is not changed for it.", r.str("script")), true
	case "third_judge":
		return fmt.Sprintf("Two answers to what `%s` must print did not agree, so a third one decided.", r.str("command")), false
	case "case_self_made":
		return fmt.Sprintf("The case %s gave the program a file that it makes itself. It is tried without that file.", r.str("script")), false
	case "case_again_written":
		return "A case that the model thought up showed nothing, so it writes another.", false
	case "no_answer":
		return "Nobody could say what a case must print, so its rule is not called tried.", false
	case "yes_over":
		return "The program has changed since you said that it is right, so that does not count for it any more.", false
	case "left_open":
		return "The task does not decide what a case asks for, so the program is not changed for it.", false
	case "cases_parted":
		return fmt.Sprintf("Some of the cases in step %.0f pass now. They are in step %.0f, and the report names only the others.", r.num("step"), r.num("done")), false
	case "case_again":
		if r["right"] == true {
			return fmt.Sprintf("The case %s was wrong, not the program: it is corrected.", r.str("script")), false
		}
		return fmt.Sprintf("The case %s was looked at again: it stays.", r.str("script")), false
	case "hands_free":
		if r["waits"] == true {
			return fmt.Sprintf("The program of step %.0f waits for somebody to type something, which the task does not say: that is repaired.", r.num("step")), true
		}
		return fmt.Sprintf("The program of step %.0f does not wait for the keyboard.", r.num("step")), false
	case "rules_tried":
		if r.num("tried") < r.num("rules") {
			return fmt.Sprintf("Everything passes, so %.0f of the %.0f rules of the task were tried, each with a case that the model thought up: %.0f broken.", r.num("tried"), r.num("rules"), r.num("broken")), false
		}
		return fmt.Sprintf("Everything passes, so the rules of the task were tried one by one, each with a case that the model thought up: %.0f broken.", r.num("broken")), false
	case "unrun":
		if r.num("places") == 0 {
			return "Every message that the program can print was printed in a check.", false
		}
		return fmt.Sprintf("No check makes the program print %.0f of its messages; the report names them.", r.num("places")), false
	case "scratch_removed":
		return fmt.Sprintf("%s was for trying things out, so it was removed.", r.str("name")), false
	case "small_edit":
		if problem := r.str("problem"); problem != "" {
			return fmt.Sprintf("The places to change in %s did not fit (%s): the file is written whole.", r.str("path"), problem), false
		}
		return fmt.Sprintf("Changed only some lines of %s.", r.str("path")), false
	case "unplanned":
		return fmt.Sprintf("The plan had no step for %s, which the task starts: one was added.", r.str("name")), false
	case "copies_not_kept":
		return "What was set aside could not be copied a second time: " + r.str("error"), true
	case "not_asked":
		return fmt.Sprintf("The model planned a step for %s, which the task does not ask for: the program makes it itself. Left out.", r.str("name")), false
	case "renamed":
		return fmt.Sprintf("%s has the name of a module of Python; it is called %s instead.", r.str("from"), r.str("to")), false
	case "part_apart":
		if !r.yes("apart") {
			return fmt.Sprintf("Step %d: %s uses this part now, so it proves it.", r.count("step"), r.str("program")), false
		}
		return fmt.Sprintf("Step %d: %s does not use this part, so it does not prove it.", r.count("step"), r.str("program")), true
	case "not_a_file":
		return fmt.Sprintf("The model planned a step for %q, which is no file to write: left out.", r.str("name")), false
	case "check_proposed":
		text := fmt.Sprintf("The model proposed a check for step %d: %s", r.count("step"), clip(r.str("check"), 160))
		if no := clip(r.str("rejected"), 160); no != "" {
			text += " — not usable: " + no
		}
		return text, false
	case "proposal_undone":
		if lost := r.names("lost", 6); lost != "" {
			return "Trying a proposed check changed files that could not be put back: " + lost + ".", true
		}
		return "Trying a proposed check had changed files" + because(files) + ". They are as before again.", false

	case "attempt":
		return fmt.Sprintf("%s: try %d begins.", step, r.count("n")), false
	case "attempt_over":
		return fmt.Sprintf("%s: try %d did not succeed%s. The next one starts with a fresh mind.", step, r.count("n"), because(reason)), false
	case "interrupted_attempt":
		return fmt.Sprintf("%s: try %d was cut off in the middle.", step, r.count("n")), false
	case "straight_to_file":
		return step + " makes one file, so the model is asked for " + path + " at once.", false
	case "mend_line":
		if !r.yes("came") {
			return fmt.Sprintf("The program could not be read at line %d of %s. The model was asked for that line alone, and no repair came.", r.count("line"), path), false
		}
		return fmt.Sprintf("The program could not be read at line %d of %s, so the model was asked for that line alone.", r.count("line"), path), false
	case "mend_draft":
		return fmt.Sprintf("Another version of %[2]s could not be read at line %[1]d, so the model was asked for that line alone.", r.count("line"), path), false
	case "as_told":
		return fmt.Sprintf("The compiler said exactly how line %d of %s is written. That was done without asking the model: %s.", r.count("line"), path, clip(r.str("what"), 80)), false
	case "spared":
		if r.count("to") == 0 {
			return "The language now reads the whole file. This turn is not taken from the try.", false
		}
		return fmt.Sprintf("The language got from line %d to line %d. This turn is not taken from the try.", r.count("from"), r.count("to")), false
	case "unseen_write_refused":
		return path + " is too long to be shown whole, so it was not written whole: what nobody saw would be lost.", false
	case "other_language":
		return "The model wanted to write " + path + ", a program in another language. Programs are written in Blood here: refused.", false
	case "turn":
		return turn(r)
	case "no_action":
		problem := clip(r.str("problem"), 120)
		if r.yes("cut") {
			problem = why(r.str("cut"))
		}
		return "The reply of the model was of no use" + because(problem) + ". It is asked again.", false
	case "failing_test":
		if r.yes("shows") {
			return "A test now shows what is wrong (" + clip(r.str("path"), 60) + "). It fails, and has to pass after the repair.", false
		}
		return "A test for what is wrong was written, but it does not show the mistake yet.", false
	case "prove":
		return "Nothing had tested step " + r.names("steps", 6) + ". The model writes a test for it now.", false
	case "rework":
		if r.yes("accepted") {
			return "A person looked at the result and said that it is right. The checks run once more.", false
		}
		return "A person asked for more work on it" + because(clip(r.str("said"), 100)) + ".", false
	case "search_refused":
		return "The model wanted to search the whole disk, which takes minutes. It was told to stay in the project.", false
	case "command_cut":
		return "A command of the model was cut off at a quote. It was not run, and the model was told how to write it.", false
	case "repeat_refused":
		return "The model wanted to do the same thing again" + because(clip(r.str("call"), 100)) + " and was told to do something else.", false
	case "compact":
		return "The conversation got long and was shortened to the facts.", false
	case "reply_reused":
		return "A reply from before the interruption is used.", false
	case "reply_continued":
		return "The model goes on with a reply that had been cut off.", false
	case "overflow":
		return "The question was too long for the model and was shortened.", false
	case "diagnosis":
		if text := clip(r.str("text"), 300); text != "" && !r.yes("cut") {
			return "What is wrong, says the model: " + text, false
		}
		return "The model was asked what is wrong, but had no answer.", false
	case "version":
		return "Another version of " + path + " was tried: " + verdict(r) + ".", false
	case "beside_the_check":
		return "The model wrote " + path + ", which the check of step " + fmt.Sprint(r.count("step")) + " does not read: no other version of it was tried.", false
	case "copied_part_left_out":
		if r.yes("kept") {
			return "The model had copied other files into " + path + "; that part was left out.", false
		}
		return "The model had copied other files into " + path + "; without that part it was no better.", false
	case "farther":
		return step + " got farther than before.", false
	case "broke":
		return "This change broke finished work (step " + r.names("broken", 6) + "). The model has to repair it.", true
	case "closed":
		return "Python could not read " + path + " as the model wrote it: a bracket, a quote or a colon was missing, and was added.", false
	case "new_part":
		return path + " is still as it was before this step, so the model was asked for the new part alone first.", false
	case "once_more":
		return "Every step has ended, so what did not end well is taken up again (step " + r.names("steps", 6) + ").", false
	case "final_look":
		if !r.yes("steady") {
			return "The finished program was tried again, and it does not always give the same answer.", true
		}
		return "The finished program was tried again on the example, and on variations of it.", false
	case "finished_work_restored":
		return fmt.Sprintf("Step %d had damaged finished work, so that was put back%s.", r.count("step"), because(files)), false
	case "typed_in":
		return "The program had the answer of the example typed into it, so it does not count as done.", true
	case "protected_restored":
		return "The model changed what belongs to a check" + because(files) + ". It was put back.", false
	case "given_restored":
		return "A command had changed what the records say of your steps and checks. They are as you gave them again.", false
	case "put_back":
		return step + " had to move files, but the model replaced or deleted them" + because(files) + ". They were put back.", false
	case "content_may_change":
		return step + " may change what is in the files that it moves" + because(files) + ": its check asks for that.", false
	case "copies_restored":
		return "A command had changed the copies that untildone keeps for itself. They were put back.", false
	case "copies_not_restored":
		return "The copies that untildone keeps for itself were damaged and could not be put back" + because(clip(r.str("error"), 120)) + ".", true
	case "no_second_copy":
		return "There is no second copy of the protected files" + because(clip(r.str("error"), 120)) + ". The work goes on.", true
	case "back_to_best":
		return step + " goes back to its best version so far.", false
	case "best_kept":
		return step + " goes on from the files as they are. The best version before that is kept in .untildone/set-aside.", false
	case "changed_between":
		return "Files that were changed by hand since the last run stay as they are: " + files + ".", false
	case "goal_instead":
		return "The plan named only files that are there already, so the whole task is the step.", false
	case "old_output":
		return fmt.Sprintf("Step %d passed its check only because of files that an earlier version of the program had written: %s. The program does not write them now.", r.count("step"), r.names("files", 3)), true
	case "not_loaded":
		if r.yes("unused") {
			return fmt.Sprintf("Step %d was only looked for, and no later check runs or loads its program: nothing proves it yet.", r.count("step")), false
		}
		return fmt.Sprintf("A later check runs or loads the program of step %d now.", r.count("step")), false
	case "from_before":
		if r.yes("once") {
			return step + " is right only once: the second time the program dies" + because(clip(r.str("died"), 120)) + ".", false
		}
		return "The check of " + strings.ToLower(step[:1]) + step[1:] + " passed only because of files that an earlier run of the program had left (" + r.names("without", 4) + "). Now the program dies" + because(clip(r.str("died"), 120)) + ".", false
	case "data_afresh":
		if r.yes("passes") {
			return step + " passes its check when what earlier runs of the program had saved is left out.", false
		}
		return step + " was also tried without what earlier runs of the program had saved, and does not pass.", false
	case "start_clean":
		return step + " begins again with the files as they were. The later ones are kept in .untildone/set-aside.", false
	case "step_done":
		switch r.str("how") {
		case "check":
			return step + " is done: its check passes.", false
		case "already passing":
			return step + " is done: its check passed without any work.", false
		case "model's word":
			return step + " is done, but only the model says so: it has no check.", false
		}
		return step + " is done" + because(clip(r.str("how"), 80)) + ".", false
	case "settled":
		if r.yes("empty") {
			return step + " is given up: the model made nothing for it" + because(reason) + ".", true
		}
		return step + " stays as it is: its check does not pass, the best version was kept" + because(reason) + ".", true
	case "weak_check":
		return step + ": its check is weak, a wrong result could pass it too" + because(r.names("why", 2)) + ".", true
	case "regressed":
		return step + " was done, but its check does not pass any more. It is open again.", true
	case "contradiction":
		return "Needs a look: " + reason + ".", true
	case "harness_error":
		lines := strings.Split(strings.TrimSpace(r.str("error")), "\n")
		return "A mistake inside untildone" + because(clip(lines[len(lines)-1], 160)) + ". It costs one try; the work goes on.", true
	}
	return unknown(r)
}

func turn(r row) (string, bool) {
	tool, call := r.str("tool"), clip(r.str("call"), 140)
	what := strings.TrimSpace(strings.TrimPrefix(call, tool))
	done := map[string]string{"write_file": "wrote " + what, "change_file": "changed lines in " + what, "append_file": "added to the end of " + what, "edit_lines": "changed lines in " + what,
		"run": "ran: " + what, "read_file": "read " + what, "delete": "deleted " + what, "note": "made a note: " + what, "done": "says that the step is finished"}[tool]
	tried := map[string]string{"write_file": "write " + what, "change_file": "change lines in " + what, "append_file": "add to " + what, "edit_lines": "change lines in " + what,
		"read_file": "read " + what, "delete": "delete " + what}[tool]
	ok := r["ok"] != false
	text := "The model " + done
	switch {
	case done == "":
		text = "The model did: " + call
		if !ok {
			text += " (failed)"
		}
	case !ok && tried != "":
		text = "The model tried to " + tried + ", which failed"
	case !ok:
		text += " (failed)"
	}
	text = strings.TrimRight(text, ". ") + "."
	if r.yes("cut") {
		text += " Its reply was cut off: " + why(r.str("cut")) + "."
	}
	passes, checked := r["check"].(bool)
	if checked {
		text += " " + strings.ToUpper(verdict(r)[:1]) + verdict(r)[1:] + "."
	}
	return text, !ok || checked && !passes
}

func verdict(r row) string {
	if r.yes("check") {
		return "the check passes"
	}
	return "the check does not pass yet"
}

var (
	inJSON = regexp.MustCompile(`"(?:message|error)":\s*"((?:[^"\\]|\\.)+)"`)
	inCode = regexp.MustCompile(`^\w+\((?:-?\d+, )?['"](.+)['"]\)$`) // ConnectionRefusedError(111, 'Connection refused')
)

func serverSays(text string) string {
	if m := inJSON.FindStringSubmatch(text); m != nil {
		code, _, _ := strings.Cut(text, ":")
		return clip(m[1]+", "+code, 120)
	}
	if m := inCode.FindStringSubmatch(text); m != nil {
		text = m[1]
	}
	return clip(text, 120)
}

func stopped(reason string) string {
	switch {
	case strings.HasPrefix(reason, "exit -"):
		return "it was killed"
	case strings.HasPrefix(reason, "exit "):
		return "it ended with an error"
	case strings.HasPrefix(reason, "no sign of life"):
		return "it gave no sign of life"
	}
	return reason
}

// unknown is for the entries of a newer engine: its own name for it and what it says about it.
func unknown(r row) (string, bool) {
	kind := oneLine(strings.ReplaceAll(r.str("event"), "_", " "))
	if kind == "" {
		kind = "an entry without a name"
	}
	var keys, parts []string
	for key := range r {
		if key != "t" && key != "event" && r.yes(key) {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)
	for _, key := range keys {
		parts = append(parts, clip(key, 40)+" "+clip(plain(r[key]), 80))
	}
	first := []rune(kind)
	text := string(unicode.ToUpper(first[0])) + string(first[1:])
	if len(parts) > 0 {
		text += ": " + strings.Join(parts, ", ")
	}
	return text, strings.Contains(kind, "error") || strings.Contains(kind, "fail")
}

// Plural is "1 step", "3 steps".
func Plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

func modelName(name string) string {
	if name = oneLine(name); name == "" {
		return "of the server"
	}
	if strings.HasSuffix(name, ".gguf") {
		return strings.TrimSuffix(filepath.Base(name), ".gguf")
	}
	return clip(name, 80)
}

func exchangeOf(line []byte) (Exchange, bool) {
	r, ok := decodeRow(line)
	if !ok {
		return Exchange{}, false
	}
	e := Exchange{Time: r.time("t"), Thinking: r.str("thinking"), Reply: r.str("reply")}
	if r.yes("cut") {
		e.Cut = why(plain(r["cut"]))
	}
	for _, m := range r.rows("new") {
		e.New = append(e.New, Message{Role: m.str("role"), Content: m.str("content")})
	}
	return e, true
}

// parseTask reads a TASK.md with the parser of the engine: the goal, and the text of each step. With one of its own, the screen did
// not know the record of a task again whose file had a code block, the line of a draft and the like in it.
func parseTask(text string) (goal string, steps []string) {
	goal, items := task.ParseMarkdown(text)
	for _, s := range items {
		steps = append(steps, s.Text)
	}
	return goal, steps
}

func title(goal string) string {
	for line := range strings.Lines(goal) {
		if line = clip(strings.TrimLeft(line, "# \t"), 200); line != "" {
			return line
		}
	}
	return ""
}

// startedAgain decodes the line: there are few of these, and the spaces in it are not fixed.
func startedAgain(line []byte) bool {
	r, ok := decodeRow(line)
	return ok && r.yes("again")
}
