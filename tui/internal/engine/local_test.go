package engine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// local is an engine in an empty home folder that counts everything at once.
func local(t testing.TB) *Local {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("TMPDIR", t.TempDir())
	t.Setenv("UNTILDONE_QUEUE", filepath.Join(home, "q", "queue.json"))
	t.Setenv("UNTILDONE_URL", "")
	t.Setenv("UNTILDONE_MODEL", "")
	l := NewLocal("", nil)
	l.patience = time.Hour
	return l
}

func write(t testing.TB, path, text string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// sample copies a record of the real engine into a project folder.
func sample(t testing.TB, name string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), name)
	if err := os.CopyFS(filepath.Join(dir, ".untildone"), os.DirFS(filepath.Join("testdata", name, "record"))); err != nil {
		t.Fatal(err)
	}
	return dir
}

var samples = []string{"crashes", "protected", "restored", "stopped"}

// steppedIn adds up what a report says after "the harness stepped in:".
func steppedIn(t testing.TB, report string) int {
	t.Helper()
	_, saves, _ := strings.Cut(report, "the harness stepped in: ")
	n := 0
	for _, part := range strings.Split(strings.TrimSpace(saves), "; ") {
		if one, err := strconv.Atoi(strings.Fields(part + " .")[0]); err == nil {
			n += one
		}
	}
	return n
}

// The steps that the harness adds say what is wrong now. When they are done that is not so any more.
func TestAStepOfTheHarnessIsNamedForThePerson(t *testing.T) {
	l, dir := local(t), t.TempDir()
	write(t, filepath.Join(dir, ".untildone/state.json"), `{"goal":"g","status":"done","steps":[{"id":1,"text":"mine","check":"x","status":"done"},
		{"id":2,"text":"The example comes out right, but these rules of the task do not hold yet:\n- a","check":"bash rule-1.sh && bash rule-2.sh","check_from":"model","suspected":true,"status":"done"},
		{"id":3,"text":"The program of step 1 waits for its standard input","check":"x","check_from":"model","waits":true,"status":"done"}]}`)
	p, err := l.Project(dir)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{"mine", "Repair the program for cases that the model thought up: rule-1.sh, rule-2.sh", "Repair the program that waited for somebody to type something"} {
		if p.Steps[i].Text != want {
			t.Errorf("%q, want %q", p.Steps[i].Text, want)
		}
	}
}

func TestRealRecords(t *testing.T) {
	for _, name := range samples {
		l, dir := local(t), sample(t, name)
		p, err := l.Project(dir)
		if err != nil {
			t.Fatal(err)
		}
		report := l.Report(dir)
		if want := steppedIn(t, report); want == 0 || p.Rescues != want {
			t.Errorf("%s: %d rescues, the report says %d", name, p.Rescues, want)
		}
		if !strings.Contains(report, fmt.Sprintf("/%d steps, %d turns, model %s", len(p.Steps), p.Turns, p.Model)) {
			t.Errorf("%s: %+v does not fit to %s", name, p, report)
		}
		for _, s := range p.Steps {
			mark := map[string]string{"done": "x", "settled": "~", "todo": " ", "active": " "}[s.Status]
			first, _, _ := strings.Cut(s.Text, "\n")
			if !strings.Contains(report, fmt.Sprintf("[%s] %d. %.90s", mark, s.ID, first)) {
				t.Errorf("%s: step %d is not in the report as %q", name, s.ID, mark)
			}
		}
		if p.Alive || p.Now != "" || p.Created.Year() < 2026 || p.Goal == "" {
			t.Errorf("%s: %+v", name, p)
		}
		if status := map[string]string{"restored": "done", "stopped": "interrupted"}[name]; status != "" && p.Status != status {
			t.Errorf("%s: %s", name, p.Status)
		}
		if p.Ended.IsZero() != (p.Status == "interrupted") {
			t.Errorf("%s: %s, ended %v", name, p.Status, p.Ended)
		}
		events, next, err := l.Events(dir, 0)
		info, _ := os.Stat(under(dir, "journal.jsonl"))
		if err != nil || next != info.Size() || len(events) < 40 {
			t.Fatal(name, len(events), next, err)
		}
		marked := 0
		for _, e := range events {
			if e.Rescue {
				marked++
			}
			if e.Kind == "" || e.Text == "" || e.Time.IsZero() || strings.ContainsAny(e.Text, "\n\x1b{") {
				t.Errorf("%s: %+v", name, e)
			}
			if testing.Verbose() {
				t.Logf("%-22s %v %v %s", e.Kind, e.Rescue, e.Bad, e.Text)
			}
		}
		if marked == 0 || marked > p.Rescues {
			t.Errorf("%s: %d events are marked, %d counted", name, marked, p.Rescues)
		}
		talk, _, err := l.Exchanges(dir, 0)
		if err != nil || len(talk) < 5 {
			t.Fatal(name, len(talk), err)
		}
		cuts := 0
		for _, e := range talk {
			if e.Cut != "" {
				cuts++
			}
			if e.Time.IsZero() || e.Reply == "" && e.Cut == "" {
				t.Errorf("%s: %+v", name, e)
			}
		}
		if cuts == 0 || talk[0].New[0].Role != "system" || talk[0].New[0].Content == "" {
			t.Errorf("%s: %d cuts, %+v", name, cuts, talk[0].New)
		}
	}
}

