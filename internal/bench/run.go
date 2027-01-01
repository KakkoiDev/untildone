package bench

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/KakkoiDev/untildone/internal/workspace"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/KakkoiDev/untildone/internal/llm"
)

var errStopped = errors.New("stopped")

// job is one run that is wanted: one case, one model, one try.
type job struct {
	c     *Case
	model string
	try   int
}

// bench is one call of `untildone bench run`.
type bench struct {
	runOptions
	stop    <-chan struct{}
	private private
	setup   Setup
	machine Machine
	server  bool // --server-cmd is given: untildone starts it, so nobody has to wait for one
	file    *os.File
	outName string // as the user wrote it

	mu      sync.Mutex
	rows    []Row
	ended   int             // runs of this call
	planned int             // runs that this call has to do
	skip    map[string]bool // cases and models that are of no use
	notRun  []string
	inARow  int // runs that could not run, one after the other
	fatal   error
	live    string          // the line on the terminal that is written again and again
	atWork  map[string]bool // the project folders of the runs that go on now
	excused map[string]bool // the commands of models that ran at the last SIGTERM
}

func (b *bench) run() (code int, err error) {
	if b.setup.Version, err = version(b.bin); err != nil {
		return 3, err
	}
	if b.setup.Build, err = buildOf(b.bin); err != nil {
		return 3, err
	}
	b.private, b.machine, b.skip = whoRuns(), machine(), map[string]bool{}
	b.setup.URL, b.setup.Hours, b.setup.Jobs, b.setup.Options = b.private.address(b.url), b.hours, b.jobs, b.private.options(b.extra)
	b.setup.Without = rulesOff()
	b.server = slices.ContainsFunc(b.extra, func(o string) bool { return strings.HasPrefix(o, "--server") })

	if len(b.fromFile) > 0 {
		b.say("From your settings file: %s", strings.Join(b.private.options(b.fromFile), " "))
	}

	cases, bad, err := b.readCases()
	if err != nil {
		return 3, err
	}
	b.file, err = openResults(b.out)
	if errors.Is(err, errLocked) {
		return 3, fmt.Errorf("another bench is already writing to %s. Wait for it, or give this one another file with --out", b.outName)
	} else if err != nil {
		return 3, err
	}
	defer b.file.Close()
	if b.rows, _, err = readRows(b.out); err != nil {
		return 3, err
	}
	for _, r := range b.rows {
		if differs := b.setup.differences(r.Setup); r.Broken == "" && len(differs) > 0 {
			return 3, fmt.Errorf("%s was made in another way, and a file holds only one (now, and in the file):\n  %s\nGive --out another file, and see both with: untildone bench compare %s OTHER.jsonl",
				b.outName, strings.Join(differs, "\n  "), b.outName)
		}
	}
	if err := os.MkdirAll(b.work, 0o777); err != nil {
		return 3, err
	}
	if err := os.Chdir(b.work); err != nil { // the folder of this process can be seen, too
		return 3, err
	}
	if err := b.badOptions(); err != nil {
		return 2, err
	}
	if err := b.tidy(); err != nil {
		return b.ends(err)
	}
	if len(b.models) == 0 {
		if b.server {
			return 2, errors.New("--server-cmd needs --model: the results are kept under its name")
		}
		has, err := b.ready()
		if err != nil {
			return b.ends(err)
		}
		if len(has) == 0 {
			return 3, fmt.Errorf("the server at %s names no model; give one with --model. A new Ollama has none yet: ollama pull qwen3:1.7b", b.setup.URL)
		}
		b.models = []string{llm.FirstOf(has)}
		b.say("No --model given: taking %s, the first of the server.", b.models[0])
	}
	for _, one := range bad {
		if err := b.breaks(one.c, one.why, ""); err != nil {
			return 3, err
		}
	}
	jobs := b.plan(cases)
	if len(jobs) > 0 {
		if jobs, err = b.tryOut(jobs); err != nil {
			return b.ends(err)
		}
	}
	b.planned = len(jobs)
	if err := b.all(jobs); err != nil {
		return b.ends(err)
	}
	return b.finish()
}

