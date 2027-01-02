// Package worker is the agent loop. One process, disposable: everything it needs to continue is in the state file.
//
// Terms: a step has a check. An attempt is one fresh conversation working on a step. A turn is one model reply.
package worker

import (
	"path/filepath"
	"strconv"
	"time"

	"github.com/KakkoiDev/untildone/internal/llm"
	"github.com/KakkoiDev/untildone/internal/task"
	"github.com/KakkoiDev/untildone/internal/workspace"
)

// Second is what the waits for the server are counted in. Shorter in tests.
var Second = time.Second

// Worker works on the task in a store until it is finished.
type Worker struct {
	Doubt bool   // look for weak checks at the end
	Aside string // the folder for what a proposed check wrote; "": a new one in set-aside each time

	store  *task.Store
	space  *workspace.Space
	client *llm.Client
	cfg    *task.Config
	state  *task.State
	kept   *llm.Kept

	blood     *bool             // the tools of Blood are here; nil: not asked yet
	guide     string            // what they print for agents; "-": nothing
	brokeSays map[int]string    // by step: what its check said when later work broke it
	broke     []*task.Step      // the finished steps that the last turn left broken
	testsRun  *bool             // the example of shown-test runs here; nil: not tried yet
	looked    map[string]string // what the library of Blood said of the names in a refusal

	failures    int               // of the server, in a row
	pauses      int               // in a row, because it failed every request
	slowest     float64           // seconds to the first word of a reply, at most so far
	copied      []string          // what the content of a file may have been copied from, see ends
	dense       int               // refusals that named the window we know: the text has more tokens than was estimated
	recheckCost float64           // seconds the last check took
	ways        map[string]string // see failure
	passedAgain bool              // see passedSecond
	old         map[string]string // see oldOutput: the answers by check, for the files as they were at oldAt
	oldAt       string
	typed       map[string]string // see typedIn: the last answer, by check and files
	needless    *bool             // the example is right without the data that it left, see withoutKept; nil: not tried yet
	needlessToo bool              // only without the folders that programs have made as well
	noFolders   bool              // the last look at the data of the beginning (afresh) was without those folders
	unseen      string            // a file that the prompt for a version from an empty page does not show
	aimed       map[string]int    // output of a check: how often the line that it names was rewritten
	found       map[int][]string  // step: what was answered to the question of what is wrong
	doubted     []string          // checks of cases with what the task seems to rule out, see ruledOut
	unclear     []string          // checks of cases about which the answers do not agree, see firstWrong
	torn        bool              // the case that was judged last is one of them
	silent      bool              // no answer came to what a command of it must print, see noAnswer
	unjudged    []string          // the rules whose case nobody judged for that reason
	parted      *parted           // the first command of it about which they do not agree
	untried     []string          // the rules of the task for which no case could be run, see tryRules
	noLook      bool              // the rules of the task were not tried at all
	seconds     []string          // other programs for the same task, see othersAgree
	casesUntil  time.Time         // so long cases for the rules of the task are thought up
	misplaced   string            // what the last check found: a file was written anew where it should have been moved
	start       struct {          // the files when the step began, see arrive.go
		step     int
		files    *workspace.Began
		arrivals []arrival
	}
	second time.Duration // shorter in tests
}

// New makes a worker for a store that has a state.
func New(store *task.Store, space *workspace.Space, client *llm.Client, cfg *task.Config) *Worker {
	client.Left = cfg.Left
	if !ruleOff("same-rows") {
		client.Rows = llm.SameRows
	}
	if space != nil {
		space.Left, space.OwnSed, space.NoVenv, space.OwnWords, space.OldNot = cfg.Left, ruleOff("linux-sed"), ruleOff("own-venv"), ruleOff("plain-messages"), ruleOff("not-in-pipe")
		space.OwnCat = ruleOff("linux-cat")
		space.MarkCuts, space.NoReason = !ruleOff("long-line-marked"), ruleOff("outside-said")
	}
	kept := llm.NewKept(filepath.Join(store.Dir, "replies.json"))
	kept.Secret = func(text string) bool { return store.Hide(text) != text }
	return &Worker{store: store, space: space, client: client, cfg: cfg, state: store.State, kept: kept, second: Second}
}

// save panics when the disk does not take it: in an attempt that costs the attempt, elsewhere the worker ends and the supervisor
// starts another. To go on without a state would be to forget the work.
func (w *Worker) save() { must(w.store.Save()) }

// log: a line that cannot be written stops nothing.
func (w *Worker) log(event string, pairs ...any) { _ = w.store.Log(event, pairs...) }

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func (w *Worker) backTo(snapshot, aside string, newFiles bool) []string {
	files, err := w.space.BackTo(snapshot, aside, newFiles)
	must(err)
	return files
}

// seed is different in every turn and every run, yet the same when a turn is repeated after a crash.
func (w *Worker) seed(parts ...any) int64 {
	number, _ := strconv.ParseUint(digest(append([]any{w.state.Seed}, parts...)...), 16, 64)
	return int64(number % (1 << 31))
}

// ranOn: the reply did not end by itself; what came before the copying may be whole.
func ranOn(why string) bool {
	return why == "copying" || why == "repetition" || why == "length" || why == "turn-time"
}

// cutBy says why a reply is not whole, "" if it is.
func cutBy(reply llm.Reply) string {
	if reply.Cut == "" && reply.Finish == "length" {
		return "length"
	}
	return reply.Cut
}
