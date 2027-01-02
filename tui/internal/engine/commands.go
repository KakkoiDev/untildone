package engine

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"github.com/KakkoiDev/untildone/internal/task"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/google/shlex"
)

const (
	install = "go install github.com/KakkoiDev/untildone/cmd/untildone@latest"
	update  = "go install github.com/KakkoiDev/untildone/cmd/untildone@latest"
)

// command finds untildone: $UNTILDONE_BIN, the PATH, or ~/.local/bin, which not every shell looks into.
func (l *Local) command() ([]string, error) {
	words := []string{"untildone"}
	if l.bin != "" {
		words = []string{l.bin} // a path may have spaces in it
		if _, err := exec.LookPath(l.bin); err != nil {
			if words, err = shlex.Split(l.bin); err != nil || len(words) == 0 {
				return nil, fmt.Errorf("UNTILDONE_BIN cannot be understood: %s", l.bin)
			}
		}
	}
	path, err := exec.LookPath(words[0])
	if err != nil && l.bin == "" {
		path, err = exec.LookPath(filepath.Join(l.home, ".local", "bin", "untildone"))
	}
	if err != nil && l.bin != "" {
		return nil, fmt.Errorf("the command in UNTILDONE_BIN is not there or cannot be run: %s", l.bin)
	}
	if err != nil {
		return nil, errors.New("untildone itself is not installed, or not found on the PATH. Install it with: " + install)
	}
	if path, err = filepath.Abs(path); err != nil {
		return nil, err
	}
	words[0] = path
	return words, nil
}

func (l *Local) prepare(ctx context.Context, args ...string) (*exec.Cmd, error) {
	words, err := l.command()
	if err != nil {
		return nil, err
	}
	for _, arg := range args {
		if strings.ContainsRune(arg, 0) {
			return nil, errors.New("the text has a character in it that cannot be handed over (NUL)")
		}
	}
	cmd := exec.CommandContext(ctx, words[0], append(words[1:], args...)...)
	cmd.Env = append(os.Environ(), "UNTILDONE_QUEUE="+l.queue)
	return cmd, nil
}

// run waits for a short command. It returns what it printed and its exit code; an error only when it could not run or was stopped.
func (l *Local) run(ctx context.Context, args ...string) (string, int, error) {
	cmd, err := l.prepare(ctx, args...)
	if err != nil {
		return "", 0, err
	}
	out := &tail{}
	cmd.Stdout, cmd.Stderr = out, out
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}                   // Ctrl-C in the terminal is for the screen alone
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGINT) } // it ends what it has started
	cmd.WaitDelay = 3 * time.Second
	err = cmd.Run()
	if ctx.Err() != nil {
		return "", 0, ctx.Err()
	}
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) && !errors.Is(err, exec.ErrWaitDelay) {
		if errors.Is(err, syscall.E2BIG) {
			return "", 0, errors.New("the text is too long to be handed over; put it in a file and give the name of the file")
		}
		return "", 0, fmt.Errorf("untildone cannot be started: %w", err)
	}
	return strings.ToValidUTF8(string(out.data), "\uFFFD"), cmd.ProcessState.ExitCode(), nil
}

// tail keeps the end of what a program prints.
type tail struct{ data []byte }

func (t *tail) Write(p []byte) (int, error) {
	t.data = append(t.data, p...)
	if most := 4 << 20; len(t.data) > 2*most {
		t.data = append([]byte(nil), t.data[len(t.data)-most:]...)
	}
	return len(p), nil
}

// failure makes a sentence of what a command printed before it failed.
func failure(output string, code int) error {
	if code < 0 {
		return errors.New("untildone was killed before it was done; perhaps the machine ran out of memory")
	}
	var lines []string
	for line := range strings.Lines(output) {
		// Which model a command takes when none was chosen is a note and no reason, and it names an option that the screen does not have.
		if line = oneLine(line); line != "" && !strings.HasPrefix(line, "No --model given:") {
			lines = append(lines, line)
		}
	}
	if len(lines) == 0 {
		return fmt.Errorf("untildone ended with exit code %d and said nothing", code)
	}
	last := lines[len(lines)-1]
	if strings.Contains(output, "Traceback (most recent call last)") {
		return fmt.Errorf("untildone has failed: %s", clip(last, 300))
	}
	if code == 2 && strings.Contains(last, "error:") { // it does not know the command or an option
		return fmt.Errorf("the installed untildone does not understand this screen (%s). Update it with: %s", clip(last, 200), update)
	}
	return errors.New(clip(strings.Join(lines[max(0, len(lines)-3):], " "), 400))
}