func TestSentences(t *testing.T) {
	for _, c := range []struct {
		row, want   string
		rescue, bad bool
	}{
		{`{"event":"worker_start","model":"/models/qwen3-1.7b-q4_K_M.gguf"}`, "The work starts with the model qwen3-1.7b-q4_K_M.", false, false},
		{`{"event":"worker_restart","why":"exit -9","n":3}`, "The work stopped unexpectedly (it was killed) and is started again; nothing is lost.", true, false},
		{`{"event":"worker_restart","why":"exit 1","n":3}`, "The work stopped unexpectedly (it ended with an error) and is started again; nothing is lost.", true, false},
		{`{"event":"worker_restart","why":"no sign of life (last: tool)"}`, "The work stopped unexpectedly (it gave no sign of life) and is started again; nothing is lost.", true, false},
		{`{"event":"server_start","again":false}`, "The model server is started.", false, false},
		{`{"event":"server_start","again":true}`, "The model server is started again.", true, false},
		{`{"event":"server_error","n":1,"error":"the stream ended early"}`, "The model server has a problem (the stream ended early); waiting for it.", true, true},
		{`{"event":"server_error","error":"HTTP 503: {\"error\":{\"message\":\"Loading model\",\"code\":503}}"}`, "The model server has a problem (Loading model, HTTP 503); waiting for it.", true, true},
		{`{"event":"server_error","error":"ConnectionRefusedError(111, 'Connection refused')"}`, "The model server has a problem (Connection refused); waiting for it.", true, true},
		{`{"event":"no_first_token","next_wait_s":80.0}`, "The model did not begin to answer; asking again, and waiting up to 80 seconds.", true, true},
		{`{"event":"request_given_up","n":8}`, "The server fails on this request every time, so another one is tried.", false, true},
		{`{"event":"no_room","error":"[Errno 11] full","wait_s":4}`, "The machine cannot start another program now ([Errno 11] full); trying again in 4 seconds.", false, true},
		{`{"event":"gave_up","why":"9 crashes in a row without one turn"}`, "The work cannot go on here (9 crashes in a row without one turn). See worker.log.", false, true},
		{`{"event":"interrupted"}`, "The work was stopped. Nothing is lost: it can go on later.", false, false},
		{`{"event":"end","status":"done"}`, "The work is over: every step is done.", false, false},
		{`{"event":"end","status":"finished"}`, "The work is over, but some checks do not pass.", false, true},
		{`{"event":"end","status":"incomplete"}`, "The time is up; the task is not finished yet.", false, true},
		{`{"event":"end","status":"odd"}`, "The work is over: odd.", false, false},
		{`{"event":"plan","steps":["Write a.py","Write b.py"],"fallback":false}`, "The model planned 2 steps: Write a.py, Write b.py.", false, false},
		{`{"event":"plan","steps":[],"fallback":true}`, "The model could not make a plan, so the whole task is one step.", false, false},
		{`{"event":"no_work","step":2,"files":["a.in"],"held_by":1}`, "Step 2 has nothing to do: a.in is what step 1 is checked against.", false, false},
		{`{"event":"no_work","step":2,"files":["a.in","a.out"],"held_by":1}`, "Step 2 has nothing to do: a.in, a.out are what step 1 is checked against.", false, false},
		{`{"event":"input_file","path":"data.csv"}`, "data.csv is only read in this task, so it gets no step.", false, false},
		{`{"event":"check_proposed","step":4,"check":"grep -q a b","rejected":""}`, "The model proposed a check for step 4: grep -q a b", false, false},
		{`{"event":"check_proposed","step":4,"check":"true","rejected":"it already passes, before any work"}`, "The model proposed a check for step 4: true — not usable: it already passes, before any work", false, false},
		{`{"event":"proposal_undone","check":"x > stats.txt","files":["stats.txt"],"lost":[],"kept_in":"/x"}`, "Trying a proposed check had changed files (stats.txt). They are as before again.", false, false},
		{`{"event":"proposal_undone","check":"rm -r dist","files":[],"lost":["dist"],"kept_in":"/x"}`, "Trying a proposed check changed files that could not be put back: dist.", false, true},
		{`{"event":"straight_to_file","step":4,"attempt":1,"turn":1,"path":"a.py"}`, "Step 4 makes one file, so the model is asked for a.py at once.", false, false},
		{`{"event":"mend_line","step":1,"attempt":1,"turn":2,"path":"a.blood","line":7,"says":"x","asked":1,"came":true}`, "The program could not be read at line 7 of a.blood, so the model was asked for that line alone.", false, false},
		{`{"event":"mend_line","step":1,"attempt":1,"turn":2,"path":"a.blood","line":7,"says":"x","asked":3,"came":false}`, "The program could not be read at line 7 of a.blood. The model was asked for that line alone, and no repair came.", false, false},
		{`{"event":"as_told","step":1,"path":"a.blood","line":3,"what":"` + "`let` for `let mut` (2)" + `"}`, "The compiler said exactly how line 3 of a.blood is written. That was done without asking the model: `let` for `let mut` (2).", false, false},
		{`{"event":"spared","step":1,"attempt":1,"turn":4,"from":3,"to":9}`, "The language got from line 3 to line 9. This turn is not taken from the try.", false, false},
		{`{"event":"spared","step":1,"attempt":1,"turn":4,"from":3,"to":0}`, "The language now reads the whole file. This turn is not taken from the try.", false, false},
		{`{"event":"other_language","step":1,"path":"a.py"}`, "The model wanted to write a.py, a program in another language. Programs are written in Blood here: refused.", false, false},
		{`{"event":"attempt","step":4,"n":3}`, "Step 4: try 3 begins.", false, false},
		{`{"event":"attempt_over","step":3,"n":17,"why":"4 turns without any new result"}`, "Step 3: try 17 did not succeed (4 turns without any new result). The next one starts with a fresh mind.", true, false},
		{`{"event":"interrupted_attempt","step":4,"n":2}`, "Step 4: try 2 was cut off in the middle.", false, false},
		{`{"event":"turn","tool":"write_file","call":"write_file a.py","ok":true,"changed":true,"check":true,"cut":""}`, "The model wrote a.py. The check passes.", false, false},
		{`{"event":"turn","tool":"write_file","call":"write_file a.py","ok":true,"changed":true,"check":false,"cut":"stall"}`, "The model wrote a.py. Its reply was cut off: it went silent. The check does not pass yet.", true, true},
		{`{"event":"turn","tool":"read_file","call":"read_file a.py","ok":false,"check":null,"cut":""}`, "The model tried to read a.py, which failed.", false, true},
		{`{"event":"turn","tool":"run","call":"run ls -la","ok":true,"check":null,"cut":""}`, "The model ran: ls -la.", false, false},
		{`{"event":"turn","tool":"run","call":"run false","ok":false,"check":null,"cut":""}`, "The model ran: false (failed).", false, true},
		{`{"event":"turn","tool":"done","call":"done","ok":true,"check":null}`, "The model says that the step is finished.", false, false},
		{`{"event":"turn","tool":"browse","call":"browse the web","ok":true}`, "The model did: browse the web.", false, false},
		{`{"event":"no_action","problem":"the reply was not an action","cut":""}`, "The reply of the model was of no use (the reply was not an action). It is asked again.", true, false},
		{`{"event":"no_action","problem":"repetition","cut":"repetition"}`, "The reply of the model was of no use (it repeated itself). It is asked again.", true, false},
		{`{"event":"repeat_refused","step":3,"call":"run ls","strikes":1}`, "The model wanted to do the same thing again (run ls) and was told to do something else.", true, false},
		{`{"event":"compact","step":1,"before":9000,"after":3000}`, "The conversation got long and was shortened to the facts.", true, false},
		{`{"event":"overflow","error":"x"}`, "The question was too long for the model and was shortened.", false, false},
		{`{"event":"diagnosis","step":3,"text":"Line 2 lacks a colon.","cut":""}`, "What is wrong, says the model: Line 2 lacks a colon.", false, false},
		{`{"event":"diagnosis","step":3,"text":"","cut":""}`, "The model was asked what is wrong, but had no answer.", false, false},
		{`{"event":"version","step":1,"n":"line","path":"a.md","check":false}`, "Another version of a.md was tried: the check does not pass yet.", true, false},
		{`{"event":"beside_the_check","step":2,"path":"a.py","missing":["b.txt"]}`, "The model wrote a.py, which the check of step 2 does not read: no other version of it was tried.", false, false},
		{`{"event":"copied_part_left_out","path":"a.py","check":false,"kept":true}`, "The model had copied other files into a.py; that part was left out.", false, false},
		{`{"event":"copied_part_left_out","path":"a.py","check":false,"kept":false}`, "The model had copied other files into a.py; without that part it was no better.", false, false},
		{`{"event":"farther","step":3,"score":[2,0,0]}`, "Step 3 got farther than before.", false, false},
		{`{"event":"broke","step":2,"broken":[1,3]}`, "This change broke finished work (step 1, 3). The model has to repair it.", false, true},
		{`{"event":"finished_work_restored","step":3,"files":["a","b","c","d","e","f"]}`, "Step 3 had damaged finished work, so that was put back (a, b, c, d and 2 more).", true, false},
		{`{"event":"protected_restored","files":["test_a.py"]}`, "The model changed what belongs to a check (test_a.py). It was put back.", true, false},
		{`{"event":"server_fails","n":9,"wait_s":30,"error":"HTTP 500: {\"error\": \"Compute error\"}"}`, "The model server answers, but fails every request (Compute error, HTTP 500); the next try is in 30 seconds.", true, true},
		{`{"event":"server_works"}`, "The model server works again.", false, false},
		{`{"event":"put_back","step":2,"files":["a.md"],"kept_in":"/x"}`, "Step 2 had to move files, but the model replaced or deleted them (a.md). They were put back.", false, false},
		{`{"event":"content_may_change","step":2,"files":["a.md"]}`, "Step 2 may change what is in the files that it moves (a.md): its check asks for that.", false, false},
		{`{"event":"copies_restored","files":2}`, "A command had changed the copies that untildone keeps for itself. They were put back.", false, false},
		{`{"event":"copies_not_restored","error":"no space left on device"}`, "The copies that untildone keeps for itself were damaged and could not be put back (no space left on device).", false, true},
		{`{"event":"no_second_copy","error":"no space left on device"}`, "There is no second copy of the protected files (no space left on device). The work goes on.", false, true},
		{`{"event":"back_to_best","step":3,"files":[]}`, "Step 3 goes back to its best version so far.", false, false},
		{`{"event":"start_clean","step":3,"files":["a"],"kept_in":"/x"}`, "Step 3 begins again with the files as they were. The later ones are kept in .untildone/set-aside.", false, false},
		{`{"event":"step_done","step":4,"how":"check"}`, "Step 4 is done: its check passes.", false, false},
		{`{"event":"step_done","step":4,"how":"already passing"}`, "Step 4 is done: its check passed without any work.", false, false},
		{`{"event":"step_done","step":4,"how":"model's word"}`, "Step 4 is done, but only the model says so: it has no check.", false, false},
		{`{"event":"settled","step":3,"why":"37 turns","empty":false}`, "Step 3 stays as it is: its check does not pass, the best version was kept (37 turns).", false, true},
		{`{"event":"settled","step":3,"why":"37 turns","empty":true}`, "Step 3 is given up: the model made nothing for it (37 turns).", false, true},
		{`{"event":"weak_check","step":2,"why":["it also passes when a.txt is empty"]}`, "Step 2: its check is weak, a wrong result could pass it too (it also passes when a.txt is empty).", false, true},
		{`{"event":"from_before","step":2,"without":["out/a.txt"],"died":"FileExistsError: out","once":true}`, "Step 2 is right only once: the second time the program dies (FileExistsError: out).", false, false},
		{`{"event":"from_before","step":2,"without":["one.out"],"died":"NameError: name 'x' is not defined"}`, "The check of step 2 passed only because of files that an earlier run of the program had left (one.out). Now the program dies (NameError: name 'x' is not defined).", false, false},
		{`{"event":"regressed","step":2}`, "Step 2 was done, but its check does not pass any more. It is open again.", true, true},
		{`{"event":"contradiction","why":"checks contradict each other"}`, "Needs a look: checks contradict each other.", false, true},
		{`{"event":"harness_error","step":1,"error":"Traceback\n  File x\nIsADirectoryError: a"}`, "A mistake inside untildone (IsADirectoryError: a). It costs one try; the work goes on.", false, true},
		{`{"event":"reply_reused","chars":120}`, "A reply from before the interruption is used.", false, false},
		{`{"event":"reply_continued","chars":1603}`, "The model goes on with a reply that had been cut off.", false, false},

		{`{"event":"model_swapped","t":5,"to":"big","tries":2,"list":[1,2],"nothing":""}`, "Model swapped: list [1,2], to big, tries 2", false, false},
		{`{"event":"disk_error"}`, "Disk error", false, true},
		{`{"t":5}`, "An entry without a name", false, false},
		{`{"event":["a"],"step":"x","t":"y"}`, "An entry without a name: step x", false, false},
		{`{"event":"turn"`, "An entry that cannot be read; probably the program was stopped while it wrote.", false, false},
		{`{"event":"attempt_over","step":3,"n":1,"why":"\u001b[31mred\u001b[0m\nand\u0007 \u202emore"}`, "Step 3: try 1 did not succeed (red and more). The next one starts with a fresh mind.", true, false},
	} {
		e := eventOf([]byte(c.row))
		if e.Text != c.want || e.Rescue != c.rescue || e.Bad != c.bad {
			t.Errorf("%s\n got %q %v %v\nwant %q %v %v", c.row, e.Text, e.Rescue, e.Bad, c.want, c.rescue, c.bad)
		}
	}
}

