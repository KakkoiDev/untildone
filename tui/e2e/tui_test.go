package e2e

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/KakkoiDev/untildone/tui/e2e/fakemodel"
)

const long = 3 * time.Minute // for work that the engine does

func (w *World) Screen(size ...int) *Term {
	w.t.Helper()
	o := Options{Env: w.Env, Dir: w.Home}
	if len(size) == 2 {
		o.Width, o.Height = size[0], size[1]
	}
	return Start(w.t, o, binary(w.t, program), "ui")
}

// Quit presses q and looks at what is left of the terminal.
func (p *Term) QuitClean() {
	p.t.Helper()
	p.Press("q")
	if code := p.Exit(patience); code != 0 {
		p.t.Errorf("exit code %d:\n%s", code, p.Picture())
	}
	if err := p.Restored(); err != nil {
		p.t.Error("after q:", err)
	}
}

// Line puts a task with a check in line, from "another terminal".
func (w *World) Line(name string) (dir string) {
	w.t.Helper()
	dir = w.Folder(name)
	write(w.t, filepath.Join(dir, "TASK.md"), task("Greet "+name, "Write hello.txt :: grep -q "+name+" hello.txt"))
	w.Engine("queue", "add", filepath.Join(dir, "TASK.md"))
	return dir
}

func (w *World) busy() bool {
	n, _ := w.Model.Requests()
	return n > 0 && len(w.Runners()) > 0
}

// fill types a new task up to the choice of who writes the steps.
func (p *Term) fill(goal, dir string) {
	p.t.Helper()
	p.Press("n")
	p.See("What do you want", "folder")
	p.Type(goal)
	p.Press("enter", "ctrl+u")
	p.Type(dir)
	p.See(dir)
	p.Press("enter")
}

func (p *Term) openBigJournal() {
	p.t.Helper()
	p.Press("end", "enter") // finished tasks come last, the newest first
	p.See("Steps", "Activity")
	p.Press("tab")
	p.See("part")
}

func TestFirstStart(t *testing.T) {
	t.Parallel()
	w := NewWorld(t)
	p := w.Screen()
	p.See("Tasks", "No tasks yet", "Press n", "Server up", "quit")
	p.Press("s")
	p.See("Nothing waits")
	p.Press("?")
	p.See("help")
	p.Press("esc")
	p.See("No tasks yet")
	p.QuitClean()
	left := w.Processes()
	for end := time.Now().Add(3 * time.Second); len(left) > 0 && time.Now().Before(end); left = w.Processes() {
		time.Sleep(50 * time.Millisecond) // a question for the version that was on its way ends by itself
	}
	if len(left) > 0 {
		t.Errorf("left running: %v", left)
	}
}

func TestFromGoalToResult(t *testing.T) {
	t.Parallel()
	w := NewWorld(t)
	p := w.Screen()
	p.See("No tasks yet")
	p.fill("Write hello.txt and notes.txt that greet the world", "~/first")
	p.Press("enter")
	p.See("2 of 3", "Write hello.txt", "Write notes.txt", "check:")
	p.Press("down", "down", "down", "end")
	p.Type(" nicely")
	p.See("nicely")
	p.Press("ctrl+s")
	p.See("3 of 3", "nicely", "Do these checks prove")
	p.Press("enter")                               // "I can't tell"
	p.See("Your task is in line", "Start it now?") // until 3 January 2027 it said "Press s"; s is still a yes to the question
	text, err := os.ReadFile(filepath.Join(w.Home, "first", "TASK.md"))
	if err != nil || !strings.Contains(string(text), " nicely\n") {
		t.Fatalf("the edited task is not in the folder: %v\n%s", err, text)
	}
	p.Press("s")
	p.See("Queue running")
	p.Until("the finished task", long, func(s string) bool { return missing(s, []string{"?", "UNPROVEN: every check passes", "2/2"}) == "" })
	w.Wait("the queue has ended", patience, func() bool { return len(w.Runners()) == 0 })
	p.Until("a stopped queue", patience, func(s string) bool { return strings.Contains(s, "Queue stopped") })
	p.Press("enter") // why it is not proven is said in the words of the screen: the key a, and no command or file to edit
	p.See("[Steps]", "you have not said yet that they are right", "then press a for yes")
	if s := p.Screen(); strings.Contains(s, "untildone draft") || strings.Contains(s, "TASK.md still has") {
		t.Errorf("the reason speaks of the command line:\n%s", s)
	}
	p.Press("esc")
	p.See("Tasks", "a it is right")
	p.Press("a")
	p.See("is it what you wanted?")
	p.Press("y")
	p.See("The checks run once more")
	p.Press("s")
	p.Until("the result that the person found right", long, func(s string) bool { return missing(s, []string{"✓", "SUCCESS: every check passes", "2/2"}) == "" })
	if text, err := os.ReadFile(filepath.Join(w.Home, "first", "TASK.md")); err != nil || strings.Contains(string(text), "untildone draft:") {
		t.Errorf("the task still says that nobody has read its checks: %v\n%s", err, text)
	}
	p.Press("enter")
	p.See("Write hello.txt", "Steps", "Activity", "Conversation", "Result")
	p.Press("tab")
	p.See("write") // the journal in plain words
	p.Press("tab")
	p.See("hello from the fake model")
	p.Press("tab")
	p.See("done")
	p.Press("esc")
	p.See("SUCCESS: every check passes")
	p.QuitClean()
}