func (l *Local) Version() (string, error) {
	ctx, stop := context.WithTimeout(context.Background(), 30*time.Second)
	defer stop()
	out, code, err := l.run(ctx, "--version")
	if errors.Is(err, context.DeadlineExceeded) {
		return "", errors.New("untildone does not answer")
	}
	if err != nil {
		return "", err
	}
	if text := clip(out, 80); code == 0 && regexp.MustCompile(`^untildone \d`).MatchString(text) {
		return text, nil
	}
	if code == 2 { // an unknown option: every release before the first with a screen
		return "", errors.New("the installed untildone is too old for this screen. Update it with: " + update)
	}
	if code == 0 {
		return "", fmt.Errorf("this is not untildone: %s", clip(out, 160))
	}
	return "", failure(out, code)
}

// place makes a full path of a folder that a person typed, and refuses those the engine refuses.
func (l *Local) place(dir string) (string, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return "", errors.New("choose a project folder first")
	}
	if dir == "~" || strings.HasPrefix(dir, "~/") {
		dir = l.home + dir[1:]
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	real := func(path string) string {
		if full, err := filepath.EvalSymlinks(path); err == nil {
			return full
		}
		return path
	}
	if real(dir) == "/" || real(dir) == real(l.home) {
		return "", errors.New("the model runs commands in this folder, so it cannot be your home folder or /. Choose a project folder")
	}
	if info, err := os.Stat(dir); err == nil && !info.IsDir() {
		return "", fmt.Errorf("%s is a file, not a folder", dir)
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", problem(dir, err)
	}
	return dir, nil
}

// aside gives a temporary folder, and the folder to look at: the project, or an empty one while the project does not exist.
func (l *Local) aside(dir string) (temp, look string, err error) {
	if dir, err = l.place(dir); err != nil {
		return "", "", err
	}
	if temp, err = os.MkdirTemp("", "untildone-tui-"); err != nil {
		return "", "", problem(os.TempDir(), err)
	}
	if _, err := os.Stat(dir); err == nil {
		return temp, dir, nil
	}
	look = filepath.Join(temp, "project")
	return temp, look, os.Mkdir(look, 0o755)
}

func (l *Local) Draft(ctx context.Context, goal, dir string) (string, error) {
	if goal = strings.TrimSpace(goal); goal == "" {
		return "", errors.New("say first what you want")
	}
	temp, look, err := l.aside(dir)
	if temp != "" {
		defer os.RemoveAll(temp)
	}
	if err != nil {
		return "", err
	}
	file := filepath.Join(temp, "TASK.md")
	args := append([]string{"draft", "--out=" + file, "--dir=" + look}, append(l.options(), positional(goal)...)...)
	out, code, err := l.run(ctx, args...)
	if err != nil {
		return "", err
	}
	if code != 0 {
		return "", failure(out, code)
	}
	data, err := readAll(file, 4<<20)
	return draftNote.ReplaceAllString(strings.ToValidUTF8(string(data), "\uFFFD"), ""), err
}

// Unread puts the line back that says so, for a person who cannot tell whether the checks are right.
func Unread(markdown string) string {
	const line = "<!-- untildone draft: the model thought up these checks. Read them, and take this line out when they are right. -->\n"
	if at := regexp.MustCompile(`(?m)^##? .*[Ss]teps`).FindStringIndex(markdown); at != nil {
		return markdown[:at[0]] + line + "\n" + markdown[at[0]:]
	}
	return strings.TrimRight(markdown, "\n") + "\n\n" + line
}

// Checks are the checks of the steps, read as a run reads them: "Check:", "**Check:**" and a command on the next line are checks
// too. A screen that missed one of the model's took the line of the draft out, and nobody had vouched for it.
func Checks(markdown string) (out []string) {
	_, steps := task.ParseMarkdown(markdown)
	for _, step := range steps {
		if step.Check != "" {
			out = append(out, step.Check)
		}
	}
	return out
}

// Read takes it out, and says whether it was there.
func Read(markdown string) (string, bool) {
	return draftNote.ReplaceAllString(markdown, ""), draftNote.MatchString(markdown)
}

