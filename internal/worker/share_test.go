package worker

import "testing"

func TestOneCheckTakesOnlyAShareOfTheRun(t *testing.T) {
	for _, c := range []struct{ run, limit, want float64 }{{612, 300, 30.6}, {60, 300, 30}, {3600, 300, 180}, {3600, 120, 120}, {36000, 300, 300}, {612, 5, 5}} {
		if got := ShareOf(c.run, c.limit); got < c.want-0.01 || got > c.want+0.01 {
			t.Errorf("run of %v s, limit %v: %v, want %v", c.run, c.limit, got, c.want)
		}
	}
	t.Setenv("UNTILDONE_WITHOUT", "time-share")
	if got := ShareOf(612, 300); got != 300 {
		t.Error(got)
	}
}
