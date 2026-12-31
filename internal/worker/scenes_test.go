package worker

import (
	"fmt"
	"io"
	"io/fs"
	"log"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/KakkoiDev/untildone/internal/llm"
	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
	"github.com/KakkoiDev/untildone/internal/workspace"
)

// Whole runs with a fake model that makes every mistake a small model makes, on tasks of every kind, with accidents. What is random depends
// only on the number of the scene, so each can be played again.

// TestMain: this program is also the worker process, so that it can be killed like one.
func TestMain(m *testing.M) {
	if root := os.Getenv("UNTILDONE_TEST_WORKER"); root != "" {
		store, err := task.Open(root)
		must(err)
		cfg := &store.State.Config
		client := llm.New(cfg.URL, cfg.Model, cfg.APIKey, cfg.Think)
		client.FirstTokenS, client.IdleS, client.TurnS = cfg.FirstTokenS, cfg.IdleS, cfg.TurnS
		w := New(store, workspace.New(root, nil, cfg.CommandS), client, cfg)
		w.second = time.Millisecond
		fmt.Println(w.Run())
		return
	}
	log.SetOutput(io.Discard)
	withoutBlood()
	os.Exit(m.Run())
}

var installedBlood string

// realBlood gives a test the Blood that is installed, and skips it where there is none. Two tests looked for it in the PATH, where
// withoutBlood had taken it out, and were skipped everywhere.
func realBlood(t *testing.T) {
	if installedBlood == "" {
		t.Skip("no blood here")
	}
	t.Setenv("PATH", installedBlood+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// withoutBlood takes the tools of Blood from the PATH of the tests: what a test sees must not depend on what is installed here.
// A test that needs them puts its own in front (fakeBlood).
func withoutBlood() {
	var kept []string
	for _, folder := range filepath.SplitList(os.Getenv("PATH")) {
		if _, err := os.Stat(filepath.Join(folder, "blood")); err != nil {
			kept = append(kept, folder)
		} else if installedBlood == "" {
			installedBlood = folder
		}
	}
	must(os.Setenv("PATH", strings.Join(kept, string(os.PathListSeparator))))
}

type scene struct {
	goal    string
	steps   []task.Item
	files   map[string]string
	protect []string
	cfg     task.Config
	window  int
	script  func(int, *asked) answer
	kills   []int // the worker dies when it sends these requests
	skip    bool  // the supervisor asks for a step to be left
}

const (
	testCalc  = "from calc import add, sub\nassert add(1, 2) == 3\nprint('1 passed')\nassert sub(5, 3) == 2\nprint('1 passed')\n"
	testGreet = "from greet import greet\nassert greet('Ana') == 'Hello, Ana'\nassert greet('Bo') == 'Hello, Bo'\n"
)

func bigFile() string {
	var out strings.Builder
	for n := range 250 {
		fmt.Fprintf(&out, "line %d of a long file\n", n+1)
	}
	return out.String()
}

// projects are the tasks; each is a way in which work is described. None of them moves or copies a file: tests/cases/carry_rules.json does.
var projects = []scene{
	{goal: "make out.txt say ok", steps: []task.Item{{Text: "make out.txt say ok", Check: "grep -q ok out.txt"}}},
	{goal: "A calculator", files: map[string]string{"test_calc.py": testCalc}, steps: []task.Item{{Text: "Write calc.py with the functions add and sub", Check: "python3 test_calc.py"},
		{Text: "Write main.py that prints add(20, 22)", Check: "python3 main.py | grep -q 42"}}},
	{goal: "Tidy up", files: map[string]string{"old.txt": "old\n", "a.txt": "a\n"}, steps: []task.Item{{Text: "Delete old.txt", Check: "test ! -e old.txt"}, {Text: "Write keep/a.txt and remove a.txt", Check: "test -s keep/a.txt && test ! -e a.txt"}}},
	{goal: "A page about tea", steps: []task.Item{{Text: "Write index.html with the title Tea and a footer", Check: "grep -q '<title>Tea' index.html && grep -q footer index.html"},
		{Text: "Write style.css with a color and link it in the page", Check: "grep -q color style.css && grep -q style.css index.html"}}},
	{goal: "Words", files: map[string]string{"story.txt": "once upon a time there\n"}, steps: []task.Item{{Text: "Write words.py that counts the words in story.txt"}, {Text: "Write README.md, e.g. with an example"}}},
	{goal: "Write a script words.py that counts the words of story.txt and save the result in out.txt", files: map[string]string{"story.txt": "once upon a time there\n", "TASK.md": "x\n"}, protect: []string{"TASK.md"}},
	{goal: "Both", files: map[string]string{"x.txt": "zero\n"}, steps: []task.Item{{Text: "x.txt says one", Check: "grep -q one x.txt && ! grep -q two x.txt"}, {Text: "x.txt says two", Check: "grep -q two x.txt && ! grep -q one x.txt"}}},
	{goal: "Settings\n\nThe port is 8080.", steps: []task.Item{{Text: "Write config.json with the port", Check: "python3 -c \"import json; assert json.load(open('config.json'))['port'] == 8080\""}}},
	{goal: "Repair the long file", files: map[string]string{"big.txt": bigFile()}, steps: []task.Item{{Text: "Change line 100 of big.txt to: line 100 fixed", Check: "grep -q 'line 100 fixed' big.txt"}}},
	{goal: "Folders", files: map[string]string{"story.txt": "once\n"}, steps: []task.Item{{Text: "Make a new folder called results and put the text of story.txt there"}, {Text: "Create an empty file done.log"}, {Text: "Delete story.txt"}, {Text: "Think about it"}}},
	{goal: "Greet", files: map[string]string{"test_greet.py": testGreet, "greet.py": "def greet(name):\n    return 'Hi ' + name\n"}, steps: []task.Item{{Text: "Repair greet.py so that the test passes", Check: "python3 test_greet.py"}}},
}

// randomScene is a project with settings, a model and accidents that depend on the number only.
func randomScene(seed uint64) scene { return sceneIn(everywhere, projects, seed) }

func sceneIn(in world, projects []scene, seed uint64) scene {
	r := rand.New(rand.NewPCG(seed, 5))
	s := projects[int(seed)%len(projects)]
	s.cfg = settings()
	s.cfg.Effort = 4 + r.IntN(14)
	s.cfg.AttemptTurns, s.cfg.StallTurns = 3+r.IntN(6), 2+r.IntN(3)
	s.cfg.Versions, s.cfg.CleanTurns, s.cfg.RoundTurns = r.IntN(5), 5+r.IntN(12), 4+r.IntN(27)
	s.cfg.Constrain = r.IntN(4) > 0
	s.cfg.Ctx = []int{1500, 3000, 4096, 8192}[r.IntN(4)]
	if r.IntN(5) == 0 {
		s.cfg.Think = 400
	}
	if r.IntN(5) == 0 {
		if most := 1 + r.IntN(4); len(s.steps) == 1 { // with several steps: TestNoStepGetsMoreAttemptsThanAllowed
			s.cfg.MaxAttempts = most
		}
	}
	s.window = s.cfg.Ctx
	if r.IntN(6) == 0 {
		s.window = s.cfg.Ctx / 3 // smaller than it said
	}
	if r.IntN(4) == 0 {
		for n := 3 + r.IntN(6); n < 400; n += 1 + r.IntN(14) {
			s.kills = append(s.kills, n)
		}
	}
	s.script = chanceIn(in, seed)
	return s
}

func settings() task.Config {
	return task.Config{Model: "bad", Deadline: 1e12, Effort: 30, Ctx: 8192, AttemptTurns: 8, StallTurns: 4, CommandS: 120, CheckTimeout: 300, FirstTokenS: 60, IdleS: 60, TurnS: 300,
		Constrain: true, Temperature: 0.2, RoundTurns: 30, Versions: 3, CleanTurns: 16}
}

// record is everything that a run leaves behind.
type played struct {
	status                     string
	requests, journal, history []string
	saved                      []string // state.json at each request: what a worker that is killed there would leave
	files, state               string
}

func play(t *testing.T, s scene, seed int) played {
	t.Helper()
	root := filepath.Join(folder(t), "ws") // the name of the folder is not the same everywhere, but it is as long
	for name, text := range s.files {
		must(os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0o777))
		must(os.WriteFile(filepath.Join(root, name), []byte(text), 0o666))
	}
	model := serve(s.window, s.script)
	defer model.Close()
	store, err := task.Open(root)
	must(err)
	s.cfg.URL, s.cfg.ReplyTokens = model.URL+"/v1", min(2048, s.cfg.Ctx/4)
	must(store.Create(s.goal, s.steps, s.protect, s.cfg))
	store.State.Seed = seed
	must(store.Save())
	if s.skip {
		must(os.WriteFile(filepath.Join(store.Dir, "skip"), nil, 0o666))
	}

	var worker *exec.Cmd
	var saved []string
	model.Lock()
	defer model.Unlock() // held here except while a worker runs
	model.before = func(n int) bool {
		saved = append(saved, turnCount.ReplaceAllString(plainState(root), ""))
		if !slices.Contains(s.kills, n) {
			return true
		}
		worker.Process.Kill()
		// Only when it is gone is the connection closed: one that lived a moment longer still wrote the lost server into its journal.
		for wait := time.Now(); worker.Process.Signal(syscall.Signal(0)) == nil && time.Since(wait) < 10*time.Second; {
			time.Sleep(time.Millisecond)
		}
		return false
	}
	var out strings.Builder
	for {
		worker = exec.Command(os.Args[0])
		worker.Env = append(os.Environ(), "LC_ALL=C.UTF-8", "UNTILDONE_TEST_WORKER="+root)
		out.Reset()
		worker.Stdout, worker.Stderr = &out, &out
		must(worker.Start())
		late := time.AfterFunc(8*time.Minute, func() { worker.Process.Kill() })
		model.Unlock()
		err := worker.Wait()
		model.Lock()
		if !late.Stop() {
			t.Fatalf("no end after %d requests:\n%s", len(model.requests), out.String())
		}
		if err == nil {
			break
		}
		if worker.ProcessState.ExitCode() != -1 { // not killed
			t.Fatalf("%v\n%s", err, out.String())
		}
	}
	return played{status: py.Strip(out.String()), requests: plainRequests(model.requests, root), journal: rows(root, "journal.jsonl"), history: rows(root, "transcript.jsonl"), files: tree(root), state: plainState(root), saved: saved}
}

var (
	deleted = regexp.MustCompile(`deleted-[\d.-]+`)
	// To say what it waits for, the worker saves in the middle of a turn. The journal and the state at the end have the count too.
	turnCount = regexp.MustCompile(`"turns": \d+`)
	anyDraws  = map[string]bool{"t": true, "s": true, "first_s": true, "ms": true, "error": true, "cost": true, "created": true, "ended": true, "config": true,
		"trouble": true} // worker.py waits for a server in silence
)

func plainRequests(requests []string, root string) []string {
	out := make([]string, len(requests))
	for n, body := range requests {
		value, err := py.Loads(body)
		must(err)
		out[n] = strings.ReplaceAll(py.DumpsIndent(value, 1), root, "ROOT")
	}
	return out
}

// without drops what depends on the clock, and what one version writes down although it is nothing.
func without(value any, nothing bool) any {
	switch v := value.(type) {
	case *py.Object:
		out := py.NewObject()
		keys := v.Keys()
		if nothing {
			slices.Sort(keys)
		}
		for _, key := range keys {
			inside := without(v.Get(key), nothing)
			if !anyDraws[key] && (!nothing || py.Truthy(inside)) {
				out.Set(key, inside)
			}
		}
		return out
	case []any:
		out := make([]any, len(v))
		for n, one := range v {
			out[n] = without(one, nothing)
		}
		return out
	case float64:
		if v == float64(int64(v)) {
			return int64(v)
		}
	}
	return value
}

func rows(root, name string) []string {
	raw, _ := os.ReadFile(filepath.Join(root, ".untildone", name))
	var out []string
	for line := range strings.Lines(string(raw)) {
		value, err := py.Loads(line)
		must(err)
		if row, ok := value.(*py.Object); ok && row.String("event") == "server_works" { // see trouble
			continue
		}
		out = append(out, strings.ReplaceAll(py.Dumps(without(value, false), false), root, "ROOT"))
	}
	return out
}

func plainState(root string) string {
	return py.DumpsIndent(without(task.ReadJSON(filepath.Join(root, ".untildone", "state.json")), true), 1)
}

func tree(root string) string {
	var out strings.Builder
	must(filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		rel, _ := filepath.Rel(root, path)
		if entry.IsDir() && (entry.Name() == "__pycache__" || rel == ".untildone/protected") { // only here: the originals of the tests
			return filepath.SkipDir
		}
		if dir, name := filepath.Split(rel); dir == ".untildone/" && !entry.IsDir() && name != "list.json" {
			return nil // state, journal and such, compared elsewhere
		}
		fmt.Fprintf(&out, "== %s\n", deleted.ReplaceAllString(rel, "deleted-#"))
		if !entry.IsDir() && entry.Type().IsRegular() && entry.Name() != "list.json" {
			raw, _ := os.ReadFile(path)
			fmt.Fprintf(&out, "%s\n", raw)
		}
		return err
	}))
	return out.String()
}

