package workspace

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/KakkoiDev/untildone/internal/actions"
	"github.com/KakkoiDev/untildone/internal/proc"
	"github.com/KakkoiDev/untildone/internal/py"
)

const tooLarge = 10_000_000 // bytes; reading more would fill the memory

// Act executes a file tool or command. It gives ok and the text for the model.
func (s *Space) Act(a *actions.Action) (bool, string) {
	if a.Tool == "run" {
		code, text := s.Run(s.withCat(s.withSed(s.stayHere(Unrooted(a.Get("command"))))), 0, false)
		if text == "" {
			text = "(no output)"
		}
		return code == 0, fmt.Sprintf("exit %d\n%s", code, text)
	}
	if actions.Carries(a.Tool) {
		return s.carry(a.Tool, a.Get("path"), a.Get("to"))
	}
	path, err := s.Resolve(a.Get("path"))
	if a.Tool == "delete" { // a link is deleted itself, not the file it leads to. Only not when the check may need that
		if place, wrong := s.resolve(a.Get("path"), false); wrong == nil && (err != nil || !s.IsProtected(s.Rel(path))) {
			path, err = place, nil
		}
	}
	if err != nil {
		return false, "error: " + err.Error()
	}
	rel := shown(s.Rel(path))
	ok, text, err := s.act(a, path, rel)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return false, fmt.Sprintf("error: %s does not exist. Create it with write_file, or use one of these files:\n%s", rel, s.Listing(25))
	case err != nil:
		return false, "error: " + proc.Error(err)
	}
	return ok, text
}

func (s *Space) act(a *actions.Action, path, rel string) (bool, string, error) {
	info, err := os.Stat(path)
	there, _ := os.Lstat(path)
	odd := there != nil && (err != nil || !info.IsDir() && !info.Mode().IsRegular()) // opening a pipe waits for ever
	if odd && a.Tool != "write_file" && a.Tool != "delete" {
		return false, "error: " + rel + " is a pipe, a socket or a link to nothing, not a file", nil
	}
	large := info != nil && !info.IsDir() && info.Size() > tooLarge
	if large && (a.Tool == "read_file" || a.Tool == "edit_lines") {
		return false, fmt.Sprintf("error: %s is too large for this (%d bytes). Use run with head, tail or grep.", rel, info.Size()), nil
	}
	if a.Tool == "read_file" {
		return s.read(a, path)
	}
	if s.IsProtected(s.Rel(path)) {
		return false, refused(rel, "changed", ". Change the code it tests."), nil
	}
	switch content := a.Get("content"); a.Tool {
	case "delete":
		return s.remove(path, rel)
	case "write_file":
		if err := mkdir(filepath.Dir(path)); err != nil {
			return false, "", err
		}
		before := ""
		if odd {
			if err := os.Remove(path); err != nil {
				return false, "", err
			}
		} else if info != nil && !info.IsDir() && !large {
			if before, err = py.ReadText(path); err != nil {
				return false, "", err
			}
		}
		if err := overwrite(path, content); err != nil {
			return false, "", err
		}
		return true, fmt.Sprintf("wrote %s (%d lines)", rel, len(py.Splitlines(content))) + partial(a) + difference(before, py.Newlines(content)), nil
	case "append_file":
		if err := mkdir(filepath.Dir(path)); err != nil {
			return false, "", err
		}
		if err := extend(path, content); err != nil {
			return false, "", err
		}
		return true, fmt.Sprintf("added %d lines to %s", len(py.Splitlines(content)), rel) + partial(a), nil
	case "edit_lines":
		return editLines(a, path, rel)
	}
	return false, "error: unknown tool " + a.Tool, nil
}

func (s *Space) read(a *actions.Action, path string) (bool, string, error) {
	if isDir(path) {
		entries, err := os.ReadDir(path)
		if err != nil {
			return false, "", err
		}
		names := []string{}
		for _, e := range entries[:min(80, len(entries))] {
			names = append(names, shown(e.Name()))
		}
		return true, "a folder with: " + strings.Join(names, ", "), nil
	}
	text, err := py.ReadText(path)
	whole, most := Long, 4000
	if s.Page > 0 { // what is over the room is cut out of the middle, and those lines the model can never read
		whole, most = min(whole, s.Page), min(most, s.Page-100) // 100: the line under the page
	}
	switch {
	case err != nil:
		return false, "", err
	case text == "":
		return true, "(the file is empty)", nil
	case py.Len(text) <= whole:
		return true, text, nil
	}
	from := 1
	if a.Get("from_line") != "" {
		n, ok := a.Int("from_line")
		if !ok {
			return false, "error: " + notNumber(a.Get("from_line")), nil
		}
		if n != 0 {
			from = n
		}
	}
	return true, page(text, from, most, s.MarkCuts), nil
}

// remove moves, it does not destroy: a small model may be wrong.
func (s *Space) remove(path, rel string) (bool, string, error) {
	if _, err := os.Lstat(path); err != nil {
		return false, fmt.Sprintf("error: %s does not exist", rel), nil
	}
	if s.holdsProtected(path) {
		return false, fmt.Sprintf("error: %s is part of the check and cannot be removed", rel), nil
	}
	if err := setAside(path, s.at(aside("deleted")), s.Rel(path)); err != nil {
		return false, "", err
	}
	return true, "removed " + rel, nil
}

