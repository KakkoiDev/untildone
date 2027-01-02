package worker

import (
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
)

// What a step says about files. A rule that is missing costs little; a wrong one (this file must be there, that one gone) makes the model
// destroy work, or try for hours what cannot be. So: only what is said plainly, and only as an order. See tests/cases/step_rules.json.

const (
	named = `py|ipynb|js|mjs|cjs|ts|tsx|jsx|vue|svelte|html|htm|css|scss|less|md|markdown|rst|txt|text|tex|csv|tsv|json|jsonl|yaml|yml|toml|ini|cfg|conf|env|xml|svg|sh|bash|zsh|` +
		`fish|bat|ps1|sql|db|sqlite|c|h|cc|cpp|hpp|cs|java|kt|go|rs|rb|php|pl|lua|r|jl|hs|ml|ex|zig|nim|dart|scala|swift|png|jpg|jpeg|gif|webp|ico|bmp|pdf|doc|docx|xls|xlsx|` +
		`ppt|pptx|odt|zip|tar|gz|tgz|bz2|xz|mp3|mp4|wav|bak|old|orig|tmp|log|lock|ics|vcf|srt|bib|tpl|example|sample|diff|patch|blood`
	// Japanese has no spaces: 結果をresult.txtに書く names result.txt. A name of kanji or katakana counts after a space, a quote or を, と, から, して.
	file = `(?:(?<![\w.*}>-])|(?<=[HIRA])(?=[A-Za-z])|(?<=ファイル)(?=[A-Za-z])|(?<=を)|(?<=から)|(?<=して)|(?<=[A-Za-z0-9]と))(?!ファイル|[^\WHIRA]*ファイル[A-Za-z])` +
		`(?!(?i:node|next|nuxt|vue|react|express|three|d3|chart|p5)\.js\b|(?:console|math|np|numpy)\.log\b)` +
		`\.?(?:[^\WHIRA]|-)+(?:[./](?:[^\WHIRA]|-)+)*\.(?i:NAMED)(?![A-Za-z0-9_(-]|\.[A-Za-z])`
	many    = `FILE(?:\s*(?:,\s*and|,|and)\s*FILE)*`
	writing = `write|create|make|generate|produce|build|draft|prepare`
	filling = `save|store|put|explain|document|describe|list|record|note|summari[sz]e`
	moving  = `copy|move|merge|combine|join|concatenate|convert|translate|export|extract|split|collect|turn|sort`
	quotes  = "[`'\"]?"
)

// rule compiles a pattern in which FILE, MANY, WRITING ... and Q (a quote or none) stand for the pieces above.
func rule(pattern string, flags ...int) *py.Regexp {
	for _, piece := range [][2]string{{"MANY", many}, {"FILE", file}, {"HIRA", "\u3040-\u309f"}, {"NAMED", named}, {"WRITING", writing}, {"FILLING", filling}, {"MOVING", moving}, {"<Q>", quotes}} {
		pattern = strings.ReplaceAll(pattern, piece[0], piece[1])
	}
	return py.Compile(pattern, flags...).Limited(300_000)
}

