package cli

import (
	"io"
	"os"
	"os/signal"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/term"
	"golang.org/x/sys/unix"

	"github.com/KakkoiDev/untildone/internal/plan"
	"github.com/KakkoiDev/untildone/internal/py"
)

// What a person types at the terminal of `plan`. The line mode of the terminal is no good for that: it cannot tell a pasted line from a typed
// one, so the rest of a pasted text answered the questions that came next, and on a Mac it takes no line of more than 1024 characters.
// So the keys are read one by one, and the terminal marks what is pasted. A pasted text never answers: only Enter does.

const pasteBegins, pasteEnds = "\x1b[200~", "\x1b[201~"

var (
	keySequence = regexp.MustCompile(`^\x1b(?:\[[0-?]*[ -/]*[@-~]|O[ -~])`)
	keyBegun    = regexp.MustCompile(`^\x1b(?:\[[0-?]*[ -/]*|O)?$`) // the rest of it is still to come
)

// keys holds the terminal for the whole talk: what is pasted while the model thinks must not become answers either.
type keys struct {
	before *term.State // how the terminal was; nil: it is not ours, and answers are read line by line
	held   bool        // with before, up and below: guarded by drawing
	input  chan string // what was read
	again  chan struct{}
	rest   string // read, but not used yet
	text   string // the answer so far
	at     int    // the cursor, a place in text
	up     int    // lines of the drawn answer above the cursor
	below  int    // and below it
}

// hold takes the terminal, if there is one that can do it. Ctrl-C stays a signal.
func (k *keys) hold() {
	if !isTerminal(os.Stdin) || !isTerminal(os.Stdout) || os.Getenv("TERM") == "dumb" {
		return
	}
	drawing.Lock()
	defer drawing.Unlock()
	before, err := term.GetState(os.Stdin.Fd())
	if err != nil || tidy.ending.Load() {
		return
	}
	k.before, k.held, k.input, k.again = before, true, make(chan string, 4096), make(chan struct{}, 1)
	signs := make(chan os.Signal, 8)
	signal.Notify(signs, syscall.SIGWINCH, syscall.SIGCONT, syscall.SIGQUIT)
	k.set()
	go func() {
		defer close(k.input)
		for part := make([]byte, 4096); ; {
			n, err := os.Stdin.Read(part)
			if n > 0 {
				k.input <- string(part[:n])
			}
			if err != nil {
				return
			}
		}
	}()
	go func() {
		for sign := range signs {
			switch sign {
			case syscall.SIGQUIT: // the end that Go gives it, but with a terminal that works
				k.release()
				signal.Reset(syscall.SIGQUIT)
				syscall.Kill(os.Getpid(), syscall.SIGQUIT)
			case syscall.SIGCONT: // after Ctrl-Z the shell has had the terminal, and has written to it
				drawing.Lock()
				k.up, k.below = 0, 0
				if k.held {
					k.set()
				}
				drawing.Unlock()
			}
			select {
			case k.again <- struct{}{}:
			default:
			}
		}
	}()
}

// background: who changes the terminal from there is stopped by the system.
func background() bool {
	front, err := unix.IoctlGetInt(int(os.Stdin.Fd()), unix.TIOCGPGRP)
	return err == nil && front != unix.Getpgrp()
}

func (k *keys) set() {
	if background() {
		return
	}
	now := *k.before
	now.Iflag &^= unix.ICRNL | unix.INLCR | unix.IGNCR
	now.Lflag &^= unix.ICANON | unix.ECHO | unix.ECHONL | unix.IEXTEN
	now.Cc[unix.VMIN], now.Cc[unix.VTIME] = 1, 0
	term.SetState(os.Stdin.Fd(), &now)
	os.Stdout.WriteString("\x1b[?2004h")
}

