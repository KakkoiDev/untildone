package worker

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/workspace"
)

// Which files a step only brings to another place. There the content must be the one from before: a 1.7B model "moved" photo1.jpg by writing
// a new photos/photo1.jpg with the text "photo1.jpg", and deleted the real one. The check (test -s) was content.
//
// The rule holds only when the whole step is understood: every part of it moves, renames, copies, deletes or makes something else. "Move
// a.txt to b.txt and shorten it" gets no rule. With "and add a line" the old text must still be in it. See tests/cases/carry_rules.json.

const (
	somewhere = `(?:[\w-]|\.(?=[\w-]))[\w.-]*(?:/[\w.-]+)*`
	oneFile   = `<Q>FILE<Q>`
	list      = `\s*(?:,\s*and|,|and|&)\s*(?:the\s+)?(?:files?\s+)?`
	many2     = `(?:(?:two|three|four|five|six|seven|eight|nine|ten|\d+|old|existing|remaining)\s+)*`
	folderIs  = `(?:sub)?(?:folder|directory|dir)`
	kinds     = `<Q>\*?\.[A-Za-z0-9]{1,8}<Q>(?![\w/])`
	carryVerb = `(?:git\s+)?(?:move|rename|copy|duplicate|relocate|transfer|put|mv|cp|back\s+up)`
)

