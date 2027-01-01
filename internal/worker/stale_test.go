package worker

import (
	"strings"
	"testing"
)

const books = "for id, title, author in rows:\n    found.append((title, id))\n"

// Every line was printed with the author of the last book.
func TestANameWithTheValueOfAnEarlierLoopIsSaid(t *testing.T) {
	for name, text := range map[string]string{
		"a for loop":      "def f(rows):\n    found = []\n    " + "for id, title, author in rows:\n        found.append((title, id))\n    for title, id in found:\n        print(id, title, author)\n",
		"a comprehension": books + "print([(id, author) for title, id in found])\n",
		"a generator":     books + "for title, id in found:\n    print(', '.join(t + author for t in title))\n",
		"a while loop":    books + "n = 0\nwhile n < len(found):\n    print(found[n], author)\n    n += 1\n",
		"a dict":          books + "print({t: author for t, id in found})\n",
	} {
		w, _ := idle(t, nil, func(int, *asked) answer { return answer{} })
		putFiles(t, w, map[string]string{"main.py": text})
		if said := w.staleNames(); strings.Count(said, "still has the value") != 1 || !strings.Contains(said, ": author still has the value of the last round of the loop of line ") {
			t.Errorf("%s: %q", name, said)
		}
	}
}

// Each of these is right, or may be meant.
func TestWhatMayBeMeantIsNotSaidToBeStale(t *testing.T) {
	loop := "for x in xs:\n    pass\n"
	use := "for y in ys:\n    print(x, y)\n"
	for name, text := range map[string]string{
		"used after the loop":       loop + "print(x)\n",
		"looked at in between":      loop + "print(x)\n" + use,
		"set elsewhere":             "x = 0\n" + loop + use,
		"set again":                 loop + "x = 1\n" + use,
		"set in the later loop":     loop + "for y in ys:\n    x = y\n    print(x)\n",
		"set by two loops":          loop + loop + use,
		"a parameter":               "def f(x, xs, ys):\n    for x in xs:\n        pass\n    for y in ys:\n        print(x, y)\n",
		"global":                    "def g():\n    global x\n    x = 1\n" + loop + "for y in ys:\n    g()\n    print(x)\n",
		"imported":                  "from a import x\n" + loop + use,
		"the name of an error":      loop + "try:\n    pass\nexcept E as x:\n    pass\n" + use,
		"set in a comprehension":    loop + "print([x := 1 for _ in ys])\n" + use,
		"what was searched for":     "for x in xs:\n    if x:\n        break\n" + use,
		"gone through":              loop + "for y in range(x):\n    print(x, y)\n",
		"only gone through":         loop + "for y in x:\n    print(y)\nprint([z for z in x])\n",
		"in a while condition":      loop + "n = 0\nwhile n < x:\n    print(x)\n    n += 1\n",
		"its own in the later loop": loop + "for y in ys:\n    print([x for x in y], (lambda x: x)(y))\n",
		"its own comprehension":     loop + "print([x for x in ys])\nprint({x: 1 for x in ys})\n",
		"the other way of an if":    "if a:\n    for x in xs:\n        pass\nelse:\n    for y in ys:\n        print(x)\n",
		"when it went wrong":        "try:\n    for x in xs:\n        run(x)\nexcept E:\n    for y in ys:\n        print(x)\n",
		"in the same loop":          "for x in xs:\n    for y in ys:\n        print(x, y)\n",
		"in another function":       "def f(xs):\n    for x in xs:\n        pass\ndef g(ys):\n    for y in ys:\n        print(x)\n",
		"made late":                 loop + "globals()['x'] = 1\n" + use,
		"unreadable":                "for (\n",
	} {
		w, _ := idle(t, nil, func(int, *asked) answer { return answer{} })
		putFiles(t, w, map[string]string{"main.py": text})
		if said := w.staleNames(); said != "" {
			t.Errorf("%s: %s", name, said)
		}
	}
}
