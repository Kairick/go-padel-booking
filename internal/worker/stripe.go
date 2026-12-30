package worker

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/Kairick/go-padel-booking/internal/payment"
	"github.com/Kairick/go-padel-booking/internal/store"
)

// StripeInterval is the time between two passes of Stripe: money is not urgent.
const StripeInterval = 10 * time.Second

// closeTimeout is the part of passTimeout for closing pages. The rest is left for the
// refunds: if Stripe hangs on the pages, the customers still get their money.
const closeTimeout = 2 * time.Second

// pagesPerPass is how many payment pages one pass closes at most: a call to Stripe takes
// about 0.3 seconds. The rest wait for the next pass.
const pagesPerPass = 10

// refundsPerPass is how many refunds one pass makes at most: two calls to Stripe each.
const refundsPerPass = 3

// StripeDB is what Stripe needs from the database.
type StripeDB interface {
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

// Stripe returns the pass that closes the payment pages of lost bookings and returns
// the money.
func Stripe(logger *slog.Logger, db StripeDB, pages Pages) Pass {
	return func(ctx context.Context, now time.Time) bool {
		closeCtx, cancel := context.WithTimeout(ctx, closeTimeout)
		defer cancel()
		closed := closePages(closeCtx, logger, db, pages, now)
		refunded := refund(ctx, logger, db, pages, now) // also what closePages has just marked
		return closed && refunded
	}
}

// closePages closes the pages of expired and cancelled bookings, so that nobody pays
// for a court that is not theirs any more. First Stripe, then our mark: if we stop in
// between, the next pass closes the page again, which does no harm. The other order
// could leave it open for good. false: see Pass.
func closePages(ctx context.Context, logger *slog.Logger, db StripeDB, pages Pages, now time.Time) (ok bool) {
	lost, err := db.PagesToClose(ctx, now.Add(-payment.PageAfterHold), pagesPerPass)
	if err != nil {
		logger.Error("worker: pages to close", "err", err)
		return false
	}
	ok = true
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
				ok = false
			}
			continue // ConfirmBooking marks the page itself
		case err != nil:
			logger.Error("worker: close page", "booking", p.BookingID, "err", err)
			ok = false
			continue // this one stays for the next pass, the others are tried now
		default:
			logger.Info("worker: payment page closed", "booking", p.BookingID)
		}
		if err := db.MarkPageClosed(ctx, p.BookingID, now); err != nil {
			logger.Error("worker: close page", "booking", p.BookingID, "err", err)
			ok = false
		}
	}
	return ok
}

// refund returns the money for lost bookings. First Stripe, then our mark, as in
// closePages: a refund asked for twice is made once, a forgotten one is never made.
func refund(ctx context.Context, logger *slog.Logger, db StripeDB, pages Pages, now time.Time) (ok bool) {
	needed, err := db.RefundsNeeded(ctx, refundsPerPass)
	if err != nil {
		logger.Error("worker: refunds needed", "err", err)
		return false
	}
	ok = true
	for _, p := range needed {
		err := pages.Refund(ctx, p.PageID)
		if err == nil {
			err = db.MarkRefunded(ctx, p.BookingID, now)
		}
		if err != nil { // stays for the next pass
			logger.Error("worker: refund", "booking", p.BookingID, "err", err)
			ok = false
			continue
		}
		logger.Info("worker: refunded", "booking", p.BookingID)
	}
	return ok
}
