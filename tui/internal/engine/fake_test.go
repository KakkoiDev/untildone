package engine

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestFakeBehavesLikeAQueue(t *testing.T) {
	f := NewFake()
	id, err := f.Add("make x\nmore", "/p", true)
	if id != 6 || err != nil {
		t.Fatal(id, err)
	}
	list, _ := f.Tasks()
	if last := list[5]; last.Goal != "make x" || last.Status != Waiting || !last.First {
		t.Fatalf("%+v", last)
	}
	if list[2].Project.Turns != 14 {
		t.Fatal("the project of a task is missing")
	}
	if f.StopQueue() != nil || f.QueueRunning() {
		t.Fatal("still running")
	}
	if list, _ = f.Tasks(); list[2].Status != Waiting {
		t.Fatal("a stopped task waits again")
	}
	if f.Remove(6) != nil || f.Remove(6) == nil {
		t.Fatal("remove")
	}
	events, next, _ := f.Events(FakeWorking, 0)
	if again, n, _ := f.Events(FakeWorking, next); len(events) == 0 || len(again) != 0 || n != next {
		t.Fatal("events are given once")
	}
	if len(f.Calls()) != 4 || f.Count("Events") != 2 {
		t.Fatal(f.Calls(), f.Count("Events"))
	}
}

func TestFakeErrorsAndDelays(t *testing.T) {
	f := &Fake{}
	boom := errors.New("boom")
	f.SetError("Add", boom)
	if _, err := f.Add("x", "/p", false); err != boom {
		t.Fatal(err)
	}
	f.SetDelay("Draft", time.Hour)
	ctx, stop := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer stop()
	if _, err := f.Draft(ctx, "x", "/p"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
}
