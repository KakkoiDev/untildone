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

var (
	manyDigits = regexp.MustCompile(`[0-9]{12,}`)
	allowsOdd  = regexp.MustCompile(`(?i)\b(?:CRLF|BOM|carriage return|line ends?|line endings?|byte order|control characters?|non-printing|invisible|unicode|escape sequences?)\b`)
)

// oddInput says what in the commands and files of a case nobody would type, and the task and its example do not have; empty: nothing.
func oddInput(commands, shown string) string {
	if ruleOff("plain-input") {
		return ""
	}
	if digits := manyDigits.FindString(commands); digits != "" && !manyDigits.MatchString(shown) {
		return "a number with " + fmt.Sprint(len(digits)) + " digits"
	}
	last, run := rune(0), 0
	for _, sign := range commands {
		if run++; sign != last {
			last, run = sign, 1
		}
		switch {
		case run > 100 && !unicode.IsSpace(sign) && !strings.Contains(shown, strings.Repeat(string(sign), 100)):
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