// The program may have learned to write something new into the journal.
func TestEveryKindOfTheEngineHasASentence(t *testing.T) {
	files, _ := filepath.Glob("../../../internal/*/*.go")
	kinds := 0
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		data, _ := os.ReadFile(file)
		for _, m := range regexp.MustCompile(`\.[lL]og\("(\w+)"`).FindAllSubmatch(data, -1) {
			kinds++
			known, _ := sentence(row{"event": string(m[1])})
			if other, _ := unknown(row{"event": string(m[1])}); known == other {
				t.Errorf("%s writes %q, for which there is no sentence", file, m[1])
			}
		}
	}
	if kinds < 30 {
		t.Errorf("only %d places found", kinds)
	}
}

func TestQueueFile(t *testing.T) {
	l := local(t)
	if list, err := l.Tasks(); len(list) != 0 || err != nil {
		t.Fatal(list, err)
	}
	for _, text := range []string{"", "[", `{"id":1}`, "null", "\xff\xfe", `[{"id":1,"task":"x"`} {
		write(t, l.queue, text)
		_, err := l.Tasks()
		if (err == nil) != (text == "null") {
			t.Errorf("%q: %v", text, err)
		}
	}
	dir := t.TempDir()
	file := write(t, filepath.Join(dir, "TASK.md"), "\n# Make   a \x1b[31mpage\n\n## Steps\n- [ ] Write a.html\n")
	write(t, l.queue, `[{"id":1,"task":"`+file+`","dir":"`+dir+`","status":"waiting","rounds":2,"first":true},
		7, null, {"id":"two","task":["x"],"dir":3,"status":{},"rounds":"many"},
		{"id":3,"task":"/gone/TASK.md","dir":"/gone","status":"finished","result":"done, every check passed"},
		{"id":4,"task":"do this\nand that","dir":"/gone","status":"running"},
		{"id":5,"task":"y","dir":"/gone","status":"paused"}]`)
	list, err := l.Tasks()
	if err != nil || len(list) != 5 {
		t.Fatal(len(list), err)
	}
	if a := list[0]; a.Goal != "Make a page" || a.Rounds != 2 || !a.First || a.Status != Waiting {
		t.Errorf("%+v", a)
	}
	if b := list[1]; b.Goal != "(no description)" && b.Goal != "." || b.Status != Waiting {
		t.Errorf("%+v", b)
	}
	if c := list[2]; c.Goal != "TASK.md" || c.Status != Finished || c.Result != "done, every check passed" {
		t.Errorf("%+v", c)
	}
	if d := list[3]; d.Goal != "do this" || d.Status != Waiting {
		t.Errorf("a running task without a runner waits: %+v", d)
	}
	if e := list[4]; e.Status != "paused" {
		t.Errorf("%+v", e)
	}
	write(t, file, "# Another page\n")
	if list, _ = l.Tasks(); list[0].Goal != "Another page" {
		t.Error("a changed TASK.md was not read again")
	}
}

