package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/Kairick/go-padel-booking/internal/availability"
	"github.com/Kairick/go-padel-booking/internal/store"
)

// WaitingList is what the joinWaitingList handler needs from the database.
type WaitingList interface {
	GetClub(ctx context.Context, id int64) (store.Club, error)
	JoinWaitingList(ctx context.Context, req store.NewWaiting, now time.Time) (int64, error)
}

// waitingRequest has no courts: a person waits for any one court of the club.
type waitingRequest struct {
	Start *string `json:"start"` // pointers: see bookingRequest
	Hours *int    `json:"hours"`
}

// waitingResponse has no number in the queue, owner's decision: a court freed for
// one hour goes past those who wait for two, so the number would mislead.
type waitingResponse struct {
	ID     int64     `json:"id"`
	ClubID int64     `json:"club_id"`
	Start  time.Time `json:"start"` // in the club's zone
	End    time.Time `json:"end"`
}

// joinWaitingList answers POST /clubs/{id}/waiting-list: the user from X-User-ID
// waits for a court when all of them are taken. A repeat gets the same place, so
// no Idempotency-Key is needed.
func joinWaitingList(logger *slog.Logger, db WaitingList, now func() time.Time) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := requestUser(r)
		if !ok {
			writeError(w, logger, http.StatusUnauthorized, badUserHeader)
			return
		}
		clubID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || clubID <= 0 {
			writeError(w, logger, http.StatusBadRequest, "club id must be a positive integer")
			return
		}
		start, hours, err := readWaiting(w, r)
		if err != nil {
			writeError(w, logger, http.StatusBadRequest, err.Error())
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), bookingTimeout)
		defer cancel()
		club, err := db.GetClub(ctx, clubID)
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, logger, http.StatusNotFound, "club not found")
			return
		}
		if err != nil {
			internalError(w, logger, "join waiting list: get club", err)
			return
		}

		reqNow := now()
		slot, err := availability.WaitingTime(club.Schedule, start, hours, reqNow)
		if slices.ContainsFunc(bookingTimeErrors, func(e error) bool { return errors.Is(err, e) }) {
			writeError(w, logger, http.StatusBadRequest, err.Error())
			return
		}
		if err != nil {
			internalError(w, logger, "join waiting list: check time", err)
			return
		}
		if club.PerHour == nil { // nothing to wait for: such a club cannot be booked
			writeError(w, logger, http.StatusConflict, "the club does not take bookings yet: it has no price")
			return
		}

		id, err := db.JoinWaitingList(ctx, store.NewWaiting{UserID: userID, ClubID: clubID, Start: slot.Start, End: slot.End}, reqNow)
		switch {
		case err == nil:
			zone := club.Schedule.Location
			writeJSON(w, logger, http.StatusCreated, waitingResponse{ID: id, ClubID: clubID, Start: slot.Start.In(zone), End: slot.End.In(zone)})
		case errors.Is(err, store.ErrCourtFree):
			writeError(w, logger, http.StatusConflict, "a court is free at this time: book it")
		case errors.Is(err, store.ErrUnknownUser):
			writeError(w, logger, http.StatusUnauthorized, "unknown user")
		case errors.Is(err, store.ErrNotFound): // deleted after GetClub
			writeError(w, logger, http.StatusNotFound, "club not found")
		default:
			internalError(w, logger, "join waiting list", err)
		}
	}
}

// readWaiting reads the body strictly. Its errors are written for the client.
func readWaiting(w http.ResponseWriter, r *http.Request) (start time.Time, hours int, err error) {
	var body waitingRequest
	if err := decodeStrict(http.MaxBytesReader(w, r.Body, maxBody), &body); err != nil {
		return time.Time{}, 0, err
	}
	if body.Start == nil {
		return time.Time{}, 0, errors.New("start is required")
	}
	if body.Hours == nil {
		return time.Time{}, 0, errors.New("hours is required")
	}
	start, err = parseStart(*body.Start)
	return start, *body.Hours, err
}
