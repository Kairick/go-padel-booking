// Package worker does the work that no request asks for. There are two workers, so that
// a slow Stripe does not hold up the courts: Courts and Stripe. Run runs one of them.
package worker

import (
	"context"
	"log/slog"
	"runtime/debug"
	"time"
)

// passTimeout bounds one pass, all its calls included: a stuck one must not stop
// the worker forever. Less than stopTimeout (cmd/api): a stop waits for the pass.
const passTimeout = 5 * time.Second

// Pass is one round of work. Whatever goes wrong is logged, and the next pass tries again.
// It returns false if anything went wrong, see Watch.
type Pass func(ctx context.Context, now time.Time) (ok bool)

// Run makes one pass per tick and returns when ctx is cancelled: start it in its own
// goroutine. A pass that has begun is finished, a new one does not begin.
// ticks is a parameter so that tests need no waiting.
func Run(ctx context.Context, ticks <-chan time.Time, logger *slog.Logger, pass Pass, now func() time.Time) {
	for {
		select { // waits for whichever comes first
		case <-ticks:
			// If both are ready, select takes one at random, so check for the stop again.
			if ctx.Err() != nil {
				return
			}
			runPass(logger, pass, now())
		case <-ctx.Done():
			return
		}
	}
}

func runPass(logger *slog.Logger, pass Pass, now time.Time) {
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
	pass(ctx, now)
}