func queueOf(t *testing.T, l *Local, rows ...map[string]any) {
	t.Helper()
	data, _ := json.Marshal(rows)
	write(t, l.queue, string(data))
}

func TestARecordBelongsToOneTask(t *testing.T) {
	l, dir := local(t), t.TempDir()
	a := write(t, filepath.Join(dir, "TASK.md"), "# First\n\n## Steps\n- [ ] Write a\n  check: `test -s a`\n")
	b := write(t, filepath.Join(dir, "TASK-2.md"), "# Second\n\n## Steps\n- [ ] Write b\n")
	state := func(goal, status, step string) {
		write(t, under(dir, "state.json"), `{"goal":"`+goal+`","status":"`+status+`","created":1.5e9,"steps":[{"id":1,"text":"`+step+`"}]}`)
	}
	shown := func() string {
		list, err := l.Tasks()
		if err != nil {
			t.Fatal(err)
		}
		out := ""
		for _, task := range list {
			out += task.Project.Goal + "|"
		}
		return out
	}
	rows := func(first, second string) {
		queueOf(t, l, map[string]any{"id": 1, "task": a, "dir": dir, "status": first}, map[string]any{"id": 2, "task": b, "dir": dir, "status": second})
	}
	state("First", "done", "Write a")
	if rows("finished", "waiting"); shown() != "First||" {
		t.Error("the waiting task shows the steps of the other one:", shown())
	}
	if rows("finished", "running"); shown() != "First||" {
		t.Error("the second has not begun yet:", shown())
	}
	state("Second", "running", "Write b")
	if shown() != "|Second|" {
		t.Error(shown())
	}
	state("First", "done", "Write another a")
	queueOf(t, l, map[string]any{"id": 1, "task": a, "dir": dir, "status": "finished", "record": 1.5e9}, map[string]any{"id": 2, "task": b, "dir": dir, "status": "waiting"})
	if shown() != "First||" {
		t.Error("TASK.md was edited afterwards, but only this task has worked here:", shown())
	}
	// Found by an audit: a later task of this folder was removed from the list, and the failed one showed its SUCCESS.
	state("Second", "done", "Write b")
	for _, record := range []float64{0, 1.4e9} {
		if queueOf(t, l, map[string]any{"id": 1, "task": a, "dir": dir, "status": "finished", "record": record}); shown() != "|" {
			t.Error("the record of a task that was removed is shown as that of another one:", shown())
		}
	}
	state("First", "done", "Write another a")
	queueOf(t, l, map[string]any{"id": 1, "task": a, "dir": dir, "status": "finished", "record": 1.5e9})
	_ = os.Remove(a)
	list, _ := l.Tasks()
	if list[0].Goal != "First" {
		t.Error("the file is gone, the record knows the goal:", list[0].Goal)
	}
}

func TestManyRecordsAreReadInPortions(t *testing.T) {
	l := local(t)
	var rows []map[string]any
	const none, damaged, all = 100, 110, 160 // without a record, with a damaged one, with a good one
	for i := range all {
		dir := filepath.Join(l.home, fmt.Sprint(i))
		status := "finished"
		if i == all-1 {
			status = "running"
		}
		rows = append(rows, map[string]any{"id": i, "task": "x", "dir": dir, "status": status})
		switch {
		case i >= damaged:
			write(t, under(dir, "state.json"), `{"goal":"x","status":"done"}`)
		case i >= none:
			write(t, under(dir, "state.json"), `{"goal`)
		}
	}
	queueOf(t, l, rows...)
	l.patience = 0
	last := all
	for call := 1; last > 0; call++ {
		list, err := l.Tasks()
		if err != nil || len(list) != all {
			t.Fatal(len(list), err)
		}
		if call == 1 && list[all-1].Unread {
			t.Error("the running task must come first")
		}
		unread := 0
		for i, task := range list {
			if task.Unread {
				unread++
			}
			if task.Project.Exists != (!task.Unread && i >= none) {
				t.Fatalf("call %d, task %d: unread %v, %+v", call, i, task.Unread, task.Project)
			}
		}
		if unread >= last {
			t.Fatalf("call %d made no progress: %d unread", call, unread)
		}
		if last = unread; call == 1 && unread == 0 {
			t.Error("the first call must not read everything")
		}
	}
	for range 3 {
		list, _ := l.Tasks()
		if slices.ContainsFunc(list, func(t Task) bool { return t.Unread }) {
			t.Fatal("unread again")
		}
	}
	write(t, under(filepath.Join(l.home, "0"), "state.json"), `{"goal":"x"}`)
	if list, _ := l.Tasks(); !list[0].Project.Exists {
		t.Error("a record that was made later is not seen")
	}
}

