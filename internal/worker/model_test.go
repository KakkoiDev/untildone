package worker

import (
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/KakkoiDev/untildone/internal/py"
)

// A model that behaves badly on purpose. What it says to request n depends on n, the seed and the request, and on nothing else, so
// two workers that ask the same get the same.

type answer struct {
	text     string
	thinking string
	how      string // "" good; http, drop, off (broken off in the middle), cut (length), stall, hang (not a word)
	tokens   bool   // the server counts tokens
}

type badModel struct {
	*httptest.Server
	sync.Mutex
	requests []string
	window   int // characters / 4 that fit, as a server without truncation refuses them
	script   func(int, *asked) answer
	before   func(n int) bool // called with the lock held. false: whoever asked is dead now
}

// asked is a request, read.
type asked struct {
	body   *py.Object
	system string
	last   string // the last message of the user
	opened string // what was already written of the answer
	schema string
}

func read(body string) *asked {
	value, err := py.Loads(body)
	must(err)
	q := &asked{body: value.(*py.Object)}
	for _, one := range q.body.Get("messages").([]any) {
		m := one.(*py.Object)
		text := m.String("content")
		q.opened = ""
		switch m.String("role") {
		case "system":
			q.system = text
		case "user":
			q.last = text
		default:
			q.opened = text
		}
	}
	if format, _ := q.body.Get("response_format").(*py.Object); format != nil {
		q.schema = py.Dumps(format, false)
	}
	return q
}

func serve(window int, script func(int, *asked) answer) *badModel {
	m := &badModel{window: window, script: script, before: func(int) bool { return true }}
	m.Server = httptest.NewServer(http.HandlerFunc(func(out http.ResponseWriter, in *http.Request) {
		if in.Method == "GET" {
			fmt.Fprint(out, `{"data": [{"id": "bad"}]}`)
			return
		}
		if !strings.HasSuffix(in.URL.Path, "/chat/completions") { // a question about the server that this one does not know
			http.NotFound(out, in)
			return
		}
		raw, err := io.ReadAll(in.Body)
		if err != nil {
			return
		}
		m.Lock()
		n := len(m.requests)
		m.requests = append(m.requests, string(raw))
		alive := m.before(n)
		m.Unlock()
		if !alive {
			panic(http.ErrAbortHandler)
		}
		q := read(string(raw))
		size := 0
		for _, one := range q.body.Get("messages").([]any) {
			size += py.Len(one.(*py.Object).String("content"))
		}
		if size/4 > m.window {
			http.Error(out, fmt.Sprintf(`{"error": {"message": "request (%d tokens) exceeds the available context size"}}`, size/4), 400)
			return
		}
		a := m.script(n, q)
		switch a.how {
		case "http":
			http.Error(out, `{"error": "Compute error"}`, 500)
			return
		case "drop":
			panic(http.ErrAbortHandler)
		case "hang":
			a.text = ""
		case "off":
			a.text = py.Head(a.text, py.Len(a.text)*2/3)
		}
		say := func(value any) {
			data, _ := json.Marshal(value)
			fmt.Fprintf(out, "data: %s\n\n", data)
		}
		type object = map[string]any
		for part := range slices.Chunk([]rune(a.thinking), 50) {
			say(object{"choices": []any{object{"delta": object{"reasoning_content": string(part)}}}})
		}
		for part := range slices.Chunk([]rune(a.text), 40) {
			say(object{"choices": []any{object{"delta": object{"content": string(part)}}}})
		}
		if a.how == "off" {
			out.(http.Flusher).Flush()
			panic(http.ErrAbortHandler)
		}
		if a.how == "stall" || a.how == "hang" {
			out.(http.Flusher).Flush()
			select {
			case <-in.Context().Done():
			case <-time.After(20 * time.Second):
			}
			return
		}
		finish := "stop"
		if a.how == "cut" {
			finish = "length"
		}
		end := object{"choices": []any{object{"delta": object{}, "finish_reason": finish}}}
		if a.tokens {
			end["usage"] = object{"prompt_tokens": size / 3, "completion_tokens": py.Len(a.text)/4 + 1}
		}
		say(end)
		fmt.Fprint(out, "data: [DONE]\n\n")
	}))
	return m
}

// ---- a model of chance ----

// world is what the model knows: the commands it gives, and the files and checks it proposes in a plan.
type world struct{ commands, names, checks []string }

