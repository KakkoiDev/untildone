package workspace

import (
	"io"
	"os"
	"path/filepath"
	"slices"
)

// Loss is a file from before the run whose content is nowhere in the folder any more.
type Loss struct {
	Name string `json:"name"`
	Gone bool   `json:"gone"` // deleted; else something else is in it now
	Copy string `json:"copy"` // where it still is, from the project folder
}

// Of 454 edits in the history of this project none left less than this. With the lines alone 12 and more would have passed for a loss.
const (
	linesLeft      = 0.1 // of the lines are still in it: the file was edited
	linesMoved     = 0.5 // of the lines are in new or changed files: it was moved, split or merged
	linesKnown     = 0.9 // of the lines are in the other files. Less may be what all files of that kind have
	wordsLeft      = 0.4 // of the words are still in it: every line was edited
	wordsElsewhere = 0.5 // of the words are in one new file: it was converted
	fewWords       = 3   // "5" that became "6" is an edit; and one word that is also elsewhere proves nothing
	readAtMost     = 50_000_000
)

// Losses compares the files with the snapshot. Only what has a copy is told here; ChangedSince names the rest.
func (s *Space) Losses(where string) []Loss {
	saved, ok := readSnapshot(where)
	if !ok {
		return nil
	}
	copyOf := func(name string) string { return filepath.Join(where, "files", name) }
	var changed []string
	differs := map[string]bool{}
	for name, kept := range saved.kept {
		if info, err := os.Lstat(copyOf(name)); kept && err == nil && info.Mode().IsRegular() && info.Size() > 0 && !same(s.at(name), copyOf(name)) {
			changed = append(changed, name)
			differs[name] = true
		}
	}
	if len(changed) == 0 {
		return nil
	}
	slices.Sort(changed)
	s.wanted = append(s.wanted, saved.wanted...) // dist/ counts when a step names it
	sizes := map[int64][]string{}
	var fresh, others []string // paths: new or changed, and the rest
	packed := false
	for _, path := range s.FilesN(knownMany) {
		if info, err := os.Stat(path); err == nil {
			sizes[info.Size()] = append(sizes[info.Size()], path)
		}
		name := s.Rel(path)
		if _, old := saved.kept[name]; old && !differs[name] {
			others = append(others, path)
			continue
		}
		fresh = append(fresh, path)
		packed = packed || packs[filepath.Ext(name)]
	}
	var inFresh, inOthers map[string]bool
	words, read := map[string]map[string]int{}, 0
	readAll := func() {
		inFresh, inOthers = map[string]bool{}, map[string]bool{}
		for n, path := range slices.Concat(fresh, others) {
			text, good := textOf(path)
			if read += len(text); !good || read > readAtMost {
				continue
			}
			lines := inOthers
			if n < len(fresh) {
				lines, words[path] = inFresh, wordsIn(text)
			}
			for _, line := range linesIn(text) {
				lines[line] = true
			}
		}
	}
	var out []Loss
	for _, name := range changed {
		from, path := copyOf(name), s.at(name)
		info, err := os.Stat(from)
		if err != nil || slices.ContainsFunc(sizes[info.Size()], func(other string) bool { return same(other, from) }) {
			continue // moved
		}
		_, err = os.Lstat(path)
		one := Loss{name, err != nil, s.Rel(from)}
		if one.Gone && packed {
			continue // x.log is in x.log.gz, or in some archive
		}
		text, good := textOf(from)
		if !good {
			if one.Gone || !sharesBlocks(path, from) {
				out = append(out, one)
			}
			continue
		}
		if inFresh == nil {
			readAll()
		}
		old, had := linesIn(text), wordsIn(text)
		in := func(lines map[string]bool) float64 { return part(old, func(line string) bool { return lines[line] }) }
		if len(had) == 0 || !one.Gone && len(had) < fewWords || in(inFresh) >= linesMoved || in(inOthers) >= linesKnown {
			continue
		}
		if now, good := textOf(path); good {
			own := map[string]bool{}
			for _, line := range linesIn(now) {
				own[line] = true
			}
			if in(own) >= linesLeft {
				continue
			}
		}
		left := func(path string, enough float64) bool {
			there := words[path]
			return part(keys(had), func(word string) bool { return there[word] > 0 }) >= enough
		}
		if !one.Gone && left(path, wordsLeft) || len(had) >= fewWords && slices.ContainsFunc(fresh, func(other string) bool {
			_, old := saved.kept[s.Rel(other)] // a large one that was changed has half of the words of any small one
			return !old && left(other, wordsElsewhere)
		}) {
			continue
		}
		out = append(out, one)
	}
	return out
}

var packs = map[string]bool{".gz": true, ".zip": true, ".tgz": true, ".bz2": true, ".xz": true, ".tar": true, ".7z": true, ".zst": true}

func keys(words map[string]int) []string {
	var out []string
	for word := range words {
		out = append(out, word)
	}
	return out
}

func part(all []string, there func(string) bool) float64 {
	n := 0
	for _, one := range all {
		if there(one) {
			n++
		}
	}
	return float64(n) / float64(max(1, len(all)))
}

// sharesBlocks: a database that got one more row is still mostly what it was. In what is packed (.gz, .xlsx, .png) every block changes with
// the smallest edit: there it is enough that it still is such a file, by its first four bytes.
func sharesBlocks(a, b string) bool {
	one, err := os.Open(a)
	if err != nil {
		return false
	}
	defer one.Close()
	two, err := os.Open(b)
	if err != nil {
		return false
	}
	defer two.Close()
	x, y := make([]byte, 1<<16), make([]byte, 1<<16)
	equal, all := 0, 0
	for {
		n, _ := io.ReadFull(one, x)
		m, _ := io.ReadFull(two, y)
		if all == 0 && n >= 4 && m >= 4 && string(x[:4]) == string(y[:4]) {
			return true
		}
		for at := 0; at < m; at += 16 {
			end := min(at+16, m)
			if all++; end <= n && string(x[at:end]) == string(y[at:end]) {
				equal++
			}
		}
		if m < len(y) {
			return all > 0 && 10*equal >= all
		}
	}
}