var (
	fileName = rule(`FILE`)
	// "Write one.txt<line break>and two.txt" is one sentence.
	goesOn = rule(`(?<=,)[ \t]*\n\s*(?![-*]\s)|[ \t]*\n\s*(?=(?:and|or)\b|[&+,])|(?<=\band)[ \t]*\n\s*`, py.I)
	// From here on a sentence no longer says what to do now, but what a program does, what may be, or what must not be.
	aside = rule(`\b(?:that|which|who|how|if|unless|when|can|could|should|must|will|would|instead|not|never|without|except|(?:script|program|function|tool|command|button|option|method|class|app|test)s?\s+`+
		`(?:to|for))\b|n't\b`, py.I)
	sentenceEnd = rule(`(?<=[.!?])\s+|[;\n]+`)
	nextOrder   = rule(`(?:\s*(?:,|:|\band\b|\bthen\b|\balso\b|\bplease\b))+\s*(?=(?:WRITING|FILLING|MOVING|rename|delete|remove|erase)\b)`, py.I)
	firstVerb   = rule(`(?:\W|\d)*([a-z]+)\b(.*)`, py.I, py.S)

	// "Write a.md, or b.txt if that is too hard", "Create a.txt, then rename it to b.txt"
	unsure    = rule(`\bor\s+(?:(?:to|in|into|as|a|an|the)\s+)*<Q>FILE|\b(?:renam|mov|delet|remov|eras)(?:e|es|ing)\s+(?:it|them|this|these|both)\b`, py.I)
	elsewhere = rule(`\b(?:in|into|inside|under|within|to)\s+(?:(?:the|a|an|new)\s+)*(?:sub)?(?:folder|directory)\b|\b(?:in|into|inside|under)\s+(?:the\s+)?(?:it\b(?!\s*(?:$|[.,;]|and\b|then\b))|[\w.-]+/(?![\w-]))`+
		`|FILE<Q>?\s+(?:in|into|inside|under)\s+it\b|\bthere\s*(?:$|[.,;])|\binside\b|\bwhenever\b|\b(?:every|each) time\b`, py.I)
	// "Write out.txt: Put one line in it" is about the file, "Make the project shop and put the settings in it" is not
	inIt     = rule(`\b(?:in|into|inside|under)\s+it\b`, py.I)
	planLike = rule(`write\s+<Q>(FILE)<Q>:\s`, py.I) // how a step of our own plan begins
	place    = rule(`\b(?:(?:sub)?(?:folder|directory|dir)|repo|repository|package|project|module|workspace|area|place|site)\b|[\w-]/(?![\w-])`, py.I)
	writes   = rule(`WRITING`)
	fills    = rule(`WRITING|FILLING`)
	makesOne = rule(`WRITING|FILLING|MOVING`)
	written  = rule("\\s+(?:(?!(?:sure|with|for|from|of|about|in|using|like|into|to|as|at|on|by|between)\\b)[\\w-]+\\s+){0,5}[`'\"(]?(FILE)", py.I)
	renamed  = rule(`\s+(?:the\s+)?(?:file\s+)?<Q>(?:FILE)?<Q>\s*(?:to|into|as|called|named|->|→)\s+<Q>(FILE)`, py.I) // "Rename a.css to b.css in index.html" is about the text
	putTo    = rule(`(?<!link)(?<!links)(?<!reference)(?<!references)(?<!path)(?<!call)(?<!calls)\s(?:to|into|as|called|named|->|→)\s+(?:(?:the|a|an|new|text|single|one)\s+)*(?:file\s+)?<Q>(FILE)`, py.I)
	putIn    = rule(`(?<!link)(?<!links)(?<!reference)(?<!references)(?<!path)(?<!call)(?<!calls)\s(?:to|into|as|called|named|->|→|in)\s+(?:(?:the|a|an|new|text|single|one)\s+)*(?:file\s+)?<Q>(FILE)`, py.I)
	andMore  = rule("(?:[`'\")]*"+too+`(?:an?\s+|the\s+)?<Q>FILE)*`, py.I)
	// "a.txt with 1 and b.txt with 2", "a.txt (one) and b.txt (two)", "1 to a.txt and the sum to b.txt"
	withEach = rule(`<Q>\s+(with|containing)\s([^;\n]*?)`+too+`<Q>(FILE)<Q>(?=\s+\1\b)`, py.I)
	brackets = rule(`<Q>(\s)\(([^()]*)\)`+too+`<Q>(FILE)<Q>(?=\s\()`, py.I)
	toEach   = rule(`<Q>`+too+`(?=the\b|their\b|its\b|an?\b|\d)()([^,;\n]*?)\s(?:to|into)\s+<Q>(FILE)`, py.I)
	mentions = rule(`FILE|\b(?:links?|references?|paths?|ways?|routes?|changes|answers?|solutions?|keys?|repl(?:y|ies)|guide|introduction)$`, py.I)
	// "in src" is another place, "or" another name, chapter-N.txt a pattern
	notHere = rule("[`'\")]*\\s+(?:or\\b|(?:in|inside|into|under|within)\\s+(?!Python|Bash|English|Japanese|German|French|Spanish|Markdown|one\\b|an?\\b|\\d))", py.I)
	shape   = rule(`YYYY|MM|DD|(?:[a-z]|[-_])(?:N+|X+)\.`)

	clauseEnd  = rule(`[、。\n]`)
	madeJa     = rule("((?:FILE[`'\"」』]?と[`'\"「『]?)*FILE)[`'\"」』]?(?:を(?:新しく|新規に?)?(?:作|書|生成|用意)|(?:に|へ(?!の)|として)[^、。]{0,12}?(?:書|保存|出力|移動|リネーム|変更|コピー|変換|まとめ))成?[ぁ-んー出]*(?:$|\\s)")
	notMadeJa  = rule(`ない|ません|ずに|せず|禁止|場合|なければ|あれば|たら|やめ|止め|スクリプト|プログラム`)
	folderJa   = rule(`フォルダ|ディレクトリ`)
	movedJa    = rule(`移動|リネーム|変更|コピー`)
	takesAway  = rule(`\b(?:delet|remov|eras|mov|renam)|削除|消す|移動|リネーム`, py.I)
	madeAnew   = rule(`\b(?:re-?creat\w*|again|anew|(?:new|empty|fresh) one)\b`, py.I)
	thingToGo  = rule(`\s+(?:the\s+)?(?:old\s+|empty\s+)?(?:(?:files?\s+)?<Q>(MANY)|(?:folder|directory)\s+<Q>([\w-][\w/-]*))<Q>(?!\s*(?:,\s*and|,|and)\s*FILE)\s*(?:$|[,;:.!)]|(?:and|but|after|then|once|because|completely)\b)`, py.I)
	makeFolder = rule(`\bnew (?:folder|directory) (?:called |named )?<Q>([\w-][\w/-]*)<Q>\s*(?:$|[.,;:)]|(?:and|with)\b)`+
		`|\b(?:folder|directory) (?:called|named) <Q>([\w-][\w/-]*)<Q>\s*(?:$|[.,;:)]|(?:and|with)\b)`, py.I)

	// "Delete config.old.json; config.json stays", "Move every .txt file except notes.txt", "memo.txt以外"
	stays = rule(`\b(?:except(?:\s+for)?|apart\s+from|aside\s+from|other\s+than|besides|excluding|but\s+(?:not|for)|keep|leave|(?:not|never|don't)\s+\w+)\s+(?:the\s+)?(?:files?\s+)?<Q>(?:MANY|[\w.-]+/[\w/-][\w./-]*)`+
		`|MANY<Q>\s+(?:(?:stays?|remains?)\b|(?:must|should|has\s+to|have\s+to)\s+(?:stay|remain|not)\b|(?:is|are)\s+(?:kept|needed)\b)`+
		"|(?:FILE[`'\"」』]?[、,と]\\s*[`'\"「『]?){0,9}FILE[`'\"」』]?(?:以外|(?:は|を)(?:残|そのまま|変更せず|消さ|触ら))", py.I)
	target = rule("(?:\\b(?:to|into|as)|->|→)\\s+(?:the\\s+)?(?:file\\s+)?[`'\"]?$", py.I)
	anew   = rule(`\b(?:re-?creat\w*|again|anew|(?:new|empty|fresh) one)\b|^[^、。]*を(?:新しく|新規に?|もう一度|再度|再び)?(?:作|生成)`, py.I)
	// "Rename get_px in shop.py and update main.py": main.py is not renamed
	otherWork = rule(`(?:,|;|\band\b|\bthen\b)\s+(?:(?:then|also)\s+)?(?:update|change|add|edit|fix|modify|adapt|adjust|use|run|test|check|write|create|make|insert|append|open|read)\b`+
		`(?:(?!\s(?:and|then)\s|[,;\n]).)*`, py.I)
	notOrdered = rule(`(?:\b(?:not|never|except|leave|keep|without|that|which|stays?)\b|n't\b)[^;\n]*|[^、。\n]{0,40}ない[^、。\n]*`, py.I)
	plainVerb  = rule(`\b(delet\w*|remov\w*|eras\w*|purg\w*|mov(e|es|ing)|renam\w*|get rid)\b|削除|消[すしせ]|移動|リネーム|名前を変`, py.I)
	tidyVerb   = rule(`\b(clean\w*|clear\w*|tidy\w*|sort\w*)\b|片付|整理`, py.I)
	goneFrom   = rule(`\b(?:delet|remov|eras)\w*\s[^;\n]*?\bfrom\s+(?:the\s+|every\s+|all\s+)?(?:files?\s+)?(?:FILE|\.\w+)`, py.I)
	placeOf    = rule(`\b(?:from|in|into|inside|of|to)\s+(?:the\s+)?(?:files?\s+)?MANY|FILE(?:'s\b|に|へ|の|から|\s+(?!(?:and|or|but|from|to|into|as|after|if|when|once|then|in|because|with|now|too|completely|files?)\b)[a-z])`, py.I)
	fileOrExt  = rule(`FILE|(?<!\w)\.\w+`)
	plainWord  = rule(`[\w-]+`)
)

