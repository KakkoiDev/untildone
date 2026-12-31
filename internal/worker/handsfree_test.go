package worker

import "testing"

func TestATaskThatWantsTyping(t *testing.T) {
	for text, wants := range map[string]bool{
		"`python3 logins.py FILE` finds attackers.":          false,
		"It prints the type of each file.":                   false,
		"It reads the numbers from stdin.":                   true,
		"The user types a name and it answers.":              true,
		"It prompts for a word.":                             true,
		"Read the text from the standard input and sort it.": true,
	} {
		if wantsTyping.MatchString(text) != wants {
			t.Errorf("%q: %v is wrong", text, !wants)
		}
	}
}
