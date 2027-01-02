package ui

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"github.com/KakkoiDev/untildone/tui/internal/engine"
)

type stage int

const (
	asking   stage = iota // what, where, who writes the steps
	drafting              // the model writes them
	editing
	checking // every check is tried
	placing  // where in line
)

const (
	byModel = "model"
	byHand  = "hand"
	keep    = "keep"
	byTalk  = "talk"
)

// What stands in the page of somebody who writes the steps themselves, until they have put their own words there.
const (
	example      = "Say here what the first step is"
	exampleCheck = "a command that succeeds when the step is done"
)

// notes say in plain words how that page is written, for somebody who has never seen a TASK.md. They are for the person alone: task() takes
// them out, because the engine would hand a comment to the model as a part of the goal.
const notes = `<!-- Notes for you; the model does not see them.
Write one line for each step, beginning with "- [ ]".
Under it, "check:" and a command between two ` + "`" + ` marks. The step is done when that command succeeds.
Example, for "the program prints 18":
  check: ` + "`python3 sum.py sales.csv | grep -qx 18`" + `
You know no command? Delete the check line. The model proposes one then, and you judge the result.
When you are done, press ctrl+s. -->

`

var ownNotes = regexp.MustCompile(`(?s)<!-- Notes for you; the model does not see them\..*?-->\n*`)

// withoutNotes is the text without them.
func withoutNotes(text string) string { return ownNotes.ReplaceAllString(text, "") }

type create struct {
	app   *App
	stage stage
	w, h  int

	goal, dir, how string
	proposed       string // the folder that was put into the field; another one is the choice of the person
	form           *huh.Form
	what           *huh.Text
	where          hinted
	who            *huh.Select[string]
	ways           int // how many of them

	since time.Time
	stop  context.CancelFunc
	job   int // answers to an earlier job are ignored

	steps    textarea.Model
	file     string   // a task file as it was read,
	shown    string   // and what the editor made of it: while nobody changes that, the file counts
	drafted  []string // the checks that the model thought up
	problem  string
	results  []engine.CheckResult
	tried    bool
	report   pager
	place    string
	placeAsk *huh.Form
	before   map[int]bool // the tasks that were there when the talk about a plan began
}

type (
	draftMsg struct {
		job  int
		text string
		err  error
	}
	checkMsg struct {
		job     int
		results []engine.CheckResult
		err     error
	}
	fileMsg struct { // a task that was written before, as a file
		path, text string
		raw        string // as it is in the file
		err        error
	}
	wishMsg    struct{} // what ends like a path of a file is none, but what is wanted
	talkedMsg  struct{ err error }
	plannedMsg struct { // what the talk left behind
		id   int    // the task that it put in line, or 0
		file string // the plan that it wrote and did not put in line, or ""
	}
	addedMsg struct {
		id  int
		err error
	}
)

func newCreate(a *App) *create {
	c := &create{app: a, how: byModel, dir: startDir(a.opt)}
	c.proposed = c.dir
	c.steps = textarea.New()
	c.steps.CharLimit, c.steps.MaxHeight = 0, 0
	c.steps.Prompt = " "
	c.steps.ShowLineNumbers = false
	c.ask()
	return c
}

// startDir proposes the folder the program was started in; the home folder itself is not for work.
func startDir(o Options) string {
	if o.Dir == "" || o.Dir == o.Home || o.Dir == "/" {
		// One folder for each task: a second one in the same folder moves what is known of the first away, and its page is empty then.
		name := "my-first-task"
		for n := 2; n < 1000; n++ {
			if _, err := os.Stat(filepath.Join(o.Home, name)); err != nil {
				break
			}
			name = fmt.Sprintf("my-task-%d", n)
		}
		return "~/" + name
	}
	return homely(o.Dir, o.Home)
}

func (c *create) dirty() bool {
	return strings.TrimSpace(c.goal) != "" || strings.TrimSpace(c.steps.Value()) != ""
}

func (c *create) path() string { return fullPath(c.dir, c.app.opt.Home, c.app.opt.Dir) }

