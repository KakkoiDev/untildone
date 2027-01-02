package worker

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

func TestTheRulesOfATaskAreItsPoints(t *testing.T) {
	got := rulesOf("Make it.\n\n- one\n  goes on\n- two\n\nText.\n1. three\n   and more\nend\n * no\n")
	if strings.Join(got, "|") != "one goes on|two|three and more" {
		t.Errorf("%q", got)
	}
}

func TestTheSentencesAreTheRulesOfATaskWithoutAList(t *testing.T) {
	got := sentencesOf("`python3 patch.py TEXT EDITS` prints TEXT with the\nedits made. EDITS has pairs of lines. Each line of TEXT that is exactly OLD becomes NEW. " +
		"code.txt and edits.txt are an example, and patched.txt is what is printed for them. out.txt is what is printed for `bash try.sh`.")
	if strings.Join(got, "|") != "`python3 patch.py TEXT EDITS` prints TEXT with the edits made.|EDITS has pairs of lines.|Each line of TEXT that is exactly OLD becomes NEW." {
		t.Errorf("%q", got)
	}
}

func TestTheSentencesBesideTheListsAreRulesToo(t *testing.T) {
	goal := "# Books\n\nBuild it in Python. `b.py DIR`\nprints the books of DIR.\n\nThe files:\n- a.csv: one\n  goes on here for some words\n\n  and here for some more\n\nA wrong order; it counts\nnowhere at all. Duplicates count once. The commands:\n- x\n- y\n" +
		"The sums have two decimals, for example 1.50.\n\n```\na b c d e f\n```\n\n| a | b | c | d | e |\n\nThe folder data is an example. It has all the files in it.\n"
	want := []string{"`b.py DIR` prints the books of DIR.", "A wrong order; it counts nowhere at all.", "The sums have two decimals, for example 1.50.", "It has all the files in it."}
	if got := besidesOf(goal); !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
	w := &Worker{state: &task.State{Goal: goal}}
	if got := w.allRules(); !slices.Equal(got, append([]string{"a.csv: one goes on here for some words", "x", "y"}, want...)) {
		t.Errorf("the points come first: %q", got)
	}
	t.Setenv("UNTILDONE_WITHOUT", "beside-lists")
	if got := w.allRules(); len(got) != 3 {
		t.Errorf("without the rule: %q", got)
	}
	w.state.Goal = "Build it. It prints the books of a folder.\n\n- x\n- y\n"
	if got := w.allRules(); !slices.Equal(got, []string{"It prints the books of a folder."}) { // as ever: a list of two is no list (P228)
		t.Errorf("%q", got)
	}
}

func TestACaseStandsOnlyWhenNoAnswerIsAgainstIt(t *testing.T) {
	for votes, want := range map[string]bool{"A B": true, "A neither": true, "neither B": true, "neither neither": false, "A A": false, "B B": false, "B A": false} {
		say, n := strings.Fields(votes), 0
		w, _ := idle(t, nil, func(int, *asked) answer {
			n++
			return answer{text: py.Dumps(py.NewObject("because", "of the words", "right", say[n-1]), false)}
		})
		w.state.Goal = "Print it."
		if got := w.wants("run it", "1", "2"); got != want {
			t.Errorf("%s: %v", votes, got)
		}
	}
}

func TestOnlySuspected(t *testing.T) {
	done, mine, other := &task.Step{ID: 1, Status: "done"}, &task.Step{ID: 2, Status: "settled", Suspected: true}, &task.Step{ID: 3, Status: "settled"}
	if len(OnlySuspected(&task.State{Steps: []*task.Step{done, mine}})) != 1 || OnlySuspected(&task.State{Steps: []*task.Step{mine, other}}) != nil {
		t.Error("only the cases of the model leave it open")
	}
}

func TestACaseEndsWithItsFirstDifference(t *testing.T) {
	must, got := "book 1\nerror: anna has it\nerror: ben has 3", "book 1\nerror: 1 has it\nerror: no book 3\n"
	for some, want := range map[string]string{
		"book 1\n":                  "", // no difference yet
		"book 1\nerror: 1 has it\n": "book 1\nerror: anna has it",
		"book 1\nsomething else\n":  "", // not the same when started again
		got:                         "", // all of it: nothing to cut
	} {
		if cut, _ := upToHere(must, got, some); cut != want {
			t.Errorf("%q: %q", some, cut)
		}
	}
	if _, is := upToHere(must+"\nmore", got, "book 1\nerror: 1 has it\n"); is {
		t.Error("cut although it is not known which line belongs to which command")
	}
}

