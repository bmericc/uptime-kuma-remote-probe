package scheduler

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

func eventually(t *testing.T, f func() bool) {
	t.Helper()
	for i := 0; i < 300; i++ {
		if f() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("condition not met")
}

func TestApplyStartStopRestart(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := New(ctx, 4)
	defer s.Stop()
	var a, b atomic.Int32
	st, sp := s.Apply([]Job{
		{Key: 1, Sig: "v1", Interval: time.Second, Run: func(context.Context) { a.Add(1) }},
		{Key: 2, Sig: "v1", Interval: time.Second, Run: func(context.Context) { b.Add(1) }},
	})
	if st != 2 || sp != 0 || s.Count() != 2 {
		t.Fatalf("start=%d stop=%d count=%d", st, sp, s.Count())
	}
	eventually(t, func() bool { return a.Load() > 0 && b.Load() > 0 })
	// same sig: no restart
	if st, sp := s.Apply([]Job{{Key: 1, Sig: "v1", Interval: time.Second, Run: func(context.Context) {}}, {Key: 2, Sig: "v1", Interval: time.Second, Run: func(context.Context) {}}}); st != 0 || sp != 0 {
		t.Fatalf("no-op apply changed %d %d", st, sp)
	}
	// changed sig restarts 1, removal stops 2
	var a2 atomic.Int32
	st, sp = s.Apply([]Job{{Key: 1, Sig: "v2", Interval: time.Second, Run: func(context.Context) { a2.Add(1) }}})
	if st != 1 || sp != 2 || s.Count() != 1 {
		t.Fatalf("start=%d stop=%d count=%d", st, sp, s.Count())
	}
	eventually(t, func() bool { return a2.Load() > 0 })
	before := b.Load()
	time.Sleep(1200 * time.Millisecond)
	if b.Load() != before {
		t.Fatal("removed job kept running")
	}
}

func TestConcurrencyLimit(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := New(ctx, 2)
	var cur, max atomic.Int32
	var jobs []Job
	for i := 0; i < 8; i++ {
		jobs = append(jobs, Job{Key: i, Sig: "x", Interval: time.Second, Run: func(context.Context) {
			n := cur.Add(1)
			for {
				m := max.Load()
				if n <= m || max.CompareAndSwap(m, n) {
					break
				}
			}
			time.Sleep(150 * time.Millisecond)
			cur.Add(-1)
		}})
	}
	s.Apply(jobs)
	time.Sleep(1500 * time.Millisecond)
	s.Stop()
	if max.Load() > 2 || max.Load() == 0 {
		t.Fatalf("max concurrent = %d, want 1..2", max.Load())
	}
}

func TestStopWaits(t *testing.T) {
	ctx := context.Background()
	s := New(ctx, 1)
	s.Apply([]Job{{Key: 1, Sig: "a", Interval: time.Second, Run: func(c context.Context) {}}})
	done := make(chan struct{})
	go func() { s.Stop(); close(done) }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("Stop hung")
	}
	if n, _ := s.Apply([]Job{{Key: 9, Sig: "a", Interval: time.Second, Run: func(context.Context) {}}}); n != 0 {
		t.Fatal("Apply after Stop must be a no-op")
	}
}