// ask makes the first form. Huh forms end when they are complete, so coming back needs a new one.
func (c *create) ask() {
	c.stage = asking
	// The two ways that need no command from the person come first: "I write them myself" stood second, and led somebody who is no
	// programmer to a page with a command to fill in.
	options := []huh.Option[string]{
		huh.NewOption("The model writes them, I look them over", byModel),
		huh.NewOption("We talk it through first, and I give examples", byTalk),
		huh.NewOption("I write them myself", byHand),
	}
	if strings.TrimSpace(c.steps.Value()) != "" {
		c.how = keep
		options = []huh.Option[string]{
			huh.NewOption("Go on with the steps I have", keep),
			huh.NewOption("The model writes new ones, mine are dropped", byModel),
			huh.NewOption("We talk it through first, mine are dropped", byTalk),
			huh.NewOption("I start again, mine are dropped", byHand),
		}
	} else if c.how == keep {
		c.how = byModel
	}
	c.what = huh.NewText().Key("goal").Title("What do you want?").
		Placeholder("A script that sums sales.csv by month, and a README").
		ExternalEditor(false).Value(&c.goal).
		Validate(func(s string) error {
			if strings.TrimSpace(s) == "" {
				return errors.New("Say in a sentence or two what you want.")
			}
			return nil
		})
	c.where = newHinted("The work happens there. If it is not there yet, it is made.")
	c.who, c.ways = huh.NewSelect[string]().Key("how").Title("Who writes the steps?").Options(options...).Value(&c.how), len(options)
	c.form = huh.NewForm(huh.NewGroup(
		c.what,
		c.where.field.Key("dir").Title("In which folder?").
			Value(&c.dir).
			Validate(func(s string) error {
				switch p := fullPath(s, c.app.opt.Home, c.app.opt.Dir); p {
				case "":
					return errors.New("Name a folder, such as ~/my-first-task.")
				case "/", c.app.opt.Home:
					return errors.New("Not your whole home folder or disk: the model runs commands there. Take a folder inside it.")
				}
				return nil
			}),
		c.who,
	)).WithShowHelp(false).WithShowErrors(false).WithTheme(c.app.theme.huh()).WithKeyMap(formKeys())
	c.w = 0
}

func (c *create) title() string {
	switch c.stage {
	case editing:
		return "New task  2 of 3: the steps"
	case checking, placing:
		return "New task  3 of 3: checks"
	}
	return "New task  1 of 3"
}

func (c *create) typing() bool   { return c.stage == asking || c.stage == editing }
func (c *create) working() bool  { return c.stage == drafting || c.stage == checking }
func (c *create) tick() tea.Cmd  { return nil }
func (c *create) oneLine() bool  { return c.stage == asking && oneLiner(c.form) }
func (c *create) choosing() bool { return c.stage == asking && choosing(c.form) }

func (c *create) open() tea.Cmd {
	switch c.stage {
	case asking:
		return c.form.Init()
	case editing:
		return c.steps.Focus()
	}
	return nil
}

func (c *create) resize(w, h int) {
	if w == c.w && h == c.h {
		return
	}
	c.w, c.h = w, h
	hints(h >= 7, w, c.where)
	least := 1
	if h >= 7 {
		least = 2 // with one line, the text is out of sight as soon as it goes on to the next
	}
	about := ""
	if h >= 18 {
		about = "In your own words, or the path of a TASK.md that you have."
	}
	c.what.Description(about).Lines(max(least, min(6, h-13)))
	easy := 0
	if h >= 18 && c.how != keep { // which of the ways are for somebody who is no programmer
		easy = 1
		c.who.Description("The first two ways need no command from you.")
	} else {
		c.who.Description("")
	}
	c.who.Height(1 + easy + map[bool]int{true: 2, false: c.ways}[h < 14]) // the list scrolls in a low window: what is typed needs the room
	who := "Who writes the steps?"
	if h < 14 { // one or two of them are in sight there, and nothing said that there are more
		who += fmt.Sprintf(" (%d ways: ↑↓)", c.ways)
	}
	c.who.Title(who)
	c.form.WithWidth(w - 2).WithHeight(h)
	if c.form.GetFocusedField().GetKey() != "dir" {
		c.where.field.Value(&c.dir) // else it goes on showing the end that a narrower window had room for
	}
	c.form.Update(nil) // draws the fields again
	c.steps.SetWidth(w)
	c.steps.SetHeight(max(1, h))
	c.steps.SetStyles(c.app.theme.editor())
	if c.placeAsk != nil {
		c.placeAsk.WithWidth(w - 2)
		c.placeAsk.Update(nil)
	}
	c.showResults()
}

