package cli

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/KakkoiDev/untildone/internal/llm"
	"github.com/KakkoiDev/untildone/internal/proc"
	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/supervisor"
	"github.com/KakkoiDev/untildone/internal/task"
	"github.com/KakkoiDev/untildone/internal/worker"
	"github.com/KakkoiDev/untildone/internal/workspace"
)

const quiet = 30 * time.Second // so long a server may need to come back before a person hears of it

// work is the worker process, `untildone _work DIR SUPERVISOR`, that the supervisor starts. It returns when the task has come to an end.
func work(folder string, supervisorPid int) int {
	keepWriting()
	defaultSignals()
	proc.Adopt()
	store, err := task.Open(folder)
	if err != nil || store.State == nil {
		return problem("no task in %s", folder)
	}
	cfg := store.State.Config
	cfg.APIKey = os.Getenv(workspace.KeyName)
	store.Key = cfg.APIKey
	heart := proc.NewHeart(filepath.Join(store.Dir, "heartbeat.json")).For(supervisorPid)
	if !worker.RuleOff("same-folder") {
		heart.Folder = proc.HoldFolder(folder)
	}
	heart.Write = store.WriteHidden
	go heart.Watch()
	client := llm.New(cfg.URL, cfg.Model, cfg.APIKey, cfg.Think)
	client.Left = cfg.Left
	client.FirstTokenS, client.IdleS, client.TurnS, client.Beat = cfg.FirstTokenS, cfg.IdleS, cfg.TurnS, heart.Beat
	heart.Beat(cfg.FirstTokenS+60, "start")
	noServer := "no model server answers at " + cfg.URL
	for began := time.Now(); !client.Healthy(); {
		heart.Beat(30, "wait")
		time.Sleep(time.Second)
		if store.State.Trouble == "" && time.Since(began) > quiet { // the run has said so when it began, unless the server went away since
			store.State.Trouble = noServer
			store.Save()
		}
		if cfg.Over(0) {
			if prefix, err := py.ShlexSplit(cfg.ShellPrefix); err == nil {
				begin(store, heart, client, folder, prefix).StillDone()
			}
			store.State.Status, store.State.Trouble = "incomplete", noServer
			store.State.End(true)
			store.Save()
			store.Log("end", "status", "incomplete", "why", "out of time while no model server answered")
			return supervisor.WorkerIncomplete
		}
	}
	if store.State.Trouble == noServer {
		store.State.Trouble = ""
	}
	if client.Model == "" {
		client.Model = client.FirstModel()
	}
	if cfg.Ctx == 0 {
		heart.Beat(cfg.FirstTokenS+60, "start")
		cfg.Ctx, _ = window(client)
	}
	if cfg.Ctx <= unlikely {
		cfg.Ctx = 8192
	}
	cfg.ReplyTokens, client.Window = worker.ReplyRoom(cfg.Ctx), cfg.Ctx
	store.State.Config, store.State.Model = cfg, client.Model
	start := []any{"model", client.Model, "url", cfg.URL, "ctx", cfg.Ctx, "think", cfg.Think, "version", Version}
	if off, _ := worker.Without(); len(off) > 0 {
		start = append(start, "without", off) // a run that is measured without a rule says so
	}
	store.Log("worker_start", start...)
	store.Save()
	prefix, err := py.ShlexSplit(cfg.ShellPrefix)
	if err != nil {
		return problem("--shell-prefix: %v", err)
	}
	w := begin(store, heart, client, folder, prefix)
	w.Doubt = true
	switch w.Run() {
	case "done":
		return supervisor.Done
	case "finished":
		return supervisor.Finished
	}
	return supervisor.WorkerIncomplete
}

// begin makes the worker of this folder.
func begin(store *task.Store, heart *proc.Heart, client *llm.Client, folder string, prefix []string) *worker.Worker {
	space := workspace.New(folder, prefix, store.State.Config.CommandS)
	space.Named, space.Confine = ofPerson(store.State), store.State.Config.Confine
	space.Beat, space.OnChild, space.Running = heart.Beat, heart.OnChild, func(command string) { heart.Running(store.Hide(command)) }
	return worker.New(store, space, client, &store.State.Config)
}

// ofPerson is what the person wrote for a task: the goal, the steps and their own checks.
func ofPerson(state *task.State) string {
	said := []string{state.Goal}
	for _, s := range state.Steps {
		said = append(said, s.Text, s.Said)
		if s.CheckFrom == "user" {
			said = append(said, s.Check)
		}
	}
	return strings.Join(said, "\n")
}
