package worker

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The command of an example is read from its name only when the others show how.
func TestTheCommandOfAnExampleIsReadFromTheOthers(t *testing.T) {
	const commands = " The commands: `stock`, `customers`, `best COUNT` and `log-in`."
	first := [][2]string{{"expected/stock.txt", "python3 shop.py data stock"}, {"expected/best-2.txt", "python3 shop.py data best 2"}}
	customers := [][2]string{{"expected/customers.txt", "python3 shop.py data customers"}}
	for name, c := range map[string]struct {
		goal string
		said [][2]string
		want [][2]string
	}{
		"as the others":                  {"stock.txt, best-2.txt, customers.txt." + commands, first, customers},
		"with a number":                  {"stock.txt, best-2.txt, best-3.txt." + commands, first, [][2]string{{"expected/best-3.txt", "python3 shop.py data best 3"}}},
		"a dash of its own":              {"stock.txt, best-2.txt, log-in.txt." + commands, first, [][2]string{{"expected/log-in.txt", "python3 shop.py data log-in"}}},
		"not named in the task":          {"stock.txt, best-2.txt." + commands, first, nil},
		"no command of the task":         {"stock.txt, best-2.txt, months.txt." + commands, first, nil},
		"a command that wants a number":  {"stock.txt, best-2.txt, best.txt." + commands, first, nil},
		"another ending":                 {"stock.txt, best-2.txt, customers.md." + commands, first, nil},
		"one shows no way":               {"stock.txt, customers.txt." + commands, first[:1], nil},
		"another is called otherwise":    {"stock.txt, best-2.txt, a.txt, customers.txt." + commands, append(slices.Clone(first), [2]string{"expected/a.txt", "python3 shop.py data months"}), nil},
		"another has other words before": {"stock.txt, best-2.txt, customers.txt." + commands, [][2]string{first[0], {"expected/best-2.txt", "python3 shop.py more best 2"}}, nil},
	} {
		w, _ := idle(t, nil, nil)
		for _, file := range []string{"stock.txt", "best-2.txt", "best-3.txt", "best.txt", "customers.txt", "customers.md", "months.txt", "log-in.txt", "a.txt"} {
			path := under(w.space.Root, "expected/"+file)
			os.MkdirAll(filepath.Dir(path), 0o777)
			write(path, "1\n")
		}
		w.state.Goal = c.goal
		if got := w.sameWay(c.said); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q", name, got)
		}
	}
}

// The task says itself how customers.txt comes about, in a way that is not taken as a command. What the name says would be another thing, and no right
// program could pass that.
func TestNoCommandIsReadFromTheNameOfAnExampleThatTheTaskExplains(t *testing.T) {
	for name, c := range map[string]struct {
		tail string
		want int
	}{
		"only named":       {"and customers.txt. It is printed.", 1},
		"through a pipe":   {"and customers.txt for `python3 shop.py data customers | sort`. It is printed.", 0},
		"with the errors":  {"and customers.txt for `python3 shop.py data customers 2>&1`. It is printed.", 1},
		"written, not so":  {"and more. It is printed.\n\n`python3 shop.py data customers` writes a file. expected/customers.txt is what must be in out.txt.", 0},
		"written in ticks": {"and more. It is printed.\n\n`python3 shop.py data customers` writes a file. `expected/customers.txt` is what must be in `out.txt`.", 0},
	} {
		w, _ := idle(t, nil, nil)
		fill(t, w, map[string]string{"expected/stock.txt": "1\n", "expected/best-2.txt": "1\n", "expected/customers.txt": "1\n", "data/a.csv": "1\n"})
		w.keep([]string{"expected/stock.txt", "expected/best-2.txt", "expected/customers.txt"})
		w.state.Goal = "Commands: `stock`, `customers`, `best COUNT`.\n\nIn expected: stock.txt for `python3 shop.py data stock`, best-2.txt for `python3 shop.py data best 2`, " + c.tail
		if check := w.saidCheck("shop.py"); strings.Count(check, "python3 shop.py data customers") != c.want || !strings.Contains(check, "data stock") {
			t.Errorf("%s: %s", name, check)
		}
	}
}