func (c *create) begin(s stage) (context.Context, int) {
	ctx, stop := context.WithCancel(context.Background())
	c.stage, c.stop, c.since, c.problem = s, stop, c.app.now(), ""
	c.job++
	return ctx, c.job
}

// work is a command that App.Close waits for.
func (c *create) work(do func() tea.Msg) tea.Cmd {
	jobs := &c.app.jobs
	jobs.Add(1)
	return to(c, func() tea.Msg {
		defer jobs.Done()
		return do()
	})
}

func (c *create) cancel() {
	if c.stop != nil {
		c.stop()
		c.stop = nil
	}
	c.job++
}

func (c *create) draft() tea.Cmd {
	ctx, job := c.begin(drafting)
	e, goal, dir := c.app.engine, strings.TrimSpace(c.goal), c.path()
	return c.work(func() tea.Msg {
		text, err := e.Draft(ctx, goal, dir)
		return draftMsg{job, clean(text), err}
	})
}

// task is the text that is tried and put in line.
func (c *create) task() string {
	if c.file != "" && c.steps.Value() == c.shown {
		return c.file
	}
	return withoutNotes(c.steps.Value())
}

func (c *create) check() tea.Cmd {
	if strings.TrimSpace(c.task()) == "" {
		c.problem = "There is nothing here yet. Write at least one line that says what you want."
		return nil
	}
	if strings.Contains(c.task(), example) {
		c.problem = "Replace “" + example + "” with your own first step."
		return nil
	}
	if strings.Contains(c.task(), exampleCheck) { // it would be tried as a command, and "a: command not found" is no answer for a newcomer
		c.problem = "Replace “" + exampleCheck + "” with your own command, or delete that line."
		return nil
	}
	ctx, job := c.begin(checking)
	e, text, dir := c.app.engine, c.task(), c.path()
	return c.work(func() tea.Msg {
		results, err := e.Check(ctx, text, dir)
		return checkMsg{job, results, err}
	})
}

func (c *create) edit(text string) tea.Cmd {
	c.stage = editing
	if text != "" {
		c.steps.SetValue(text)
		c.file, c.shown = "", ""
		c.steps.MoveToBegin()
	}
	return c.steps.Focus()
}

func (c *create) toPlace() tea.Cmd {
	place := "last"
	if kept, changed := c.ofModel(); kept && !changed { // proposed is what is never untrue, for somebody who only presses enter
		place = unsure
	}
	if c.problems() > 0 {
		place = "back" // what the note advises
	}
	return c.askPlace(place)
}

func (c *create) askPlace(place string) tea.Cmd {
	c.stage, c.place = placing, place
	ask := huh.NewSelect[string]().Key("place")
	if kept, _ := c.ofModel(); kept {
		ask.Title("Do these checks prove what you want?").Options(
			huh.NewOption("I can't tell: do the work, and I judge the result", unsure),
			huh.NewOption("Yes, they are right", "last"),
			huh.NewOption("No, I change them", "back"))
	} else {
		ask.Options(
			huh.NewOption("Put it in line", "last"),
			huh.NewOption("Put it first in line", "first"),
			huh.NewOption("Change the steps", "back"))
	}
	c.placeAsk = huh.NewForm(huh.NewGroup(ask.Value(&c.place))).WithShowHelp(false).WithShowErrors(false).WithTheme(c.app.theme.huh()).WithKeyMap(formKeys()).WithWidth(max(10, c.w-2))
	c.showResults()
	c.report.goTo(max(0, slices.IndexFunc(c.report.lines, func(l line) bool { return l.leadTone == bad })))
	return c.placeAsk.Init()
}

