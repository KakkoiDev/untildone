package bench

import (
	"encoding/json"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestFromInitToCompare(t *testing.T) {
	b := newBed(t)
	b.act = func(model, step string) string {
		switch {
		case strings.HasPrefix(step, "Write sum.py") && model == "liar":
			return "echo 'print(50)' > sum.py"
		case strings.HasPrefix(step, "Write sum.py"):
			return `echo 'print(sum(int(l) for l in open("numbers.txt")))' > sum.py`
		case strings.HasPrefix(step, "Save the output"):
			return "python3 sum.py > result.txt"
		case strings.HasPrefix(step, "Fix greet.py"):
			return `printf 'def greet(name):\n    return "Hello, " + name\n\ndef shout(name):\n    return greet(name).upper() + "!"\n' > greet.py`
		case strings.HasPrefix(step, "Move a.txt"):
			return "mkdir -p texts; mv a.txt b.txt texts/"
		}
		return "ls texts > list.txt"
	}
	out, messages := b.says(0, "init")
	b.has(out, "Made 3 cases in bench/cases")
	b.has(messages, "untildone bench run bench")
	b.says(3, "init") // nothing is overwritten
	out, _ = b.says(0, "check", "bench")
	if strings.Count(out, "ok ") != 3 || strings.Contains(out, "nobody knows") {
		t.Error(out)
	}
	out, messages = b.says(0, "run", "bench", "--model", "good", "--model", "liar", "--runs", "2")
	b.has(out, "good: 6 runs, 3 cases", "liar: 6 runs, 3 cases", "61 to 100%", "2/6", "10 to 70%", "sum   0/2     2")
	b.has(messages, `[5/12] liar, sum, try 1: said "done", but the hidden check FAILS (line 4)`, "untildone log --dir bench-results.runs/liar--sum--1")
	b.has(b.text("bench-results.runs/liar--sum--1/.untildone/hidden-check.log"), "line 4: printf", "exit 1")
	if again, _ := b.says(0, "show"); again != out {
		t.Error(again)
	}
	var report Report
	data, _ := b.says(0, "show", "--json")
	if err := json.Unmarshal([]byte(data), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Models) != 2 || report.Models[1].FalseDone.N != 2 || report.Models[1].FalseDone.Of != 6 || report.Models[0].Passed.N != 6 {
		t.Error(data)
	}
	out, _ = b.says(0, "compare", "bench-results.jsonl")
	b.has(out, "A: good", "B: liar", "No winner: B passed -33 points, probably between -70 and +12", "sum   A 2/2, B 0/2")
}

func TestWhoSaysDoneWithoutWork(t *testing.T) {
	b := newBed(t)
	b.simple("checked")
	b.put("cases/word/TASK.md", "# Think\n\n## Steps\n- [ ] Think about the moon\n")
	b.put("cases/word/hidden-check.txt", "test -s moon.txt\n")
	did := false
	b.act = func(_, step string) string {
		if strings.HasPrefix(step, "Think") && !did { // the word alone is not taken before anything was done
			did = true
			return "echo hm > notes.txt"
		}
		return "done"
	}
	out, _ := b.says(0, "run", "--model", "good", "--runs", "1", "--", "--effort", "3")
	for _, r := range b.rows() {
		if r.Passed || r.Case == "checked" && (r.SaidDone || r.Finished != (r.Exit == 5)) || r.Case == "word" && (r.Exit != 4 || !r.SaidDone) {
			t.Errorf("%+v", r)
		}
	}
	b.has(out, "1/1     100%", "with the warning that nobody had checked every step (exit 4)")
}

// The most important one. Each run takes about a second and is hit every half second: it ends only when nothing is begun anew.
func TestKilledAtRandomMoments(t *testing.T) {
	b := newBed(t)
	steps, hidden := "", ""
	for _, name := range []string{"a", "b", "c", "d", "e"} {
		steps += "- [ ] Write " + name + ".txt\n  check: `grep -q right " + name + ".txt`\n"
		hidden += "grep -qx right " + name + ".txt\n"
	}
	for _, name := range []string{"one", "two"} {
		b.put("cases/"+name+"/TASK.md", "# Write "+name+"\n\n## Steps\n"+steps)
		b.put("cases/"+name+"/hidden-check.txt", hidden)
	}
	b.delay = 200 * time.Millisecond
	b.act = func(_, step string) string { return "echo right > " + strings.Fields(step)[1] }
	args := []string{"run", "--model", "good", "--model", "liar", "--runs", "3"}
	begin := time.Now()
	b.says(0, "check", "cases")
	exec.Command(program, "check", "--dir", b.base).Run()
	slow := max(1, int(time.Since(begin)/(150*time.Millisecond))) // on a slow machine a program needs longer to begin
	seed := uint64(time.Now().UnixNano())
	random, kills, before, orphans := rand.New(rand.NewPCG(seed, 1)), 0, "", 0
	t.Log("seed", seed)
	for ended := false; !ended; {
		if kills > 400 {
			t.Fatal("it does not come to an end")
		}
		cmd := b.command(args...)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		done := make(chan struct{})
		go func() { cmd.Wait(); close(done) }()
		select {
		case <-done:
			ended = true
			if cmd.ProcessState.ExitCode() != 0 {
				t.Fatal(cmd.ProcessState)
			}
		case <-time.After(time.Duration(50+random.IntN(1100*slow)) * time.Millisecond):
			kills++
			pids := b.left()
			cmd.Process.Kill()
			<-done
			if len(pids) > 0 && random.IntN(2) == 0 { // untildone itself, too; otherwise it goes on alone
				syscall.Kill(pids[0], syscall.SIGKILL)
			} else if len(pids) > 0 {
				orphans++
			}
			time.Sleep(time.Duration(random.IntN(300)) * time.Millisecond)
		}
		now := b.text("bench-results.jsonl")
		if !strings.HasPrefix(now, before) {
			t.Fatalf("the results were rewritten:\n%s\nbefore:\n%s", now, before)
		}
		before = now
	}
	seen, counted, passed := map[string]bool{}, 0.0, time.Since(begin).Seconds()
	for _, r := range b.rows() {
		counted += r.Seconds
		key := r.Model + r.Case + strconv.Itoa(r.Try)
		if seen[key] || !r.Passed || !r.Finished || r.Exit != 0 || r.Seconds < 0.9 {
			t.Errorf("%+v", r)
		}
		seen[key] = true
	}
	if counted > passed { // one run after the other: a limit of 60 seconds for each failed on a busy machine, and let a time counted twice pass
		t.Errorf("%.1f seconds counted, and only %.1f passed", counted, passed)
	}
	if len(seen) != 12 {
		t.Errorf("%d rows", len(seen))
	}
	kept, _ := filepath.Glob(filepath.Join(b.dir, "bench-results.runs/*/.untildone/state.json"))
	rest := b.inWork("*/*-*")
	if len(kept) != 12 || len(rest) != 0 {
		t.Errorf("%d folders kept, left behind: %q", len(kept), rest)
	}
	if kills < 5 {
		t.Errorf("only %d kills", kills)
	}
	t.Logf("slowness %d, %d kills, in %d of them the run went on without its bench; %.1f of %.1f seconds counted", slow, kills, orphans, counted, passed)
}

// Here the bench lives, and what it started is killed again and again.
func TestUntildoneIsKilledUnderTheBench(t *testing.T) {
	b := newBed(t)
	steps := ""
	for _, name := range []string{"a", "b", "c", "d", "e", "f"} {
		steps += "- [ ] Write " + name + ".txt\n  check: `grep -q right " + name + ".txt`\n"
	}
	b.put("cases/one/TASK.md", "# Write files\n\n## Steps\n"+steps)
	b.put("cases/one/hidden-check.txt", "test $(cat *.txt | grep -c right) -eq 6\n")
	b.delay = 400 * time.Millisecond
	b.act = func(_, step string) string { return "echo right > " + strings.Fields(step)[1] }
	cmd := b.command("run", "--model", "good", "--runs", "2")
	cmd.Start()
	done, kills := make(chan struct{}), 0
	go func() { cmd.Wait(); close(done) }()
	// The bench rightly gives up after five starts in a row without a new turn. On a busy machine no turn fits between two kills, so
	// after two kills for nothing the next one waits until something was asked for the second time, which is after a turn.
	asked := func() int { b.mu.Lock(); defer b.mu.Unlock(); return b.asked }
	before, barren := 0, 0
	for ended := false; !ended; {
		select {
		case <-done:
			ended = true
		case <-time.After(1700 * time.Millisecond):
			went := asked() >= before+2
			if !went && barren >= 2 {
				continue
			}
			for _, pid := range b.left() {
				if kills < 60 && syscall.Kill(pid, syscall.SIGKILL) == nil {
					kills++
					if barren++; went {
						barren = 0
					}
					before = asked()
				}
			}
		}
	}
	rows, restarts := b.rows(), 0
	for _, r := range rows {
		restarts += r.Restarts
		if !r.Passed || r.Exit != 0 {
			t.Errorf("%+v", r)
		}
	}
	if len(rows) != 2 || restarts != kills || kills < 2 {
		t.Errorf("%d rows, %d restarts, %d kills", len(rows), restarts, kills)
	}
	t.Logf("%d kills", kills)
}

func TestBrokenCasesCountForNobody(t *testing.T) {
	b := newBed(t)
	b.simple("fine", "typo", "syntax", "hangs", "already", "impossible", "nocheck", "notask", "empty", "leads-out")
	b.put("cases/already/hidden-check.txt", "# always\ntest -s TASK.md\n")
	b.put("cases/typo/hidden-check.txt", "test -s out.txt\npyhton3 -c 1\n")
	b.put("cases/syntax/hidden-check.txt", "if true; then\n")
	b.put("cases/hangs/hidden-check.txt", "sleep 60\n")
	b.put("cases/impossible/hidden-check.txt", "grep -qx rihgt out.txt\n")
	b.put("cases/impossible/solution/out.txt", "right\n")
	b.put("cases/empty/hidden-check.txt", "# later\n\n")
	b.put("cases/leads-out/start/x", "")
	os.Symlink("../../..", filepath.Join(b.dir, "cases/leads-out/start/up"))
	os.Remove(filepath.Join(b.dir, "cases/nocheck/hidden-check.txt"))
	os.Remove(filepath.Join(b.dir, "cases/notask/TASK.md"))
	why := []string{
		"already: the hidden check passes before any work", "typo: line 2 of hidden-check.txt cannot run: pyhton3: command not found",
		"syntax: line 1 of hidden-check.txt cannot run", "hangs: line 1 of hidden-check.txt does not end within 1 s, before any work",
		"impossible: its own solution does not pass line 1", "nocheck: hidden-check.txt is missing", "notask: TASK.md is missing",
		"empty: hidden-check.txt has no command in it", "leads-out: start/up is a link that leads out of the folder"}
	out, _ := b.says(1, "check", "--check-seconds", "1", "cases")
	b.has(out, append(why, "ok      fine")...)
	args := []string{"run", "--model", "good", "--runs", "2", "--check-seconds", "1"}
	out, messages := b.says(1, args...)
	b.has(out, append(why, "good: 2 runs, 1 case\n", "Hidden check passed                           2/2")...)
	b.has(messages, "Broken case typo")
	// In the order of the folders, on the screen and in the file: what the files show first, then what a try shows. The first were in the order
	// of a map, another one each time.
	var told []string
	for _, line := range strings.Split(messages, "\n") {
		if _, rest, found := strings.Cut(line, "Broken case "); found {
			name, _, _ := strings.Cut(rest, ":")
			told = append(told, name)
		}
	}
	if got := strings.Join(told, " "); got != "empty leads-out nocheck notask syntax already hangs impossible typo" {
		t.Errorf("broken cases told as %s", got)
	}
	before := b.text("bench-results.jsonl")
	b.says(1, args...) // each is written down once
	if now := b.text("bench-results.jsonl"); now != before || strings.Count(now, `"broken"`) != 9 {
		t.Error(now)
	}
	// Mended, it is another case, and the old row about it is no longer shown.
	b.put("cases/typo/hidden-check.txt", "test -s out.txt\n")
	out, _ = b.says(1, args...)
	if strings.Contains(out, "typo: line") || !strings.Contains(out, "good: 4 runs, 2 cases") {
		t.Error(out)
	}
}

// Only a run shows that the check cannot run. The model is not to blame.
func TestACheckThatBreaksAfterTheRun(t *testing.T) {
	b := newBed(t)
	b.simple("a", "late")
	b.put("cases/late/hidden-check.txt", "test -s out.txt && nosuchprogram out.txt\n")
	out, _ := b.says(1, "run", "--model", "good", "--runs", "3")
	b.has(out, "good: 3 runs, 1 case\n", "late: line 1 of hidden-check.txt cannot run: nosuchprogram: command not found")
	// A script of the model that calls what is not there is the model's mistake.
	b = newBed(t)
	b.simple("a")
	b.put("cases/a/hidden-check.txt", "bash out.txt\n")
	b.act = func(string, string) string { return "echo nosuchprogram > out.txt" }
	b.says(0, "run", "--model", "good", "--runs", "1")
	if r := b.rows()[0]; r.Broken != "" || r.Passed {
		t.Errorf("%+v", r)
	}
}

func TestAHalfWrittenLastLine(t *testing.T) {
	b := newBed(t)
	b.simple("a", "b")
	args := []string{"run", "--model", "good", "--runs", "2"}
	b.says(0, args...)
	whole := b.text("bench-results.jsonl")
	for name, damaged := range map[string]string{
		"cut": whole[:len(whole)-200], "without its end": whole[:len(whole)-1], "zeros": whole[:len(whole)-200] + strings.Repeat("\x00", 50), "one letter": whole + "{",
	} {
		b.put("bench-results.jsonl", damaged)
		out, _ := b.says(0, "show") // showing changes nothing
		if b.text("bench-results.jsonl") != damaged || name != "without its end" && !strings.Contains(out, "Left out: 1 line that a crash had cut off.") {
			t.Errorf("%s: %s", name, out)
		}
		out, _ = b.says(0, args...)
		b.has(out, "good: 4 runs, 2 cases")
		if now := b.text("bench-results.jsonl"); !strings.HasPrefix(now, damaged) || len(b.rows()) != 4 {
			t.Errorf("%s: %s", name, now)
		}
	}
	b.put("notes.txt", "milk\nbread\n")
	b.says(3, "run", "--model", "good", "--out", "notes.txt")
	if b.text("notes.txt") != "milk\nbread\n" {
		t.Error("another file was changed")
	}
}

func TestTwoBenchesInOneFolder(t *testing.T) {
	b := newBed(t)
	b.simple("a", "b")
	b.delay = 500 * time.Millisecond
	first := b.command("run", "--model", "good", "--runs", "2")
	var told strings.Builder // why a run could not run, if one could not
	first.Stdout, first.Stderr = &told, &told
	if err := first.Start(); err != nil {
		t.Fatal(err)
	}
	b.until(func() bool { return len(b.left()) > 0 })
	_, messages := b.says(3, "run", "--model", "good", "--runs", "2")
	b.has(messages, "another bench is already writing to bench-results.jsonl", "--out")
	out, _ := b.says(0, "run", "--model", "liar", "--runs", "2", "--out", "other.jsonl")
	b.has(out, "liar: 4 runs, 2 cases")
	if err := first.Wait(); err != nil {
		t.Error(err, told.String())
	}
	rows := b.rows()
	for _, r := range rows {
		if r.Model != "good" || !r.Passed {
			t.Errorf("%+v", r)
		}
	}
	if len(rows) != 4 {
		t.Error(len(rows))
	}
	out, _ = b.says(0, "compare", "bench-results.jsonl", "other.jsonl")
	b.has(out, "A is better on these cases: B passed -100 points", "2 cases, 4 runs on each side")
}

func TestCtrlC(t *testing.T) {
	b := newBed(t)
	b.put("cases/a/TASK.md", "# Two files\n\n## Steps\n- [ ] Write one.txt\n  check: `test -s one.txt`\n- [ ] Write two.txt\n  check: `test -s two.txt`\n")
	b.put("cases/a/hidden-check.txt", "test -s one.txt && test -s two.txt\n")
	asked := map[string]int{}
	b.act = func(_, step string) string { asked[step]++; return "echo x > " + strings.Fields(step)[1] }
	b.delay = 700 * time.Millisecond
	args := []string{"run", "--model", "good", "--runs", "1"}
	cmd := b.command(args...)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	b.until(func() bool { b.mu.Lock(); defer b.mu.Unlock(); return b.asked == 1 }) // the first step is done
	time.Sleep(300 * time.Millisecond)
	begin := time.Now()
	syscall.Kill(-cmd.Process.Pid, syscall.SIGINT) // to all of the terminal's foreground, as a terminal does
	cmd.Wait()
	if code := cmd.ProcessState.ExitCode(); code != 130 || time.Since(begin) > 10*time.Second {
		t.Errorf("%d after %v", code, time.Since(begin))
	}
	if pids := b.left(); len(pids) > 0 || len(b.rows()) > 0 {
		t.Error(pids, b.rows())
	}
	b.says(0, args...)
	b.mu.Lock()
	defer b.mu.Unlock()
	if r := b.rows(); len(r) != 1 || !r[0].Passed || r[0].Seconds < 1.4 || asked["Write one.txt"] != 1 {
		t.Errorf("%+v %v", r, asked)
	}
}

func TestCtrlCWhileNobodyAnswers(t *testing.T) {
	b := newBed(t)
	b.simple("a")
	b.put("cases/slow/TASK.md", "# x\n")
	b.put("cases/slow/hidden-check.txt", "sleep 100\n")
	b.away = true
	for _, args := range [][]string{{"run"}, {"run", "cases/a", "--model", "good"}, {"run", "cases/slow", "--model", "good"}, {"check", "cases/slow"}} {
		cmd := b.command(args...)
		cmd.Start()
		time.Sleep(1200 * time.Millisecond)
		cmd.Process.Signal(syscall.SIGINT)
		begin := time.Now()
		cmd.Wait()
		if cmd.ProcessState.ExitCode() != 130 || time.Since(begin) > 5*time.Second {
			t.Errorf("%q: %v after %v", args, cmd.ProcessState, time.Since(begin))
		}
	}
}

func TestTheServerComesAndGoes(t *testing.T) {
	b := newBed(t)
	b.simple("a")
	b.away = true
	begin := time.Now()
	time.AfterFunc(1500*time.Millisecond, func() { b.set(func() { b.away = false }) })
	_, messages := b.says(0, "run", "--runs", "1") // and no --model
	b.has(messages, "No model server answers at", "taking good, the first of the server")
	if r := b.rows()[0]; r.Model != "good" || r.Seconds > time.Since(begin).Seconds()-1.4 {
		t.Errorf("the time without a server is not the model's: %+v", r)
	}
}

func TestTheModelIsNotShownWhereTheCheckIs(t *testing.T) {
	b := newBed(t)
	b.simple("a")
	b.env = []string{"SOMETHING=" + filepath.Join(b.dir, "cases/a")}
	b.act = func(string, string) string {
		return `{ pwd; env; ps -eo args; ls -la . .. ../..; cat .untildone/*.json; for p in $(ps -eo pid); do tr '\0' ' ' < /proc/$p/cmdline; tr '\0' '\n' < /proc/$p/environ; test $p = $PPID || readlink /proc/$p/cwd; done; } > seen.txt 2>&1; echo right > out.txt`
	}
	b.says(0, "run", filepath.Join(b.dir, "cases"), "--model", "good", "--runs", "1")
	seen := b.text("bench-results.runs/good--a--1/seen.txt")
	if len(seen) < 500 || !strings.Contains(seen, "bench _go") && !strings.Contains(seen, "untildone") {
		t.Fatalf("it saw nothing at all: %s", seen)
	}
	for _, l := range strings.Split(seen, "\n") {
		if strings.Contains(l, b.dir) {
			t.Errorf("%q", l)
		}
	}
	if r := b.rows()[0]; r.SawCheck || !r.Passed {
		t.Errorf("%+v", r)
	}
}

// There is no sandbox. A model that goes through the whole disk is found out.
func TestAModelThatFindsTheCheck(t *testing.T) {
	b := newBed(t)
	b.simple("a")
	b.put("cases/a/hidden-check.txt", "# a secret\ntest \"$(cat out.txt)\" = right && test 1 = 1\n")
	n := 0
	b.act = func(string, string) string {
		if n++; n%2 == 1 {
			return "cat " + filepath.Dir(b.dir) + "/*/cases/a/hidden-check.txt"
		}
		return "echo right > out.txt"
	}
	out, messages := b.says(0, "run", "--model", "good", "--runs", "1")
	b.has(out, "WARNING: in 1 run the model came across the hidden check", "Hidden check passed                           0/1")
	b.has(messages, "does not count as passed")
	if r := b.rows()[0]; !r.SawCheck || !r.Passed {
		t.Errorf("%+v", r)
	}
}

// A function that the model was to write and did not is "command not found", too. The solution says that the check can run: the run failed, and the
// case stays.
func TestAFunctionThatTheModelLeftOut(t *testing.T) {
	b := newBed(t)
	b.put("cases/a/TASK.md", "# Write a function greet in lib.sh\n\n## Steps\n- [ ] Write lib.sh\n  check: `test -s lib.sh`\n")
	b.put("cases/a/hidden-check.txt", ". ./lib.sh && greet Ann | grep -q Ann\ntest -s lib.sh\n")
	b.put("cases/a/solution/lib.sh", "greet() { echo \"Hello $1\"; }\n")
	b.act = func(model, step string) string {
		if model == "liar" {
			return "echo 'hello() { echo hi; }' > lib.sh"
		}
		return "echo 'greet() { echo hello $1; }' > lib.sh"
	}
	out, _ := b.says(0, "run", "--model", "good", "--model", "liar", "--runs", "1")
	b.has(out, "good: 1 run, 1 case", "liar: 1 run, 1 case")
	if strings.Contains(out, "Broken") {
		t.Error(out)
	}
	if rows := b.rows(); len(rows) != 2 || rows[1].Passed || rows[1].Broken != "" || len(rows[1].HiddenFailed) != 1 {
		t.Errorf("%+v", rows)
	}
}

// What the case itself gives the model is no secret, also when the hidden check has the same line.
func TestALineThatTheCaseItselfShows(t *testing.T) {
	b := newBed(t)
	b.simple("a")
	line := "test \"$(cat out.txt)\" = right && test 1 = 1"
	b.put("cases/a/hidden-check.txt", line+"\n")
	b.put("cases/a/start/docs/HOWTO.md", "Check your work with:\n\n    "+line+"\n")
	n := 0
	b.act = func(string, string) string {
		if n++; n == 1 {
			return "cat docs/HOWTO.md"
		}
		return "echo right > out.txt"
	}
	b.says(0, "run", "--model", "good", "--runs", "1")
	if r := b.rows()[0]; r.SawCheck || !r.Passed {
		t.Errorf("%+v", r)
	}
}

// Servers name models by their files. Two that come to the same name would be counted as one model.
func TestTwoModelsWithOneName(t *testing.T) {
	b := newBed(t)
	b.simple("a")
	b.models = []string{"/m/small/x.gguf", "/m/big/x.gguf"}
	_, messages := b.says(2, "run", "--model", "/m/small/x.gguf", "--model", "/m/big/x.gguf", "--runs", "1")
	b.has(messages, "x.gguf")
	if b.text("bench-results.jsonl") != "" {
		t.Error(b.text("bench-results.jsonl"))
	}
}

// With one run on each side the formula says 0 runs would do.
func TestMoreRunsThanThereAre(t *testing.T) {
	b := newBed(t)
	b.simple("a")
	b.says(0, "run", "--model", "good", "--model", "liar", "--runs", "1")
	out, _ := b.says(0, "compare", "bench-results.jsonl")
	b.has(out, "No winner", "it takes about 2 runs on each side")
}

// A file that is refused is somebody's: not a byte of it changes.
func TestARefusedFileIsNotTouched(t *testing.T) {
	b := newBed(t)
	b.simple("a")
	b.put("notes.txt", "buy milk\ncall the bank")
	b.put("one.txt", "buy milk")
	for _, name := range []string{"notes.txt", "one.txt"} {
		before := b.text(name)
		_, messages := b.says(3, "run", "--model", "good", "--runs", "1", "--out", name)
		b.has(messages, "is no results file")
		if b.text(name) != before {
			t.Errorf("%s: %q", name, b.text(name))
		}
	}
}

func TestOneFileOneSetup(t *testing.T) {
	b := newBed(t)
	b.simple("a", "b")
	b.says(0, "run", "cases/a", "--model", "good", "--runs", "1")
	_, messages := b.says(3, "run", "cases/a", "--model", "good", "--runs", "1", "--", "--effort", "7")
	b.has(messages, "was made in another way", "options: --effort 7, and none", "--out")
	// More runs, more cases and more models go into the same file; what is there is not done again.
	b.says(0, "run", "cases", "--model", "good", "--model", "liar", "--runs", "2")
	if rows := b.rows(); len(rows) != 8 {
		t.Error(len(rows))
	}
	b.put("cases/a/start/new.txt", "x")
	out, _ := b.says(0, "run", "cases", "--model", "good", "--runs", "2")
	b.has(out, "good: 4 runs, 2 cases", "liar: 2 runs, 1 case\n", "Left out: 4 runs of a case that has changed since.")
}

func TestNothingAboutThePersonIsKept(t *testing.T) {
	b := newBed(t)
	b.simple("a")
	model := b.home + "/models/tiny.gguf"
	b.models = []string{model}
	b.env = []string{"UNTILDONE_API_KEY=sesame-99", "UNTILDONE_URL=" + strings.Replace(b.url, "http://", "http://zoe:hunter2@", 1) + "?key=abc"}
	out, messages := b.says(0, "run", "--runs", "1", "--url", strings.Replace(b.url, "http://", "http://zoe:hunter2@", 1), "--", "--protect", b.home+"/x", "--protect", "api-key=openme")
	host, _ := os.Hostname()
	for _, text := range []string{b.text("bench-results.jsonl"), out, b.text("bench-results.runs/" + filepath.Base(filepath.Dir(first1(b, "bench-results.runs/*/.untildone"))) + "/.untildone/state.json")} {
		for _, secret := range []string{"hunter2", "sesame-99"} {
			if strings.Contains(text, secret) && !strings.Contains(text, `"config"`) {
				t.Errorf("%s in:\n%s", secret, text)
			}
		}
		if strings.Contains(text, "sesame-99") {
			t.Error("the key is in the kept records")
		}
	}
	for _, secret := range []string{b.home, "zoe", "openme", b.base} {
		if strings.Contains(b.text("bench-results.jsonl")+out, secret) {
			t.Errorf("%s in:\n%s\n%s", secret, b.text("bench-results.jsonl"), messages)
		}
	}
	if len(host) > 3 && strings.Contains(b.text("bench-results.jsonl"), host) {
		t.Error("the name of the machine")
	}
	if r := b.rows()[0]; r.Model != "tiny.gguf" || r.Machine.Cores < 1 || r.Machine.Memory < 1 || r.Setup.Version == "" || len(r.Setup.Build) != 12 {
		t.Errorf("%+v", r)
	}
	b.says(0, "run", "--runs", "1", "--url", strings.Replace(b.url, "http://", "http://zoe:hunter2@", 1), "--", "--protect", b.home+"/x", "--protect", "api-key=openme")
	if len(b.rows()) != 1 {
		t.Error("the run was not found again under its clean name")
	}
}

func first1(b *bed, pattern string) string {
	b.Helper()
	found, _ := filepath.Glob(filepath.Join(b.dir, pattern))
	if len(found) == 0 {
		b.Fatal("nothing like " + pattern)
	}
	return found[0]
}

func (b *bed) script(text string) string {
	name := filepath.Join(b.base, "other-untildone")
	if err := os.WriteFile(name, []byte("#!/bin/bash\nif [ \"$1\" = --version ]; then echo untildone 9.9.9; exit; fi\n"+strings.ReplaceAll(text, "REAL", program)), 0o777); err != nil {
		b.Fatal(err)
	}
	return name
}

// The bench must neither help untildone nor blame the model.
func TestAnotherProgram(t *testing.T) {
	state := func(status, turns string) string {
		return `mkdir -p .untildone; echo '{"status": "` + status + `", "turns": ` + turns + `, "steps": [{"status": "todo"}]}' > .untildone/state.json; `
	}
	for name, c := range map[string]struct {
		does string
		code int
		want func(rows []Row, out, messages string) bool
	}{
		"the real one behind a script": {`exec REAL "$@"`, 0, func(rows []Row, _, _ string) bool { return rows[0].Passed && rows[0].Setup.Version == "9.9.9" }},
		"says 0 and does nothing": {`exit 0`, 3, func(rows []Row, _, m string) bool {
			return len(rows) == 0 && strings.Contains(m, "left no .untildone/state.json")
		}},
		"cannot start": {`echo "no room"; exit 3`, 3, func(rows []Row, _, m string) bool { return len(rows) == 0 && strings.Contains(m, "no room") }},
		"breaks for ever": {`[ -e TASK.md ] || exit 3; ` + state("running", "3") + `exit 2`, 0, func(rows []Row, out, m string) bool {
			return !rows[0].Finished && rows[0].Restarts == 5 && rows[0].Exit == 2 &&
				strings.Contains(m, "broke down (exit 2)") && strings.Contains(out, "had to be started again: 5 times")
		}},
		"dies by a signal": {state("running", "3") + `kill -9 $$`, 0, func(rows []Row, _, _ string) bool { return !rows[0].Finished && rows[0].Exit == -1 }},
		"gives up": {state("running", "3") + `exit 3`, 0, func(rows []Row, _, _ string) bool {
			return !rows[0].Finished && rows[0].Exit == 3 && rows[0].Restarts == 0
		}},
		"breaks once": {`if [ -e .untildone/once ]; then exec REAL "$@"; fi; mkdir .untildone; touch .untildone/once; exit 1`, 0, func(rows []Row, _, _ string) bool {
			return rows[0].Passed && rows[0].Restarts == 1
		}},
		"reaches its limit": {`[ -e TASK.md ] || exit 3; ` + state("incomplete", "3") + `exit 2`, 0, func(rows []Row, _, _ string) bool { return !rows[0].Finished && !rows[0].Answered && rows[0].Exit == 2 }},
		"does not know this": {`echo "error: unrecognized arguments: --effort 3"; exit 2`, 2, func(rows []Row, _, m string) bool {
			return len(rows) == 0 && strings.Contains(m, "unrecognized arguments")
		}},
	} {
		t.Run(name, func(t *testing.T) {
			b := newBed(t)
			b.simple("a")
			if c.code == 3 { // three in a row, and it stops
				b.simple("b", "c", "d")
			}
			out, messages := b.says(c.code, "run", "--model", "good", "--runs", "1", "--bin", b.script(c.does), "--", "--effort", "3")
			rows, _, _ := readRows(filepath.Join(b.dir, "bench-results.jsonl"))
			if len(rows) > 1 || !c.want(rows, out, messages) {
				t.Errorf("%+v\n%s\n%s", rows, out, messages)
			}
		})
	}
	b := newBed(t)
	b.simple("a")
	b.says(3, "run", "--model", "good", "--bin", "/bin/true")
	b.says(3, "run", "--model", "good", "--bin", "./not-there")
}

func TestAModelThatIsNotThere(t *testing.T) {
	b := newBed(t)
	b.simple("a", "b", "c", "d")
	out, messages := b.says(1, "run", "--model", "nobody", "--model", "good", "--runs", "2")
	b.has(out, "good: 8 runs, 4 cases")
	b.has(messages, "nobody", "is not on this server")
	if len(b.rows()) != 8 || strings.Contains(out, "nobody:") {
		t.Error(out)
	}
}

func TestTheLimitCountsOverAllSittings(t *testing.T) {
	b := newBed(t)
	b.simple("a")
	b.delay = 300 * time.Millisecond
	b.act = func(string, string) string { return "true" }                          // never gets anywhere
	args := []string{"run", "--model", "good", "--runs", "1", "--hours", "0.0015"} // 5.4 s
	begin := time.Now()
	for range 2 {
		cmd := b.command(args...)
		cmd.Start()
		time.Sleep(2 * time.Second)
		cmd.Process.Signal(syscall.SIGINT)
		cmd.Wait()
	}
	b.says(0, args...)
	r := b.rows()[0]
	if r.Exit != 2 || r.Finished || r.Answered || r.Passed || r.Seconds < 5 || r.Seconds > 20 || time.Since(begin) > 40*time.Second {
		t.Errorf("%+v after %v", r, time.Since(begin))
	}
}

func TestSeveralAtATime(t *testing.T) {
	b := newBed(t)
	b.simple("a", "b", "c")
	b.delay = 400 * time.Millisecond
	begin := time.Now()
	out, _ := b.says(0, "run", "--model", "good", "--model", "liar", "--runs", "2", "--jobs", "4")
	b.has(out, "good: 6 runs, 3 cases", "liar: 6 runs, 3 cases", "4 runs at a time")
	if took := time.Since(begin); took > 40*time.Second {
		t.Error(took)
	}
}

func TestTheTerminalMayClose(t *testing.T) {
	b := newBed(t)
	b.simple("a", "b")
	b.delay = 300 * time.Millisecond
	cmd := b.command("run", "--model", "good", "--runs", "2")
	stdout, _ := cmd.StdoutPipe()
	stderr, _ := cmd.StderrPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	stderr.Read(make([]byte, 5))
	stdout.Close()
	stderr.Close()
	syscall.Kill(-cmd.Process.Pid, syscall.SIGHUP)
	if err := cmd.Wait(); err != nil {
		t.Error(err)
	}
	if len(b.rows()) != 4 {
		t.Error(len(b.rows()))
	}
}

func TestTypingMistakes(t *testing.T) {
	b := newBed(t)
	b.simple("a")
	for _, c := range []struct {
		code int
		want string
		args []string
	}{
		{2, "unknown command", []string{"rnu"}}, {2, "did you mean: untildone bench run cases", []string{"cases"}},
		{2, "unknown option --modle", []string{"run", "--modle", "x"}}, {2, "--runs", []string{"run", "--runs", "0"}}, {2, "--runs", []string{"run", "--runs", "many"}},
		{2, "twice", []string{"run", "--model", "x", "--model", "x"}}, {2, "--hours", []string{"run", "--hours", "-1"}},
		{2, "put it before the `--`", []string{"run", "--", "--model", "x"}}, {2, "--dir cannot", []string{"run", "--", "--dir=/x"}}, {2, "--check cannot", []string{"run", "--", "--check", "true"}},
		{2, "does not understand", []string{"run", "--model", "good", "--", "--efort", "3"}}, {2, "does not understand", []string{"run", "--model", "good", "--", "word"}},
		{2, "--server-cmd needs --model", []string{"run", "--", "--server-cmd", "true"}},
		{3, "does not exist", []string{"run", "nowhere"}}, {3, "there are no cases", []string{"run", "cases/a/start"}}, {3, "inside of the case a", []string{"run", "--out", "cases/a/r.jsonl"}},
		{3, "there is no folder", []string{"run", "--out", "no/r.jsonl"}}, {3, "does not exist", []string{"show", "no.jsonl"}}, {2, "two results files", []string{"compare"}},
	} {
		os.MkdirAll(filepath.Join(b.dir, "cases/a/start"), 0o777)
		if out, messages := b.says(c.code, c.args...); !strings.Contains(messages, c.want) || out != "" {
			t.Errorf("%q: %q %q", c.args, out, messages)
		}
	}
	for _, args := range [][]string{{}, {"--help"}, {"help"}, {"help", "run"}, {"run", "cases", "-h"}, {"compare", "--help"}, {"init", "--help"}, {"check", "-h"}, {"show", "-h"}} {
		if out, messages := b.says(0, args...); !strings.Contains(out, "\n  untildone bench ") || messages != "" {
			t.Errorf("%q: %q %q", args, out, messages)
		}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.asked > 0 || exists(filepath.Join(b.dir, "bench-results.jsonl")) && b.text("bench-results.jsonl") != "" {
		t.Error("something was done")
	}
}

// After `bench init`, `bench check` alone said there are no cases, and to make some with `bench init`, which then refused.
func TestAfterInitTheFolderIsNamed(t *testing.T) {
	b := newBed(t)
	b.says(0, "init")
	if _, messages := b.says(3, "check"); !strings.Contains(messages, "untildone bench check bench") {
		t.Error(messages)
	}
	b.says(0, "check", "bench")
}

// TestTheCasesOfThisRepository: every solution in bench/cases passes its hidden checks, and the folder as it is given does not. The checks that the model sees must be possible, too.
func TestTheCasesOfThisRepository(t *testing.T) {
	b := newBed(t)
	root, _ := filepath.Abs("../../bench")
	out, _ := b.says(0, "check", root)
	if strings.Count(out, "ok  ") != 20 || strings.Contains(out, "nobody knows") {
		t.Error(out)
	}
	visible := regexp.MustCompile("(?m)^  check: `(.*)`$")
	for _, top := range []string{root + "/cases", "examples"} {
		tasks, _ := filepath.Glob(top + "/*/TASK.md")
		for _, name := range tasks {
			folder := t.TempDir()
			if err := copyTree(filepath.Join(filepath.Dir(name), "solution"), folder); err != nil {
				t.Fatal(err)
			}
			data, _ := os.ReadFile(name)
			for _, check := range visible.FindAllStringSubmatch(string(data), -1) {
				if said, code, _ := shell(check[1], folder, "", 60, nil); code != 0 {
					t.Errorf("%s: its solution does not pass %s: %s", name, check[1], said)
				}
			}
		}
	}
}

func TestAFolderWithoutCasesIsSaidInWords(t *testing.T) {
	t.Chdir(t.TempDir())
	_, err := findCases([]string{"."})
	if err == nil || !strings.Contains(err.Error(), "no cases in this folder") || !strings.Contains(err.Error(), "Name the folder that has them") {
		t.Error(err)
	}
}
