// Package engine is everything the screen knows about untildone: the files it writes and the commands it has.
package engine

import (
	"context"
	"os/exec"
	"time"
)

type Status string

const (
	Waiting  Status = "waiting"
	Running  Status = "running"
	Finished Status = "finished" // every step has an end; Result says how good
	Failed   Status = "failed"   // could not run
)

// Task is one row of the queue file, together with what its folder says.
type Task struct {
	ID      int
	Goal    string // the first line for people; a task given as TASK.md: its title
	Source  string // as handed in: a path or the goal itself
	Dir     string
	Status  Status
	Result  string // "done, every check passed", ...
	Rounds  int    // times back in line
	First   bool
	Place   int // below 0: the order that a person made; 0: behind those
	Project Project
	Unread  bool // Project is empty only because there was no time to look yet; a next call has it
}

// Project is .untildone/ in one folder. The zero value: nothing has run there yet.
type Project struct {
	Exists  bool
	Goal    string
	Status  string // running, done, finished, incomplete, interrupted, not started, ...
	Model   string
	Created time.Time
	Ended   time.Time     // zero while it is not over
	Began   time.Time     // the run of now, or the last one; zero in a record of an older version
	Worked  time.Duration // all runs before that one
	Turns   int
	Steps   []Step
	Alive   bool   // a worker shows life now
	Now     string // plain words: "waiting for the model", "running a command", ...
	Rescues int    // times the harness stepped in
	Drafted bool   // the checks of its TASK.md are from the model, and the person has not said that they are right
	Beyond  bool   // more than the yes of a person is missing: with it, the result would be UNPROVEN as before
	Verdict string // the first word of the report of the last run: SUCCESS, UNPROVEN, FAILED; "" while there is none
	Why     string // and the reason that stands behind it; of a run that could not start: why
}

type Step struct {
	ID        int
	Text      string
	Check     string
	CheckFrom string // user, model, file, none, ""
	Status    string // todo, active, done, settled
	Empty     bool   // settled without any answer
	Suspected bool   // its check is a case that the model thought up for a rule of the task; the case may be what is wrong
	Attempts  int
	Turns     int
	LastCheck string
	Weak      []string // how the result could be wrong without the check noticing
	NoWork    string   // done without work: why there was nothing to do, or ""
}

// Event is one line of the journal. Text is a sentence for people; Rescue marks a moment at which the harness stepped in.
type Event struct {
	Time   time.Time
	Kind   string
	Step   int
	Text   string
	Rescue bool
	Bad    bool // an error or a failing check
}

// Exchange is one request to the model and its reply.
type Exchange struct {
	Time     time.Time
	New      []Message // messages the model had not seen before
	Thinking string
	Reply    string
	Cut      string // why the reply was cut off, or ""
	Left     string // that older ones before it are not shown, or ""
}

type Message struct{ Role, Content string }

type Settings struct {
	URL       string  `json:"url"`
	Model     string  `json:"model"`
	Hours     float64 `json:"hours"`      // per turn in line
	ServerCmd string  `json:"server_cmd"` // "" = the user starts the server
	NoSearch  bool    `json:"no_search"`  // while planning, nothing is looked up on the web
}

type Server struct {
	Up       bool
	Models   []string
	Error    string
	WantsKey bool // it is there, but the key is missing or wrong; Error says it
}

// CheckResult is one line of `untildone check`.
type CheckResult struct {
	Step, Check, Problem string // Problem "" = usable
}

// Engine never blocks for long unless it has a context, and never panics on damaged files: it returns what can be read.
type Engine interface {
	Tasks() ([]Task, error) // with hundreds of tasks, the first calls leave some Projects empty; Steps are for reading only
	QueueRunning() bool
	Project(dir string) (Project, error)
	Report(dir string) string
	Events(dir string, after int64) (events []Event, next int64, err error)     // from this byte on; complete lines only; a shrunken file starts again at 0
	Exchanges(dir string, after int64) (list []Exchange, next int64, err error) // the same for the transcript, at most the last few MB on the first call

	Draft(ctx context.Context, goal, dir string) (markdown string, err error)
	Check(ctx context.Context, markdown, dir string) ([]CheckResult, error)
	// SaveTask writes the text as TASK.md into dir, which is made when missing. It never overwrites: a TASK.md with other content stays, the new one becomes TASK-2.md, ...
	SaveTask(markdown, dir string) (path string, err error)
	Add(goalOrFile, dir string, first bool) (int, error)
	Remove(id int) error
	Move(id int, place string) error // first, last, up, down among those that wait; `untildone queue move`
	// Rework puts a task that is over back in line: with what is wrong, for one step (0: all), with a command that proves it. All may be empty.
	Rework(id int, said string, step int, check string) error
	// Accept: the person has looked and says that the result is right. The checks of the model count as theirs, and run once more.
	Accept(id int) error
	// Plan is the talk of `untildone plan` about this goal. It needs the terminal for itself.
	Plan(goal, dir string) (*exec.Cmd, error)
	StartQueue() error // detached: survives the screen, its terminal and its shell
	StopQueue() error  // finishes nothing, loses nothing; `untildone queue stop`

	Settings() Settings
	Save(Settings) error
	Probe(ctx context.Context, url string) Server
	Version() (string, error) // error: the command is missing or too old
}