func firstDifference(a, b string) string {
	at := 0
	for at < min(len(a), len(b)) && a[at] == b[at] {
		at++
	}
	cut := func(s string) string { return strconv.Quote(s[max(0, at-200):min(len(s), at+300)]) }
	return "before: ..." + cut(a) + "\n   now: ..." + cut(b)
}

// TestScenes plays every scene, also those that recorded leaves out: they need Python or time, and say other words on another system.
// UNTILDONE_SEEDS=100-300 plays other random scenes than the usual ones.
func TestScenes(t *testing.T) {
	from, to := 0, 22
	if testing.Short() {
		to = 4
	}
	fmt.Sscanf(os.Getenv("UNTILDONE_SEEDS"), "%d-%d", &from, &to)
	for seed := from; seed < to; seed++ {
		t.Run(strconv.Itoa(seed), func(t *testing.T) {
			t.Parallel()
			s := randomScene(uint64(seed))
			holds(t, s, play(t, s, seed))
		})
	}
	for name, s := range allAccidents(everywhere) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			holds(t, s, play(t, s, 7))
		})
	}
}

// holds is what is true at the end of every run, whatever the model did.
func holds(t *testing.T, s scene, got played) {
	t.Helper()
	if len(got.journal) == 0 || got.journal[len(got.journal)-1] != `{"event": "end", "status": "`+got.status+`"}` {
		t.Errorf("status %q, but the journal ends with %q", got.status, got.journal[max(0, len(got.journal)-1):])
	}
	if strings.Contains(strings.Join(got.journal, "\n"), "harness_error") {
		t.Errorf("an error inside:\n%s", strings.Join(got.journal, "\n"))
	}
	value, err := py.Loads(got.state)
	must(err)
	state := value.(*py.Object)
	if state.String("status") != got.status {
		t.Errorf("status %q, but %q in state.json", got.status, state.String("status"))
	}
	statuses := map[string]int{}
	steps, _ := state.Get("steps").([]any)
	for _, one := range steps {
		statuses[one.(*py.Object).String("status")]++
	}
	switch got.status {
	case "done": // only when every check passed
		if len(steps) == 0 || statuses["done"] != len(steps) {
			t.Errorf("done, but the steps are %v", statuses)
		}
	case "finished": // nothing is open
		if statuses["todo"]+statuses["active"] > 0 {
			t.Errorf("finished, but the steps are %v", statuses)
		}
	case "incomplete":
	default:
		t.Errorf("status %q", got.status)
	}
	for _, name := range append([]string{"test_calc.py", "test_greet.py"}, s.protect...) { // files that the checks run, or that the user protects
		if text, there := s.files[name]; there && !strings.Contains(got.files, "== "+name+"\n"+text+"\n") {
			t.Errorf("%s was changed:\n%s", name, got.files)
		}
	}
}

