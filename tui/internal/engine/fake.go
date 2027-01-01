package engine

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// Fake is an Engine in memory, for tests of the screen; safe for concurrent use. Change its data with Update.
//
//	f := NewFake()                                  // believable data; &Fake{} is empty
//	f.SetError("Add", errors.New("disk full"))      // by the name of the method
//	f.SetDelay("Draft", time.Second)                // Draft, Check and Probe end early with their context
//	f.Update(func(f *Fake) { f.EventLog[dir] = append(f.EventLog[dir], e) })
//	f.Calls()                                       // ["Add(make x, /p, true)", ...]
type Fake struct {
	TaskList  []Task             // Project is filled in from Projects when it is there
	Projects  map[string]Project // by folder, as are the next three
	EventLog  map[string][]Event
	Talk      map[string][]Exchange
	Reports   map[string]string
	Running   bool
	DraftText string // "" = a draft made from the goal
	Checks    []CheckResult
	Config    Settings
	Servers   map[string]Server // by address
	Release   string
	Saved     map[string]string // by path, what SaveTask wrote; Add takes the goal of such a path from it

	mu     sync.Mutex
	errs   map[string]error
	delays map[string]time.Duration
	calls  []string
	counts map[string]int
}

var _ Engine = (*Fake)(nil)

func (f *Fake) SetError(method string, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.errs == nil {
		f.errs = map[string]error{}
	}
	f.errs[method] = err
}

func (f *Fake) SetDelay(method string, d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.delays == nil {
		f.delays = map[string]time.Duration{}
	}
	f.delays[method] = d
}

// Update changes the data while a program uses it.
func (f *Fake) Update(change func(*Fake)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change(f)
}

// Calls lists the calls that change or ask something, with their arguments. The reading ones come all the time: see Count.
func (f *Fake) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

// Count says how often a method was called.
func (f *Fake) Count(method string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.counts[method]
}

