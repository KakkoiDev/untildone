package bench

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"golang.org/x/sys/unix"
)

// Row is one line of the results file: one finished run, or a case that is broken. Readers ignore fields they do not know.
type Row struct {
	Format int    `json:"format"`
	Case   string `json:"case"`
	Hash   string `json:"case_hash"`
	Model  string `json:"model,omitempty"`
	Try    int    `json:"try,omitempty"`

	Broken string `json:"broken,omitempty"` // why the case cannot be used. Such a row counts for no model

	Finished bool `json:"finished"`  // it ended by itself: exit 0, 4 or 5
	Answered bool `json:"answered"`  // and every step has an answer, right or wrong
	SaidDone bool `json:"said_done"` // exit 0 or 4
	Passed   bool `json:"passed"`    // every line of the hidden check
	SawCheck bool `json:"saw_check"` // the hidden check, or its place, was in what the model could read. Then `passed` says nothing

	Exit         int            `json:"exit"`
	Status       string         `json:"status"` // of state.json
	Steps        int            `json:"steps"`
	StepsDone    int            `json:"steps_done"`
	StepsGivenUp int            `json:"steps_given_up"`
	StepsEmpty   int            `json:"steps_empty"` // given up without any answer
	Hidden       int            `json:"hidden_lines"`
	HiddenFailed []int          `json:"hidden_failed"`
	Turns        int            `json:"turns"`
	Seconds      float64        `json:"seconds"`
	SteppedIn    map[string]int `json:"stepped_in"` // events of the journal
	Restarts     int            `json:"restarts"`   // how often the bench had to start untildone again, because it broke down
	Started      int64          `json:"started"`
	Folder       string         `json:"folder"` // beside the results file

	Setup   Setup   `json:"setup"`
	Machine Machine `json:"machine"`
}

// Setup is what has to be the same in all of a results file.
type Setup struct {
	Version string   `json:"untildone"`
	Build   string   `json:"build"` // of the program: the same version number can be many programs
	URL     string   `json:"url"`
	Hours   float64  `json:"hours"`
	Jobs    int      `json:"jobs"`
	Options []string `json:"options"`
	Without string   `json:"without,omitempty"` // the rules that were switched off (UNTILDONE_WITHOUT): another setup
}

// Machine is where it ran.
type Machine struct {
	OS     string `json:"os"`
	Arch   string `json:"arch"`
	Cores  int    `json:"cores"`
	Memory int    `json:"memory_gb"`
}

// rulesOff is what UNTILDONE_WITHOUT switches off in the runs, in one spelling. The runs read the variable themselves; without
// it in the setup, a measurement with a rule and one without it would be the same setup, and could land in one results file.
func rulesOff() string {
	names := strings.FieldsFunc(os.Getenv("UNTILDONE_WITHOUT"), func(r rune) bool { return r == ',' || r == ' ' })
	slices.Sort(names)
	return strings.Join(slices.Compact(names), ",")
}

func (s Setup) differences(t Setup) (out []string) {
	for _, d := range []struct{ what, a, b string }{
		{"untildone", s.Version + " build " + s.Build, t.Version + " build " + t.Build},
		{"server", s.URL, t.URL},
		{"--hours", fmt.Sprint(s.Hours), fmt.Sprint(t.Hours)},
		{"--jobs", fmt.Sprint(s.Jobs), fmt.Sprint(t.Jobs)},
		{"options", shown(s.Options), shown(t.Options)},
		{"rules switched off (UNTILDONE_WITHOUT)", cmp.Or(s.Without, "none"), cmp.Or(t.Without, "none")},
	} {
		if d.a != d.b {
			out = append(out, fmt.Sprintf("%s: %s, and %s", d.what, d.a, d.b))
		}
	}
	return out
}

func shown(options []string) string {
	if len(options) == 0 {
		return "none"
	}
	return strings.Join(options, " ")
}

// readRows reads a results file. cut: lines that are no JSON, from a crash of the machine while they were written.
func readRows(name string) (rows []Row, cut int, err error) {
	data, err := os.ReadFile(name)
	if err != nil {
		return nil, 0, err
	}
	for _, l := range bytes.Split(data, []byte("\n")) {
		var row Row
		if len(bytes.TrimSpace(l)) == 0 {
			continue
		}
		if json.Unmarshal(l, &row) != nil || row.Case == "" {
			cut++
			continue
		}
		if row.Format > 1 {
			return nil, 0, fmt.Errorf("%s was written by a newer untildone", name)
		}
		rows = append(rows, row)
	}
	// The one line that a crash may leave alone in a file is the beginning of a row. Anything else is somebody's file.
	start, whole := []byte(`{"format":`), bytes.TrimSpace(bytes.Trim(data, "\x00"))
	begun := bytes.HasPrefix(whole, start) || bytes.HasPrefix(start, whole)
	if len(rows) == 0 && (cut > 1 || cut == 1 && !begun) {
		return nil, 0, fmt.Errorf("%s is no results file of untildone bench", name)
	}
	return rows, cut, nil
}

var errLocked = errors.New("another bench is writing to it")

// openResults opens the file to add rows, for this process alone. What is in it is never changed: a line that a crash has cut off is only ended,
// by the first row that is added.
func openResults(name string) (*os.File, error) {
	f, err := os.OpenFile(name, os.O_RDWR|os.O_CREATE|os.O_APPEND, 0o666)
	if err != nil {
		return nil, err
	}
	if err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, unix.EWOULDBLOCK) {
			err = errLocked
		}
		return nil, err
	}
	return f, nil
}

func endLine(f *os.File) error {
	info, err := f.Stat()
	if err != nil || info.Size() == 0 {
		return err
	}
	last := make([]byte, 1)
	if _, err := f.ReadAt(last, info.Size()-1); err != nil {
		return err
	}
	if last[0] != '\n' {
		_, err = f.WriteString("\n")
	}
	return err
}

func addRow(f *os.File, row Row) error {
	row.Format = 1
	data, err := json.Marshal(row)
	if err != nil {
		return err
	}
	if err := endLine(f); err != nil { // the disk was full in the middle of a line
		return err
	}
	if _, err := f.Write(append(data, '\n')); err != nil {
		return err
	}
	return f.Sync()
}

// newest leaves only the rows of the cases as they are now: the last hash of each name. old: how many rows are left out.
func newest(rows []Row) (now []Row, old int) {
	hash := map[string]string{}
	for _, r := range rows {
		hash[r.Case] = r.Hash
	}
	now = slices.DeleteFunc(slices.Clone(rows), func(r Row) bool { return hash[r.Case] != r.Hash })
	return now, len(rows) - len(now)
}