func (c *create) add() tea.Cmd {
	a, text, dir, first := c.app, c.task(), c.path(), c.place == "first"
	if c.place == unsure {
		text = engine.Unread(text)
	}
	a.doing, a.notice, c.problem = "Putting it in line", note{}, ""
	return to(c, func() tea.Msg {
		path, err := a.engine.SaveTask(text, dir)
		if err != nil {
			return addedMsg{0, err}
		}
		id, err := a.engine.Add(path, dir, first)
		return addedMsg{id, err}
	})
}

func (c *create) update(msg tea.Msg) tea.Cmd {
	a := c.app
	switch msg := msg.(type) {
	case snapshotMsg:
		return nil
	case draftMsg:
		if msg.job != c.job {
			return nil
		}
		c.stop = nil
		if msg.err != nil {
			if a.known() && !a.server.Up { // the command speaks of options that nobody sees here
				msg.err = errors.New(noServer(a.settings.URL, a.server, fromOther))
			}
			c.problem = "No steps came. " + sentence(msg.err) + " Then try again, or choose “I write them myself”."
			c.ask()
			return c.form.Init()
		}
		c.drafted = engine.Checks(msg.text)
		return c.edit(msg.text)
	case checkMsg:
		if msg.job != c.job {
			return nil
		}
		c.stop = nil
		c.results, c.tried = msg.results, msg.err == nil
		if msg.err != nil {
			c.problem = "The checks could not be tried: " + sentence(msg.err)
		}
		return c.toPlace()
	case addedMsg:
		return c.added(msg)
	case fileMsg:
		if c.stage != asking {
			return nil
		}
		if msg.err != nil {
			c.problem = sentence(msg.err)
			c.ask()
			return c.form.Init()
		}
		// The folder of the file, unless the person has said where: the work went on in the folder of the file, without a word. A file that
		// lies in the home folder itself keeps the folder that was proposed: no task can work in all of the home folder, and that was
		// said only at the very end, as "It is not in line".
		if folder := filepath.Dir(msg.path); c.dir == c.proposed && folder != a.opt.Home && folder != "/" {
			c.dir = homely(folder, a.opt.Home)
			c.proposed = c.dir
		}
		text, draft := engine.Read(msg.text)
		if c.drafted = nil; draft {
			c.drafted = engine.Checks(text)
		}
		cmd := c.edit(text)
		// The editor writes a tab as spaces. A file that holds nothing else that the editor does not show stays as it is.
		if clean(msg.raw) == strings.ReplaceAll(strings.ReplaceAll(strings.TrimPrefix(msg.raw, "\ufeff"), "\r\n", "\n"), "\t", "    ") {
			c.file, _ = engine.Read(msg.raw)
			c.shown = c.steps.Value()
		}
		return cmd
	case wishMsg:
		if c.stage != asking {
			return nil
		}
		return c.goOn()
	case talkedMsg:
		return c.talked(msg.err)
	case plannedMsg:
		return c.planned(msg)
	case folderMsg:
		if c.stage == asking {
			c.dir = homely(msg.path, a.opt.Home)
			c.ask()
			return tea.Batch(c.form.Init(), c.form.NextField())
		}
		return nil
	case tea.KeyPressMsg:
		if done, cmd := c.key(msg); done {
			return cmd
		}
	}
	switch c.stage {
	case asking:
		cmd := passOn(c.form, msg, "goal", "how")
		if c.form.State == huh.StateCompleted {
			return c.answered()
		}
		return cmd
	case editing:
		var cmd tea.Cmd
		c.steps, cmd = c.steps.Update(msg)
		return cmd
	case placing:
		cmd := passOn(c.placeAsk, msg, "place", "place")
		if c.placeAsk.State == huh.StateCompleted {
			if c.place == "back" {
				return c.edit("")
			}
			next := c.add()
			return tea.Batch(next, c.toPlaceAgain())
		}
		return cmd
	}
	return nil
}

