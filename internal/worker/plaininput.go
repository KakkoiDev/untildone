package worker

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

// Asked for the hardest case of a rule, a model takes what nobody types. Of 592 cases that stood against programs of the swarm of 2027-01-02, 192
// had a byte order mark, signs that cannot be seen, or a number of twenty digits in them, and no task spoke of such things. Each was a repair
// that nobody had asked for, and some did harm: for 9223372036854775808 copies of a book, two right programs kept the number of copies as text.
const plainInput = " What goes in is ordinary: what a person who uses the program would give it, in size and in its signs like what the TASK shows. " +
	"No signs that cannot be seen, no enormous numbers, no endless lines."

// The rule asked-size. "A and B may be very large": the case of the model for that rule was `div.py 99999999999999999999 7`, and it was refused twice
// as what nobody would type. So the rule had no case, which leaves the verdict as it is, and a program that divided as floats was a SUCCESS. What
// the rule under trial itself asks for is no odd input: when it speaks of how large or how long something may be, of digits or of a limit, its case
// may have a number of any size and a sign any number of times, and the model is told so. The cases of the other rules stay plain.
const sizeAsked = " But this rule speaks of how large or how long something may be: in that, and only in that, the case goes as far as the rule says."

var (
	speaksOfSize = regexp.MustCompile(`(?i)\b(?:large|big|long)(?:r|er|ger)?\b|\b(?:huge|enormous|giant|lengthy)\b|\bdigits?\b|\b(?:un)?limit(?:s|ed)?\b|\bunbounded\b|\barbitrar(?:y|ily)\b|` +
		`\b(?:any|every|whatever) (?:size|length)\b|\boverflows?\b`)
	asLongAs = regexp.MustCompile(`(?i)\bas long as\b`) // "it reads as long as there are lines" is about no size
)

// aboutSize: this rule says how large or how long what goes in may be.
func aboutSize(rule string) bool {
	return !ruleOff("asked-size") && speaksOfSize.MatchString(asLongAs.ReplaceAllString(rule, ""))
}

var (
	manyDigits = regexp.MustCompile(`[0-9]{12,}`)
	allowsOdd  = regexp.MustCompile(`(?i)\b(?:CRLF|BOM|carriage return|line ends?|line endings?|byte order|control characters?|non-printing|invisible|unicode|escape sequences?)\b`)
)

// oddInput says what in the commands and files of a case nobody would type, and the task and its example do not have, and the rule that the case
// is for does not ask for; empty: nothing.
func oddInput(commands, shown, rule string) string {
	if ruleOff("plain-input") {
		return ""
	}
	sized := aboutSize(rule)
	if digits := manyDigits.FindString(commands); digits != "" && !manyDigits.MatchString(shown) && !sized {
		return "a number with " + fmt.Sprint(len(digits)) + " digits"
	}
	last, run := rune(0), 0
	for _, sign := range commands {
		if run++; sign != last {
			last, run = sign, 1
		}
		switch {
		case run > 100 && !sized && !unicode.IsSpace(sign) && !strings.Contains(shown, strings.Repeat(string(sign), 100)):
			return fmt.Sprintf("more than 100 times %c in a row", sign)
		case sign == '\n' || sign == '\t' || sign == ' ' || strings.ContainsRune(shown, sign) || allowsOdd.MatchString(shown):
		case unicode.IsControl(sign) || unicode.In(sign, unicode.Cf, unicode.Zs, unicode.Zl, unicode.Zp):
			return fmt.Sprintf("a sign that cannot be seen (U+%04X)", sign)
		case unicode.IsNumber(sign) && sign > unicode.MaxASCII:
			return fmt.Sprintf("the sign %c, which is a number but none of the digits 0 to 9", sign)
		}
	}
	return ""
}