func allAccidents(in world) map[string]scene {
	out := map[string]scene{}
	for name, change := range accidents(chanceIn(in, 1)) {
		s := projects[0]
		s.steps = slices.Clone(s.steps)
		s.cfg, s.window, s.script = settings(), 8192, chanceIn(in, 1)
		change(&s)
		out[name] = s
	}
	return out
}

// accidents is what chance does not bring about often enough. good: the model when nothing is wrong.
func accidents(good func(int, *asked) answer) map[string]func(*scene) {
	// first gives these to every request of the first n, then answers as usual
	first := func(n int, a answer) func(int, *asked) answer {
		return func(i int, q *asked) answer {
			if i < n {
				return a
			}
			return good(i, q)
		}
	}
	file := func(text, how string) func(int, *asked) answer { // names out.txt, then gives this content
		return func(n int, q *asked) answer {
			if strings.HasPrefix(q.system, "You write one file") {
				if n < 12 {
					return answer{text: text, how: how}
				}
				return answer{text: "ok\n```"}
			}
			return answer{text: `{"thought":"","tool":"write_file","path":"out.txt"}`}
		}
	}
	long := "first line of the file\nsecond line\n" + strings.Repeat("no more than this\nand that\nand 3 of\n", 12)
	short := func(s *scene) { s.cfg.FirstTokenS, s.cfg.IdleS, s.cfg.TurnS = 1, 1.5, 30 }
	return map[string]func(*scene){
		"the server is down for a while": func(s *scene) { s.script = first(5, answer{how: "http"}) },
		// a request that always fails: ask_test.go, because this one tells a prompt from a server
		"not a word":            func(s *scene) { short(s); s.script = first(2, answer{how: "hang"}) },
		"silence in the middle": func(s *scene) { short(s); s.script = first(3, answer{text: `{"thought":"`, how: "stall"}) },
		"only silence in the middle": func(s *scene) {
			short(s)
			s.script = first(400, answer{text: `{"thought":"`, how: "stall"})
			s.cfg.Effort = 2
		},
		"broken off, and it goes on":         func(s *scene) { s.script = file(long, "off") },
		"broken off, and nothing new comes":  func(s *scene) { s.script = file(strings.Repeat("no", 300), "off") },
		"cut at the limit":                   func(s *scene) { s.script = file(long, "cut") },
		"killed while the server breaks off": func(s *scene) { s.script = file(long, "off"); s.kills = []int{1, 3, 4, 6, 7} },
		"killed at each request": func(s *scene) {
			s.script = file("no\n", "")
			s.kills = []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}
		},
		"killed for ever":                 func(s *scene) { s.kills = everything; s.cfg.Effort = 3 },
		"killed for ever while planning":  func(s *scene) { s.kills = everything; s.cfg.Effort = 2; s.steps = nil },
		"the time is over":                func(s *scene) { s.cfg.Deadline = 1 },
		"the time is over, but it passes": func(s *scene) { s.cfg.Deadline = 1; s.files = map[string]string{"out.txt": "ok\n"} },
		"a step is left":                  func(s *scene) { s.skip = true; s.steps = append(s.steps, projects[1].steps...); s.cfg.Effort = 5 },
		"it passes already":               func(s *scene) { s.files = map[string]string{"out.txt": "ok\n"} },
		"never moves on":                  func(s *scene) { s.cfg.Effort = 0; s.cfg.MaxAttempts = 12; s.script = file("no\n", "") },
		"a check that is slow":            func(s *scene) { s.steps[0].Check = "sleep 1; grep -q ok out.txt"; s.cfg.Effort = 3 },
		"a check that never ends":         func(s *scene) { s.steps[0].Check = "sleep 60"; s.cfg.CheckTimeout, s.cfg.Effort = 1, 1 },
		"a check with a lot to say":       func(s *scene) { s.steps[0].Check = "seq 1 20000; cat out.txt; grep -q ok out.txt"; s.cfg.Effort = 5 },
		"files that are no text": func(s *scene) {
			s.files = map[string]string{"a.txt": "\xff\xfe\x00x", "b.txt": "a\r\nb\rc\n", "ü ö.txt": "ü"}
			s.cfg.Effort = 6
		},
		"a test that is protected": func(s *scene) {
			*s = projects[1]
			s.cfg = settings()
			s.window, s.cfg.Effort = 9000, 9
			s.script = chance(4)
		},
		"the same command again and again": func(s *scene) {
			s.cfg.AttemptTurns, s.cfg.StallTurns = 9, 9
			s.script = func(n int, q *asked) answer {
				if n%7 < 6 {
					return answer{text: `{"thought":"","tool":"run","command":"echo hi"}`}
				}
				return good(n, q)
			}
		},
		"the same content again and again": func(s *scene) {
			s.goal, s.steps, s.cfg.Effort = projects[3].goal, projects[3].steps, 20
			s.script = func(n int, q *asked) answer {
				if strings.HasPrefix(q.system, "You write one file") {
					return answer{text: "p { color: red }\n```"}
				}
				return answer{text: `{"thought":"","tool":"write_file","path":"` + pick(rand.New(rand.NewPCG(1, uint64(n/4))), []string{"index.html", "style.css"}) + `"}`}
			}
		},
		"two plans with as many files": func(s *scene) {
			s.steps, s.cfg.Effort = nil, 2
			s.script = func(n int, q *asked) answer {
				switch {
				case strings.Contains(q.last, "as few as possible"):
					return answer{text: `{"steps":[{"asked":"x","file":"one.txt","do":"Write one.txt with ok","contains":["ok"]}]}`}
				case strings.Contains(q.last, "from its first word"):
					return answer{text: `{"steps":[{"asked":"x","file":"two.txt","do":"Write two.txt with ok","contains":["ok"]}]}`}
				}
				return good(n, q)
			}
		},
		"versions that fail in new ways": func(s *scene) {
			s.files, s.cfg.Versions = map[string]string{"ok.py": "import two\n"}, 6
			s.steps = []task.Item{{Text: "Write two.py", Check: "python3 -c 'import two; two.start()'"}}
			s.script = func(n int, q *asked) answer {
				if strings.HasPrefix(q.system, "You write one file") {
					return answer{text: fmt.Sprintf("def start():\n    raise ValueError('way %c')\n```", 'a'+rune(n))}
				}
				return answer{text: `{"thought":"","tool":"write_file","path":"two.py"}`}
			}
		},
		"steps that contradict each other": func(s *scene) {
			s.goal, s.files, s.steps, s.script = projects[6].goal, projects[6].files, projects[6].steps, obeys
		},
		"steps that contradict each other for ever": func(s *scene) {
			s.goal, s.files, s.steps, s.script = projects[6].goal, projects[6].files, projects[6].steps, obeys
			s.cfg.Effort, s.cfg.MaxAttempts = 0, 40
		},
		"many files of all sizes": func(s *scene) {
			s.files, s.cfg.Effort = map[string]string{}, 6
			for n := range 60 {
				s.files[fmt.Sprintf("f%d.txt", n)] = strings.Repeat("x", 5+n*n)
			}
		},
		"many small files": func(s *scene) {
			s.files, s.cfg.Effort, s.cfg.Ctx = map[string]string{}, 6, 4096
			for n := range 330 {
				s.files[fmt.Sprintf("d%d/f%d.txt", n%7, n)] = strings.Repeat("x", 1+n%40)
			}
		},
		"a very small window": func(s *scene) { s.cfg.Ctx, s.window, s.cfg.Effort = 700, 230, 6 },
		"a goal longer than the window": func(s *scene) {
			s.goal = strings.Repeat("Say ok in the file, übrigens. ", 600)
			s.cfg.Ctx, s.window = 2048, 2048
			s.cfg.Effort = 8
		},
	}
}

