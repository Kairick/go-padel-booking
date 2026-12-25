package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/Kairick/go-padel-booking/internal/store"
)

// UserBookings is what the myBookings handler needs from the database.
type UserBookings interface {
	ListUserBookings(ctx context.Context, userID int64, now time.Time) ([]store.UserBooking, error)
}

type myBookingsResponse struct {
	Bookings []myBookingJSON `json:"bookings"`
}

type myBookingJSON struct {
	ID     int64     `json:"id"`
	Status string    `json:"status"`
	Club   clubJSON  `json:"club"`
	Court  courtJSON `json:"court"`
	Start  time.Time `json:"start"` // in the club's zone
	End    time.Time `json:"end"`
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
			resp.Bookings = append(resp.Bookings, myBookingJSON{
				ID:     b.ID,
				Status: b.Status,
				Club:   clubJSON{ID: b.ClubID, Name: b.ClubName, Timezone: b.Location.String()},
				Court:  courtJSON{ID: b.CourtID, Name: b.CourtName},
				Start:  b.Start.In(b.Location),
				End:    b.End.In(b.Location),
			})
		}
		writeJSON(w, logger, http.StatusOK, resp)
	}
}