const too = `\s*(?:,\s*and|,|and|&|\+)\s*(?:(?:then|also)\s+)?`

var noName = wordSet("for with in and that of where to from which the a an next structure called named if or on at after by like per each inside under it there here is as tree layout name")

func wordSet(words string) map[string]bool {
	out := map[string]bool{}
	for word := range strings.FieldsSeq(words) {
		out[word] = true
	}
	return out
}

const enough = 2000 // characters of a step that are looked at

// tooLong ends a rule that has tried for too long, for a text that no person writes: then the step has no rule.
func tooLong() {
	if wrong := recover(); wrong != nil {
		if _, is := wrong.(py.TooLong); !is {
			panic(wrong)
		}
	}
}

// sentences is the text without what only makes the patterns slow (blank lines, runs of spaces, commas or quotes), and with a list that
// goes on in the next line in one line.
func sentences(text string) string {
	var lines []string
	for line := range strings.SplitSeq(py.Head(text, enough), "\n") {
		if words := py.Split(line); len(words) > 0 {
			lines = append(lines, strings.Join(words, " "))
		}
	}
	var out strings.Builder
	var last rune
	for _, c := range strings.Join(lines, "\n") {
		if !strings.ContainsRune(",`'\"", c) || c != last {
			out.WriteRune(c)
		}
		if c != ' ' {
			last = c
		}
	}
	return goesOn.Sub(" ", out.String())
}