func TestDamagedRecords(t *testing.T) {
	l, dir := local(t), t.TempDir()
	if p, err := l.Project(dir); p.Exists || err != nil {
		t.Fatal(p, err)
	}
	path := under(dir, "state.json")
	for _, text := range []string{"", "{", "[]", "null", "7", `{"goal": "x"`, "\x00\x00\x00", strings.Repeat("[", 100000)} {
		write(t, path, text)
		if p, err := l.Project(dir); err == nil || !p.Exists {
			t.Errorf("%.20q: %+v %v", text, p, err)
		}
		if _, err := l.Project(dir); err == nil {
			t.Errorf("%.20q: the error is forgotten the second time", text)
		}
	}
	write(t, path, `{"goal":7,"status":["running"],"created":"now","ended":1e300,"turns":-1e300,"model":null,"steps":[1,{"id":"x","text":{},"status":3,"empty":1,"turns":1.5},"y"]}`)
	p, err := l.Project(dir)
	if err != nil || len(p.Steps) != 1 || p.Steps[0].ID != 1 || p.Steps[0].Status != "todo" || !p.Ended.IsZero() || !p.Created.IsZero() {
		t.Errorf("%+v %v", p, err)
	}
	write(t, path, "{\"goal\":\"a\xffb\",\"steps\":{}}")
	if p, err = l.Project(dir); err != nil || p.Goal != "a\uFFFDb" {
		t.Errorf("%+v %v", p, err)
	}

	write(t, path, `{"goal":"x","status":"done"}`)
	for _, name := range []string{"journal.jsonl", "transcript.jsonl", "report.txt", "heartbeat.json", "lock"} {
		_ = os.RemoveAll(under(dir, name))
		if err := syscall.Mkfifo(under(dir, name), 0o644); err != nil { // reading it would never end
			t.Fatal(err)
		}
	}
	done := make(chan bool)
	go func() {
		_, _ = l.Project(dir)
		_ = l.Report(dir)
		if _, _, err := l.Events(dir, 0); err == nil {
			t.Error("a pipe is no journal")
		}
		_, _, _ = l.Exchanges(dir, 0)
		done <- true
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("waits for a pipe")
	}
}

func TestNoPermission(t *testing.T) {
	closed := write(t, filepath.Join(t.TempDir(), "closed"), "x")
	_ = os.Chmod(closed, 0)
	if _, err := os.ReadFile(closed); err == nil {
		// root may read everything; the build machines run this as another user
		if problem("/x", &os.PathError{Op: "open", Path: "/x", Err: syscall.EACCES}).Error() != "no permission for /x" {
			t.Error("not said in plain words")
		}
		t.Skip("root has every permission")
	}
	l, dir := local(t), sample(t, "restored")
	for _, path := range []string{under(dir, "state.json"), under(dir, "journal.jsonl"), under(dir, "transcript.jsonl"), under(dir, "")} {
		if err := os.Chmod(path, 0); err != nil {
			t.Fatal(err)
		}
		_, a := l.Project(dir)
		_, _, b := l.Events(dir, 0)
		_, _, c := l.Exchanges(dir, 0)
		if err := fmt.Sprint(a, b, c); !strings.Contains(err, "no permission for") {
			t.Error(path, err)
		}
		_ = os.Chmod(path, 0o755)
	}
}

func TestLife(t *testing.T) {
	l, dir := local(t), t.TempDir()
	write(t, under(dir, "state.json"), `{"goal":"x","status":"running","config":{"server_cmd":"serve"}}`)
	beat := func(due time.Duration, note string) {
		write(t, under(dir, "heartbeat.json"), fmt.Sprintf(`{"due":%d.5,"note":%q}`, time.Now().Add(due).Unix(), note))
	}
	now := func() string {
		p, err := l.Project(dir)
		if err != nil || p.Alive != (p.Now != "") || p.Alive != (p.Status == "running") {
			t.Fatalf("%+v %v", p, err)
		}
		return p.Now
	}
	beat(time.Minute, "model")
	if now() != "waiting for the model's answer" {
		t.Error("an engine without a lock file is believed by its heartbeat:", now())
	}
	beat(-time.Hour, "model")
	if now() != "" {
		t.Error(now())
	}
	lock, err := os.Create(under(dir, "lock"))
	if err != nil {
		t.Fatal(err)
	}
	beat(time.Minute, "model")
	if now() != "" {
		t.Error("nobody holds the lock, so nobody works here:", now())
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	for note, want := range map[string]string{"model": "waiting for the model's answer", "tool": "running a command or a check", "wait": "waiting for the model server",
		"sick": "restarting the model server", "failing": "restarting the model server", "start": "starting", "": "working", "a new\nnote": "a new note"} {
		if beat(time.Minute, note); now() != want {
			t.Errorf("%q: %q", note, now())
		}
	}
	for _, jump := range []time.Duration{-10 * time.Hour, 10 * time.Hour} {
		if beat(jump, "tool"); now() == "" {
			t.Error("a jump of the clock ends no work", jump)
		}
	}
	write(t, under(dir, "heartbeat.json"), `{"due":`)
	if now() == "" {
		t.Error("the lock is enough")
	}
	_ = lock.Close()
	if now() != "" {
		t.Error("the lock is free again, but it says:", now())
	}
}

func TestReportIsOnlyShownForItsRun(t *testing.T) {
	l, dir := local(t), sample(t, "restored")
	if !strings.Contains(l.Report(dir), "done: 3/3 steps") {
		t.Fatal(l.Report(dir))
	}
	old := time.Now().Add(-time.Hour)
	_ = os.Chtimes(under(dir, "report.txt"), old, old)
	if l.Report(dir) != "" {
		t.Error("the report of an earlier run is shown")
	}
	if l.Report(t.TempDir()) != "" {
		t.Error("a report out of nothing")
	}
}

func journal(n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "{\"t\": %d, \"event\": \"attempt\", \"step\": 1, \"n\": %d}\n", 1700000000+i, i)
	}
	return b.String()
}

