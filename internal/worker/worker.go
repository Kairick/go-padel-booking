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
const closeTimeout = 2 * time.Second

// pagesPerPass is how many payment pages one pass closes at most: a call to Stripe takes
// about 0.3 seconds. The rest wait for the next pass.
const pagesPerPass = 10

// refundsPerPass is how many refunds one pass makes at most: two calls to Stripe each.
const refundsPerPass = 3

// sendTimeout is the part of passTimeout for the queue: if it hangs, there is still time
// for Stripe. With closeTimeout it leaves 2 seconds for the refunds.
const sendTimeout = time.Second

// messagesPerPass is how many messages one pass sends at most, one call each.
const messagesPerPass = 10

// Bookings is what the worker needs from the database.
type Bookings interface {
	ExpireOverdueHolds(ctx context.Context, now time.Time) (int64, error)
	PagesToClose(ctx context.Context, heldAfter time.Time, limit int) ([]store.LostPage, error)
	MarkPageClosed(ctx context.Context, bookingID int64, now time.Time) error
	ConfirmBooking(ctx context.Context, id int64, pageID string, now time.Time) error
	RefundsNeeded(ctx context.Context, limit int) ([]store.LostPage, error)
	MarkRefunded(ctx context.Context, bookingID int64, now time.Time) error
	OutboxToSend(ctx context.Context, limit int) ([]store.FreedCourt, error)
	MarkSent(ctx context.Context, id int64, now time.Time) error
}

// Queue takes the messages about freed courts.
type Queue interface {
	Send(ctx context.Context, f store.FreedCourt) error
}

// Pages closes payment pages and returns the money paid on them.
type Pages interface {
	ClosePage(ctx context.Context, id string) error
	Refund(ctx context.Context, pageID string) error
}

// Run makes one pass per tick and returns when ctx is cancelled: start it in its own
// goroutine. A pass that has begun is finished, a new one does not begin. pages is nil
// if payments are not set up, queue is nil if there is no queue. ticks is a parameter so that tests need no waiting.
func Run(ctx context.Context, ticks <-chan time.Time, logger *slog.Logger, db Bookings, pages Pages, queue Queue, now func() time.Time) {
	for {
		select { // waits for whichever comes first
		case <-ticks:
			// If both are ready, select takes one at random, so check for the stop again.
			if ctx.Err() != nil {
				return
			}
			pass(logger, db, pages, queue, now())
		case <-ctx.Done():
			return
		}
	}
}

// pass expires the overdue holds, tells the queue about freed courts, then closes the
// payment pages of lost bookings and returns money.
// Whatever goes wrong is logged, and the next pass tries again.
func pass(logger *slog.Logger, db Bookings, pages Pages, queue Queue, now time.Time) {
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
	if queue != nil { // before Stripe, which may take all the time that is left
		sendFreed(ctx, logger, db, queue, now)
	}
	if pages != nil {
		closeCtx, cancel := context.WithTimeout(ctx, closeTimeout)
		closePages(closeCtx, logger, db, pages, now)
		cancel()
		refund(ctx, logger, db, pages, now) // also what closePages has just marked
	}
}

// sendFreed moves messages from the outbox to the queue. First the queue, then our mark:
// if we stop in between, the message is sent twice, but never lost.
func sendFreed(ctx context.Context, logger *slog.Logger, db Bookings, queue Queue, now time.Time) {
	list, err := db.OutboxToSend(ctx, messagesPerPass)
	if err != nil {
		logger.Error("worker: outbox", "err", err)
		return
	}
	sendCtx, cancel := context.WithTimeout(ctx, sendTimeout) // for all of them together
	defer cancel()
	sent := 0
	for _, f := range list {
		err := queue.Send(sendCtx, f)
		if err == nil {
			// ctx, not sendCtx: a message taken at the last moment must still be marked,
			// or a slow queue would get the same one on every pass.
			err = db.MarkSent(ctx, f.ID, now)
		}
		if err != nil { // the queue is down for the others too: all wait for the next pass
			logger.Error("worker: send a freed court", "message", f.ID, "err", err)
			break
		}
		sent++
	}
	if sent > 0 {
		logger.Info("worker: freed courts sent", "count", sent)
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