var (
	carryAgain = rule(`(?:\s*(?:,|\band\b|\bthen\b|\balso\b|\bafterwards\b|\bfinally\b|\bplease\b))+\s*(?=(?:WRITING|FILLING|MOVING|rename|delete|remove|erase|duplicate|put|back\s+up|`+
		`nothing|add|update|change|edit|fix|replace|insert|append|keep|leave|do\s+not|don't|run|test|check|clean|tidy|modify|adapt|adjust|rewrite|format|strip|trim|fill|use|set)\b)`, py.I)
	carryStart = rule(`(?:\W|\d)*(?:(?:please|first|then|now|next|finally|also|second|third)\b[\s,:]*)*(`+carryVerb+`)\s+`, py.I)
	fromFiles  = rule(`(?:(?:the|both|my|all|these)\s+)*`+many2+`(?:files?\s+)?(`+oneFile+`(?:`+list+oneFile+`)*)(?:\s+files?)?`, py.I)
	fromKinds  = rule(`(?:(?:the|all|every|each|any|both|of|my)\s+)*`+many2+`(?:files?\s+(?:that\s+end|ending|with\s+the\s+(?:ending|extension))\s*(?:in|with|on)?\s*)?(`+
		kinds+`(?:`+list+kinds+`)*|<Q>(?:NAMED)<Q>(?=\s+files?\b)|(?<=all )(?:the\s+)?(?:image|picture|photo)(?:s|\s+files))(?:[\s-]+(?:files?|pictures?|images?|photos?|documents?))?`, py.I)
	picture    = rule(`(?:the\s+)?(?:image|picture|photo)(?:s|\s+files)`, py.I)
	fromAll    = rule(`(?:everything|(?:(?:all|the|every|of)\s+)+(?:files?|contents?))(?=\s+(?:from|in|inside|of|out\s+of)\s)`, py.I)
	fromFolder = rule(`(?:the\s+)?(?:(?:whole|entire|complete)\s+)?(?:`+folderIs+`\s+<Q>(`+somewhere+`)/?<Q>|<Q>(`+somewhere+`)/?<Q>\s+`+folderIs+`\b|<Q>(`+somewhere+`)/<Q>)(?=\s)`, py.I)
	fromPlace  = rule(`\s+(?:from|in|inside|of|out\s+of)\s+(?:the\s+)?(?:`+folderIs+`\s+)?<Q>(`+somewhere+`)/?<Q>(?:\s+`+folderIs+`)?(?=\s)`, py.I)
	fromHere   = rule(`\s+(?:from|in)\s+(?:here|(?:this|the\s+(?:current|main|root|project|top))\s+`+folderIs+`|the\s+(?:root|project))(?=\s)`, py.I)
	carryTo    = rule(`\s+(to|into|in|inside|under|as|->|→)\s+`, py.I)
	toFile     = rule(`(?:the\s+)?(?:new\s+)?(?:(?:file|name)\s+)?<Q>(FILE)<Q>`, py.I)
	toKind     = rule(`<Q>\*?(\.[A-Za-z0-9]{1,8})<Q>(?:\s+files?)?(?![\w/])`, py.I)
	toPlace    = rule(`(?:(?:the|a|an|its|their|own|new|separate|empty|existing)\s+)*(?:`+folderIs+`\s+(?:(?:called|named)\s+)?<Q>(`+somewhere+`)/?<Q>|<Q>(`+somewhere+`)/?<Q>\s+`+folderIs+`\b|<Q>(`+
		somewhere+`)/<Q>|<Q>(`+somewhere+`)<Q>)`, py.I)
	notAPlace = rule(`(?:.*\s)?(?:trash|bin|recycle|end|top|bottom|start|beginning|front|back|left|right|clipboard|cloud|server|desktop|side|one|two|\d+)$`, py.I)
	carryNext = rule(`\s*(?:,\s*and|,|and)\s+(?=\S)`, py.I)
	carryEnd  = rule(`(?:\s*,?\s*(?:unchanged|as\s+(?:it\s+is|they\s+are|is)|(?:and\s+)?(?:create|make|creating|making)\s+(?:it|(?:the|that)\s+`+folderIs+`)|if\s+(?:needed|necessary|(?:it\s+)?(?:does\s+not|doesn't)\s+exist|`+
		`(?:it\s+is\s+)?missing)|(?:with|under)\s+the\s+same\s+names?|keeping\s+(?:the|their|its)\s+names?|without\s+changing\s+(?:it|them|anything|(?:the|their|its)\s+contents?)|(?:using|with)\s+(?:git\s+)?(?:mv|cp)|instead))*[\s.!:,]*$`, py.I)

	// Parts of a step that change nothing in what is moved.
	carryDeletes = rule(`(?:\W|\d)*(?:(?:then|finally|now)\s+)?(?:delete|remove|erase)\s+(?:(?:the|all|now|old|empty|original|left-?over|remaining|source|whole|entire)\s+)*(?:`+folderIs+`|originals?|files?|`+oneFile+`|`+somewhere+`/|<Q>`+somewhere+
		`<Q>\s+`+folderIs+`)(?:\s+<Q>`+somewhere+`/?<Q>)?(?:`+list+`<Q>`+somewhere+`<Q>)*(?:\s+(?:itself|completely|too|as\s+well|afterwards))?[\s.!]*$`, py.I)
	carryFolders = rule(`(?:\W|\d)*(?:(?:first|then)\s+)?(?:create|make)\s+(?:(?:a|an|the|new|empty)\s+)*`+folderIs+`\s+(?:(?:called|named)\s+)?<Q>`+somewhere+`/?<Q>[\s.!]*$`, py.I)
	// "Keep index.html as it is", "do not delete the original", "nothing else changes". What is left out of the copy, or how long or how
	// else it may be ("don't include the password", "keep it short"), is a change: then the real file is not put in the place of the new one.
	carryKeeps = rule(`(?:\W|\d)*(?!.*\b(?:only|lines?|rows?|first|last|header|columns?|words?|text|titles?|out|off|but|except)\b)(?:`+
		`(?:keep|leave)\b.*\b(?:unchanged|untouched|unmodified|intact|alone|in\s+place|as\s+is|(?:as|where)\s+(?:it|they)\s+(?:is|are|was|were)|t?here)|`+
		`(?:keep|leave)\s+(?:(?:the|a|an|all|any|both|its|their|other|old|same|original|source|existing|backup)\s+)*(?:it|them|everything|rest|originals?|cop(?:y|ies)|(?:file\s*|folder\s*)?names?|files?|contents?|structure|`+folderIs+`s?(?:\s+structure)?|<Q>`+somewhere+`/?<Q>(?:`+list+`<Q>`+somewhere+`/?<Q>)*)(?:\s+(?:too|as\s+well|of\s+(?:it|them|the\s+(?:originals?|files?))))?|`+
		`(?:do\s+not|don't|never)\s+(?:(?:change|modify|edit|touch|alter|delete|remove|rename|move|overwrite|replace|rewrite|damage|lose)\b.*|(?:create|write|make|add|do)\s+(?:any\s+(?:other|new)|anything|other|new)\b.*)|`+
		`nothing\s+(?:else|more|other)\b.*|nothing\b.*\b(?:changes?|changed|lost)`+
		`)[\s.!]*$`, py.I, py.S)
	carryWrites = rule(`(?:\W|\d)*(?:(?:then|finally|also)\s+)?(?:write|create|make|generate|add|list|save)\b.*?FILE.*$`, py.I, py.S)
	carryOther  = rule(`(?:\W|\d)*(?:(?:then|finally|also)\s+)?(?:update|change|edit|fix|adapt|adjust|modify)\s+(?:the\s+)?(?:`+oneFile+`(?!'s).*|(?:(?!FILE|\b(?:it|its|them|their|each)\b).)*\sin\s+(?:the\s+)?`+oneFile+`[\s.!]*)$`, py.I, py.S)
	refersBack  = rule(`\b(?:it|its|them|their|each|every\s+(?:copy|one|file)|both|copies|there|(?:moved|copied|renamed)\s+(?:files?|ones?)|the\s+(?:file|cop(?:y|ies)))\b|それ|各|コピー先|移動先`, py.I)

	// "and add the line: buy tea": what was in the file stays in it. All of that part has to be understood: what is added, its text, and where.
	// "a line in place of the first one", "the text in German" and "5 to each number" say something else.
	carryAdds = rule(`(?:\W|\d)*(?:(?:then|finally|also|afterwards|please)\s+)*(?:add|append|insert)\s+(?:QUOTED|(?:the\s+)?text\s*(?::.*$|\s+QUOTED)|`+
		`(?:(?:a|an|the|one|two|three|four|five|\d+|another|new|short|single|final|closing|first|last|extra|more|further|following|some|empty|blank|small|little|markdown)\s+)*`+
		`(?:lines?|rows?|sentences?|paragraphs?|words?|headings?|headlines?|header|titles?|comments?|notes?|remarks?|sections?|chapters?|footer|entry|entries|items?|bullets?|functions?|methods?|class|docstrings?|imports?|`+
		`examples?|tasks?|reminders?|signature|introduction|date|type\s+hints)(?:\s+lines?)?(?!\w)`+
		`(?:\s*:.*$|(?:\s+(?:called|named|saying|that\s+says|with|for|about|of))?\s+(?:the\s+(?:text|words?|line|name|date)\s+)?(?:QUOTED|(?!(?:to|in|into|at|on|as|for|from|of|with|after|above|below|before|that|which|so|until|over|each|every)\b)[^\s,;:]+)(?:\s+(?:date|time))?)?)`+
		`(?:,?\s+(?:to|at|on|in)\s+(?:(?:the|its)\s+)?(?:very\s+)?(?:end|top|bottom|start|beginning|it|them|each|both|each\s+(?:file|one|copy|of\s+them)|file|copy|copies|new\s+file|functions?|<Q>FILE<Q>)(?:\s+of\s+(?:it|them|each|(?:the|each)\s+(?:new\s+)?(?:file|copy)|<Q>FILE<Q>))?|`+
		`\s+as\s+(?:the|its)\s+(?:first|last)\s+line|\s+(?:above|below|before|after)\s+(?:the|its)\s+(?:functions?|title|heading|header|text|list|(?:first|last)\s+line)){0,2}(?:\s*:.*|[\s.!]*)$`, py.I, py.S)
	inQuotes = rule("`[^`]+`|\"[^\"]+\"|(?<!\\w)'[^']+'(?!\\w)|“[^”]+”|「[^」]+」|『[^』]+』")
	// The rest of that part takes something away, or changes every bit.
	addsHarm = rule(`\b(?:replac|rewrit|regenerat|recreat|convert|translat|merg|combin|split|extract|new\s+version|from\s+scratch|chang|edit|updat|modif|adapt|adjust|fix|format|uppercas|lowercas|summari|shorten|clean|strip|trim|sort|turn|`+
		`minif|compress|correct|improv|simplif|delet|remov|eras|empt|drop|omit|skip|cut|clear|discard|overwrit|swap)\w*|\b(?:nothing|no|all\s+of|but|only|just|instead|not|never|without|between|rather)\b|n't\b|`+
		`\b(?:each|every|all|the)\s+(?:\w+\s+)?(?:words?|numbers?|characters?|letters?|values?|digits?|prices?|names?)\b`, py.I)
	nothingMore = rule(`\b(?:nothing|no\s+other|not\s+anything)\b`, py.I) // "and add a title: something short, nothing else"
	// "and add the text of log.txt": to what was moved
	addsFrom = rule(`(?:\W|\d)*(?:(?:then|finally|also)\s+)?(?:add|append|insert)\b(?:(?!\b(?:to|in|into)\b).)*\b(?:of|from|with|like|as)\s+(?:the\s+)?(?:file\s+)?<Q>FILE`, py.I, py.S)
	jaAdds   = rule(`(?:\s|それぞれ|また|さらに|そして)*(?:(?:最後|末尾|文末|先頭|冒頭|一番[上下]|最初|そこ|それ|ファイル|各ファイル|QUOTED|` + jaQ + `FILE` + jaQ + `)(?:の(?:最後|末尾|先頭|冒頭|一番[上下]))?(?:に|へ)(?:は)?\s*)*` +
		`(?:QUOTED(?:という|と(?:書いた|いう)|の)?|(?:新しい|短い)?)(?:[0-9一二三]行)?(?:の)?(?:行|文|文章|段落|見出し|タイトル|題名|コメント|注釈|注記|メモ|署名|項目|一言|関数)?(?:を|と)?(?:[0-9一二三](?:行|つ|文)(?:だけ)?)?(?:追加|追記|付け加え|付け足|書き足|挿入)[ぁ-ん]*(?:ください|下さい)?\s*$`)
	jaAddsHarm = rule(`各(?!ファイル)|要約|翻訳|だけ|のみ|代わり|数値|文字|単語|空白|改行|の間|置き?換|変換|変更|削|消|整|並べ|書き(?:換|直)|除|空に|ない|ずに`)

	jaClause = rule(`[、。\n]|(?<=して)(?!くだ|下さ)(?=\S)|(?<=した後)|(?<=してから)`)
	jaFirst  = rule(`(?:\s|\d+[.)]|[-*]|まず|次に|つぎに|その後|それから|最後に|そして|また)*`)
	jaPlace  = `(?:フォルダー?|ディレクトリ)`
	jaName   = `[A-Za-z0-9_][A-Za-z0-9_.-]*(?:/[A-Za-z0-9_.-]+)*`
	jaQ      = "[`'\"「『」』]?"
	jaCarry  = rule(`(?:(?:` + jaPlace + `)?` + jaQ + `(` + jaName + `)/?` + jaQ + jaPlace + `?(?:の中|内)?(?:の|から|にある|に入っている|にいる))?(?:(?:すべて|全て|全部|\d+(?:つ|個|枚|本)?|[一二三四五]つ)の)?` + // from this place
		`(?:(` + jaQ + `FILE` + jaQ + `(?:(?:と|、|,|および|及び)\s*` + jaQ + `FILE` + jaQ + `)*)|` + jaQ + `\*?(\.[A-Za-z0-9]{1,8})` + jaQ + `(?:の)?(?:ファイル|画像|写真)?|` + // files, kinds
		`(?:` + jaPlace + jaQ + `(` + jaName + `)/?` + jaQ + `|` + jaQ + `(` + jaName + `)/?` + jaQ + jaPlace + `))` + // a folder
		`(?:の(?:ファイル)?名前?|というファイル)?を(?:すべて|全て|全部|そのまま|\s)*` +
		`(?:(?:新しい|新規の?)?` + jaQ + `(FILE)` + jaQ + `(?:という(?:名前|ファイル名?))?|(?:新しい|新規の?)?(?:` + jaPlace + jaQ + `(` + jaName + `)/?` + jaQ + `|` + jaQ + `(` + jaName + `)(?:/` + jaQ + `|` + jaQ + `(?:という)?(?:名前の)?(?:新しい)?` + jaPlace + `)))` +
		`(?:の中|内)?(?:に|へ|として|と)(?:名前を)?(移動|リネーム|改名|変更|コピー|複製|バックアップ|入れ|移)(?:させ)?(?:する|して|し|します|した後|してから|すること|る|て|す)?(?:ください|下さい)?\s*$`)
	jaDeletes = rule(`(?:(?!から|[行語文]|内容|ヘッダ|コメント).)*(?:を|は)(?:削除|消去|消)[ぁ-ん]*(?:ください|下さい)?\s*$`)
	jaHarm    = rule(`(?:(?!中身|内容).)*(?:` + jaPlace + `.{0,12}を(?:作|用意)|(?:残(?!さ(?:な|ず))|そのまま)).*$`)
	jaWrites  = rule(`.*FILE` + jaQ + `(?:を|に|へ).*(?:書|作|保存|出力|まとめ|記録)[ぁ-ん成]*(?:ください|下さい)?\s*$`)
	kana      = rule(`[ぁ-んァ-ヶ一-龠]`)

	// Is it worth to offer the tools? This may be wrong now and then.
	saysMove = rule(`(?:^|[.;:,\n]\s*|\b(?:and|then|first|now|please|also|to|git)\s+|[-*\d.)\]]\s+)(?:(?:move|relocate|transfer|reorgani[sz]e|organi[sz]e|tidy|mv)\b|`+
		`rename\b(?!\s+(?:(?:the|a|an|every|all|each|local|global|two|its)\s+)*(?:function|method|variable|class|constant|parameter|argument|field|column|key|property|attribute|type|struct|identifier|symbol|branch|heading|title|section|label|button)s?\b)|`+
		`(?:put|sort)\b[^.\n]*(?:\b`+folderIs+`s?\b|\w/(?=\W|$)))|移動|リネーム|改名|名前を.{0,40}変|フォルダ.{0,6}(?:入れ|移)`, py.I)
	saysCopy   = rule(`(?:^|[.;:,\n]\s*|\b(?:and|then|first|now|please|also|to|a)\s+|[-*\d.)\]]\s+)(?:copy|duplicate|cp|back\s*up)\b|コピー|複製|バックアップ|控え`, py.I)
	saysDelete = rule(`\b(?:delet|remov|eras|discard|clean|clear|purg)\w*|\bget\s+rid\b|\bthrow\b|\bdrop\b|削除|消[すしせ去]|捨て|不要`, py.I)
	// The file is not to be what it was: then a new text in its place is no mistake.
	saysChange = rule(`\b(?:replac|rewrit|regenerat|recreat|redo|re-?implement|refactor|convert|translat|merg|combin|concatenat|split|extract|port|new\s+version|from\s+scratch|chang|edit|updat|modif|adapt|adjust|fix|add|insert|append|format|`+
		`uppercas|lowercas|summari|shorten|clean|strip|trim|sort|turn|minif|compress|zip|correct|improv|simplif)\w*|\bwithout\b|変換|書き(?:換|直)|置き?換|追加|追記|編集|更新|修正|翻訳|結合|まとめ|分割|並べ替|整形|抽出|圧縮|作り直|(?<!名前を)(?<!名を)変更`, py.I)
	packedUp  = map[string]bool{".gz": true, ".zip": true, ".tgz": true, ".bz2": true, ".xz": true, ".tar": true, ".7z": true, ".zst": true}
	proseLike = map[string]bool{".txt": true, ".md": true, ".markdown": true, ".rst": true, ".text": true, ".log": true}
	aRole     = wordSet("root main current top parent same other project home working right correct this that target destination first second next previous following matching respective") // "the root folder"
	backup    = map[string]bool{".bak": true, ".old": true, ".orig": true, ".backup": true, ".save": true}
)

