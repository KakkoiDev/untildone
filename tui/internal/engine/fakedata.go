package engine

import (
	"path/filepath"
	"time"
)

// The folders of the tasks in NewFake, by what they show.
const (
	FakeWorking = "/home/ada/projects/wordcount" // step 2 of 4, a worker is alive
	FakeWaiting = "/home/ada/projects/diary"     // nothing has run there yet
	FakeDone    = "/home/ada/projects/hello"     // every check passed
	FakePartly  = "/home/ada/projects/recipes"   // one step without a passing check, one given up
	FakeFailed  = "/home/ada/projects/broken"    // could not run
)

// NewFake has five tasks, one in each state a person can meet, and a running queue. Times are relative to now.
func NewFake() *Fake {
	now := time.Now().Truncate(time.Second)
	ago := func(minutes float64) time.Time { return now.Add(-time.Duration(minutes * float64(time.Minute))) }
	const model = "qwen2.5-coder:1.5b"
	f := &Fake{
		Running: true,
		Release: "untildone 0.1.0",
		Config:  Settings{URL: "http://127.0.0.1:11434/v1", Model: model, Hours: 1},
		Servers: map[string]Server{"http://127.0.0.1:11434/v1": {Up: true, Models: []string{model, "qwen3:0.6b", "llama3.2:3b"}}},
		Checks: []CheckResult{
			{Step: "Write main.py", Check: "python3 main.py"},
			{Step: "Write README.md that explains how to run it", Check: "true", Problem: "it passes already, before anything is done"},
			{Step: "Add tests"},
		},
		TaskList: []Task{
			{ID: 1, Goal: "Say hello in three languages", Source: FakeDone + "/TASK.md", Dir: FakeDone, Status: Finished, Result: "done, every check passed"},
			{ID: 2, Goal: "Turn my recipe notes into a small website", Source: "Turn my recipe notes into a small website", Dir: FakePartly, Status: Finished, Result: "finished, some checks do not pass"},
			{ID: 3, Goal: "A command that counts words in text files", Source: FakeWorking + "/TASK.md", Dir: FakeWorking, Status: Running, Rounds: 1},
			{ID: 4, Goal: "Sort the diary entries by date", Source: "Sort the diary entries by date\nKeep the old file.", Dir: FakeWaiting, Status: Waiting, First: true},
			{ID: 5, Goal: "Port the script to Go", Source: FakeFailed + "/TASK.md", Dir: FakeFailed, Status: Failed, Result: "could not run (exit 3)", Rounds: 3},
		},
		Projects: map[string]Project{
			FakeDone: {Exists: true, Goal: "Say hello in three languages", Status: "done", Model: model, Created: ago(95), Ended: ago(88), Turns: 5, Steps: []Step{
				{ID: 1, Text: "Write hello.py that prints Hello", Check: "python3 hello.py | grep -q Hello", CheckFrom: "user", Status: "done", Attempts: 1, Turns: 2},
				{ID: 2, Text: "Also print Bonjour and Hallo", Check: "python3 hello.py | grep -q Bonjour", CheckFrom: "model", Status: "done", Attempts: 1, Turns: 3},
			}},
			FakePartly: {Exists: true, Goal: "Turn my recipe notes into a small website", Status: "finished", Model: model, Created: ago(87), Ended: ago(40), Turns: 61, Rescues: 9, Steps: []Step{
				{ID: 1, Text: "Write index.html with a list of all recipes", Check: "grep -q '<li>' index.html", CheckFrom: "model", Status: "done", Attempts: 2, Turns: 9},
				{ID: 2, Text: "Write one page for each recipe", Check: "python3 count_pages.py", CheckFrom: "model", Status: "settled", Attempts: 4, Turns: 30, LastCheck: "exit 1\nAssertionError: 11 pages, but there are 12 recipes"},
				{ID: 3, Text: "Describe the site in README.md", CheckFrom: "none", Status: "done", Attempts: 1, Turns: 2},
				{ID: 4, Text: "Draw a logo", Check: "test -s logo.svg", CheckFrom: "file", Status: "settled", Empty: true, Attempts: 3, Turns: 20, LastCheck: "exit 1"},
			}},
			FakeWorking: {Exists: true, Goal: "A command that counts words in text files\n\nPlain Python, no packages.", Status: "running", Model: model, Created: ago(38), Turns: 14, Alive: true, Now: "the model is writing", Rescues: 4, Steps: []Step{
				{ID: 1, Text: "Write wc.py that prints the number of words of the file it is given", Check: "python3 wc.py sample.txt | grep -qx 9", CheckFrom: "user", Status: "done", Attempts: 2, Turns: 6},
				{ID: 2, Text: "Accept several files and print a total", Check: "python3 test_total.py", CheckFrom: "user", Status: "active", Attempts: 2, Turns: 8, LastCheck: "exit 1\nTraceback (most recent call last):\n  File \"test_total.py\", line 7, in <module>\nAssertionError: expected 'total 18', got ''"},
				{ID: 3, Text: "Print a clear message for a file that does not exist", Check: "python3 wc.py nothing.txt 2>&1 | grep -qi 'does not exist'", CheckFrom: "user", Status: "todo"},
				{ID: 4, Text: "Write README.md", Status: "todo"},
			}},
		},
		Reports: map[string]string{
			FakeDone: "done: 2/2 steps, 5 turns, model " + model + "\n  [x] 1. Write hello.py that prints Hello  attempts 1, turns 2\n  [x] 2. Also print Bonjour and Hallo  attempts 1, turns 3 (the model wrote this check)\n",
			FakePartly: "finished: 2/4 steps, 61 turns, model " + model + "\n  [x] 1. Write index.html with a list of all recipes  attempts 2, turns 9 (the model wrote this check)\n" +
				"  [~] 2. Write one page for each recipe  attempts 4, turns 30 (the model wrote this check)\n        last check: exit 1 AssertionError: 11 pages, but there are 12 recipes\n" +
				"  [x] 3. Describe the site in README.md  attempts 1, turns 2 (no check: only the model's word)\n  [!] 4. Draw a logo  attempts 3, turns 20 (checked only that the file or folder is there, or gone)\n" +
				"  [!] = given up: the model produced nothing for it\n  [~] = worked on and finished, but the check does not pass (1): the model's best version was kept\n" +
				"  existing files changed: notes.txt (as they were: .untildone/original/files)\n  the harness stepped in: 6 fresh conversations; 2 repeats refused; 1 worker restarts\n",
		},
		EventLog: map[string][]Event{
			FakeWorking: {
				{Time: ago(38), Kind: "worker_start", Text: "The worker starts with the model " + model + "."},
				{Time: ago(37), Kind: "action", Step: 1, Text: "The model wrote wc.py."},
				{Time: ago(37), Kind: "check", Step: 1, Text: "The check of step 1 does not pass yet: NameError: name 'sys' is not defined", Bad: true},
				{Time: ago(35), Kind: "repeat_refused", Step: 1, Text: "The model wanted to do the same thing again; it was told to try something else.", Rescue: true},
				{Time: ago(33), Kind: "step_done", Step: 1, Text: "Step 1 is done: its check passes."},
				{Time: ago(20), Kind: "server_error", Step: 2, Text: "The model server had a problem; waiting for it.", Rescue: true, Bad: true},
				{Time: ago(12), Kind: "worker_restart", Text: "The worker had stopped and was started again; nothing is lost.", Rescue: true},
				{Time: ago(3), Kind: "attempt_over", Step: 2, Text: "No progress, so the model starts step 2 again with a fresh mind.", Rescue: true},
				{Time: ago(1), Kind: "check", Step: 2, Text: "The check of step 2 does not pass yet: expected 'total 18', got ''", Bad: true},
			},
			FakeDone: {
				{Time: ago(95), Kind: "worker_start", Text: "The worker starts with the model " + model + "."},
				{Time: ago(94), Kind: "step_done", Step: 1, Text: "Step 1 is done: its check passes."},
				{Time: ago(88), Kind: "end", Text: "The work is over: every check passes."},
			},
		},
		Talk: map[string][]Exchange{
			FakeWorking: {
				{Time: ago(37), New: []Message{{"system", "You are a worker that completes a task by acting. Each reply is ONE JSON object."}, {"user", "TASK: A command that counts words in text files\n\nSTEP 1: Write wc.py"}},
					Reply: `{"thought":"The script is missing.","tool":"write_file","path":"wc.py"}`},
				{Time: ago(36), New: []Message{{"user", "Write the complete content of wc.py."}},
					Thinking: "The words are separated by white space, so split() is enough.", Reply: "```python\nimport sys\nprint(len(open(sys.argv[1]).read().split()))\n```"},
				{Time: ago(3), New: []Message{{"user", "The check failed:\nAssertionError: expected 'total 18', got ''"}},
					Reply: `{"thought":"I must add I must add I must add I must add`, Cut: "it repeated itself"},
			},
		},
	}
	for dir, list := range f.EventLog {
		for i := range list {
			list[i].Raw = `{"event":"` + list[i].Kind + `","dir":"` + filepath.Base(dir) + `"}`
		}
	}
	return f
}
