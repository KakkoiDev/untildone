package worker

import (
	"cmp"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
)

// The rule known-form. "An order begins with `order NUMBER CUSTOMER DATE`", and the case had `order 1 Ann Lee 2026-01-15`; "a first line `name,discount`",
// and the customers.csv of the case was empty. The task does not say what happens then, so nobody can: each judge has an opinion, and a shop that
// was right by every hidden check ended as UNPROVEN for it. Such a case is written again, as in plain-input.
//
// A form counts only when two agree on it: the task writes it down, and every line of the file that the person brought has it. Where the task says a
// word about input of another form, nothing is left out here. In doubt a line has the form.

var (
	saysLine   = regexp.MustCompile(`(?i)\blines?\b|\bbegins? with\b|\bstarts? with\b`)
	eachLine   = regexp.MustCompile(`(?i)^ ?(?:on|in|for|per) (?:each|every|a) line\b`)
	saysOutput = regexp.MustCompile(`(?i)\b(?:prints?|printed|outputs?|shows?|shown|writes|written|says)\b`)
	saysFirst  = regexp.MustCompile(`(?i)\bfirst line\b|\bheader\b|\bheading\b|\bsection\b`)
	capitals   = regexp.MustCompile(`\b[A-Z]+\b`)
	smallWords = regexp.MustCompile(`[a-z_]+`)
	// The task speaks of input that is not as it should be.
	saysOther = regexp.MustCompile(`(?i)\berrors?\b|\binvalid\b|\bmalformed\b|\billegal\b|\bwarn|\bskip|\bignor|\boptional|\bincomplete\b|\bmissing\b|\bdefaults?\b|\bcomments?\b|` +
		`\b(?:not an?|no|isn't an?) (?:whole |valid )?(?:number|date|time|price)\b|\bother \w+\b[^.]{0,40}\b(?:left out|nothing|not)\b|` +
		`\bwithout (?:an?|the|its|any) (?:\w+ )?(?:line|header|section|name|value|number|price|date|time|part|field|column)|\btoo (?:many|few)\b|` +
		`\bempty (?:field|value|name|price|column|part|file)|\b(?:more|fewer|less) than \w+ (?:parts|fields|words|columns|values)|\b(?:may|can|might) (?:also )?(?:be|have|contain|hold)\b`)
	saysSpaces   = regexp.MustCompile(`(?i)\bspaces?\b|\bwhitespace\b|\bblanks?\b|\bindent|\btrailing\b|\bstrip|\btrim`)
	speaksQuotes = regexp.MustCompile(`(?i:\bquot)|\bCSV\b`)
	saysNumber   = regexp.MustCompile(`(?i)\b(?:numbers?|integers?|percent|decimals?|digits?)\b`)
	saysWhole    = regexp.MustCompile(`(?i)\bwhole\b|\bintegers?\b`)
	saysPlaces   = regexp.MustCompile(`(?i)\bdecimals?\b|\bdigits? after\b|\bcents\b`)
	isQuantity   = regexp.MustCompile(`^(?:COUNT|NUMBER|PRICE|AMOUNT|TIME|MINUTES|SECONDS|HOURS|DAYS|MS|WIDTH|HEIGHT|SIZE|X|Y|TOTAL|STOCK|DISCOUNT|PERCENT|QUANTITY|YEAR|DATE)$`)
	isAnyText    = regexp.MustCompile(`^(?:NAME|KEY|TEXT|WORDS?|TITLE|CODE|ID|ADDRESS|LABEL)$`)
	isWhole      = regexp.MustCompile(`^[+-]?\d+$`)
	isNumber     = regexp.MustCompile(`^[+-]?\d+(?:\.\d+)?$`)
	timeLike     = regexp.MustCompile(`\b[HMS]:(?:MM|SS)\b`)
	isDate       = regexp.MustCompile(`^\d{4}-\d\d-\d\d$`)
	beginsWith   = regexp.MustCompile("(?i)\\b(?:begin|start)(?:s|ning|ing)? with (?:an? )?[`\"']?([^\\s`\"']+)") // "a line that begins with `#` is a heading"
	placesAfter  = regexp.MustCompile(`\.(\d+)$`)
)

// lineForm is a form that the task gives for a line, such as `buy NAME COUNT PRICE`.
type lineForm struct {
	said   string // as the task has it
	names  []string
	parts  *regexp.Regexp
	fixed  int    // how many of its signs stand for themselves
	nearby string // the sentence that it is in
	kinds  []*regexp.Regexp
}

