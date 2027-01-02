package supervisor

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/KakkoiDev/untildone/internal/proc"
	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// The test program is also the stand-in worker, and the model server.
func TestMain(m *testing.M) {
	if script := os.Getenv("STAND_IN"); script != "" && len(os.Args) > 1 {
		if os.Args[1] == "serve" {
			serve(os.Args[2], os.Args[3])
		}
		standIn(strings.Fields(script), os.Args[2], os.Args[3])
	}
	os.Exit(m.Run())
}

// standIn does one word of the script each time a worker starts; the last word again and again.
func standIn(script []string, folder, supervisor string) {
	store, _ := task.Open(folder)
	count := filepath.Join(store.Dir, "starts")
	before, _ := os.ReadFile(count)
	os.WriteFile(count, append(before, 'x'), 0o666)
	word, arg, _ := strings.Cut(script[min(len(before), len(script)-1)], "=")
	parent, _ := strconv.Atoi(supervisor)
	heart := proc.NewHeart(filepath.Join(store.Dir, "heartbeat.json")).For(parent)
	number, _ := strconv.Atoi(arg)
	switch word {
	case "exit":
		os.Exit(number)
	case "crash": // after it said that it lives
		heart.Beat(60, "model")
		panic("on purpose")
	case "turn": // some progress, and then a crash
		heart.Beat(60, "model")
		store.State.Turns++
		store.Save()
		os.Exit(1)
	case "freeze": // with a command that is still running
		child, _ := proc.Start(func() *exec.Cmd { return proc.Command("", "sleep", "300") }, 1, nil)
		os.WriteFile(filepath.Join(store.Dir, "child"), []byte(strconv.Itoa(child.Process.Pid)), 0o666)
		heart.OnChild(child.Process.Pid)
		heart.Beat(0, "stuck")
		time.Sleep(5 * time.Minute)
	case "wipe": // and leave a process that is in no group of ours
		child := proc.Command("", "sleep", "300")
		child.Env = append(os.Environ(), proc.InFolder(folder).Env())
		child.Start()
		os.RemoveAll(store.Dir)
		task.WriteJSON(filepath.Join(folder, "stray"), child.Process.Pid)
		os.Exit(1)
	case "pipe": // a command put a named pipe where one of our files was, and is still running
		path := filepath.Join(store.Dir, arg)
		os.Remove(path)
		syscall.Mkfifo(path, 0o666)
		heart.Beat(60, "tool")
		time.Sleep(300 * time.Millisecond)
		os.Exit(1)
	case "damage":
		os.WriteFile(store.Path, []byte("{"), 0o666)
		os.Exit(1)
	case "sick":
		for range 40 {
			heart.Beat(60, "sick")
			time.Sleep(50 * time.Millisecond)
		}
		os.Exit(0)
	case "waits": // for a server that loads, 50 times 0.1 s. On a slow machine of GitHub a beat of 0.5 s was over before the next one
		for range 50 {
			heart.Beat(2, "sick")
			time.Sleep(100 * time.Millisecond)
		}
		os.Exit(0)
	case "failing": // the server, for a while
		store.State.Trouble = "the server fails"
		store.Save()
		for range 40 {
			heart.Beat(60, "failing")
			time.Sleep(50 * time.Millisecond)
		}
		store.State.Trouble = ""
		store.Save()
		for range 40 {
			heart.Beat(60, "model")
			time.Sleep(50 * time.Millisecond)
		}
		os.Exit(0)
	case "promise": // a long one, as before a wait for the server, and then nothing: frozen
		heart.Beat(300, "wait")
		time.Sleep(5 * time.Minute)
	case "command": // it runs until somebody ends it
		heart.Running(map[string]string{"": "pkill untildone; sleep 300", "check": "sleep 300", "other": "killall untildone"}[arg])
		child, _ := proc.Start(func() *exec.Cmd { return proc.Command("", "sleep", "300") }, 1, nil)
		heart.OnChild(child.Process.Pid)
		for {
			heart.Beat(60, "tool")
			time.Sleep(50 * time.Millisecond)
		}
	case "live":
		for {
			heart.Beat(60, "model")
			time.Sleep(50 * time.Millisecond)
		}
	}
	os.Exit(99)
}

func serve(port, starts string) {
	out, _ := os.OpenFile(starts, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o666)
	out.WriteString("x")
	http.ListenAndServe("127.0.0.1:"+port, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(`{"data": []}`)) }))
	os.Exit(1)
}

