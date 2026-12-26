package engine

import (
	"fmt"
	"testing"
	"time"
)

// a line of 500 finished tasks and one that works.
func busy(b *testing.B) (*Local, string) {
	l := local(b)
	rows, dir := "", ""
	for i := range 501 {
		dir = sample(b, "crashes")
		if i == 500 {
			dir = sample(b, "stopped")
		}
		rows += fmt.Sprintf(`,{"id":%d,"task":"task %d","dir":%q,"status":"finished","rounds":0}`, i+1, i, dir)
	}
	write(b, l.queue, "["+rows[1:]+"]")
	l.patience = 15 * time.Millisecond
	return l, dir
}

// The first screen: everything is read once.
func BenchmarkFirstLook(b *testing.B) {
	l, _ := busy(b)
	b.ResetTimer()
	for range b.N {
		fresh := NewLocal("", nil)
		fresh.queue = l.queue
		if list, err := fresh.Tasks(); len(list) != 501 || err != nil {
			b.Fatal(len(list), err)
		}
	}
}

// What the screen asks again and again while nothing happens.
func BenchmarkIdle(b *testing.B) {
	l, dir := busy(b)
	for range 100 {
		_, _ = l.Tasks()
	}
	_, at, _ := l.Events(dir, 0)
	_, talked, _ := l.Exchanges(dir, 0)
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		_, _ = l.Tasks()
		_ = l.QueueRunning()
		_, _ = l.Project(dir)
		_, at, _ = l.Events(dir, at)
		_, talked, _ = l.Exchanges(dir, talked)
	}
}

func BenchmarkHugeJournal(b *testing.B) {
	l, dir := local(b), sample(b, "crashes")
	path := under(dir, "journal.jsonl")
	big(b, path, 200<<20)
	b.Run("open", func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			if list, _, err := l.Events(dir, 0); len(list) == 0 || err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("count", func(b *testing.B) {
		l.patience = time.Hour
		b.ReportAllocs()
		b.SetBytes(200 << 20)
		for range b.N {
			delete(l.tallies, path)
			l.spent = 0
			l.rescues(path)
		}
	})
	b.Run("slice", func(b *testing.B) { // the longest that one call may take
		l.patience = 15 * time.Millisecond
		for range b.N {
			delete(l.tallies, path)
			l.spent = 0
			l.rescues(path)
		}
	})
}

func BenchmarkTranscript(b *testing.B) {
	l, dir := local(b), sample(b, "protected")
	b.ReportAllocs()
	for range b.N {
		if list, _, err := l.Exchanges(dir, 0); len(list) == 0 || err != nil {
			b.Fatal(err)
		}
	}
}
