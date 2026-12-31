package cli

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/charmbracelet/x/vt"
	"github.com/creack/pty"
)

// person sits at a terminal, in which a shell has started `untildone plan`.
type person struct {
	*project
	pty    *os.File
	mu     sync.Mutex
	screen *vt.Emulator
	raw    strings.Builder
}

// planner starts it. The model needs wait for its first reply.
func planner(t *testing.T, wait time.Duration) *person {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/models") {
			fmt.Fprint(w, `{"data": [{"id": "m"}]}`)
			return
		} else if !strings.HasSuffix(r.URL.Path, "/chat/completions") {
			http.NotFound(w, r)
			return
		}
		time.Sleep(wait)
		reply, _ := json.Marshal(`{"understanding": ["You want a sum."], "assumptions": [], "questions": []}`)
		fmt.Fprintf(w, "data: {\"choices\": [{\"index\": 0, \"delta\": {\"content\": %s}, \"finish_reason\": \"stop\"}]}\n\ndata: [DONE]\n\n", reply)
	}))
	t.Cleanup(server.Close)
	p := &person{project: newProject(t), screen: vt.NewEmulator(60, 20)}
	program := p.command("plan", "--no-search", "--url", server.URL+"/v1")
	cmd := exec.Command("/bin/sh", append([]string{"-c", `trap : INT QUIT; echo "BEFORE $(stty -g)"; /bin/sh -c 'echo "PID $$"; exec "$0" "$@"' "$0" "$@"; echo "CODE $?"; echo "AFTER $(stty -g)"`}, program.Args...)...)
	cmd.Dir, cmd.Env = program.Dir, append(program.Env, "TERM=xterm-256color")
	var err error
	if p.pty, err = pty.StartWithSize(cmd, &pty.Winsize{Rows: 20, Cols: 60}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); cmd.Wait(); p.pty.Close() })
	go func() {
		for part := make([]byte, 65536); ; {
			n, err := p.pty.Read(part)
			p.mu.Lock()
			p.raw.Write(part[:n])
			p.screen.Write(part[:n])
			p.mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	return p
}

func (p *person) see(what func(screen, raw string) bool, words string) {
	p.Helper()
	for end := time.Now().Add(20 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		p.mu.Lock()
		screen, raw := p.screen.String(), p.raw.String()
		p.mu.Unlock()
		if what(screen, raw) {
			return
		} else if time.Now().After(end) {
			p.Fatalf("not seen: %q. The screen:\n%s\nall:\n%q", words, screen, raw[max(0, len(raw)-3000):])
		}
	}
}

// all is everything that came so far.
func (p *person) all() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.raw.String()
}

func (p *person) sees(words string) {
	p.Helper()
	p.see(func(screen, _ string) bool { return strings.Contains(screen, words) }, words)
}

// keys are typed. A terminal that takes no more is not waited for.
func (p *person) keys(text string) {
	p.Helper()
	done := make(chan struct{})
	go func() { p.pty.WriteString(text); close(done) }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		p.Fatal("the terminal is blocked")
	}
}

// pastes is what a terminal sends when it was asked to mark a pasted text, and when it was not.
func (p *person) pastes(text string) {
	p.Helper()
	text = strings.ReplaceAll(text, "\n", "\r")
	if raw := p.all(); strings.LastIndex(raw, "\x1b[?2004h") > strings.LastIndex(raw, "\x1b[?2004l") {
		text = "\x1b[200~" + text + "\x1b[201~"
	}
	p.keys(text)
}

