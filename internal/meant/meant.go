// Package meant guesses which name a person wanted to type.
package meant

import "strings"

// For is the name that word was probably meant to be, or "".
func For(word string, names []string) string {
	best, least := "", max(1, len(strings.TrimLeft(word, "-"))/3)+1
	for _, name := range names {
		if len(strings.TrimLeft(word, "-")) > 1 && strings.HasPrefix(name, word) {
			return name
		}
		if n := distance(strings.ToLower(word), name); n < least {
			best, least = name, n
		}
	}
	return best
}

// distance counts the letters to add, drop, replace, or exchange with their neighbour.
func distance(a, b string) int {
	rows := make([][]int, len(a)+1)
	for i := range rows {
		rows[i] = make([]int, len(b)+1)
		rows[i][0] = i
		for j := range rows[i] {
			if i == 0 {
				rows[i][j] = j
				continue
			}
			if j == 0 {
				continue
			}
			change := 1
			if a[i-1] == b[j-1] {
				change = 0
			}
			rows[i][j] = min(rows[i-1][j]+1, rows[i][j-1]+1, rows[i-1][j-1]+change)
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				rows[i][j] = min(rows[i][j], rows[i-2][j-2]+1)
			}
		}
	}
	return rows[len(a)][len(b)]
}