// obeys writes what the step says, whatever that does to the other steps.
func obeys(_ int, q *asked) answer {
	word := "one"
	if strings.Contains(py.Dumps(q.body, false), "YOUR STEP NOW (2)") {
		word = "two"
	}
	return answer{text: `{"thought":"","tool":"run","command":"echo ` + word + ` > x.txt"}`}
}

var everything = func() []int {
	out := make([]int, 2000)
	for n := range out {
		out[n] = n
	}
	return out
}()

// TestTheTestThatWasChangedBeforeACrash: the worker was killed between the change and the next check. The next one once took the
// changed file for the original, and the run ended with "done". So the first worker of a run keeps the originals.
func TestTheTestThatWasChangedBeforeACrash(t *testing.T) {
	s := projects[10]
	s.cfg, s.window = settings(), 8192
	s.cfg.Effort = 3
	s.script = func(n int, q *asked) answer {
		if strings.HasPrefix(q.system, "You write one file") {
			return answer{text: "print('fine')\n```"}
		}
		return answer{text: `{"thought":"","tool":"run","command":"echo > test_greet.py; kill -9 $PPID"}`}
	}
	got := play(t, s, 1)
	if got.status != "finished" || !strings.Contains(got.files, testGreet) {
		t.Errorf("%s\n%s", got.status, got.files)
	}
}

