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

// paymentTimeout bounds the whole request, the queries and the call to Stripe. It must be
// less than stopTimeout (cmd/api): a stop waits for the requests in flight.
const paymentTimeout = 5 * time.Second

// Payments creates the page where an order is paid, and reads what Stripe tells about it.
type Payments interface {
	CreatePage(ctx context.Context, o payment.Order) (payment.Page, error)
	ReadEvent(payload []byte, signature string) (paid payment.Paid, ok bool, err error)
}

// PaidBookings is what payBooking needs from the database.
type PaidBookings interface {
	GetUserBooking(ctx context.Context, userID, id int64) (store.UserBooking, error)
	SavePaymentPage(ctx context.Context, bookingID int64, page store.PaymentPage) error
}

// payBooking answers POST /bookings/{id}/payment with the link to the payment page. A
// repeat gets the same link. The booking does not change: that the payment has come we
// learn from Stripe, not from the client. pay is nil if payments are not set up.
func payBooking(logger *slog.Logger, db PaidBookings, pay Payments, now func() time.Time) http.HandlerFunc {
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
		case b.PageURL != "": // a repeat: the page is there, no need to ask Stripe
			writeJSON(w, logger, http.StatusOK, map[string]string{"url": b.PageURL})
			return
		}

		// No transaction is open here: while Stripe thinks, nothing in the database is locked.
		page, err := pay.CreatePage(ctx, payment.Order{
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
		// Not stored: no link for the client, or there would be a page that we do not know
		// and cannot close. The next request gets the same page from Stripe and stores it.
		if err := db.SavePaymentPage(ctx, b.ID, store.PaymentPage(page)); err != nil {
			internalError(w, logger, "pay for booking", err)
			return
		}
		writeJSON(w, logger, http.StatusOK, map[string]string{"url": page.URL})
	}
}