func TestOwnSteps(t *testing.T) {
	t.Parallel()
	w := NewWorld(t)
	p := w.Screen()
	p.See("No tasks yet")
	p.fill("Greet by hand", "~/hand")
	p.Press("down", "down", "enter") // "I write them myself" is the third way since 3 January 2027
	p.See("2 of 3", "Greet by hand", "- [ ]")
	p.Press("ctrl+s")
	p.See("Replace", "2 of 3") // the example is not a step
	p.Press("esc")
	p.See("1 of 3")
	p.Press("esc")
	p.See("Tasks")
	p.Press("ctrl+c")
	p.See("not in line yet") // asks before what was written is lost
	p.Press("ctrl+c")
	if code := p.Exit(patience); code != 0 {
		t.Error(code)
	}
	if err := p.Restored(); err != nil {
		t.Error(err)
	}
	if len(w.Rows()) != 0 {
		t.Error("half a task went in line")
	}
}

// Keys may come faster than the screen draws: from quick fingers, a slow machine or a laggy connection.
func TestTypingAhead(t *testing.T) {
	t.Parallel()
	w := NewWorld(t)
	p := w.Screen()
	p.See("No tasks yet")
	p.Send("nGreet in a hurry\r\x15~/fast\r\x1b[B\x1b[B\r") // all at once: new task, goal, folder, "I write them myself" (the third way since 3 January 2027)
	p.See("2 of 3", "Greet in a hurry", "- [ ]")
}

func TestEmptyGoalIsNotADeadEnd(t *testing.T) {
	t.Parallel()
	w := NewWorld(t)
	p := w.Screen()
	p.See("No tasks yet")
	p.Press("n")
	p.See("What do you want")
	p.Press("enter")
	p.See("Say in a sentence")
	p.Type("Greet after all")
	p.Press("enter")
	p.Quiet()
	p.Press("enter")
	p.Quiet()
	p.Press("down", "down") // "I write them myself" is the third way since 3 January 2027
	p.Quiet()
	p.Press("enter")
	p.See("2 of 3", "Greet after all")
}

func TestDraftCancelled(t *testing.T) {
	t.Parallel()
	w := NewWorld(t)
	w.Model.Set(fakemodel.Hold)
	p := w.Screen()
	p.See("No tasks yet")
	p.fill("Write hello.txt", "~/c")
	p.Press("enter")
	p.See("The model writes the steps")
	w.Wait("the draft asks the model", patience, func() bool { n, _ := w.Model.Requests(); return n > 0 })
	p.Press("esc")
	p.See("1 of 3", "Write hello.txt")
	w.Wait("no draft command is left", patience, func() bool {
		for _, line := range w.Processes() {
			if strings.Contains(line, " draft ") {
				return false
			}
		}
		return true
	})
}

func TestThreeInLine(t *testing.T) {
	t.Parallel()
	w := NewWorld(t)
	for _, name := range []string{"alpha", "beta", "gamma"} {
		w.Line(name)
	}
	p := w.Screen()
	p.See("alpha", "beta", "gamma", "3 tasks wait")
	p.Press("s")
	p.See("Queue running")
	w.Wait("three finished tasks", long, w.Finished(3))
	p.Until("three marks", patience, func(s string) bool { return strings.Count(s, "SUCCESS: every check passes") == 3 })
	p.See("Queue stopped", "All work is over")
	p.QuitClean()
}

func TestQuitAndComeBack(t *testing.T) {
	t.Parallel()
	w := NewWorld(t)
	w.Model.Set(fakemodel.Hold)
	w.Line("alpha")
	w.Line("beta")
	p := w.Screen()
	p.See("alpha", "Server up")
	p.Press("s")
	p.See("Queue running", "working")
	w.Wait("the model is asked", patience, w.busy)
	p.QuitClean()
	p.See("The queue goes on") // said on the normal terminal
	if err := p.Released(); err != nil {
		t.Error(err)
	}
	if len(w.Runners()) == 0 {
		t.Fatal("the queue ended with the screen")
	}
	p = w.Screen()
	p.See("Queue running", "working", "beta")
	w.Model.Set(fakemodel.Good)
	w.Wait("two finished tasks", long, w.Finished(2))
	p.Until("both results", patience, func(s string) bool { return strings.Count(s, "SUCCESS: every check passes") == 2 })
	p.QuitClean()
}

func TestScreenDies(t *testing.T) {
	for name, kill := range map[string]func(*Term){
		"kill -9":         func(p *Term) { p.Signal(syscall.SIGKILL) },
		"window closed":   func(p *Term) { p.Hangup() },
		"terminate":       func(p *Term) { p.Signal(syscall.SIGTERM) },
		"interrupt":       func(p *Term) { p.Signal(syscall.SIGINT) },
		"ctrl+c":          func(p *Term) { p.Press("ctrl+c") },
		"kill the group":  func(p *Term) { _ = syscall.Kill(-p.PID(), syscall.SIGTERM) },
		"kill the group9": func(p *Term) { _ = syscall.Kill(-p.PID(), syscall.SIGKILL) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := NewWorld(t)
			w.Model.Set(fakemodel.Hold)
			w.Line("alpha")
			p := w.Screen()
			p.See("alpha", "Server up")
			p.Press("s")
			p.See("Queue running", "working")
			w.Wait("the model is asked", patience, w.busy)
			kill(p)
			p.Exit(patience)
			if !strings.Contains(name, "9") && name != "window closed" {
				if err := p.Restored(); err != nil {
					t.Error(err)
				}
			}
			w.Model.Set(fakemodel.Good)
			w.Wait("a finished task", long, w.Finished(1))
			p = w.Screen()
			p.See("SUCCESS: every check passes")
			p.QuitClean()
		})
	}
}