// draftNote says that nobody has read the checks of this TASK.md (P711). It is not shown in the editor: the last page asks.
var draftNote = regexp.MustCompile(`(?m)^<!-- untildone draft:.*\n\n?`)

func positional(text string) []string {
	if strings.HasPrefix(text, "-") {
		return []string{"--", text}
	}
	return []string{text}
}

func (l *Local) Check(ctx context.Context, markdown, dir string) ([]CheckResult, error) {
	temp, look, err := l.aside(dir)
	if temp != "" {
		defer os.RemoveAll(temp)
	}
	if err != nil {
		return nil, err
	}
	file := filepath.Join(temp, "TASK.md")
	if err := os.WriteFile(file, []byte(markdown), 0o600); err != nil {
		return nil, problem(file, err)
	}
	if goal, steps := parseTask(markdown); goal == "" && len(steps) == 0 {
		return nil, errors.New("the task is empty; say what you want")
	}
	out, code, err := l.run(ctx, "check", "--dir="+look, file)
	if err != nil {
		return nil, err
	}
	if code < 0 || code > 1 || strings.Contains(out, "\nTraceback (most recent call last)") || strings.HasPrefix(out, "Traceback") {
		return nil, failure(out, code)
	}
	said, _ := task.ReadText(file) // as the command read it
	_, steps := task.ParseMarkdown(said)
	return checksIn(out, steps...), nil
}

var summary = regexp.MustCompile(`^\d+ steps?, `)

// checksIn reads what `untildone check` prints: "1. text", then indented "check: command", "PROBLEM: reason" and the like.
// steps are those that it read: a check of several lines is printed as it is, and only they tell where it ends. A person was asked whether the
// checks prove what they want, and saw the first line of each; a line "2. ..." in a check was taken for the next step.
func checksIn(output string, steps ...task.Item) []CheckResult {
	var list []CheckResult
	in := false // inside a reason, which may have several lines
	for output != "" {
		if n := len(list) - 1; n >= 0 && n < len(steps) && list[n].Check == "" && steps[n].Check != "" {
			whole := strings.ToValidUTF8(steps[n].Check, "\uFFFD")
			if rest, ok := strings.CutPrefix(output, "   check: "+whole+"\n"); ok {
				list[n].Check, output = whole, rest
				continue
			}
		}
		line, rest, _ := strings.Cut(output, "\n")
		output = rest
		line = strings.TrimRight(line, "\r\n")
		next := strconv.Itoa(len(list)+1) + ". "
		var now *CheckResult
		if len(list) > 0 {
			now = &list[len(list)-1]
		}
		switch text := strings.TrimSpace(line); {
		case strings.HasPrefix(line, next):
			list, in = append(list, CheckResult{Step: strings.TrimPrefix(line, next)}), false
		case now == nil:
		case strings.HasPrefix(line, "   check: ") && now.Check == "":
			now.Check = strings.TrimPrefix(text, "check: ")
		case strings.HasPrefix(line, "   PROBLEM: ") && !in:
			now.Problem, in = strings.TrimSpace(now.Problem+"\n"+strings.TrimPrefix(text, "PROBLEM: ")), true
		case strings.HasPrefix(line, "   note: ") && now.Problem == "": // files of the person are gone: nothing on the screen said so
			now.Problem = strings.TrimPrefix(text, "note: ")
		case summary.MatchString(line):
			in = false
		case in && text != "":
			now.Problem += "\n" + text
		}
	}
	return list
}

const longestPath = 249 // the engine takes a longer one for the text of a goal

func (l *Local) SaveTask(markdown, dir string) (string, error) {
	dir, err := l.place(dir)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(markdown) == "" {
		return "", errors.New("the task is empty; say what you want")
	}
	if !strings.HasSuffix(markdown, "\n") {
		markdown += "\n"
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", problem(dir, err)
	}
	for n := 1; n < 10000; n++ {
		path := filepath.Join(dir, "TASK.md")
		if n > 1 {
			path = filepath.Join(dir, fmt.Sprintf("TASK-%d.md", n))
		}
		if utf8.RuneCountInString(path) > longestPath {
			return "", fmt.Errorf("the path of this folder is too long for untildone (at most %d characters)", longestPath-len("/TASK.md"))
		}
		if have, err := stat(path); err == nil && have != nil && have.Size() == int64(len(markdown)) {
			if data, err := readAll(path, have.Size()); err == nil && string(data) == markdown {
				return path, nil
			}
		}
		file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", problem(path, err)
		}
		_, err = file.WriteString(markdown)
		if err = cmp.Or(err, file.Close()); err != nil {
			_ = os.Remove(path)
			return "", problem(path, err)
		}
		return path, nil
	}
	return "", fmt.Errorf("there are too many TASK files in %s", dir)
}