// toPlaceAgain puts the question back, for the case that the task cannot be put in line.
func (c *create) toPlaceAgain() tea.Cmd {
	return c.askPlace(c.place)
}

// taskFile is the file that somebody names where the goal is asked, or "". "Write docs/README.md" is what they want, not a name; the
// command decides it the same way (namesAPlace).
func (c *create) taskFile() string {
	name := strings.TrimSpace(c.goal)
	if strings.ContainsAny(name, "\n\x00") || !strings.HasSuffix(strings.ToLower(name), ".md") || strings.Contains(name, " ") && !strings.ContainsAny(name, "/") {
		return ""
	}
	path := fullPath(name, c.app.opt.Home, c.app.opt.Dir)
	if strings.Contains(name, " ") && !filepath.IsAbs(name) && !strings.ContainsAny(name[:1], `~'"`) {
		if _, err := os.Stat(path); err != nil {
			if folder, err := os.Stat(filepath.Dir(path)); filepath.Dir(name) == "." || err != nil || !folder.IsDir() {
				return ""
			}
		}
	}
	return path
}

func (c *create) answered() tea.Cmd {
	c.problem = ""
	if path := c.taskFile(); path != "" && c.how != keep {
		name, home := strings.TrimSpace(c.goal), c.app.opt.Home
		return to(c, func() tea.Msg {
			info, err := os.Stat(path)
			if errors.Is(err, fs.ErrNotExist) && sentenceNamingAFile(name) {
				return wishMsg{}
			}
			if err == nil && (!info.Mode().IsRegular() || info.Size() > 1<<20) {
				err = errors.New("This is no task file: " + path)
			}
			var data []byte
			if err == nil {
				data, err = os.ReadFile(path)
			}
			return fileMsg{path, clean(string(data)), string(data), noFile(err, homely(path, home))}
		})
	}
	return c.goOn()
}

// noFile says why the file that was named is no task, in words for somebody who typed its name: "Stat /home/ada/nope/TASK.md: no such
// file or directory" stood there.
func noFile(err error, name string) error {
	var at *fs.PathError
	switch {
	case err == nil:
		return nil
	case errors.Is(err, fs.ErrNotExist):
		return errors.New("There is no file " + name + ". Look at the name again, or say in your own words what you want.")
	case errors.Is(err, fs.ErrPermission):
		return errors.New("You are not allowed to read " + name + ". Say in your own words what you want, or take another file.")
	case errors.As(err, &at):
		return errors.New(name + " cannot be read (" + at.Err.Error() + "). Say in your own words what you want, or take another file.")
	}
	return err
}

// sentenceNamingAFile: "Add a list to docs/guide.md" is a wish, also when it ends like a path. A path with spaces begins like one.
func sentenceNamingAFile(name string) bool {
	return strings.Contains(name, " ") && !slices.ContainsFunc([]string{"/", "~", "./", "../"}, func(p string) bool { return strings.HasPrefix(name, p) })
}

// goOn goes the chosen way with what was said.
func (c *create) goOn() tea.Cmd {
	switch c.how {
	case byTalk:
		e, goal, dir := c.app.engine, strings.TrimSpace(clean(c.goal)), c.path()
		cmd, err := e.Plan(goal, dir)
		c.ask()
		// The person comes back to the field they left, the choice: from the first field, "the same choice goes on" was three keys away.
		here := tea.Batch(c.form.Init(), c.form.NextField(), c.form.NextField())
		if err != nil {
			c.problem = sentence(err)
			return here
		}
		c.before = c.app.numbers()
		return tea.Batch(here, tea.ExecProcess(cmd, func(err error) tea.Msg { return pageMsg{c, talkedMsg{err}} }))
	case byHand:
		c.drafted = nil
		title, rest, _ := strings.Cut(strings.TrimSpace(clean(c.goal)), "\n")
		text := "# " + title + "\n"
		if rest = strings.TrimSpace(rest); rest != "" {
			text += "\n" + rest + "\n"
		}
		text += "\n" + notes + "## Steps\n"
		cmd := c.edit(text + "- [ ] " + example + "\n  check: `" + exampleCheck + "`\n")
		c.steps.MoveToEnd() // the cursor stands where the first words are to be written: a low window shows the step then, and not the notes
		for range 8 {
			if c.steps.Line() <= strings.Count(text, "\n") {
				break
			}
			c.steps.CursorUp()
		}
		c.steps.SetCursorColumn(len("- [ ] "))
		return cmd
	case keep:
		return c.edit("")
	}
	return c.draft()
}