// release gives the terminal back as it was. It may be called at any time, by anybody.
func (k *keys) release() {
	drawing.Lock()
	defer drawing.Unlock()
	if !k.held {
		return
	}
	k.held = false
	if !background() {
		os.Stdout.WriteString(steer(k.below, "B") + "\x1b[?2004l")
		term.Restore(os.Stdin.Fd(), k.before)
	}
}

// answer is what is typed until Enter; if it may be long, until Enter on an empty line. io.EOF: Ctrl-D, or the terminal is gone.
func (k *keys) answer(long bool) (string, error) {
	k.text, k.at = "", 0
	for {
		for k.rest != "" {
			used, sent, err := k.take(long)
			k.rest = k.rest[used:]
			if sent || err != nil {
				k.wipe()
				text := strings.TrimRight(k.text, "\n")
				say("> " + text) // whole, also what did not fit on the screen
				return text, err
			}
			if used == 0 {
				break
			}
		}
		select { // a long text comes in many parts: it is drawn when it is there
		case part, open := <-k.input:
			if !open {
				return "", io.EOF
			}
			k.rest += part
			continue
		default:
		}
		k.draw()
		select {
		case part, open := <-k.input:
			if !open {
				return "", io.EOF
			}
			k.rest += part
		case <-k.again:
		}
	}
}

// take uses the first key, or the first piece of text, of rest: how much of it, and whether the answer is finished. 0: more has to come.
func (k *keys) take(long bool) (used int, sent bool, err error) {
	if strings.HasPrefix(k.rest, pasteBegins) {
		end := strings.Index(k.rest, pasteEnds)
		if end < 0 {
			return 0, false, nil
		}
		text := py.Newlines(k.rest[len(pasteBegins):end])
		if !long { // one line is wanted
			text = strings.ReplaceAll(strings.Trim(text, "\n"), "\n", " ")
		}
		k.insert(text)
		return end + len(pasteEnds), false, nil
	}
	line := k.text[:k.at]
	line = line[strings.LastIndexByte(line, '\n')+1:] // up to the cursor
	switch c := k.rest[0]; {
	case c == 0x1b:
		key := keySequence.FindString(k.rest)
		if key == "" {
			if keyBegun.MatchString(k.rest) {
				return 0, false, nil
			}
			return 1, false, nil
		}
		switch last := key[len(key)-1]; {
		case last == 'D':
			k.at = k.left()
		case last == 'C':
			k.at = k.right()
		case last == 'H' || key == "\x1b[1~" || key == "\x1b[7~":
			k.at -= len(line)
		case last == 'F' || key == "\x1b[4~" || key == "\x1b[8~":
			k.end()
		case key == "\x1b[3~":
			k.cut(k.at, k.right())
		}
		return len(key), false, nil
	case c == '\r' || c == '\n': // wherever the cursor is, the line is finished
		used, k.at = 1, len(k.text)
		if strings.HasPrefix(k.rest, "\r\n") {
			used = 2
		}
		if !long || k.text == "" || strings.HasSuffix(k.text, "\n") || plan.Command(k.text) {
			return used, true, nil
		}
		k.insert("\n")
		return used, false, nil
	case c == 0x04: // Ctrl-D
		if k.text == "" {
			return 1, false, io.EOF
		}
		return 1, strings.HasSuffix(k.text, "\n"), nil
	case c == 0x7f || c == '\b':
		k.cut(k.left(), k.at)
	case c == 0x15: // Ctrl-U: the line; Ctrl-W: the word. The line mode has them too
		k.cut(k.at-len(line), k.at)
	case c == 0x17:
		k.cut(k.at-len(line)+strings.LastIndexAny(strings.TrimRight(line, " \t"), " \t")+1, k.at)
	case c == 0x01:
		k.at -= len(line)
	case c == 0x05:
		k.end()
	case c >= ' ' || c == '\t':
		n := strings.IndexFunc(k.rest, func(r rune) bool { return r < ' ' && r != '\t' || r == 0x7f })
		if n < 0 {
			n = len(k.rest)
			for back := 1; back < utf8.UTFMax && back <= n; back++ { // half a letter at the end
				if part := k.rest[n-back:]; utf8.RuneStart(part[0]) {
					if !utf8.FullRuneInString(part) {
						n -= back
					}
					break
				}
			}
		}
		k.insert(k.rest[:n])
		return n, false, nil
	}
	return 1, false, nil
}

