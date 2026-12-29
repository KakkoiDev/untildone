package worker

import (
	"path/filepath"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// draftLines: how many lines of one other version are asked for alone. Each takes one to three seconds, the version took ten.
const draftLines = 6

// readable is the rule mended-drafts: another version of a file that its language refuses is repaired as a written file is, first as the
// compiler says (as-told), then line by line (mend-line), and only then judged.
//
// Of 130 other versions that a 40B model drew in 15 runs, 97 were refused by the Blood compiler and thrown away for it, so what they did
// differently was never tried. One had the right idea after two minutes, that the spaces go behind a cell and not before it, and
// `out.as_bytes()` in its last line; the run went on for seven minutes and failed.
func (a *attempt) readable(step *task.Step, name, path string) (passed bool) {
	if ruleOff("mended-drafts") {
		return false
	}
	before := a.mended // what was asked for once in another version is no repair of this one
	a.mended = map[string]bool{}
	defer func() { a.mended = before }()
	for asked := 0; ; asked++ {
		if _, passed = a.writeAsTold(step); passed || ruleOff("mend-line") || asked == draftLines || a.cfg.Over(0) {
			return passed
		}
		at := refusedAt(step.LastCheck)
		if at == nil {
			return false
		}
		if filepath.IsAbs(at.file) {
			at.file = a.space.Rel(at.file)
		}
		lines, good := a.linesOf(name)
		if at.file != a.space.Rel(path) || !good || at.line > len(lines) {
			return false
		}
		if above := unfinished(at, lines); above > 0 && !ruleOff("line-above") {
			at.line, at.ends = above, at.line
		}
		if a.mended[at.key()] {
			return false
		}
		reply, _, line, _ := a.mend(at)
		step.Draws += 0.25
		a.log("mend_draft", "step", step.ID, "path", at.file, "line", at.line, "says", at.says, "s", py.Round(reply.Seconds, 1), "came", line != "")
		if line == "" {
			return false
		}
		lines[at.line-1] = strings.TrimSuffix(line, "\n")
		write(path, strings.Join(lines, "\n")+"\n")
		if a.check(step) {
			return true
		}
	}
}
