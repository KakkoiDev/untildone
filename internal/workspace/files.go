// Package workspace is files and commands. Nothing here can block forever, escape the folder by accident, or change a protected check file.
package workspace

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/KakkoiDev/untildone/internal/py"
)

var skip = map[string]bool{".git": true, ".untildone": true, "node_modules": true, "__pycache__": true, ".pytest_cache": true, ".venv": true,
	"venv": true, ".mypy_cache": true, ".ruff_cache": true, "target": true, "dist": true, "build": true, ".DS_Store": true}

const (
	Long        = 5000 // characters; a longer file is read in pages and edited by line
	mostFiles   = 4000
	mostFolders = 2000
)

type Space struct {
	Root     string // absolute, without symbolic links
	Prefix   []string
	Timeout  float64        // seconds of one command
	Page     int            // characters of a file that the model can be shown at once; 0: Long
	Left     func() float64 // seconds until the run has to end: no command goes on after that
	Beat     func(due float64, note string)
	Running  func(command string)  // told before OnChild
	OnChild  func(pid int) error   // 0: none any more; a command only begins when this gave no error
	OnTrial  func(*Trial)          // a command is about to be tried, see Try
	OldNot   bool                  // a pipe behind a `!` keeps pipefail, see notInPipe
	OwnCat   bool                  // `cat -A` stays as the cat of this system has it, see withCat
	OwnSed   bool                  // `sed -i` stays as the sed of this system has it, see withSed
	NoVenv   bool                  // commands do not get the .venv of the project, see venv
	OwnWords bool                  // programs speak the language of the person, see inEnglish
	Ordered  func(rel string) bool // the task orders this test to be changed: it is not protected for being named by a check
	Theirs   []string              // tests that the person wrote or changed between two runs: no work of the model, although they came later
	Named    string                // what the person wrote: a secret of the environment that is named there is given to commands
	MarkCuts bool                  // a line that a page of a long file shows only in part says so (the rule long-line-marked)
	Confine  string                // how commands are kept from writing outside of the project folder, see Confinement; "": they are not
	NoReason bool                  // a write that was refused for being outside is not explained, see refused

	protected map[string]frozen
	held      held

	noSettings bool     // the run began without untildone.conf
	keptIn     string   // the folder in .untildone with the copies of the protected files
	wanted     []string // see LookAt
	home       string   // of a Twin: the folder it is a copy of
	probe      string
	setAside   map[string]string    // see SetAside
	lines      string               // where Python notes the lines that it runs; "" when nobody asks
	hung       map[string][2]string // command: the files with which it did not end, and what it said
}

// New prepares the folder root for work. Beat and OnChild may be set afterwards.
func New(root string, prefix []string, timeout float64) *Space {
	if full, err := filepath.Abs(root); err == nil {
		root = full
	}
	if timeout == 0 {
		timeout = 120
	}
	return &Space{Root: realpath(root), Prefix: prefix, Timeout: timeout, Beat: func(float64, string) {}, Running: func(string) {}, OnChild: func(int) error { return nil }, OnTrial: func(*Trial) {}, protected: map[string]frozen{}, hung: map[string][2]string{}}
}

// Rel is the name of a file as the model sees it.
func (s *Space) Rel(path string) string {
	rel, err := filepath.Rel(s.Root, path)
	if err != nil {
		return path
	}
	return rel
}

func (s *Space) at(rel string) string { return filepath.Join(s.Root, rel) }

func exists(path string) bool { _, err := os.Stat(path); return err == nil }
func isDir(path string) bool  { info, err := os.Stat(path); return err == nil && info.IsDir() }

// walk visits every folder that counts, from the top: its folders (links to folders too, which are not entered) and the other names, sorted.
// It ends when visit gives false, and tells which folders could not be read.
func (s *Space) walk(visit func(folder string, dirs, names []string) bool) (closed []string, problem error) {
	var enter func(folder string) bool
	enter = func(folder string) bool {
		entries, err := os.ReadDir(folder)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			closed, problem = append(closed, s.Rel(folder)), err
		}
		var dirs, names, inside []string
		for _, e := range entries {
			path := filepath.Join(folder, e.Name())
			link := e.Type()&fs.ModeSymlink != 0
			if !e.IsDir() && !(link && isDir(path)) {
				names = append(names, e.Name())
			} else if !skip[e.Name()] && !strings.HasSuffix(e.Name(), ".egg-info") {
				dirs = append(dirs, e.Name())
				if !link {
					inside = append(inside, path)
				}
			}
		}
		if !visit(folder, dirs, names) {
			return false
		}
		for _, path := range inside {
			if !enter(path) {
				return false
			}
		}
		return true
	}
	enter(s.Root)
	return closed, problem
}