func TestWhatTheLastCommandMustPrintIsPutAfterTheRest(t *testing.T) {
	printed := "book 1\nbook 2\n1 Zeta\n1 Alpha\n"
	for _, c := range []struct{ must, printed, earlier, want string }{
		{"1 Alpha\n1 Zeta", printed, "book 1\nbook 2\n", "book 1\nbook 2\n1 Alpha\n1 Zeta"},
		{"1 Alpha", printed, "book 1\nbook 2\n", ""},                         // a line too few: not known where it belongs
		{"book 1", "book 1\n1 A B by C D\n", "book 1\n", ""},                 // the search must find nothing, and it found one
		{"1 Alpha\n1 Zeta", printed, "book 7\nbook 2\n", ""},                 // not the same when started again
		{"1 Alpha\n1 Zeta", "1 Zeta\n1 Alpha\n", "", ""},                     // the others print nothing
		{"book 1\nbook 2\n1 Alpha\n1 Zeta", printed, "book 1\nbook 2\n", ""}, // it is all there
	} {
		if got, is := withEarlier(c.must, c.printed, c.earlier); got != c.want || is != (c.want != "") {
			t.Errorf("%q: %q", c.must, got)
		}
	}
}

func TestTheRepairOfAGuessEnds(t *testing.T) {
	one, two := "bash rule-1.sh | diff - rule-1.out", "bash rule-1.sh | diff - rule-1.out && bash rule-2.sh | diff - rule-2.out"
	for _, c := range []struct {
		step task.Step
		over bool
	}{
		{task.Step{Suspected: true, Check: one, Attempts: 1}, false},
		{task.Step{Suspected: true, Check: one, Attempts: 2}, true},
		{task.Step{Suspected: true, Check: two, Attempts: 2}, false},
		{task.Step{Suspected: true, Check: two, Attempts: 3}, true},
		{task.Step{Suspected: true, Check: one, Attempts: 1, Clashes: 3}, true},
		{task.Step{Check: one, Attempts: 9, Clashes: 9}, false},
	} {
		if doubtOver(&c.step) != c.over {
			t.Errorf("%d attempts, %d clashes at %s: over should be %v", c.step.Attempts, c.step.Clashes, c.step.Check, c.over)
		}
	}
}

func TestARepairThatAPersonAsksForHasAllItsTries(t *testing.T) {
	step := &task.Step{Suspected: true, Check: sameAs("bash rule-1.sh", "rule-1.out"), CheckFrom: "model", Status: "settled", Attempts: 2, Clashes: 3}
	TakeUp(step, "", "")
	for n, over := range []bool{false, false, true} {
		if doubtOver(step) != over {
			t.Errorf("after %d attempts more: over should be %v", n, over)
		}
		step.Attempts++
	}
}

func TestARepairIsNotAskedForAsNewCode(t *testing.T) {
	w, _ := idle(t, nil, func(int, *asked) answer { return answer{} })
	write(under(w.space.Root, "show.py"), "print(1)\n")
	made := &task.Step{ID: 1, Text: "Write show.py.", Check: "bash example.sh | diff - example.out", Status: "done"}
	step := &task.Step{ID: 2, Text: "Add the command late to show.py.", Check: "bash rule-1.sh | diff - rule-1.out", Creates: []string{"show.py"}, Status: "active", Saved: 2}
	w.state.Steps = []*task.Step{made, step}
	must(w.space.Save(w.snapshot(step, "")))
	if !w.notYet(step, "show.py") {
		t.Fatal("a step that adds something finds the file as it was")
	}
	for _, mark := range []*bool{&step.Suspected, &step.Waits} {
		*mark = true
		if w.notYet(step, "show.py") {
			t.Error("a repair is told that every line is right and only something new is missing")
		}
		*mark = false
	}
}

func TestTheRulesWhoseTurnDidNotComeAreNamed(t *testing.T) {
	w := &Worker{state: &task.State{RulesBegan: 1, Looked: []string{"2 of the 4 rules in the task"}}}
	w.noTurn([]string{"three", "four"}, 4, "the time for it was over")
	w.noTurn([]string{"four"}, 4, "the time for it was over")
	want := []string{"2 of the 4 rules in the task", turnNotCome + " (the time for it was over): 1 of the 4 rules in the task: four"}
	if !slices.Equal(w.state.Looked, want) || !slices.Equal(w.state.RulesLeft, []string{"four"}) || w.state.RulesBegan != 0 {
		t.Errorf("%q, left %q", w.state.Looked, w.state.RulesLeft)
	}
	if w.noTurn(nil, 4, ""); len(w.state.Looked) != 1 || len(w.state.RulesLeft) != 0 {
		t.Errorf("%q, left %q", w.state.Looked, w.state.RulesLeft)
	}
}