// The draft that the screen waited for ends with it: it went on asking the model, beside the queue, for an answer that nobody reads.
func TestADraftEndsWithTheScreen(t *testing.T) {
	for name, end := range map[string]func(*Term){
		"ctrl+c":        func(p *Term) { p.Press("ctrl+c", "ctrl+c") },
		"terminate":     func(p *Term) { p.Signal(syscall.SIGTERM) },
		"window closed": func(p *Term) { p.Hangup() },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := NewWorld(t)
			w.Model.Set(fakemodel.Hold)
			drafts := func() (n int) {
				for _, line := range w.Processes() {
					if strings.Contains(line, " draft ") {
						n++
					}
				}
				return n
			}
			p := w.Screen()
			p.See("No tasks yet", "Server up")
			p.fill("count the words", "~/count")
			p.Press("enter")
			p.See("The model writes the steps")
			w.Wait("the draft", patience, func() bool { return drafts() > 0 })
			end(p)
			p.Exit(patience)
			w.Wait("the end of the draft", 10*time.Second, func() bool { return drafts() == 0 })
		})
	}
}

func TestStopAndStart(t *testing.T) {
	t.Parallel()
	w := NewWorld(t)
	w.Model.Set(fakemodel.Hold)
	w.Line("alpha")
	p := w.Screen()
	p.See("alpha", "Server up")
	for range 2 {
		p.Press("s")
		p.See("Queue running")
		w.Wait("the queue works", patience, w.busy)
		p.Press("s")
		p.See("Queue stopped", "waiting", "Nothing is lost")
		w.Wait("the runner is gone", patience, func() bool { return len(w.Runners()) == 0 })
		if rows := w.Rows(); rows[0].Status != "waiting" {
			t.Fatalf("%+v", rows)
		}
	}
	w.Model.Set(fakemodel.Good)
	p.Press("s")
	w.Wait("a finished task", long, w.Finished(1))
	p.See("SUCCESS: every check passes", "Queue stopped")
	p.QuitClean()
}

func TestRemove(t *testing.T) {
	t.Parallel()
	w := NewWorld(t)
	dir := w.Line("alpha")
	w.Line("beta")
	p := w.Screen()
	p.See("alpha", "beta")
	p.Press("x")
	p.See("Remove", "yes", "no")
	p.Press("n")
	p.Gone("Its folder and all files stay")
	if len(w.Rows()) != 2 {
		t.Fatal("n removed it")
	}
	p.Press("x")
	p.See("Remove")
	p.Press("y")
	w.Wait("one task", patience, func() bool { return len(w.Rows()) == 1 })
	p.See("Removed")
	p.Gone("Greet alpha")
	if _, err := os.Stat(filepath.Join(dir, "TASK.md")); err != nil {
		t.Error("the files went too:", err)
	}
	w.Model.Set(fakemodel.Hold)
	p.Press("s")
	p.See("Queue running", "working")
	p.Press("x")
	p.See("Stop the queue first")
	if len(w.Rows()) != 1 {
		t.Error("removed under the hands of the worker")
	}
}

func TestServerComesAndGoes(t *testing.T) {
	t.Parallel()
	w := NewWorld(t)
	w.Line("alpha")
	w.Model.Stop()
	p := w.Screen()
	p.See("No server", "No model server answers")
	p.Press("s")
	p.See("Start it")
	if len(w.Runners()) != 0 {
		t.Error("started without a server")
	}
	if err := w.Model.Start(); err != nil {
		t.Fatal(err)
	}
	p.See("Server up")
	w.Model.Set(fakemodel.Hold)
	p.Press("s")
	p.See("Queue running")
	w.Wait("the model is asked", patience, w.busy)
	w.Model.Stop()
	p.Until("that the server is gone", 60*time.Second, func(s string) bool { return missing(s, []string{"No server"}) == "" })
	w.Model.Set(fakemodel.Good)
	if err := w.Model.Start(); err != nil {
		t.Fatal(err)
	}
	w.Wait("a finished task", long, w.Finished(1))
	p.See("SUCCESS: every check passes", "Server up")
	p.QuitClean()
}

func TestEngineMissing(t *testing.T) {
	t.Parallel()
	w := NewWorld(t)
	w.Line("alpha")
	old := filepath.Join(w.Home, "old-untildone")
	write(t, old, "#!/bin/sh\necho 'usage: untildone' >&2\nexit 2\n")
	if err := os.Chmod(old, 0o755); err != nil {
		t.Fatal(err)
	}
	for bin, says := range map[string]string{"/nowhere/untildone": "/nowhere/untildone", old: "too old"} {
		w.Set("UNTILDONE_BIN", bin)
		p := w.Screen()
		p.See("alpha", says)
		p.Press("s")
		p.Quiet()
		p.See("alpha")
		p.QuitClean()
	}
}

