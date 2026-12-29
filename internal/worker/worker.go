// Package worker does the work that no request asks for.
package worker

import (
	"context"
	"errors"
	"log/slog"
	"runtime/debug"
	"time"

	"github.com/Kairick/go-padel-booking/internal/payment"
	"github.com/Kairick/go-padel-booking/internal/store"
)

// Interval is the time between two passes. Owner's decision: an expired hold is
// noticed almost at once, and a pass costs the database very little.
const Interval = 10 * time.Second

// passTimeout bounds one pass, the calls to Stripe included: a stuck one must not stop
// the worker forever. Less than stopTimeout (cmd/api): a stop waits for the pass.
const passTimeout = 5 * time.Second

// closeTimeout is the part of passTimeout for closing pages. The rest is left for the
// refunds: if Stripe hangs on the pages, the customers still get their money.
const closeTimeout = 3 * time.Second

// pagesPerPass is how many payment pages one pass closes at most: a call to Stripe takes
// about 0.3 seconds. The rest wait for the next pass.
const pagesPerPass = 10

// refundsPerPass is how many refunds one pass makes at most: two calls to Stripe each.
const refundsPerPass = 3

// Bookings is what the worker needs from the database.
type Bookings interface {
	ExpireOverdueHolds(ctx context.Context, now time.Time) (int64, error)
	PagesToClose(ctx context.Context, heldAfter time.Time, limit int) ([]store.LostPage, error)
	MarkPageClosed(ctx context.Context, bookingID int64, now time.Time) error
	ConfirmBooking(ctx context.Context, id int64, pageID string, now time.Time) error
	RefundsNeeded(ctx context.Context, limit int) ([]store.LostPage, error)
	MarkRefunded(ctx context.Context, bookingID int64, now time.Time) error
}

// Pages closes payment pages and returns the money paid on them.
type Pages interface {
	ClosePage(ctx context.Context, id string) error
	Refund(ctx context.Context, pageID string) error
}

// Run makes one pass per tick and returns when ctx is cancelled: start it in its own
// goroutine. A pass that has begun is finished, a new one does not begin. pages is nil
// if payments are not set up. ticks is a parameter so that tests need no waiting.
func Run(ctx context.Context, ticks <-chan time.Time, logger *slog.Logger, db Bookings, pages Pages, now func() time.Time) {
	for {
		select { // waits for whichever comes first
		case <-ticks:
			// If both are ready, select takes one at random, so check for the stop again.
			if ctx.Err() != nil {
				return
			}
			pass(logger, db, pages, now())
		case <-ctx.Done():
			return
		}
	}
}

// pass expires the overdue holds, then closes the payment pages of lost bookings.
// Whatever goes wrong is logged, and the next pass tries again.
func pass(logger *slog.Logger, db Bookings, pages Pages, now time.Time) {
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
	n, err := db.ExpireOverdueHolds(ctx, now)
	if err != nil {
		logger.Error("worker: expire holds", "err", err)
		return
	}
	if n > 0 { // no line for an empty pass: there is one every 10 seconds
		logger.Info("worker: holds expired", "count", n)
	}
	if pages != nil {
		closeCtx, cancel := context.WithTimeout(ctx, closeTimeout)
		closePages(closeCtx, logger, db, pages, now)
		cancel()
		refund(ctx, logger, db, pages, now) // also what closePages has just marked
	}
}

// closePages closes the pages of expired and cancelled bookings, so that nobody pays
// for a court that is not theirs any more. First Stripe, then our mark: if we stop in
// between, the next pass closes the page again, which does no harm. The other order
// could leave it open for good.
func closePages(ctx context.Context, logger *slog.Logger, db Bookings, pages Pages, now time.Time) {
	lost, err := db.PagesToClose(ctx, now.Add(-payment.PageAfterHold), pagesPerPass)
	if err != nil {
		logger.Error("worker: pages to close", "err", err)
		return
	}
	for _, p := range lost {
		err := pages.ClosePage(ctx, p.PageID)
		switch {
		case errors.Is(err, payment.ErrPaid):
			// We know about the payment before the webhook does, or it has never come.
			err := db.ConfirmBooking(ctx, p.BookingID, p.PageID, now)
			switch {
			case err == nil:
				logger.Info("worker: paid late, the booking is confirmed", "booking", p.BookingID)
			case errors.Is(err, store.ErrLost):
				logger.Warn("worker: a lost booking is paid, refund needed", "booking", p.BookingID)
			default:
				logger.Error("worker: confirm a late payment", "booking", p.BookingID, "err", err)
			}
			continue // ConfirmBooking marks the page itself
		case err != nil:
			logger.Error("worker: close page", "booking", p.BookingID, "err", err)
			continue // this one stays for the next pass, the others are tried now
		default:
			logger.Info("worker: payment page closed", "booking", p.BookingID)
		}
		if err := db.MarkPageClosed(ctx, p.BookingID, now); err != nil {
			logger.Error("worker: close page", "booking", p.BookingID, "err", err)
		}
	}
}

// refund returns the money for lost bookings. First Stripe, then our mark, as in
// closePages: a refund asked for twice is made once, a forgotten one is never made.
func refund(ctx context.Context, logger *slog.Logger, db Bookings, pages Pages, now time.Time) {
	needed, err := db.RefundsNeeded(ctx, refundsPerPass)
	if err != nil {
		logger.Error("worker: refunds needed", "err", err)
		return
	}
	for _, p := range needed {
		err := pages.Refund(ctx, p.PageID)
		if err == nil {
			err = db.MarkRefunded(ctx, p.BookingID, now)
		}
		if err != nil { // stays for the next pass
			logger.Error("worker: refund", "booking", p.BookingID, "err", err)
			continue
		}
		logger.Info("worker: refunded", "booking", p.BookingID)
	}
}
