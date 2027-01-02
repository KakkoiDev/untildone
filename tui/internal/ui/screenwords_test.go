package ui

import (
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/tui/internal/engine"
	"github.com/charmbracelet/x/ansi"
)

// Found by using it: the first task of a newcomer, with every choice left as proposed, ended with "UNPROVEN: every check passes, but the
// model thought them up itself (`untildone draft`), and TASK.md still has the line that says so". That is how the command line undoes it;
// here it is the key a. The verdict and everything else of the reason stay as the report has them.
func TestTheReasonOfAVerdictNamesNoCommandLine(t *testing.T) {
	reasons := map[string]string{ // as internal/cli/verdict.go writes them
		"every check passes, but the model thought them up itself (`untildone draft`), and TASK.md still has the line that says so. Look at the result yourself.": "every check passes, but the model thought them up itself, and you have not said yet that they are right. Look at the result yourself.",
		"the time you allowed (--hours) ran out before step 2 is done.":                                                                                           "the time you allowed ran out before step 2 is done.",
		"all the tries that you allowed (--attempts 3) were used before step 2 is done.":                                                                          "all the tries that you allowed were used before step 2 is done.",
		// nothing of the command line in them: not a letter changes
		"step 1 does not pass its check (exit 1).": "",
		"every check passes, but the model thought them up itself, so a mistake in what it understood would not show. Look at the result yourself.": "",
		"everything was made, but nothing tested what step 2 (of 3) made. Look at it yourself.":                                                     "",
	}
	for why, want := range reasons {
		if want == "" {
			want = why
		}
		for _, verdict := range []string{"UNPROVEN", "FAILED"} {
			task := engine.Task{Status: engine.Finished, Project: engine.Project{Exists: true, Status: "done", Verdict: verdict, Why: why}}
			got := taskState(&task).words
			if got != verdict+": "+want {
				t.Errorf("%q\nwant %q", got, verdict+": "+want)
			}
			if strings.ContainsAny(got, "`") || strings.Contains(got, "--") || strings.Contains(got, "TASK.md") {
				t.Errorf("the command line is in it: %q", got)
			}
		}
	}
}

// The page of such a task: the reason in the words of the screen, once in the head and once below the tabs, and what to press.
func TestAnUnprovenFirstTaskSaysWhatToPress(t *testing.T) {
	const dir = "/home/ada/my-first-task"
	why := "every check passes, but " + draftedForCLI + ". Look at the result yourself."
	f := emptyFake()
	f.TaskList = []engine.Task{{ID: 1, Goal: "Write hello.txt", Dir: dir, Status: engine.Finished}}
	f.Projects = map[string]engine.Project{dir: {Exists: true, Status: "done", Verdict: "UNPROVEN", Why: why, Drafted: true, Steps: []engine.Step{
		{ID: 1, Text: "Write hello.txt", Check: "test -s hello.txt", CheckFrom: "user", Status: "done"}}}}
	f.Reports = map[string]string{dir: "UNPROVEN: " + why + "\ndone, not proven: 1/1 steps, 1 turn\n"}
	s := newSim(t, f, 100, 30)
	s.see("? Write hello.txt", "UNPROVEN: every check passes, but the model thought them up itself, and you have not said")
	s.press("enter")
	s.see("you have not said yet that they are right. Look at the result yourself.", "then press a for yes")
	s.not("untildone draft", "TASK.md still has")
	s.press("4")
	s.see("[Result]", "done, not proven: 1/1 steps")
	s.not("TASK.md still has") // the first line of the report is the verdict, which stands above in the words of the screen
}

// On the tab Result, what the person can do now stands right below the verdict, before the paths: in a window of 24 lines "Is it right?"
// was the last line of the page.
func TestTheResultSaysFirstWhatThePersonCanDo(t *testing.T) {
	const dir = "/home/ada/my-first-task"
	f := emptyFake()
	f.TaskList = []engine.Task{{ID: 1, Goal: "Write hello.txt", Dir: dir, Status: engine.Finished}}
	f.Projects = map[string]engine.Project{dir: {Exists: true, Status: "done", Verdict: "UNPROVEN", Why: "every check passes, but " + draftedForCLI + ". Look at the result yourself.", Drafted: true,
		Steps: []engine.Step{{ID: 1, Text: "Write hello.txt", Check: "test -s hello.txt", CheckFrom: "user", Status: "done"}}}}
	s := newSim(t, f, 80, 24)
	s.see("UNPROVEN")
	s.press("enter", "4")
	s.see("[Result]", "Is it right?", "Something is wrong or missing?", "Your folder")
	page := ansi.Strip(s.a.compose())
	right, wrong, folder := strings.Index(page, "Is it right?"), strings.Index(page, "Something is wrong or missing?"), strings.Index(page, "Your folder")
	if !(right < wrong && wrong < folder) {
		t.Errorf("the order is not: is it right, something is wrong, where it is\n%s", page)
	}
	if lines := strings.Split(page, "\n"); len(lines) < 12 || !strings.Contains(strings.Join(lines[:12], "\n"), "then press a") {
		t.Errorf("what to press is not in the upper half:\n%s", page)
	}
}