// backFromTalk says that the other world is over: the talk of a plan is plain lines in the terminal, and the screen was gone for it.
const backFromTalk = "You are back from the talk."

// talked comes back from the talk of `untildone plan`, which has put the task in line when the person wanted that. The screen looks what
// the talk left behind: it said "Your plan is written. If it is not in the list, press n and give its file".
func (c *create) talked(err error) tea.Cmd {
	a := c.app
	var exit *exec.ExitError
	switch {
	case err == nil:
		e, dir, before := a.engine, c.path(), c.before
		if before == nil {
			before = a.numbers()
		}
		return to(c, func() tea.Msg {
			list, _ := e.Tasks()
			real := func(path string) string { // the line names the folder as it is, and the person may have come through a link
				if full, err := filepath.EvalSymlinks(path); err == nil {
					return full
				}
				return filepath.Clean(path)
			}
			for _, t := range slices.Backward(list) {
				if !before[t.ID] && real(t.Dir) == real(dir) && (t.Status == engine.Waiting || t.Status == engine.Running) {
					return plannedMsg{id: t.ID}
				}
			}
			if info, err := os.Stat(filepath.Join(dir, "TASK.md")); err == nil && info.Mode().IsRegular() {
				return plannedMsg{file: filepath.Join(dir, "TASK.md")}
			}
			return plannedMsg{}
		})
	case errors.As(err, &exit) && exit.ExitCode() == 130:
		a.say(plain, backFromTalk+" The plan is not finished, and your answers are kept: the same choice goes on with it.")
	default:
		c.problem = backFromTalk + " The plan was not made. Choose another way, or try it again."
	}
	return a.read(true)
}

// planned shows what the talk left behind where the person lands: the task in line has the cursor, and a plan that is not in line is one
// yes away from it.
func (c *create) planned(m plannedMsg) tea.Cmd {
	a := c.app
	if m.id == 0 && m.file == "" {
		a.say(warn, backFromTalk+" It ended without a plan: nothing was written. Choose a way again.")
		return a.read(true)
	}
	a.create = nil
	a.home.want = m.id
	cmd := tea.Batch(a.goTo(a.home), a.read(true)) // before the question: a question ends with its page
	if m.id != 0 {
		a.offerStart(fmt.Sprintf("%s Your plan is in line as task %d.", backFromTalk, m.id))
		return cmd
	}
	dir, kept := c.path(), "Your plan is kept in "+homely(m.file, a.opt.Home)+". To hand it in later, press n and give that path."
	a.ask = &question{text: backFromTalk + " Your plan is written, and it is not in line yet. Put it in line now?", yes: "put it in line",
		no: func() { a.say(plain, kept) },
		do: func() tea.Cmd {
			a.doing, a.notice = "Putting it in line", note{}
			return to(c, func() tea.Msg {
				id, err := a.engine.Add(m.file, dir, false)
				return addedMsg{id, err}
			})
		}}
	return cmd
}

func (c *create) added(msg addedMsg) tea.Cmd {
	a := c.app
	a.doing = ""
	if msg.err != nil {
		c.problem = "It is not in line: " + sentence(msg.err)
		if a.current != screen(c) { // a plan from a talk is put in line from the list
			a.say(bad, c.problem)
		}
		return a.read(true)
	}
	a.create = nil
	a.home.want = msg.id
	cmd := tea.Batch(a.goTo(a.home), a.read(true))
	a.offerStart("Your task is in line.") // after the page is left: a question ends with its page
	return cmd
}