func (s *Space) holdsProtected(folder string) bool {
	for name := range s.protected {
		if strings.HasPrefix(name, s.Rel(folder)+"/") {
			return true
		}
	}
	return false
}

func notNumber(text string) string { return "invalid literal for int() with base 10: " + py.Repr(text) }

func editLines(a *actions.Action, path, rel string) (bool, string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return false, "", err
	}
	lines := py.SplitlinesKeep(string(data)) // as they are: the lines that stay keep their bytes and line ends
	first, ok := a.Int("first")
	if !ok {
		return false, "error: " + notNumber(a.Get("first")), nil
	}
	last, ok := a.Int("last")
	if !ok {
		return false, "error: " + notNumber(a.Get("last")), nil
	}
	if first < 1 || first > len(lines)+1 || last < first-1 || last > len(lines) {
		return false, fmt.Sprintf("error: %s has %d lines; first and last must be inside. Nothing changed.", rel, len(lines)), nil
	}
	after := strings.Join(lines[:first-1], "") + a.Get("content") + strings.Join(lines[last:], "")
	if err := overwrite(path, after); err != nil {
		return false, "", err
	}
	text := func(s string) string { return py.Newlines(py.Decode([]byte(s))) }
	return true, fmt.Sprintf("replaced lines %d-%d of %s", first, last, rel) + difference(text(string(data)), text(after)), nil
}

// mkdir is Path.mkdir(parents=True, exist_ok=True), with its errors.
func mkdir(folder string) error {
	err := os.Mkdir(folder, 0o777)
	if errors.Is(err, fs.ErrNotExist) && filepath.Dir(folder) != folder {
		if err := mkdir(filepath.Dir(folder)); err != nil {
			return err
		}
		return mkdir(folder)
	}
	if err != nil && isDir(folder) {
		return nil
	}
	return err
}

// Overwrite is overwrite for a file of the person, such as TASK.md.
func Overwrite(path, text string) error { return overwrite(path, text) }

// overwrite puts text into the file. When that fails half way (a full disk), what was there comes back, and half of a new file goes: of a
// TASK.md it is a task with fewer steps, and of a program something that a check can take for the whole.
func overwrite(path, text string) error {
	_, missing := os.Lstat(path)
	var before []byte
	old := errors.New("too large to keep")
	if info, err := os.Stat(path); err != nil || info.Size() <= tooLarge {
		before, old = os.ReadFile(path)
	}
	err := os.WriteFile(path, []byte(text), 0o666)
	if old == nil && err != nil && !errors.Is(err, fs.ErrPermission) {
		os.WriteFile(path, before, 0o666)
	} else if err != nil && errors.Is(missing, fs.ErrNotExist) {
		os.Remove(path)
	}
	return err
}

// extend adds text at the end, on a line of its own.
func extend(path, text string) error {
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o666)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	size := info.Size()
	if size > 0 {
		last := make([]byte, 1)
		if _, err := file.ReadAt(last, size-1); err != nil {
			return err
		}
		if last[0] != '\n' && last[0] != '\r' {
			text = "\n" + text
		}
	}
	if _, err := file.WriteAt([]byte(text), size); err != nil {
		file.Truncate(size)
		return err
	}
	return nil
}

func partial(a *actions.Action) string {
	if !a.Partial {
		return ""
	}
	last, lines := "", py.Splitlines(strings.TrimRight(a.Get("content"), "\n"))
	if len(lines) > 0 {
		last = lines[len(lines)-1]
	}
	return ". Your reply was cut off, so only this much was saved. The last saved line is: " + py.Repr(last) + ". " +
		"Use append_file to add the rest from there."
}

// numbered is a page of a long file with line numbers, for edit_lines.
func numbered(text string, start int) string { return page(text, start, 4000, false) }

// page shows the lines from start on, as many as fit in most characters. marked says of a line that is cut how much of it is missing
// (the rule long-line-marked): unsaid, the model took the beginning for the line, and edit_lines would have put that in its place.
func page(text string, start, most int, marked bool) string {
	lines, out, size := py.Splitlines(text), []string{}, 0
	start = min(max(1, start), len(lines))
	for n := start; n <= len(lines); n++ {
		size += py.Len(lines[n-1]) + 6
		if size > most && len(out) > 0 {
			return strings.Join(out, "\n") + fmt.Sprintf("\n[%d lines in all; continue with from_line=%d]", len(lines), n)
		}
		row := fmt.Sprintf("%d| %s", n, py.Head(lines[n-1], 400))
		if rest := py.Len(lines[n-1]) - 400; rest > 0 && marked {
			row += fmt.Sprintf(" ... [%d more characters of this line are not shown]", rest)
		}
		out = append(out, row)
	}
	return strings.Join(out, "\n")
}

// Clip keeps head and tail of a long output: errors come last, the command's own header comes first. keepTail is 0.6 unless there is a reason.
func Clip(text string, limit int, keepTail float64) string {
	size := py.Len(text)
	if size <= limit {
		return text
	}
	tail := int(float64(limit) * keepTail)
	end := py.Tail(text, tail)
	if tail == 0 { // text[-0:] is all of it
		end = text
	}
	return fmt.Sprintf("%s\n... [%d characters left out] ...\n%s", py.Head(text, limit-tail), size-limit, end)
}