// errand is one "move these there" of a step.
type errand struct {
	rename bool
	files  []string // by name
	kinds  []string // by ending: .jpg
	folder string   // a folder with all that is in it
	all    bool     // every file of place
	place  string   // where they are, "" = not said
	to     string
	sure   bool   // to is a folder; else it may be one
	isFile bool   // to is the new name of the file
	ending string // to is another ending
	adds   bool   // and something is added to it
}

// onlyAdds: does this part of the step put something in the files that were moved, and nothing more?
func onlyAdds(clause string, found []errand) bool {
	plain := inQuotes.Sub("QUOTED", clause)
	if kana.Search(clause) != nil {
		if jaAdds.Match(plain) == nil || jaAddsHarm.Search(plain) != nil {
			return false
		}
	} else if carryAdds.Match(plain) == nil || addsHarm.Search(plain) != nil {
		return false
	}
	if slices.ContainsFunc(found, func(e errand) bool { // "Rename a.py to a.js and add a function" is to write it anew
		return e.ending != "" || e.isFile && !sameKind(e.files[0], e.to) && !(proseLike[suffix(e.files[0])] && proseLike[suffix(e.to)])
	}) {
		return false
	}
	for _, name := range fileName.FindAll(clause) { // "and add a line to log.txt" is about another file
		if !slices.ContainsFunc(found, func(e errand) bool {
			same := func(one string) bool { return filepath.Base(one) == filepath.Base(name) }
			return e.isFile && same(e.to) || slices.ContainsFunc(e.files, same)
		}) {
			return false
		}
	}
	return true
}

