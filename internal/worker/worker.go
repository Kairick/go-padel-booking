// Package worker does the work that no request asks for.
package worker

import (
	"context"
	"log/slog"
	"runtime/debug"
	"time"
)

// Interval is the time between two passes. Owner's decision: an expired hold is
// noticed almost at once, and a pass costs the database very little.
const Interval = 10 * time.Second

// passTimeout bounds one pass: a stuck query must not stop the worker forever.
const passTimeout = 5 * time.Second

// Holds is what the worker needs from the database.
type Holds interface {
	ExpireOverdueHolds(ctx context.Context, now time.Time) (int64, error)
}

// Run expires overdue holds once per tick and returns when ctx is cancelled: start it
// in its own goroutine. A pass that has begun is finished, a new one does not begin.
// ticks is a parameter so that tests need no waiting.
func Run(ctx context.Context, ticks <-chan time.Time, logger *slog.Logger, db Holds, now func() time.Time) {
	// The condition is for the moment when both channels have a value: select takes
	// one of them at random, and it could be the tick.
	for ctx.Err() == nil {
		select { // waits for whichever comes first
		case <-ticks:
			expireHolds(logger, db, now)
		case <-ctx.Done():
		}
	}
}

// expireHolds is one pass. Whatever goes wrong is logged, and the next pass tries again.
func expireHolds(logger *slog.Logger, db Holds, now func() time.Time) {
	// A panic in any goroutine kills the whole process, the API too. The middleware
	// recovers only the goroutines of requests, so the worker needs its own recover.
	defer func() {
		if p := recover(); p != nil {
			logger.Error("worker: panic", "panic", p, "stack", string(debug.Stack()))
		}
	}()
	// Not made from the ctx of Run: stopping the service must not cut the query.
	ctx, cancel := context.WithTimeout(context.Background(), passTimeout)
	defer cancel()
	n, err := db.ExpireOverdueHolds(ctx, now())
	if err != nil {
		logger.Error("worker: expire holds", "err", err)
		return
	}
	if n > 0 { // no line for an empty pass: there is one every 10 seconds
		logger.Info("worker: holds expired", "count", n)
	}
}
