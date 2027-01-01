package engine

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/KakkoiDev/untildone/internal/task"
)

// Local reads the files of the untildone on this machine and runs its command.
//
// It keeps what it has read and reads a file again only when its size, time or identity changed, so asking all the time is cheap.
type Local struct {
	home, folder, queue string                   // the home folder, ~/.untildone, the queue file
	bin                 string                   // $UNTILDONE_BIN, else the program this screen is part of
	own                 bool                     // the second of these
	user                func() ([]string, error) // the settings file of the user, as options of `untildone run`
	patience            time.Duration            // for counting rescues, per call; twice that for reading records

	mu      sync.Mutex
	line    lineFile
	records map[string]*record
	looked  map[string]bool // folders whose record was read, or found missing, before
	goals   map[string]*goalFile
	tallies map[string]*tally
	quiet   map[string]quiet
	buffer  []byte
	spent   time.Duration // of the patience in this call

	runner sync.Mutex // one start or stop at a time
}

var _ Engine = (*Local)(nil)

// NewLocal reads the files and runs program, the path of untildone. $UNTILDONE_BIN wins; without both the PATH decides.
// user may be nil.
func NewLocal(program string, user func() ([]string, error)) *Local {
	home, _ := os.UserHomeDir()
	l := &Local{home: home, folder: filepath.Join(home, ".untildone"), queue: os.Getenv("UNTILDONE_QUEUE"), bin: strings.TrimSpace(os.Getenv("UNTILDONE_BIN")),
		user: user, patience: 15 * time.Millisecond, records: map[string]*record{}, looked: map[string]bool{}, goals: map[string]*goalFile{}, tallies: map[string]*tally{}, quiet: map[string]quiet{},
		buffer: make([]byte, chunk)}
	if l.queue == "" {
		l.queue = filepath.Join(l.folder, "queue.json")
	}
	if full, err := filepath.Abs(l.queue); err == nil {
		l.queue = full
	}
	if l.bin == "" {
		l.bin, l.own = program, true
	}
	return l
}

// lineFile is the queue file as it was last read.
type lineFile struct {
	info os.FileInfo
	list []Task            // without what the folders say
	ran  map[string]int    // tasks that have worked in this folder
	made map[int]time.Time // by task: when the record of its last run began
	err  error
}

// record is a state.json as it was last read.
type record struct {
	info       os.FileInfo
	project    Project
	goal       string // white space made even, to compare
	steps      []string
	ownsServer bool     // untildone starts the model server itself
	verdict    []string // of report.txt, once it is there
	err        error
}

// goalFile is a TASK.md as it was last read.
type goalFile struct {
	info        os.FileInfo
	title, goal string
	steps       []string
}

func (l *Local) Tasks() ([]Task, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.spent = 0
	l.readLine()
	later := l.readRecords()
	held := sync.OnceValue(l.queueRunning)
	list := make([]Task, 0, len(l.line.list))
	for _, t := range l.line.list {
		about := l.goalOf(t.Source)
		if t.Goal = about.title; t.Goal == "" {
			t.Goal = cmp.Or(clip(filepath.Base(t.Source), 200), "(no description)")
		}
		if t.Unread = later[t.Dir]; t.Dir != "" && !t.Unread {
			// Several tasks may work in one folder, one after the other; the record there belongs to one of them.
			rec := l.record(t.Dir)
			ours := rec.project.Exists && rec.err == nil && rec.goal == about.goal && (len(about.steps) == 0 || slices.Equal(about.steps, rec.steps))
			// The file of a task may have been edited since. Then the queue says which record is its own; that no other task of this folder is
			// in the list says nothing: a later one was removed, and a task that had failed showed the SUCCESS of that one.
			made := l.line.made[t.ID]
			only := t.Status == Finished && !made.IsZero() && made.Equal(rec.project.Created) ||
				t.Status == Running && rec.project.Status == "running" && !l.another(t, rec)
			damaged := rec.err != nil && worked(t) && l.line.ran[t.Dir] == 1 // nobody can say whose it was; that it is damaged has to be seen
			if ours || only || damaged {
				t.Project = l.project(t.Dir, rec)
			}
			if damaged {
				t.Project.Verdict, t.Project.Why = "", ""
			}
			if about.info == nil && filepath.IsAbs(t.Source) && t.Project.Goal != "" {
				t.Goal = title(t.Project.Goal) // its file is gone
			}
		}
		if t.Status == Running && !t.Project.Alive && !held() {
			t.Status = Waiting // the runner was killed; the next one goes on with it
		}
		list = append(list, t)
	}
	return list, l.line.err
}