// errands lists what the step moves and copies, nil when it may also change it, or when a part of it is not understood.
func errands(text string) (out []errand) {
	defer tooLong()
	if py.Len(text) > enough { // the end would not be read
		return nil
	}
	text = sentences(text)
	var found []errand
	var others, apart, adds []string
	for _, sentence := range split(sentenceEnd, text) {
		clauses := split(carryAgain, sentence)
		if kana.Search(sentence) != nil {
			clauses = split(jaClause, sentence)
		}
		for _, clause := range clauses {
			if strings.Trim(clause, " \t\n.)-*0123456789") == "" {
				continue
			}
			some, good := oneErrand(clause)
			switch {
			case good:
				found = append(found, some...)
			case carryAdds.Match(inQuotes.Sub("QUOTED", clause)) != nil || kana.Search(clause) != nil && jaAdds.Match(inQuotes.Sub("QUOTED", clause)) != nil:
				adds = append(adds, clause)
			case carryOther.Match(clause) != nil:
				apart = append(apart, clause)
			case carryWrites.Match(clause) != nil && addsFrom.Match(clause) == nil || kana.Search(clause) != nil && jaWrites.Match(clause) != nil:
				others = append(others, clause)
			case carryDeletes.Match(clause) == nil && carryFolders.Match(clause) == nil && carryKeeps.Match(clause) == nil &&
				(kana.Search(clause) == nil || jaDeletes.Match(clause) == nil && jaHarm.Match(clause) == nil):
				return nil
			}
		}
	}
	if len(adds) > 0 && nothingMore.Search(text) != nil {
		return nil
	}
	for _, clause := range adds {
		switch {
		case onlyAdds(clause, found):
			for n := range found {
				found[n].adds = true
			}
		case carryWrites.Match(clause) != nil && addsFrom.Match(clause) == nil:
			others = append(others, clause)
		default:
			return nil
		}
	}
	for _, clause := range others { // "and write index.txt" is another file; "and add a title to each" is not
		if refersBack.Search(clause) != nil || slices.ContainsFunc(found, func(e errand) bool { return e.to != "" && e.isFile && strings.Contains(clause, e.to) }) {
			return nil
		}
	}
	for _, clause := range apart { // "and change the import in run.py"
		for _, name := range fileName.FindAll(clause) {
			if slices.ContainsFunc(found, func(e errand) bool {
				same := func(one string) bool { return filepath.Base(one) == filepath.Base(name) }
				return e.isFile && same(e.to) || slices.ContainsFunc(e.files, same) || slices.Contains(e.kinds, py.Lower(suffix(filepath.Base(name)))) || e.all || e.folder != ""
			}) {
				return nil
			}
		}
	}
	return found
}