// ends checks how the program ended, and that the terminal is as it was.
func (p *person) ends(code string) {
	p.Helper()
	p.see(func(_, raw string) bool { return regexp.MustCompile(`AFTER \S+\r`).MatchString(raw) }, "AFTER")
	raw := strings.ReplaceAll(p.all(), "lflag=20000", "lflag=") // PENDIN: a Mac sets it by itself until the next key is read
	got := regexp.MustCompile(`(?s)BEFORE (\S+)\r.*CODE (\d+)\r.*AFTER (\S+)\r`).FindStringSubmatch(raw)
	if got == nil || got[2] != code || got[1] != got[3] || strings.LastIndex(raw, "\x1b[?2004l") < strings.LastIndex(raw, "\x1b[?2004h") {
		p.Fatalf("the end is not as it should be: %q in %q", got, raw)
	}
}

func (p *person) answered(want ...string) {
	p.Helper()
	data, _ := os.ReadFile(p.root + "/.untildone/plan.json")
	var state struct{ Answers []struct{ Text string } }
	if err := json.Unmarshal(data, &state); err != nil {
		p.Fatal(err, string(data))
	}
	var got []string
	for _, a := range state.Answers {
		got = append(got, a.Text)
	}
	if fmt.Sprintf("%q", got) != fmt.Sprintf("%q", want) {
		p.Fatalf("the answers are\n%q\nnot\n%q", got, want)
	}
}

const (
	firstQuestion  = "What do you want to solve?"
	secondQuestion = "Did I understand correctly?"
)

func TestAPastedTextIsOneAnswer(t *testing.T) {
	long := strings.Repeat("a line that is much longer than the line mode of a Mac takes. ", 100)
	many := strings.Repeat("one more line\n", 300) + "the last one"
	for name, text := range map[string]string{
		"with empty lines":  "I have files.\n\nyes\n\nyes\nand want their sum\n",
		"a long line":       long,
		"many lines":        many,
		"tabs and Japanese": "a\tb\n\n日本語のテキスト 👨‍👩‍👧 e\u0301\n\n\tend",
	} {
		t.Run(name, func(t *testing.T) {
			p := planner(t, 0)
			p.sees(firstQuestion)
			p.pastes(text)
			time.Sleep(300 * time.Millisecond)
			p.see(func(screen, _ string) bool { return !strings.Contains(screen, secondQuestion) }, "nothing is sent by a paste")
			p.keys("\r")
			if !strings.HasSuffix(text, "\n") {
				p.keys("\r")
			}
			p.sees(secondQuestion)
			p.keys("quit\r")
			p.ends("130")
			p.answered(strings.TrimRight(text, "\n"), "quit")
		})
	}
}

func TestAPasteConfirmsNothing(t *testing.T) {
	p := planner(t, 1500*time.Millisecond)
	p.sees(firstQuestion)
	p.keys("add up\r\r")
	p.sees("the model thinks")
	p.pastes("yes\nyes\n") // before the question is there
	p.sees("> yes yes")
	p.sees(secondQuestion)
	time.Sleep(300 * time.Millisecond)
	p.answered("add up")
	p.keys("\x15quit\r")
	p.ends("130")
	p.answered("add up", "quit")
}

func TestKeysOfAnAnswer(t *testing.T) {
	for name, c := range map[string][2]string{
		"backspace takes a whole letter": {"日本x\x7f\x7f語 か\u3099\x7f e\u0301\x7f👨‍👩‍👧\x7f🇯🇵\x7f!", "日語  !"},
		"left and right":                 {"acd\x1b[D\x1b[Db\x1b[C\x1bOCe", "abcde"},
		"left past a wide letter":        {"日語\x1b[D本", "日本語"},
		"into the line before":           {"ab\rc\x1b[D\x1b[D\x7fB", "aB\nc"},
		"joined with the line before":    {"ab\rc\x1b[D\x7f", "abc"},
		"start, end and delete":          {"xabc\x1b[H\x1b[3~\x1b[Fd\x01>\x05<", ">abcd<"},
		"a word and a line":              {"one two \x17three\x15four", "four"},
		"a key that means nothing":       {"a\x1b[A\x1b[15~\x1b[1;2P\x07\x1bb", "ab"},
		"Enter in the middle of a line":  {"abc\x1b[D\rd", "abc\nd"},
	} {
		t.Run(name, func(t *testing.T) {
			for _, piece := range []int{1, 1000} { // also when every byte comes alone
				k, sent := keys{}, false
				for rest := c[0] + "\r\r"; rest != ""; {
					n := min(piece, len(rest))
					k.rest, rest = k.rest+rest[:n], rest[n:]
					for k.rest != "" && !sent {
						used, now, err := k.take(true)
						if err != nil {
							t.Fatal(err)
						}
						k.rest, sent = k.rest[used:], now
						if used == 0 {
							break
						}
					}
				}
				if got := strings.TrimRight(k.text, "\n"); got != c[1] || !sent {
					t.Errorf("%q gives %q, not %q (sent: %v)", c[0], got, c[1], sent)
				}
			}
		})
	}
}