// enter waits as long as asked and returns with the lock held. args is "" for the reading methods.
func (f *Fake) enter(ctx context.Context, method, args string) error {
	f.mu.Lock()
	if f.counts == nil {
		f.counts = map[string]int{}
	}
	f.counts[method]++
	if args != "" {
		f.calls = append(f.calls, method+"("+strings.TrimSpace(args)+")")
	}
	if wait := f.delays[method]; wait > 0 {
		f.mu.Unlock()
		select {
		case <-time.After(wait):
		case <-ctx.Done():
		}
		f.mu.Lock()
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return f.errs[method]
}

func (f *Fake) Tasks() ([]Task, error) {
	err := f.enter(context.Background(), "Tasks", "")
	defer f.mu.Unlock()
	if err != nil {
		return nil, err
	}
	list := slices.Clone(f.TaskList)
	for i := range list {
		if p, ok := f.Projects[list[i].Dir]; ok {
			list[i].Project = cloneProject(p)
		}
	}
	return list, nil
}

func cloneProject(p Project) Project {
	p.Steps = slices.Clone(p.Steps)
	return p
}

func (f *Fake) QueueRunning() bool {
	_ = f.enter(context.Background(), "QueueRunning", "")
	defer f.mu.Unlock()
	return f.Running
}

func (f *Fake) Project(dir string) (Project, error) {
	err := f.enter(context.Background(), "Project", "")
	defer f.mu.Unlock()
	return cloneProject(f.Projects[dir]), err
}

func (f *Fake) Report(dir string) string {
	_ = f.enter(context.Background(), "Report", "")
	defer f.mu.Unlock()
	return f.Reports[dir]
}

func (f *Fake) Events(dir string, after int64) ([]Event, int64, error) {
	err := f.enter(context.Background(), "Events", "")
	defer f.mu.Unlock()
	return since(f.EventLog[dir], after, err)
}

func (f *Fake) Exchanges(dir string, after int64) ([]Exchange, int64, error) {
	err := f.enter(context.Background(), "Exchanges", "")
	defer f.mu.Unlock()
	return since(f.Talk[dir], after, err)
}

func since[T any](all []T, after int64, err error) ([]T, int64, error) {
	if err != nil {
		return nil, after, err
	}
	if after < 0 || after > int64(len(all)) {
		after = 0
	}
	return slices.Clone(all[after:]), int64(len(all)), nil
}

func (f *Fake) Draft(ctx context.Context, goal, dir string) (string, error) {
	err := f.enter(ctx, "Draft", goal+", "+dir)
	defer f.mu.Unlock()
	if err != nil {
		return "", err
	}
	if f.DraftText != "" {
		return f.DraftText, nil
	}
	return "# " + goal + "\n\n## Steps\n- [ ] Write main.py\n  check: `python3 main.py`\n- [ ] Write README.md that explains how to run it\n  check: `grep -q main.py README.md`\n", nil
}

func (f *Fake) Check(ctx context.Context, markdown, dir string) ([]CheckResult, error) {
	title, _, _ := strings.Cut(markdown, "\n")
	err := f.enter(ctx, "Check", title+", "+dir)
	defer f.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return slices.Clone(f.Checks), nil
}

func (f *Fake) SaveTask(markdown, dir string) (string, error) {
	title, _, _ := strings.Cut(markdown, "\n")
	err := f.enter(context.Background(), "SaveTask", title+", "+dir)
	defer f.mu.Unlock()
	if err != nil {
		return "", err
	}
	if f.Saved == nil {
		f.Saved = map[string]string{}
	}
	path := filepath.Join(dir, "TASK.md")
	for n := 2; f.Saved[path] != "" && f.Saved[path] != markdown; n++ {
		path = filepath.Join(dir, fmt.Sprintf("TASK-%d.md", n))
	}
	f.Saved[path] = markdown
	return path, nil
}

func (f *Fake) Add(goalOrFile, dir string, first bool) (int, error) {
	err := f.enter(context.Background(), "Add", fmt.Sprintf("%s, %s, %t", goalOrFile, dir, first))
	defer f.mu.Unlock()
	if err != nil {
		return 0, err
	}
	id := 1
	for _, t := range f.TaskList {
		id = max(id, t.ID+1)
	}
	text := goalOrFile
	if saved := f.Saved[goalOrFile]; saved != "" {
		text = strings.TrimLeft(saved, "# \n")
	}
	title, _, _ := strings.Cut(text, "\n")
	f.TaskList = append(f.TaskList, Task{ID: id, Goal: title, Source: goalOrFile, Dir: dir, Status: Waiting, First: first})
	return id, nil
}

func (f *Fake) Remove(id int) error {
	err := f.enter(context.Background(), "Remove", fmt.Sprint(id))
	defer f.mu.Unlock()
	if err != nil {
		return err
	}
	n := len(f.TaskList)
	f.TaskList = slices.DeleteFunc(slices.Clone(f.TaskList), func(t Task) bool { return t.ID == id })
	if len(f.TaskList) == n {
		return fmt.Errorf("task %d is not in line any more", id)
	}
	return nil
}

func (f *Fake) Move(id int, place string) error {
	err := f.enter(context.Background(), "Move", fmt.Sprint(id, ", ", place))
	defer f.mu.Unlock()
	if err != nil {
		return err
	}
	line := Line(f.TaskList)
	from := slices.IndexFunc(line, func(t Task) bool { return t.ID == id })
	if from < 0 {
		return fmt.Errorf("task %d does not wait", id)
	}
	to := map[string]int{"first": 0, "last": len(line) - 1, "up": max(0, from-1), "down": min(len(line)-1, from+1)}[place]
	t := line[from]
	line = slices.Insert(slices.Delete(line, from, from+1), to, t)
	for i := range line {
		line[i].Place = i - len(line)
	}
	f.TaskList = slices.Clone(f.TaskList)
	for i := range f.TaskList {
		if f.TaskList[i].Status == Waiting {
			f.TaskList[i], line = line[0], line[1:]
		}
	}
	return nil
}

func (f *Fake) Rework(id int, said string, step int, check string) error {
	err := f.enter(context.Background(), "Rework", fmt.Sprintf("%d, %s, %d, %s", id, said, step, check))
	defer f.mu.Unlock()
	if err != nil {
		return err
	}
	f.TaskList = slices.Clone(f.TaskList)
	for i := range f.TaskList {
		if t := &f.TaskList[i]; t.ID == id {
			t.Status, t.Result, t.Place = Waiting, "", 0
			return nil
		}
	}
	return fmt.Errorf("there is no task %d", id)
}

func (f *Fake) Accept(id int) error {
	err := f.enter(context.Background(), "Accept", fmt.Sprint(id))
	defer f.mu.Unlock()
	if err != nil {
		return err
	}
	f.TaskList = slices.Clone(f.TaskList)
	for i := range f.TaskList {
		if f.TaskList[i].ID == id {
			f.TaskList[i].Status, f.TaskList[i].Result = Waiting, ""
		}
	}
	return nil
}

func (f *Fake) Plan(goal, dir string) (*exec.Cmd, error) {
	err := f.enter(context.Background(), "Plan", goal+", "+dir)
	defer f.mu.Unlock()
	return exec.Command("true"), err
}

func (f *Fake) StartQueue() error {
	err := f.enter(context.Background(), "StartQueue", " ")
	defer f.mu.Unlock()
	if err == nil {
		f.Running = true
	}
	return err
}

func (f *Fake) StopQueue() error {
	err := f.enter(context.Background(), "StopQueue", " ")
	defer f.mu.Unlock()
	if err != nil {
		return err
	}
	f.Running = false
	for i := range f.TaskList {
		if f.TaskList[i].Status == Running {
			f.TaskList[i].Status = Waiting
		}
	}
	return nil
}

func (f *Fake) Settings() Settings {
	_ = f.enter(context.Background(), "Settings", "")
	defer f.mu.Unlock()
	return f.Config
}

func (f *Fake) Save(s Settings) error {
	err := f.enter(context.Background(), "Save", fmt.Sprintf("%+v", s))
	defer f.mu.Unlock()
	if err == nil {
		f.Config = s
	}
	return err
}

func (f *Fake) Probe(ctx context.Context, url string) Server {
	err := f.enter(ctx, "Probe", url)
	defer f.mu.Unlock()
	if err != nil {
		return Server{Error: err.Error()}
	}
	if s, ok := f.Servers[url]; ok {
		s.Models = slices.Clone(s.Models)
		return s
	}
	return Server{Error: "no model server answers at " + url}
}

func (f *Fake) Version() (string, error) {
	err := f.enter(context.Background(), "Version", "")
	defer f.mu.Unlock()
	if err != nil {
		return "", err
	}
	return f.Release, nil
}