func oneErrand(clause string) ([]errand, bool) {
	if kana.Search(clause) != nil {
		return jaErrand(clause)
	}
	start := carryStart.Match(clause)
	if start == nil {
		return nil, false
	}
	verb, rest := py.Lower(start.Group(1)), clause[start.End(0):]
	var out []errand
	for {
		var e errand
		var ok bool
		if e, rest, ok = source(rest); !ok {
			return nil, false
		}
		e.rename = verb == "rename"
		how := carryTo.Match(rest)
		if how == nil {
			return nil, false
		}
		way := py.Lower(how.Group(1))
		rest = rest[how.End(0):]
		if names := fromFiles.Match(rest); names != nil && len(e.files) > 1 && len(fileName.FindAll(names.Group(1))) == len(e.files) && way != "into" { // "Rename a.md and b.md to 1.md and 2.md"
			for n, name := range fileName.FindAll(names.Group(1)) {
				if !e.rename && !sameKind(e.files[n], name) {
					return nil, false
				}
				out = append(out, errand{rename: e.rename, files: e.files[n : n+1], place: e.place, to: name, isFile: true})
			}
			return out, carryEnd.Match(rest[names.End(0):]) != nil
		}
		if file := toFile.Match(rest); file != nil && !strings.HasPrefix(rest[file.End(0):], "/") {
			one := len(e.files) == 1
			if !one || verb == "put" || way != "to" && way != "as" && way != "->" && way != "→" || !e.rename && !sameKind(e.files[0], file.Group(1)) { // "Move a.txt into b.txt" may be to merge them
				return nil, false
			}
			e.to, e.isFile, rest = file.Group(1), true, rest[file.End(0):]
		} else if kind := toKind.Match(rest); kind != nil {
			switch name := kind.Group(1); { // "Copy .env.example to .env"
			case len(e.files) == 1 && strings.HasPrefix(filepath.Base(e.files[0]), name) && verb != "put":
				e.to, e.isFile = name, true
			case !e.rename || e.folder != "":
				return nil, false
			default:
				e.ending = name
			}
			rest = rest[kind.End(0):]
		} else if place := toPlace.Match(rest); place != nil {
			e.to = strings.TrimRight(place.Group(1)+place.Group(2)+place.Group(3)+place.Group(4), "/.")
			e.sure = !place.Has(4)
			if rest = rest[place.End(0):]; e.to == "" || noName[py.Lower(e.to)] || e.rename && e.folder == "" || way == "as" && e.folder == "" || !e.sure && notAPlace.Match(place.Group(0)) != nil || aRole[py.Lower(place.Group(2))] {
				return nil, false
			}
		} else {
			return nil, false
		}
		out = append(out, e)
		if carryEnd.Match(rest) != nil {
			return out, true
		}
		next := carryNext.Match(rest)
		if next == nil {
			return nil, false
		}
		rest = rest[next.End(0):]
	}
}

