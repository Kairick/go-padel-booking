package main

import (
	"context"
	"log/slog"
	"testing"
	"time"
)

// Whichever worker is stuck, the other one goes on. The stop waits for the stuck one.
func TestWorkersAreIndependent(t *testing.T) {
	for stuck := range 2 {
		ctx, stop := context.WithCancel(context.Background())
		defer stop()
		release, began, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
		tick := func() <-chan time.Time {
			c := make(chan time.Time, 1)
			c <- time.Time{}
			return c
		}
		jobs := make([]job, 2)
		jobs[stuck] = job{tick(), func(context.Context, time.Time) bool { close(began); <-release; return true }}
		jobs[1-stuck] = job{tick(), func(context.Context, time.Time) bool { <-began; close(done); return true }}
		workers := startWorkers(ctx, slog.New(slog.DiscardHandler), jobs)
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatalf("job %d is stuck, and the other one waits for it", stuck)
		}

		stop()
		stopped := make(chan struct{})
		go func() { workers.Wait(); close(stopped) }()
		select {
		case <-stopped:
			t.Error("the stop did not wait for the pass that is running")
		case <-time.After(50 * time.Millisecond):
		}
		close(release)
		<-stopped
	}
}