// A worker that is killed while it asks has no answer. What the program printed was written down as asked before: the next worker never asked
// again, and a right program was worked on until its tries were over.
func TestACaseIsNotAskedAboutBeforeThereIsAnAnswer(t *testing.T) {
	kept, times := "", 0
	w, _ := idle(t, nil, func(_ int, q *asked) answer {
		if text, _ := readStrict(kept); text != "b\na" {
			t.Errorf("while the model is asked, %q is written down as judged", text)
		}
		times++
		return answer{text: fmt.Sprintf(`{"because": "they are sorted", "right": "%s"}`, map[bool]string{true: "A", false: "B"}[strings.Contains(q.last, "A printed:\na\nb")])}
	})
	kept = filepath.Join(w.store.Dir, "cases", "rule-1.sh")
	write(under(w.space.Root, "rule-1.sh"), w.caseHead("sorted", "rule-1.out")+"printf 'a\\nb\\n'\ntrue\n")
	write(under(w.space.Root, "rule-1.out"), "b\na\na\n")
	w.firstPrinted("rule-1.sh", "b\na")
	w.casesAgain(&task.Step{ID: 2, Suspected: true, Check: sameAsCase("rule-1.sh", "rule-1.out")})
	if text, _ := readStrict(kept); times != 2 || text != "a\nb" {
		t.Errorf("asked %d times, and then %q is written down", times, text)
	}
}

// Once the person had said with --accept that the result is right, the words of the harness about a repaired case counted as theirs: who judged the
// rules that were left read under "SINCE THEN THE PERSON SAID" that rules do not hold yet.
func TestTheWordsOfTheHarnessAreNotThoseOfThePerson(t *testing.T) {
	for _, text := range []string{casesSay + "\n- each word once (rule-1.sh): a word twice", fmt.Sprintf(waitsSays, 1)} {
		w, _ := idle(t, nil, func(int, *asked) answer { return answer{} })
		w.state.Goal = "Print it."
		step := &task.Step{ID: 2, Text: text, Check: "bash rule-1.sh", CheckFrom: "model", Status: "done", Added: true, Suspected: true}
		TakeUp(step, "", step.Check)
		w.state.Steps = []*task.Step{step, {ID: 3, Text: "the sum in euros", Status: "done", Added: true}}
		if got := w.goalNow(); strings.Contains(got, text[:20]) || !strings.Contains(got, "the sum in euros") {
			t.Errorf("%s", got)
		}
	}
}

// P718: "NOT TRIED: no case could be run for 1 of the 3 rules", and the run was a SUCCESS.
func TestARuleWithoutACaseThatCouldBeRunMakesTheRunUnsure(t *testing.T) {
	for _, c := range []struct{ off, unsure string }{{"", "no case could be run for 3 rules of the task"}, {"untried-counts", ""}, {"to-the-end", ""}} {
		t.Setenv("UNTILDONE_WITHOUT", c.off)
		w, _ := idle(t, nil, func(_ int, q *asked) answer { // no case of it starts the program
			return answer{text: `{"case": "a file", "files": [], "commands": [["cat", "gone.txt"]], "must_print": ["c"]}`}
		})
		w.cfg.Ctx = 16384
		w.state.Goal = "Show the words.\n\n- It prints each word once.\n- The words are sorted.\n- Each word is on a line of its own."
		write(under(w.space.Root, "show.py"), "import sys\nprint(*sorted(sys.argv[1:]), sep='\\n')\n")
		write(under(w.space.Root, "example.out"), "a\nb\n")
		w.state.Steps = []*task.Step{{ID: 1, Status: "done", Check: "python3 show.py a b | diff - example.out", CheckFrom: "user", Creates: []string{"show.py"}}}
		if w.tryRules() {
			t.Errorf("without %q: a repair, and no case was run", c.off)
		}
		if said := "NOT TRIED: no case could be run for 3 of the 3 rules in the task: "; w.state.Unsure != c.unsure || !slices.ContainsFunc(w.state.Looked, func(line string) bool { return strings.HasPrefix(line, said) }) {
			t.Errorf("without %q: unsure %q, %q", c.off, w.state.Unsure, w.state.Looked)
		}
		if NoCaseOnly(w.state) != (c.unsure != "") {
			t.Errorf("without %q: %v", c.off, NoCaseOnly(w.state))
		}
	}
	state := &task.State{Looked: []string{"2 of the 4 rules in the task, each with a case that the model thought up: none was found broken", "NOT TRIED: no case could be run for 1 of the 4 rules in the task: a", "Once more", "NOT TRIED: no case could be run for 1 of the 4 rules in the task: b"}}
	if n := rulesWithoutCase(state); n != 2 {
		t.Errorf("%d", n)
	}
	state.Unsure = "no case could be run for 2 rules of the task"
	if !YesToNoCase(state) || state.Unsure != "" || rulesWithoutCase(state) != 0 || state.Looked[1] != "You said that the result is right, so this does not count: no case could be run for 1 of the 4 rules in the task: a" || YesToNoCase(state) {
		t.Errorf("after the yes: %q, %q", state.Unsure, state.Looked)
	}
}
