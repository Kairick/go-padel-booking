package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/Kairick/go-padel-booking/internal/availability"
	"github.com/Kairick/go-padel-booking/internal/store"
)

// UserBookings is what the handlers under /bookings need from the database.
type UserBookings interface {
	ListUserBookings(ctx context.Context, userID int64, now time.Time) ([]store.UserBooking, error)
	CancelBooking(ctx context.Context, userID, id int64, startsFrom time.Time) (store.UserBooking, error)
}

type myBookingsResponse struct {
	Bookings []myBookingJSON `json:"bookings"`
}

type myBookingJSON struct {
	ID        int64       `json:"id"`
	Status    string      `json:"status"`
	Club      clubJSON    `json:"club"`
	Courts    []courtJSON `json:"courts"` // a list also for one court
	Start     time.Time   `json:"start"`  // in the club's zone
	End       time.Time   `json:"end"`
	Price     *moneyJSON  `json:"price"` // as in the answer to POST, and so is held_until
	HeldUntil *time.Time  `json:"held_until,omitempty"`
	// "pending" or "done", only for a cancelled booking that was paid, so only in the
	// answer to the cancel: GET /bookings has no cancelled ones (owner's choice, task 4-7).
	Refund string `json:"refund,omitempty"`
}

type clubJSON struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Timezone string `json:"timezone"`
}

// myBookings answers GET /bookings: bookings of the user from X-User-ID that
// have not ended yet, the nearest first (owner's choice, task 2-6b: no past or
// cancelled ones). The names are here, unlike in the answer to POST: this client
// comes without GET /slots.
func myBookings(logger *slog.Logger, db UserBookings, now func() time.Time) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// One URL, a different answer for each user: a cache on the way (browser,
		// proxy) must not keep it and give it to somebody else.
		w.Header().Set("Cache-Control", "no-store")
		userID, ok := requestUser(r)
		if !ok {
			writeError(w, logger, http.StatusUnauthorized, badUserHeader)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), bookingTimeout)
		defer cancel()
		list, err := db.ListUserBookings(ctx, userID, now())
		if errors.Is(err, store.ErrUnknownUser) {
			writeError(w, logger, http.StatusUnauthorized, "unknown user")
			return
		}
		if err != nil {
			internalError(w, logger, "my bookings", err)
			return
		}

		resp := myBookingsResponse{Bookings: make([]myBookingJSON, 0, len(list))}
		for _, b := range list {
			resp.Bookings = append(resp.Bookings, toMyBooking(b))
		}
		writeJSON(w, logger, http.StatusOK, resp)
	}
}

func toMyBooking(b store.UserBooking) myBookingJSON {
	courts := make([]courtJSON, 0, len(b.Courts))
	for _, c := range b.Courts {
		courts = append(courts, courtJSON{ID: c.ID, Name: c.Name})
	}
	return myBookingJSON{
		ID:     b.ID,
		Status: b.Status,
		Club:   clubJSON{ID: b.ClubID, Name: b.ClubName, Timezone: b.Location.String()},
		Courts: courts,
		Start:  b.Start.In(b.Location),
		End:    b.End.In(b.Location),
		Price:  toMoney(b.Price),

		HeldUntil: heldUntil(b.Status, b.HeldUntil, b.Location),
		Refund:    b.Refund,
	}
}

// userAndBooking reads the user and the id from a request to /bookings/{id}/...
// If one of them is bad, it answers by itself and returns false.
func userAndBooking(w http.ResponseWriter, r *http.Request, logger *slog.Logger) (userID, id int64, ok bool) {
	userID, ok = requestUser(r)
	if !ok {
		writeError(w, logger, http.StatusUnauthorized, badUserHeader)
		return 0, 0, false
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, logger, http.StatusBadRequest, "booking id must be a positive integer")
		return 0, 0, false
	}
	return userID, id, true
}

// cancelBooking answers POST /bookings/{id}/cancel with the cancelled booking.
// A repeat gets the same answer, so no idempotency key is needed here.
func cancelBooking(logger *slog.Logger, db UserBookings, now func() time.Time) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, id, ok := userAndBooking(w, r, logger)
		if !ok {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), bookingTimeout)
		defer cancel()
		b, err := db.CancelBooking(ctx, userID, id, now().Add(availability.CancelBefore))
		switch {
		case err == nil:
			writeJSON(w, logger, http.StatusOK, toMyBooking(b))
		case errors.Is(err, store.ErrTooLate):
			writeError(w, logger, http.StatusConflict, "a booking can be cancelled at least 1 hour before it starts")
		case errors.Is(err, store.ErrUnknownUser):
			writeError(w, logger, http.StatusUnauthorized, "unknown user")
		case errors.Is(err, store.ErrNotFound):
			// Also for somebody else's booking: 403 would say that it exists.
			writeError(w, logger, http.StatusNotFound, "you have no such booking")
		default:
			internalError(w, logger, "cancel booking", err)
		}
	}
}