func (c *create) key(msg tea.KeyPressMsg) (bool, tea.Cmd) {
	a := c.app
	k := msg.String()
	switch c.stage {
	case asking:
		switch k {
		case "esc":
			return true, a.goTo(a.home)
		case "ctrl+o":
			return true, a.goTo(newFolders(a, c, c.path()))
		}
	case drafting:
		if k == "esc" {
			c.cancel()
			c.ask()
			return true, c.form.Init()
		}
		return true, nil
	case editing:
		c.problem = ""
		switch k {
		case "esc":
			c.ask()
			return true, c.form.Init()
		case "ctrl+s":
			return true, c.check()
		}
	case checking:
		if k == "esc" {
			c.cancel()
			c.results, c.tried = nil, false
			return true, c.toPlace()
		}
		return true, nil
	case placing:
		if a.doing != "" {
			return true, nil
		}
		switch k {
		case "esc":
			return true, c.edit("")
		case "pgup", "pgdown":
			c.report.key(msg)
			return true, nil
		}
	}
	return false, nil
}

func (c *create) keys() []key.Binding {
	switch c.stage {
	case asking:
		// The keys of the field one is in: "ctrl+j new line" stood under a list of three choices, and nothing said that the arrows choose.
		leave, folders, back, help := bind("esc", "leave", "esc"), bind("ctrl+o", "folders", "ctrl+o"), bind("shift+tab", "back", "shift+tab"), c.app.helpKey()
		switch c.form.GetFocusedField().GetKey() {
		case "dir":
			return []key.Binding{bind("enter", "next", "enter"), leave, folders, back, help}
		case "how":
			return []key.Binding{bind("↑↓", "choose", "up", "down"), bind("enter", "go on", "enter"), leave, back, help}
		}
		return []key.Binding{bind("enter", "next", "enter"), leave, folders, bind("ctrl+j", "new line", "ctrl+j"), help}
	case drafting:
		return []key.Binding{bind("esc", "cancel", "esc")}
	case editing:
		return []key.Binding{bind("ctrl+s", "go on", "ctrl+s"), bind("esc", "back", "esc"), helpTyping}
	case checking:
		return []key.Binding{bind("esc", "skip this", "esc")}
	}
	keys := []key.Binding{bind("enter", "choose", "enter"), bind("esc", "back", "esc"), bind("↑↓", "move", "up", "down")}
	if len(c.report.lines) > c.report.h { // where it is not named, nobody finds it
		keys = slices.Insert(keys, 2, bind("pgdn", "more", "pgdown")) // behind the way back: in 40 columns one of them gives way to the help
	}
	return append(keys, helpKey)
}

func (c *create) note() note {
	if c.problem != "" {
		return note{bad, c.problem}
	}
	switch c.stage {
	case asking:
		if n := formError(c.form); n != "" {
			return note{bad, n}
		}
		if c.how == byTalk && c.form.GetFocusedField().GetKey() == "how" { // before the screen is gone, and not after
			return note{plain, "For the talk this screen steps aside: the model asks in plain lines, and you answer. It comes back when the talk is over, or when you type quit there."}
		}
		if c.steps.Value() != "" || c.goal == "" {
			return note{}
		}
		return note{dim, "What you wrote is kept when you leave this page."}
	case editing:
		return note{dim, "One “- [ ]” line per step. The command after “check:” decides whether a step is done, not the model."}
	case placing:
		if n := c.problems(); n > 0 {
			return note{warn, engine.Plural(n, "check") + " with a problem. Better change the steps first: a bad check lets bad work through."}
		}
		if n := c.together(); n != "" {
			return note{dim, "“" + n + "” works in the same folder. Tasks in one folder run one after the other."}
		}
		if c.place == unsure {
			return note{dim, "It ends as “not proven” until you have looked at the result and said that it is right."}
		}
		if kept, _ := c.ofModel(); kept && c.place == "last" {
			return note{dim, "When they pass, the result is called a SUCCESS. Nobody asks you again."}
		}
		if slices.ContainsFunc(c.results, func(r engine.CheckResult) bool { return r.Check != "" }) {
			return note{dim, "Every check was tried: it can run, and does not pass yet, as it should be before the work."}
		}
	}
	return note{}
}