// another: this record is the one of another task of the folder, which has worked there before.
func (l *Local) another(t Task, rec *record) bool {
	return l.line.ran[t.Dir] > 1 && slices.ContainsFunc(l.line.list, func(x Task) bool {
		if x.Dir != t.Dir || x.ID == t.ID || !worked(x) {
			return false
		}
		made := l.line.made[x.ID]
		return !made.IsZero() && made.Equal(rec.project.Created) || l.goalOf(x.Source).goal == rec.goal
	})
}

func worked(t Task) bool { return t.Status == Running || t.Status == Finished || t.Rounds > 0 }

func even(text string) string { return strings.Join(strings.Fields(text), " ") }

func (l *Local) readLine() {
	info, err := stat(l.queue)
	if err != nil || info == nil {
		l.line = lineFile{err: err}
		return
	}
	if same(l.line.info, info) {
		return
	}
	l.line = lineFile{info: info, ran: map[string]int{}, made: map[int]time.Time{}}
	data, err := readAll(l.queue, largest)
	if err != nil {
		l.line.err = err
		return
	}
	var all []json.RawMessage
	if json.Unmarshal(data, &all) != nil {
		l.line.err = fmt.Errorf("the list of tasks cannot be read: %s is damaged", l.queue)
	}
	for _, one := range all {
		r, ok := decodeRow(one)
		if !ok {
			continue
		}
		t := Task{ID: r.count("id"), Source: r.str("task"), Dir: r.str("dir"), Status: Status(cmp.Or(oneLine(r.str("status")), string(Waiting))),
			Result: oneLine(r.str("result")), Rounds: r.count("rounds"), First: r.yes("first"), Place: r.count("place")}
		l.line.made[t.ID] = r.time("record")
		if worked(t) {
			l.line.ran[t.Dir]++
		}
		l.line.list = append(l.line.list, t)
	}
}

// readRecords looks for the records of new folders, several at once: with hundreds of tasks this is most of the first screen.
// What takes too long is left for the next call and returned; the running tasks come first.
func (l *Local) readRecords() map[string]bool {
	var missing []string
	later := map[string]bool{}
	for _, now := range []bool{true, false} {
		for _, t := range l.line.list {
			if (t.Status == Running) == now && t.Dir != "" && !l.looked[t.Dir] && !later[t.Dir] {
				later[t.Dir] = true
				missing = append(missing, t.Dir)
			}
		}
	}
	if len(missing) == 0 {
		return nil
	}
	started, found := time.Now(), make([]*record, len(missing))
	var next atomic.Int64
	var all sync.WaitGroup
	for range min(len(missing), runtime.GOMAXPROCS(0)) {
		all.Go(func() {
			for i := int(next.Add(1)) - 1; i < len(missing); i = int(next.Add(1)) - 1 {
				if found[i] = readRecord(missing[i], nil); time.Since(started) > 2*l.patience {
					return
				}
			}
		})
	}
	all.Wait()
	for i, dir := range missing {
		if found[i] == nil {
			continue
		}
		delete(later, dir)
		l.looked[dir] = true
		if found[i].info != nil {
			l.records[dir] = found[i]
		}
	}
	return later
}

// goalOf understands what was handed in: a file, or the goal itself.
func (l *Local) goalOf(source string) *goalFile {
	if !filepath.IsAbs(source) || strings.Contains(source, "\n") {
		if l.goals[source] == nil {
			l.goals[source] = &goalFile{title: title(source), goal: even(source)}
		}
		return l.goals[source]
	}
	info, err := stat(source)
	if err != nil || info == nil {
		return &goalFile{title: title(filepath.Base(source)), goal: even(source)}
	}
	if g := l.goals[source]; g != nil && same(g.info, info) {
		return g
	}
	g := &goalFile{info: info}
	if text, err := taskText(source, info); err == nil {
		goal, steps := parseTask(text)
		g.title, g.goal = title(goal), even(goal)
		for _, s := range steps {
			g.steps = append(g.steps, even(s))
		}
		if g.title == "" && len(steps) > 0 {
			g.title = title(steps[0])
		}
	}
	l.goals[source] = g
	return g
}

// taskText decodes the file as a run does.
func taskText(path string, info os.FileInfo) (string, error) {
	if info.Size() > 1<<20 {
		return "", fmt.Errorf("%s is too large to be read", path)
	}
	text, err := task.ReadText(path)
	return strings.ToValidUTF8(text, "\uFFFD"), err
}

func (l *Local) QueueRunning() bool { return l.queueRunning() }

func (l *Local) queueRunning() bool {
	return held(l.runningPath(), func() bool { return living(pidIn(l.runningPath())) })
}

func (l *Local) runningPath() string {
	return strings.TrimSuffix(l.queue, suffix(l.queue)) + ".running"
}

// suffix is what the engine takes as one: ".json", but nothing for ".queue".
func suffix(path string) string {
	if name := filepath.Base(path); strings.LastIndexByte(name, '.') > 0 && !strings.HasSuffix(name, ".") {
		return filepath.Ext(name)
	}
	return ""
}

