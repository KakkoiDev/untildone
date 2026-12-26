package workspace

import (
	"slices"
	"sort"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
)

// difference says what a write really changed. Small models drop the rest of a file, or write it back unchanged, without noticing.
func difference(before, after string) string {
	if before == "" {
		return ""
	}
	if before == after {
		return ". NOTHING CHANGED: the file already had exactly this content"
	}
	rows := []string{}
	add := func(sign string, lines []string) {
		for _, line := range lines {
			if row := sign + line; !strings.HasPrefix(row, "---") && !strings.HasPrefix(row, "+++") && py.Strip(line) != "" {
				rows = append(rows, row)
			}
		}
	}
	a, b := py.Splitlines(before), py.Splitlines(after)
	if len(a)+len(b) > manyLines { // what is the same at both ends says nothing, and with lines that come again and again costs minutes
		a, b = middle(a, b)
	}
	i, j := 0, 0
	for _, m := range append(matching(a, b), block{len(a), len(b), 0}) {
		add("-", a[i:m.a])
		add("+", b[j:m.b])
		i, j = m.a+m.size, m.b+m.size
	}
	if len(rows) == 0 {
		return ""
	}
	return "\nLines removed (-) and added (+):\n" + Clip(strings.Join(rows, "\n"), 900, 0.6)
}

const manyLines = 10_000

// middle leaves out the lines that are the same at the beginning and at the end.
func middle(a, b []string) ([]string, []string) {
	for len(a) > 0 && len(b) > 0 && a[0] == b[0] {
		a, b = a[1:], b[1:]
	}
	for len(a) > 0 && len(b) > 0 && a[len(a)-1] == b[len(b)-1] {
		a, b = a[:len(a)-1], b[:len(b)-1]
	}
	return a, b
}

type block struct{ a, b, size int }

// matching is get_matching_blocks of Python's difflib.SequenceMatcher(None, a, b), which decides what counts as changed.
func matching(a, b []string) []block {
	where := map[string][]int{}
	for i, line := range b {
		where[line] = append(where[line], i)
	}
	if n := len(b); n >= 200 { // lines that are everywhere start no match
		for line, places := range where {
			if len(places) > n/100+1 {
				delete(where, line)
			}
		}
	}
	found, queue := []block{}, [][4]int{{0, len(a), 0, len(b)}}
	for len(queue) > 0 {
		alo, ahi, blo, bhi := queue[len(queue)-1][0], queue[len(queue)-1][1], queue[len(queue)-1][2], queue[len(queue)-1][3]
		queue = queue[:len(queue)-1]
		m := longest(a, b, where, alo, ahi, blo, bhi)
		if m.size == 0 {
			continue
		}
		found = append(found, m)
		if alo < m.a && blo < m.b {
			queue = append(queue, [4]int{alo, m.a, blo, m.b})
		}
		if m.a+m.size < ahi && m.b+m.size < bhi {
			queue = append(queue, [4]int{m.a + m.size, ahi, m.b + m.size, bhi})
		}
	}
	slices.SortFunc(found, func(x, y block) int { return x.a - y.a })
	return found
}

func longest(a, b []string, where map[string][]int, alo, ahi, blo, bhi int) block {
	best, lengths := block{alo, blo, 0}, map[int]int{}
	for i := alo; i < ahi; i++ {
		now, places := map[int]int{}, where[a[i]]
		for _, j := range places[sort.SearchInts(places, blo):] {
			if j >= bhi {
				break
			}
			k := lengths[j-1] + 1
			now[j] = k
			if k > best.size {
				best = block{i - k + 1, j - k + 1, k}
			}
		}
		lengths = now
	}
	for best.a > alo && best.b > blo && a[best.a-1] == b[best.b-1] {
		best = block{best.a - 1, best.b - 1, best.size + 1}
	}
	for best.a+best.size < ahi && best.b+best.size < bhi && a[best.a+best.size] == b[best.b+best.size] {
		best.size++
	}
	return best
}
