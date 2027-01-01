package task

import (
	"bufio"
	"io/fs"
	"iter"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
)

// WriteJSON writes the whole file or nothing: a kill in the middle of a save cannot lose the state. The file keeps its permissions.
func WriteJSON(path string, value any) error { return writeText(path, py.DumpsIndent(value, 1)) }

// WriteText writes the whole file or nothing, in the place of a link and not through it.
func WriteText(path, text string) error {
	NoLink(path) // and its permissions are not those of what it led to
	return writeText(path, text)
}

func writeText(path, text string) error {
	mode := os.FileMode(0o666)
	if info, err := os.Stat(path); err == nil && info.Mode().Perm()&0o077 == 0 {
		mode = 0o600
	}
	temp := WithSuffix(path, ".tmp")
	return insist(func() error { return write(temp, path, text, mode) }, path, temp)
}

func write(temp, path, text string, mode os.FileMode) error {
	os.Remove(temp) // left by a kill, perhaps with other permissions
	out, err := os.OpenFile(temp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	_, err = out.WriteString(text)
	if err == nil {
		err = out.Sync()
	}
	if closing := out.Close(); err == nil {
		err = closing
	}
	if err != nil {
		return err
	}
	return os.Rename(temp, path)
}

// readFile is os.ReadFile for our own files. A command can put a named pipe in the place of one, and who reads that waits for ever.
func readFile(path string) ([]byte, error) {
	if info, err := os.Stat(path); err == nil && !info.Mode().IsRegular() {
		return nil, fs.ErrInvalid
	}
	return os.ReadFile(path)
}

// ReadJSON gives nil for a file that is not there or not JSON.
func ReadJSON(path string) any {
	data, err := readFile(path)
	if err != nil {
		return nil
	}
	value, err := py.Loads(string(data))
	if err != nil {
		return nil
	}
	return value
}

// ReadObject is ReadJSON for a file that holds an object: never nil, empty when there is none.
func ReadObject(path string) *py.Object {
	if o, ok := ReadJSON(path).(*py.Object); ok {
		return o
	}
	return py.NewObject()
}

// WithSuffix is Path(path).with_suffix(suffix).
func WithSuffix(path, suffix string) string {
	base := filepath.Base(path)
	if dot := strings.LastIndex(base, "."); dot > 0 && dot < len(base)-1 {
		path = path[:len(path)-len(base)+dot]
	}
	return path + suffix
}

// Store is .untildone/ in the workspace: state.json (what is true), journal.jsonl (everything that happened).
type Store struct {
	Dir   string // .../.untildone
	Path  string // .../.untildone/state.json
	State *State // nil: nothing has run here
	Key   string // of the model server: it goes into no file here, whoever says it (the server in an error, a command that shows a file)

	seen    []string
	checked bool
}

func Open(root string) (*Store, error) {
	s := &Store{Dir: filepath.Join(root, ".untildone")}
	s.Path = filepath.Join(s.Dir, "state.json")
	ignore := filepath.Join(s.Dir, ".gitignore")
	if err := insist(func() error { return os.MkdirAll(s.Dir, 0o777) }, ignore); err != nil {
		return nil, err
	}
	if info, err := os.Lstat(ignore); err != nil || !info.Mode().IsRegular() {
		if err := Insist(ignore, func() error { return os.WriteFile(ignore, []byte("*\n"), 0o666) }); err != nil {
			return nil, err
		}
	}
	s.State = ReadState(s.Path)
	return s, nil
}

func (s *Store) Create(goal string, steps []Item, protect []string, config Config) error {
	s.Begin(goal, steps, protect, config)
	return s.Save()
}

// Begin is Create without the save: what else belongs into the new record goes into the file with it, in one piece.
func (s *Store) Begin(goal string, steps []Item, protect []string, config Config) {
	s.State = &State{Goal: goal, Created: Now(), Status: "running", Protect: protect, Config: config, Seed: int(rand.Int32())}
	for n, step := range steps {
		source := ""
		if step.Check != "" {
			source = "user"
		}
		s.AddStep(n+1, step.Text, step.Check, source)
		if step.Ticked && step.Check == "" {
			last := s.State.Steps[n]
			last.Ticked, last.Status, last.CheckFrom = true, "done", "none"
		}
	}
}

func (s *Store) AddStep(number int, text, check, source string) {
	s.State.Steps = append(s.State.Steps, &Step{ID: number, Text: text, Check: check, CheckFrom: source, Status: "todo"})
}

func (s *Store) Save() error { return writeText(s.Path, s.Hide(py.DumpsIndent(s.State, 1))) }

// WriteHidden is WriteJSON with the key taken out, for the other files of the records.
func (s *Store) WriteHidden(path string, value any) error {
	return writeText(path, s.Hide(py.DumpsIndent(value, 1)))
}

// Hide is a text without the key. It leaves short keys alone: "ollama" and "none" are words that some servers want, and no secrets.
func (s *Store) Hide(text string) string {
	if len(s.Key) < 12 {
		return text
	}
	return strings.ReplaceAll(strings.ReplaceAll(text, s.Key, "***"), strings.Trim(py.Dumps(s.Key, true), `"`), "***")
}

// Log adds one line to the journal: Log("turn", "tool", tool, "ok", true). The keys keep this order.
// An error (a full disk) is no reason to stop working.
func (s *Store) Log(event string, pairs ...any) error {
	row := py.NewObject(append([]any{"t", py.Round(Now(), 2), "event", event}, pairs...)...)
	path := filepath.Join(s.Dir, "journal.jsonl")
	line := s.Hide(py.Dumps(row, true)) + "\n"
	if !s.checked && cut(path) {
		line = "\n" + line
	}
	err := appendTo(path, line)
	s.checked = err == nil
	return err
}

// cut says whether the last line was left unfinished (the disk was full, the power went away): the next one must not be glued to it.
func cut(path string) bool {
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return false
	}
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	info, err := file.Stat()
	last := []byte{'\n'}
	if err == nil && info.Size() > 0 {
		file.ReadAt(last, info.Size()-1)
	}
	return last[0] != '\n'
}