func (k *keys) insert(text string) {
	text = py.Decode([]byte(text))
	k.text = k.text[:k.at] + text + k.text[k.at:]
	k.at += len(text)
}

func (k *keys) cut(from, to int) { k.text, k.at = k.text[:from]+k.text[to:], from }

func (k *keys) end() {
	if n := strings.IndexByte(k.text[k.at:], '\n'); n >= 0 {
		k.at += n
	} else {
		k.at = len(k.text)
	}
}

// letter is the first one as a person sees it, with its accents and what else belongs to it, and how many columns it takes.
func letter(text string) (string, int) { return ansi.FirstGraphemeCluster(text, ansi.GraphemeWidth) }

func (k *keys) right() int {
	if k.at == len(k.text) {
		return k.at
	}
	one, _ := letter(k.text[k.at:])
	return k.at + len(one)
}

func (k *keys) left() int {
	from := strings.LastIndexByte(k.text[:k.at], '\n') + 1
	if from == k.at {
		return max(0, k.at-1)
	}
	for { // where a letter begins can only be said from the front
		one, _ := letter(k.text[from:])
		if from+len(one) >= k.at {
			return from
		}
		from += len(one)
	}
}

// laid is the answer in rows of a terminal, and where its cursor is.
func laid(text string, at, columns int) (rows []string, y, x int) {
	row, wide := "> ", 2
	for i := 0; ; {
		if i <= at {
			y, x = len(rows), wide
		}
		if i == len(text) {
			return append(rows, row), y, x
		}
		one, width := letter(text[i:])
		first, _ := utf8.DecodeRuneInString(one)
		if first == '\n' {
			rows, row, wide = append(rows, row), "", 0
			i++
			continue
		}
		shown := one
		if first == '\t' {
			width = min(8-wide%8, columns)
			shown = strings.Repeat(" ", width)
		} else if first < ' ' || first >= 0x7f && first < 0xa0 {
			shown, width = "�", 1
		}
		if wide+width > columns {
			rows, row, wide = append(rows, row), "", 0
			if i <= at {
				y, x = len(rows), 0
			}
		}
		row, wide = row+shown, wide+width
		i += len(one)
	}
}

// steer moves the cursor of the terminal n places.
func steer(n int, way string) string {
	if n == 0 {
		return ""
	}
	return "\x1b[" + strconv.Itoa(n) + way
}

// draw shows the answer, or the part of it around the cursor that fits on the screen. The terminal does not break its lines, so the rows are
// ours even where it takes a letter for wider than we do.
func (k *keys) draw() {
	drawing.Lock()
	defer drawing.Unlock()
	if !k.held {
		return
	}
	high, columns, _ := size(os.Stdout)
	high = max(1, high-1)
	rows, y, x := laid(k.text, k.at, max(4, columns-1))
	top := max(0, min(y-high/2, len(rows)-high))
	rows = rows[top:min(len(rows), top+high)]
	erase()
	up := k.up
	k.up, k.below = y-top, len(rows)-1-(y-top)
	os.Stdout.WriteString(steer(up, "A") + "\r\x1b[J\x1b[?7l" + strings.Join(rows, "\r\n") + "\x1b[?7h" + steer(k.below, "A") + "\r" + steer(x, "C"))
}

// wipe takes the drawn answer away.
func (k *keys) wipe() {
	drawing.Lock()
	defer drawing.Unlock()
	if k.held {
		erase()
		os.Stdout.WriteString(steer(k.up, "A") + "\r\x1b[J")
	}
	k.up, k.below = 0, 0
}