func TestTwoScreens(t *testing.T) {
	t.Parallel()
	w := NewWorld(t)
	w.Model.Set(fakemodel.Hold)
	w.Line("alpha")
	w.Line("beta")
	a, b := w.Screen(), w.Screen()
	for _, p := range []*Term{a, b} {
		p.See("alpha", "beta", "Server up")
	}
	a.Send("s") // at the same moment
	b.Send("s")
	w.Wait("the queue works", patience, w.busy)
	a.See("Queue running")
	b.See("Queue running")
	time.Sleep(2 * time.Second)
	if n := len(w.Runners()); n != 1 {
		t.Fatalf("%d runners: %v", n, w.Processes())
	}
	a.QuitClean()
	b.Still(2*time.Second, "Queue running")
	b.Press("down", "x")
	b.See("Remove")
	b.Press("y")
	b.Gone("Greet beta")
	w.Model.Set(fakemodel.Good)
	w.Wait("a finished task", long, w.Finished(1))
	b.See("SUCCESS: every check passes")
	b.QuitClean()
}

func TestDamagedFiles(t *testing.T) {
	t.Parallel()
	for name, text := range map[string]string{
		"empty": "", "cut": `[{"id": 1, "task": "Greet`, "binary": "\x00\xff\xfe\x1b[2J", "null": "null", "object": `{"id": 1}`, "number": "12",
		"wrong types": `[{"id": "x", "task": 5, "dir": null, "status": [], "rounds": "a"}, 7, null, {"id": 2, "task": "Greet alpha", "dir": "/nowhere", "status": "waiting"}]`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := NewWorld(t)
			write(t, w.Queue, text)
			p := w.Screen()
			p.See("Tasks", "quit")
			p.Press("down", "enter", "tab", "tab", "tab", "esc", "?", "esc")
			p.See("Tasks", "quit")
			p.QuitClean()
		})
	}
	t.Run("project", func(t *testing.T) {
		t.Parallel()
		w := NewWorld(t)
		dir := w.Line("alpha")
		files := []string{"state.json", "journal.jsonl", "transcript.jsonl", "heartbeat.json", "report.txt"}
		p := w.Screen()
		p.See("alpha")
		for _, junk := range []string{"", "{", "null", "[]", `{"steps": 3, "goal": [], "status": {}}`, "\x00\xff\n{}\n[1]\n{\"t\": \"x\", \"event\": 5}\n", strings.Repeat("x", 3<<20)} {
			for _, f := range files {
				write(t, filepath.Join(dir, ".untildone", f), junk)
			}
			p.See("alpha")
			p.Press("enter")
			p.See("Steps")
			p.Press("tab", "tab", "tab", "tab")
			time.Sleep(1200 * time.Millisecond) // one round of reading
			p.Press("esc")
			p.See("Tasks")
		}
		if err := os.RemoveAll(dir); err != nil {
			t.Fatal(err)
		}
		p.Press("enter")
		p.See("Steps")
		p.Press("esc")
		p.QuitClean()
	})
}

// What a model writes must not be able to act on the terminal.
func TestEscapeSequencesFromTheModel(t *testing.T) {
	t.Parallel()
	w := NewWorld(t)
	w.Fill(2, 0)
	dir := filepath.Join(w.Home, "many/p001/.untildone")
	evil := `\u001b[2J\u001b]0;OWNED\u0007\u001b[31mred\u009b5m\u001b[?1049l\u202eafter\rcr`
	write(t, w.Queue, `[{"id":1,"task":"Evil `+evil+`","dir":"`+filepath.Dir(dir)+`","status":"finished","result":"`+evil+`"}]`)
	write(t, filepath.Join(dir, "state.json"), `{"goal":"`+evil+`","status":"done","model":"`+evil+`","turns":3,"created":1,"ended":2,"steps":[{"id":1,"text":"`+evil+`","check":"`+evil+`","check_from":"user","status":"settled","last_check":"`+evil+`","attempts":1,"turns":2}]}`)
	write(t, filepath.Join(dir, "journal.jsonl"), `{"t":1,"event":"note","text":"`+evil+`"}`+"\n"+`{"t":1,"event":"turn","tool":"run","call":"`+evil+`","ok":false,"step":1}`+"\n")
	write(t, filepath.Join(dir, "transcript.jsonl"), `{"t":1,"kept":0,"new":[{"role":"user","content":"`+evil+`"}],"reply":"`+evil+`","thinking":"`+evil+`","cut":"`+evil+`"}`+"\n")
	write(t, filepath.Join(dir, "report.txt"), "done \x1b[2J\x1b]0;OWNED\x07\x1b[?1049l after\n")
	p := w.Screen()
	p.See("Evil")
	p.Press("enter")
	p.See("Steps", "after")
	for range 3 {
		p.Press("tab")
		p.Quiet()
	}
	raw := p.Raw()
	for _, bad := range []string{"\x1b]0;OWNED", "OWNED\a", "\u009b", "\u202e"} {
		if strings.Contains(raw, bad) {
			t.Errorf("%q reached the terminal", bad)
		}
	}
	if !p.screen.IsAltScreen() {
		t.Error("the model switched the screen")
	}
	p.Press("esc")
	p.QuitClean()
}

