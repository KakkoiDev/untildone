package bench

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"math"
	"net/url"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/KakkoiDev/untildone/internal/proc"
	"github.com/KakkoiDev/untildone/internal/py"
)

// buildOf tells two programs with the same version number apart.
func buildOf(bin string) (string, error) {
	f, err := os.Open(bin)
	if err != nil {
		return "", err
	}
	defer f.Close()
	sum := sha256.New()
	if _, err := io.Copy(sum, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(sum.Sum(nil))[:12], nil
}

func machine() Machine {
	m := Machine{OS: runtime.GOOS, Arch: runtime.GOARCH, Cores: runtime.NumCPU()}
	var bytes float64
	if data, err := os.ReadFile("/proc/meminfo"); err == nil {
		if found := regexp.MustCompile(`MemTotal:\s+(\d+) kB`).FindSubmatch(data); found != nil {
			bytes, _ = strconv.ParseFloat(string(found[1]), 64)
			bytes *= 1024
		}
	} else if data, err := exec.Command("sysctl", "-n", "hw.memsize").Output(); err == nil {
		bytes, _ = strconv.ParseFloat(strings.TrimSpace(string(data)), 64)
	}
	m.Memory = int(bytes/(1<<30) + 0.5)
	return m
}

// private takes out of a text what says who runs this and where: the home folder, the names of the user and the machine, keys.
type private struct{ home, user, host, key string }

func whoRuns() (p private) {
	p.home, _ = os.UserHomeDir()
	if me, err := user.Current(); err == nil {
		p.user = me.Username
	}
	p.host, _ = os.Hostname()
	p.key = os.Getenv("UNTILDONE_API_KEY")
	return p
}

var secretOption = regexp.MustCompile(`(?i)([\w-]*(?:key|token|secret|passw)[\w-]*)([= ]+)\S+`)

func (p private) clean(text string) string {
	if p.key != "" {
		text = strings.ReplaceAll(text, p.key, "***")
	}
	text = secretOption.ReplaceAllString(text, "$1$2***")
	text = regexp.MustCompile(`(\w+://)[^/\s@]+@`).ReplaceAllString(text, "$1")
	if len(p.home) > 1 {
		text = regexp.MustCompile(py.Literal(p.home)+`(/|\b)`).ReplaceAllString(text, "~$1")
	}
	if p.user != "" { // as a part of a path only: a model may have the same name as a person
		text = regexp.MustCompile(`(/|^)`+py.Literal(p.user)+`(/|@|$)`).ReplaceAllString(text, "${1}USER$2")
	}
	if p.host != "" && p.host != "localhost" {
		text = regexp.MustCompile(`(^|[^\w.-])`+py.Literal(p.host)+`($|[^\w-])`).ReplaceAllString(text, "${1}this-machine$2")
	}
	return text
}

// model: a server names a model by its file, too. The folders say something about the person and nothing about the model.
func (p private) model(name string) string {
	if filepath.IsAbs(name) {
		name = filepath.Base(name)
	}
	return p.clean(name)
}

// address is the server without user, password, and what may follow a question mark.
func (p private) address(given string) string {
	u, err := url.Parse(given)
	if err != nil {
		return "(not readable)"
	}
	u.User, u.RawQuery, u.Fragment = nil, "", ""
	return p.clean(u.String())
}

// options: the value of an option about a key is hidden, too.
func (p private) options(given []string) []string {
	out := make([]string, len(given))
	for i, o := range given {
		out[i] = p.clean(o)
		if i > 0 && strings.HasPrefix(given[i-1], "-") && !strings.HasPrefix(o, "-") && secretOption.MatchString(given[i-1]+" x") {
			out[i] = "***"
		}
	}
	return out
}

// records is what the documented files of a project folder say (SPEC.md 5 and 6).
type records struct {
	state
	present bool           // state.json is there and can be read
	events  map[string]int // of the journal
}

type state struct {
	Status string
	Why    string
	Turns  int
	Steps  []struct {
		Status string
		Empty  bool
	}
}

func readRecords(project string) (r records) {
	r.events = map[string]int{}
	if data, err := os.ReadFile(filepath.Join(project, recordsDir, "state.json")); err == nil {
		r.present = json.Unmarshal(data, &r.state) == nil
	}
	eachLine(filepath.Join(project, recordsDir, "journal.jsonl"), func(l []byte) {
		var row struct {
			Event string
			Cut   any
			Again bool
		}
		if json.Unmarshal(l, &row) != nil {
			return
		}
		if cut, _ := row.Cut.(string); cut != "" {
			r.events["cut"]++
		}
		if row.Event != "server_start" || row.Again {
			r.events[row.Event]++
		}
	})
	return r
}

// commandOf names the command of the model that runs in a project folder, or has just ended; "" is none.
func commandOf(project string) string {
	var beat struct {
		Child    *int
		Commands [][]any // [text, when it ended or null]
	}
	data, _ := os.ReadFile(filepath.Join(project, recordsDir, "heartbeat.json"))
	json.Unmarshal(data, &beat)
	if beat.Child != nil {
		return fmt.Sprint(" command ", *beat.Child)
	}
	for _, one := range beat.Commands {
		if len(one) == 2 {
			if ended, over := one[1].(float64); over && math.Abs(now()-ended) < proc.JustNow {
				return fmt.Sprint(" ended ", ended)
			}
		}
	}
	return ""
}

// kinds are the events that mean: without the harness, the run would have gone wrong here. The same as in the report of `untildone status`.
var kinds = []struct{ event, one, more string }{
	{"attempt_over", "fresh conversation", "fresh conversations"},
	{"repeat_refused", "repeat refused", "repeats refused"},
	{"no_action", "reply that was no action", "replies that were no action"},
	{"cut", "reply cut", "replies cut"},
	{"compact", "conversation shortened", "conversations shortened"},
	{"server_error", "server error waited out", "server errors waited out"},
	{"no_first_token", "request without an answer sent again", "requests without an answer sent again"},
	{"worker_restart", "worker restarted", "workers restarted"},
	{"server_start", "server restarted", "servers restarted"},
	{"protected_restored", "check file restored", "check files restored"},
	{"regressed", "finished step reopened", "finished steps reopened"},
	{"finished_work_restored", "finished work restored", "times finished work restored"},
	{"version", "other version of a file tried", "other versions of a file tried"},
}

func (r records) steppedIn() map[string]int {
	out := map[string]int{}
	for _, k := range kinds {
		if n := r.events[k.event]; n > 0 {
			out[k.event] = n
		}
	}
	return out
}

func eachLine(name string, do func([]byte)) {
	f, err := os.Open(name)
	if err != nil {
		return
	}
	defer f.Close()
	in := bufio.NewReaderSize(f, 1<<16)
	for {
		l, err := in.ReadBytes('\n')
		if len(l) > 0 {
			do(l)
		}
		if err != nil {
			return
		}
	}
}

// sawCheck looks for the hidden check in everything that the model was shown: the folder of the case, or a line of the check that is too long to be
// written twice by chance. A line that is in TASK.md or in a file of start/, too, is no secret, and nor is one that the model wrote before it was
// shown to it: a test of its own, that it then reads.
func (c *Case) sawCheck(project string) (saw bool) {
	secrets := [][]byte{[]byte(c.Dir)}
	if real, err := filepath.EvalSymlinks(c.Dir); err == nil {
		secrets = append(secrets, []byte(real))
	}
	given, lines := c.given(), [][]byte{}
	for _, l := range c.Lines {
		if len(l.Text) >= 30 && !slices.ContainsFunc(given, func(file []byte) bool { return bytes.Contains(file, []byte(l.Text)) }) {
			lines = append(lines, []byte(l.Text))
		}
	}
	for _, name := range []string{"transcript.old.jsonl", "transcript.jsonl"} { // in the order of time
		eachLine(filepath.Join(project, recordsDir, name), func(l []byte) {
			var row struct {
				New   []struct{ Role, Content string }
				Reply string
			}
			if saw || json.Unmarshal(l, &row) != nil {
				return
			}
			for _, m := range row.New {
				for _, s := range slices.Concat(secrets, lines) {
					saw = saw || m.Role != "assistant" && bytes.Contains([]byte(m.Content), s)
				}
			}
			wrote := [][]byte{[]byte(row.Reply)}
			var action map[string]any
			json.Unmarshal([]byte(row.Reply), &action) // in JSON the quotes of a command are written in another way
			for _, value := range action {
				if text, ok := value.(string); ok {
					wrote = append(wrote, []byte(text))
				}
			}
			lines = slices.DeleteFunc(lines, func(line []byte) bool {
				return slices.ContainsFunc(wrote, func(text []byte) bool { return bytes.Contains(text, line) })
			})
		})
	}
	return saw
}

// given are the files that a run has at its start.
func (c *Case) given() (files [][]byte) {
	task, _ := os.ReadFile(filepath.Join(c.Dir, taskFile))
	files = append(files, task)
	filepath.WalkDir(filepath.Join(c.Dir, startDir), func(path string, e fs.DirEntry, err error) error {
		if err == nil && e.Type().IsRegular() {
			data, _ := os.ReadFile(path)
			files = append(files, data)
		}
		return nil
	})
	return files
}

func id(parts ...any) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%q", parts)))
	return hex.EncodeToString(sum[:])[:10]
}