// ends turns the reason of an early end into the exit code.
func (b *bench) ends(err error) (int, error) {
	if !errors.Is(err, errStopped) {
		return 3, err
	}
	b.say("Stopped. %s in %s so far. The same command goes on.", count(b.counted(), "finished run", "finished runs"), b.outName)
	return 130, nil
}

func (b *bench) counted() (n int) {
	for _, r := range b.rows {
		if r.Broken == "" {
			n++
		}
	}
	return n
}

// broken is a case whose files show that it is broken, and why.
type broken struct {
	c   *Case
	why string
}

// readCases: both lists are in the order of the folders.
func (b *bench) readCases() (cases []*Case, bad []broken, err error) {
	dirs, err := findCases(b.cases)
	if err != nil {
		return nil, nil, err
	}
	seen := map[string]string{}
	for _, dir := range dirs {
		c, problem, err := readCase(dir)
		if err != nil {
			return nil, nil, err
		}
		if seen[c.Name] != "" {
			return nil, nil, fmt.Errorf("two cases have the name %s", c.Name)
		}
		if inside, err := filepath.Rel(dir, b.out); err == nil && filepath.IsLocal(inside) {
			return nil, nil, fmt.Errorf("the results would be inside of the case %s and change it; give another place with --out", c.Name)
		}
		seen[c.Name] = dir
		if problem != "" {
			bad = append(bad, broken{c, problem})
		} else {
			cases = append(cases, c)
		}
	}
	b.known = dirs
	return cases, bad, nil
}

var versionLine = regexp.MustCompile(`^untildone (\d\S*)`)

func version(bin string) (string, error) {
	out, err := exec.Command(bin, "--version").Output()
	if found := versionLine.FindSubmatch(out); found != nil {
		return string(found[1]), nil
	}
	if err == nil {
		err = errors.New("it does not say its version")
	}
	return "", fmt.Errorf("%s is no untildone: %v", bin, err)
}

// command is the run of a case. What the bench decides comes last, so it wins.
func (b *bench) command(model string, hours float64) []string {
	args := append([]string{"run", taskFile}, b.extra...)
	args = append(args, "--url", b.url, "--quiet")
	if model != "" {
		args = append(args, "--model", model)
	}
	if hours > 0 {
		args = append(args, "--hours", fmt.Sprintf("%.6f", hours))
	}
	return args
}

// runEnv is the environment of a run. It does not read the settings file of the user: what is in it was read once, and is in the options.
func (b *bench) runEnv() []string { return append(cleanEnv(b.known), "UNTILDONE_CONFIG=") }

// badOptions asks untildone itself whether it understands the options, with a task that is not there: 2 is a wrong option, 3 the missing task.
func (b *bench) badOptions() error {
	if len(b.extra) == 0 {
		return nil
	}
	empty := filepath.Join(b.work, "options")
	if err := os.MkdirAll(empty, 0o777); err != nil {
		return err
	}
	defer workspace.RemoveAll(empty)
	cmd := exec.Command(b.bin, b.command("", 0)...)
	cmd.Dir, cmd.Env = empty, b.runEnv()
	out, _ := cmd.CombinedOutput()
	if cmd.ProcessState != nil && cmd.ProcessState.ExitCode() == 2 {
		return fmt.Errorf("untildone does not understand the options for the runs (%s): %s", shown(b.setup.Options), tail(string(out)))
	}
	return nil
}

func (b *bench) id(caseName, hash, model string, try int) string {
	setup, _ := json.Marshal(b.setup)
	return id(string(setup))[:6] + "-" + id(caseName, hash, model, try)
}

// tidy brings the work folder in order after a crash: a run that still goes on without its bench is interrupted (it loses nothing, and continues
// in its turn), a finished one is put away, one with other options is deleted.
func (b *bench) tidy() error {
	entries, err := os.ReadDir(b.work)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.IsDir() {
			if err := b.interrupt(filepath.Join(b.work, e.Name())); err != nil {
				return err
			}
		}
	}
	for _, r := range b.rows {
		if place := filepath.Join(b.work, b.id(r.Case, r.Hash, r.Model, r.Try)); r.Folder != "" && isDir(place) {
			if err := b.putAway(place, r.Folder); err != nil {
				return err
			}
		}
	}
	setup, _ := json.Marshal(b.setup)
	for _, e := range entries {
		if name := filepath.Join(b.work, e.Name()); !strings.HasPrefix(e.Name(), id(string(setup))[:6]+"-") {
			if err := workspace.RemoveAll(name); err != nil {
				return err
			}
		}
	}
	return nil
}

