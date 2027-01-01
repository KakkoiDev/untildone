package worker

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/actions"
	"github.com/KakkoiDev/untildone/internal/llm"
	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// The rule small-edits: a file that is there can be changed in places, with `change_file`. A model that wanted to put one line right was offered
// only `write_file` for a file of less than 5000 characters, and no prompt helps against a tool that is not shown: in the runs of bigger projects
// a 40B model spent a fifth of its time on writing files again of which less than a tenth changed, and now and then it lost a line that was right.
//
// The places are named by the lines themselves, not by their numbers: a model copies better than it counts.

// fewestToChange lines: a file shorter than this is as quickly written again.
const fewestToChange = 10

const (
	oldMark = "<<<<<<< OLD\n"
	changer = "You change one file at a time. Reply with the places that change only, in the form you are asked for, and nothing else."
)

var placeBlock = regexp.MustCompile(`(?s)<<<<<<< ?OLD[ \t]*\n(.*?)(?:^|\n)=======[ \t]*\n(.*?)(?:^|\n)?>>>>>>>`)

// aMark is a line of the reply that begins a place, also in another form than the one that was asked for, or parts it; anEnd is one that ends it.
var (
	aMark       = regexp.MustCompile(`(?m)^(?:[ \t]*<<<<<<<|=======[ \t\r]*$)`)
	anEnd       = regexp.MustCompile(`(?m)^[ \t]*>>>>>>>`)
	placeBegins = regexp.MustCompile(`(?m)^[ \t]*<<<<<<<`)
)

var blockOpened = regexp.MustCompile("^\\s*```\\w*[ \\t]*\\n")

// begunTwice: a model began its reply once more, perhaps in a code block, behind the mark that the reply was begun with.
var begunTwice = regexp.MustCompile("^\\s*<<<<<<< ?OLD[ \\t]*\\n\\s*(?:```\\w*[ \\t]*\\n)?(<<<<<<< ?OLD[ \\t]*\\n)")

// canChange: the file is there, is text that the one who changes it can be shown whole, and has more than a few lines.
func (a *attempt) canChange(path string) bool {
	full, err := a.space.Resolve(path)
	if err != nil || !isFile(full) || path == a.unseen || a.space.IsProtected(a.space.Rel(full)) || a.unwritable(path) {
		return false
	}
	room := writerShows(share(a.jobRoom(), 0.5))
	if longerThan(full, room) {
		return false
	}
	text, isText := readStrict(full)
	return isText && strings.Count(text, "\n") >= fewestToChange && py.Len(text)+py.Len(path)+40 <= room
}

// changeable are the files that `change_file` may name now: of those that may be written, or of all when any may be.
func (a *attempt) changeable() []string {
	if ruleOff("small-edits") {
		return nil
	}
	files := a.mayWrite()
	if len(files) == 0 {
		for _, full := range a.space.FilesN(100) {
			files = append(files, a.space.Rel(full))
		}
	}
	return keepIf(files, a.canChange)
}

// changed puts the places of the reply into the text. problem says why it cannot be done; then the text is not touched.
func changed(text, reply string) (now string, places int, problem string) {
	reply = begunTwice.ReplaceAllString(reply, "$1")
	found := placeBlock.FindAllStringSubmatch(reply, -1)
	if len(found) == 0 {
		return text, 0, "no place came in the form that was asked for"
	}
	// Each place has two such marks, and one that ends it. With more of them the end of a place is missing, and it or the marks would be in the file; or a line of the
	// file looks like a mark, and nobody knows which one parts the old lines from the new ones.
	if len(aMark.FindAllString(reply, -1)) != 2*len(found) || len(anEnd.FindAllString(reply, -1)) != len(found) {
		return text, 0, "the marks of a place are missing, or there are too many"
	}
	now = text
	for _, m := range found {
		old, new := m[1], m[2]
		if strings.TrimSpace(old) == "" {
			return text, 0, "the old lines of a place are empty"
		}
		at, end := whereIs(now, old)
		if trimmed := strings.Trim(old, "\n"); at < 0 && trimmed != old {
			at, end = whereIs(now, trimmed)
			new = strings.Trim(new, "\n")
		}
		if inBlock := blockOpened.ReplaceAllString(old, ""); at < 0 && inBlock != old && strings.TrimSpace(inBlock) != "" && !strings.HasPrefix(new, "```") {
			at, end = whereIs(now, inBlock) // it opened a code block behind the mark that its reply was begun with; not when that may be a line of the file
		}
		if at < 0 {
			return text, 0, "these lines are not in the file, or more than once: " + py.Head(firstLine(strings.TrimSpace(old)), 80)
		}
		if new != "" && !strings.HasSuffix(new, "\n") {
			new += "\n"
		}
		if fromWindows(now[at:end], now) { // the line ends of Windows stay, also those of the new lines
			new = strings.ReplaceAll(new, "\n", "\r\n")
		}
		now = now[:at] + new + now[end:]
	}
	return now, len(found), ""
}

// fromWindows: all lines of this place end as on Windows; of a last line without an end, those of the whole text. Where both kinds stand in
// one place nobody knows which new line is which, and they get the plain one.
func fromWindows(place, text string) bool {
	if !strings.Contains(place, "\n") {
		place = text
	}
	lines := strings.Count(place, "\n")
	return lines > 0 && strings.Count(place, "\r\n") == lines
}

