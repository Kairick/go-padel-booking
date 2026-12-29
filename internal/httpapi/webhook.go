package httpapi

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/Kairick/go-padel-booking/internal/payment"
	"github.com/Kairick/go-padel-booking/internal/store"
)

// maxEventSize is far more than an event about a payment page takes, a few KB.
const maxEventSize = 256 << 10

// Confirmer is what stripeWebhook needs from the database.
type Confirmer interface {
	ConfirmBooking(ctx context.Context, id int64, pageID string, now time.Time) error
}

// stripeWebhook answers POST /stripe/webhook: here Stripe calls us, not a client. It
// looks only at the code: 2xx means done, anything else means send it again later.
// So 500 only where a second try can help. pay is nil if payments are not set up.
func stripeWebhook(logger *slog.Logger, db Confirmer, pay Payments, now func() time.Time) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if pay == nil {
			writeError(w, logger, http.StatusServiceUnavailable, "payments are not set up")
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxEventSize))
		if err != nil {
			writeError(w, logger, http.StatusBadRequest, "cannot read the body")
			return
		}
		paid, ok, err := pay.ReadEvent(body, r.Header.Get("Stripe-Signature"))
		switch {
		case errors.Is(err, payment.ErrNoSecret):
			logger.Error("stripe webhook", "err", err)
			writeError(w, logger, http.StatusServiceUnavailable, "payments are not set up")
			return
		case err != nil:
			// The address is open to everybody: this may be a stranger, or a wrong secret.
			logger.Warn("stripe webhook", "err", err)
			writeError(w, logger, http.StatusBadRequest, "bad event")
			return
		case !ok:
			writeStatus(w, logger, http.StatusOK, "ignored")
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), bookingTimeout)
		defer cancel()
		err = db.ConfirmBooking(ctx, paid.BookingID, paid.PageID, now())
		switch {
		case err == nil:
			logger.Info("booking paid", "booking", paid.BookingID)
		case errors.Is(err, store.ErrLost):
			// Sending it again will not help: the debt is written down, the worker returns the money.
			logger.Warn("paid too late, refund needed", "booking", paid.BookingID, "err", err)
		case errors.Is(err, store.ErrNotFound):
			// There is no booking to write the debt in: a person must see it.
			logger.Error("paid without a booking, refund it by hand", "booking", paid.BookingID, "page", paid.PageID)
		default:
			internalError(w, logger, "stripe webhook", err)
			return
		}
		writeStatus(w, logger, http.StatusOK, "ok")
	}
}