func TestSizes(t *testing.T) {
	t.Parallel()
	w := NewWorld(t)
	w.Fill(40, 0)
	p := w.Screen(40, 12)
	p.See("Tasks", "page")
	for _, size := range [][2]int{{40, 12}, {300, 100}, {80, 24}, {20, 5}, {1, 1}, {500, 3}, {24, 8}, {3, 200}, {80, 24}} {
		p.Resize(size[0], size[1])
		p.Quiet()
		for _, key := range []string{"down", "enter", "tab", "tab", "tab", "esc", "?", "esc", "o", "esc", "n", "a", "esc"} {
			p.Press(key)
		}
		if !p.Alive() {
			t.Fatalf("ended at %v", size)
		}
	}
	p.See("Tasks", "page")
	for n := range 100 { // dragging the corner of the window
		p.Resize(20+n, 6+n%40)
		time.Sleep(3 * time.Millisecond)
	}
	p.Resize(80, 24)
	p.See("Tasks", "page")
	p.Press("ctrl+c", "ctrl+c")
	p.Exit(patience)
	if err := p.Restored(); err != nil {
		t.Error(err)
	}
	for _, size := range [][2]int{{40, 12}, {300, 100}} {
		p := w.Screen(size[0], size[1])
		p.See("Tasks", "page", "Queue stopped")
		p.Press("enter")
		p.See("Steps")
		p.Press("esc")
		p.See("Tasks")
		p.QuitClean()
	}
}

var colour = regexp.MustCompile(`\x1b\[[0-9;:]*(?:3[0-7]|4[0-7]|9[0-7]|10[0-7]|38[;:][0-9;:]+|48[;:][0-9;:]+)m`)

func TestTerminals(t *testing.T) {
	t.Parallel()
	for _, set := range []string{"TERM=xterm-256color", "TERM=linux", "TERM=", "TERM=screen", "TERM=no-such-terminal", "NO_COLOR=1", "LANG=C", "LC_ALL=POSIX", "COLORTERM=truecolor"} {
		t.Run(set, func(t *testing.T) {
			t.Parallel()
			w := NewWorld(t)
			w.Fill(4, 0)
			name, value, _ := strings.Cut(set, "=")
			w.Set(name, value)
			p := w.Screen()
			p.See("Tasks", "page", "Queue stopped", "every check passed")
			p.Press("down", "enter")
			p.See("Steps", "Activity")
			p.Press("esc")
			p.See("Tasks")
			p.QuitClean()
			if has := colour.MatchString(p.Raw()); has == (set == "NO_COLOR=1" || set == "TERM=") {
				t.Errorf("colours: %v", has)
			}
		})
	}
}

func TestSuspend(t *testing.T) {
	t.Parallel()
	w := NewWorld(t)
	w.Fill(4, 0)
	w.Set("PS1", "shell> ")
	p := Start(t, Options{Env: w.Env, Dir: w.Home}, "bash", "--norc", "--noprofile", "-i")
	p.See("shell>")
	p.Type(binary(t, program) + " ui\r")
	p.See("Tasks", "page")
	for range 2 {
		p.Press("ctrl+z")
		p.See("Stopped", "shell>")
		p.Type("echo it is $((40+2))\r")
		p.See("it is 42")
		p.Type("fg\r")
		p.See("Tasks", "page", "Queue stopped")
		p.Gone("it is 42")
	}
	p.Press("q")
	p.Until("the shell again", patience, func(s string) bool { return strings.HasSuffix(s, "shell>") })
	p.Type("echo back again\r")
	p.See("back again")
	if p.screen.IsAltScreen() || p.screen.CursorHidden() {
		t.Error("the shell did not get its terminal back")
	}
}

func TestLongPaste(t *testing.T) {
	t.Parallel()
	w := NewWorld(t)
	p := w.Screen()
	p.See("No tasks yet")
	p.Press("n")
	p.See("What do you want")
	p.Paste(strings.Repeat("word ", 20_000) + "\x1b[2J\x1b[?1049l\x07 the end 日本 🎉")
	p.Until("the end of the paste", patience, func(s string) bool { return strings.Contains(s, "the end") })
	p.Press("ctrl+c", "ctrl+c")
	p.Exit(patience)
	if err := p.Restored(); err != nil {
		t.Error(err)
	}
}

func TestPastedStepsArriveWhole(t *testing.T) {
	t.Parallel()
	w := NewWorld(t)
	p := w.Screen()
	p.See("No tasks yet")
	p.fill("Many lines", "~/many")
	p.Press("down", "down", "enter") // "I write them myself" is the third way since 3 January 2027
	p.See("2 of 3")
	var steps []string
	for n := 1; n <= 300; n++ {
		steps = append(steps, fmt.Sprintf("Write f%d.txt :: grep -q hello f%d.txt", n, n))
	}
	for range 16 { // the page has notes for the person since 3 January 2027, and more lines to empty
		p.Press("ctrl+k", "down")
	}
	for range 12 {
		p.Send(strings.Repeat("\x7f", 80))
	}
	want := task("Many lines", steps[:]...)
	p.Paste(want)
	p.See("f300.txt")
	p.Press("ctrl+s")
	p.Until("the checks, tried or not", long, func(s string) bool { return missing(s, []string{"3 of 3", "Put it in line"}) == "" })
	p.Press("enter")
	p.See("Your task is in line")
	got, err := os.ReadFile(filepath.Join(w.Home, "many", "TASK.md"))
	if err != nil || !strings.Contains(string(got), strings.TrimSpace(want)) {
		t.Errorf("%v: %d bytes went in, %d are in the file", err, len(want), len(got))
	}
}