var lined = regexp.MustCompile(`(?m)^task (\d+) `)

func (l *Local) Add(goalOrFile, dir string, first bool) (int, error) {
	dir, err := l.place(dir)
	if err != nil {
		return 0, err
	}
	what := strings.TrimSpace(goalOrFile)
	if what == "" {
		return 0, errors.New("say first what you want")
	}
	if len(what) < 4096 && !strings.Contains(what, "\n") {
		if info, err := stat(what); err == nil && info != nil {
			if what, err = filepath.Abs(what); err != nil {
				return 0, err
			}
			if utf8.RuneCountInString(what) > longestPath {
				return 0, fmt.Errorf("the path of this file is too long for untildone (at most %d characters)", longestPath)
			}
		}
	}
	args := []string{"queue", "add", "--dir=" + dir}
	if first {
		args = append(args, "--first")
	}
	ctx, stop := context.WithTimeout(context.Background(), time.Minute)
	defer stop()
	out, code, err := l.run(ctx, append(args, positional(what)...)...)
	if err != nil {
		return 0, err
	}
	if found := lined.FindStringSubmatch(out); code == 0 && found != nil {
		return strconv.Atoi(found[1])
	}
	return 0, failure(out, code)
}

func (l *Local) Remove(id int) error {
	list, _ := l.Tasks()
	for _, t := range list {
		if t.ID == id && t.Status == Running {
			return fmt.Errorf("task %d is being worked on now. Stop the queue first", id)
		}
	}
	ctx, stop := context.WithTimeout(context.Background(), time.Minute)
	defer stop()
	out, code, err := l.run(ctx, "queue", "remove", strconv.Itoa(id))
	if err != nil {
		return err
	}
	if code == 1 && !strings.Contains(out, "Traceback") {
		return fmt.Errorf("task %d is not in line any more", id)
	}
	if code != 0 {
		return failure(out, code)
	}
	return nil
}

func (l *Local) Move(id int, place string) error {
	ctx, stop := context.WithTimeout(context.Background(), time.Minute)
	defer stop()
	out, code, err := l.run(ctx, "queue", "move", strconv.Itoa(id), place)
	if err == nil && code != 0 {
		err = failure(out, code)
	}
	return err
}

func (l *Local) Rework(id int, said string, step int, check string) error {
	args := []string{"queue", "rework", strconv.Itoa(id)}
	if step > 0 {
		args = append(args, "--step="+strconv.Itoa(step))
	}
	if check = strings.TrimSpace(check); check != "" {
		args = append(args, "--check="+check)
	}
	if said = strings.TrimSpace(said); said != "" {
		args = append(args, positional(said)...)
	}
	ctx, stop := context.WithTimeout(context.Background(), time.Minute)
	defer stop()
	out, code, err := l.run(ctx, args...)
	if err == nil && code != 0 {
		err = failure(out, code)
	}
	return err
}

func (l *Local) Accept(id int) error {
	ctx, stop := context.WithTimeout(context.Background(), time.Minute)
	defer stop()
	out, code, err := l.run(ctx, "queue", "rework", strconv.Itoa(id), "--accept")
	if err == nil && code != 0 {
		err = failure(out, code)
	}
	return err
}

// talk is the talk of a plan in the terminal of the screen. It is another world than the screen, plain lines and questions to answer with
// words, so its first line says where the screen has gone and how to get it back. It waits for a key after a mistake: the screen comes back
// at once, and nobody could read it.
const talk = `printf '%s\n' 'untildone: the screen steps aside for the talk about your plan.' 'It comes back when the talk is over. To leave the talk before that, type: quit' ''; "$@"; code=$?; case $code in 0|130) ;; *) printf '\nPress enter to go back to the screen. '; read -r line;; esac; exit $code`

