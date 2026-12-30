package worker

import (
	"slices"
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/py"
)

// TestAStepHasTheWordsOfTheUser. The plans are those of recorded runs, shortened: a program that nobody had run, cut off in the
// middle, or a command, stood where the step should say what is wanted.
func TestAStepHasTheWordsOfTheUser(t *testing.T) {
	const script = "cat > /dev/null << 'EOF'\n#!/bin/bash\nfind \"$1\" -type f -exec md5sum {} \\; | sort | uniq -c\nEOF\n"
	const cut = "import re\nhtml = re.sub(r'^#\\s+(.*)', r'<h1>\\1</h1>', content)\n\n# replace paragraphs\np="
	for _, c := range []struct {
		name, goal string
		files      []string
		plan       []row
		want       []string
	}{
		// "in a folder" says where the program looks. The harness must still know which file the step makes.
		{"a script, and a second step for it", twinsGoal, nil, []row{{"x", "twins.sh", script}, {"x", "twins.sh", "chmod +x twins.sh\nEOF\n"}},
			[]string{"Write twins.sh.\nAlso: " + twinsGoal}},
		{"a program that is cut off", pageGoal, []string{"page.md", "page.html"}, []row{{"x", "md2html.py", cut}}, strings.Split(pageGoal, "\n")[:1]},
		{"a paraphrase", pageGoal, []string{"page.md", "page.html"}, []row{{"x", "md2html.py", "Print the page as HTML"}}, strings.Split(pageGoal, "\n")[:1]},
		{"commands, and no guessed word is looked for", statsGoal, []string{"access.log"}, []row{{"x", "logstats.py", "python3 logstats.py access.log > stats.txt"}, {"x", "stats.txt", "mv access.log access.log.bak"}},
			[]string{"Write logstats.py: `python3 logstats.py access.log` prints how many requests there were for each status code, one per line like `200 5`, the most frequent first.",
				"Then save what it prints for access.log in stats.txt."}},
		{"a file that the goal does not name keeps what the model says", "Make a page about tea", nil, []row{{"x", "index.html", "A page with a list of teas"}},
			[]string{"Write index.html: A page with a list of teas"}},
		{"a forgotten file has its own order, not that of the tests", romanGoal, nil, []row{{"x", "roman.py", "A program"}, {"x", "test_roman.py", "Tests"}},
			[]string{"Write roman.py. `python3 roman.py NUMBER` prints the number as a Roman numeral, for 1 to 3999.\nAnything else gives a message on stderr and exit code 1.",
				"Write tests in test_roman.py.", "explain the program in README.md."}},
	} {
		if got, _ := planFrom(t, c.goal, c.files, c.plan, nil); !slices.Equal(got, c.want) {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}
	t.Setenv("UNTILDONE_WITHOUT", "users-words")
	if got, _ := planFrom(t, pageGoal, nil, []row{{"x", "md2html.py", cut}}, nil); !slices.Equal(got, []string{"Write md2html.py: " + cut}) {
		t.Errorf("without the rule: %q", got)
	}
}

// TestWhatTheGoalSaysOfAFile: the text of the step, which must make this file and no other, or the step would wait for the work of the next.
func TestWhatTheGoalSaysOfAFile(t *testing.T) {
	const far = "Write a.py that adds numbers. Write notes.md about it.\nMake b.txt with ok.\n\nBe friendly.\nThe program a.py must also subtract."
	for _, c := range []struct{ goal, name, want string }{
		{far, "a.py", "Write a.py that adds numbers.\nThe program a.py must also subtract."},
		{"Write test_x.py. Write tests in test_x.py and explain it in README.md.", "README.md", "explain it in README.md."},
		{"Write tests in test_x.py and explain it in README.md. Keep it short.", "test_x.py", "Write tests in test_x.py. Keep it short."},
		{"Write index.html and style.css for a tea shop.", "style.css", "Write style.css.\nAlso: it is a part of this, which the task says: Write index.html and style.css for a tea shop."},
		{"Write a.py and tests for it in test_a.py.", "a.py", "Write a.py as the task says"},
		{"Write a.py that adds. Write tests for a.py in test_a.py.", "a.py", "Write a.py that adds."},
		{"Write README.md about tea. Write docs/README.md about coffee.", "README.md", "Write README.md about tea."},
		{"Write README.md about tea. Write docs/README.md about coffee.", "docs/README.md", "Write docs/README.md about coffee."},
		{"Count the words of story.txt and save the result in out.txt", "results/story.txt", ""},
		{"The file app.ini has the port. Change it to 80.", "app.ini", "Write app.ini: The file app.ini has the port. Change it to 80."},
		{"Write a Makefile that builds main.c", "Makefile", "Write a Makefile that builds main.c"},
		{"story.txtの単語を数えて、結果をresult.txtに書く", "result.txt", "story.txtの単語を数えて、結果をresult.txtに書く"},
		{"A page about tea", "index.html", ""},
	} {
		got := passage(c.goal, c.name)
		if got != "" {
			got = stepOn(c.name, got)
		}
		if got != c.want {
			t.Errorf("%s of %q:\n got %q\nwant %q", c.name, c.goal, got, c.want)
		}
	}
}

// TestALongGoalIsNotCopiedIntoAStep: what names the file comes first, also from far below.
func TestALongGoalIsNotCopiedIntoAStep(t *testing.T) {
	more := strings.Repeat("It must also know one more kind of thing. ", 200)
	got := passage("Write a.py that reads things. "+more+"\n"+more+"\nWithout a file a.py says so.", "a.py")
	if len(got) > enoughSaid+10 || !strings.HasPrefix(got, "Write a.py that reads things. It must also") || !strings.HasSuffix(got, "thing.\nWithout a file a.py says so.") {
		t.Errorf("%d characters: %q", len(got), got)
	}
	long := "Write a.py that knows " + strings.Repeat("one more thing, ", 60) + "and stops."
	if got = passage(long+" It is short.", "a.py"); got != long {
		t.Errorf("the first sentence is whole, however long: %q", got)
	}
}

// TestAPlanIsAskedForSentences, not for "exactly what to put in it": a model that is asked for a program gives one.
func TestAPlanIsAskedForSentences(t *testing.T) {
	const (
		first  = "Which files must be written or changed to do this task? Give one step for each file, in the order to make them, as few as possible. `asked` is the thing in the words of the task, `file` is its name, "
		second = "Go through the task from its first word to its last. For every thing it asks to make or change (a script, a page, a result, a document, a test), give one step: `asked` is that thing in the words of the task, `file` is the file it goes in. A script and the result it saves are two things. "
		then   = ", and `contains` is one or two short words that will surely be in the finished file and are not in it now. A file that the task only reads gets no step. No steps for planning."
	)
	for off, want := range map[string][2]string{
		"":         {"`do` is one plain sentence that says what the file must do or hold, not the text of the file itself", `"do": {"type": "string", "minLength": 20, "maxLength": 170}`},
		"short-do": {"`do` says exactly what to put in it", `"do": {"type": "string", "minLength": 20, "maxLength": 300}`},
	} {
		t.Setenv("UNTILDONE_WITHOUT", off)
		var questions []string
		w, _ := idle(t, nil, func(_ int, q *asked) answer {
			if _, question, is := strings.Cut(q.last, "FILES NOW\n(empty)\n\nIf a program is needed, it is written in Python, with only its standard library.\n\n"); is {
				questions = append(questions, question)
				if !strings.Contains(py.Dumps(q.body.Get("response_format"), false), want[1]) {
					t.Errorf("without %q: the schema is %s", off, py.Dumps(q.body.Get("response_format"), false))
				}
			}
			return answer{text: `{"steps": [{"asked": "a page", "file": "a.md", "do": "A page about tea", "contains": ["tea"]}]}`}
		})
		w.state.Goal = "A page about tea"
		w.Plan(true)
		if !slices.Equal(questions, []string{first + want[0] + then, second + want[0] + then}) {
			t.Errorf("without %q:\n%s", off, strings.Join(questions, "\n"))
		}
	}
}
