package workspace

import (
	"errors"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
)

var workspaceHabit = py.Compile(`(?<![\w.~/-])/workspace(?=/|\s|$|[;&|"')])`)

// Unrooted reads `/workspace/x` as this folder: it is a habit from training data, not a real path.
func Unrooted(text string) string {
	if exists("/workspace") || !strings.Contains(text, "/workspace") {
		return text
	}
	return workspaceHabit.Sub(".", text)
}

// parts are the pieces of a path, without "." and empty ones.
func parts(name string) []string {
	out := []string{}
	for _, part := range strings.Split(name, "/") {
		if part != "" && part != "." {
			out = append(out, part)
		}
	}
	return out
}

// realpath follows every link of an absolute path. What does not exist stays as it is written, also a link that leads to itself.
func realpath(name string) string {
	at, rest, open := "/", parts(name), map[string]bool{}
	for len(rest) > 0 {
		part := rest[0]
		rest = rest[1:]
		if link, done := strings.CutPrefix(part, "/"); done { // the end of a link, see below
			delete(open, link)
			continue
		}
		if part == ".." {
			at = path.Dir(at)
			continue
		}
		next := path.Join(at, part)
		target, err := os.Readlink(next)
		if err != nil || open[next] {
			at = next
			continue
		}
		if strings.HasPrefix(target, "/") {
			at = "/"
		}
		open[next] = true
		rest = append(append(parts(target), "/"+next), rest...)
	}
	return at
}

// under gives the name below root, or false.
func (s *Space) under(full string) (string, bool) {
	if s.Root == "/" {
		return strings.TrimPrefix(full, "/"), full != "/"
	}
	return strings.CutPrefix(full, s.Root+"/")
}

// Resolve makes an absolute path of what the model calls a file; an error when that is outside the workspace.
func (s *Space) Resolve(name string) (string, error) { return s.resolve(name, true) }

// resolve without follow gives the place of a link, not the file it leads to.
func (s *Space) resolve(name string, follow bool) (string, error) {
	name = Unrooted(strings.Trim(py.Strip(name), "`'\""))
	if strings.Contains(name, "\x00") {
		return "", errors.New("lstat: embedded null character in path")
	}
	names, inside := parts(name), true
	if strings.HasPrefix(name, "/") {
		if rel, ok := s.under(realpath(name)); ok {
			names = parts(rel)
		} else if realpath(name) == s.Root {
			names = nil
		} else {
			inside = len(names) == 1
		}
	} else if len(names) > 0 && names[0] == filepath.Base(s.Root) && !exists(s.at(names[0])) {
		names = names[1:]
	}
	full := s.Root + "/" + strings.Join(names, "/")
	if last := len(names) - 1; follow || last < 0 || names[last] == ".." {
		full = realpath(full)
	} else {
		full = filepath.Join(realpath(filepath.Dir(full)), names[last])
	}
	if _, ok := s.under(full); !ok || !inside || strings.Contains(strings.ToLower(full)+"/", "/.untildone/") {
		return "", errors.New("use a file path inside the workspace, like src/app.py (got " + py.Repr(name) + ")")
	}
	return full, nil
}

var leadingCDFallback = regexp.MustCompile(`^(\s*)cd[ \t]+('[^']*'|"[^"]*"|[^ \t\r\n;&|]+)[ \t]*\|\|[ \t]*cd[ \t]+(?:~|/)(\s|[;&|]|$)`)

// stayHere keeps a failed leading cd from making the rest of a model command run in the home or root folder.
func (s *Space) stayHere(command string) string {
	match := leadingCDFallback.FindStringSubmatchIndex(command)
	if match == nil {
		return command
	}
	name := command[match[4]:match[5]]
	if strings.HasPrefix(name, "'") || strings.HasPrefix(name, `"`) {
		name = name[1 : len(name)-1]
	}
	if name == "" || strings.ContainsAny(name, "$`\\*?[]{}#()<>") || strings.HasPrefix(name, "~") || name == "-" {
		return command // the shell may expand these into a folder that exists
	}
	place := name
	if !filepath.IsAbs(place) {
		place = filepath.Join(s.Root, place)
	}
	if _, err := os.Stat(place); !errors.Is(err, os.ErrNotExist) {
		return command
	}
	return command[match[2]:match[3]] + "cd ." + command[match[6]:match[7]] + command[match[1]:]
}
