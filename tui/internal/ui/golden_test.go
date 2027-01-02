package ui

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/KakkoiDev/untildone/tui/internal/engine"
	"github.com/charmbracelet/x/exp/golden"
)

type scene struct {
	name string
	fake func() *engine.Fake
	play func(x *terminal)
}

const day = 24 * time.Hour

func with(change func(f *engine.Fake)) func() *engine.Fake {
	return func() *engine.Fake {
		f := fakeAt()
		change(f)
		return f
	}
}

func open(goal string, keys ...string) func(x *terminal) {
	return func(x *terminal) {
		x.see("Queue")
		x.press("/").write(goal).still()
		x.press("enter", "enter")
		x.see("[Steps]")
		x.press(keys...)
	}
}

func toSteps(x *terminal) {
	x.see("Queue")
	x.press("n").see("What do you want?")
	x.write("Count words").still()
	x.press("enter", "enter", "enter").see("## Steps")
}

var scenes = []scene{
	{"tasks", fakeAt, func(x *terminal) { x.see("Server up") }},
	{"tasks-empty", emptyFake, func(x *terminal) { x.see("Press n and say") }},
	{"tasks-loading", with(func(f *engine.Fake) { f.SetDelay("Tasks", day) }), func(x *terminal) { x.see("Reading the queue") }},
	{"tasks-stopped", with(func(f *engine.Fake) { f.StopQueue() }), func(x *terminal) { x.see("Press s to start") }},
	{"tasks-over", with(func(f *engine.Fake) { f.TaskList, f.Running = f.TaskList[:2], false }), func(x *terminal) { x.see("All work is over") }},
	{"tasks-server-down", with(func(f *engine.Fake) { f.Servers = nil }), func(x *terminal) { x.see("does not answer") }},
	{"tasks-no-model", with(func(f *engine.Fake) { f.Config.Model = "mistral:7b" }), func(x *terminal) { x.see("does not have the model") }},
	{"tasks-no-engine", with(func(f *engine.Fake) {
		f.SetError("Version", errors.New("untildone is not installed, or this shell does not find it. Install it with: go install github.com/KakkoiDev/untildone/cmd/untildone@latest"))
	}), func(x *terminal) { x.see("not installed") }},
	{"tasks-unreadable", with(func(f *engine.Fake) {
		f.TaskList = nil
		f.SetError("Tasks", errors.New("permission denied: /home/ada/.untildone/queue.json"))
	}),
		func(x *terminal) { x.see("could not be read") }},
	{"tasks-remove", fakeAt, func(x *terminal) { x.see("Server up"); x.press("down", "x").see("y yes") }},
	{"tasks-filter", fakeAt, func(x *terminal) { x.see("Server up"); x.press("/").write("diary").see("diary▏") }},
	{"tasks-wide", with(func(f *engine.Fake) {
		f.TaskList[2].Goal = "日本語のテキストを数えるコマンドを書いて、合計も表示してください。とても長い説明です。"
		f.TaskList[3].Goal = "Make a page about 🍣 and 👩‍🍳 with pictures 🎉"
		f.TaskList[3].Dir = "/home/ada/プロジェクト/日記"
	}), func(x *terminal) { x.see("日本語") }},

	{"task-working", fakeAt, open("counts")},
	{"task-waiting", fakeAt, open("diary")},
	{"task-done", fakeAt, open("three lang")},
	{"task-partly", fakeAt, open("recipe")},
	{"task-failed", fakeAt, open("Port the")},
	{"task-activity", fakeAt, open("counts", "2")},
	{"task-talk", fakeAt, open("counts", "3")},
	{"task-result", fakeAt, open("recipe", "4")},
	{"task-no-result", fakeAt, open("counts", "4")},
	{"task-reading", with(func(f *engine.Fake) { f.SetDelay("Events", day) }), open("counts", "2")},
	{"task-unreadable", with(func(f *engine.Fake) { f.SetError("Events", errors.New("permission denied")) }), open("counts", "2")},
	{"task-search", fakeAt, func(x *terminal) {
		open("counts", "3")(x)
		x.see("The model answers")
		x.press("/").write("check").see("check▏")
		x.press("enter").see("1 of 1")
	}},

	{"new", fakeAt, func(x *terminal) { x.see("Server up"); x.press("n").see("What do you want?") }},
	{"new-nothing-said", fakeAt, func(x *terminal) {
		x.see("Server up")
		x.press("n").see("What do you want?")
		x.press("enter").see("Say in a sentence")
	}},
	{"new-drafting", with(func(f *engine.Fake) { f.SetDelay("Draft", day) }), func(x *terminal) {
		x.see("Server up")
		x.press("n").see("What do you want?")
		x.write("Count words").still()
		x.press("enter", "enter", "enter").see("The model writes the steps")
	}},
	{"new-draft-failed", with(func(f *engine.Fake) {
		f.SetError("Draft", errors.New("no model server at "+ollama+". Start it first."))
	}), func(x *terminal) {
		x.see("Server up")
		x.press("n").see("What do you want?")
		x.write("Count words").still()
		x.press("enter", "enter", "enter").see("No steps came")
	}},
	{"new-steps", fakeAt, toSteps},
	{"new-by-hand", fakeAt, func(x *terminal) {
		x.see("Queue")
		x.press("n").see("What do you want?")
		x.write("Count words").still()
		x.press("enter", "enter", "down", "down", "enter").see("Notes for you")
	}},
	{"new-checking", with(func(f *engine.Fake) { f.SetDelay("Check", day) }), func(x *terminal) { toSteps(x); x.press("ctrl+s").see("Trying every check") }},
	{"new-checked", fakeAt, func(x *terminal) { toSteps(x); x.press("ctrl+s").see("Do these checks prove") }},
	{"new-not-added", with(func(f *engine.Fake) { f.SetError("SaveTask", errors.New("no space left on device")) }), func(x *terminal) {
		toSteps(x)
		x.press("ctrl+s").see("Do these checks prove")
		x.press("up", "up", "enter").see("It is not in line")
	}},
	{"new-added", with(func(f *engine.Fake) { f.StopQueue() }), func(x *terminal) {
		toSteps(x)
		x.press("ctrl+s").see("Do these checks prove")
		x.press("up", "up", "enter").see("Your task is in line", "Count words")
	}},

	{"settings", fakeAt, func(x *terminal) { x.see("Server up"); x.press("o").see("It has 3 models") }},
	{"settings-server-down", with(func(f *engine.Fake) { f.Servers = nil }), func(x *terminal) { x.see("No server"); x.press("o").see("ctrl+t to try") }},
	{"settings-bad-address", fakeAt, func(x *terminal) {
		x.see("Server up")
		x.press("o").see("It has 3 models")
		x.press("ctrl+u").write("my computer").still()
		x.press("enter").see("not an address")
	}},
	{"settings-saved", fakeAt, func(x *terminal) {
		x.see("Server up")
		x.press("o").see("It has 3 models")
		x.press("enter", "down").still()
		x.press("ctrl+s").see("Settings saved")
	}},
	{"help", fakeAt, func(x *terminal) { x.see("Server up"); x.press("?").see("What the results mean") }},
	{"help-results", fakeAt, func(x *terminal) { x.see("Server up"); x.press("?", "3").see("UNPROVEN") }},
	{"help-keys", fakeAt, func(x *terminal) { x.see("Server up"); x.press("?", "8").see("Everywhere") }},
	{"repair", fakeAt, func(x *terminal) { x.see("Server up"); x.press("j", "j", "j", "r").see("What is wrong") }},
	{"new-asked", with(func(f *engine.Fake) {
		f.Checks = []engine.CheckResult{{Step: "Write main.py", Check: "python3 main.py"}}
	}), func(x *terminal) { toSteps(x); x.press("ctrl+s").see("Do these checks prove") }},
}

func TestScreens(t *testing.T) {
	for _, s := range scenes {
		for _, size := range [][2]int{{80, 24}, {120, 40}, {40, 12}} {
			t.Run(fmt.Sprintf("%s-%dx%d", s.name, size[0], size[1]), func(t *testing.T) {
				t.Parallel()
				x := start(t, s.fake(), size[0], size[1])
				s.play(x)
				golden.RequireEqual(t, []byte(x.settled(t)+"\n"))
			})
		}
	}
}

// settled waits for the picture on file, because a busy machine may take long; when it does not come, what is there is compared.
func (x *terminal) settled(t *testing.T) string {
	if update := flag.Lookup("update"); update != nil && update.Value.String() == "true" {
		time.Sleep(time.Second)
		return x.still()
	}
	want, _ := os.ReadFile(filepath.Join("testdata", t.Name()+".golden"))
	for end := time.Now().Add(8 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if s := x.still(); s+"\n" == string(want) {
			return s
		}
	}
	return x.still()
}