func split(re *py.Regexp, text string) []string {
	var out []string
	at := 0
	for _, m := range re.FindIter(text) {
		out = append(out, text[at:m.Start(0)])
		at = m.End(0)
	}
	return append(out, text[at:])
}

// fileNames lists the names in a text, line by line.
func fileNames(text string) []string {
	var out []string
	for line := range strings.SplitSeq(text, "\n") {
		func() {
			defer tooLong()
			out = append(out, fileName.FindAll(line)...)
		}()
	}
	return out
}

// toFolder is the folder that the step says to make, or "".
func toFolder(text string) string {
	defer tooLong()
	for _, o := range orders(text) {
		if makesOne.Fullmatch(o.verb) == nil {
			continue
		}
		if found := makeFolder.Search(o.rest); found != nil {
			if name := strings.TrimRight(found.Group(1)+found.Group(2), "/"); !noName[py.Lower(name)] {
				return name
			}
			break
		}
	}
	return ""
}

type order struct{ verb, rest, whole string }

// orders: "Merge a.txt into b.txt, then delete a.txt" is two.
func orders(text string) []order {
	var out []order
	for _, sentence := range split(sentenceEnd, sentences(text)) {
		if stop := aside.Search(sentence); stop != nil {
			sentence = sentence[:stop.Start(0)]
		}
		for _, clause := range split(nextOrder, sentence) {
			if m := firstVerb.Match(clause); m != nil {
				out = append(out, order{py.Lower(m.Group(1)), m.Group(2), m.Group(1) + m.Group(2)})
			}
		}
	}
	return out
}

var (
	describes  = rule(`<Q>,?\s+(?:which|that)\b(?!\s+(?:is|are|was|were|has|have|exists?|already|stays?|you|we|I)\b)`, py.I)
	nextListed = rule(`,\s*(?:and\s+)?<Q>(FILE)(?=<Q>\s*(?:,?\s+(?:which|that|with)\b|:|\.?\s*$))`, py.I)
	endsInFile = rule(`FILE<Q>\s*$`, py.I)
)