// plain says the same on every system: no text of a program, of bash or of Python that differs between versions.
var plain = world{
	commands: []string{"ls", "cat a.txt 2>/dev/null", "echo ok > out.txt", "mkdir -p keep; test ! -f a.txt || mv a.txt keep/", "rm -f old.txt", "false", "mkdir -p results; cp story.txt results/ 2>/dev/null",
		"echo two > x.txt", "echo one > x.txt", "touch done.log", "echo hi there", "echo 'port = 1' > config.json", "cat old.txt > keep.txt 2>/dev/null; rm -f old.txt", "echo '<title>Tea</title>' > index.html",
		"rm -rf keep results", "cat /workspace/a.txt 2>/dev/null", "exit 3", "echo ok >> x.txt"},
	names: []string{"out.txt", "words.txt", "README.md", "story.txt", "x.txt", "a.txt", "results/story.txt"},
	checks: []string{"grep -q ok out.txt", "test ! -e story.txt", "`grep -q 5 words.txt`", "true", "echo x > made.txt", "grep -q TASK TASK.md", "test -s x.txt; test -s out.txt",
		"test ! -e old.txt", "", "test -s README.md && grep -q words README.md"},
}

var everywhere = world{commands: commands, names: []string{"out.txt", "words.py", "README.md", "story.txt", "x.txt", "a.txt", "results/story.txt"},
	checks: []string{"grep -q ok out.txt", "test ! -e story.txt", "`python3 words.py | grep -q 5`", "true", "echo x > made.txt", "nosuch x", "grep -q TASK TASK.md", "test -s x.txt; test -s out.txt",
		"test ! -e old.txt", "grep -q 'words README.md", "", "test -s README.md && grep -q words README.md"}}

var commands = []string{"ls", "cat a.txt", "echo ok > out.txt", "mkdir -p keep && mv a.txt keep/", "rm old.txt", "python3 main.py", "false", "nosuchcommand x", "cp story.txt results/",
	"mkdir results", "mkdir results && cp story.txt results/", "echo broken > calc.py", "cat test_calc.py", "sed -i s/o/0/ out.txt", "echo two > x.txt", "echo one > x.txt", "touch done.log", "echo hi there",
	"python3 -c 'print(1/0)'", "grep -n def *.py", "echo 'port = 1' > config.json", "sed -i 's/line 100/line 100 fixed/' big.txt", "cat old.txt > keep.txt; rm -f old.txt", "echo '<title>Tea</title>' > index.html",
	"mkdir calc.py", "echo x >> test_calc.py", "printf 'ü\\n' > ü.txt", "rm -rf keep results", "cat /workspace/a.txt", "exit 3"}

var paths = []string{"a.txt", "out.txt", "calc.py", "main.py", "test_calc.py", "index.html", "style.css", "x.txt", "old.txt", "config.json", "big.txt", "README.md", "words.py", "../outside.txt", "keep/a.txt", "/etc/passwd",
	"results/story.txt", "greet.py", "nothing.md", "story.txt"}

var contents = map[string][]string{
	"out.txt": {"ok\n", "no\n", "nothing yet\n", "o k\n"},
	"calc.py": {"def add(a, b):\n    return a + b\n\ndef sub(a, b):\n    return a - b\n", "def add(a, b):\n    return a + b\n", "def add(a, b):\n    return a - b\n\ndef sub(a, b):\n    return a - b\n",
		"def add(a, b):\n    return a + b\n\ndef sub(a, b):\n    return b - a\n", "def add(a b):\n    return\n", "from calc import add\nadd(1, 2)\n"},
	"main.py":     {"from calc import add\nprint(add(20, 22))\n", "print(add(20, 22))\n", "from calc import add\nprint(add(20, 20))\n", "print(42)\n"},
	"index.html":  {"<title>Tea</title>\n<p>Green</p>\n<footer>us</footer>\n", "<title>Tea</title>\n<p>Green</p>\n", "<title>Coffee</title>\n<footer>us</footer>\n", "<link href=\"style.css\">\n<title>Tea</title>\n<footer>us</footer>\n"},
	"style.css":   {"body { color: red }\n", "body { }\n"},
	"x.txt":       {"one\n", "two\n", "one\ntwo\n", "three\n"},
	"config.json": {"{\"port\": 8080}\n", "{\"port\": 80}\n", "{port: 8080}\n", "{\n  \"name\": \"x\",\n  \"port\": \"8080\"\n}\n"},
	"words.py":    {"import sys\nprint(len(open('story.txt').read().split()))\n", "count = 3\nprint(count)\n", "def words(text):\n    return text.split()\n"},
	"README.md":   {"# Words\n\nRun it:\n\n```bash\npython3 words.py\n```\n\nIt counts words.\n", "words\n", "# calc\n"},
	"greet.py":    {"def greet(name):\n    return 'Hello, ' + name\n", "def greet(name):\n    return 'hello, ' + name.lower()\n", "def greet(name):\n    return name\n", "def greet(name):\n    return 'HELLO, ' + name.upper() + '!'\n"},
	"":            {"some text\n", "é ü 名前\n", "a\nb\nc\nd\ne\nf\n", "ok one two Tea footer color 8080\n"},
}