// plainText is a file as the model is asked about it, without the byte order mark, which it cannot name and which hid the first line; asBefore
// gives it back. The line ends stay as they are (see changed), but not in a shell script, which those of Windows break.
func plainText(raw, ending string) (text string, asBefore func(string) string) {
	text, mark := strings.CutPrefix(raw, "\ufeff")
	if (ending == ".sh" || ending == ".bash") && fromWindows(text, text) {
		text = py.Newlines(text)
	}
	return text, func(now string) string {
		if mark {
			now = "\ufeff" + now
		}
		return now
	}
}

// whereIs finds whole lines that are in the text exactly once; white space at the end of a line does not count. -1: not once.
func whereIs(text, lines string) (at, end int) {
	bare := func(line string) string { return strings.TrimRight(line, " \t\r\n") }
	rows, want := strings.SplitAfter(text, "\n"), strings.Split(lines, "\n")
	at = -1
	for n, start := 0, 0; n+len(want) <= len(rows); n++ {
		same := slices.EqualFunc(rows[n:n+len(want)], want, func(a, b string) bool { return bare(a) == bare(b) })
		if same {
			if at >= 0 {
				return -1, 0
			}
			at, end = start, start+len(strings.Join(rows[n:n+len(want)], ""))
		}
		start += len(rows[n])
	}
	return at, end
}

// places asks what changes in the file, from a prompt that holds nothing but the job, as written does.
func (w *Worker) places(step *task.Step, path, change string, temperature float64, seed int64) llm.Reply {
	start := ""
	if w.cfg.Think == 0 || writesQuietly() {
		start = oldMark
	}
	for range fittings {
		said := w.otherThan(step, path, change)
		if change = py.Strip(flat(change)); said == "" && change != "" && change != "(stopped)" && change != noAnswer {
			said = "THE CHANGE TO MAKE: " + py.Head(change, 400) + "\n\n"
		}
		prompt := w.job(step, said+"Now change "+path+", and write only what changes. For each place, one block:\n"+oldMark+
			"the lines as they stand in "+path+" now, copied exactly, enough of them to find the place\n=======\nthe lines that take their place\n>>>>>>> NEW\n"+
			"To add lines, repeat a line next to them in both parts. All other lines of the file stay as they are.", path)
		reply, err := w.ask(request{messages: dialog(changer, prompt, start), temperature: temperature, seed: seed, quiet: writesQuietly()})
		if err == nil {
			reply.Text = begun(start, reply.Text)
			return reply
		}
	}
	return llm.Reply{Finish: "length"}
}

// begun is the reply with the start that was written for it, unless the model wrote it again.
func begun(start, reply string) string {
	head, _, _ := strings.Cut("\n"+reply, "\n=======")
	if start == "" || placeBegins.MatchString(head) {
		return reply
	}
	return start + reply
}

// change carries out `change_file`: with the places that the model names the action becomes the writing of the whole new file, and everything that
// looks at a written file looks at it too. When the places do not fit, the file is asked for whole, as before. False with why: the attempt is over.
func (a *attempt) change(c *call) (bool, string) {
	path, thought := c.Get("path"), c.Get("thought")
	whole := func() (bool, string) {
		c.Action = actions.New("write_file", thought, "path", path)
		c.said = []string{py.Dumps(c.Action, false)}
		return a.fill(c)
	}
	full, err := a.space.Resolve(path)
	if err != nil || !a.canChange(path) {
		return whole()
	}
	raw, _ := os.ReadFile(full) // as it is: all other lines stay, with their ends
	before, asBefore := plainText(string(raw), filepath.Ext(path))
	heat, seed := min(1.2, a.heat+a.idleHeat()), a.seed(a.step.ID, a.step.Attempts, a.turn, "places")
	reply := a.places(a.step, path, cmp.Or(py.Strip(thought), a.diagnosed), heat, seed)
	if reply.Cut == "server" && a.cfg.Over(0) {
		return false, outOfTime
	}
	tokens, _ := c.row.Get("tokens").(int)
	spent, _ := c.row.Get("s").(float64)
	c.row.Set("s", py.Round(spent+reply.Seconds, 1))
	c.row.Set("tokens", tokens+reply.Usage["completion_tokens"])
	after, places, problem := changed(before, reply.Text)
	if why := cutBy(reply); problem == "" && why != "" {
		problem = "the reply was cut off (" + why + ")" // a place may be missing
	}
	if problem == "" && after == before {
		problem = "the new lines are the old ones"
	}
	a.log("small_edit", "step", a.step.ID, "attempt", a.step.Attempts, "turn", a.turn, "path", path, "places", places, "lines", strings.Count(before, "\n"),
		"tokens", reply.Usage.Tokens("completion_tokens"), "s", py.Round(reply.Seconds, 1), "problem", problem)
	if problem != "" {
		return whole()
	}
	c.said = append(c.said, fmt.Sprintf("Now write only what changes in %s.", path), strings.TrimSpace(reply.Text))
	c.Action, c.places = actions.New("write_file", thought, "path", path, "content", asBefore(after)), places
	return true, ""
}