func appendTo(path, line string) error {
	out, err := OpenLog(path)
	if err != nil {
		return err
	}
	_, err = out.WriteString(line)
	if closing := out.Close(); err == nil {
		err = closing
	}
	return err
}

// NoLink takes away a link that a command put where a record goes: what is written through it lands in another file, which may be
// one of the person's.
func NoLink(path string) {
	if info, err := os.Lstat(path); err == nil && info.Mode()&os.ModeSymlink != 0 {
		os.Remove(path)
	}
}

// OpenLog opens a file to add to it.
func OpenLog(path string) (out *os.File, err error) {
	NoLink(path)
	if info, bad := os.Stat(path); bad == nil && !info.Mode().IsRegular() && !info.IsDir() {
		os.Remove(path) // a named pipe: opening it waits for a reader that never comes
	}
	err = Insist(path, func() error {
		out, err = os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o666)
		return err
	})
	return out, err
}

// TranscriptLimit is the size at which the transcript starts again: a run of weeks must not fill the disk.
var TranscriptLimit int64 = 50_000_000

// Transcript keeps every word to and from the model, for finding out later why it did something. Only messages not yet written.
// A message may be anything py.Dumps can write as {"role": ..., "content": ...}.
func Transcript[M any](s *Store, messages []M, pairs ...any) error {
	path := filepath.Join(s.Dir, "transcript.jsonl")
	now, known := make([]string, len(messages)), 0
	for i, m := range messages {
		now[i] = py.Dumps(m, true)
	}
	for known < min(len(s.seen), len(now)) && s.seen[known] == now[known] {
		known++
	}
	s.seen = now
	if info, err := os.Stat(path); err == nil && info.Size() > TranscriptLimit {
		if err := os.Rename(path, filepath.Join(s.Dir, "transcript.old.jsonl")); err != nil {
			return err
		}
	}
	return appendTo(path, s.Hide(py.Dumps(py.NewObject(append([]any{"t", py.Round(Now(), 2), "kept", known, "new", messages[known:]}, pairs...)...), true))+"\n")
}

// Journal is every event so far, without lines that were cut.
func (s *Store) Journal() []*py.Object {
	return slices.Collect(Rows(filepath.Join(s.Dir, "journal.jsonl")))
}

// Rows are the lines of a journal or transcript, one at a time: parsed all at once, 100 MB of journal took 900 MB of memory.
// A line that was cut is left out. A file that cannot be opened has none.
func Rows(path string) iter.Seq[*py.Object] {
	return func(yield func(*py.Object) bool) {
		if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() { // a pipe would be waited for without an end
			return
		}
		file, err := os.Open(path)
		if err != nil {
			return
		}
		defer file.Close()
		for in := bufio.NewReader(file); ; {
			line, err := in.ReadBytes('\n')
			value, _ := py.Loads(py.Decode(line))
			if row, ok := value.(*py.Object); ok && !yield(row) {
				return
			}
			if err != nil {
				return
			}
		}
	}
}