func (l *Local) Plan(goal, dir string) (*exec.Cmd, error) {
	dir, err := l.place(dir)
	if err != nil {
		return nil, err
	}
	args := append([]string{"plan", "--dir=" + dir}, l.options()...)
	if off := l.Settings().NoSearch; off {
		args = append(args, "--no-search")
	} else if l.given().NoSearch { // switched on here, against the environment or the file
		args = append(args, "--search=auto")
	}
	cmd, err := l.prepare(context.Background(), append(args, positional(goal)...)...)
	if err != nil {
		return nil, err
	}
	shell := exec.Command("/bin/sh", append([]string{"-c", talk, "sh"}, cmd.Args...)...)
	shell.Env = cmd.Env
	return shell, nil
}

func (l *Local) logPath() string { return filepath.Join(l.folder, "queue.log") }

// StartQueue returns when the runner has shown itself, or with the reason why it did not.
func (l *Local) StartQueue() error {
	l.runner.Lock()
	defer l.runner.Unlock()
	if l.queueRunning() {
		return nil
	}
	list, err := l.Tasks()
	if err != nil {
		return err
	}
	open := false
	for _, t := range list {
		if t.Status == Running && t.Project.Alive { // a second one in the same folder would count as an error of the task
			return fmt.Errorf("task %d is still being worked on, although its queue was killed. Start the queue again when it has ended", t.ID)
		}
		open = open || t.Status == Waiting || t.Status == Running
	}
	if !open {
		return errors.New("nothing is waiting in line. Add a task first")
	}
	s := l.Settings()
	args := append([]string{"queue", "run", "--slice=" + strconv.FormatFloat(s.Hours, 'f', -1, 64)}, l.options()...)
	if s.ServerCmd != "" || l.fromUser("server-cmd") != "" { // empty: chosen here, against the file
		args = append(args, "--server-cmd="+s.ServerCmd)
	}
	cmd, err := l.prepare(context.Background(), args...)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(l.folder, 0o755); err != nil {
		return problem(l.folder, err)
	}
	if l.own {
		cmd.Dir = l.folder // not where the screen was opened: that folder may go away
	}
	if info, err := stat(l.logPath()); err == nil && info != nil && info.Size() > 5<<20 {
		_ = os.Rename(l.logPath(), l.logPath()+".old")
	}
	log, err := os.OpenFile(l.logPath(), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return problem(l.logPath(), err)
	}
	defer log.Close()
	fmt.Fprintf(log, "\n== %s started by the screen\n", time.Now().Format("2006-01-02 15:04:05"))
	from, _ := log.Seek(0, io.SeekEnd)
	cmd.Stdout, cmd.Stderr = log, log
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} // the end of the screen, its terminal and its shell does not reach it
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("untildone cannot be started: %w", err)
	}
	ended := make(chan error, 1)
	go func() { ended <- cmd.Wait() }()
	pid := cmd.Process.Pid
	for range 1500 {
		if held(l.runningPath(), func() bool { return pidIn(l.runningPath()) == pid }) {
			return nil
		}
		select {
		case <-ended:
			out := l.logSince(from)
			switch code := cmd.ProcessState.ExitCode(); {
			case strings.Contains(out, "already running"), code >= 0 && code <= 1 && !strings.Contains(out, "Traceback"):
				return nil // another one was faster, or it is through already
			default:
				return fmt.Errorf("the queue did not start: %w", failure(out, code))
			}
		case <-time.After(20 * time.Millisecond):
		}
	}
	return fmt.Errorf("the queue was started, but shows no sign of life. See %s", l.logPath())
}

func (l *Local) logSince(from int64) string {
	file, err := os.Open(l.logPath())
	if err != nil {
		return ""
	}
	defer file.Close()
	data, _ := io.ReadAll(io.NewSectionReader(file, from, 1<<20))
	return string(bytes.ToValidUTF8(data, []byte("\uFFFD")))
}

// StopQueue returns when the runner has ended. It lets the task save its state first, which can take a while.
func (l *Local) StopQueue() error {
	l.runner.Lock()
	defer l.runner.Unlock()
	if !l.queueRunning() {
		list, _ := l.Tasks()
		if !slices.ContainsFunc(list, Task.Orphan) {
			return nil
		}
	}
	ctx, stop := context.WithTimeout(context.Background(), 90*time.Second)
	defer stop()
	out, code, err := l.run(ctx, "queue", "stop")
	if errors.Is(err, context.DeadlineExceeded) {
		return errors.New("the queue does not stop; try again in a minute")
	}
	if err != nil {
		return err
	}
	if code != 0 {
		return failure(out, code)
	}
	return nil
}