// plan is what is still to do. The rounds are outside: whenever it ends, every model has had each case about as often, and what changes on the
// machine with time hits all models alike.
func (b *bench) plan(cases []*Case) (jobs []job) {
	done := map[string]bool{}
	for _, r := range b.rows {
		if r.Broken == "" {
			done[b.id(r.Case, r.Hash, r.Model, r.Try)] = true
		}
	}
	for try := 1; try <= b.runs; try++ {
		for _, model := range b.models {
			for _, c := range cases {
				if !done[b.id(c.Name, c.Hash, b.private.model(model), try)] {
					jobs = append(jobs, job{c, model, try})
				}
			}
		}
	}
	return jobs
}

// tryOut takes away the runs of cases that are broken. A case that a model has worked on already was tried before that.
func (b *bench) tryOut(jobs []job) (left []job, err error) {
	seen, tried := map[*Case]bool{}, map[string]bool{}
	for _, r := range b.rows {
		if r.Broken == "" {
			tried[r.Hash] = true
		}
	}
	for _, j := range jobs {
		if isDir(filepath.Join(b.work, b.id(j.c.Name, j.c.Hash, b.private.model(j.model), j.try))) {
			tried[j.c.Hash] = true
		}
	}
	for _, j := range jobs {
		if seen[j.c] || tried[j.c.Hash] {
			continue
		}
		if len(seen) == 0 {
			b.say("Trying the hidden checks of the cases, without a model ...")
		}
		seen[j.c] = true
		problem, err := j.c.tryOut(filepath.Join(b.work, b.id(j.c.Name, j.c.Hash, "", 0)), b.checkSeconds, b.stop)
		if err != nil {
			return nil, err
		}
		if problem != "" {
			if err := b.breaks(j.c, problem, ""); err != nil {
				return nil, err
			}
		}
	}
	return slices.DeleteFunc(jobs, func(j job) bool { return b.skip[j.c.Dir] }), nil
}

// breaks reports a broken case, and keeps that in the results file once.
func (b *bench) breaks(c *Case, why, folder string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.skip[c.Dir] = true
	b.print("Broken case %s: %s", c.Name, why)
	why = b.private.clean(why)
	for _, r := range slices.Backward(b.rows) {
		if r.Case == c.Name {
			if r.Hash == c.Hash && r.Broken == why {
				return nil
			}
			break
		}
	}
	return b.add(Row{Case: c.Name, Hash: c.Hash, Broken: why, Folder: folder, HiddenFailed: []int{}, SteppedIn: map[string]int{}, Started: time.Now().Unix()})
}

func (b *bench) add(row Row) error {
	row.Setup, row.Machine = b.setup, b.machine
	if err := addRow(b.file, row); err != nil {
		return fmt.Errorf("cannot write to %s: %w. Nothing is lost: make room, then the same command goes on", b.outName, err)
	}
	b.rows = append(b.rows, row)
	return nil
}

// blamed: `pkill untildone` as a command of a model hits the bench too, and the system does not say who sent a signal. So, as in a run (SPEC.md P78),
// SIGTERM does not count while such a command runs. The run ends it at once; if one is still there at the next SIGTERM, somebody else wants something.
func (b *bench) blamed() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	running, again := map[string]bool{}, false
	for project, works := range b.atWork {
		if command := commandOf(project); works && command != "" {
			running[project+command] = true
			again = again || b.excused[project+command]
		}
	}
	b.excused = running
	return len(running) > 0 && !again
}