// listed are the further files of an order that says of each what it does: "Write a.py, which reads the file, b.py, which cuts it, and c.py." For
// toMake a sentence ends at its first "which", so only a.py was ordered. A file counts here when it has words of its own like the first one, or
// stands behind one that has. Behind another file it may belong to what that one does ("which uses b.py, c.py"), and then the list is over.
func listed(text string) (names []string) {
	defer tooLong()
	text = sentences(text)
	if unsure.Search(text) != nil || elsewhere.Search(text) != nil {
		return nil
	}
	for _, sentence := range split(sentenceEnd, text) {
		verb := firstVerb.Match(sentence)
		if verb == nil || writes.Fullmatch(py.Lower(verb.Group(1))) == nil {
			continue
		}
		rest := verb.Group(2)
		first := written.Match(rest)
		if first == nil {
			continue
		}
		rest = rest[first.End(0):]
		for n := 0; describes.Match(rest) != nil; n++ {
			next := nextListed.Search(rest)
			if next == nil || endsInFile.Search(rest[:next.Start(0)]) != nil {
				break
			}
			rest = rest[next.End(0):]
			if n == 0 && describes.Match(rest) == nil {
				break
			}
			names = append(names, next.Group(1))
		}
	}
	return names
}

// output is a file that a step makes.
type output struct {
	name  string
	empty bool // it may be: copied and moved ones are what they were
}

// toMake lists the files that the step says to write, or to copy or move something to: all of "Write a.txt and b.txt".
func toMake(text string) (made []output) {
	defer tooLong()
	if parts := strings.Split(text, "\nAlso: "); len(parts) > 1 { // a plan puts its notes on one file together; an "if" in one says nothing of the others
		for _, part := range parts {
			made = append(made, toMake(part)...)
		}
		return notTakenAway(text, made)
	}
	var out []output
	text = sentences(text)
	here := place.Search(text) == nil
	if unsure.Search(text) == nil && elsewhere.Search(text) == nil && (here || inIt.Search(text) == nil) {
		for _, o := range orders(text) {
			out = append(out, madeBy(o)...)
		}
	} else if found := planLike.Match(text); found != nil && here && unsure.Search(text) == nil {
		out = append(out, output{found.Group(1), false})
	}
	for _, clause := range split(clauseEnd, text) {
		found := madeJa.Search(clause)
		if found == nil || notMadeJa.Search(clause) != nil || folderJa.Search(text) != nil {
			continue
		}
		for _, name := range fileName.FindAll(found.Group(1)) {
			out = append(out, output{name, movedJa.Search(clause) != nil})
		}
	}
	return notTakenAway(text, out)
}

func notTakenAway(text string, out []output) []output {
	if takesAway.Search(text) == nil {
		return out
	}
	again := map[string]int{} // "Create temp.csv, ..., and delete temp.csv": what is named again may be gone in the end
	for _, name := range fileName.FindAll(text) {
		again[name]++
	}
	return slices.DeleteFunc(out, func(o output) bool { return again[o.name] > 1 })
}

func madeBy(o order) []output {
	var found *py.Match
	carries := o.verb == "rename" || o.verb == "copy" || o.verb == "move"
	if writes.Fullmatch(o.verb) != nil {
		found = written.Match(o.rest)
	} else if carries {
		found = renamed.Match(o.rest)
	}
	if found == nil && makesOne.Fullmatch(o.verb) != nil {
		if fills.Fullmatch(o.verb) != nil {
			found = putIn.Search(o.rest)
		} else {
			found = putTo.Search(o.rest)
		}
	}
	if found == nil {
		return nil
	}
	more := andMore.Match(o.rest[found.End(0):])
	at := found.End(0) + more.End(0)
	if notHere.Match(o.rest[at:]) != nil {
		return nil
	}
	names := append([]string{found.Group(1)}, fileName.FindAll(more.Group(0))...)
	pairs := []*py.Regexp{withEach, brackets}
	if !carries {
		pairs = append(pairs, toEach)
	}
	for _, pair := range pairs {
		for {
			next := pair.Match(o.rest[at:])
			if next == nil || mentions.Search(next.Group(2)) != nil {
				break
			}
			names = append(names, next.Group(3))
			at += next.End(3)
		}
	}
	var out []output
	for _, name := range names {
		if shape.Search(name) == nil {
			out = append(out, output{name, carries || strings.HasSuffix(name, "__init__.py")})
		}
	}
	return out
}