type run struct {
	*testing.T
	keeper *Supervisor
	said   []string
	stop   chan os.Signal
}

func prepare(t *testing.T, script string) *run {
	t.Setenv("STAND_IN", script)
	store, err := task.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cfg := task.Config{URL: "http://127.0.0.1:9/v1", Deadline: 1e12, Poll: 0.05, Grace: 0.3, MaxCrashes: 3, MaxWait: 0.01, ServerWait: 10}
	if err := store.Create("goal", []task.Item{{Text: "step", Check: "false"}}, []string{}, cfg); err != nil {
		t.Fatal(err)
	}
	r := &run{T: t, stop: make(chan os.Signal, 1)}
	r.keeper = &Supervisor{Store: store, Config: cfg, Say: func(text string) { r.said = append(r.said, text) }, Worker: []string{os.Args[0], "_work"}}
	return r
}

func (r *run) ends(want int) {
	r.Helper()
	done := make(chan int, 1)
	go func() { done <- r.keeper.Run(r.stop) }()
	select {
	case got := <-done:
		if got != want {
			r.Fatalf("exit code %d, want %d; it said %q", got, want, r.said)
		}
	case <-time.After(time.Minute):
		r.Fatal("it does not end")
	}
}

func (r *run) starts() int {
	text, _ := os.ReadFile(filepath.Join(r.keeper.Store.Dir, "starts"))
	return len(text)
}

func (r *run) events(name string) (out []*py.Object) {
	for _, row := range r.keeper.Store.Journal() {
		if row.String("event") == name {
			out = append(out, row)
		}
	}
	return out
}