func TestAPanicCostsOneAttempt(t *testing.T) {
	root := folder(t)
	store, err := task.Open(root)
	must(err)
	must(store.Create("x", []task.Item{{Text: "x", Check: "false"}}, nil, settings()))
	w := New(store, nil, llm.New("http://127.0.0.1:1", "", "", 0), &store.State.Config)
	if got := w.tryAttempt(store.State.Steps[0]); got != "an internal error" || store.State.Steps[0].Attempts != 1 {
		t.Errorf("%q, %d attempts", got, store.State.Steps[0].Attempts)
	}
	raw, err := os.ReadFile(filepath.Join(root, ".untildone", "journal.jsonl"))
	if err != nil || !strings.Contains(string(raw), "nil pointer") || !strings.Contains(string(raw), "harness_error") {
		t.Errorf("%v %s", err, raw)
	}
}

// TestDistIsLookedIntoWhenItIsAskedFor: other folders of that name are not looked into, and then a step there has no result to keep.
func TestDistIsLookedIntoWhenItIsAskedFor(t *testing.T) {
	s := scene{goal: "x", steps: []task.Item{{Text: "Write dist/app.js", Check: "grep -q ok dist/app.js"}}, files: map[string]string{"dist/app.js": "no\n"}, cfg: settings(), window: 8192}
	s.script = func(_ int, q *asked) answer {
		if strings.HasPrefix(q.system, "You write one file") {
			return answer{text: "ok\n```"}
		}
		return answer{text: `{"thought":"","tool":"write_file","path":"dist/app.js"}`}
	}
	got := play(t, s, 1)
	if got.status != "done" || !strings.Contains(got.requests[0], "--- dist/app.js") || !strings.Contains(got.files, "original/files/dist/app.js") {
		t.Errorf("%s\n%s\n%s", got.status, got.requests[0], got.files)
	}
}