// formsIn are the forms that the task gives for lines that go in, and the texts that it gives for a first line.
func formsIn(goal string) (forms []*lineForm, firsts map[string]string) {
	firsts = map[string]string{}
	for _, sentence := range split(sentenceEnd, goal) {
		for _, at := range inBackticks.FindAllStringSubmatchIndex(sentence, -1) {
			said, before, after := sentence[at[2]:at[3]], sentence[:at[0]], sentence[at[1]:]
			if saysOutput.MatchString(inBackticks.ReplaceAllString(before, "")) {
				continue
			}
			if saysFirst.MatchString(before) {
				firsts[said] = sentence
			}
			if !saysLine.MatchString(before) && !eachLine.MatchString(after) {
				continue
			}
			if form := newForm(said); form != nil {
				form.nearby = sentence
				forms = append(forms, form)
			}
		}
	}
	slices.SortStableFunc(forms, func(a, b *lineForm) int { return b.fixed - a.fixed })
	return forms, firsts
}

func newForm(said string) *lineForm {
	places := capitals.FindAllStringIndex(said, -1)
	if len(places) == 0 && strings.ContainsAny(said, "=,:;|") && !strings.Contains(said, " ") { // `key=value`, `x,y,label`
		places = smallWords.FindAllStringIndex(said, -1)
	}
	if len(places) == 0 || len(places) == 1 && places[0][1]-places[0][0] == len(said) {
		return nil
	}
	before := said[:places[0][0]]
	form, pattern := &lineForm{said: said, fixed: len(before)}, "^"+py.Literal(before)
	for i, place := range places {
		to := len(said)
		if i+1 < len(places) {
			to = places[i+1][0]
		}
		next := said[place[1]:to]
		switch {
		case next == "" && i > 0 && strings.HasSuffix(said, "S") && said[place[0]:] != "MS" && strings.HasSuffix(pattern, " "): // SOURCES may be none
			pattern = strings.TrimSuffix(pattern, " ") + `(?: (.*))?`
		case next == "": // the last one: a text may have more words than one
			pattern += `(.*)`
		case next[0] == ' ': // a name of two words would be a part too many
			pattern += `([^ ]+)`
		case len(next) == 1:
			pattern += `([^` + regexp.QuoteMeta(next) + `]*)`
		default:
			pattern += `(.+?)`
		}
		pattern += py.Literal(next)
		form.fixed += len(next)
		form.names = append(form.names, strings.ToUpper(said[place[0]:place[1]]))
	}
	re, err := regexp.Compile(pattern + "$")
	if err != nil {
		return nil
	}
	form.parts = re
	return form
}

// kindOf is what a value of this name looks like in all lines of the person; nil: anything.
func (form *lineForm) kindOf(name, goal string, values []string) *regexp.Regexp {
	all := func(re *regexp.Regexp) bool {
		return !slices.ContainsFunc(values, func(value string) bool { return !re.MatchString(value) })
	}
	if len(values) < 2 {
		return nil
	}
	if strings.Trim(name, name[:1]) == "" && strings.Contains("HMSDY", name[:1]) && (len(name) > 1 || timeLike.MatchString(form.said)) { // HH, MM, SS, YYYY: as many digits as letters
		digits := regexp.MustCompile(`^\d+$`)
		if len(name) > 1 {
			digits = regexp.MustCompile(fmt.Sprintf(`^\d{%d}$`, len(name)))
		}
		if all(digits) {
			return digits
		}
		return nil
	}
	if isAnyText.MatchString(name) || !isQuantity.MatchString(name) && !saysNumber.MatchString(form.nearby) {
		return nil
	}
	if all(isDate) {
		return isDate
	}
	if all(isWhole) && saysWhole.MatchString(goal) {
		return isWhole
	}
	if !all(isNumber) {
		return nil
	}
	if m := placesAfter.FindStringSubmatch(values[0]); m != nil && saysPlaces.MatchString(goal) {
		if same := regexp.MustCompile(fmt.Sprintf(`^[+-]?\d+\.\d{%d}$`, len(m[1]))); all(same) {
			return same
		}
	}
	return isNumber
}

// fits is the first of the forms that the line has, with its values.
func fits(forms []*lineForm, line string) (*lineForm, []string) {
	for _, form := range forms {
		if m := form.parts.FindStringSubmatch(line); m != nil {
			fit := true
			for i, kind := range form.kinds {
				fit = fit && (kind == nil || kind.MatchString(m[i+1]))
			}
			if fit {
				return form, m[1:]
			}
		}
	}
	return nil, nil
}