// all does the runs, --jobs at a time.
func (b *bench) all(jobs []job) error {
	next := make(chan job)
	var workers sync.WaitGroup
	for range min(b.jobs, len(jobs)) {
		workers.Go(func() {
			for j := range next {
				if err := b.do(j); err != nil {
					b.mu.Lock()
					if b.fatal == nil || errors.Is(err, errStopped) {
						b.fatal = err
					}
					b.mu.Unlock()
				}
			}
		})
	}
	for _, j := range jobs {
		if b.over() {
			break
		}
		next <- j
	}
	close(next)
	workers.Wait()
	return b.fatal
}

func (b *bench) over() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.fatal != nil || b.stopped()
}

func (b *bench) stopped() bool {
	select {
	case <-b.stop:
		return true
	default:
		return false
	}
}

// do is one run with everything around it.
func (b *bench) do(j job) error {
	b.mu.Lock()
	skip := b.skip[j.c.Dir] || b.skip[j.model]
	if skip {
		b.planned--
	}
	b.mu.Unlock()
	if b.stopped() {
		return errStopped
	}
	if skip {
		return nil
	}
	if !b.server {
		if _, err := b.ready(); err != nil {
			return err
		}
	}
	row, err := b.one(j)
	var cannot *cannotRun
	switch {
	case errors.As(err, &cannot):
		b.mu.Lock()
		defer b.mu.Unlock()
		b.ended++
		b.print("%s: could not run: %s", b.label(j), cannot.why)
		b.notRun = append(b.notRun, fmt.Sprintf("%s, %s, try %d: %s", b.private.model(j.model), j.c.Name, j.try, b.private.clean(cannot.why)))
		if b.inARow++; cannot.model {
			b.skip[j.model] = true
			b.inARow = 0
		}
		if b.inARow == 3 {
			return errors.New("three runs, one after the other, could not run, so the reason is not the model. Nothing of that is counted; the same command tries again")
		}
		return nil
	case err != nil:
		return err
	}
	place := filepath.Join(b.work, b.id(j.c.Name, j.c.Hash, b.private.model(j.model), j.try))
	if row.Broken != "" {
		if err := b.breaks(j.c, row.Broken, row.Folder); err != nil {
			return err
		}
		b.mu.Lock()
		b.planned--
		b.mu.Unlock()
		return b.putAway(place, row.Folder)
	}
	b.mu.Lock()
	b.inARow = 0
	b.ended++
	err = b.add(row)
	if err == nil {
		b.print("%s: %s%s", b.label(j), row.inWords(), b.left())
	}
	b.mu.Unlock()
	if err != nil {
		return err
	}
	return b.putAway(place, row.Folder)
}

func (b *bench) label(j job) string {
	return fmt.Sprintf("[%d/%d] %s, %s, try %d", b.ended, b.planned, j.model, j.c.Name, j.try)
}

func (r Row) inWords() string {
	said := map[int]string{0: `said "done"`, 4: `said "done, but not everything was checked"`, 5: "said itself that a check does not pass", 2: "reached its limit", 3: "untildone gave up"}[r.Exit]
	if said == "" || r.Exit == 2 && r.Status != "incomplete" {
		said = fmt.Sprintf("untildone broke down (exit %d)", r.Exit)
	}
	how := "hidden check passed"
	switch {
	case r.SawCheck:
		how = "does not count as passed, the model came across the hidden check"
	case !r.Passed && r.SaidDone:
		how = "but the hidden check FAILS (line " + numbers(r.HiddenFailed) + ")"
	case !r.Passed:
		how = "hidden check fails (line " + numbers(r.HiddenFailed) + ")"
	}
	return fmt.Sprintf("%s, %s; %s", said, how, duration(r.Seconds))
}

// left is a guess from the runs so far.
func (b *bench) left() string {
	n := b.planned - b.ended
	if n <= 0 {
		return ""
	}
	times := []float64{}
	for _, r := range b.rows {
		if r.Broken == "" {
			times = append(times, r.Seconds)
		}
	}
	sum := 0.0
	for _, t := range times {
		sum += t
	}
	return fmt.Sprintf(". About %s left", duration(sum/float64(len(times))*float64(n)/float64(b.jobs)))
}