// toDelete lists what the step says to delete, in so many words: "Delete a.tmp and b.tmp", "remove the folder old". Only the thing right
// after the verb: "Remove the debug line from app.ini", "Delete main.py's comments" and "Never delete a.txt" name nothing.
func toDelete(text string) (gone []string) {
	defer tooLong()
	var names []string
	if madeAnew.Search(py.Head(text, enough)) != nil {
		return names
	}
	text = sentences(text)
	for _, o := range orders(text) {
		if o.verb != "delete" && o.verb != "remove" && o.verb != "erase" {
			continue
		}
		thing := thingToGo.Match(o.rest)
		if thing == nil {
			continue
		}
		if !thing.Has(1) {
			if name := strings.TrimRight(thing.Group(2), "/"); !noName[py.Lower(name)] {
				names = append(names, name)
			}
			continue
		}
		var later []string // "Delete b.txt, then rename a.txt to b.txt"
		words := o.whole[:len(o.whole)-len(o.rest)+thing.End(0)]
		if at := strings.Index(text, words); at >= 0 {
			later = fileName.FindAll(text[at+len(words):])
		}
		for _, name := range fileName.FindAll(thing.Group(1)) {
			if !slices.Contains(later, name) {
				names = append(names, name)
			}
		}
	}
	return names
}

// mayGo tells whether the step itself asks for this file to disappear. "Delete old.txt" and "Move the .jpg files" do; "Remove the
// function x from main.py", "Rename get_px in shop.py and main.py" and "Clean up main.py" do not.
func mayGo(text, name string) (may bool) {
	defer tooLong()
	text = sentences(text)
	parts := pathParts(name)
	path, last := py.Lower(pathText(name)), ""
	if len(parts) > 0 && parts[len(parts)-1] != "/" {
		last = parts[len(parts)-1]
	}
	low := py.Lower(last)
	for _, one := range []string{path, low} {
		itself := py.Compile(`(?<![A-Za-z0-9_/.-])`+py.Escape(one)+`(?![A-Za-z0-9_/-]|\.[A-Za-z0-9])`, py.I)
		for _, some := range stays.FindIter(text) {
			if itself.Search(some.Group(0)) != nil {
				return false
			}
		}
	}
	// The last word on it counts: "Delete b.txt, then rename a.txt to b.txt", "Delete cache.db, then create it again".
	var said *py.Match
	for _, m := range fileName.FindIter(text) {
		if py.Lower(m.Group(0)) == path {
			said = m
		}
	}
	if said != nil && (target.Search(text[:said.Start(0)]) != nil || anew.Search(text[said.End(0):]) != nil) {
		return false
	}
	text = notOrdered.Sub(" ", otherWork.Sub(" ", text))
	plain := plainVerb.Search(text) != nil
	if !plain && tidyVerb.Search(text) == nil {
		return false
	}
	kept := placeOf.Sub(" ", goneFrom.Sub(" ", text))
	if plain {
		for _, named := range fileName.FindAll(kept) { // whole names: "Move old/final.txt to final.txt" says nothing against final.txt
			if named = py.Lower(named); named == path || named == low {
				return true
			}
		}
	}
	ending := suffix(last)
	if ending != "" && py.Compile(`(?<!\w)`+py.Escape(ending)+`\b`, py.I).Search(kept) != nil {
		return true
	}
	folders := map[string]bool{}
	for _, part := range parts[:max(0, len(parts)-1)] {
		folders[py.Lower(part)] = true
	}
	if ending == "" {
		folders[low] = true
	}
	for _, word := range plainWord.FindAll(py.Lower(kept)) {
		if folders[word] {
			return fileOrExt.Search(kept) == nil
		}
	}
	return false
}
