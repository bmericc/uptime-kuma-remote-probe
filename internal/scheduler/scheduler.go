// Package scheduler runs per-monitor jobs on their own intervals with a global
// concurrency limit. Jobs are added, replaced and removed by Apply.
package scheduler

import (
	"context"
	"hash/fnv"
	"sync"
	"time"
)

// Job is one periodic unit of work.
type Job struct {
	Key      int
	Sig      string // changes whenever the job definition changes => job is restarted
	Interval time.Duration
	Run      func(ctx context.Context)
}

type running struct {
	sig    string
	cancel context.CancelFunc
}

// Scheduler owns the running jobs.
type Scheduler struct {
	sem    chan struct{}
	wg     sync.WaitGroup
	mu     sync.Mutex
	jobs   map[int]running
	ctx    context.Context
	closed bool
}

// New creates a Scheduler allowing at most maxConcurrent jobs to execute at once.
func New(ctx context.Context, maxConcurrent int) *Scheduler {
	if maxConcurrent < 1 {
		maxConcurrent = 1
	}
	return &Scheduler{sem: make(chan struct{}, maxConcurrent), jobs: map[int]running{}, ctx: ctx}
}

// Apply reconciles running jobs with the desired set: new jobs start, changed
// jobs restart, jobs no longer wanted stop.
func (s *Scheduler) Apply(desired []Job) (started, stopped int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	want := map[int]Job{}
	for _, j := range desired {
		want[j.Key] = j
	}
	for k, r := range s.jobs {
		if j, ok := want[k]; !ok || j.Sig != r.sig {
			r.cancel()
			delete(s.jobs, k)
			stopped++
		}
	}
	for k, j := range want {
		if _, ok := s.jobs[k]; ok {
			continue
		}
		ctx, cancel := context.WithCancel(s.ctx)
		s.jobs[k] = running{sig: j.Sig, cancel: cancel}
		started++
		s.wg.Add(1)
		go s.loop(ctx, j)
	}
	return
}

// Count returns the number of running jobs.
func (s *Scheduler) Count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.jobs)
}

// Stop cancels all jobs and waits for them to finish.
func (s *Scheduler) Stop() {
	s.mu.Lock()
	s.closed = true
	for _, r := range s.jobs {
		r.cancel()
	}
	s.jobs = map[int]running{}
	s.mu.Unlock()
	s.wg.Wait()
}

func (s *Scheduler) loop(ctx context.Context, j Job) {
	defer s.wg.Done()
	iv := j.Interval
	if iv < time.Second {
		iv = time.Second
	}
	// Deterministic start jitter within [0, min(interval, 10s)) spreads load.
	h := fnv.New32a()
	_, _ = h.Write([]byte(j.Sig))
	spread := iv
	if spread > 10*time.Second {
		spread = 10 * time.Second
	}
	first := time.Duration(h.Sum32()) % spread
	t := time.NewTimer(first)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		select {
		case s.sem <- struct{}{}:
			j.Run(ctx)
			<-s.sem
		case <-ctx.Done():
			return
		}
		t.Reset(iv)
	}
}