func living(pid int) bool {
	return pid > 0 && !errors.Is(syscall.Kill(pid, 0), syscall.ESRCH)
}

func (l *Local) Project(dir string) (Project, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	rec := l.record(dir)
	l.spent = 0
	return l.project(dir, rec), rec.err
}

func under(dir, name string) string { return filepath.Join(dir, ".untildone", name) }

func (l *Local) record(dir string) *record {
	rec := readRecord(dir, l.records[dir])
	if rec.info == nil {
		delete(l.records, dir)
	} else {
		l.records[dir] = rec
	}
	return rec
}

// readRecord gives back the known record when the file is still the same.
func readRecord(dir string, known *record) *record {
	path := under(dir, "state.json")
	info, err := stat(path)
	if err != nil || info == nil {
		return &record{err: err, project: Project{Exists: err != nil}}
	}
	if known != nil && same(known.info, info) {
		return known
	}
	rec := &record{info: info, project: Project{Exists: true}}
	data, err := readAll(path, largest)
	if err != nil {
		rec.err = err
		return rec
	}
	r, ok := decodeRow(data)
	if !ok {
		rec.err = fmt.Errorf("the record of this task cannot be read: %s is damaged", path)
		return rec
	}
	rec.project, rec.goal = projectOf(r), even(r.str("goal"))
	for _, s := range r.rows("steps") {
		if !s.yes("added") { // a step that the harness added is in no TASK.md
			rec.steps = append(rec.steps, even(s.str("text")))
		}
	}
	if config, ok := r["config"].(map[string]any); ok {
		rec.ownsServer = row(config).yes("server_cmd")
	}
	return rec
}

func projectOf(r row) Project {
	p := Project{Exists: true, Goal: r.str("goal"), Status: oneLine(r.str("status")), Model: oneLine(r.str("model")), Created: r.time("created"), Turns: r.count("turns"), Drafted: r.yes("drafted"),
		Began: r.time("run_began"), Worked: time.Duration(max(0, min(1e9, r.num("worked"))) * float64(time.Second))}
	for _, why := range []string{"not_compared", "same_always", "empty_breaks"} {
		p.Beyond = p.Beyond || len(r.list(why)) > 0
	}
	p.Beyond = p.Beyond || r.str("unsure") != "" // look_skipped is not among them: the checks run once more, and it is made up for
	if p.Status != "running" {                   // a task that goes on still has the end of its last run
		p.Ended = r.time("ended")
	}
	if p.Status == "not started" {
		p.Why = clip(r.str("why"), 400)
	}
	for i, s := range r.rows("steps") {
		p.Steps = append(p.Steps, Step{ID: cmp.Or(s.count("id"), i+1), Text: aboutStep(s), Check: s.str("check"), CheckFrom: s.str("check_from"),
			Status: cmp.Or(oneLine(s.str("status")), "todo"), Empty: s.yes("empty"), Suspected: s.yes("suspected") && s.str("check_from") == "model", Attempts: s.count("attempts"), Turns: s.count("turns"), LastCheck: s.str("last_check"), NoWork: oneLine(s.str("no_work"))})
		for _, why := range s.list("weak") {
			if text, ok := why.(string); ok {
				p.Steps[i].Weak = append(p.Steps[i].Weak, text)
			}
		}
	}
	return p
}

var ruleScript = regexp.MustCompile(`rule-\d+\.sh`)

// aboutStep is what a step is about, in the words of the report. The steps that the harness added say to the model what is wrong now, also when
// that is long repaired.
func aboutStep(s row) string {
	switch {
	case s.yes("suspected") && s.str("check_from") == "model":
		return "Repair the program for cases that the model thought up: " + strings.Join(ruleScript.FindAllString(s.str("check"), -1), ", ")
	case s.yes("waits"):
		return "Repair the program that waited for somebody to type something"
	}
	return s.str("text")
}

// project adds to the record what changes without it: signs of life, and how often the harness stepped in.
func (l *Local) project(dir string, rec *record) Project {
	p := rec.project // the steps are shared; a changed record gets new ones
	if !p.Exists || rec.info == nil {
		return p
	}
	p.Rescues = l.rescues(under(dir, "journal.jsonl"))
	if p.Status == "running" {
		if p.Alive, p.Now = l.life(dir, rec.ownsServer, p.Began); !p.Alive {
			p.Status = "interrupted"
		}
	}
	if p.Status != "running" && p.Status != "interrupted" {
		if rec.verdict == nil {
			rec.verdict = verdictIn(dir, rec.info)
		}
		if rec.verdict != nil {
			p.Verdict, p.Why = rec.verdict[1], clip(rec.verdict[2], 400)
			p.Beyond = p.Beyond || strings.HasPrefix(p.Why, "everything was made, but nothing tested")
		}
	}
	return p
}