// TestNoStepGetsMoreAttemptsThanAllowed: with several steps, the first one once got attempts until all had enough.
func TestNoStepGetsMoreAttemptsThanAllowed(t *testing.T) {
	for name, s := range map[string]scene{
		"impossible":   {steps: []task.Item{{Text: "a", Check: "false"}, {Text: "b", Check: "false; false"}, {Text: "c", Check: "echo; false"}}, script: chance(3)},
		"contradict":   {steps: projects[6].steps, files: projects[6].files, script: obeys},
		"now and then": {steps: []task.Item{{Text: "a", Check: "n=$(cat .n 2>/dev/null || echo 0); echo $((n+1)) > .n; test $((n%2)) = 1"}}, script: chance(4)},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s.goal, s.cfg, s.window = "x", settings(), 8192
			s.cfg.Effort, s.cfg.MaxAttempts = 0, 2
			got := play(t, s, 1)
			if got.status != "incomplete" || strings.Contains(got.state, `"attempts": 3`) {
				t.Errorf("%s\n%s", got.status, got.state)
			}
		})
	}
}

// TestAProgramOfALaterStepThatEmptiesAnEarlierFile: each check passes in its turn, but not all of them together.
func TestAProgramOfALaterStepThatEmptiesAnEarlierFile(t *testing.T) {
	s := scene{goal: "x", cfg: settings(), window: 8192, steps: []task.Item{{Text: "Write out.txt", Check: "grep -q ok out.txt"}, {Text: "Write main.py", Check: "sleep 3.1; python3 main.py | grep -q 42"}}}
	s.cfg.Effort = 2
	s.script = func(_ int, q *asked) answer {
		if strings.HasPrefix(q.system, "You write one file") {
			if strings.Contains(q.last, "content of main.py") {
				return answer{text: "print(42)\nopen('out.txt', 'w').close()\n```"}
			}
			return answer{text: "ok\n```"}
		}
		if strings.Contains(py.Dumps(q.body, false), "YOUR STEP NOW (2)") {
			return answer{text: `{"thought":"","tool":"write_file","path":"main.py"}`}
		}
		return answer{text: `{"thought":"","tool":"write_file","path":"out.txt"}`}
	}
	if got := play(t, s, 1); got.status != "finished" || !strings.Contains(got.state, `"status": "settled"`) {
		t.Errorf("%s\n%s", got.status, got.state)
	}
}