func TestGarbageOnStdin(t *testing.T) {
	t.Parallel()
	w := NewWorld(t)
	w.Fill(4, 0)
	p := w.Screen()
	p.See("Tasks", "page")
	for _, junk := range []string{
		"\x1b[<0;10;5M\x1b[<0;10;5m\x1b[<64;1;1M\x1b[<35;999;999M", "\x1b[M !!\x1b[M#!!", "\x1b[I\x1b[O", "\x1b[999~\x1b[1;99Z\x1b[?1;2c\x1b[>41;354;0c",
		"\x1b]11;rgb:ffff/ffff/ffff\x07", "\x1b]11;rgb:zz\x1b\\", "\x1bP1$r0m\x1b\\", "\x1bP>|xterm(370)\x1b\\", "\x1b[97;5u\x1b[57441;1:3u", "\x1b[12;40R", "\x1b[?2026;2$y",
		"\xff\xfe\xc3\x28\xe2\x82", "\x00\x01\x02", "\x1b[200~pasted q x y\x1b[201~", strings.Repeat("\x1b[A\x1b[B", 50), "\x1b[8;24;80t", "\x1bOP\x1bOS\x1b[15~",
	} {
		p.Send(junk)
		time.Sleep(80 * time.Millisecond)
		if !p.Alive() {
			t.Fatalf("%q ended it", junk)
		}
	}
	p.Press("esc", "esc")
	p.See("Tasks", "page")
	if len(w.Rows()) != 4 {
		t.Error("garbage removed a task")
	}
	p.QuitClean()
}

func TestSettings(t *testing.T) {
	t.Parallel()
	w := NewWorld(t)
	p := w.Screen()
	p.See("Server up")
	p.Press("o")
	p.See("Settings", w.Model.URL())
	p.Press("esc")
	p.See("Tasks")
	p.QuitClean()
	write(t, filepath.Join(w.Home, ".untildone", "tui.json"), `{"url": "http://127.0.0.1:1/v1", "model": "fake-large", "hours": 0.5}`)
	p = w.Screen()
	p.See("No server", "fake-large")
	p.QuitClean()
	write(t, filepath.Join(w.Home, ".untildone", "tui.json"), `{"url": 7, `)
	p = w.Screen()
	p.See("Tasks")
	p.QuitClean()
}

func TestSettingsSaved(t *testing.T) {
	t.Parallel()
	w := NewWorld(t)
	w.Set("UNTILDONE_URL", "http://127.0.0.1:1/v1")
	p := w.Screen()
	p.See("No server")
	p.Press("o")
	p.See("Settings")
	p.Press("ctrl+u")
	p.Type(w.Model.URL())
	p.Press("ctrl+s")
	p.See("Settings saved")
	p.Press("esc")
	p.See("Tasks", "Server up", "fake-small")
	p.QuitClean()
	p = w.Screen()
	p.See("Server up")
	p.QuitClean()
}

// The settings file of the user reaches the screen and what it starts, in the order of the command line: chosen here, environment, project, user.
func TestSettingsFileOfTheUser(t *testing.T) {
	t.Parallel()
	w := NewWorld(t)
	w.Model.Key = "sesame-7"
	config := filepath.Join(w.Home, ".config", "untildone", "config")
	if err := os.MkdirAll(filepath.Dir(config), 0o755); err != nil {
		t.Fatal(err)
	}
	w.Set("UNTILDONE_URL", "")
	write(t, config, "url = "+w.Model.URL()+"\nmodel = fake-large\n")
	one, two := w.Line("alpha"), w.Line("beta")
	write(t, filepath.Join(two, "untildone.conf"), "model = fake-small\n")
	p := w.Screen()
	p.See("wants a key", "api-key-file")
	write(t, filepath.Join(filepath.Dir(config), "key"), "sesame-7\n")
	write(t, config, "url = "+w.Model.URL()+"\nmodel = fake-large\napi-key-file = key\n")
	p.See("Server up", "fake-large")
	p.Press("o")
	p.See("Settings", w.Model.URL(), "The server answers")
	p.Press("ctrl+s")
	p.See("Settings saved")
	p.Press("s")
	w.Wait("two finished tasks", long, w.Finished(2))
	models := func(want ...string) {
		t.Helper()
		for i, dir := range []string{one, two} {
			var state struct{ Config struct{ Model, URL string } }
			data, _ := os.ReadFile(filepath.Join(dir, ".untildone", "state.json"))
			if json.Unmarshal(data, &state) != nil || state.Config.Model != want[i] || state.Config.URL != w.Model.URL() {
				t.Errorf("%s: %+v, not %s", dir, state, want[i])
			}
		}
	}
	models("fake-large", "fake-small")
	p.QuitClean()

	write(t, config, "url = http://127.0.0.1:1/v1\nmodel = fake-large\n") // the environment comes first
	w.Set("UNTILDONE_URL", w.Model.URL())
	w.Set("UNTILDONE_MODEL", "fake-small")
	w.Set("UNTILDONE_API_KEY", "sesame-7")
	p = w.Screen()
	p.See("Server up", "fake-small")
	p.QuitClean()
	write(t, filepath.Join(w.Home, ".untildone", "tui.json"), `{"model": "fake-large"}`) // and what was chosen here before that
	p = w.Screen()
	p.See("Server up", "fake-large")
	p.QuitClean()

	write(t, config, "modle = x\n")
	p = w.Screen()
	if code := p.Exit(patience); code != 2 || !strings.Contains(p.Screen(), "Did you mean: model") {
		t.Errorf("exit code %d:\n%s", code, p.Picture())
	}
}

