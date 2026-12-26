package bench

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

// What clig.dev asks for: help, suggestions, the settings file, the key, Ctrl-C.

func TestTheHelpIsCompleteAndNarrow(t *testing.T) {
	b := newBed(t)
	for command, options := range map[string]string{"": "", "init": "", "check": "--check-seconds --json", "show": "--json", "compare": "--json",
		"run": "--model --runs --jobs --out --work --bin --url --hours --check-seconds --json --quiet --api-key-file"} {
		args := append(strings.Fields(command), "--help")
		text, _ := b.says(0, args...)
		lines := strings.Split(text, "\n")
		if !slices.Contains(lines[:min(4, len(lines))], "EXAMPLES") {
			t.Errorf("%s: no example at the start", command)
		}
		for _, line := range lines {
			if len(line) > 80 {
				t.Errorf("%s: too long: %s", command, line)
			}
		}
		for _, o := range append(strings.Fields(options), "--help") {
			if !strings.Contains(text, "\n  "+o+" ") && !strings.Contains(text, ", "+o+" ") {
				t.Errorf("%s: %s is not in the help", command, o)
			}
		}
	}
}

func TestAMistakeNamesWhatWasMeant(t *testing.T) {
	b := newBed(t)
	b.simple("a")
	for want, args := range map[string][]string{"did you mean: untildone bench show": {"shwo"}, "did you mean: untildone bench compare": {"diff"}, "did you mean: --model": {"run", "--modle", "x"},
		"--api-key-file cannot be given to the runs; put it before": {"run", "--", "--api-key-file=x"}, "--dry-run cannot": {"run", "--", "--dry-run"}} {
		if out, messages := b.says(2, args...); out != "" || !strings.Contains(messages, want) || !strings.Contains(messages, "\nMore: untildone bench") {
			t.Errorf("%q: %q %q", args, out, messages)
		}
	}
	out, _ := b.says(0, "check", "cases", "--json")
	if same, _ := b.says(0, "--no-color", "--json", "check", "cases", "--no-input"); same != out {
		t.Errorf("%q, and %q", out, same)
	}
}

// The file of the user counts, once, and is in the results. That of the folder where the bench was started does not; one in a case belongs to the case.
func TestSettingsFiles(t *testing.T) {
	b := newBed(t)
	b.simple("a", "b")
	b.put("untildone.conf", "effort = 1\n")
	b.put("cases/b/start/untildone.conf", "stall-turns = 9\neffort = 2\n")
	user := filepath.Join(b.home, ".config", "untildone", "config")
	os.MkdirAll(filepath.Dir(user), 0o777)
	write := func(text string) {
		if err := os.WriteFile(user, []byte(text), 0o666); err != nil {
			t.Fatal(err)
		}
	}
	write("url = " + b.url + "\nmodel = good\nturns = 7\neffort = 21\nquiet = yes\nstrict = no\n")
	b.env = []string{"UNTILDONE_URL="}
	b.act = func(string, string) string {
		write("turns = 3\nctx = 4096\n") // while the bench is at work
		return "echo right > out.txt"
	}
	_, messages := b.says(0, "run", "cases", "--runs", "1")
	b.has(messages, "From your settings file: --effort=21 --model=good --turns=7 --url=")
	for _, r := range b.rows() {
		var state struct{ Config map[string]any }
		json.Unmarshal([]byte(b.text(r.Folder+"/.untildone/state.json")), &state)
		c, stall := state.Config, 4.0
		if r.Case == "b" {
			stall = 9
		}
		if strings.Join(r.Setup.Options, " ") != "--effort=21 --turns=7" || r.Model != "good" || r.Setup.URL != b.url || c["effort"] != 21.0 || c["attempt_turns"] != 7.0 || c["ctx"] == 4096.0 || c["stall_turns"] != stall {
			t.Errorf("%s: %+v\n%v", r.Case, r.Setup, c)
		}
	}
	write("effort = 21\nurl = " + b.url + "\nturns = 7\n") // in another order it is the same
	b.says(0, "run", "cases", "--runs", "1", "--model", "good")
	write("turns = 3\nurl = " + b.url + "\n")
	_, messages = b.says(3, "run", "cases", "--runs", "1", "--model", "good")
	b.has(messages, "was made in another way", "options: --turns=3, and --effort=21 --turns=7")
	write("modle = x\n")
	_, messages = b.says(2, "run", "cases")
	b.has(messages, "config, line 1", "Did you mean: model")
	b.env = append(b.env, "UNTILDONE_CONFIG=") // none
	b.says(0, "run", "cases", "--runs", "1", "--model", "good", "--url", b.url, "--out", "plain.jsonl")
	b.has(b.text("plain.jsonl"), `"options":[]`)
}

func TestTheKeyComesFromAFile(t *testing.T) {
	b := newBed(t)
	b.simple("a")
	b.key = "sesame-99"
	b.put("key.txt", b.key+"\n")
	args := []string{"run", "--runs", "1", "--model", "good"}
	_, messages := b.says(3, args...)
	b.has(messages, "wants a key", "--api-key-file")
	b.says(0, append(args, "--api-key-file", "key.txt")...)
	if r := b.rows(); len(r) != 1 || !r[0].Passed || strings.Contains(b.text("bench-results.jsonl")+b.text(r[0].Folder+"/.untildone/state.json"), b.key) {
		t.Errorf("%+v", r)
	}
	b.put("empty.txt", "")
	for _, name := range []string{"empty.txt", "none.txt"} {
		_, messages = b.says(3, append(args, "--api-key-file", name)...)
		b.has(messages, "--api-key-file: ")
	}
	cmd := b.command(append(args, "--api-key-file", "-", "--out", "stdin.jsonl")...)
	cmd.Stdin = strings.NewReader(b.key)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Errorf("%v\n%s", err, out)
	}
}

// The first SIGTERM only ends the command of the model: SPEC.md, 8.1. The bench has to know that.
func TestCtrlCWhileACommandOfTheModelRuns(t *testing.T) {
	b := newBed(t)
	b.simple("a")
	b.act = func(string, string) string { return "touch began; sleep 77; echo right > out.txt" }
	cmd := b.command("run", "--model", "good", "--runs", "1")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	b.until(func() bool { return len(b.inWork("*/*/project/began")) > 0 })
	begin := time.Now()
	cmd.Process.Signal(syscall.SIGINT)
	cmd.Wait()
	if code, took := cmd.ProcessState.ExitCode(), time.Since(begin); code != 130 || took > 8*time.Second || len(b.left()) > 0 {
		t.Errorf("%d after %v, left %v", code, took, b.left())
	}
}

func TestCtrlCWhileTheServerIsSilent(t *testing.T) {
	b := newBed(t)
	b.simple("a")
	deaf, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer deaf.Close()
	cmd := b.command("run", "--url", "http://"+deaf.Addr().String()+"/v1")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if _, err := deaf.Accept(); err != nil {
		t.Fatal(err)
	}
	begin := time.Now()
	cmd.Process.Signal(syscall.SIGINT)
	cmd.Wait()
	if code, took := cmd.ProcessState.ExitCode(), time.Since(begin); code != 130 || took > 2*time.Second {
		t.Errorf("%d after %v", code, took)
	}
}
