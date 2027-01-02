package worker

import (
	"os"
	"path/filepath"
	"slices"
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