func TestRunnerKilled(t *testing.T) {
	t.Parallel()
	w := NewWorld(t)
	w.Model.Set(fakemodel.Hold)
	dir := w.Line("alpha")
	p := w.Screen()
	p.See("alpha", "Server up")
	p.Press("s")
	p.See("Queue running")
	w.Wait("the model is asked", patience, w.busy)
	for _, pid := range w.Runners() {
		_ = syscall.Kill(pid, syscall.SIGKILL)
	}
	p.See("Queue stopped")
	p.Press("s") // its task still runs, without a queue; a second one beside it would only fail
	p.See("still being worked on")
	p.Press("n")
	w.Model.Set(fakemodel.Good)
	w.Wait("the end of the task", long, func() bool { return len(w.Processes()) == 1 })
	if _, err := os.Stat(filepath.Join(dir, "hello.txt")); err != nil {
		t.Error("the task did not go on:", err)
	}
	p.Press("s")
	w.Wait("a finished task", long, w.Finished(1))
	p.See("SUCCESS: every check passes")
	p.QuitClean()
}

// A model that never gets it right: the run ends anyway, and the screen does not call that done.
func TestModelThatFails(t *testing.T) {
	t.Parallel()
	for mode, words := range map[fakemodel.Mode][]string{fakemodel.Good: {"~", "does not pass"}, fakemodel.Talk: {"!", "FAILED: step 1"}, fakemodel.Loop: {"!", "FAILED: step 1"}} {
		t.Run(string(mode), func(t *testing.T) {
			t.Parallel()
			w := NewWorld(t)
			w.Model.Set(mode)
			dir := w.Folder("p")
			write(t, filepath.Join(dir, "TASK.md"), task("Do the impossible", "Write hello.txt :: test -s hello.txt && false"))
			w.Engine("queue", "add", filepath.Join(dir, "TASK.md"))
			p := w.Screen()
			p.See("impossible", "Server up")
			p.Press("s")
			w.Wait("an end", 8*time.Minute, w.Finished(1))
			p.See(words...)
			if missing(p.Screen(), []string{"SUCCESS: every check passes"}) == "" {
				t.Errorf("called done:\n%s", p.Picture())
			}
			p.Press("enter", "tab")
			p.See("Activity")
			p.QuitClean()
		})
	}
}

func TestCommandLine(t *testing.T) {
	t.Parallel()
	w := NewWorld(t)
	bin := binary(t, program)
	for _, c := range []struct {
		args string
		code int
		says string
	}{{"ui --help", 0, "untildone ui"}, {"ui --nonsense", 2, "nonsense"}, {"ui", 1, "terminal"}} {
		cmd := exec.Command(bin, strings.Fields(c.args)...)
		cmd.Env, cmd.Dir = w.Env, w.Home
		out, _ := cmd.CombinedOutput()
		if code := cmd.ProcessState.ExitCode(); code != c.code || !strings.Contains(string(out), c.says) {
			t.Errorf("%q: exit %d, %q", c.args, code, out)
		}
	}
}

// The folder in which the screen was opened may be deleted while the queue works.
func TestTheQueueDoesNotLiveWhereTheScreenWasOpened(t *testing.T) {
	t.Parallel()
	w := NewWorld(t)
	w.Set("UNTILDONE_BIN", "")
	w.Model.Set(fakemodel.Hold)
	w.Folder("work")
	add := exec.Command(binary(t, program), "queue", "add", "Write a.txt", "--check", "test -s a.txt", "--dir", "work")
	add.Env, add.Dir = w.Env, w.Home
	if out, err := add.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	here := w.Folder("opened-here")
	p := Start(t, Options{Env: w.Env, Dir: here}, binary(t, program), "ui")
	p.See("Write a.txt")
	p.Press("s")
	p.See("working")
	p.Press("q")
	p.Exit(patience)
	if out, _ := exec.Command("sh", "-c", "lsof -a -d cwd -Fpn 2>/dev/null || ls -l /proc/[0-9]*/cwd 2>/dev/null").Output(); strings.Count(string(out), here) != 0 {
		t.Errorf("the screen is closed, and something still works in %s:\n%s", here, out)
	}
	if err := os.RemoveAll(here); err != nil {
		t.Fatal(err)
	}
	w.Model.Set(fakemodel.Good)
	for end := time.Now().Add(patience); ; time.Sleep(200 * time.Millisecond) {
		if data, _ := os.ReadFile(w.Queue); strings.Contains(string(data), `"finished"`) {
			return
		} else if time.Now().After(end) {
			t.Fatalf("the task does not finish: %s", data)
		}
	}
}