var verdictLine = regexp.MustCompile(`^(SUCCESS|UNPROVEN|FAILED): ([^\n]+)`)

// verdictIn is the first line of the report, when that was written after the record: an older one is about an earlier run.
func verdictIn(dir string, record os.FileInfo) []string {
	path := under(dir, "report.txt")
	if report, err := stat(path); err != nil || report == nil || report.ModTime().Before(record.ModTime()) {
		return nil
	}
	data, _ := readAll(path, 1<<20)
	return verdictLine.FindStringSubmatch(string(data))
}

const grace = 20 * time.Second // the engine waits this long after a broken promise before it starts another worker

// life asks the lock of the folder, because a clock can jump. The promise in the heartbeat decides only for an engine without a lock.
func (l *Local) life(dir string, ownsServer bool, began time.Time) (bool, string) {
	pulse := under(dir, "heartbeat.json")
	beat, _ := decodeRow(small(pulse))
	due := beat.time("due")
	late := due.IsZero() || time.Now().After(due.Add(grace))
	lock := under(dir, "lock")
	alive := held(lock, func() bool { return !late })
	if info, err := stat(lock); err == nil && info == nil {
		alive = !late
	}
	switch note := oneLine(beat.str("note")); {
	case !alive:
		return false, ""
	case late && !began.IsZero() && !beatSince(pulse, began): // no worker of this run has shown itself yet: its model server can load for minutes
		return true, "starting"
	case late:
		return true, "starting again after a problem"
	case note == "model":
		return true, "waiting for the model's answer"
	case note == "tool":
		return true, "running a command or a check"
	case note == "wait":
		return true, "waiting for the model server"
	case (note == "sick" || note == "failing") && ownsServer:
		return true, "restarting the model server"
	case note == "sick", note == "failing":
		return true, "the model server keeps failing; trying again"
	case note == "start":
		return true, "starting"
	case note == "":
		return true, "working"
	default:
		return true, clip(note, 60)
	}
}

// beatSince: the heartbeat is from the run that began then, not missing or left by an earlier one.
func beatSince(path string, began time.Time) bool {
	info, err := stat(path)
	return err != nil || info != nil && !info.ModTime().Before(began)
}

func small(path string) []byte {
	if info, err := stat(path); err != nil || info == nil {
		return nil
	}
	data, _ := readAll(path, 64<<10)
	return data
}

// Report is what untildone wrote at the end of the last run; "" while it works or when that was an earlier task.
func (l *Local) Report(dir string) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	path := under(dir, "report.txt")
	report, err := stat(path)
	rec := l.record(dir)
	if err != nil || report == nil || rec.info == nil || report.ModTime().Before(rec.info.ModTime().Add(-2*time.Second)) {
		return ""
	}
	if rec.project.Status == "running" {
		if alive, _ := l.life(dir, false, rec.project.Began); alive {
			return ""
		}
	}
	data, _ := readAll(path, 1<<20)
	return strings.ToValidUTF8(string(data), "\uFFFD")
}

func (l *Local) Events(dir string, after int64) ([]Event, int64, error) {
	path := under(dir, "journal.jsonl")
	l.mu.Lock()
	found, err := l.lines(path, after, journalMB)
	l.mu.Unlock()
	var list []Event
	if found.skipped > 0 {
		list = append(list, Event{Kind: "skipped", Text: fmt.Sprintf("Older entries are not shown (%s). All of them are in %s.", megabytes(found.skipped), path)})
	}
	if found.long > 0 {
		list = append(list, Event{Kind: "skipped", Text: fmt.Sprintf("An entry of %s is not shown. It is in %s.", megabytes(found.long), path)})
	}
	for line := range strings.Lines(string(found.data)) {
		if strings.TrimSpace(line) != "" {
			list = append(list, eventOf([]byte(line)))
		}
	}
	return list, found.next, err
}

func (l *Local) Exchanges(dir string, after int64) ([]Exchange, int64, error) {
	path := under(dir, "transcript.jsonl")
	l.mu.Lock()
	found, err := l.lines(path, after, talkMB)
	l.mu.Unlock()
	var list []Exchange
	if found.long > 0 {
		list = append(list, Exchange{New: []Message{{Role: "note", Content: fmt.Sprintf("A message of %s is not shown. It is in %s.", megabytes(found.long), path)}}})
	}
	for line := range strings.Lines(string(found.data)) {
		if e, ok := exchangeOf([]byte(line)); ok {
			list = append(list, e)
		}
	}
	if found.skipped > 0 && len(list) > 0 {
		list[0].Left = fmt.Sprintf("Older messages are not shown (%s). All of them are in %s.", megabytes(found.skipped), path)
	}
	return list, found.next, err
}

func megabytes(n int64) string { return fmt.Sprintf("%.1f MB", float64(n)/(1<<20)) }