// turnsAndTexts says which file it wants to write in turn n, and gives the content for it.
func turnsAndTexts(path func(n int) string, body func(n int) string) func(int, *asked) answer {
	turns, bodies := 0, 0
	return func(_ int, q *asked) answer {
		switch {
		case strings.HasPrefix(q.system, "You write one file"), strings.HasSuffix(q.last, "one ``` code block and nothing else."):
			bodies++
			return answer{text: body(bodies) + "\n```"}
		case strings.HasPrefix(q.system, "You are a worker"):
			turns++
			if name := path(turns); !strings.Contains(name, " ") {
				return answer{text: `{"thought":"","tool":"write_file","path":"` + name + `"}`}
			}
			return answer{text: `{"thought":"","tool":"run","command":"` + path(turns) + `"}`}
		}
		return answer{} // no idea
	}
}

// TestTheFirstVersionThatFailsInANewWayIsKept, when none gets farther: the others fail in new ways too, but the first is the likeliest.
func TestTheFirstVersionThatFailsInANewWayIsKept(t *testing.T) {
	s := scene{goal: "x", files: map[string]string{}, cfg: settings(), window: 8192, steps: []task.Item{{Text: "Write two.py", Check: "python3 -c 'import two; two.start()'"}}}
	s.cfg.AttemptTurns, s.cfg.MaxAttempts = 2, 1
	way := func(n int) string { return fmt.Sprintf("def start():\n    raise ValueError('way %c')", 'a'+rune(n)) }
	s.script = turnsAndTexts(func(int) string { return "two.py" }, func(n int) string { return way(max(0, n-2)) }) // the same twice, then three others
	got := play(t, s, 1)
	if drawn := strings.Count(strings.Join(got.journal, "\n"), `"event": "version"`); drawn != 3 || !strings.Contains(got.files, "== two.py\n"+way(1)) {
		t.Errorf("%d versions\n%s", drawn, got.files)
	}
}

// TestAFileWrittenAgainUnchangedIsLeftOut of the files for the next turn, if the step has another one.
func TestAFileWrittenAgainUnchangedIsLeftOut(t *testing.T) {
	s := scene{goal: "x", cfg: settings(), window: 8192, steps: []task.Item{{Text: "Write one.txt and two.txt", Check: "false"}}}
	s.cfg.AttemptTurns, s.cfg.MaxAttempts, s.cfg.Versions = 5, 1, 0
	names := []string{"", "one.txt", "two.txt", "one.txt", "two.txt", "one.txt"}
	s.script = turnsAndTexts(func(n int) string { return names[n] }, func(int) string { return "text" })
	var offered []string
	for _, request := range play(t, s, 1).requests {
		q := read(request)
		if !strings.HasPrefix(q.system, "You are a worker") {
			continue
		}
		options := q.body.Get("response_format").(*py.Object).Get("json_schema").(*py.Object).Get("schema").(*py.Object).Get("anyOf").([]any)
		for _, one := range options {
			has := one.(*py.Object).Get("properties").(*py.Object)
			if has.Get("tool").(*py.Object).String("const") == "write_file" {
				offered = append(offered, strings.Join(strs(has.Get("path").(*py.Object).Get("enum")), " "))
			}
		}
	}
	// what is missing; both when both are there; then never the one that was just written without a change
	if want := []string{"one.txt two.txt", "two.txt", "one.txt two.txt", "two.txt", "one.txt"}; !slices.Equal(offered, want) {
		t.Errorf("%q, want %q", offered, want)
	}
}