func TestEventsFollowTheFile(t *testing.T) {
	l, dir := local(t), t.TempDir()
	path := under(dir, "journal.jsonl")
	expect := func(after int64, count int, want int64) {
		t.Helper()
		list, next, err := l.Events(dir, after)
		if err != nil || len(list) != count || next != want {
			t.Fatalf("after %d: %d events, next %d, %v; want %d, %d", after, len(list), next, err, count, want)
		}
	}
	expect(0, 0, 0)
	expect(77, 0, 0)
	write(t, path, "")
	expect(0, 0, 0)
	text := journal(3)
	size := int64(len(text))
	write(t, path, text[:size-1]) // the last line is not complete
	two := int64(strings.LastIndex(text[:size-1], "\n") + 1)
	expect(0, 2, two)
	expect(two, 0, two)
	expect(two, 0, two)
	write(t, path, text)
	expect(two, 1, size)
	expect(size, 0, size)
	expect(-5, 3, size)
	write(t, path, text[:two])
	expect(size, 2, two) // it shrank
	write(t, path, "xx"+strings.Repeat("y", int(two))+"\n"+journal(4))
	expect(two, 0, 0) // another file: start again
	write(t, path, "\n\n{}\nnot json\n\xff\xfe\n")
	list, _, _ := l.Events(dir, 0)
	if len(list) != 3 || list[1].Kind != "damaged" || list[2].Kind != "damaged" {
		t.Fatalf("%+v", list)
	}
}

func TestLongLines(t *testing.T) {
	l, dir := local(t), t.TempDir()
	path := under(dir, "journal.jsonl")
	giant := `{"t": 1, "event": "worker_restart", "why": "` + strings.Repeat("x", 9<<20)
	write(t, path, journal(2)+giant)
	start := int64(len(journal(2)))
	list, next, err := l.Events(dir, start)
	if len(list) != 0 || next != start || err != nil {
		t.Fatal(len(list), next, err)
	}
	write(t, path, journal(2)+giant+"\"}\n"+journal(3))
	list, next, _ = l.Events(dir, start)
	if len(list) != 1 || !strings.Contains(list[0].Text, "9.0 MB") {
		t.Fatalf("%d %+v", len(list), list)
	}
	if list, _, _ = l.Events(dir, next); len(list) != 3 {
		t.Fatal(len(list))
	}
	write(t, under(dir, "state.json"), `{"goal":"x"}`)
	if p, _ := l.Project(dir); p.Rescues != 0 {
		t.Fatal("an entry that is too long is not counted, and does not stop the counting", p.Rescues)
	}
	write(t, under(dir, "transcript.jsonl"), `{"reply":"`+strings.Repeat("x", 20<<20)+"\"}\n{\"reply\":\"y\"}\n")
	talk, next, err := l.Exchanges(dir, 0)
	if err != nil || len(talk) != 1 || talk[0].Reply != "y" {
		t.Fatal(len(talk), next, err)
	}
}

func TestRescuesAreCountedOnce(t *testing.T) {
	l, dir := local(t), t.TempDir()
	path := under(dir, "journal.jsonl")
	write(t, under(dir, "state.json"), `{"goal":"x"}`)
	count := func() int { p, _ := l.Project(dir); return p.Rescues }
	row := "{\"t\": 1, \"event\": \"worker_restart\", \"why\": \"exit 1\"}\n"
	write(t, path, row+row+row[:20])
	if count() != 2 || count() != 2 {
		t.Fatal(count())
	}
	write(t, path, row+row+row+"{\"event\":\"turn\",\"cut\":\"stall\"}\n{\"t\": 1, \"event\": \"turn\", \"cut\": \"\"}\n{\"t\": 1, \"event\": \"turn\", \"call\": \"\\\"cut\\\": \\\"x\\\"\"}\n")
	if count() != 4 {
		t.Fatal(count())
	}
	write(t, path, row)
	if count() != 1 {
		t.Fatal("the journal began anew:", count())
	}
	_ = os.Remove(path)
	if count() != 0 {
		t.Fatal(count())
	}
	write(t, path, strings.Repeat(row, 30000))
	l.patience = 0
	first := count()
	for range 100 {
		count()
	}
	if first == 0 || first >= 30000 || count() != 30000 {
		t.Fatal("not in small portions:", first, count())
	}
}

func TestTaskFile(t *testing.T) {
	for _, c := range []struct{ text, goal, steps string }{
		{"# Make x\n\nplain\n\n## Steps\n- [ ] one\n  check: `true`\n  more\n2) two\n## Notes\nlater\n", "Make x\n\nplain\n\nNotes\nlater", "one\nmore|two"},
		{"make x\n- a bullet\n- [x] a step\ncheck: true\n", "make x\n- a bullet", "a step"},
		{"# Title\r\n\r\ntext\r\n", "Title\n\ntext", ""},
		{"", "", ""},
		{"## steps\n", "", ""},
	} {
		goal, steps := parseTask(c.text)
		if goal != c.goal || strings.Join(steps, "|") != c.steps {
			t.Errorf("%q\n%q %q", c.text, goal, steps)
		}
	}
}