var prose = []string{"I will now write the file.", "", "The function returns the wrong value because `a - b` is \"wrong\".", "The text is missing.", "Sure! Here is the plan:\n1. look\n2. act", "<think>hm</think>It must be `+`.", "{\"tool\": \"fly\"}",
	"{\"thought\": \"cut off in the mid", "```bash\necho ok > out.txt\n```", "{}", "null", "<think>never ends", "{\"thought\": \"x\", \"tool\": \"write_file\", \"path\": \"out.txt\", \"content\": \"a\\nb\\nc\\nd\\ne\\nf\\ng"}

func pick[T any](r *rand.Rand, from []T) T { return from[r.IntN(len(from))] }

// chance makes a model with a temper of its own: how often it is wrong, repeats itself, fails.
func chance(seed uint64) func(int, *asked) answer { return chanceIn(everywhere, seed) }

func chanceIn(in world, seed uint64) func(int, *asked) answer {
	temper := rand.New(rand.NewPCG(seed, 99))
	wrong, stuck, broken, few := 0.05+0.3*temper.Float64(), 0.5*temper.Float64(), 0.0, temper.IntN(3) == 0
	if temper.IntN(3) == 0 {
		broken = 0.12
	}
	tokens := temper.IntN(3) > 0
	return func(n int, q *asked) answer {
		r := rand.New(rand.NewPCG(seed, uint64(n)))
		if r.Float64() < stuck {
			r = rand.New(rand.NewPCG(seed, uint64(1000+n/8))) // says the same for a while
		}
		if r.Float64() < broken {
			return answer{how: pick(r, []string{"http", "drop", "http"})}
		}
		off := r.Float64() < broken
		a := answer{tokens: tokens}
		if few { // knows only a part of the world
			r = rand.New(rand.NewPCG(seed, uint64(r.IntN(6))))
		}
		switch {
		case strings.HasPrefix(q.system, "You find mistakes"):
			a.text = pick(r, prose)
		case strings.HasPrefix(q.system, "You edit files one line"):
			a.text = line(r, q, wrong)
		case strings.HasPrefix(q.system, "You plan work"):
			a.text = plan(r, q, wrong, in)
		case strings.HasPrefix(q.system, "You write one file") || strings.Contains(q.last, "Reply with one ``` code block and nothing else."):
			a.text, a.how = body(r, q, wrong)
		default:
			a.text, a.how, a.thinking = action(r, q, wrong, in)
		}
		if off {
			a.how = "off"
		}
		return a
	}
}

func action(r *rand.Rand, q *asked, wrong float64, in world) (text, how, thinking string) {
	if r.Float64() < wrong {
		switch r.IntN(6) {
		case 0:
			return strings.Repeat("and again ", 80), "", ""
		case 1:
			return `{"thought":"long`, "cut", ""
		case 2:
			var out strings.Builder
			for n := range 60 {
				fmt.Fprintf(&out, "Option %d: maybe line %d. ", n*7919%9973, n)
			}
			return "", "", out.String()
		default:
			return pick(r, prose), "", ""
		}
	}
	tool, path := pick(r, []string{"run", "run", "write_file", "write_file", "write_file", "read_file", "note", "done", "append_file", "delete", "edit_lines"}), pick(r, paths)
	if q.schema != "" { // it can only say what the schema allows
		format := q.body.Get("response_format").(*py.Object).Get("json_schema").(*py.Object).Get("schema").(*py.Object)
		options := format.Get("anyOf").([]any)
		if len(options) == 0 {
			return "{}", "", ""
		}
		properties := pick(r, options).(*py.Object).Get("properties").(*py.Object)
		tool = properties.Get("tool").(*py.Object).String("const")
		if place, _ := properties.Get("path").(*py.Object); place.Has("enum") {
			path = pick(r, place.Get("enum").([]any)).(string)
		}
	}
	out := py.NewObject("thought", pick(r, []string{"", "Do it.", "It's \"needed\"", "ü"}), "tool", tool)
	switch tool {
	case "run":
		out.Set("command", pick(r, in.commands))
	case "note":
		out.Set("text", pick(r, []string{"the port is 8080", "a  fact\nin two lines", "", "x"}))
	case "done":
	case "edit_lines":
		out.Set("path", path)
		out.Set("first", r.IntN(105))
		out.Set("last", r.IntN(105))
	default:
		out.Set("path", path)
		if tool == "read_file" && r.IntN(4) == 0 {
			out.Set("from_line", r.IntN(300))
		}
	}
	if q.schema == "" && r.IntN(4) == 0 { // the usual other shapes
		switch r.IntN(3) {
		case 0:
			args := out.Copy()
			args.Delete("tool")
			return py.Dumps(py.NewObject("name", tool, "arguments", args), false), "", ""
		case 1:
			if tool == "write_file" {
				out.Set("content", content(r, path))
			}
		case 2:
			return "Here it is:\n" + py.Dumps(out, true) + "\nDone.", "", ""
		}
	}
	return py.Dumps(out, r.IntN(2) == 0), "", ""
}