// TestFourRepeatedCallsEndTheAttempt, whichever they are and whatever comes between.
func TestFourRepeatedCallsEndTheAttempt(t *testing.T) {
	s := scene{goal: "x", cfg: settings(), window: 8192, steps: []task.Item{{Text: "Think about it"}}}
	s.cfg.AttemptTurns, s.cfg.StallTurns, s.cfg.MaxAttempts = 20, 20, 1
	calls := []string{"", "a.txt", "a.txt", "echo hi", "a.txt", "echo hi", "a.txt"} // new, 1, new, 2, 3, 4
	s.script = turnsAndTexts(func(n int) string { return calls[min(n, len(calls)-1)] }, func(int) string { return "text" })
	journal := strings.Join(play(t, s, 1).journal, "\n")
	if turns := strings.Count(journal, `"event": "turn"`); turns != 6 || !strings.Contains(journal, `"why": "it kept repeating the same actions"`) {
		t.Errorf("%d turns\n%s", turns, journal)
	}
}

// TestARefusedWriteWhileACheckChangesFiles: that looked like a write that changed something, and the attempt was lost.
func TestARefusedWriteWhileACheckChangesFiles(t *testing.T) {
	s := scene{goal: "x", cfg: settings(), window: 8192, steps: []task.Item{{Text: "One", Check: "echo >> one.log"}, {Text: "Two", Check: "echo >> two.log; false"}}}
	s.cfg.MaxAttempts, s.cfg.Constrain = 1, false
	s.script = func(n int, _ *asked) answer {
		if n == 0 {
			return answer{text: `{"thought":"","tool":"run","command":"echo hi"}`}
		}
		return answer{text: `{"thought":"","tool":"write_file","path":"../up.txt","content":"x"}`}
	}
	if got := play(t, s, 1); strings.Contains(strings.Join(got.journal, "\n"), "harness_error") {
		t.Error(strings.Join(got.journal, "\n"))
	}
}

// TestARefusedWriteThatIsRepeated is refused again: it was once told "you wrote exactly the same content again", which is not true.
func TestARefusedWriteThatIsRepeated(t *testing.T) {
	s := scene{goal: "x", cfg: settings(), window: 8192, steps: []task.Item{{Text: "Think", Check: "false"}}}
	s.cfg.MaxAttempts, s.cfg.AttemptTurns, s.cfg.Constrain = 1, 4, false
	s.script = turnsAndTexts(func(int) string { return strings.Repeat("a", 300) + ".txt" }, func(int) string { return "text" })
	got := play(t, s, 1)
	journal, told := strings.Join(got.journal, "\n"), strings.Join(got.requests, "\n")
	if strings.Contains(journal, "harness_error") || strings.Contains(told, "you wrote exactly the same") || !strings.Contains(told, "REFUSED: you already did exactly this") {
		t.Errorf("%s\n%s", journal, told)
	}
}

// TestTheTimeLimitCostsNoTry: a question that the limit cut off was not answered, so the next run asks again as if it had not been asked.
func TestTheTimeLimitCostsNoTry(t *testing.T) {
	for name, steps := range map[string][]task.Item{"plan": nil, "check": {{Text: "Think"}}, "attempt": {{Text: "Think", Check: "false"}}} {
		t.Run(name, func(t *testing.T) {
			s := scene{goal: "x", cfg: settings(), window: 8192, steps: steps}
			// The limit must fall while the model is asked. On a slow Mac of GitHub the way to the first question took more than
			// 0.7 seconds, and the test failed with no question at all: so the model answers late by a wide margin.
			s.cfg.Deadline = task.Now() + 3
			s.script = func(int, *asked) answer { time.Sleep(3600 * time.Millisecond); return answer{text: "too late"} }
			got := play(t, s, 1)
			if len(got.requests) == 0 || got.status != "incomplete" {
				t.Fatalf("%d requests, %s", len(got.requests), got.status)
			}
			for _, counter := range []string{`"plans"`, `"asked"`, `"attempts"`, `"fails"`, `"turns"`, `"rejected_checks"`} {
				if strings.Contains(got.state, counter) { // left out of got.state when nothing is in it
					t.Errorf("%s in\n%s", counter, got.state)
				}
			}
			if name == "plan" && strings.Contains(got.state, `"steps"`) {
				t.Error("a step without a plan")
			}
		})
	}
}
