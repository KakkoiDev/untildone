package worker

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/py"
)

// The goals and the plans here are those of recorded runs with an 8B model, but for the texts, which are shortened.
const (
	twinsGoal = "Write a shell script twins.sh: `bash twins.sh FOLDER` finds files with the same content in a folder and everything below it. " +
		"For each group of equal files it prints one line with their paths, sorted, with a space between them. Files without a twin are not printed."
	pageGoal = "Write md2html.py: `python3 md2html.py FILE.md` prints the page as HTML. It must know headings (# and ##), paragraphs, **bold** and lists with -.\n" +
		"page.md and page.html are an example."
	statsGoal = "The file access.log is the log of a web server. Write logstats.py: `python3 logstats.py access.log` prints how many requests there were for each " +
		"status code, one per line like `200 5`, the most frequent first.\nThen save what it prints for access.log in stats.txt."
	csvGoal = "Write csvjson.py. `python3 csvjson.py FILE` reads a CSV file with a header and prints it as a JSON list of objects, all values as text.\n" +
		"A file that does not exist gives a message on stderr and exit code 1.\ndata/orders.csv and data/orders.json show what goes in and what comes out.\nWrite tests in test_csvjson.py."
	columnsGoal = "Write a program columns.py that lines up the columns of a table. It reads the table from standard input, with commas between the cells.\n" +
		"Examples are in examples: prices.in goes in, prices.out comes out, and the same for names."
	romanGoal = "Write roman.py. `python3 roman.py NUMBER` prints the number as a Roman numeral, for 1 to 3999.\n" +
		"Anything else gives a message on stderr and exit code 1.\nWrite tests in test_roman.py and explain the program in README.md."
)

// row is a step of a plan: the thing, its file, what to do.
type row [3]string

// planFrom plans with a model that gives the first plan to the first question and the second to the other, and says of every
// file that is there that it is only read.
func planFrom(t *testing.T, goal string, files []string, first, second []row) (texts []string, journal string) {
	t.Helper()
	give := func(rows []row) answer {
		var out []any
		for _, r := range rows {
			out = append(out, py.NewObject("asked", r[0], "file", r[1], "do", r[2], "contains", []any{"zebra"}))
		}
		return answer{text: py.Dumps(py.NewObject("steps", out), false)}
	}
	w, _ := idle(t, nil, func(_ int, q *asked) answer {
		switch {
		case strings.Contains(q.last, "as few as possible"):
			return give(first)
		case strings.Contains(q.last, "from its first word"):
			return give(second)
		}
		return answer{text: `{"answer":"read"}`}
	})
	w.state.Goal = goal
	there := map[string]string{}
	for _, name := range files {
		there[name] = "a\n"
	}
	fill(t, w, there)
	w.Plan(true)
	for _, step := range w.state.Steps {
		texts = append(texts, step.Text)
		if strings.Contains(step.Check, "zebra") {
			texts = append(texts, "CHECK "+step.Check)
		}
	}
	said, _ := os.ReadFile(filepath.Join(w.store.Dir, "journal.jsonl"))
	return texts, string(said)
}

// TestThePlanWithWhatTheTaskSpeaksOfIsTaken. The plan with more new files was, and in five of the recorded runs that was the worse one.
func TestThePlanWithWhatTheTaskSpeaksOfIsTaken(t *testing.T) {
	plan := func(names ...string) (out []row) {
		for _, name := range names {
			thing, name, has := strings.Cut(name, "=")
			if !has {
				thing, name = "the idea of a model", thing
			}
			out = append(out, row{thing, name, "What is asked for"})
		}
		return out
	}
	orders := []string{"data/orders.csv", "data/orders.json"}
	for _, c := range []struct {
		name, goal    string
		files         []string
		first, second []row
		wants, before int // which plan is taken, and which one was
	}{
		{"examples of the user are no new files", columnsGoal, []string{"examples/prices.in", "examples/prices.out", "examples/names.in", "examples/names.out"},
			plan("columns.py"), plan("columns.py", "prices.in", "prices.out", "names.in"), 1, 2},
		{"files that nobody spoke of", pageGoal, []string{"page.md", "page.html"}, plan("md2html.py", "page.html"), plan("md2html.py", "Task.md", "Task.html", "test.md"), 1, 2},
		{"a copy that nobody asked for", statsGoal, []string{"access.log"}, plan("logstats.py", "stats.txt", "access.log"), plan("logstats.py", "stats.txt", "stats.txt.bak"), 1, 2},
		{"as many, and the first writes the examples", csvGoal, orders, plan("csvjson.py", "data/orders.csv", "data/orders.json", "test_csvjson.py"), plan("csvjson.py", "test_csvjson.py"), 2, 1},
		{"the first forgets the script", "Write a Python script that sums the amount column of sales.csv, and save the result in total.txt", []string{"sales.csv"},
			plan("sales.csv"), plan("Write a Python script=script.py", "total.txt"), 2, 2},
		{"the first forgets the stylesheet, which has no name in the task", "Write index.html about tea, with a stylesheet", nil, plan("index.html"), plan("index.html", "a stylesheet=tea.css"), 2, 2},
		{"as many of each: the first", romanGoal, nil, plan("roman.py", "test_roman.py"), plan("README.md", "test_roman.py"), 1, 1},
		{"a file to change says nothing against a plan", "Write NOTES.md and change index.html so that it links to it", []string{"index.html"}, plan("NOTES.md", "index.html"), plan("NOTES.md"), 1, 1},
		{"Japanese has no space before a name", "story.txtの単語を数えて、結果をresult.txtに書く。説明をabout.mdに書く", []string{"story.txt"}, plan("result.txt"), plan("result.txt", "about.md"), 2, 2},
		{"a task without names: the number counts", "Make a site about tea", nil, plan("index.html"), plan("index.html", "tea.css"), 2, 2},
	} {
		w := planner(t, c.goal)
		for _, name := range c.files {
			fill(t, w, map[string]string{name: "a\n"})
		}
		read := func(rows []row) []part {
			var out []any
			for _, r := range rows {
				out = append(out, py.NewObject("asked", r[0], "file", r[1], "do", r[2]))
			}
			return w.sound(planned(out), map[string]bool{})
		}
		taken := func() int {
			if w.better(read(c.second), read(c.first)) {
				return 2
			}
			return 1
		}
		if got := taken(); got != c.wants {
			t.Errorf("%s: plan %d is taken", c.name, got)
		}
		t.Setenv("UNTILDONE_WITHOUT", "asked-plan")
		if got := taken(); got != c.before {
			t.Errorf("%s, without the rule: plan %d is taken", c.name, got)
		}
		t.Setenv("UNTILDONE_WITHOUT", "")
	}
	w := planner(t, "x")
	if !w.better(nil, nil) || w.better(nil, read1("a.txt")) || !w.better(read1("a.txt"), nil) {
		t.Error("no plan is never better than one")
	}
}

// TestInventedFilesGetNoStep is the same from end to end: the two plans of today/mdhtml.
func TestInventedFilesGetNoStep(t *testing.T) {
	first, second := []row{{"x", "md2html.py", "Print the page as HTML"}}, []row{{"x", "md2html.py", "Print the page"}, {"x", "Task.html", "The page of the task"}, {"x", "test.md", "A page to try"}}
	if got, _ := planFrom(t, pageGoal, []string{"page.md", "page.html"}, first, second); !slices.Equal(got, []string{"Write md2html.py: Print the page as HTML"}) {
		t.Errorf("%q", got)
	}
}

func read1(name string) []part { return []part{{key: name, do: "Write " + name}} }