func source(rest string) (errand, string, bool) {
	var e errand
	if found := fromFiles.Match(rest); found != nil {
		e.files, rest = fileName.FindAll(found.Group(1)), rest[found.End(0):]
	} else if found := fromKinds.Match(rest); found != nil {
		if picture.Fullmatch(found.Group(1)) != nil {
			e.kinds = []string{".jpg", ".jpeg", ".png", ".gif", ".webp", ".svg", ".bmp", ".ico"}
			return withPlace(e, rest[found.End(0):])
		}
		for word := range strings.FieldsFuncSeq(found.Group(1), func(r rune) bool { return strings.ContainsRune(" ,&`'\"*\t", r) }) {
			if word = py.Lower(word); word != "and" && word != "the" && word != "files" && word != "file" {
				e.kinds = append(e.kinds, "."+strings.TrimPrefix(word, "."))
			}
		}
		rest = rest[found.End(0):]
	} else if found := fromAll.Match(rest); found != nil {
		e.all, rest = true, rest[found.End(0):]
	} else if found := fromFolder.Match(rest); found != nil {
		e.folder, rest = found.Group(1)+found.Group(2)+found.Group(3), rest[found.End(0):]
		return e, rest, !noName[py.Lower(e.folder)]
	} else {
		return e, rest, false
	}
	return withPlace(e, rest)
}