func (r *run) until(what func() bool) {
	r.Helper()
	for range 400 {
		if what() {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	r.Fatal("it did not happen")
}

func gone(pid int) bool { return syscall.Kill(pid, 0) != nil || zombie(pid) }

func zombie(pid int) bool { // nobody waits for an orphan in a container without init
	stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	return err == nil && strings.Contains(string(stat), ") Z ")
}

func TestTheResultsOfTheWorker(t *testing.T) {
	for script, want := range map[string]int{"exit=0": Done, "exit=5": Finished, "exit=12": Incomplete} {
		r := prepare(t, script)
		r.ends(want)
		if r.starts() != 1 {
			t.Errorf("%s: started %d times", script, r.starts())
		}
	}
}

// A panic ends a Go program with 2, which is what a run without an end says.
func TestABreakdownIsNoResult(t *testing.T) {
	r := prepare(t, "crash exit=2 exit=0")
	r.ends(Done)
	if got := r.events("worker_restart"); len(got) != 2 || got[0].String("why") != "exit 2" {
		t.Errorf("%v", got)
	}
	log, _ := os.ReadFile(filepath.Join(r.keeper.Store.Dir, "worker.log"))
	if !strings.Contains(string(log), "on purpose") {
		t.Errorf("worker.log: %q", log)
	}
}

func TestAFrozenWorkerIsReplacedWithItsCommand(t *testing.T) {
	r := prepare(t, "freeze exit=0")
	r.ends(Done)
	if why := r.events("worker_restart")[0].String("why"); why != "no sign of life (last: stuck)" {
		t.Error(why)
	}
	text, _ := os.ReadFile(filepath.Join(r.keeper.Store.Dir, "child"))
	child, _ := strconv.Atoi(string(text))
	r.until(func() bool { return gone(child) })
}

// A worker that froze held the run for all of its promise, also past the time limit: four minutes and a half with the usual settings.
func TestAFrozenWorkerDoesNotHoldTheRunPastItsLimit(t *testing.T) {
	defer func(was float64) { lastLook = was }(lastLook)
	lastLook = 0.5
	r := prepare(t, "promise exit=12") // the next worker ends the run as every worker does at the limit
	r.keeper.Config.EndIn(1)
	began := time.Now()
	r.ends(Incomplete)
	if took, restarts := time.Since(began), r.events("worker_restart"); took > 20*time.Second || len(restarts) != 1 || restarts[0].String("why") != "no sign of life (last: wait)" {
		t.Errorf("%v, %v", took, restarts)
	}
}

// Nor does one that freezes after the limit, whatever it promised: then a worker only looks at the checks once more.
func TestAWorkerThatFreezesAfterTheLimitIsNotWaitedForLong(t *testing.T) {
	defer func(was float64) { lastLook = was }(lastLook)
	lastLook = 0.5
	r := prepare(t, "promise")
	r.keeper.Config.EndIn(-9)
	began := time.Now()
	r.ends(Incomplete)
	if took := time.Since(began); took > 20*time.Second {
		t.Error(took)
	}
	if store, _ := task.Open(filepath.Dir(r.keeper.Store.Dir)); store.State.Status != "incomplete" {
		t.Errorf("%+v", store.State)
	}
}

func TestAWorkerThatNeverStartsIsGivenUp(t *testing.T) {
	r := prepare(t, "exit=1")
	r.ends(CannotRun)
	if r.starts() != 4 || !strings.Contains(r.said[len(r.said)-1], "giving up") {
		t.Errorf("%d starts, %q", r.starts(), r.said)
	}
}

// "started again after a problem" was also said of the last worker, after which the run ended.
func TestOnlyAWorkerThatIsStartedAgainIsSaidToBe(t *testing.T) {
	for script, want := range map[string]int{"exit=1": CannotRun, "freeze": Incomplete} {
		r := prepare(t, script)
		if want == Incomplete {
			r.keeper.Config.EndIn(-11)
		}
		r.ends(want)
		again, not := 0, 0
		for _, text := range r.said {
			if strings.HasPrefix(text, "started again after a problem: ") {
				again++
			} else if strings.HasPrefix(text, "not started again after a problem: ") {
				not++
			}
		}
		if again != r.starts()-1 || not != 1 {
			t.Errorf("%s: %d starts, it said %q", script, r.starts(), r.said)
		}
	}
}

func TestAStepThatCrashesItIsLeftAndThenItIsGivenUp(t *testing.T) {
	r := prepare(t, "crash crash crash exit=0")
	r.ends(Done)
	if _, err := os.Stat(filepath.Join(r.keeper.Store.Dir, "skip")); err != nil {
		t.Error("the step is not left")
	}
	r = prepare(t, "crash")
	r.ends(CannotRun)
	if r.starts() != 7 {
		t.Errorf("%d starts", r.starts())
	}
}

// On a full disk every worker breaks down, because it cannot save. That is the fault of no step, and the person is told what to do.
func TestAFullDiskIsSaidAndBlamedOnNoStep(t *testing.T) {
	defer func(was func(string) bool) { full = was }(full)
	full = func(string) bool { return true }
	r := prepare(t, "crash crash crash crash exit=0") // with a disk that has room again after that
	r.ends(Done)
	if _, err := os.Stat(filepath.Join(r.keeper.Store.Dir, "skip")); err == nil {
		t.Error("the step is left")
	}
	if said := strings.Join(r.said, "|"); strings.Count(said, "the disk is full") != 1 {
		t.Error(said)
	}
	r = prepare(t, "crash")
	r.ends(CannotRun)
	if last := r.said[len(r.said)-1]; !strings.HasPrefix(last, "giving up: the disk is full") {
		t.Error(last)
	}
	r = prepare(t, "crash")
	r.keeper.Config.Deadline = task.Now() - 61
	r.ends(Incomplete)
	if state := r.keeper.Store.State; state.Status != "incomplete" || !strings.HasPrefix(state.Trouble, "the disk is full") {
		t.Error(state.Status, state.Trouble)
	}
}

func TestCrashesWithProgressAreNoReasonToStop(t *testing.T) {
	r := prepare(t, strings.Repeat("turn ", 12)+"exit=0")
	r.ends(Done)
	if r.starts() != 13 {
		t.Errorf("%d starts", r.starts())
	}
}

func TestTheTimeEndsAlsoWhenItKeepsCrashing(t *testing.T) {
	r := prepare(t, "exit=1")
	r.keeper.Config.Deadline = task.Now() - 61
	r.ends(Incomplete)
	if store, _ := task.Open(filepath.Dir(r.keeper.Store.Dir)); store.State.Status != "incomplete" || store.State.Goal != "goal" {
		t.Errorf("%+v", store.State)
	}
}

func TestADamagedStateComesBack(t *testing.T) {
	r := prepare(t, "damage exit=0")
	r.ends(Done)
	if state := task.ReadState(r.keeper.Store.Path); state == nil || state.Goal != "goal" {
		t.Error(state)
	}
}

// What a killed supervisor left is ended; another program that has the number by now is not.
func TestWhatAnotherSupervisorLeftIsEnded(t *testing.T) {
	r := prepare(t, "exit=0")
	var left [2]*exec.Cmd
	for i := range left {
		cmd, err := proc.Start(func() *exec.Cmd { return proc.Command("", "sleep", "300") }, 1, nil)
		if err != nil {
			t.Fatal(err)
		}
		go cmd.Wait()
		defer cmd.Process.Kill()
		left[i] = cmd
	}
	old, other := left[0].Process.Pid, left[1].Process.Pid
	task.WriteJSON(r.keeper.beatPath(), py.NewObject("alive", [][]any{{old, proc.Born(old)}, {other, "1"}}))
	r.ends(Done)
	r.until(func() bool { return gone(old) })
	if gone(other) {
		t.Error("a stranger was killed")
	}
}

// A run that goes on without --server-cmd works with the model server that a killed run left, and nobody ended it: it stayed for ever.
func TestTheServerThatAKilledSupervisorLeftIsEndedAtTheEnd(t *testing.T) {
	r := prepare(t, "exit=0")
	var left [2]*exec.Cmd
	for i := range left {
		cmd, err := proc.Start(func() *exec.Cmd { return proc.Command("", "sleep", "300") }, 1, nil)
		if err != nil {
			t.Fatal(err)
		}
		go cmd.Wait()
		defer cmd.Process.Kill()
		left[i] = cmd
	}
	server, other := left[0].Process.Pid, left[1].Process.Pid
	task.WriteJSON(r.keeper.serverPath(), [][]any{{server, proc.Born(server)}, {other, "1"}})
	if r.keeper.Clear(); gone(server) {
		t.Fatal("it is ended before the run could work with it")
	}
	r.ends(Done)
	r.until(func() bool { return gone(server) })
	if gone(other) || len(r.said) != 1 || !strings.Contains(r.said[0], "--server-cmd") {
		t.Errorf("a stranger was killed: %v; it said %q", gone(other), r.said)
	}
}

func TestAnInterruptStopsEverything(t *testing.T) {
	r := prepare(t, "live")
	beat := func() int { return integer(task.ReadObject(r.keeper.beatPath()).Get("pid")) }
	go func() {
		r.until(func() bool { return beat() != 0 })
		r.stop <- os.Interrupt
	}()
	r.ends(Interrupted)
	if !gone(beat()) || len(r.events("interrupted")) != 1 {
		t.Error("the worker lives on")
	}
}

func TestOnlyOneAtATime(t *testing.T) {
	store, _ := task.Open(t.TempDir())
	first, err := Lock(store)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Lock(store); err != task.ErrLocked {
		t.Error(err)
	}
	first.Close()
	if again, err := Lock(store); err != nil {
		t.Error(err)
	} else {
		again.Close()
	}
}

func freePort(t *testing.T) string {
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer probe.Close()
	return strconv.Itoa(probe.Addr().(*net.TCPAddr).Port)
}

func TestItsOwnServerIsStartedAndRestartedAndStopped(t *testing.T) {
	r := prepare(t, "sick")
	port, starts := freePort(t), filepath.Join(t.TempDir(), "server")
	r.keeper.Config.URL = "http://127.0.0.1:" + port + "/v1"
	r.keeper.Config.ServerCmd = py.Quote(os.Args[0]) + " serve " + port + " " + py.Quote(starts)
	r.ends(Done)
	again := []any{}
	for _, row := range r.events("server_start") {
		again = append(again, row.Get("again"))
	}
	count, _ := os.ReadFile(starts)
	if fmt.Sprint(again) != "[false true]" || len(count) != 2 {
		t.Errorf("%v, %d starts", again, len(count))
	}
	if conn, err := net.Dial("tcp", "127.0.0.1:"+port); err == nil {
		conn.Close()
		t.Error("the server lives on")
	}
}

// A big model takes longer than a minute to load. The worker, which waited for it, was ended as one that gives no sign of life: it has nobody
// who looks at it meanwhile. And what it had said before the server was there again began the next restart.
func TestAServerThatLoadsForLongIsNotStartedAgain(t *testing.T) {
	defer func(was time.Duration) { oneStart = was }(oneStart)
	oneStart = 4 * time.Second // the server is there after 5 s, and has 3 more on a slow machine
	r := prepare(t, "waits")
	port, starts := freePort(t), filepath.Join(t.TempDir(), "server")
	r.keeper.Config.URL = "http://127.0.0.1:" + port + "/v1"
	r.keeper.Config.ServerCmd = "bash -c " + py.Quote("sleep 5; exec "+py.Quote(os.Args[0])+" serve "+port+" "+py.Quote(starts))
	r.ends(Done)
	if starts, again := len(r.events("server_start")), r.events("worker_restart"); starts != 2 || len(again) != 0 {
		t.Errorf("%d starts of the server, restarts of the worker: %v", starts, again)
	}
}

// The work can end while a server loads, at the last check for example: nobody waits for the server then.
func TestAWorkerThatEndsWhileTheServerLoads(t *testing.T) {
	r := prepare(t, "waits")
	port, starts := freePort(t), filepath.Join(t.TempDir(), "server")
	r.keeper.Config.URL = "http://127.0.0.1:" + port + "/v1"
	r.keeper.Config.ServerCmd = "bash -c " + py.Quote("[ -e "+starts+" ] && sleep 60; exec "+py.Quote(os.Args[0])+" serve "+port+" "+py.Quote(starts))
	began := time.Now()
	r.ends(Done)
	if took := time.Since(began); took > 20*time.Second || len(r.events("worker_restart")) != 0 {
		t.Errorf("%v, %v", took, r.events("worker_restart"))
	}
}

func TestAServerCommandThatDoesNotExist(t *testing.T) {
	for command, words := range map[string]string{"no-such-program-x": "No such file", "'x": "--server-cmd"} {
		r := prepare(t, "exit=0")
		r.keeper.Config.ServerCmd = command
		r.ends(CannotRun)
		if last := r.said[len(r.said)-1]; !strings.Contains(last, words) {
			t.Error(last)
		}
	}
}

// The commands of the model must die from a closed pipe as everywhere else: `yes | head -1`.
func TestIgnoredSignalsAreNotHandedDown(t *testing.T) {
	signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE)
	defer signal.Reset(syscall.SIGPIPE)
	cmd := proc.Command("", "bash", "-c", "yes | head -1; echo ${PIPESTATUS[0]}")
	out, err := cmd.Output()
	if err != nil || string(out) != "y\n141\n" {
		t.Errorf("%q %v", out, err)
	}
}

func TestAServerThatFailsIsSaidOnce(t *testing.T) {
	r := prepare(t, "failing")
	r.keeper.Config.Poll = 0.1
	r.ends(Done)
	if said := strings.Join(r.said, "|"); strings.Count(said, "the server fails") != 1 || strings.Count(said, "works again") != 1 || strings.Contains(said, "restarted") {
		t.Error(said)
	}
}

// Else a kill in between would leave a server running that nobody knows of.
func TestTheServerBeginsAfterItsNumberIsWrittenDown(t *testing.T) {
	r := prepare(t, "exit=0")
	seen := filepath.Join(t.TempDir(), "seen")
	r.keeper.Config.ServerCmd = "bash -c " + py.Quote("echo $$ > "+seen+"; cat "+r.keeper.serverPath()+" >> "+seen)
	r.ends(Done)
	text, _ := os.ReadFile(seen)
	if number, list, _ := strings.Cut(string(text), "\n"); number == "" || !strings.Contains(list, number) {
		t.Errorf("%q", text)
	}
}

func TestWhatACommandDidToOurFilesIsRepaired(t *testing.T) {
	r := prepare(t, "wipe wipe exit=0")
	folder := filepath.Dir(r.keeper.Store.Dir)
	os.WriteFile(filepath.Join(folder, "a.txt"), []byte("mine"), 0o666)
	r.keeper.Config.Deadline = task.Now() - 61 // the count of starts is gone too, so the script never gets to its end
	r.ends(Incomplete)
	if text, _ := os.ReadFile(filepath.Join(r.keeper.Store.Dir, "original/files/a.txt")); string(text) != "mine" {
		t.Errorf("%q", text)
	}
	if state := task.ReadState(r.keeper.Store.Path); state == nil || state.Goal != "goal" {
		t.Error(state)
	}
	if runtime.GOOS == "linux" {
		pid, _ := task.ReadJSON(filepath.Join(folder, "stray")).(int64)
		if pid == 0 || !gone(int(pid)) {
			t.Error("the stray lives on", pid)
		}
	}
}

// TestAServerCommandThatNeverWorks: it was tried again every second for ever.
func TestAServerCommandThatNeverWorks(t *testing.T) {
	missPause = time.Millisecond
	defer func() { missPause = time.Second }()
	r := prepare(t, "live")
	r.keeper.Config.ServerCmd = "bash -c 'echo cannot open model.gguf; exit 1'"
	r.ends(CannotRun)
	last := r.said[len(r.said)-1]
	if got := len(r.events("server_start")); got != mostMisses || len(r.said) != 2 || !strings.Contains(last, "giving up: --server-cmd ended 8 times") || !strings.Contains(last, "cannot open model.gguf") {
		t.Errorf("%d starts, %q", got, r.said)
	}
}

// Its start was neither one that ended at once nor one that hangs, so nobody counted it: the run went on for ever.
func TestAServerCommandThatEndsLateOrLeavesNothingIsGivenUp(t *testing.T) {
	missPause = time.Millisecond
	defer func() { missPause = time.Second }()
	for command, starts := range map[string]int{"bash -c 'sleep 0.9; exit 1'": mostMisses, "true": mostHangs} {
		t.Run(command, func(t *testing.T) {
			r := prepare(t, "live")
			r.keeper.Patient = true
			r.keeper.Config.ServerCmd, r.keeper.Config.ServerWait = command, 0.4
			if starts == mostMisses { // it ends 0.3 s after the wait, and 0.3 s before it hangs: with 0.65 and 0.4 a busy machine took one start in two runs for a hang
				r.keeper.Config.ServerWait = 0.6
			}
			r.ends(CannotRun)
			if got := len(r.events("server_start")); got != starts {
				t.Errorf("%d starts, %q", got, r.said)
			}
		})
	}
}

func TestALongServerLogStartsAgain(t *testing.T) {
	defer func(was int64) { mostLog = was }(mostLog)
	mostLog = 5000
	r := prepare(t, "live")
	log, err := task.OpenLog(filepath.Join(r.keeper.Store.Dir, "server.log"))
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	for n := range 8 {
		fmt.Fprintf(log, "%d %s\n", n, strings.Repeat("x", 1000))
		r.keeper.trimLog()
	}
	now, _ := os.ReadFile(filepath.Join(r.keeper.Store.Dir, "server.log"))
	old, _ := os.ReadFile(filepath.Join(r.keeper.Store.Dir, "server.old.log"))
	if len(now) > 5000 || !strings.HasPrefix(string(now), "5 ") || !strings.HasPrefix(string(old), "0 ") || !strings.Contains(string(old), "\n4 ") {
		t.Errorf("%d %.10q, %d %.10q", len(now), now, len(old), old)
	}
}

// A model server that was started again because it fails needs as long to load as it needs: it was killed a minute after its wait
// was over, again and again.
func TestAServerThatLoadsIsNotStartedAgainBeforeItCanAnswer(t *testing.T) {
	defer func(was time.Duration) { oneStart = was }(oneStart)
	oneStart = 100 * time.Millisecond
	r := prepare(t, "waits exit=0")
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := strconv.Itoa(listener.Addr().(*net.TCPAddr).Port)
	listener.Close()
	up := filepath.Join(t.TempDir(), "up")
	r.keeper.Patient = true
	r.keeper.Config.URL, r.keeper.Config.ServerWait = "http://127.0.0.1:"+port+"/v1", 1
	r.keeper.Config.ServerCmd = fmt.Sprintf("bash -c 'sleep 1.5; echo up >> \"$2\"; exec \"$0\" serve %s \"$1\"' '%s' '%s' '%s'", port, os.Args[0], up+".starts", up)
	r.ends(Done)
	if text, _ := os.ReadFile(up); len(text) == 0 {
		t.Errorf("the server never got to answer; it said %q", r.said)
	}
}

// A named pipe has no end for who reads it, and who writes into it waits for a reader: the supervisor stood there for ever.
func TestAPipeInThePlaceOfOurFilesHoldsNothing(t *testing.T) {
	for _, name := range []string{"state.json", "heartbeat.json", "replies.json", "journal.jsonl", "worker.log"} {
		t.Run(name, func(t *testing.T) {
			r := prepare(t, "pipe="+name+" exit=0")
			r.ends(Done)
		})
	}
}
