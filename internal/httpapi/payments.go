package httpapi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/Kairick/go-padel-booking/internal/payment"
	"github.com/Kairick/go-padel-booking/internal/store"
)

// paymentTimeout bounds the whole request, the query and the call to Stripe. It must be
// less than stopTimeout (cmd/api): a stop waits for the requests in flight.
const paymentTimeout = 5 * time.Second

// Payments creates the page where an order is paid.
type Payments interface {
	CreatePage(ctx context.Context, o payment.Order) (string, error)
}

// UserBookingGetter is what payBooking needs from the database.
type UserBookingGetter interface {
	GetUserBooking(ctx context.Context, userID, id int64) (store.UserBooking, error)
}

// payBooking answers POST /bookings/{id}/payment with the link to the payment page. A
// repeat gets the same link. The booking does not change: that the payment has come we
// learn from Stripe, not from the client. pay is nil if payments are not set up.
func payBooking(logger *slog.Logger, db UserBookingGetter, pay Payments, now func() time.Time) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, id, ok := userAndBooking(w, r, logger)
		if !ok {
			return
		}
		if pay == nil {
			writeError(w, logger, http.StatusServiceUnavailable, "payments are not set up")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), paymentTimeout)
		defer cancel()
		b, err := db.GetUserBooking(ctx, userID, id)
		switch {
		case errors.Is(err, store.ErrUnknownUser):
			writeError(w, logger, http.StatusUnauthorized, "unknown user")
			return
		case errors.Is(err, store.ErrNotFound):
			writeError(w, logger, http.StatusNotFound, "you have no such booking")
			return
		case err != nil:
			internalError(w, logger, "pay for booking", err)
			return
		case b.Status == store.StatusConfirmed:
			writeError(w, logger, http.StatusConflict, "the booking is already confirmed")
			return
		// The status alone may be out of date: nobody has removed the overdue hold yet.
		case b.Status != store.StatusHeld || b.HeldUntil == nil || !b.HeldUntil.After(now()):
			writeError(w, logger, http.StatusConflict, "the booking is no longer held, make a new one")
			return
		case b.Price == nil:
			writeError(w, logger, http.StatusConflict, "the booking has no price")
			return
		}

		// No transaction is open here: while Stripe thinks, nothing in the database is locked.
		url, err := pay.CreatePage(ctx, payment.Order{
			BookingID: b.ID,
			Title:     fmt.Sprintf("%s, %s–%s", b.ClubName, b.Start.In(b.Location).Format("02.01.2006 15:04"), b.End.In(b.Location).Format("15:04")),
			Amount:    b.Price.Amount,
			Currency:  b.Price.Currency,
			HeldUntil: *b.HeldUntil,
		})
		if err != nil {
			logger.Error("create payment page", "err", err)
			writeError(w, logger, http.StatusBadGateway, "the payment service does not answer, try again")
			return
		}
		writeJSON(w, logger, http.StatusOK, map[string]string{"url": url})
	}
}