func withPlace(e errand, rest string) (errand, string, bool) {
	if here := fromHere.Match(rest); here != nil {
		rest = rest[here.End(0):]
	} else if place := fromPlace.Match(rest); place != nil && carryTo.Match(rest[place.End(0):]) != nil {
		e.place, rest = place.Group(1), rest[place.End(0):]
	}
	return e, rest, !e.all || e.place != ""
}

func jaErrand(clause string) ([]errand, bool) {
	clause = clause[jaFirst.Match(clause).End(0):]
	m := jaCarry.Match(clause)
	if m == nil {
		return nil, false
	}
	how := m.Group(9)
	e := errand{place: m.Group(1), files: fileName.FindAll(m.Group(2)), folder: m.Group(4) + m.Group(5), rename: how == "リネーム" || how == "改名" || how == "変更"}
	if m.Has(3) {
		e.kinds = []string{py.Lower(m.Group(3))}
	}
	if m.Has(6) {
		e.to, e.isFile = m.Group(6), true
		if len(e.files) != 1 || !e.rename && !sameKind(e.files[0], e.to) {
			return nil, false
		}
	} else {
		e.to, e.sure = strings.TrimRight(m.Group(7)+m.Group(8), "/"), true
		if e.rename && e.folder == "" {
			return nil, false
		}
	}
	return []errand{e}, true
}