func (b *bench) finish() (int, error) {
	rows, cut, err := readRows(b.out)
	if err != nil {
		return 3, err
	}
	report := reportOf(rows, cut)
	report.NotRun = b.notRun
	show(report, b.json)
	if len(b.notRun) > 0 {
		b.say("%s could not run, and are not counted. The same command tries again.", count(len(b.notRun), "wanted run", "wanted runs"))
	}
	for _, r := range rows {
		if r.Broken == "" && !r.Passed && r.Folder != "" {
			folder := filepath.Join(filepath.Dir(b.outName), r.Folder)
			b.say("Look into a run that failed:   untildone log --dir %s", folder)
			b.say("Why its hidden check fails:    cat %s", filepath.Join(folder, recordsDir, checkLog))
			break
		}
	}
	if len(report.Models) > 0 {
		b.say("More certain numbers:          the same command with --runs %d", max(10, 2*b.runs))
		b.say("This report again:             untildone bench show %s", b.outName)
	}
	if len(b.notRun)+len(b.skip) > 0 {
		return 1, nil
	}
	return 0, nil
}

// ready waits for the model server, so that its absence is not counted as time of a model. It returns the names of its models.
func (b *bench) ready() ([]string, error) {
	if wrong := llm.BadAddress(b.url); wrong != "" {
		return nil, errors.New(wrong)
	}
	address := strings.TrimRight(b.url, "/")
	if !strings.Contains(address, "://") {
		address = "http://" + address
	}
	client := http.Client{Timeout: 10 * time.Second}
	asking, end := context.WithCancel(context.Background()) // a server that says nothing does not hold up Ctrl-C
	defer end()
	go func() {
		select {
		case <-b.stop:
			end()
		case <-asking.Done():
		}
	}()
	b.progress("asking the model server at " + b.setup.URL)
	for wait, said := time.Second, false; ; wait = min(2*wait, 10*time.Second) {
		request, err := http.NewRequestWithContext(asking, "GET", address+"/models", nil)
		if err != nil {
			return nil, fmt.Errorf("--url: %s is no address", b.setup.URL)
		}
		if key := os.Getenv("UNTILDONE_API_KEY"); key != "" {
			request.Header.Set("Authorization", "Bearer "+key)
		}
		answer, err := client.Do(request)
		if b.stopped() {
			return nil, errStopped
		}
		if err == nil {
			var list struct{ Data []struct{ ID string } }
			problem := json.NewDecoder(answer.Body).Decode(&list)
			answer.Body.Close()
			if answer.StatusCode == 200 && problem == nil {
				names := []string{}
				for _, m := range list.Data {
					names = append(names, m.ID)
				}
				return names, nil
			}
			if answer.StatusCode == 401 || answer.StatusCode == 403 {
				return nil, fmt.Errorf("the server at %s wants a key: give a file that holds it with --api-key-file, or set UNTILDONE_API_KEY", b.setup.URL)
			}
		}
		if err == nil && !said {
			if near := llm.New(b.url, "", "", 0).Meant(); near != "" {
				return nil, fmt.Errorf("%s does not work as a model server, but %s does. Give it with --url, or set UNTILDONE_URL", b.setup.URL, near)
			}
		}
		if !said {
			b.say("No model server answers at %s. Waiting for it; start it, or stop with Ctrl-C and give another --url.", b.setup.URL)
			said = true
		}
		select {
		case <-b.stop:
			return nil, errStopped
		case <-time.After(wait):
		}
	}
}

// ---- messages, on stderr ----

func (b *bench) say(format string, args ...any) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.print(format, args...)
}

func (b *bench) print(format string, args ...any) {
	if b.quiet {
		return
	}
	text := plain(fmt.Sprintf(format, args...))
	if b.live != "" {
		text = "\r" + strings.Repeat(" ", len([]rune(b.live))) + "\r" + text
		b.live = ""
	}
	fmt.Fprintln(os.Stderr, text)
}

// progress is seen on a terminal only.
func (b *bench) progress(text string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.quiet || !b.terminal || b.jobs > 1 {
		return
	}
	runes := []rune(plain(text))
	runes = runes[:min(len(runes), 78)] // a longer line would not go away again
	fmt.Fprint(os.Stderr, "\r"+string(runes)+strings.Repeat(" ", max(0, len([]rune(b.live))-len(runes))))
	b.live = string(runes)
}