// notTheForm says what in the file of a case is not of the form that the task gives and the file of the person has; empty: nothing, or nobody can say.
// known: such a form is there at all.
func notTheForm(goal, example, text string) (odd string, known bool) {
	full := func(text string) []string {
		return keepIf(strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n"), func(line string) bool { return py.Strip(line) != "" })
	}
	theirs, lines := full(example), full(text)
	if len(theirs) == 0 || saysOther.MatchString(goal) {
		return "", false
	}
	forms, firsts := formsIn(goal)
	if sentence, is := firsts[theirs[0]]; is {
		at := slices.Index(lines, theirs[0]) // below a line of another kind it is still there
		if known = true; at < 0 {
			return fmt.Sprintf("a file without its first line `%s`,", theirs[0]), true
		}
		rows := newForm(theirs[0])
		if theirs, lines = theirs[1:], slices.Delete(lines, at, at+1); rows != nil && len(rows.names) > 1 && regexp.MustCompile(`^[a-z_]+(?:[,;|][a-z_]+)+$`).MatchString(rows.said) {
			if !strings.Contains(example, `"`) { // the last column has no comma in it either
				rows.parts = regexp.MustCompile(strings.TrimSuffix(rows.parts.String(), `(.*)$`) + `([^,;|]*)$`)
			}
			rows.nearby, forms = sentence, []*lineForm{rows}
		}
	}
	values, theirForms := map[*lineForm][][]string{}, []string{}
	for _, line := range theirs {
		form, parts := fits(forms, line)
		if form == nil {
			return "", known // the task speaks of another file, or this is not all that it says of the lines
		}
		if values[form] == nil {
			theirForms = append(theirForms, "`"+form.said+"`")
		}
		values[form] = append(values[form], parts)
	}
	if len(values) == 0 {
		return "", known
	}
	for form, rows := range values {
		kinds := make([]*regexp.Regexp, len(form.names))
		for i, name := range form.names {
			var column []string
			for _, row := range rows {
				column = append(column, row[i])
			}
			kinds[i] = form.kindOf(name, goal, column)
		}
		form.kinds = kinds
	}
	edged := func(line string) bool {
		_, parts := fits(forms, line)
		if len(parts) > 0 && parts[len(parts)-1] == "" { // `+ NEW` with nothing behind the space: that one belongs to the form
			line = strings.TrimRight(line, " ")
		}
		return slices.ContainsFunc(append(parts, line), func(part string) bool { return part != py.Strip(part) })
	}
	tidy := !saysSpaces.MatchString(goal) && !slices.ContainsFunc(theirs, edged)
	for _, line := range lines {
		if strings.Contains(line, `"`) && (strings.Contains(example, `"`) || speaksQuotes.MatchString(goal)) {
			continue // a part in quotes may have anything in it
		}
		if slices.ContainsFunc(beginsWith.FindAllStringSubmatch(goal, -1), func(m []string) bool {
			sign := strings.TrimRight(m[1], ".,;:)")
			return sign != "" && !capitals.MatchString(sign) && strings.HasPrefix(line, sign) && !slices.ContainsFunc(forms, func(form *lineForm) bool { return strings.HasPrefix(form.said, sign) })
		}) {
			continue // the task says what such a line is, and no line of the person is one
		}
		if form, _ := fits(forms, line); form == nil {
			return fmt.Sprintf("the line `%s`, which has not the form %s,", py.Head(line, 80), strings.Join(theirForms, " or ")), true
		}
		if tidy && edged(line) {
			return fmt.Sprintf("the line `%s`, with a space where no line of the person has one,", py.Head(line, 80)), true
		}
	}
	return "", true
}

// unknownForm looks at the files of a case beside those of the person: of the same name, or at the same place of the command.
func (w *Worker) unknownForm(found *py.Object, start []string) string {
	if ruleOff("known-form") || w.store == nil || len(start) < 2 {
		return ""
	}
	began := w.space.Began(filepath.Join(w.store.Dir, "original"))
	if began == nil {
		return ""
	}
	places := func(words []string) []string {
		at := slices.IndexFunc(words, func(word string) bool { return filepath.Base(word) == filepath.Base(start[1]) })
		if at < 0 {
			return nil
		}
		return words[at+1:]
	}
	var shown, tried [][]string // what stands behind the program
	if _, command := w.provenRun(); command != "" {
		for _, line := range append(strings.Split(w.scriptOf(command), "\n"), command) {
			if words, err := py.ShlexSplit(line); err == nil {
				shown = append(shown, places(words))
			}
		}
	}
	commands, _ := found.Get("commands").([]any)
	for _, one := range commands {
		words := stringsOf(one)
		if line, ok := one.(string); ok {
			words, _ = py.ShlexSplit(line)
		}
		tried = append(tried, places(w.started(words, start)))
	}
	files, _ := found.Get("files").([]any)
	for _, one := range files {
		f, ok := one.(*py.Object)
		if !ok {
			continue
		}
		name := filepath.Clean(f.String("name"))
		like := keepIf(began.Files(), func(theirs string) bool {
			if filepath.Base(theirs) == filepath.Base(name) {
				return true
			}
			return slices.ContainsFunc(tried, func(words []string) bool {
				at := slices.IndexFunc(words, func(word string) bool { return filepath.Clean(word) == name })
				return at >= 0 && slices.ContainsFunc(shown, func(others []string) bool { return at < len(others) && filepath.Clean(others[at]) == theirs })
			})
		})
		odd := ""
		for _, theirs := range like {
			example, _ := readStrict(under(w.space.Root, theirs))
			said, known := notTheForm(w.goalNow(), example, f.String("content"))
			if known && said == "" { // one of several that are called so
				odd = ""
				break
			}
			odd = cmp.Or(odd, said)
		}
		if odd != "" {
			return odd
		}
	}
	return ""
}