// sameKind: "Copy data.csv to data.json" is to convert it.
func sameKind(from, to string) bool {
	a, b := py.Lower(filepath.Base(from)), py.Lower(filepath.Base(to))
	if packedUp[suffix(b)] || packedUp[suffix(a)] {
		return suffix(a) == suffix(b)
	}
	return suffix(a) == suffix(b) || backup[suffix(b)] || backup[suffix(a)] || strings.HasPrefix(b, a) || strings.HasPrefix(a, b)
}

// arrival is a file that is to be at one of these places, as it was.
type arrival struct {
	from string
	to   []string
	adds bool // with something added to it
}

// arrivals are the files that the step brings to another place, with the files as they were when it began.
func arrivals(text string, began *workspace.Began) []arrival {
	var out []arrival
	adds := false
	add := func(from string, to ...string) {
		var clean []string
		for _, name := range to {
			if name = pathText(name); name != from && !strings.HasPrefix(name, "../") {
				clean = append(clean, name)
			}
		}
		if began.File(from) && len(clean) > 0 {
			out = append(out, arrival{from, unique(clean), adds})
		}
	}
	for _, e := range errands(text) {
		adds = e.adds
		place := pathText(e.place)
		inPlace := func(name string) string { // relative to the place, "" when it is not there
			if place == "." {
				return name
			}
			rel, there := strings.CutPrefix(name, place+"/")
			if !there {
				return ""
			}
			return rel
		}
		goal := pathText(e.to)
		aFolder := !e.isFile || began.Folder(goal)
		switch {
		case e.folder != "":
			folder := pathText(e.folder)
			for _, name := range began.Files() {
				if rest, there := strings.CutPrefix(name, folder+"/"); there {
					to := []string{goal + "/" + rest, goal + "/" + filepath.Base(folder) + "/" + rest}
					if e.rename && !strings.Contains(goal, "/") {
						to = append(to, filepath.Dir(folder)+"/"+goal+"/"+rest)
					}
					add(name, to...)
				}
			}
		case len(e.files) > 0:
			for _, name := range e.files {
				if name = pathText(name); place != "." && !began.File(name) {
					name = place + "/" + name
				}
				base := filepath.Base(name)
				switch {
				case e.ending != "":
					add(name, strings.TrimSuffix(name, suffix(base))+e.ending)
				case aFolder:
					to := []string{goal + "/" + base, goal + "/" + name}
					if !e.sure && !e.isFile && !began.Folder(goal) {
						to = append(to, goal) // "Move a.txt to archive": perhaps that is the name
					}
					add(name, to...)
				case strings.Contains(goal, "/"):
					add(name, goal)
				default:
					add(name, goal, filepath.Dir(name)+"/"+goal)
				}
			}
		default:
			for _, name := range began.Files() {
				rel, base := inPlace(name), filepath.Base(name)
				if rel == "" || !e.all && !slices.Contains(e.kinds, py.Lower(suffix(base))) || goal != "." && strings.HasPrefix(name, goal+"/") {
					continue
				}
				if e.ending != "" {
					add(name, strings.TrimSuffix(name, suffix(base))+e.ending)
				} else {
					add(name, goal+"/"+base, goal+"/"+rel, goal+"/"+name)
				}
			}
		}
	}
	return out
}