func TestSettings(t *testing.T) {
	l := local(t)
	if s := l.Settings(); s != (Settings{URL: "http://127.0.0.1:11434/v1", Hours: 1}) {
		t.Fatalf("%+v", s)
	}
	t.Setenv("UNTILDONE_URL", "http://a/v1")
	t.Setenv("UNTILDONE_MODEL", "m")
	if s := l.Settings(); s.URL != "http://a/v1" || s.Model != "m" {
		t.Fatalf("%+v", s)
	}
	want := Settings{URL: "http://localhost:8080/v1", Model: "", Hours: 0.5, ServerCmd: "serve 'a b'"}
	if err := l.Save(Settings{URL: " localhost:8080/v1/ ", Hours: 0.5, ServerCmd: want.ServerCmd}); err != nil {
		t.Fatal(err)
	}
	if s := l.Settings(); s != want {
		t.Fatalf("%+v", s)
	}
	options := []string{"--url=http://user/v1", "--model=old", "--model=mine", "--server-cmd=serve"}
	l.user = func() ([]string, error) { return options, nil }
	if s := l.Settings(); s != want {
		t.Fatalf("%+v", s)
	}
	t.Setenv("UNTILDONE_URL", "")
	t.Setenv("UNTILDONE_MODEL", "")
	mine := Settings{URL: "http://user/v1", Model: "mine", Hours: 1, ServerCmd: "serve"}
	if err := l.Save(mine); err != nil || l.Settings() != mine {
		t.Fatalf("%v %+v", err, l.Settings())
	}
	if got := strings.Join(l.options(), " "); got != "--url=http://user/v1" { // a project may have its own model
		t.Error(got)
	}
	options = []string{"--url=http://new/v1"} // nothing was chosen, so the file goes on counting
	if s := l.Settings(); s.URL != "http://new/v1" || s.Model != "" || s.ServerCmd != "" {
		t.Fatalf("%+v", s)
	}
	options = []string{"--model=mine"}
	if err := l.Save(Settings{URL: "http://other/v1", Hours: 1}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(l.options(), " "); got != "--url=http://other/v1 --model=" { // the first of the server was chosen, against the file
		t.Error(got)
	}
	l.user = nil
	t.Setenv("UNTILDONE_URL", "http://a/v1")
	t.Setenv("UNTILDONE_MODEL", "m")
	info, _ := os.Stat(l.settingsPath())
	if info.Mode().Perm() != 0o600 {
		t.Error(info.Mode())
	}
	for _, s := range []Settings{{URL: "", Hours: 1}, {URL: "ftp://x", Hours: 1}, {URL: "http://", Hours: 1}, {URL: "a", Hours: 0}, {URL: "a", Hours: -1}} {
		if l.Save(s) == nil {
			t.Errorf("%+v was saved", s)
		}
	}
	for _, text := range []string{"", "{", "[]", `{"url":7,"hours":"x","model":[],"server_cmd":1}`, "\xff"} {
		write(t, l.settingsPath(), text)
		if s := l.Settings(); s.URL != "http://a/v1" || s.Hours != 1 || s.Model != "m" {
			t.Errorf("%q: %+v", text, s)
		}
	}
	_ = os.RemoveAll(l.folder)
	write(t, l.folder, "a file")
	if err := l.Save(want); err == nil {
		t.Error("saved nowhere")
	}
}

// big writes a journal of about `size` bytes.
func big(t testing.TB, path string, size int) {
	t.Helper()
	write(t, path, "")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	sampleRows, err := os.ReadFile("testdata/crashes/record/journal.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	block := bytes.Repeat(sampleRows, 1<<20/len(sampleRows)+1)
	for n := 0; n < size; n += len(block) {
		if _, err := file.Write(block); err != nil {
			t.Fatal(err)
		}
	}
}

func TestHugeFilesStaySmallInMemory(t *testing.T) {
	if testing.Short() {
		t.Skip("writes 250 MB")
	}
	l, dir := local(t), sample(t, "crashes")
	l.patience = 15 * time.Millisecond
	big(t, under(dir, "journal.jsonl"), 200<<20)
	line, _ := json.Marshal(map[string]any{"t": 1, "kept": 0, "new": []Message{{"user", strings.Repeat("word ", 4000)}}, "reply": "ok", "cut": ""})
	write(t, under(dir, "transcript.jsonl"), strings.Repeat(string(line)+"\n", 50<<20/len(line)))
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	started := time.Now()
	_, _ = l.Project(dir)
	events, _, _ := l.Events(dir, 0)
	talk, _, _ := l.Exchanges(dir, 0)
	took := time.Since(started)
	runtime.GC()
	runtime.ReadMemStats(&after)
	held := (int64(after.HeapAlloc) - int64(before.HeapAlloc)) >> 20
	t.Logf("%v, %d events, %d exchanges, %d MB held, %d MB used in all", took, len(events), len(talk), held, (after.TotalAlloc-before.TotalAlloc)>>20)
	if held > 25 {
		t.Errorf("%d MB of memory", held)
	}
	if used := (after.TotalAlloc - before.TotalAlloc) >> 20; used > 100 { // unlike the time, the same on a busy machine
		t.Errorf("read too much: %d MB", used)
	}
	if len(events) < 1000 || events[0].Kind != "skipped" || len(talk) < 100 {
		t.Errorf("%d events, %d exchanges", len(events), len(talk))
	}
	runtime.KeepAlive(events)
	runtime.KeepAlive(talk)
}

func TestTheSpacesOfAJournalLineDoNotMatter(t *testing.T) {
	for line, want := range map[string]int{`{"t": 0, "event": "server_start", "again":true}`: 1, `{"t": 0, "event": "server_start", "again": true}`: 1, `{"t": 0, "event": "server_start", "again": false}`: 0} {
		if got := rescuesIn([]byte(line)); got != want {
			t.Errorf("%s: %d rescues, want %d", line, got, want)
		}
	}
}

func TestAStepWithoutWorkSaysWhy(t *testing.T) {
	p := projectOf(row{"steps": []any{map[string]any{"id": 2.0, "status": "done", "no_work": "a.in is what step 1 is checked against"}}})
	if p.Steps[0].NoWork != "a.in is what step 1 is checked against" {
		t.Errorf("%+v", p.Steps)
	}
}

func TestWeakChecksAreRead(t *testing.T) {
	r := row{"steps": []any{map[string]any{"id": 1.0, "status": "done", "weak": []any{"it also passes when a.txt is empty", 5.0}}, map[string]any{"id": 2.0, "weak": "odd"}}}
	p := projectOf(r)
	if len(p.Steps) != 2 || len(p.Steps[0].Weak) != 1 || p.Steps[0].Weak[0] != "it also passes when a.txt is empty" || p.Steps[1].Weak != nil {
		t.Errorf("%+v", p.Steps)
	}
}

// The first line of the report is the verdict. It counts only for the run that wrote it.
func TestTheVerdictOfTheReportIsKept(t *testing.T) {
	l, dir := local(t), t.TempDir()
	state := write(t, under(dir, "state.json"), `{"goal":"x","status":"done","steps":[{"id":1,"status":"done"}]}`)
	read := func() (string, string) {
		p, err := l.Project(dir)
		if err != nil {
			t.Fatal(err)
		}
		return p.Verdict, p.Why
	}
	if word, _ := read(); word != "" {
		t.Error("a verdict out of nothing:", word)
	}
	write(t, under(dir, "report.txt"), "UNPROVEN: everything was made, but nothing tested what step 1 made. Look at it yourself.\ndone: 1/1 steps\n")
	if word, why := read(); word != "UNPROVEN" || why != "everything was made, but nothing tested what step 1 made. Look at it yourself." {
		t.Error(word, why)
	}
	later := time.Now().Add(time.Hour) // another run has ended, and its report is not written yet
	write(t, state, `{"goal":"x","status":"finished","steps":[{"id":1,"status":"settled"}]}`)
	_ = os.Chtimes(state, later, later)
	if word, _ := read(); word != "" {
		t.Error("the verdict of an earlier run is shown:", word)
	}
}

// What a person can prove with their yes, and what stays unproven with it.
func TestWhatAYesDoesNotProve(t *testing.T) {
	const own = "every check passes, but the model thought them up itself."
	for _, c := range []struct {
		state, why string
		beyond     bool
	}{
		{`"only_own_tests":true`, own, false},
		{`"only_own_tests":true,"look_skipped":true`, own, false}, // the checks run once more, and it is looked at then
		{`"unsure":"the rules of the task were not tried"`, "every check passes, but the rules of the task were not tried.", true},
		{`"only_own_tests":true,"unsure":"2 rules of the task were not tried to the end"`, own, true},
		{`"same_always":["a.csv"]`, "your example comes out right, but ...", true},
		{`"empty_breaks":["a.csv"]`, "your example comes out right, but ...", true},
		{`"not_compared":["a.out"]`, "every check passes, but none compares ...", true},
		{`"only_own_tests":true`, "everything was made, but nothing tested what step 1 made.", true},
	} {
		l, dir := local(t), t.TempDir()
		write(t, under(dir, "state.json"), `{"goal":"x","status":"done","steps":[{"id":1,"status":"done"}],`+c.state+`}`)
		write(t, under(dir, "report.txt"), "UNPROVEN: "+c.why+"\n")
		if p, err := l.Project(dir); err != nil || p.Verdict != "UNPROVEN" || p.Beyond != c.beyond {
			t.Errorf("%s: %+v %v", c.state, p, err)
		}
	}
}

// The web search of a talk is on, unless somebody says no: here, in the environment, or in the file of the user.
func TestTheSearchOfAPlan(t *testing.T) {
	t.Setenv("UNTILDONE_SEARCH", "")
	t.Setenv("UNTILDONE_URL", "http://127.0.0.1:9/v1")
	options := []string{}
	l := NewLocal("/bin/echo", func() ([]string, error) { return options, nil })
	l.home, l.folder = t.TempDir(), t.TempDir()
	said := func() string {
		cmd, err := l.Plan("x", filepath.Join(l.home, "p"))
		if err != nil {
			t.Fatal(err)
		}
		for _, arg := range cmd.Args {
			if strings.Contains(arg, "-search") {
				return arg
			}
		}
		return ""
	}
	choose := func(off bool) {
		s := l.Settings()
		s.NoSearch = off
		if err := l.Save(s); err != nil {
			t.Fatal(err)
		}
	}
	if got := said(); got != "" || l.Settings().NoSearch {
		t.Errorf("at first: %q", got)
	}
	choose(true)
	if got := said(); got != "--no-search" {
		t.Errorf("switched off here: %q", got)
	}
	choose(false)
	options = []string{"--search=searxng"}
	if got := said(); got != "" {
		t.Errorf("the engine of the file is left to it: %q", got)
	}
	options = []string{"--no-search"}
	if got := said(); got != "--no-search" {
		t.Errorf("off in the file: %q", got)
	}
	choose(false)
	if got := said(); got != "--search=auto" {
		t.Errorf("switched on here, against the file: %q", got)
	}
}

func TestARunThatCouldNotStartSaysWhy(t *testing.T) {
	if p := projectOf(row{"status": "not started", "why": "no key"}); p.Why != "no key" {
		t.Errorf("%+v", p)
	}
}

func TestALongConversationSaysThatItsBeginningIsNotShown(t *testing.T) {
	l, dir := local(t), sample(t, "crashes")
	line, _ := json.Marshal(map[string]any{"t": 1, "new": []Message{{"user", strings.Repeat("word ", 4000)}}, "reply": "ok"})
	write(t, under(dir, "transcript.jsonl"), strings.Repeat(string(line)+"\n", talkMB/len(line)+10))
	talk, next, err := l.Exchanges(dir, 0)
	if err != nil || len(talk) < 10 || !strings.HasPrefix(talk[0].Left, "Older messages are not shown (") || talk[1].Left != "" {
		t.Fatalf("%d exchanges, the first is %.300v, %v", len(talk), talk[0], err)
	}
	if more, _, _ := l.Exchanges(dir, next); len(more) != 0 {
		t.Errorf("%d more", len(more))
	}
}

// The report says since long which rules had no case that could be run; the activity went on to say that each of them was tried.
func TestARuleThatWasNotTriedIsNotSaidToBeTried(t *testing.T) {
	for line, want := range map[string]string{
		`{"event":"rule_tried","rule":"Sorted by name.","stands":false,"why":"cannot be tried"}`:                              "No case could be run for a rule of the task: Sorted by name.",
		`{"event":"rule_tried","rule":"Sorted by name.","stands":false,"why":"the program is not started"}`:                   "No case could be run for a rule of the task: Sorted by name.",
		`{"event":"rule_tried","rule":"Sorted by name.","stands":false,"why":"not judged"}`:                                   "A rule of the task was not tried to the end: Sorted by name.",
		`{"event":"rule_tried","rule":"a.py line 18: print(\"usage\")","stands":false,"why":"the task does not speak of it"}`: `The task says nothing about this message of the program, so it was not tried: a.py line 18: print("usage").`,
		`{"event":"rule_tried","rule":"Sorted by name.","stands":false,"why":"holds"}`:                                        "A rule of the task was tried: Sorted by name.",
		`{"event":"rules_tried","rules":9,"tried":4,"broken":3,"untried":0,"left":5}`:                                         "Everything passes, so 4 of the 9 rules of the task were tried, each with a case that the model thought up: 3 broken.",
		`{"event":"rules_tried","rules":4,"tried":4,"broken":0,"untried":0,"left":0}`:                                         "Everything passes, so the rules of the task were tried one by one, each with a case that the model thought up: 0 broken.",
		`{"event":"rules_tried","broken":1}`:                                                                                  "Everything passes, so the rules of the task were tried one by one, each with a case that the model thought up: 1 broken.",
	} {
		if got := eventOf([]byte(line)).Text; strings.TrimRight(got, ".") != strings.TrimRight(want, ".") {
			t.Errorf("%s\n got %s\nwant %s", line, got, want)
		}
	}
}