// Files are the absolute paths of the files that belong to the work. Links do not, and neither do pipes and sockets: reading a pipe never ends.
func (s *Space) Files() []string {
	return s.FilesN(mostFiles)
}

// FilesN stops after limit files.
func (s *Space) FilesN(limit int) []string {
	found, _, _ := s.files(limit)
	return found
}

func (s *Space) files(limit int) (found, closed []string, problem error) {
	found = []string{}
	closed, problem = s.walk(func(folder string, _, names []string) bool {
		for _, name := range names {
			path := filepath.Join(folder, name)
			if skip[name] || strings.HasSuffix(name, ".pyc") || !normal(path) {
				continue
			}
			found = append(found, path)
			if len(found) >= limit {
				return false
			}
		}
		return true
	})
	if len(s.wanted) > 0 && len(found) < limit {
		more, _ := s.inWanted(limit)
		found = union(found, more)
	}
	return found[:min(limit, len(found))], closed, problem
}

// Folders is every folder, as relative names. An empty one made by mistake is as much a leftover as a file.
func (s *Space) Folders() []string {
	found := []string{}
	s.walk(func(folder string, dirs, _ []string) bool {
		for _, d := range dirs {
			found = append(found, s.Rel(filepath.Join(folder, d)))
		}
		return len(found) < mostFolders
	})
	if len(s.wanted) > 0 {
		_, more := s.inWanted(mostFiles)
		for i, path := range more {
			more[i] = s.Rel(path)
		}
		found = union(found, more)
	}
	return found[:min(len(found), mostFolders)]
}

func empty(folder string) bool {
	f, err := os.Open(folder)
	if err != nil {
		return false
	}
	defer f.Close()
	names, _ := f.Readdirnames(1)
	return len(names) == 0
}

func (s *Space) emptyFolders() []string {
	out := []string{}
	for _, d := range s.Folders() {
		if empty(s.at(d)) {
			out = append(out, d)
		}
	}
	return out
}

// Fingerprint is the state of the work by content: rewriting a file with the same bytes is not progress.
func (s *Space) Fingerprint() string {
	digest, unsaid := sha256.New(), int64(0)
	digest.Write([]byte(strings.Join(s.Folders(), "\x00")))
	// Also of the files after the first 4000, by size and time: a change there counted as none, and the check was not run after it.
	for n, path := range s.FilesN(knownMany) {
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		digest.Write([]byte(s.Rel(path) + "\x00"))
		if n < mostFiles && info.Size() < 1_000_000 {
			data, _ := os.ReadFile(path)
			digest.Write(data)
			if unsaid += info.Size(); unsaid > 20_000_000 { // up to 4 GB, which takes longer than a worker may be silent
				s.Beat(15, "tool")
				unsaid = 0
			}
		} else {
			fmt.Fprintf(digest, "%d:%d", info.Size(), info.ModTime().UnixNano())
		}
	}
	return hex.EncodeToString(digest.Sum(nil))
}

// Listing shows the files to the model.
func (s *Space) Listing(limit int) string {
	files, rows := s.Files(), []string{}
	for _, path := range files[:min(limit, len(files))] {
		if info, err := os.Stat(path); err == nil {
			rows = append(rows, fmt.Sprintf("%s (%d bytes)", shown(s.Rel(path)), info.Size()))
		}
	}
	folders := s.emptyFolders()
	for _, d := range folders[:min(10, len(folders))] {
		rows = append(rows, shown(d)+"/ (an empty FOLDER, not a file)")
	}
	if len(files) > limit {
		rows = append(rows, fmt.Sprintf("... and %d more", len(files)-limit))
	}
	if len(rows) == 0 {
		return "(empty)"
	}
	return strings.Join(rows, "\n")
}

// shown is a name for the model and the reports: valid text, also when the bytes of the name are not.
func shown(name string) string { return py.Decode([]byte(name)) }

// isText: a picture of 12 KB counted as a long text file, and an 8B model that got the line tools for it cut its own short program to pieces.
func isText(path string) bool {
	data, err := os.ReadFile(path)
	return err == nil && utf8.Valid(data) && bytes.IndexByte(data, 0) < 0
}

// LongFiles says whether there is a text file too long to rewrite whole. Only then are the line tools worth their complexity.
func (s *Space) LongFiles() bool {
	for _, path := range s.FilesN(500) {
		if info, err := os.Stat(path); err == nil && info.Size() > Long && info.Size() < 1_000_000 && !s.IsProtected(s.Rel(path)) && isText(path) {
			return true
		}
	}
	return false
}