func TestLetters(t *testing.T) {
	rows, y, x := laid("日本語abc\n\tx\x1b", 9, 8)
	if fmt.Sprintf("%q %d %d", rows, y, x) != `["> 日本語" "abc" "        " "x�"] 1 0` {
		t.Errorf("%q %d %d", rows, y, x)
	}
}

func TestTheScreenWhileTyping(t *testing.T) {
	p := planner(t, 0)
	p.sees(firstQuestion)
	p.keys("日本語 and " + strings.Repeat("wide words ", 12))
	p.sees("> 日本語 and wide words")
	for _, columns := range []int{40, 90, 60} {
		p.mu.Lock()
		p.screen.Resize(columns, 20)
		p.mu.Unlock()
		if err := pty.Setsize(p.pty, &pty.Winsize{Rows: 20, Cols: uint16(columns)}); err != nil {
			t.Fatal(err)
		}
		p.see(func(screen, _ string) bool { // drawn anew for this width, and once
			for _, row := range strings.Split(screen, "\n") {
				if n := len([]rune(row)); strings.HasPrefix(row, "> 日本語") && n > columns-12 {
					return strings.Count(screen, "日本語") == 1 && strings.Contains(screen, firstQuestion[:20])
				}
			}
			return false
		}, fmt.Sprint(columns, " columns"))
	}
	p.keys("\x17\x17the end\x1b[D\x1b[D\x1b[D")
	p.sees("the end")
	p.keys("\r\r")
	p.sees(secondQuestion)
	p.keys("\x04")
	p.ends("130")
	p.answered("日本語 and "+strings.Repeat("wide words ", 11)+"the end", "quit")
}

func TestTheTerminalIsGivenBack(t *testing.T) {
	pid := func(p *person) (n int) {
		fmt.Sscan(regexp.MustCompile(`PID (\d+)`).FindStringSubmatch(p.all())[1], &n)
		return n
	}
	for name, c := range map[string]struct {
		code string
		stop func(p *person)
	}{
		"Ctrl-C": {"130", func(p *person) { p.keys("\x03") }},
		"Ctrl-D": {"130", func(p *person) { p.keys("\x15\x04") }},
		"kill":   {"130", func(p *person) { syscall.Kill(pid(p), syscall.SIGTERM) }},
		"quit":   {"2", func(p *person) { syscall.Kill(pid(p), syscall.SIGQUIT) }},
	} {
		t.Run(name, func(t *testing.T) {
			p := planner(t, 0)
			p.sees(firstQuestion)
			p.keys("half an ans")
			p.sees("> half an ans")
			c.stop(p)
			p.ends(c.code)
			if name != "quit" && !strings.Contains(p.all(), "Your answers are kept") {
				t.Error("it is not said how to go on")
			}
		})
	}
	t.Run("Ctrl-C while the model thinks", func(t *testing.T) {
		p := planner(t, 5*time.Second)
		p.sees(firstQuestion)
		p.keys("add up\r\r")
		p.sees("the model thinks")
		p.keys("\x03")
		p.ends("130")
		p.answered("add up")
	})
}
