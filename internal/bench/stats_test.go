package bench

import (
	"fmt"
	"math"
	"testing"
)

func near(a, b float64) bool { return math.Abs(a-b) < 0.0005 }

func TestIntervals(t *testing.T) {
	// Wilson 1927 without correction, as in Newcombe 1998 (Statistics in Medicine 17, 857), table I: 81/263, 15/148, 0/20, 1/29.
	for _, c := range []struct {
		n, of     int
		low, high float64
	}{{81, 263, 0.2553, 0.3662}, {15, 148, 0.0624, 0.1605}, {0, 20, 0, 0.1611}, {1, 29, 0.0061, 0.1718}} {
		if r := rate(c.n, c.of); !near(r.Low, c.low) || !near(r.High, c.high) {
			t.Errorf("%d/%d: %+v", c.n, c.of, r)
		}
	}
	if r := rate(0, 0); r.Low != 0 || r.High != 1 {
		t.Error(r)
	}
	// Newcombe 1998 (Statistics in Medicine 17, 873), method 10: 56/70 - 48/80 = 0.2, 0.0524 to 0.3339.
	if d, low, high := difference(rate(48, 80), rate(56, 70)); !near(d, 0.2) || !near(low, 0.0524) || !near(high, 0.3339) {
		t.Error(d, low, high)
	}
}

func side(model string, passed map[string][2]int) Group {
	rows := []Row{}
	for _, name := range []string{"easy", "hard"} {
		for i := range passed[name][1] {
			rows = append(rows, Row{Case: name, Hash: name, Model: model, Passed: i < passed[name][0], SaidDone: true, Seconds: 1})
		}
	}
	return groupOf(model, rows)
}

func TestAWinnerOnlyWhenChanceIsUnlikely(t *testing.T) {
	for _, c := range []struct {
		a, b map[string][2]int
		want string
		runs int
	}{
		{map[string][2]int{"easy": {5, 5}, "hard": {3, 5}}, map[string][2]int{"easy": {5, 5}, "hard": {1, 5}}, "not shown", 10},
		{map[string][2]int{"easy": {20, 20}, "hard": {15, 20}}, map[string][2]int{"easy": {20, 20}, "hard": {2, 20}}, "a", 40},
		{map[string][2]int{"easy": {0, 10}, "hard": {0, 10}}, map[string][2]int{"easy": {10, 10}, "hard": {2, 10}}, "b", 20},
		// The same model twice. One side had the easy case ten times as often: that is no difference.
		{map[string][2]int{"easy": {50, 50}, "hard": {0, 5}}, map[string][2]int{"easy": {5, 5}, "hard": {0, 50}}, "not shown", 10},
	} {
		got, err := comparison(side("x", c.a), side("y", c.b))
		if err != nil || got.Verdict != c.want || len(got.A.rows) != c.runs || len(got.B.rows) != c.runs {
			t.Errorf("%v %v: %s, %d runs, %v", c.a, c.b, got.Verdict, len(got.A.rows), err)
		}
	}
}

func TestPrivate(t *testing.T) {
	p := private{home: "/home/zoe", user: "zoe", host: "zoes-mac", key: "k-1"}
	for in, want := range map[string]string{
		"/home/zoe/x.gguf": "~/x.gguf", "/home/zoey/x": "/home/zoey/x", "/data/zoe/x": "/data/USER/x", "zoe-7b": "zoe-7b", "http://zoes-mac:80/v1": "http://this-machine:80/v1",
		"qwen3:1.7b": "qwen3:1.7b", "serve --api-key abc --port 1": "serve --api-key *** --port 1", "x k-1 y": "x *** y",
	} {
		if got := p.clean(in); got != want {
			t.Errorf("%s: %s, want %s", in, got, want)
		}
	}
	if got := p.address("http://me:pw@zoes-mac:80/v1?key=1"); got != "http://this-machine:80/v1" {
		t.Error(got)
	}
	if got := fmt.Sprint(p.options([]string{"--token", "abc", "--ctx", "8192"})); got != "[--token *** --ctx 8192]" {
		t.Error(got)
	}
}