func content(r *rand.Rand, path string) string {
	known := contents[path]
	if known == nil {
		known = contents[""]
	}
	return pick(r, known)
}

func body(r *rand.Rand, q *asked, wrong float64) (text, how string) {
	path := ""
	for name := range contents {
		if name != "" && (strings.Contains(q.last, "content of "+name) || strings.Contains(q.last, "end of "+name)) && len(name) > len(path) {
			path = name
		}
	}
	out := content(r, path)
	if q.opened == "" || r.IntN(5) == 0 { // a server that ignores what was written for it
		out = "```\n" + out
	}
	if r.Float64() >= wrong {
		return out + "```", ""
	}
	switch r.IntN(9) {
	case 0:
		return out, "cut"
	case 1:
		return out + "--- a.txt\na\n", ""
	case 2:
		return out + "assert add(1, 2) == 3\nassert sub(5, 3) == 2\n" + strings.Repeat("more\n", r.IntN(500)), ""
	case 3:
		return strings.TrimSuffix(out, "\n") + "\nIt is right when this command succeeds: x\n", ""
	case 4:
		return `{"thought":"next","tool":"run","command":"ls"}`, ""
	case 5:
		return strings.ReplaceAll(content(r, path), "\n", "\\n"), ""
	case 6:
		return strings.Repeat("the same line\n", 60), ""
	case 7:
		return "", ""
	}
	return pick(r, prose), pick(r, []string{"", "cut"})
}

func line(r *rand.Rand, q *asked, wrong float64) string {
	if r.Float64() < wrong {
		return pick(r, prose)
	}
	if strings.Contains(q.last, `{"line": number}`) {
		return fmt.Sprintf(`{"line": %d}`, r.IntN(7))
	}
	if strings.Contains(q.last, `{"after": number}`) {
		return pick(r, []string{`{"after": 0}`, `{"after": 1}`, `{"after": 99}`, `{"after": "2"}`, `{"after": true}`, "after 3"})
	}
	return pick(r, []string{"return a + b", "    return a - b\n```", "return b - a", "def add(a, b):\n    return a + b", "<title>Tea</title>", "<footer>us</footer>\n```\n", "```python\nprint(42)\n```", "ok", "one", "two", "color: blue",
		"\"port\": 8080", "return 'Hello, ' + name", "print(add(20, 22))", "", "style.css"})
}

func plan(r *rand.Rand, q *asked, wrong float64, in world) string {
	if r.Float64() < wrong {
		return pick(r, append([]string{`{"steps": []}`, `{"steps": ["Write out.txt with ok", "Say hello"]}`, `{"steps": [{"file": 3, "do": 4}, null]}`, `{"file": 1, "check": 2}`, `{"answer": null}`}, prose...))
	}
	words := [][]string{{"ok"}, {"import", "print"}, {"words"}, {"it's", "one"}, {"zz", "zz"}, {"a"}}
	switch {
	case strings.Contains(q.last, "Answer change or read") || strings.Contains(q.last, "now (read)"):
		return fmt.Sprintf(`{"answer": "%s"}`, pick(r, []string{"read", "read", "change"}))
	case strings.Contains(q.last, "Write one shell command"):
		return py.Dumps(py.NewObject("file", pick(r, in.names), "check", pick(r, in.checks)), false)
	case strings.Contains(q.last, "which one or two short words"):
		return py.Dumps(py.NewObject("file", pick(r, in.names), "contains", pick(r, words)), false)
	}
	steps := []any{}
	for range 1 + r.IntN(4) {
		name := pick(r, in.names)
		steps = append(steps, py.NewObject("asked", "it", "file", name, "do", pick(r, []string{"Write " + name + " with ok", "Count the words", "Put one line in it"}), "contains", pick(r, words)))
	}
	return py.Dumps(py.NewObject("steps", steps), false)
}