// A person finds the result wrong, says so in the screen, and the same task is repaired: no terminal command is needed.
func TestRepairInTheScreen(t *testing.T) {
	t.Parallel()
	w := NewWorld(t)
	var right atomic.Bool
	w.Model.Write = func(path, prompt string) string {
		if right.Load() {
			return "right\n"
		}
		return "wrong\n"
	}
	dir := w.Folder("fix")
	write(t, filepath.Join(dir, "TASK.md"), "# Fix me\n\n## Steps\n- [ ] Write a.txt\n  check: `grep -q right a.txt`\n")
	p := w.Screen()
	p.See("No tasks yet")
	p.fill("~/fix/TASK.md", "~/fix")
	p.Press("enter")
	p.See("2 of 3", "Fix me")
	p.Press("ctrl+s")
	p.See("3 of 3", "Put it in line")
	p.Press("enter")
	p.See("Your task is in line")
	p.Press("s")
	p.Until("the task that failed", long, func(s string) bool { return strings.Contains(s, "FAILED") })
	right.Store(true)
	p.Press("enter")
	p.See("r repair")
	p.Press("r")
	p.See("What is wrong")
	p.Type("it has to say right")
	p.Press("enter")
	p.Press("enter")
	p.See("It is in line again")
	w.Wait("the queue has ended", patience, func() bool { return len(w.Runners()) == 0 })
	p.Until("a stopped queue", patience, func(s string) bool { return strings.Contains(s, "Queue stopped") })
	p.Press("s")
	p.Until("the repaired task", long, func(s string) bool { return strings.Contains(s, "SUCCESS") })
	p.Press("f")
	p.See("a.txt")
	p.Press("enter")
	p.See("right")
	p.Press("esc", "esc", "esc")
	p.QuitClean()
}

// The queue was killed, and its task worked on. Nobody could end it from the screen: "stop the queue first", and no queue was there.
func TestATaskWithoutItsQueueCanBeStopped(t *testing.T) {
	t.Parallel()
	w := NewWorld(t)
	w.Model.Set(fakemodel.Hold)
	w.Line("alpha")
	p := w.Screen()
	p.See("alpha", "Server up")
	p.Press("s")
	p.See("Queue running")
	w.Wait("the model is asked", patience, w.busy)
	for _, pid := range w.Runners() {
		_ = syscall.Kill(pid, syscall.SIGKILL)
	}
	p.See("Queue stopped", "works on alone")
	p.Press("s")
	p.See("Stop it?")
	p.Press("y")
	p.See("Nothing is lost")
	w.Wait("the end of the run", patience, func() bool { return len(w.Processes()) == 1 })
	p.See("waiting", "1 task waits")
	p.Press("x")
	p.See("Remove")
	p.Press("y")
	p.See("No tasks yet")
	p.QuitClean()
}

// The talk about a plan is `untildone plan` in the terminal of the screen: the screen steps aside for it and comes back. Both worlds say so,
// a talk that is left goes on later with the same choice, and the plan that the talk put in line is what the person lands on.
func TestTheTalkOfAPlanLeavesTheScreenAndComesBack(t *testing.T) {
	t.Parallel()
	w := NewWorld(t)
	w.Set("UNTILDONE_SEARCH", "none") // nothing leaves this machine in a test
	p := w.Screen(100, 30)
	p.See("No tasks yet")
	p.fill("Write hello.txt that greets my guests", "~/guests")
	p.Press("down")
	p.See("We talk it through first", "this screen steps aside")
	p.Press("enter")
	answer := func(question, with string) {
		t.Helper()
		p.Until(question, long, func(s string) bool { return strings.Contains(s, question) })
		p.Type(with)
		p.Press("enter")
	}
	p.Until("the talk says where the screen is", long, func(s string) bool {
		return missing(s, []string{"the screen steps aside for the talk", "It comes back when the talk is over", "type: quit"}) == ""
	})
	answer("Did I understand correctly?", "quit")
	p.See("New task", "You are back from the talk. The plan is not finished, and your answers are kept")
	if rows := w.Rows(); len(rows) != 0 {
		t.Fatalf("a talk that was left put something in line: %+v", rows)
	}

	p.Press("enter", "enter") // the goal and the folder are still there, and so is the choice
	p.See("› We talk it through first", "enter go on")
	p.Press("enter")
	answer("Did I understand correctly?", "yes")
	answer("Which one?", "1")
	answer("ok: this is the list", "ok")
	answer("back: change the checklist", "3")
	answer("Approve?", "yes")
	answer("Add this project to the queue?", "y")
	p.See("Tasks", "You are back from the talk. Your plan is in line as task 1.", "Start it now?", "Write hello.txt that greets my guests", "waiting, next in line")
	if rows := w.Rows(); len(rows) != 1 || rows[0].Dir != filepath.Join(w.Home, "guests") {
		t.Fatalf("the plan is not in line once, in its folder: %+v", rows)
	}
	p.Press("n")
	p.See("1 task waits", "Press s to start")
	p.QuitClean()
}