func (c *create) together() string {
	for _, t := range c.app.tasks {
		if filepath.Clean(t.Dir) == c.path() && (t.Status == engine.Waiting || t.Status == engine.Running) {
			return cut(t.Goal, 40)
		}
	}
	return ""
}

func (c *create) problems() (n int) {
	for _, r := range c.results {
		if r.Problem != "" {
			n++
		}
	}
	return n
}

const unsure = "unsure"

// ofModel: a check that the model thought up is still there, and whether the person has changed or added one.
func (c *create) ofModel() (kept, changed bool) {
	now := engine.Checks(c.steps.Value())
	for _, check := range c.drafted {
		kept = kept || slices.Contains(now, check)
		changed = changed || !slices.Contains(now, check)
	}
	for _, check := range now {
		changed = changed || len(c.drafted) > 0 && !slices.Contains(c.drafted, check)
	}
	return kept, changed
}

// below is the room that the question needs under the checks.
func (c *create) below() int {
	if kept, _ := c.ofModel(); kept {
		return 4 + len(wrap("Do these checks prove what you want?", max(10, c.w-6)))
	}
	return 4
}

func (c *create) showResults() {
	if c.placeAsk == nil {
		return
	}
	c.report.resize(c.w, max(0, c.h-c.below()))
	lines := checkLines(c.results, c.tried, c.w)
	if kept, _ := c.ofModel(); kept && c.tried && c.h >= 14 {
		lines = append([]line{{text: " The model wrote these checks:", tone: dim}, {}}, lines...)
	}
	c.report.set(lines)
}

func checkLines(results []engine.CheckResult, tried bool, w int) []line {
	var out []line
	add := func(lead string, leadTone tone, text string, k tone) {
		for i, l := range wrap(clean(text), w-1-width(lead)) {
			if i > 0 {
				lead = strings.Repeat(" ", width(lead))
			}
			out = append(out, line{lead: lead, text: l, leadTone: leadTone, tone: k, cont: i > 0})
		}
	}
	if !tried {
		add(" ", plain, "The checks were not tried.", dim)
		return out
	}
	if len(results) == 0 {
		add(" ", plain, "There are no steps in it: the model will plan them itself when the work begins.", plain)
		return out
	}
	for _, r := range results {
		step := oneLine(r.Step)
		switch {
		case r.Problem != "":
			add(" ! ", bad, step, bold)
			add("   ", plain, "check: "+oneLine(r.Check), dim)
			add("   ", plain, oneLine(r.Problem), bad)
		case r.Check == "":
			add(" · ", dim, step, plain)
			add("   ", plain, "no check: the model will propose one, and the result is not proven then", dim)
		default:
			add(" · ", good, step, plain) // not ✓: that is a step that is done
			add("   ", plain, "check: "+oneLine(r.Check), dim)
		}
	}
	return out
}

func (c *create) view() string {
	a := c.app
	wait := func(head, text string) string {
		lines := []string{" " + a.spinner() + " " + a.theme.bold.Render(cut(head, c.w-12)) + "  " + a.theme.dim.Render(span(a.now().Sub(c.since))), ""}
		for _, l := range wrap(text, min(c.w-4, 76)) {
			lines = append(lines, "   "+l)
		}
		return strings.Join(lines, "\n")
	}
	switch c.stage {
	case asking:
		return indent(c.form.View())
	case drafting:
		text := "A small model needs a minute or a few. You can change everything afterwards."
		if a.running {
			text += " The queue is running too, so it takes longer now."
		}
		return wait("The model writes the steps", text)
	case editing:
		return c.steps.View()
	case checking:
		return wait("Trying every check", "Each check runs once, in "+shortPath(c.path(), a.opt.Home, 60)+". It should fail now, because nothing is done yet.")
	}
	view := c.report.view(a.theme)
	fill := max(0, c.report.h-strings.Count(view, "\n")-1)
	return view + strings.Repeat("\n", min(fill, 1)+1) + indent(c.placeAsk.View())
}

func indent(s string) string { return " " + strings.ReplaceAll(s, "\n", "\n ") }
